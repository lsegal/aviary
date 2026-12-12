package mcp

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// A runtime watch takes model, fallbacks and model_balance as top-level
// arguments of project_add, checks them like settings.model, and rejects
// arguments that only a saved project keeps (#2733).
func TestProjectAddRuntimeModelArguments(t *testing.T) {
	d, m := setupProjects(t)
	stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	m.Reconcile(&config.Config{})
	path := config.DefaultPath()
	before := readFile(t, path)

	runtime := func(extra map[string]any) map[string]any {
		args := map[string]any{"target": "o/r", "runtime": true}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	toolCallContains(t, d, "project_add", runtime(map[string]any{"reports": map[string]any{"agent": "Aviary", "targets": []string{"channel:x"}}}), "reports apply only to a saved project")
	toolCallContains(t, d, "project_add", runtime(map[string]any{"merge_model": "claude/haiku"}), "merge_model, discuss_model and unblock_model apply only to a saved project")
	toolCallContains(t, d, "project_add", runtime(map[string]any{"model": "claude/opus", "settings": map[string]any{"model": "codex/gpt-5"}}),
		"pass model and fallbacks or settings.model and settings.fallbacks, not both")
	toolCallContains(t, d, "project_add", runtime(map[string]any{"fallbacks": []string{"codex/gpt-5"}, "settings": map[string]any{"fallbacks": []string{"claude/opus"}}}),
		"not both")
	toolCallContains(t, d, "project_add", runtime(map[string]any{"model": "claude/opus*0"}), "model: model \"claude/opus*0\": weight must be a positive whole number")
	toolCallContains(t, d, "project_add", runtime(map[string]any{"model": "nosuch/m"}), `unknown provider "nosuch"`)
	toolCallContains(t, d, "project_add", runtime(map[string]any{"fallbacks": []string{"claude/opus"}}), "settings: projects.fallbacks apply only with projects.model set")
	toolCallContains(t, d, "project_add", runtime(map[string]any{"model_balance": "sideways"}), `settings: projects.model_balance "sideways" must be one of`)
	toolCallContains(t, d, "project_add", runtime(map[string]any{"mode": "sideways"}), `unknown project mode "sideways"`)
	assert.Empty(t, callJSON(t, d, "project_status", map[string]any{})["targets"], "a rejected runtime watch is never added")

	added := callJSON(t, d, "project_add", runtime(map[string]any{"model": "claude/opus,codex/gpt-5*2", "fallbacks": []string{"claude/haiku"}, "model_balance": "random", "mode": "manual"}))
	assert.Equal(t, map[string]any{"target": "o/r", "runtime": true, "mode": "manual", "mode_source": "project"}, added)
	assert.Equal(t, before, readFile(t, path), "a runtime watch never writes aviary.yaml")
	model := m.ProjectModels()["o/r"]
	assert.Equal(t, "claude/opus", model.Model, "model is the first primary")
	assert.Equal(t, []string{"claude/haiku"}, model.Fallbacks)
	assert.Equal(t, config.ModelBalanceRandom, model.Balance)
	assert.Equal(t, []string{"claude/opus", "codex/gpt-5"}, model.Primaries)
}

// project_add reports an unreadable aviary.yaml instead of watching with
// unchecked settings, for runtime and saved projects alike.
func TestProjectAddReportsAnUnreadableConfig(t *testing.T) {
	d, _ := setupProjects(t)
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("agents: [\n"), 0o600))
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/r", "runtime": true, "model_balance": "random"}, "parsing config")
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary"}, "parsing config")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/r", "model": "claude/opus"}, "not a saved project")
}

// project_add checks a saved project's model_balance and per-kind models
// before saving it.
func TestProjectAddSavedRejectsBadArguments(t *testing.T) {
	d, m := setupProjects(t)
	stubProjectModelProviders(t, []string{"claude"}, nil)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus")}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)
	before := readFile(t, config.DefaultPath())

	toolCallContains(t, d, "project_add", map[string]any{"target": "", "agent": "Aviary"}, "target is required")
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "mode": "sideways"}, `unknown project mode "sideways"`)
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "model_balance": "sideways"}, `model_balance "sideways" must be one of`)
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "merge_model": "nosuch/m"}, `unknown provider "nosuch"`)
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "settings": map[string]any{}}, "settings apply only to a runtime watch")
	assert.Equal(t, before, readFile(t, config.DefaultPath()), "a rejected project is never saved")

	added := callJSON(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "model": "claude/opus,claude/sonnet", "model_balance": "Random"})
	assert.Equal(t, true, added["saved"])
	saved, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, config.ModelBalanceRandom, saved.Agents[0].Projects[0].ModelBalance, "model_balance is normalized")
}

// project_update with several primaries and model_balance saves both and
// reports the balanced primaries; its argument checks reject a request
// before anything is saved (#2733).
func TestProjectUpdateBalancedModelsAndArgumentErrors(t *testing.T) {
	d, m := setupProjects(t)
	home := stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	installSkill(t, home, ".claude/skills", "")
	installSkill(t, home, ".codex/skills", "")
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus"), Projects: config.AgentProjectsConfig{{Target: "o/a"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)
	before := readFile(t, config.DefaultPath())

	update := func(extra map[string]any) map[string]any {
		args := map[string]any{"target": "o/a"}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"target": ""}, "target is required"},
		{update(nil), "nothing to change"},
		{update(map[string]any{"model_balance": "sideways"}), `model_balance "sideways" must be one of`},
		{update(map[string]any{"model": "claude/opus*x"}), "model: model \"claude/opus*x\": weight must be a positive whole number"},
		{update(map[string]any{"concurrency": 2, "reset_concurrency": true}), "pass concurrency or reset_concurrency, not both"},
		{update(map[string]any{"reserve": 1, "reset_reserve": true}), "pass reserve or reset_reserve, not both"},
		{update(map[string]any{"reserve": -1}), "reserve must be at least 1, got -1"},
		{update(map[string]any{"concurrency": -2}), "concurrency must be at least 1, got -2"},
		{update(map[string]any{"filter": "label:bug", "reset_filter": true}), "pass filter or reset_filter, not both"},
		{update(map[string]any{"mode": "sideways"}), `unknown project mode "sideways"`},
		{update(map[string]any{"finished_ttl": "soon"}), `invalid finished_ttl "soon"`},
		{update(map[string]any{"merge_model": "nosuch/m"}), `unknown provider "nosuch"`},
		{map[string]any{"target": "o/none", "model_balance": "random"}, "a runtime watch takes model_balance from project_add"},
		{map[string]any{"target": "o/none", "concurrency": 2}, "concurrency applies to saved projects only"},
		{map[string]any{"target": "o/none", "reserve": 1}, "reserve applies to saved projects only"},
		{map[string]any{"target": "o/none", "merge_model": "claude/haiku"}, "merge_model, discuss_model and unblock_model apply to saved projects only"},
	} {
		toolCallContains(t, d, "project_update", tc.args, tc.want)
	}
	assert.Equal(t, before, readFile(t, config.DefaultPath()), "a rejected update is never saved")

	updated := callJSON(t, d, "project_update", update(map[string]any{"model": "claude/opus,codex/gpt-5", "model_balance": "random"}))
	assert.Equal(t, true, updated["saved"])
	assert.Equal(t, "claude/opus", updated["model"], "model is the first primary")
	assert.Equal(t, config.ModelBalanceRandom, updated["model_balance"])
	assert.Equal(t, []any{"claude/opus", "codex/gpt-5"}, updated["primaries"])
	saved, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "claude/opus,codex/gpt-5", saved.Agents[0].Projects[0].Model.String())
	assert.Equal(t, config.ModelBalanceRandom, saved.Agents[0].Projects[0].ModelBalance)

	inherited := callJSON(t, d, "project_update", update(map[string]any{"model_balance": "inherit"}))
	assert.Equal(t, true, inherited["saved"])
	saved, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, saved.Agents[0].Projects[0].ModelBalance, "inherit removes the project's own balance")
}

func TestEmptyIsNilOrAnEmptyMap(t *testing.T) {
	assert.True(t, empty(nil))
	assert.True(t, empty(map[string]any{}))
	assert.False(t, empty([]string{}), "lists may be empty")
}
