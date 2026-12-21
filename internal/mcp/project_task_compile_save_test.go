package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// blockConfigBackups makes the next config.Save fail: Save backs the current
// aviary.yaml up into a backups directory first, and a regular file of that
// name cannot become one. Loading the config still works.
func blockConfigBackups(t *testing.T) {
	t.Helper()
	backups := filepath.Join(filepath.Dir(config.DefaultPath()), "backups")
	require.NoError(t, os.RemoveAll(backups))
	require.NoError(t, os.WriteFile(backups, []byte("not a directory"), 0o600))
}

func configuredTask(t *testing.T, agentName, taskName string) config.TaskConfig {
	t.Helper()
	_, _, task, err := findConfiguredTask(agentName, taskName)
	require.NoError(t, err)
	return task
}

func TestRecompileTaskReturnsSaveError(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "project", Project: "acme/app", Prompt: "Label stale issues", Trigger: "daily", At: "09:00",
		Compiled: `print("old")`, CompiledKey: "old-key", ScriptFailures: 3, ScriptLastError: "boom",
	}}}}}
	prompts, _ := setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))
	blockConfigBackups(t)

	err := RecompileTask("bot", "stale")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "backup")

	backgroundCompiles.Wait()
	assert.Empty(t, *prompts, "a recompile that cannot be saved starts no compile")
	task := loadedTask(t, "stale")
	assert.Nil(t, task.Precompile, "the task is left as it was")
	assert.Equal(t, `print("old")`, task.Compiled)
	assert.Equal(t, "old-key", task.CompiledKey)
	assert.Equal(t, 3, task.ScriptFailures)
}

func TestRecordTaskScriptOutcomeLeavesVerifiedScriptUnsaved(t *testing.T) {
	on := true
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "project", Project: "acme/app", Prompt: "Label stale issues", Trigger: "daily", At: "09:00",
		Precompile: &on, Compiled: `print("x")`, CompiledKey: "key", ScriptVerified: true,
	}}}}}
	setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))
	// A save would fail now, so a nil error shows the outcome saved nothing.
	blockConfigBackups(t)

	result, err := RecordTaskScriptOutcome("bot", "stale", nil)
	require.NoError(t, err)
	assert.Equal(t, TaskScriptResult{}, result)
	task := loadedTask(t, "stale")
	assert.True(t, task.ScriptVerified)
	assert.Zero(t, task.ScriptFailures)
	assert.Empty(t, task.ScriptLastError)
}

func TestEnsureTaskCompiledSurvivesUnsavableCompileRecord(t *testing.T) {
	on := true
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "project", Project: "acme/app", Prompt: "Label stale issues", Trigger: "daily", At: "09:00", Precompile: &on,
	}}}}}
	prompts, _ := setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))
	// The compile record goes in the agent's task_compiles directory; a file
	// in its place makes persisting the record fail.
	records := filepath.Join(store.AgentDir("bot"), "task_compiles")
	require.NoError(t, os.MkdirAll(filepath.Dir(records), 0o750))
	require.NoError(t, os.RemoveAll(records))
	require.NoError(t, os.WriteFile(records, []byte("not a directory"), 0o600))

	got, err := EnsureTaskCompiled(context.Background(), "bot", "stale", "run")
	require.NoError(t, err, "a compile record that cannot be saved only warns")
	assert.Equal(t, `print("x")`, got)
	assert.Len(t, *prompts, 1)
	task := loadedTask(t, "stale")
	assert.Equal(t, `print("x")`, task.Compiled, "the compiled script is still saved")
	assert.NotEmpty(t, task.CompiledKey)
	info, statErr := os.Stat(records)
	require.NoError(t, statErr)
	assert.False(t, info.IsDir(), "no record was written")
}

func TestSaveConfiguredTaskMovesRenamedTaskFile(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x")}}}
	setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))
	agentCfg := config.AgentConfig{Name: "bot"}
	dir := config.AgentTasksDir(agentCfg)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	// The file's name is not the one its task name maps to, so saving the
	// task writes nightly.md and removes the old file.
	oldPath := filepath.Join(dir, "old-name.md")
	require.NoError(t, os.WriteFile(oldPath, []byte("---\nname: Nightly\ntype: prompt\nprecompile: true\ncompiled: print(\"x\")\n---\nSummarize the day\n"), 0o600))

	result, err := RecordTaskScriptOutcome("bot", "Nightly", nil)
	require.NoError(t, err)
	assert.Equal(t, TaskScriptResult{}, result)

	assert.NoFileExists(t, oldPath, "the task's old file is removed")
	saved, err := config.LoadMarkdownTask(filepath.Join(dir, "nightly.md"))
	require.NoError(t, err)
	assert.Equal(t, "Nightly", saved.Name)
	assert.True(t, saved.ScriptVerified)
	assert.Equal(t, "Summarize the day", saved.Prompt)
	assert.True(t, configuredTask(t, "bot", "Nightly").ScriptVerified, "the reloaded config reads the new file")
}

func TestSaveConfiguredTaskUpdatesOnlyItsAgent(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{
		{Name: "alpha", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
			Name: "stale", Type: "prompt", Prompt: "Alpha's prompt", Schedule: "0 0 * * * *",
		}}},
		{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
			Name: "stale", Type: "prompt", Prompt: "Bot's prompt", Schedule: "0 0 * * * *",
		}}},
	}}
	setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))

	agentCfg, task := cfg.Agents[1], cfg.Agents[1].Tasks[0]
	task.Prompt = "Bot's new prompt"
	require.NoError(t, saveConfiguredTask(agentCfg, task))

	assert.Equal(t, "Bot's new prompt", configuredTask(t, "bot", "stale").Prompt)
	assert.Equal(t, "Alpha's prompt", configuredTask(t, "alpha", "stale").Prompt, "another agent's task of the same name is untouched")
}

func TestSaveConfiguredTaskErrors(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "prompt", Prompt: "Label stale issues", Schedule: "0 0 * * * *",
	}}}}}
	setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))
	agentCfg := cfg.Agents[0]

	t.Run("task not in aviary.yaml", func(t *testing.T) {
		err := saveConfiguredTask(agentCfg, config.TaskConfig{Name: "missing", Type: "prompt", Prompt: "p"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), `task "missing" is not in aviary.yaml`)
		assert.Equal(t, "Label stale issues", loadedTask(t, "stale").Prompt)
	})

	t.Run("config cannot be saved", func(t *testing.T) {
		blockConfigBackups(t)
		t.Cleanup(func() { _ = os.Remove(filepath.Join(filepath.Dir(config.DefaultPath()), "backups")) })
		task := agentCfg.Tasks[0]
		task.Prompt = "changed"
		err := saveConfiguredTask(agentCfg, task)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "backup")
		assert.Equal(t, "Label stale issues", loadedTask(t, "stale").Prompt, "the config is unchanged")
	})

	t.Run("config cannot be loaded", func(t *testing.T) {
		path := config.DefaultPath()
		require.NoError(t, os.WriteFile(path, []byte("agents: [\n"), 0o600))
		err := saveConfiguredTask(agentCfg, agentCfg.Tasks[0])
		require.Error(t, err)
		data, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Equal(t, "agents: [\n", string(data), "a config that cannot be read is not overwritten")
	})
}
