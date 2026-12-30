package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/sessiontarget"
	"github.com/lsegal/aviary/internal/store"
)

// ranWorkflow creates bot's workflow name on the Team channel and gives it
// the session and run record a run leaves.
func ranWorkflow(t *testing.T, d *Dispatcher, name string) string {
	t.Helper()
	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": name, "content": "Be nice.",
		"trigger": "message", "channel": "Team", "target": "reply",
	})
	require.NoError(t, err)
	sess, err := agent.EnsureTaskSession("bot", name)
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleAssistant, "Hello!"))
	run := store.JobPath("bot", "job_"+name)
	require.NoError(t, store.WriteJSON(run, domain.Job{ID: "job_" + name, TaskID: "bot/" + name, AgentID: "bot", SessionID: sess.ID}))
	return run
}

// chatTitles lists the titles session_list shows in Chats.
func chatTitles(t *testing.T, d *Dispatcher) []string {
	t.Helper()
	var titles []string
	for _, s := range callList(t, d, "session_list", map[string]any{"agent": "bot"}) {
		title, _ := s["title"].(string)
		if title == "" {
			title, _ = s["name"].(string)
		}
		titles = append(titles, title)
	}
	return titles
}

func TestTaskDeleteDataRemovesSessionAndRuns(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	run := ranWorkflow(t, d, "be-nice")

	counts := callJSON(t, d, "delete_preview", map[string]any{"kind": "workflow", "name": "bot/be-nice"})
	assert.Equal(t, map[string]any{"sessions": 1.0, "messages": 1.0, "runs": 1.0, "files": 0.0}, counts)

	out := callText(t, d, "task_delete", map[string]any{"name": "bot/be-nice", "delete_data": true})
	assert.Contains(t, out, "with its session and run history")
	assert.Empty(t, store.FindSessionPath("bot", "be-nice"))
	assert.NoFileExists(t, run)
	assert.NotContains(t, chatTitles(t, d), "be-nice")
	assert.NotContains(t, chatTitles(t, d), "be-nice (archived)")
}

func TestTaskDeleteKeepsDataAsRegularChat(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	run := ranWorkflow(t, d, "be-nice")
	assert.NotContains(t, chatTitles(t, d), "be-nice", "an owned task session is not a chat")

	out := callText(t, d, "task_delete", map[string]any{"name": "bot/be-nice"})
	assert.Contains(t, out, "kept as a regular chat")
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks)
	assert.FileExists(t, run, "the run history stays on disk")
	titles := chatTitles(t, d)
	assert.NotContains(t, titles, "be-nice", "no session lingers as if the workflow existed")
	assert.Contains(t, titles, "be-nice (archived)")
	job, err := store.ReadJSON[domain.Job](run)
	require.NoError(t, err)
	assert.Empty(t, job.TaskID, "the kept run no longer belongs to the task's name")
	assert.NotEqual(t, "be-nice", job.SessionID, "the kept run opens the archived chat")
	assert.NotEmpty(t, job.SessionID)
}

// A task created under a deleted task's name starts with an empty history
// (issue #3393).
func TestTaskRecreatedAfterDeleteHasNoRuns(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ranWorkflow(t, d, "be-nice")
	callText(t, d, "task_delete", map[string]any{"name": "bot/be-nice"})

	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "be-nice", "content": "Brand new.",
		"trigger": "message", "channel": "Team", "target": "reply",
	})
	require.NoError(t, err)
	assert.NotContains(t, callText(t, d, "job_list", map[string]any{"task": "bot/be-nice"}), "job_be-nice")
}

func TestAgentDeleteData(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", store.DataDir())
	cfg, err := config.Load("")
	require.NoError(t, err)
	cfg.Agents = append(cfg.Agents, config.AgentConfig{Name: "keeper", Model: config.Models("test/x")}, config.AgentConfig{Name: "goner", Model: config.Models("test/x")})
	require.NoError(t, config.Save("", cfg))
	for _, name := range []string{"keeper", "goner"} {
		_, err := agent.NewSessionManager().Create(name)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(store.AgentDir(name), "MEMORY.md"), []byte("remember"), 0o600))
	}

	counts := callJSON(t, d, "delete_preview", map[string]any{"kind": "agent", "name": "goner"})
	assert.Equal(t, 1.0, counts["sessions"])
	assert.GreaterOrEqual(t, counts["files"], 1.0)

	callText(t, d, "agent_delete", map[string]any{"name": "keeper"})
	assert.FileExists(t, filepath.Join(store.AgentDir("keeper"), "MEMORY.md"), "unchecked only deregisters the agent")
	out := callText(t, d, "agent_delete", map[string]any{"name": "goner", "delete_data": true})
	assert.Contains(t, out, "with its data")
	assert.NoDirExists(t, store.AgentDir("goner"))

	cfg, err = config.Load("")
	require.NoError(t, err)
	for _, a := range cfg.Agents {
		assert.NotContains(t, []string{"keeper", "goner"}, a.Name)
	}
}

func TestDeletePreviewValidation(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	toolCallContains(t, d, "delete_preview", map[string]any{"kind": "space", "name": "x"}, "does not equal any of")
	toolCallContains(t, d, "delete_preview", map[string]any{"kind": "agent", "name": "ghost"}, "not found")
	toolCallContains(t, d, "delete_preview", map[string]any{"kind": "channel", "agent": "bot", "name": "Nope"}, "no channel named")
}

// saveWithout saves the config with change applied, deleting deleteData.
func saveWithout(t *testing.T, d *Dispatcher, change func(*config.Config), deleteData []map[string]any) {
	t.Helper()
	cfg, err := config.Load("")
	require.NoError(t, err)
	for i := range cfg.Agents {
		cfg.Agents[i].Model = config.Models("anthropic/claude-sonnet-5-5")
	}
	change(cfg)
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	args := map[string]any{"config": string(raw)}
	if deleteData != nil {
		args["delete_data"] = deleteData
	}
	out := callText(t, d, "config_save", args)
	require.Equal(t, "config saved", out)
}

func TestConfigSaveReleasesRemovedTasks(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	keptRun := ranWorkflow(t, d, "be-nice")
	goneRun := ranWorkflow(t, d, "be-gone")
	ranWorkflow(t, d, "stays")

	dropTasks := func(names ...string) func(*config.Config) {
		return func(cfg *config.Config) {
			var tasks []config.TaskConfig
			for _, task := range cfg.Agents[0].Tasks {
				if !slices.Contains(names, task.Name) {
					tasks = append(tasks, task)
				}
			}
			cfg.Agents[0].Tasks = tasks
		}
	}
	saveWithout(t, d, dropTasks("be-nice"), nil)
	saveWithout(t, d, dropTasks("be-gone"), []map[string]any{{"kind": "task", "agent": "bot", "name": "be-gone"}})

	titles := chatTitles(t, d)
	assert.Contains(t, titles, "be-nice (archived)", "a task removed without delete_data keeps its session as a chat")
	assert.FileExists(t, keptRun)
	assert.NotContains(t, titles, "be-gone")
	assert.NotContains(t, titles, "be-gone (archived)")
	assert.NoFileExists(t, goneRun)
	assert.NotEmpty(t, store.FindSessionPath("bot", "stays"), "a kept task's session is untouched")
	assert.NotContains(t, titles, "stays")
}

func TestConfigSaveReleasesRemovedAgents(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", store.DataDir())
	cfg, err := config.Load("")
	require.NoError(t, err)
	cfg.Agents = append(cfg.Agents, config.AgentConfig{Name: "keeper", Model: config.Models("test/x")}, config.AgentConfig{Name: "goner", Model: config.Models("test/x")})
	require.NoError(t, config.Save("", cfg))
	for _, name := range []string{"keeper", "goner"} {
		require.NoError(t, os.MkdirAll(store.AgentDir(name), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(store.AgentDir(name), "MEMORY.md"), []byte("remember"), 0o600))
	}

	saveWithout(t, d, func(cfg *config.Config) { cfg.Agents = cfg.Agents[:1] }, []map[string]any{{"kind": "agent", "name": "goner"}})
	assert.FileExists(t, filepath.Join(store.AgentDir("keeper"), "MEMORY.md"), "an agent not listed is only deregistered")
	assert.NoDirExists(t, store.AgentDir("goner"))
}

func TestDeletePreviewTaskNotFound(t *testing.T) {
	setupDispatcherWithScheduler(t)
	_, err := deletePreview(deletePreviewArgs{Kind: "task", Agent: "bot", Name: "ghost"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ghost")
}

func TestDeletePreviewChannelCountsNothingWhenUnused(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	counts, err := deletePreview(deletePreviewArgs{Kind: " Channel ", Agent: "bot", Name: "Team"})
	require.NoError(t, err)
	assert.Equal(t, sessiontarget.DataCounts{}, counts)
}

func TestDeletePreviewAgentConfigError(t *testing.T) {
	setupDispatcherWithScheduler(t)
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("{ bad: yaml: ["), 0o600))
	_, err := deletePreview(deletePreviewArgs{Kind: "agent", Name: "bot"})
	require.Error(t, err)
}

func TestDeletePreviewProjectWithoutServer(t *testing.T) {
	setupDispatcherWithScheduler(t)
	prev := GetDeps()
	t.Cleanup(func() { SetDeps(prev) })
	deps := Deps{}
	if prev != nil {
		deps = *prev
	}
	deps.Projects = nil
	SetDeps(&deps)
	_, err := deletePreview(deletePreviewArgs{Kind: "project", Name: "o/r"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "projects are not available")
}

func TestReleaseRemovedStopsAtFirstFailure(t *testing.T) {
	var released []string
	prevAgent, prevTask := releaseAgent, releaseTask
	t.Cleanup(func() { releaseAgent, releaseTask = prevAgent, prevTask })
	releaseAgent = func(a config.AgentConfig, deleteData bool) error {
		released = append(released, fmt.Sprintf("agent %s %v", a.Name, deleteData))
		return nil
	}
	releaseTask = func(agentID, taskName string, deleteData bool) error {
		released = append(released, fmt.Sprintf("task %s/%s %v", agentID, taskName, deleteData))
		if taskName == "broken" {
			return errors.New("disk full")
		}
		return nil
	}
	removed := []removedOwner{
		{dataOwner{Kind: "agent", Name: "goner"}, config.AgentConfig{Name: "goner"}},
		{dataOwner{Kind: "task", Agent: "bot", Name: "broken"}, config.AgentConfig{Name: "bot"}},
		{dataOwner{Kind: "task", Agent: "bot", Name: "never"}, config.AgentConfig{Name: "bot"}},
	}
	err := releaseRemoved(removed, []dataOwner{{Kind: " AGENT ", Agent: "ignored", Name: " goner "}})
	require.EqualError(t, err, `task "broken": disk full`)
	assert.Equal(t, []string{"agent goner true", "task bot/broken false"}, released)
}

func TestDeletePreviewRejectsUnknownKind(t *testing.T) {
	_, err := deletePreview(deletePreviewArgs{Kind: "space", Name: "x"})
	require.EqualError(t, err, "kind must be task, workflow, channel, agent or project")
}

func TestConfigSaveKeepsExecShellSettingsWithoutAllowedCommands(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	saveWithout(t, d, func(cfg *config.Config) {
		cfg.Agents[0].Permissions = &config.PermissionsConfig{
			Exec: &config.ExecPermissionsConfig{ShellInterpolate: true, Shell: "/bin/zsh"},
		}
	}, nil)

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.NotNil(t, cfg.Agents[0].Permissions)
	exec := cfg.Agents[0].Permissions.Exec
	require.NotNil(t, exec, "shell settings survive clearing the allowed commands")
	assert.True(t, exec.ShellInterpolate)
	assert.Equal(t, "/bin/zsh", exec.Shell)
	assert.Empty(t, exec.AllowedCommands)
}

// TestConfigSaveRenamedAgentKeepsData covers #3619: a rename sent with
// another edit to the agent moves its data, and delete_data naming its old
// name does not delete it.
func TestConfigSaveRenamedAgentKeepsData(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", store.DataDir())
	cfg, err := config.Load("")
	require.NoError(t, err)
	cfg.Agents = append(cfg.Agents, config.AgentConfig{Name: "mover", Model: config.Models("test/x")})
	require.NoError(t, config.Save("", cfg))
	require.NoError(t, os.MkdirAll(store.AgentDir("mover"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(store.AgentDir("mover"), "MEMORY.md"), []byte("secret memory"), 0o600))

	cfg, err = config.Load("")
	require.NoError(t, err)
	for i := range cfg.Agents {
		cfg.Agents[i].Model = config.Models("anthropic/claude-sonnet-5-5")
		if cfg.Agents[i].Name == "mover" {
			cfg.Agents[i].Name = "moved"
			cfg.Agents[i].WorkingDir = t.TempDir()
		}
	}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	out := callText(t, d, "config_save", map[string]any{
		"config":         string(raw),
		"renamed_agents": []map[string]any{{"from": "mover", "to": "moved"}},
		"delete_data":    []map[string]any{{"kind": "agent", "name": "mover"}},
	})
	require.Equal(t, "config saved", out)

	content, err := os.ReadFile(filepath.Join(store.AgentDir("moved"), "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "secret memory", string(content))
	assert.NoDirExists(t, store.AgentDir("mover"))
}
