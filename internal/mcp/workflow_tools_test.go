package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/testenv"
)

// addTeamChannel gives the test agent "bot" the Slack channel "Team".
func addTeamChannel(t *testing.T) {
	t.Helper()
	cfg, err := config.Load("")
	require.NoError(t, err)
	cfg.Agents[0].Channels = []config.ChannelConfig{{Type: "slack", ID: "team", Name: "Team"}}
	require.NoError(t, config.Save("", cfg))
	require.NoError(t, reloadTaskConfig())
}

func TestWorkflowLifecycleThroughTaskTools(t *testing.T) {
	d, s := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	out, err := d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "triage", "content": "Triage the crash.",
		"trigger": "message", "channel": "team", "entry": "C1", "match": "*crash*", "target": "reply",
	})
	require.NoError(t, err)
	assert.Contains(t, out, `Workflow "triage" created`)

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	task := cfg.Agents[0].Tasks[0]
	assert.True(t, task.IsWorkflow())
	assert.Equal(t, "Team", task.Channel, "stored by the channel's name")
	assert.Equal(t, "C1", task.Entry)
	assert.Equal(t, "*crash*", task.Match)
	assert.Equal(t, "reply", task.Target)

	var listed []domain.ScheduledTask
	raw, err := d.CallTool(ctx, "task_list", map[string]any{})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(raw), &listed))
	require.Len(t, listed, 1)
	assert.Equal(t, domain.TriggerTypeMessage, listed[0].TriggerType)

	cc := cfg.Agents[0].Channels[0]
	assert.Len(t, s.MatchWorkflows("bot", cc, "C1", "crash"), 1)

	// Pause, then resume.
	_, err = d.CallTool(ctx, "task_update", map[string]any{"name": "bot/triage", "enabled": false})
	require.NoError(t, err)
	assert.Empty(t, s.MatchWorkflows("bot", cc, "C1", "crash"))
	_, err = d.CallTool(ctx, "task_update", map[string]any{"name": "bot/triage", "enabled": true, "match": ""})
	require.NoError(t, err)
	assert.Len(t, s.MatchWorkflows("bot", cc, "C1", "anything"), 1, "an empty match takes every message")

	// Run now goes through the same queue.
	_, err = d.CallTool(ctx, "task_run", map[string]any{"name": "bot/triage"})
	require.NoError(t, err)

	_, err = d.CallTool(ctx, "task_delete", map[string]any{"name": "bot/triage"})
	require.NoError(t, err)
	assert.Empty(t, s.MatchWorkflows("bot", cc, "C1", "crash"))
}

func TestWorkflowSharingAFilenameKeepsOtherTasks(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	_, err := d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "report-x", "schedule": "0 4 * * *", "content": "sched first", "precompile": false,
	})
	require.NoError(t, err)
	out, err := d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "Report X", "trigger": "message", "channel": "Team", "content": "wf", "precompile": false,
	})
	require.NoError(t, err)
	assert.Contains(t, out, `Workflow "Report X" created`)
	// Updating the workflow writes its own file, not the scheduled task's.
	out, err = d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "Report X", "trigger": "message", "channel": "Team", "content": "wf updated", "precompile": false,
	})
	require.NoError(t, err)
	assert.Contains(t, out, `Workflow "Report X" updated`)

	// Renaming a workflow to a case variant of another keeps both.
	_, err = d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "triage", "trigger": "message", "channel": "Team", "content": "triage", "precompile": false,
	})
	require.NoError(t, err)
	_, err = d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "spaced name", "trigger": "message", "channel": "Team", "content": "spaced", "precompile": false,
	})
	require.NoError(t, err)
	_, err = d.CallTool(ctx, "config_task_rename", map[string]any{"agent": "bot", "task": "spaced name", "new_name": "TRIAGE"})
	require.NoError(t, err)

	cfg, err := config.Load("")
	require.NoError(t, err)
	prompts := map[string]string{}
	for _, task := range cfg.Agents[0].Tasks {
		prompts[task.Name] = task.Prompt
	}
	assert.Equal(t, map[string]string{
		"report-x": "sched first",
		"Report X": "wf updated",
		"triage":   "triage",
		"TRIAGE":   "spaced",
	}, prompts)
}

func TestWorkflowToolValidation(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "content": "x", "trigger": "message", "channel": "nope",
	})), `no channel named "nope"`)
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "content": "x", "trigger": "message", "channel": "Team", "schedule": "* * * * *",
	})), "take no schedule")
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "content": "x", "every": "1h", "match": "*",
	})), "only supported for workflows")
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "content": "x", "every": "1h", "target": "reply", "precompile": false,
	})), "only workflows can reply")
}

func TestWorkflowPreviewAndEntries(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSessionWithSender("bot", sess.ID, domain.MessageRoleUser, "the app crashed", domain.NewMessageSender("U1", "Alice", true)))
	require.NoError(t, agent.AppendMessageToSessionWithSender("bot", sess.ID, domain.MessageRoleUser, "all good", domain.NewMessageSender("U2", "U2", true)))
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleAssistant, "crash noted"))

	raw, err := d.CallTool(ctx, "workflow_entries", map[string]any{"agent": "bot", "channel": "Team"})
	require.NoError(t, err)
	var entries []workflowEntry
	require.NoError(t, json.Unmarshal([]byte(raw), &entries))
	require.Len(t, entries, 1)
	assert.Equal(t, "C1", entries[0].Entry)

	raw, err = d.CallTool(ctx, "workflow_preview", map[string]any{"agent": "bot", "channel": "Team", "entry": "C1", "match": "*crash*"})
	require.NoError(t, err)
	var msgs []workflowPreviewMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &msgs))
	require.Len(t, msgs, 2, "the agent's own messages are left out")
	assert.True(t, msgs[0].Matches)
	assert.Equal(t, "Alice", msgs[0].Sender)
	assert.False(t, msgs[1].Matches)
	assert.Empty(t, msgs[1].Sender, "raw IDs are not shown as names")
}

func TestChannelRemoveDeletesItsWorkflows(t *testing.T) {
	d, s := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()
	_, err := d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "triage", "content": "x", "trigger": "message", "channel": "Team",
	})
	require.NoError(t, err)

	_, err = d.CallTool(ctx, "channel_rename", map[string]any{"agent": "bot", "channel": "Team", "new_name": "Ops"})
	require.NoError(t, err)
	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	assert.Equal(t, "Ops", cfg.Agents[0].Tasks[0].Channel, "the workflow follows the rename")

	out, err := d.CallTool(ctx, "channel_remove", map[string]any{"agent": "bot", "channel": "Ops", "delete_data": true})
	require.NoError(t, err)
	// The dispatcher returns a failed tool's error as text.
	require.Equal(t, `channel "Ops" removed; its sessions were deleted`, out)
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks)
	assert.Empty(t, s.ListTasks())
}

// compileWaitTimeout bounds how long a test waits on a background compile,
// so a stuck compile fails the test instead of the package's timeout.
const compileWaitTimeout = time.Minute

// waitBackgroundCompiles waits for background compiles to finish, failing t
// after compileWaitTimeout.
func waitBackgroundCompiles(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		backgroundCompiles.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(compileWaitTimeout):
		require.FailNow(t, "background compiles did not finish")
	}
}

// TestChannelChangeDuringCompileSticks covers a channel renamed or removed
// while its workflow compiles: the finished compile must not write back the
// workflow it read beforehand (#2537).
func TestChannelChangeDuringCompileSticks(t *testing.T) {
	setup := func(t *testing.T) (*Dispatcher, func()) {
		started, finish := make(chan struct{}), make(chan struct{})
		release := sync.OnceFunc(func() { close(finish) })
		d := setupTaskScheduleCompile(t, workflowCompileConfig(), func(context.Context, string, string, string, bool) (*compiledTaskResult, error) {
			close(started)
			<-finish
			return &compiledTaskResult{Type: "script", Script: "print(1)"}, nil
		})
		t.Cleanup(release)
		out, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
			"agent": "bot", "name": "triage", "content": "x", "trigger": "message", "channel": "Team",
		})
		require.NoError(t, err)
		require.Contains(t, out, "Precompiling")
		select {
		case <-started:
		case <-time.After(compileWaitTimeout):
			require.FailNow(t, "the workflow's background compile never reached the compiler")
		}
		return d, func() {
			release()
			waitBackgroundCompiles(t)
		}
	}

	t.Run("removed", func(t *testing.T) {
		d, finishCompile := setup(t)
		out, err := d.CallTool(context.Background(), "channel_remove", map[string]any{"agent": "bot", "channel": "Team", "delete_data": true})
		require.NoError(t, err)
		require.Contains(t, out, `channel "Team" removed`)
		finishCompile()
		cfg, err := config.Load("")
		require.NoError(t, err)
		assert.Empty(t, cfg.Agents[0].Tasks)
		assert.Empty(t, GetDeps().Scheduler.ListTasks())
	})

	t.Run("renamed", func(t *testing.T) {
		d, finishCompile := setup(t)
		out, err := d.CallTool(context.Background(), "channel_rename", map[string]any{"agent": "bot", "channel": "Team", "new_name": "Ops"})
		require.NoError(t, err)
		require.Contains(t, out, `renamed to "Ops"`)
		finishCompile()
		task := loadedTask(t, "triage")
		assert.Equal(t, "Ops", task.Channel)
		assert.Equal(t, "print(1)", task.Compiled, "the script is still saved")
	})

	t.Run("prompt edited", func(t *testing.T) {
		_, finishCompile := setup(t)
		_, agentCfg, task, err := findConfiguredTask("bot", "triage")
		require.NoError(t, err)
		task.Prompt = "y"
		require.NoError(t, saveConfiguredTask(agentCfg, task))
		finishCompile()
		task = loadedTask(t, "triage")
		assert.Equal(t, "y", task.Prompt)
		assert.Empty(t, task.Compiled, "the old prompt's script is dropped")
	})
}

// TestChannelRemoveReportsUndeletableWorkflow checks that a workflow file that
// cannot be deleted fails the removal instead of outliving its channel.
func TestChannelRemoveReportsUndeletableWorkflow(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	a := cfpAgent(t, cfpLoadConfig(t), "bot")
	path := cfpWriteTaskFile(t, a, "flow.md", "---\nname: flow\ntrigger: message\nchannel: Team\n---\nDo it\n")
	if runtime.GOOS == "windows" {
		// os.Open does not share deletion.
		f, err := os.Open(path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = f.Close() })
	} else {
		testenv.Chmod(t, 0o500, filepath.Dir(path))
	}

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "channel_remove", map[string]any{
		"agent": "bot", "channel": "Team", "delete_data": true,
	})), `deleting workflow "flow"`)
	assert.Len(t, cfpAgent(t, cfpLoadConfig(t), "bot").Channels, 1, "the channel stays, so the removal can be retried")
}

func TestSessionEntry(t *testing.T) {
	cc := config.ChannelConfig{Type: "slack", ID: "team", Name: "Team"}
	tests := []struct {
		name, session, want string
	}{
		{"channel's own session", cc.SessionName(), ""},
		{"another channel type's session", "signal:+15550100", ""},
		{"conversation", "slack:C1", "C1"},
		{"thread in a conversation", "slack:C1:1700000000.0001", "C1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, sessionEntry(cc, tt.session))
		})
	}
}

func TestRecentChannelMessages(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)

	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	for _, msg := range []string{"one", "two", "three"} {
		require.NoError(t, agent.AppendMessageToSessionWithSender("bot", sess.ID, domain.MessageRoleUser, msg, domain.NewMessageSender("U1", "Alice", true)))
	}
	_, a, idx, err := loadChannel("bot", "Team")
	require.NoError(t, err)

	t.Run("keeps the latest limit messages, oldest first", func(t *testing.T) {
		msgs, err := recentChannelMessages(a, idx, "C1", 2)
		require.NoError(t, err)
		require.Len(t, msgs, 2)
		assert.Equal(t, "two", msgs[0].Text)
		assert.Equal(t, "three", msgs[1].Text)
		assert.Equal(t, "C1", msgs[1].Entry)
		assert.Equal(t, "Alice", msgs[1].Sender)
		assert.NotEmpty(t, msgs[1].Timestamp)
	})

	t.Run("returns every message under the limit", func(t *testing.T) {
		msgs, err := recentChannelMessages(a, idx, "", 10)
		require.NoError(t, err)
		assert.Len(t, msgs, 3)
	})

	t.Run("propagates history read errors", func(t *testing.T) {
		msgs, err := recentChannelMessages(a, len(a.Channels), "", 10)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "out of range")
		assert.Nil(t, msgs)
	})
}

func TestWorkflowToolsRejectUnknownChannel(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	for _, tool := range []string{"workflow_preview", "workflow_entries"} {
		assert.Contains(t, toolErrorText(d.CallTool(ctx, tool, map[string]any{"agent": "bot", "channel": "nope"})), `no channel named "nope"`, tool)
	}
}

func TestWorkflowEntriesListsEachConversationOnce(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	sm := agent.NewSessionManager()
	for _, name := range []string{"slack:C1", "slack:C1:1700000000.0001", "slack:C2"} {
		_, err := sm.GetOrCreateNamed("bot", name)
		require.NoError(t, err)
	}

	raw, err := d.CallTool(context.Background(), "workflow_entries", map[string]any{"agent": "bot", "channel": "Team"})
	require.NoError(t, err)
	var entries []workflowEntry
	require.NoError(t, json.Unmarshal([]byte(raw), &entries))
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, e.Entry)
	}
	assert.ElementsMatch(t, []string{"C1", "C2"}, got, "a thread does not repeat its conversation")
}

// workflowArgs is task_schedule's arguments for a workflow on bot's Team
// channel.
func workflowArgs(name, content string) taskScheduleArgs {
	args := taskScheduleArgs{Agent: "bot", Name: name, Content: content}
	args.Trigger = config.TriggerMessage
	args.Channel = "Team"
	return args
}

func TestCreateWorkflowRejections(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	tests := []struct {
		name   string
		modify func(*taskScheduleArgs)
		want   string
	}{
		{"in", func(a *taskScheduleArgs) { a.In = "5m" }, "take no schedule"},
		{"start_at", func(a *taskScheduleArgs) { a.StartAt = "2030-01-01T00:00:00Z" }, "take no schedule"},
		{"every", func(a *taskScheduleArgs) { a.Every = "1h" }, "take no schedule"},
		{"days", func(a *taskScheduleArgs) { a.Days = "mon" }, "take no schedule"},
		{"run_once", func(a *taskScheduleArgs) { a.RunOnce = true }, "take no schedule"},
		{"missed", func(a *taskScheduleArgs) { a.Missed = "skip" }, "take no schedule"},
		{"project type", func(a *taskScheduleArgs) { a.Type = "project" }, "run prompt or script content"},
		{"project set", func(a *taskScheduleArgs) { a.Project = "o/r" }, "only supported for project tasks"},
		{"empty content", func(a *taskScheduleArgs) { a.Content = "   " }, "content is required"},
		{"invalid Lua", func(a *taskScheduleArgs) { a.Type = "script"; a.Content = "this is not ( lua" }, "valid Aviary Lua"},
		{"unknown agent", func(a *taskScheduleArgs) { a.Agent = "ghost" }, "ghost"},
		{"bad target", func(a *taskScheduleArgs) { a.Target = "bogus" }, `invalid target "bogus"`},
		{"bad model_balance", func(a *taskScheduleArgs) { a.ModelBalance = "zigzag" }, `model_balance "zigzag"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := workflowArgs("", "Triage it.")
			tt.modify(&args)
			res, _, err := createWorkflow(args)
			require.Error(t, err)
			assert.Nil(t, res)
			assert.Contains(t, err.Error(), tt.want)
		})
	}

	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks, "no rejected workflow is saved")
}

func TestCreateWorkflowNameClashesWithScheduledTask(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "daily", "content": "Say hi.", "every": "1h", "precompile": false,
	})
	require.NoError(t, err)

	_, _, err = createWorkflow(workflowArgs("daily", "Triage it."))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `already has a scheduled task named "daily"`)

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	assert.False(t, cfg.Agents[0].Tasks[0].IsWorkflow(), "the scheduled task is untouched")
}

func TestCreateWorkflowUpdatesExistingWorkflow(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	off := false

	args := workflowArgs("triage", "Triage it.")
	args.Precompile = &off
	res, _, err := createWorkflow(args)
	require.NoError(t, err)
	assert.Contains(t, resultText(res), `Workflow "triage" created`)

	args = workflowArgs("triage", "Triage it again.")
	args.Precompile = &off
	args.Entry, args.Match = "C1", "*crash*"
	res, _, err = createWorkflow(args)
	require.NoError(t, err)
	out := resultText(res)
	assert.Contains(t, out, `Workflow "triage" updated`)
	assert.Contains(t, out, "messages matching *crash* on channel Team (C1)")
	assert.NotContains(t, out, "Precompiling")

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	assert.Equal(t, "Triage it again.", cfg.Agents[0].Tasks[0].Prompt)
	assert.Equal(t, "C1", cfg.Agents[0].Tasks[0].Entry)
}

func TestCreateWorkflowGeneratesNameAndSavesScript(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)

	args := workflowArgs("", `print("hi")`)
	args.Type = "Script"
	res, _, err := createWorkflow(args)
	require.NoError(t, err)
	assert.Contains(t, resultText(res), "every message on channel Team")

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	task := cfg.Agents[0].Tasks[0]
	assert.NotEmpty(t, task.Name, "a name is generated from the content")
	assert.Equal(t, "script", task.Type)
	assert.True(t, task.IsWorkflow())
}

func TestTaskToolsRejectValuesConfigValidationRejects(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()
	workflow := func(extra map[string]any) map[string]any {
		args := map[string]any{"agent": "bot", "name": "w", "content": "hi", "trigger": "message", "channel": "Team", "precompile": false}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}

	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", workflow(map[string]any{"target": "channel:Nope"}))),
		`target: agent "bot" has no channel named "Nope"`)
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", workflow(map[string]any{"model": "nonsense"}))),
		`model: invalid model "nonsense"`)
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", workflow(map[string]any{"overlap": "bogus"}))),
		`overlap: invalid overlap "bogus"`)
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_schedule", map[string]any{
		"agent": "bot", "name": "s", "content": "hi", "schedule": "0 9 * * *", "target": "channel:Nope", "precompile": false,
	})), `target: agent "bot" has no channel named "Nope"`)
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks, "rejected tasks are not saved")

	_, err = d.CallTool(ctx, "task_schedule", workflow(map[string]any{"target": "channel:Team", "overlap": "skip"}))
	require.NoError(t, err)
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_update", map[string]any{"name": "bot/w", "target": "channel:Nope"})),
		`has no channel named "Nope"`)
	assert.Contains(t, toolErrorText(d.CallTool(ctx, "task_update", map[string]any{"name": "bot/w", "model": "nonsense"})),
		`invalid model "nonsense"`)
	cfg, err = config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	assert.Equal(t, "channel:Team", cfg.Agents[0].Tasks[0].Target, "a rejected update leaves the task unchanged")
	assert.Equal(t, "skip", cfg.Agents[0].Tasks[0].Overlap)
	for _, issue := range config.Validate(cfg, nil) {
		assert.NotContains(t, issue.Field, "tasks", "what the tools saved still validates")
	}
}

func TestCreateWorkflowSavesModelBalance(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "w-bal", "content": "Triage it.", "trigger": "message", "channel": "Team",
		"model": "ollama/llama3,ollama/qwen3", "model_balance": "random", "precompile": false,
	})
	require.NoError(t, err)

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	assert.Len(t, cfg.Agents[0].Tasks[0].Model, 2)
	assert.Equal(t, config.ModelBalanceRandom, cfg.Agents[0].Tasks[0].ModelBalance)
}

func TestWorkflowPreviewAndActivityClampLimit(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	for i := range 120 {
		require.NoError(t, agent.AppendMessageToSessionWithSender("bot", sess.ID, domain.MessageRoleUser, fmt.Sprintf("message %d", i), domain.NewMessageSender("U1", "Alice", true)))
	}

	raw, err := d.CallTool(ctx, "workflow_preview", map[string]any{"agent": "bot", "channel": "Team", "limit": 150})
	require.NoError(t, err)
	var msgs []workflowPreviewMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &msgs))
	require.Len(t, msgs, 100, "a limit above 100 is clamped, not reset to the default")
	assert.Equal(t, "message 20", msgs[0].Text)
	assert.Equal(t, "message 119", msgs[99].Text)

	raw, err = d.CallTool(ctx, "channel_activity", map[string]any{"agent": "bot", "channel": "Team", "limit": 150})
	require.NoError(t, err)
	var activity channelActivity
	require.NoError(t, json.Unmarshal([]byte(raw), &activity))
	assert.Len(t, activity.Messages, 100)
}

func TestWorkflowToolsReportSessionListErrors(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	stubSeam(t, &channelSessions, func(config.AgentConfig, int) ([]*domain.Session, error) {
		return nil, errors.New("sessions unreadable")
	})

	for _, tool := range []string{"workflow_preview", "workflow_entries"} {
		assert.Contains(t, toolError(t, d, tool, map[string]any{"agent": "bot", "channel": "Team"}), "sessions unreadable", tool)
	}
}

func TestCreateWorkflowReportsSaveError(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	stubSeam(t, &saveTaskFile, func(string, config.TaskConfig) (string, error) {
		return "", errors.New("disk full")
	})

	res, _, err := createWorkflow(workflowArgs("triage", "Triage it."))
	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "disk full")

	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks, "a workflow that failed to save is not configured")
}

func TestCreateWorkflowReportsReloadError(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	save := saveTaskFile
	stubSeam(t, &saveTaskFile, func(dir string, task config.TaskConfig) (string, error) {
		path, err := save(dir, task)
		// Breaking the config after the task is saved makes the reload fail.
		require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("agents: [\n"), 0o600))
		return path, err
	})

	res, _, err := createWorkflow(workflowArgs("triage", "Triage it."))
	require.Error(t, err)
	assert.Nil(t, res)
	_, loadErr := config.Load("")
	require.Error(t, loadErr)
	assert.Equal(t, loadErr.Error(), err.Error(), "the reload's config error is reported")
}
