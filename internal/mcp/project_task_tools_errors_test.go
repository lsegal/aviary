package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// TestProjectTaskToolsFailWhenConfigBreaks checks each project task tool
// reports aviary.yaml failing to load instead of acting on stale state.
func TestProjectTaskToolsFailWhenConfigBreaks(t *testing.T) {
	d, _ := setupProjectTasks(t)
	breakConfigLoad(t)
	_, loadErr := config.Load("")
	require.Error(t, loadErr)

	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"project_task_list", map[string]any{}},
		{"project_task_get", map[string]any{"name": "triage"}},
		{"project_task_create", map[string]any{
			"project": "acme/app", "name": "nightly", "content": "Clean up",
			"trigger": "interval", "every": "24h", "precompile": false,
		}},
	} {
		toolCallFails(t, d, call.tool, call.args, loadErr.Error())
	}
}

// TestProjectTaskCreateRefusesTaskScheduleRejects checks a task
// task_schedule refuses is reported and nothing is saved.
func TestProjectTaskCreateRefusesTaskScheduleRejects(t *testing.T) {
	d, _ := setupProjectTasks(t)
	_, err := d.CallTool(context.Background(), "project_task_create", map[string]any{
		"project": "acme/app", "name": "bad/name", "content": "Clean up",
		"trigger": "interval", "every": "24h", "precompile": false,
	})
	require.Error(t, err)
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks)
}

// TestProjectTaskDeletePreviewWithDeleteData checks the delete preview says
// the session and run history go too when delete_data is set, and deletes
// nothing without confirm.
func TestProjectTaskDeletePreviewWithDeleteData(t *testing.T) {
	d, _ := setupProjectTasks(t)
	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "triage", "type": "project", "project": "acme/app",
		"content": "Triage new issues", "every": "2h", "trigger": "interval", "precompile": false,
	})
	require.NoError(t, err)

	keep := callJSON(t, d, "project_task_delete", map[string]any{"name": "triage"})
	assert.Contains(t, keep["removes"], "its session and run history of 0 runs are kept")

	preview := callJSON(t, d, "project_task_delete", map[string]any{"name": "triage", "delete_data": true})
	assert.Equal(t, false, preview["deleted"])
	assert.Equal(t, true, preview["confirmation_required"])
	assert.Contains(t, preview["removes"], "its session, and its run history of 0 runs")
	assert.NotContains(t, preview["removes"], "are kept")

	assert.Equal(t, "bot/triage", callJSON(t, d, "project_task_get", map[string]any{"name": "triage"})["id"])
}
