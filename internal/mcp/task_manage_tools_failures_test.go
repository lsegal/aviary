package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
)

// setupManagedTasks configures agent bot with a prompt task and a project
// task saved as task files.
func setupManagedTasks(t *testing.T) *Dispatcher {
	t.Helper()
	setupSchedulerDeps(t, &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x")}}})
	writeTaskFile(t, "hourly.md", "---\nname: hourly\nevery: 1h\nprecompile: false\n---\nsay hi\n")
	writeTaskFile(t, "triage.md", "---\nname: triage\ntype: project\nproject: o/r\nmodel: test/x\nevery: 1h\nprecompile: false\n---\ntriage\n")
	return NewDispatcher("https://localhost:16677", "")
}

func TestTaskUpdate_ModelBalanceAndNotifyValidation(t *testing.T) {
	d := setupManagedTasks(t)

	// Bad model lists fail through the tool.
	for _, tc := range []struct{ model, want string }{
		{"*2", "missing model name"},
		{"test/x*0", "weight must be a positive whole number"},
	} {
		assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_update", map[string]any{"name": "triage", "model": tc.model})), tc.want)
	}

	// The tool schema's enums refuse unknown model_balance and
	// notify_on_finish values, but project_task_update saves through
	// updateTask without them, so updateTask checks them itself.
	str := func(v string) *string { return &v }
	for _, tc := range []struct {
		name string
		args taskUpdateArgs
		want string
	}{
		{"unknown model_balance", taskUpdateArgs{Name: "triage", ModelBalance: str("fastest")}, `model_balance "fastest" must be one of`},
		{"unknown notify_on_finish", taskUpdateArgs{Name: "triage", NotifyOnFinish: str("sometimes")}, "notify_on_finish must be empty"},
		{"notify_on_finish on prompt task", taskUpdateArgs{Name: "hourly", NotifyOnFinish: str("always")}, "only applies to project tasks"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := updateTask(context.Background(), nil, tc.args)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
	triage := loadBotTask(t, "triage")
	assert.Equal(t, "test/x", triage.Model.String())
	assert.Empty(t, triage.ModelBalance)
	assert.Empty(t, triage.NotifyOnFinish)

	// Valid values are saved; updateTask trims them and lowercases
	// notify_on_finish.
	out, err := d.CallTool(context.Background(), "task_update", map[string]any{
		"name": "triage", "model": "anthropic/claude-sonnet-5-5, openai/gpt-5*2", "model_balance": "random",
	})
	require.NoError(t, err)
	assert.Contains(t, out, `Task "triage" updated for agent "bot".`)
	_, _, err = updateTask(context.Background(), nil, taskUpdateArgs{Name: "triage", ModelBalance: str(" random "), NotifyOnFinish: str(" Never ")})
	require.NoError(t, err)
	triage = loadBotTask(t, "triage")
	assert.Len(t, triage.Model, 2)
	assert.Equal(t, "random", triage.ModelBalance)
	assert.Equal(t, config.TaskNotifyNever, triage.NotifyOnFinish)
}

func TestTaskUpdate_ReloadFails(t *testing.T) {
	d := setupManagedTasks(t)
	stubSeam(t, &reloadSavedTaskConf, func() error { return errors.New("reload broke") })

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_update", map[string]any{"name": "hourly", "every": "2h"})), "reload broke")
	// The task file was saved before the reload failed.
	assert.Equal(t, "2h", loadBotTask(t, "hourly").Every)
}

func TestTaskDelete_Failures(t *testing.T) {
	d := setupManagedTasks(t)
	tasksDir := config.AgentTasksDir(config.AgentConfig{Name: "bot"})
	hourlyPath := filepath.Join(tasksDir, "hourly.md")
	del := func(args map[string]any) string {
		return toolErrorText(d.CallTool(context.Background(), "task_delete", args))
	}

	t.Run("task file not found", func(t *testing.T) {
		stubSeam(t, &findMarkdownTaskFile, func(string, string) (string, error) { return "", errors.New("no task file") })
		assert.Contains(t, del(map[string]any{"name": "hourly"}), "no task file")
		assert.FileExists(t, hourlyPath)
	})

	t.Run("remove fails", func(t *testing.T) {
		stubSeam(t, &removeTaskFile, func(string) error { return os.ErrPermission })
		assert.Contains(t, del(map[string]any{"name": "hourly"}), "deleting task file: permission denied")
		assert.FileExists(t, hourlyPath)
	})

	t.Run("reload fails", func(t *testing.T) {
		released := false
		stubSeam(t, &reloadSavedTaskConf, func() error { return errors.New("reload broke") })
		stubSeam(t, &releaseTaskData, func(string, string, bool) error { released = true; return nil })
		assert.Contains(t, del(map[string]any{"name": "hourly"}), "reload broke")
		assert.NoFileExists(t, hourlyPath)
		assert.False(t, released, "data is not released when the reload fails")
	})

	t.Run("release fails", func(t *testing.T) {
		var gotAgent, gotTask string
		var gotDelete bool
		stubSeam(t, &releaseTaskData, func(agentID, taskName string, deleteData bool) error {
			gotAgent, gotTask, gotDelete = agentID, taskName, deleteData
			return errors.New("session locked")
		})
		msg := del(map[string]any{"name": "bot/triage", "delete_data": true})
		assert.Contains(t, msg, `task "triage" deleted, but its data was not released: session locked`)
		assert.Equal(t, "bot", gotAgent)
		assert.Equal(t, "triage", gotTask)
		assert.True(t, gotDelete)
		assert.NoFileExists(t, filepath.Join(tasksDir, "triage.md"))
	})
}

func TestTaskSession_EnsureFails(t *testing.T) {
	d := setupManagedTasks(t)
	var gotAgent, gotTask string
	stubSeam(t, &ensureTaskSession, func(agentID, taskName string) (*domain.Session, error) {
		gotAgent, gotTask = agentID, taskName
		return nil, errors.New("sessions unavailable")
	})

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_session", map[string]any{"name": "hourly"})), "sessions unavailable")
	assert.Equal(t, "bot", gotAgent)
	assert.Equal(t, "hourly", gotTask)
}
