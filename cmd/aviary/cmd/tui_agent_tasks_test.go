package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/config"
)

// taskFieldIndex returns the task editor row labelled label.
func taskFieldIndex(t *testing.T, m agentMgrModel, label string) int {
	t.Helper()
	for i, l := range m.taskFieldLabels() {
		if l == label {
			return i
		}
	}
	require.FailNow(t, "no task field", "label %q in %v", label, m.taskFieldLabels())
	return -1
}

// setTaskField types value into the task editor row labelled label.
func setTaskField(t *testing.T, m agentMgrModel, label, value string) agentMgrModel {
	t.Helper()
	m.fieldCursor = taskFieldIndex(t, m, label)
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, value)
	require.Equal(t, agentModeTaskEdit, m.mode)
	return m
}

// pressTaskField activates the task editor row labelled label.
func pressTaskField(t *testing.T, m agentMgrModel, label string) agentMgrModel {
	t.Helper()
	m.fieldCursor = taskFieldIndex(t, m, label)
	m, _ = pressKeys(t, m, "enter")
	return m
}

func newTaskEditorModel(t *testing.T) agentMgrModel {
	t.Helper()
	m := newAgentMgrModel(&config.Config{}, "")
	m.isNew = true
	m.draft = config.AgentConfig{Name: "a", Model: config.Models("anthropic/claude-sonnet-5-5")}
	m.mode = agentModeTasks
	m, _ = pressKeys(t, m, "n")
	require.Equal(t, agentModeTaskEdit, m.mode)
	return m
}

func TestAgentMgrTaskEditing(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m.mode = agentModeEditMenu
	m.isNew = true
	m.draft = config.AgentConfig{Name: "a", Model: config.Models("anthropic/claude-sonnet-5-5")}
	m.editCursor = editItemTasks
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, agentModeTasks, m.mode)
	assert.Equal(t, 0, m.taskIdx)
	assert.Contains(t, m.View(), "No tasks configured.")

	m, _ = pressKeys(t, m, "d", "enter")
	assert.Equal(t, agentModeTasks, m.mode)

	m, _ = pressKeys(t, m, "n")
	require.Equal(t, agentModeTaskEdit, m.mode)
	assert.Equal(t, "prompt", m.task.Type)
	assert.Contains(t, m.View(), "Prompt")

	m = setTaskField(t, m, "Name", "daily")
	m = setTaskField(t, m, "Schedule", "0 9 * * *")
	m = setTaskField(t, m, "Prompt", "summarize")
	m = setTaskField(t, m, "Target", "notify")
	m = pressTaskField(t, m, "Save")
	require.Empty(t, m.err)
	assert.Equal(t, agentModeTasks, m.mode)
	require.Len(t, m.draft.Tasks, 1)
	assert.Equal(t, config.TaskConfig{
		Name: "daily", Type: "prompt", Schedule: "0 9 * * *", Prompt: "summarize", Target: "notify",
	}, m.draft.Tasks[0])
	assert.Contains(t, m.View(), "cron 0 9 * * *", "task list summarizes the trigger")
	assert.Equal(t, "1 configured", m.editMenuItems()[editItemTasks][1])

	// A script task uses the Script editor and is summarized by its content.
	m, _ = pressKeys(t, m, "n")
	assert.Equal(t, 1, m.taskIdx)
	m = setTaskField(t, m, "Name", "lua")
	m = setTaskField(t, m, "Type", "script")
	assert.Equal(t, "script", m.task.Type)
	m = setTaskField(t, m, "Script", "print(1)")
	assert.Equal(t, "print(1)", m.task.Prompt)
	m = pressTaskField(t, m, "Save")
	require.Len(t, m.draft.Tasks, 2)
	assert.Contains(t, m.View(), "print(1)")

	// Any unknown type falls back to prompt.
	m, _ = pressKeys(t, m, "enter")
	m = setTaskField(t, m, "Type", "other")
	assert.Equal(t, "prompt", m.task.Type)

	// Back discards edits to an existing task.
	m = setTaskField(t, m, "Name", "renamed")
	m = pressTaskField(t, m, "Back")
	assert.Equal(t, agentModeTasks, m.mode)
	assert.Equal(t, "lua", m.draft.Tasks[1].Name)

	// Navigation clamps, then deleting the last task moves the cursor up.
	m, _ = pressKeys(t, m, "j", "down", "down")
	assert.Equal(t, 1, m.taskIdx)
	m, _ = pressKeys(t, m, "delete")
	require.Len(t, m.draft.Tasks, 1)
	assert.Equal(t, 0, m.taskIdx)
	m, _ = pressKeys(t, m, "k", "d")
	assert.Empty(t, m.draft.Tasks)
}

func TestAgentMgrTaskEditorNavigation(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m.mode = agentModeTaskEdit
	last := len(m.taskFieldLabels()) - 1
	m, _ = pressKeys(t, m, "up", "shift+tab")
	assert.Equal(t, 0, m.fieldCursor)
	for range last + 5 {
		m, _ = pressKeys(t, m, "tab")
	}
	assert.Equal(t, last, m.fieldCursor)
	m, _ = pressKeys(t, m, "k")
	assert.Equal(t, last-1, m.fieldCursor)
	m, _ = pressKeys(t, m, "j", "down")
	assert.Equal(t, last, m.fieldCursor)
}

// TestAgentMgrTaskTextFieldsUseConfigKeys checks every text field of the
// task editor is stored under the YAML key the web UI writes.
func TestAgentMgrTaskTextFieldsUseConfigKeys(t *testing.T) {
	cases := []struct {
		label, input, key string
		want              any
	}{
		{"Name", "nightly", "name", "nightly"},
		{"Type", "project", "type", "project"},
		{"Trigger", "Weekly", "trigger", "weekly"},
		{"Schedule", "0 9 * * *", "schedule", "0 9 * * *"},
		{"Every", "30m", "every", "30m"},
		{"At", "09:00, 17:30", "at", "09:00, 17:30"},
		{"Days", "MON,wed", "days", "mon,wed"},
		{"Start at", "2026-01-01 09:00", "start_at", "2026-01-01 09:00"},
		{"Timezone", "America/New_York", "timezone", "America/New_York"},
		{"Overlap", "skip", "overlap", "skip"},
		{"Missed", "run_once", "missed", "run_once"},
		{"Watch", "*.md", "watch", "*.md"},
		{"Channel", "slack", "channel", "slack"},
		{"Entry", "C123", "entry", "C123"},
		{"Match", "*deploy*", "match", "*deploy*"},
		{"Prompt", "do it", "prompt", "do it"},
		{"Model", "anthropic/claude-sonnet-5-5", "model", "anthropic/claude-sonnet-5-5"},
		{"Project", "aviary", "project", "aviary"},
		{"Notify on finish", "always", "notify_on_finish", "always"},
		{"Target", "notify", "target", "notify"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			m := newTaskEditorModel(t)
			m = setTaskField(t, m, tc.label, tc.input)
			assert.Equal(t, tc.want, taskYAML(t, m.task)[tc.key])
			assert.Contains(t, m.View(), tc.want, "the editor shows the stored value")
		})
	}
}

func TestAgentMgrTaskDefaultsAreOmitted(t *testing.T) {
	m := newTaskEditorModel(t)
	m = setTaskField(t, m, "Overlap", "skip")
	m = setTaskField(t, m, "Overlap", "queue")
	m = setTaskField(t, m, "Missed", "run_once")
	m = setTaskField(t, m, "Missed", "skip")
	m = setTaskField(t, m, "Notify on finish", "never")
	m = setTaskField(t, m, "Notify on finish", "inherit")
	got := taskYAML(t, m.task)
	assert.NotContains(t, got, "overlap")
	assert.NotContains(t, got, "missed")
	assert.NotContains(t, got, "notify_on_finish")
	view := m.View()
	assert.Contains(t, view, "queue")
	assert.Contains(t, view, "inherit")
}

func TestAgentMgrTaskToggles(t *testing.T) {
	m := newTaskEditorModel(t)
	assert.Nil(t, m.task.Enabled)
	m = pressTaskField(t, m, "Enabled")
	require.NotNil(t, m.task.Enabled)
	assert.False(t, *m.task.Enabled)
	assert.Equal(t, false, taskYAML(t, m.task)["enabled"])
	m = pressTaskField(t, m, "Enabled")
	assert.Nil(t, m.task.Enabled, "enabled is the default and is omitted")

	m = pressTaskField(t, m, "Precompile")
	require.NotNil(t, m.task.Precompile)
	assert.True(t, *m.task.Precompile)
	assert.Equal(t, true, taskYAML(t, m.task)["precompile"])
	m = pressTaskField(t, m, "Precompile")
	assert.Nil(t, m.task.Precompile)

	m = pressTaskField(t, m, "Run once")
	assert.True(t, m.task.RunOnce)
	assert.Equal(t, agentModeTaskEdit, m.mode)
}

func TestAgentMgrTaskSaveValidates(t *testing.T) {
	cases := []struct {
		name   string
		fields [][2]string
		want   string
	}{
		{"bad timezone", [][2]string{{"Every", "1h"}, {"Timezone", "Mars/Olympus"}}, "invalid timezone"},
		{"bad duration", [][2]string{{"Every", "soon"}}, "trigger"},
		{"bad overlap", [][2]string{{"Every", "1h"}, {"Overlap", "maybe"}}, "invalid overlap"},
		{"bad trigger", [][2]string{{"Trigger", "hourly"}}, "invalid trigger"},
		{"notify on prompt task", [][2]string{{"Every", "1h"}, {"Notify on finish", "always"}}, "notify_on_finish"},
		{"workflow without channel", [][2]string{{"Trigger", "message"}}, "channel"},
		{"schedule and watch", [][2]string{{"Every", "1h"}, {"Watch", "*.md"}}, "watch"},
		{"project without project", [][2]string{{"Every", "1h"}, {"Type", "project"}}, "project"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTaskEditorModel(t)
			m = setTaskField(t, m, "Name", "job")
			m = setTaskField(t, m, "Prompt", "go")
			for _, f := range tc.fields {
				m = setTaskField(t, m, f[0], f[1])
			}
			m = pressTaskField(t, m, "Save")
			assert.Equal(t, agentModeTaskEdit, m.mode, "an invalid task stays in the editor")
			assert.Contains(t, m.err, tc.want)
			assert.Empty(t, m.draft.Tasks)
			assert.Contains(t, m.View(), m.err)
		})
	}

	// Fixing the value saves the task and clears the error.
	m := newTaskEditorModel(t)
	m = setTaskField(t, m, "Name", "job")
	m = setTaskField(t, m, "Every", "1h")
	m = setTaskField(t, m, "Timezone", "Mars/Olympus")
	m = pressTaskField(t, m, "Save")
	require.NotEmpty(t, m.err)
	m = setTaskField(t, m, "Timezone", "UTC")
	m = pressTaskField(t, m, "Save")
	assert.Empty(t, m.err)
	assert.Equal(t, agentModeTasks, m.mode)
	require.Len(t, m.draft.Tasks, 1)
	assert.Equal(t, "UTC", m.draft.Tasks[0].Timezone)
}

func TestAgentMgrTaskSaveAcceptsWorkflow(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m.isNew = true
	m.draft = config.AgentConfig{
		Name: "a", Model: config.Models("anthropic/claude-sonnet-5-5"),
		Channels: []config.ChannelConfig{{Type: "slack", Name: "team", ID: "bot"}},
	}
	m.mode = agentModeTasks
	m, _ = pressKeys(t, m, "n")
	m = setTaskField(t, m, "Name", "deploy")
	m = setTaskField(t, m, "Trigger", "message")
	m = setTaskField(t, m, "Channel", "team")
	m = setTaskField(t, m, "Match", "*deploy*")
	m = setTaskField(t, m, "Prompt", "deploy it")
	m = setTaskField(t, m, "Target", "reply")
	m = pressTaskField(t, m, "Save")
	require.Empty(t, m.err)
	require.Len(t, m.draft.Tasks, 1)
	assert.Contains(t, m.View(), "on message in team matching *deploy*")
}

func TestTaskSummary(t *testing.T) {
	off := false
	cases := []struct {
		name string
		task config.TaskConfig
		want string
	}{
		{"cron", config.TaskConfig{Schedule: "0 9 * * *", Timezone: "UTC"}, "cron 0 9 * * * (UTC)"},
		{"interval", config.TaskConfig{Every: "30m", Timezone: "UTC"}, "every 30m0s (UTC)"},
		{"daily", config.TaskConfig{Trigger: "daily", At: "09:00", Timezone: "UTC"}, "daily at 09:00 (UTC)"},
		{"weekly", config.TaskConfig{Days: "mon,fri", At: "08:30", Timezone: "UTC"}, "weekly on Mon, Fri at 08:30 (UTC)"},
		{"once", config.TaskConfig{Trigger: "once", StartAt: "2026-01-02 03:04", Timezone: "UTC"}, "once at 2026-01-02 03:04 (UTC)"},
		{"workflow", config.TaskConfig{Trigger: "message", Channel: "team"}, "on message in team"},
		{"watch", config.TaskConfig{Watch: "*.go"}, "watch *.go"},
		{"prompt only", config.TaskConfig{Prompt: "hello"}, "hello"},
		{"empty", config.TaskConfig{}, "(empty)"},
		{"disabled", config.TaskConfig{Every: "1h", Timezone: "UTC", Enabled: &off}, "every 1h0m0s (UTC) (disabled)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, taskSummary(tc.task))
		})
	}
	assert.Contains(t, taskSummary(config.TaskConfig{Every: "soon"}), "invalid trigger")
}

// taskYAML returns task as the map of keys config.Save writes.
func taskYAML(t *testing.T, task config.TaskConfig) map[string]any {
	t.Helper()
	data, err := yaml.Marshal(task)
	require.NoError(t, err)
	out := map[string]any{}
	require.NoError(t, yaml.Unmarshal(data, &out))
	return out
}

// newExistingAgentTasksModel opens the task list of an agent already in the
// config, with two scheduled tasks.
func newExistingAgentTasksModel(t *testing.T) agentMgrModel {
	t.Helper()
	cfg := &config.Config{Agents: []config.AgentConfig{
		{Name: "other", Model: config.Models("anthropic/claude-sonnet-5-5")},
		{Name: "a", Model: config.Models("anthropic/claude-sonnet-5-5"), Tasks: []config.TaskConfig{
			{Name: "first", Every: "1h", Prompt: "one"},
			{Name: "second", Every: "2h", Prompt: "two"},
		}},
	}}
	m := newAgentMgrModel(cfg, "")
	m.beginEdit(1, false)
	m.editCursor = editItemTasks
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, agentModeTasks, m.mode)
	return m
}

func TestAgentMgrTaskListCursorMoves(t *testing.T) {
	m := newExistingAgentTasksModel(t)
	assert.Equal(t, 0, m.taskIdx)
	m, _ = pressKeys(t, m, "j")
	assert.Equal(t, 1, m.taskIdx)
	m, _ = pressKeys(t, m, "k")
	assert.Equal(t, 0, m.taskIdx)
	m, _ = pressKeys(t, m, "down")
	assert.Equal(t, 1, m.taskIdx)
	m, _ = pressKeys(t, m, "up")
	assert.Equal(t, 0, m.taskIdx)
	m, _ = pressKeys(t, m, "esc")
	assert.Equal(t, agentModeEditMenu, m.mode)
}

func TestAgentMgrTaskEditExistingSavesInPlace(t *testing.T) {
	m := newExistingAgentTasksModel(t)
	m, _ = pressKeys(t, m, "j", "enter")
	require.Equal(t, agentModeTaskEdit, m.mode)
	assert.Equal(t, "second", m.task.Name)
	m = setTaskField(t, m, "Model balance", "Random")
	assert.Equal(t, "random", taskYAML(t, m.task)["model_balance"])
	m = pressTaskField(t, m, "Save")
	require.Empty(t, m.err)
	assert.Equal(t, agentModeTasks, m.mode)
	require.Len(t, m.draft.Tasks, 2, "editing replaces the task instead of appending")
	assert.Equal(t, 1, m.taskIdx)
	assert.Equal(t, "random", m.draft.Tasks[1].ModelBalance)
	assert.Equal(t, "first", m.draft.Tasks[0].Name)
}

func TestAgentMgrTaskSaveExistingValidates(t *testing.T) {
	m := newExistingAgentTasksModel(t)
	m, _ = pressKeys(t, m, "j", "enter")

	// A duplicate name is checked against the agent's saved tasks.
	m = setTaskField(t, m, "Name", "first")
	m = pressTaskField(t, m, "Save")
	assert.Equal(t, agentModeTaskEdit, m.mode)
	assert.Contains(t, m.err, "name: duplicate task name")

	// A task-level issue is reported without a field prefix.
	m = setTaskField(t, m, "Name", "second")
	m = setTaskField(t, m, "Channel", "team")
	m = pressTaskField(t, m, "Save")
	assert.Equal(t, agentModeTaskEdit, m.mode)
	assert.Equal(t, "channel, entry and match are only supported for workflows (trigger: message)", m.err)
	assert.Equal(t, "second", m.draft.Tasks[1].Name)
	assert.Empty(t, m.draft.Tasks[1].Channel, "an invalid edit leaves the saved task unchanged")
}

func TestAgentMgrActivateTaskFieldOutOfRange(t *testing.T) {
	m := newTaskEditorModel(t)
	for _, cursor := range []int{-1, len(m.taskFields())} {
		m.fieldCursor = cursor
		next, cmd := m.activateTaskField()
		assert.Nil(t, cmd)
		got := next.(agentMgrModel)
		assert.Equal(t, agentModeTaskEdit, got.mode)
		assert.Equal(t, m.task, got.task)
	}
}

func TestAgentMgrTaskTargetHintListsEveryTarget(t *testing.T) {
	m := newTaskEditorModel(t)
	hint := m.taskFields()[taskFieldIndex(t, m, "Target")].placeholder
	for _, f := range config.TaskTargetForms {
		assert.Contains(t, hint, f.Form)
	}
	for _, want := range []string{"silent", "reply", "codeloop:", "notify?failures"} {
		assert.Contains(t, hint, want)
	}
}
