package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func TestTaskSchedule_DailyTriggerWithTimezoneAndPolicies(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)

	out, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent":      "bot",
		"name":       "standup",
		"content":    "summarize yesterday",
		"trigger":    "weekly",
		"days":       "mon,wed,fri",
		"at":         "09:15",
		"timezone":   "America/Toronto",
		"overlap":    "skip",
		"missed":     "run_once",
		"precompile": false,
	})
	require.NoError(t, err)
	assert.Contains(t, out, "weekly on Mon, Wed, Fri at 09:15 (America/Toronto)")

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	task := cfg.Agents[0].Tasks[0]
	assert.Equal(t, "weekly", task.Trigger)
	assert.Equal(t, "mon,wed,fri", task.Days)
	assert.Equal(t, "09:15", task.At)
	assert.Equal(t, "America/Toronto", task.Timezone)
	assert.Equal(t, "skip", task.Overlap)
	assert.Equal(t, "run_once", task.Missed)

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "content": "x", "trigger": "weekly", "at": "09:00",
	})), "weekly trigger requires days")
}

func TestTaskPreview_UnsavedAndSaved(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)

	out, err := d.CallTool(context.Background(), "task_preview", map[string]any{
		"every":    "2h",
		"start_at": "2026-01-01T00:00:00Z",
		"timezone": "UTC",
	})
	require.NoError(t, err)
	var res taskPreviewResult
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	assert.Equal(t, "every 2h0m0s (UTC)", res.Description)
	require.Len(t, res.Next, 3)
	first, err := time.Parse(time.RFC3339, res.Next[0])
	require.NoError(t, err)
	second, err := time.Parse(time.RFC3339, res.Next[1])
	require.NoError(t, err)
	assert.Equal(t, 2*time.Hour, second.Sub(first))
	assert.True(t, first.After(time.Now()))
	assert.Equal(t, 360, res.RunsPer30Days)

	_, err = d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "nightly", "content": "x", "at": "23:00", "precompile": false,
	})
	require.NoError(t, err)
	out, err = d.CallTool(context.Background(), "task_preview", map[string]any{"name": "bot/nightly", "count": 5})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	assert.Len(t, res.Next, 5)
	assert.InDelta(t, 30, res.RunsPer30Days, 1)

	out, err = d.CallTool(context.Background(), "task_preview", map[string]any{"trigger": "once", "start_at": "2099-01-01T00:00:00Z"})
	require.NoError(t, err)
	res = taskPreviewResult{}
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	assert.Zero(t, res.RunsPer30Days)
	assert.NotContains(t, out, "runs_per_30_days")

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_preview", map[string]any{})), "no schedule trigger")
}

func TestTaskUpdateAndDelete(t *testing.T) {
	d, s := setupDispatcherWithScheduler(t)

	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "digest", "content": "send digest", "schedule": "0 9 * * *", "precompile": false,
	})
	require.NoError(t, err)

	_, err = d.CallTool(context.Background(), "task_update", map[string]any{
		"name":     "digest",
		"schedule": "",
		"every":    "45m",
		"content":  "send a shorter digest",
		"overlap":  "skip",
	})
	require.NoError(t, err)
	cfg, err := config.Load("")
	require.NoError(t, err)
	task := cfg.Agents[0].Tasks[0]
	assert.Empty(t, task.Schedule)
	assert.Equal(t, "45m", task.Every)
	assert.Equal(t, "send a shorter digest", task.Prompt)
	assert.Equal(t, "skip", task.Overlap)
	tasks := s.ListTasks()
	require.Len(t, tasks, 1)
	assert.Equal(t, "every 45m0s (Local)", tasks[0].Description)
	assert.NotNil(t, tasks[0].NextRun)

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "every": "soon"})), "invalid every")

	_, err = d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "enabled": false})
	require.NoError(t, err)
	tasks = s.ListTasks()
	require.Len(t, tasks, 1)
	assert.False(t, tasks[0].Enabled)
	assert.Nil(t, tasks[0].NextRun)

	_, err = d.CallTool(context.Background(), "task_delete", map[string]any{"name": "bot/digest"})
	require.NoError(t, err)
	files, _ := filepath.Glob(filepath.Join(config.AgentTasksDir(cfg.Agents[0]), "*.md"))
	assert.Empty(t, files)
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks)

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_delete", map[string]any{"name": "digest"})), "not found")
}

func TestTaskUpdate_RenamedFileIsReplaced(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	cfg, err := config.Load("")
	require.NoError(t, err)
	dir := config.AgentTasksDir(cfg.Agents[0])
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "custom-file.md"), []byte("---\nname: My Task\nevery: 1h\n---\nhello\n"), 0o640))

	_, err = d.CallTool(context.Background(), "task_update", map[string]any{"name": "My Task", "every": "2h"})
	require.NoError(t, err)
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "2h", cfg.Agents[0].Tasks[0].Every)
}

// toolErrorText returns a failed tool call's message, whether the failure
// came back as a Go error or as the tool's error text.
func toolErrorText(out string, err error) string {
	if err != nil {
		return err.Error()
	}
	return out
}

func TestTaskSchedule_ProjectTask(t *testing.T) {
	d, s := setupDispatcherWithScheduler(t)
	// Validation refuses a cli/ model whose CLI is not on PATH.
	fakeClaudeOnPath(t)

	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "triage", "type": "project", "project": "o/r", "model": "cli/claude/opus",
		"content": "Triage new issues", "trigger": "daily", "at": "09:00",
	})
	require.NoError(t, err)
	cfg, err := config.Load("")
	require.NoError(t, err)
	task := cfg.Agents[0].Tasks[0]
	assert.Equal(t, "project", task.Type)
	assert.Equal(t, "o/r", task.Project)
	assert.Equal(t, "cli/claude/opus", task.Model.String())
	assert.Equal(t, "Triage new issues", task.Prompt)
	tasks := s.ListTasks()
	require.Len(t, tasks, 1)
	assert.Equal(t, "o/r", tasks[0].Project)

	_, err = d.CallTool(context.Background(), "task_update", map[string]any{"name": "triage", "project": "o/other"})
	require.NoError(t, err)
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "o/other", cfg.Agents[0].Tasks[0].Project)

	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "type": "project", "content": "x", "every": "1h",
	})), "require project")
	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "type": "project", "project": "o/r", "content": "x", "in": "5m",
	})), "need a schedule trigger")
	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_update", map[string]any{"name": "triage", "project": ""})), "require a project")
}

// A task saved through config_save, as the web UI's Add task dialog does,
// lists with its trigger summary and next fire right away, without waiting
// for the config watcher's reload.
func TestConfigSaveRegistersTaskTriggersImmediately(t *testing.T) {
	d, s := setupDispatcherWithScheduler(t)

	incoming := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("anthropic/claude-3-haiku"), Tasks: []config.TaskConfig{{
		Name:     "hourly-ci-watch",
		Schedule: "0 * * * *",
		Timezone: "America/Los_Angeles",
		Prompt:   "Rerun flaky CI jobs on open PRs.",
		FromFile: true,
	}}}}}
	b, err := json.Marshal(incoming)
	require.NoError(t, err)
	out, err := d.CallTool(context.Background(), "config_save", map[string]any{"config": string(b)})
	require.NoError(t, err)
	assert.Contains(t, out, "config saved")

	tasks := s.ListTasks()
	require.Len(t, tasks, 1)
	assert.Equal(t, "bot/hourly-ci-watch", tasks[0].ID)
	assert.Equal(t, "cron 0 * * * * (America/Los_Angeles)", tasks[0].Description)
	require.NotNil(t, tasks[0].NextRun)
	assert.True(t, tasks[0].NextRun.After(time.Now()))
}

func TestTaskSchedule_RefusesConflictingTriggerFields(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	call := func(args map[string]any) string {
		args["agent"], args["content"], args["precompile"] = "bot", "x", false
		return toolErrorText(d.CallTool(context.Background(), "task_schedule", args))
	}

	assert.Contains(t, call(map[string]any{"name": "a", "every": "1h", "schedule": "0 9 * * *"}),
		"every does not apply to the cron trigger that schedule selects")
	assert.Contains(t, call(map[string]any{"name": "b", "every": "1h", "at": "09:00"}),
		"at does not apply to the interval trigger that every selects")
	assert.Contains(t, call(map[string]any{"name": "c", "trigger": "daily", "at": "09:00", "days": "mon"}),
		"days does not apply to trigger=daily")
	assert.Contains(t, call(map[string]any{"name": "d", "start_at": "2020-01-01T00:00"}),
		"start_at 2020-01-01 00:00 is in the past")

	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks, "refused tasks are not saved")
}

func TestTaskUpdate_InfersTriggerKindFromNewFields(t *testing.T) {
	d, s := setupDispatcherWithScheduler(t)
	_, err := d.CallTool(context.Background(), "task_schedule", map[string]any{
		"agent": "bot", "name": "digest", "content": "send digest", "every": "2h", "precompile": false,
	})
	require.NoError(t, err)

	_, err = d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "days": "mon", "at": "10:00"})
	require.NoError(t, err)
	cfg, err := config.Load("")
	require.NoError(t, err)
	task := cfg.Agents[0].Tasks[0]
	assert.Empty(t, task.Every, "the interval period no longer applies")
	assert.Equal(t, "mon", task.Days)
	assert.Equal(t, "10:00", task.At)
	assert.Equal(t, "weekly on Mon at 10:00 (Local)", s.ListTasks()[0].Description)

	// A field the current kind uses keeps it.
	_, err = d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "at": "11:00"})
	require.NoError(t, err)
	assert.Equal(t, "weekly on Mon at 11:00 (Local)", s.ListTasks()[0].Description)

	// An explicit trigger drops the fields it does not use.
	_, err = d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "trigger": "cron", "schedule": "0 8 * * *"})
	require.NoError(t, err)
	cfg, err = config.Load("")
	require.NoError(t, err)
	task = cfg.Agents[0].Tasks[0]
	assert.Empty(t, task.Days)
	assert.Empty(t, task.At)
	assert.Equal(t, "cron 0 8 * * * (Local)", s.ListTasks()[0].Description)

	// Fields passed together that conflict are still refused.
	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "every": "1h", "at": "09:00"})),
		"at does not apply to")
	assert.Contains(t, toolErrorText(d.CallTool(context.Background(), "task_update", map[string]any{"name": "digest", "trigger": "once", "start_at": "2020-01-01T00:00"})),
		"is in the past")
}

// fakeClaudeOnPath puts an empty claude executable first on PATH, so config
// validation accepts cli/claude models on hosts without the claude CLI.
func fakeClaudeOnPath(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, exeName("claude")), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
