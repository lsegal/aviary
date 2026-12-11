package mcp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
)

func TestProjectTaskCompileKeyIncludesAllowedExecCommands(t *testing.T) {
	tools := []agent.ToolInfo{{Name: "task_run"}, {Name: "exec"}}
	withCommands := func(commands ...string) *config.AgentConfig {
		return &config.AgentConfig{Permissions: &config.PermissionsConfig{Exec: &config.ExecPermissionsConfig{AllowedCommands: commands}}}
	}

	base := projectTaskCompileKey("Label stale issues", "acme/app", tools, nil)
	assert.Len(t, base, 16)
	assert.Equal(t, base, projectTaskCompileKey("Label stale issues", "acme/app", tools, &config.AgentConfig{}),
		"an agent without exec permissions keys like no agent")
	assert.Equal(t, base, projectTaskCompileKey("  Label stale issues ", "acme/app ", []agent.ToolInfo{{Name: "exec"}, {Name: "task_run"}}, nil),
		"tool order and surrounding space do not change the key")

	git := projectTaskCompileKey("Label stale issues", "acme/app", tools, withCommands("git *"))
	assert.NotEqual(t, base, git, "allowing exec commands recompiles")
	assert.Equal(t, git, projectTaskCompileKey("Label stale issues", "acme/app", tools, withCommands("git *")))
	assert.NotEqual(t, git, projectTaskCompileKey("Label stale issues", "acme/app", tools, withCommands("git *", "gh *")),
		"another allowed command recompiles")

	cfg := withCommands("b", "a")
	projectTaskCompileKey("p", "x", tools, cfg)
	assert.Equal(t, []string{"b", "a"}, cfg.Permissions.Exec.AllowedCommands, "the agent's commands are not reordered")
}

func TestRecompileTaskRejectsUnknownAndNonPromptTasks(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "cleanup", Type: "script", Prompt: `print("hi")`, Schedule: "0 0 * * * *",
	}}}}}
	prompts, _ := setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))

	err := RecompileTask("bot", "missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")

	err = RecompileTask("bot", "cleanup")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `task "cleanup" is a script task, which has no prompt to compile`)

	backgroundCompiles.Wait()
	assert.Empty(t, *prompts, "a rejected recompile compiles nothing")
	task := loadedTask(t, "cleanup")
	assert.Nil(t, task.Precompile, "a rejected recompile leaves the task unchanged")
}

func TestEnsureTaskCompiledErrors(t *testing.T) {
	on := true
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "project", Project: "acme/app", Prompt: "Label stale issues", Trigger: "daily", At: "09:00", Precompile: &on,
	}}}}}
	prompts, _ := setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))

	_, err := EnsureTaskCompiled(context.Background(), "bot", "missing", "run")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")

	compileToolsFunc = func(context.Context, string) ([]agent.ToolInfo, error) { return nil, errors.New("catalog down") }
	got, err := EnsureTaskCompiled(context.Background(), "bot", "stale", "run")
	require.Error(t, err)
	assert.Empty(t, got)
	assert.Contains(t, err.Error(), `listing agent "bot"'s tools`)
	assert.ErrorContains(t, err, "catalog down")
	assert.Empty(t, *prompts, "a task whose tools cannot be listed is not compiled")
	assert.Empty(t, loadedTask(t, "stale").CompiledKey)
}

func TestRecordTaskScriptOutcomeUnknownAndUncompiledTasks(t *testing.T) {
	on := true
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "project", Project: "acme/app", Prompt: "Label stale issues", Trigger: "daily", At: "09:00",
		Precompile: &on, ScriptFailures: 2, ScriptLastError: "boom",
	}}}}}
	setupProjectTaskCompile(t, cfg, compiledScript(`print("x")`))

	_, err := RecordTaskScriptOutcome("bot", "missing", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")
	require.Error(t, RecordTaskScriptResult("bot", "missing", nil))

	// A task without a compiled script did not run one, so neither outcome
	// changes its counters.
	for _, runErr := range []error{nil, errors.New("script failed")} {
		result, err := RecordTaskScriptOutcome("bot", "stale", runErr)
		require.NoError(t, err)
		assert.Equal(t, TaskScriptResult{Failures: 2, Cause: "boom"}, result)
	}
	task := loadedTask(t, "stale")
	assert.Equal(t, 2, task.ScriptFailures)
	assert.Equal(t, "boom", task.ScriptLastError)
	assert.False(t, task.ScriptVerified)
}
