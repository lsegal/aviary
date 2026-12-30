package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/saferestart"
	"github.com/lsegal/aviary/internal/store"
)

// Error paths of the tool handlers in tools.go (#3113). Store failures are
// made by putting a regular file where a directory belongs, which fails the
// same way on every platform; config and store writes fail through the seams
// at the top of tools.go.

var errInjected = errors.New("injected failure")

// stubSeam replaces *p with v for the test.
func stubSeam[T any](t *testing.T, p *T, v T) {
	t.Helper()
	prev := *p
	*p = v
	t.Cleanup(func() { *p = prev })
}

// blockDir replaces the directory at path with a regular file, so creating
// or reading anything under it fails.
func blockDir(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.RemoveAll(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("not a directory"), 0o600))
}

// errSaveFailed is the error failSaveConfig's saves return. It reads like a
// failed config.Save backup and wraps errInjected.
var errSaveFailed = fmt.Errorf("disk full writing the aviary.yaml backup: %w", errInjected)

// failSaveConfig makes every config save after the first skip saves fail with
// errSaveFailed.
func failSaveConfig(t *testing.T, skip int) {
	t.Helper()
	save := saveConfig
	calls := 0
	stubSeam(t, &saveConfig, func(path string, cfg *config.Config) error {
		calls++
		if calls <= skip {
			return save(path, cfg)
		}
		return errSaveFailed
	})
}

// blockConfigBackups makes the real config.Save fail by putting a file where
// its backups directory goes. Use failSaveConfig instead unless the save
// happens inside the config package, such as config.SetTaskSummary, where the
// saveConfig seam cannot reach it.
func blockConfigBackups(t *testing.T) {
	t.Helper()
	blockDir(t, filepath.Join(filepath.Dir(config.DefaultPath()), "backups"))
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func TestResolveAgentIdentityWithoutAgentsDir(t *testing.T) {
	useTempStore(t)
	require.NoError(t, os.RemoveAll(filepath.Join(store.DataDir(), store.DirAgents)))

	id, name, err := resolveAgentIdentity(" Bot ")
	require.NoError(t, err)
	assert.Equal(t, "Bot", id, "a missing agents directory keeps the name as given")
	assert.Equal(t, "Bot", name)

	_, err = loadSessionByID("  ", "main")
	assert.EqualError(t, err, "agent is required")
}

func TestResolveConfiguredAgentWithoutManager(t *testing.T) {
	useInProcessDispatch(t, &Deps{})
	_, err := resolveConfiguredAgent("bot")
	assert.ErrorContains(t, err, "agent manager not initialized")
}

func TestResolveAgentRunWorkdirThroughFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	_, err := resolveAgentRunWorkdir(file)
	assert.ErrorContains(t, err, "is not a directory")

	// A path that goes through a file cannot be resolved at all.
	_, err = resolveAgentRunWorkdir(filepath.Join(file, "sub"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "workdir")
}

func TestValidateTaskScheduleRejectsBadCron(t *testing.T) {
	assert.ErrorContains(t, validateTaskSchedule("not a cron"), `invalid schedule "not a cron"`)
	assert.NoError(t, validateTaskSchedule("0 * * * *"))
}

func TestDefaultScheduledTaskRouteUnknownAgentInChannel(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot"}}}
	ctx := agent.WithChannelSession(context.Background(), "slack", "main", "C1")
	assert.Empty(t, defaultScheduledTaskRoute(ctx, cfg, "ghost"))
}

func TestCurrentRestartStatusWithoutServer(t *testing.T) {
	useInProcessDispatch(t, &Deps{})
	st := currentRestartStatus()
	assert.Equal(t, saferestart.PhaseIdle, st.Phase)
}

func TestAgentRunStoppedResultKeepsPartialReply(t *testing.T) {
	res := agentRunStoppedResult("half a reply")
	require.True(t, res.IsError)
	assert.Equal(t, "half a reply\n\nagent run stopped", res.Content[0].(*sdkmcp.TextContent).Text)

	res = agentRunStoppedResult("  ")
	assert.Equal(t, "agent run stopped", res.Content[0].(*sdkmcp.TextContent).Text)
}

func TestModelArgKeepsUnparsableValueWhole(t *testing.T) {
	assert.Equal(t, config.Models("a/b*x"), modelArg("a/b*x"))
	assert.Equal(t, config.Models("a/b", "c/d"), modelArg("a/b, c/d"))
}

func TestProjectTaskCompileNoteForUncompiledTask(t *testing.T) {
	off := false
	setupSchedulerDeps(t, &config.Config{Agents: []config.AgentConfig{{
		Name:  "bot",
		Model: config.Models("test/x"),
		Tasks: []config.TaskConfig{{Name: "t", Prompt: "do it", Schedule: "0 * * * *", Precompile: &off}},
	}}})
	assert.Equal(t, " Its prompt is not deterministic, so runs use the model.", projectTaskCompileNote(context.Background(), "bot", "t"))
}

// ── Agent tools ───────────────────────────────────────────────────────────────

func TestAgentRunSessionErrors(t *testing.T) {
	d := tcSetup(t, botConfig())

	// A session of an agent the manager does not run.
	_, err := agent.NewSessionManager().GetOrCreateNamed("ghost", "main")
	require.NoError(t, err)
	out := tcCall(t, d, "agent_run", map[string]any{"name": "ghost", "session_id": "main", "message": "hi"})
	assert.Contains(t, out, `agent "ghost" not found`)

	// The session cannot be created when the sessions directory is a file.
	blockDir(t, filepath.Join(store.AgentDir("bot"), "sessions"))
	out = tcCall(t, d, "agent_run", map[string]any{"name": "bot", "session": "fresh", "message": "hi"})
	assert.Contains(t, out, "initializing session")
	out = tcCall(t, d, "agent_run_script", map[string]any{"agent": "bot", "session": "fresh", "script": "return 1"})
	assert.Contains(t, out, "initializing session")
}

func TestAgentRunReplyTo(t *testing.T) {
	d, _ := tcSetupModelAgent(t)
	out := tcCall(t, d, "agent_run", map[string]any{"name": "bot", "message": "first"})
	require.Equal(t, "hello world", out)

	sess, err := agent.NewSessionManager().Load("bot", "main")
	require.NoError(t, err)
	lines, err := store.ReadJSONL[map[string]any](store.SessionPath("bot", sess.ID))
	require.NoError(t, err)
	var userMessageID string
	for _, line := range lines {
		if line["role"] == "user" {
			userMessageID, _ = line["id"].(string)
		}
	}
	require.NotEmpty(t, userMessageID)

	out = tcCall(t, d, "agent_run", map[string]any{"name": "bot", "message": "again", "reply_to": userMessageID})
	assert.Equal(t, "hello world", out)
}

func TestAgentAddUpdateValidationAndWriteErrors(t *testing.T) {
	d := tcSetup(t, botConfig())

	assert.Contains(t, tcCall(t, d, "agent_add", map[string]any{"name": "new", "model": "a/b*x"}), "model:")
	assert.Contains(t, tcCall(t, d, "agent_add", map[string]any{"name": "new", "model": "a/b", "model_balance": "sideways"}), "sideways")
	assert.Contains(t, tcCall(t, d, "agent_update", map[string]any{"name": "bot", "model": "a/b*x"}), "model:")
	assert.Contains(t, tcCall(t, d, "agent_update", map[string]any{"name": "bot", "model_balance": "sideways"}), "sideways")

	out := tcCall(t, d, "agent_update", map[string]any{"name": "bot", "model": "a/b, c/d", "model_balance": " random "})
	assert.Equal(t, `agent "bot" updated`, out)
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "random", cfg.Agents[0].ModelBalance)

	syncErr := func(string) error { return errInjected }
	stubSeam(t, &syncAgentTemplate, syncErr)
	assert.Contains(t, tcCall(t, d, "agent_add", map[string]any{"name": "new", "model": "a/b"}), errInjected.Error())
	assert.Contains(t, tcCall(t, d, "agent_template_sync", map[string]any{"agent": "bot"}), errInjected.Error())

	failSaveConfig(t, 0)
	assert.Contains(t, tcCall(t, d, "agent_add", map[string]any{"name": "other", "model": "a/b"}), errInjected.Error())
	assert.Contains(t, tcCall(t, d, "agent_update", map[string]any{"name": "bot", "model": "a/b"}), errInjected.Error())
	assert.Contains(t, tcCall(t, d, "agent_delete", map[string]any{"name": "bot"}), errInjected.Error())
}

func TestAgentTemplateSyncCorruptConfig(t *testing.T) {
	d := tcSetup(t, botConfig())
	tcCorruptConfig(t)
	out := tcCall(t, d, "agent_template_sync", map[string]any{"agent": "bot"})
	assert.Contains(t, out, "parsing config")
}

func TestAgentDeleteReleaseError(t *testing.T) {
	d := tcSetup(t, botConfig())
	stubSeam(t, &releaseAgent, func(config.AgentConfig, bool) error { return errInjected })
	out := tcCall(t, d, "agent_delete", map[string]any{"name": "bot", "delete_data": true})
	assert.Contains(t, out, `agent "bot" deregistered, but its data was not deleted`)
}

// ── Session tools ─────────────────────────────────────────────────────────────

func TestSessionToolsRequireAgent(t *testing.T) {
	d := tcSetup(t, botConfig())
	for _, tool := range []string{"session_messages", "session_remove", "session_clear", "session_rename", "session_turn"} {
		args := map[string]any{"agent": " ", "session_id": "main"}
		if tool == "session_rename" {
			args["name"] = "x"
		}
		out := tcCall(t, d, tool, args)
		assert.Contains(t, out, "agent is required", tool)
	}
}

func TestSessionStopByUnknownName(t *testing.T) {
	d := tcSetup(t, botConfig())
	// "main" has no file yet, so it resolves to itself with no active work.
	out := tcCall(t, d, "session_stop", map[string]any{"agent": "bot", "session": "main"})
	assert.Contains(t, out, "has no active work")
}

func TestSessionMessagesUnreadableSession(t *testing.T) {
	d := tcSetup(t, botConfig())
	// A directory in place of the session file cannot be read as JSONL.
	require.NoError(t, os.MkdirAll(store.SessionPath("bot", "broken"), 0o700))
	out := tcCall(t, d, "session_messages", map[string]any{"agent": "bot", "session_id": "broken"})
	assert.Contains(t, out, "reading ")
}

func TestSessionListAndCreateStoreErrors(t *testing.T) {
	d := tcSetup(t, botConfig())
	blockDir(t, filepath.Join(store.AgentDir("bot"), "sessions"))
	assert.Contains(t, tcCall(t, d, "session_list", map[string]any{"agent": "bot"}), "creating session")
	assert.Contains(t, tcCall(t, d, "session_create", map[string]any{"agent": "bot"}), "creating session")
}

func TestSessionListPutsMainFirst(t *testing.T) {
	d := tcSetup(t, botConfig())
	sm := agent.NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "main")
	require.NoError(t, err)
	time.Sleep(10 * time.Millisecond)
	other, err := sm.CreateWithName("bot", "later")
	require.NoError(t, err)

	var listed []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	out := tcCall(t, d, "session_list", map[string]any{"agent": "bot"})
	require.NoError(t, json.Unmarshal([]byte(out), &listed), out)
	require.Len(t, listed, 2)
	assert.Equal(t, "main", listed[0].ID, "main is listed first")
	assert.Equal(t, "main", listed[0].Name)
	assert.Equal(t, other.ID, listed[1].ID)
}

// ── Job tools ─────────────────────────────────────────────────────────────────

func TestJobToolsUnreadableJobsDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows reports reading a file as a directory as not existing,
		// which the job store treats as an empty directory.
		t.Skip("a file in place of the jobs directory reads as missing on Windows")
	}
	d := tcSetup(t, botConfig())
	blockDir(t, filepath.Join(store.AgentDir("bot"), "jobs"))
	for tool, args := range map[string]map[string]any{
		"job_list":  {},
		"job_query": {},
		"job_stop":  {"id": "j1"},
		"task_stop": {"name": "t"},
	} {
		out := tcCall(t, d, tool, args)
		assert.Contains(t, out, "reading directory", tool)
	}
}

// ── Browser, channel and auth tools ───────────────────────────────────────────

func TestBrowserResizeWithoutManager(t *testing.T) {
	d := useInProcessDispatch(t, &Deps{})
	out := tcCall(t, d, "browser_resize", map[string]any{"tab_id": "t", "width": 800, "height": 600})
	assert.Contains(t, out, "browser manager not initialized")
}

func TestChannelSendFileArguments(t *testing.T) {
	d := tcSetup(t, botConfig())
	assert.Contains(t, tcCall(t, d, "channel_send_file", map[string]any{"file_path": ""}), "file_path is required")

	file := filepath.Join(t.TempDir(), "pic.png")
	require.NoError(t, os.WriteFile(file, []byte("\x89PNG\r\n\x1a\n"), 0o600))
	blockDir(t, filepath.Join(store.AgentDir("bot"), "sessions"))
	ctx := agent.WithSessionAgentID(agent.WithSessionID(context.Background(), "s1"), "bot")
	out := tcCallCtx(ctx, t, d, "channel_send_file", map[string]any{"file_path": file})
	assert.Contains(t, out, "persisting session media")
}

func TestAuthToolsUnreadableStore(t *testing.T) {
	d := useInProcessDispatch(t, &Deps{})
	useTempStore(t)
	require.NoError(t, os.MkdirAll(filepath.Join(store.SubDir(store.DirAuth), "credentials.json"), 0o700))

	assert.Contains(t, tcCall(t, d, "auth_list", nil), "reading auth file")
	out := tcCall(t, d, "models_list", map[string]any{"provider": "vllm", "base_uri": "http://127.0.0.1:1", "auth": "auth:vllm:key"})
	assert.Contains(t, out, "reading auth file")
}

// ── Server tools ──────────────────────────────────────────────────────────────

func TestConfigSaveWithCorruptPreviousConfig(t *testing.T) {
	d := tcSetup(t, botConfig())
	tcCorruptConfig(t)
	out := tcCall(t, d, "config_save", map[string]any{"config": `{"agents":[{"name":"bot","model":"anthropic/claude-sonnet-5-5"}]}`})
	assert.Equal(t, "config saved", out)
}

func TestConfigSaveFollowUpErrors(t *testing.T) {
	saved := `{"agents":[{"name":"bot","model":"anthropic/claude-sonnet-5-5"}]}`
	failing := func(*config.Config, *config.Config) error { return errInjected }
	failingRename := func(*config.Config, *config.Config, []store.AgentRename) error { return errInjected }
	cases := map[string]func(t *testing.T){
		"save":      func(t *testing.T) { failSaveConfig(t, 0) },
		"rename":    func(t *testing.T) { stubSeam(t, &renameMatchingAgentDirs, failingRename) },
		"templates": func(t *testing.T) { stubSeam(t, &ensureNewAgentTemplates, failing) },
		"channels": func(t *testing.T) {
			stubSeam(t, &updateChannelMetadata, func(*config.Config, *config.Config, time.Time) error { return errInjected })
		},
		"rekey": func(t *testing.T) { stubSeam(t, &rekeyChannelSessions, failing) },
	}
	for name, stub := range cases {
		t.Run(name, func(t *testing.T) {
			d := tcSetup(t, botConfig())
			stub(t)
			assert.Contains(t, tcCall(t, d, "config_save", map[string]any{"config": saved}), errInjected.Error())
		})
	}
}

func TestConfigSaveSyncFileTasksError(t *testing.T) {
	d := tcSetup(t, botConfig())
	prev, _, _ := fileTaskConfig(t, "filed")
	require.NoError(t, config.Save("", prev))
	stubDeleteAgentFile(t, func(string, string) error { return errInjected })
	out := tcCall(t, d, "config_save", map[string]any{"config": `{"agents":[{"name":"bot","model":"anthropic/claude-sonnet-5-5"}]}`})
	assert.Contains(t, out, errInjected.Error())
}

func TestConfigSaveReleaseRemovedError(t *testing.T) {
	d := tcSetup(t, &config.Config{Agents: []config.AgentConfig{
		{Name: "bot", Model: config.Models("test/x")},
		{Name: "gone", Model: config.Models("test/x")},
	}})
	stubSeam(t, &releaseAgent, func(config.AgentConfig, bool) error { return errInjected })
	out := tcCall(t, d, "config_save", map[string]any{"config": `{"agents":[{"name":"bot","model":"anthropic/claude-sonnet-5-5"}]}`})
	assert.Contains(t, out, "removed objects' data was not released")
}

func TestModelsListCorruptConfig(t *testing.T) {
	d := tcSetup(t, botConfig())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"served-model"}]}`))
	}))
	t.Cleanup(srv.Close)
	tcCorruptConfig(t)
	// An unreadable config still lists an endpoint provider's models from
	// the base URI given.
	out := tcCall(t, d, "models_list", map[string]any{"provider": "vllm", "base_uri": srv.URL + "/v1"})
	assert.Contains(t, out, "served-model")
}

func TestUsageQueryUnreadableLog(t *testing.T) {
	d := tcSetup(t, botConfig())
	require.NoError(t, os.RemoveAll(store.UsagePath()))
	require.NoError(t, os.MkdirAll(store.UsagePath(), 0o700))
	out := tcCall(t, d, "usage_query", map[string]any{"start": "2026-01-01", "end": "2026-01-02"})
	assert.Contains(t, out, "reading usage log")
}

// ── Task tools ────────────────────────────────────────────────────────────────

func TestScheduleTaskRejectsUnknownTriggerType(t *testing.T) {
	tcSetup(t, botConfig())
	_, _, err := scheduleTask(context.Background(), nil, taskScheduleArgs{Agent: "bot", Content: "run", TriggerType: "banana"})
	assert.ErrorContains(t, err, `invalid trigger_type "banana"`)
}

func TestScheduleTaskSaveError(t *testing.T) {
	d := tcSetup(t, botConfig())
	stubSeam(t, &saveTaskFile, func(string, config.TaskConfig) (string, error) { return "", errInjected })
	out := tcCall(t, d, "task_schedule", map[string]any{"agent": "bot", "name": "hourly", "content": "run", "schedule": "0 * * * *", "precompile": false})
	assert.Contains(t, out, errInjected.Error())
}

func TestRenameTaskErrors(t *testing.T) {
	fileCfg := func(t *testing.T) *Dispatcher {
		d := tcSetup(t, botConfig())
		_, _, _ = fileTaskConfig(t, "filed")
		require.NoError(t, reloadTaskConfig())
		return d
	}
	inlineCfg := func(t *testing.T) *Dispatcher {
		return tcSetup(t, &config.Config{Agents: []config.AgentConfig{{
			Name:  "bot",
			Model: config.Models("test/x"),
			Tasks: []config.TaskConfig{{Name: "inline", Prompt: "do it", Schedule: "0 * * * *"}},
		}}})
	}
	renameErr := func(string, string, string) error { return errInjected }
	failing := func(*config.Config, *config.Config) error { return errInjected }

	t.Run("file session", func(t *testing.T) {
		d := fileCfg(t)
		stubSeam(t, &renameTaskSession, renameErr)
		out := tcCall(t, d, "config_task_rename", map[string]any{"agent": "bot", "task": "filed", "new_name": "moved"})
		assert.Contains(t, out, "moving task session")
	})
	t.Run("file write", func(t *testing.T) {
		d := fileCfg(t)
		stubSeam(t, &saveTaskFile, func(string, config.TaskConfig) (string, error) { return "", errInjected })
		out := tcCall(t, d, "config_task_rename", map[string]any{"agent": "bot", "task": "filed", "new_name": "moved"})
		assert.Contains(t, out, "writing renamed task file")
	})
	t.Run("inline session", func(t *testing.T) {
		d := inlineCfg(t)
		stubSeam(t, &renameTaskSession, renameErr)
		out := tcCall(t, d, "config_task_rename", map[string]any{"agent": "bot", "task": "inline", "new_name": "moved"})
		assert.Contains(t, out, "moving task session")
	})
	t.Run("inline save", func(t *testing.T) {
		d := inlineCfg(t)
		failSaveConfig(t, 0)
		out := tcCall(t, d, "config_task_rename", map[string]any{"agent": "bot", "task": "inline", "new_name": "moved"})
		assert.Contains(t, out, errInjected.Error())
	})
	t.Run("inline follow-up", func(t *testing.T) {
		d := inlineCfg(t)
		stubSeam(t, &renameMatchingAgentDirs, func(*config.Config, *config.Config, []store.AgentRename) error { return errInjected })
		out := tcCall(t, d, "config_task_rename", map[string]any{"agent": "bot", "task": "inline", "new_name": "moved"})
		assert.Contains(t, out, errInjected.Error())
	})
}

func TestApplySavedAgentChangesErrors(t *testing.T) {
	useTempStore(t)
	prev, cfg := botConfig(), botConfig()
	failing := func(*config.Config, *config.Config) error { return errInjected }

	stubSeam(t, &ensureNewAgentTemplates, failing)
	assert.ErrorIs(t, applySavedAgentChanges(prev, cfg, nil), errInjected)

	stubSeam(t, &ensureNewAgentTemplates, func(*config.Config, *config.Config) error { return nil })
	stubSeam(t, &updateChannelMetadata, func(*config.Config, *config.Config, time.Time) error { return errInjected })
	assert.ErrorIs(t, applySavedAgentChanges(prev, cfg, nil), errInjected)
}

func TestFindTaskFileSkipsOtherEntries(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub.md"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.md"), []byte("---\nname: [\n---\n"), 0o600))
	path, err := config.SaveMarkdownTask(dir, config.TaskConfig{Name: "real", Prompt: "p", Schedule: "0 * * * *"})
	require.NoError(t, err)

	got, tc := findTaskFile(dir, "real")
	assert.Equal(t, path, got)
	assert.Equal(t, "real", tc.Name)

	got, _ = findTaskFile(dir, "absent")
	assert.Empty(t, got)
	got, _ = findTaskFile(filepath.Join(dir, "missing"), "real")
	assert.Empty(t, got)
}

// ── Reload after a write ──────────────────────────────────────────────────────

func TestConfigSaveReloadError(t *testing.T) {
	d := tcSetup(t, botConfig())
	stubSeam(t, &saveConfig, func(string, *config.Config) error {
		tcCorruptConfig(t) // the reload that follows the write fails
		return nil
	})
	out := tcCall(t, d, "config_save", map[string]any{"config": `{"agents":[{"name":"bot","model":"anthropic/claude-sonnet-5-5"}]}`})
	assert.Contains(t, out, "yaml")
}

func TestScheduleTaskReloadError(t *testing.T) {
	d := tcSetup(t, botConfig())
	stubSeam(t, &saveTaskFile, func(string, config.TaskConfig) (string, error) {
		tcCorruptConfig(t) // the reload that follows the write fails
		return "", nil
	})
	out := tcCall(t, d, "task_schedule", map[string]any{"agent": "bot", "name": "hourly", "content": "run", "schedule": "0 * * * *", "precompile": false})
	assert.Contains(t, out, "yaml")
}

func TestRenameFileTaskReloadError(t *testing.T) {
	d := tcSetup(t, botConfig())
	_, _, path := fileTaskConfig(t, "filed")
	require.NoError(t, reloadTaskConfig())
	stubSeam(t, &saveTaskFile, func(string, config.TaskConfig) (string, error) {
		tcCorruptConfig(t) // the reload that follows the write fails
		return path, nil
	})
	out := tcCall(t, d, "config_task_rename", map[string]any{"agent": "bot", "task": "filed", "new_name": "moved"})
	assert.Contains(t, out, "yaml")
}
