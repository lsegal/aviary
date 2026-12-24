package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidoctor"
	"github.com/lsegal/aviary/internal/codingskills"
	"github.com/lsegal/aviary/internal/config"
)

// stubProjectModelProviders puts fake CLIs for names on PATH, reports each
// provider's sign-in from auth (signed in when absent), and gives the skills
// check an empty home, returned.
func stubProjectModelProviders(t *testing.T, names []string, auth map[string]string) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(bin, exeName(name)), []byte("#!/bin/sh\n"), 0o755))
	}
	t.Setenv("PATH", bin)
	// The skills check reads Claude's skills from CLAUDE_CONFIG_DIR when set,
	// so clear it to keep the check inside the temporary home.
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home := t.TempDir()
	oldAuth, oldHome := projectProviderAuth, projectHomeDir
	t.Cleanup(func() { projectProviderAuth, projectHomeDir = oldAuth, oldHome })
	projectProviderAuth = func(_ context.Context, _ config.ModelsConfig, provider string) string {
		if state, ok := auth[provider]; ok {
			return state
		}
		return clidoctor.SignedIn
	}
	projectHomeDir = func() (string, error) { return home, nil }
	return home
}

// project_update saves a saved project's own model and fallbacks to its
// entry in aviary.yaml, project_status names them "from project", and
// inherit removes them (#1905).
func TestProjectUpdateSetsAndInheritsAProjectsOwnModel(t *testing.T) {
	d, m := setupProjects(t)
	home := stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	installSkill(t, home, ".claude/skills", "")
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus"),
		Projects: config.AgentProjectsConfig{{Target: "o/a"}, {Target: "o/b"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	updated := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "model": "codex/gpt-5", "fallbacks": []string{"claude/opus"}})
	assert.Equal(t, true, updated["saved"])
	assert.Equal(t, "codex/gpt-5", updated["model"])
	assert.Equal(t, []any{"claude/opus"}, updated["fallbacks"])
	assert.Equal(t, "from project", updated["model_source"])
	assert.Equal(t, []any{"gh-fix is not installed for codex, so this project's jobs fail on it; install it with coding_skills_install"}, updated["warnings"],
		"a provider without gh-fix is a warning, not an error")

	saved, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "codex/gpt-5", saved.Agents[0].Projects[0].Model.String())
	assert.Equal(t, []string{"claude/opus"}, saved.Agents[0].Projects[0].Fallbacks)
	assert.Empty(t, saved.Agents[0].Projects[1].Model, "other projects keep inheriting")
	status := callJSON(t, d, "project_status", map[string]any{})
	assert.Equal(t, map[string]any{"o/a": "codex/gpt-5 (from project)", "o/b": "claude/opus (from agent Aviary)"}, status["model_labels"])

	reset := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "inherit": true})
	assert.Equal(t, "claude/opus", reset["model"])
	assert.Equal(t, "from agent Aviary", reset["model_source"])
	assert.Nil(t, reset["warnings"])
	saved, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, saved.Agents[0].Projects[0].Model)
	assert.Empty(t, saved.Agents[0].Projects[0].Fallbacks)
}

func TestProjectUpdateRejectsAnUnusableModel(t *testing.T) {
	d, m := setupProjects(t)
	stubProjectModelProviders(t, []string{"claude", "codex"}, map[string]string{"codex": clidoctor.SignedOut})
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus"), Projects: config.AgentProjectsConfig{{Target: "o/a"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)
	before := readFile(t, config.DefaultPath())

	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "model": "nosuch/model"}, `unknown provider "nosuch"`)
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "model": "gemini/gemini-3.5-pro"}, "the gemini CLI is not installed")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "model": "codex/gpt-5"}, "the codex CLI is not signed in")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "model": "claude/opus", "fallbacks": []string{"codex/gpt-5"}}, "the codex CLI is not signed in")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "model": "anthropic/claude-sonnet-5-5"}, "not a model of a provider reached through a CLI")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "fallbacks": []string{"claude/opus"}}, "fallbacks apply only with model set")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "model": "claude/opus", "inherit": true}, "not both")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/none", "model": "claude/opus"}, "not a saved project")
	assert.Equal(t, before, readFile(t, config.DefaultPath()), "a rejected model is never saved")
}

func TestProjectAddSavesAProjectsOwnModel(t *testing.T) {
	d, m := setupProjects(t)
	home := stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	installSkill(t, home, ".codex/skills", "")
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus")}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	toolCallContains(t, d, "project_add", map[string]any{"target": "o/x", "agent": "Aviary", "model": "codex/gpt-5", "fallbacks": []string{"nosuch/m"}}, `unknown provider "nosuch"`)
	added := callJSON(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "model": "codex:gpt-5"})
	assert.Equal(t, true, added["saved"])
	assert.Nil(t, added["warnings"])
	saved, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, saved.Agents[0].Projects, 1)
	assert.Equal(t, config.ProjectConfig{Target: "o/r", Model: config.Models("codex:gpt-5")}, saved.Agents[0].Projects[0])
	assert.Equal(t, "codex/gpt-5 (from project)", m.ProjectModels()["o/r"].String())
}

// project_update saves merge_model, discuss_model and unblock_model beside
// model, each validated like model, project_status reports them with their
// sources, and inherit as a value removes one without touching the others
// (#1909).
func TestProjectUpdateSetsAndInheritsPerKindModels(t *testing.T) {
	d, m := setupProjects(t)
	home := stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	installSkill(t, home, ".claude/skills", "")
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus"),
		Projects: config.AgentProjectsConfig{{Target: "o/a", Model: config.Models("claude/sonnet")}, {Target: "o/b"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	updated := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "merge_model": "codex:gpt-5", "merge_fallbacks": []string{"claude/haiku"}, "discuss_model": "claude/haiku", "unblock_model": "claude/opus"})
	assert.Equal(t, true, updated["saved"])
	assert.Equal(t, []any{"gh-fix is not installed for codex, so this project's jobs fail on it; install it with coding_skills_install"}, updated["warnings"])
	kinds := updated["kind_models"].(map[string]any)
	assert.Equal(t, map[string]any{"model": "codex/gpt-5", "fallbacks": []any{"claude/haiku"}, "source": "from project merge_model"}, kinds["merge"])

	saved, err := config.Load("")
	require.NoError(t, err)
	project := saved.Agents[0].Projects[0]
	assert.Equal(t, "claude/sonnet", project.Model.String(), "model is left alone")
	assert.Equal(t, "codex:gpt-5", project.MergeModel.String())
	assert.Equal(t, []string{"claude/haiku"}, project.MergeFallbacks)
	assert.Equal(t, "claude/haiku", project.DiscussModel.String())
	assert.Equal(t, "claude/opus", project.UnblockModel.String())

	status := callJSON(t, d, "project_status", map[string]any{})
	labels := status["kind_model_labels"].(map[string]any)
	assert.Equal(t, map[string]any{"merge": "codex/gpt-5 (from project merge_model)", "discuss": "claude/haiku (from project discuss_model)", "unblock": "claude/opus (from project unblock_model)"}, labels["o/a"])
	assert.Equal(t, "claude/opus (from agent Aviary)", labels["o/b"].(map[string]any)["merge"], "other projects inherit")
	assert.Equal(t, map[string]any{"o/a": "claude/sonnet (from project)", "o/b": "claude/opus (from agent Aviary)"}, status["model_labels"], "issue jobs stay on model")

	reset := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "merge_model": "inherit"})
	assert.Equal(t, map[string]any{"model": "claude/sonnet", "fallbacks": []any{}, "source": "from project"}, reset["kind_models"].(map[string]any)["merge"],
		"merge jobs inherit the project's model again")
	saved, err = config.Load("")
	require.NoError(t, err)
	project = saved.Agents[0].Projects[0]
	assert.Empty(t, project.MergeModel)
	assert.Empty(t, project.MergeFallbacks)
	assert.Equal(t, "claude/haiku", project.DiscussModel.String(), "inheriting one kind leaves the others")

	callJSON(t, d, "project_update", map[string]any{"target": "o/a", "inherit": true})
	saved, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, saved.Agents[0].Projects[0].Model)
	assert.Equal(t, "claude/opus", saved.Agents[0].Projects[0].UnblockModel.String(), "inherit leaves the per-kind models alone")
}

func TestProjectUpdateRejectsAnUnusablePerKindModel(t *testing.T) {
	d, m := setupProjects(t)
	stubProjectModelProviders(t, []string{"claude", "codex"}, map[string]string{"codex": clidoctor.SignedOut})
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus"), Projects: config.AgentProjectsConfig{{Target: "o/a"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)
	before := readFile(t, config.DefaultPath())

	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "merge_model": "nosuch/model"}, `merge_model: model "nosuch/model" names unknown provider "nosuch"`)
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "discuss_model": "gemini/gemini-3.5-pro"}, "the gemini CLI is not installed")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "unblock_model": "codex/gpt-5"}, "the codex CLI is not signed in")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "merge_model": "claude/opus", "merge_fallbacks": []string{"codex/gpt-5"}}, "the codex CLI is not signed in")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "discuss_model": "anthropic/claude-sonnet-5-5"}, "not a model of a provider reached through a CLI")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "merge_fallbacks": []string{"claude/opus"}}, "merge_fallbacks apply only with merge_model set")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "merge_model": "inherit", "merge_fallbacks": []string{"claude/opus"}}, "without merge_fallbacks")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/none", "unblock_model": "claude/opus"}, "not a saved project")
	assert.Equal(t, before, readFile(t, config.DefaultPath()), "a rejected model is never saved")
}

func TestProjectAddSavesPerKindModels(t *testing.T) {
	d, m := setupProjects(t)
	stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/opus")}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	toolCallContains(t, d, "project_add", map[string]any{"target": "o/x", "agent": "Aviary", "discuss_model": "nosuch/m"}, `unknown provider "nosuch"`)
	toolCallContains(t, d, "project_add", map[string]any{"target": "o/x", "runtime": true, "merge_model": "claude/opus"}, "apply only to a saved project")
	added := callJSON(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "merge_model": "codex/gpt-5", "unblock_model": "claude/haiku"})
	assert.Equal(t, true, added["saved"])
	assert.Equal(t, "codex/gpt-5", added["merge_model"])
	assert.Equal(t, "claude/haiku", added["unblock_model"])
	saved, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, saved.Agents[0].Projects, 1)
	assert.Equal(t, config.ProjectConfig{Target: "o/r", MergeModel: config.Models("codex/gpt-5"), UnblockModel: config.Models("claude/haiku")}, saved.Agents[0].Projects[0])
	assert.Equal(t, "codex/gpt-5 (from project merge_model)", m.ProjectKindModels()["o/r"]["merge"].String())
}

// The default projectProviderAuth probes the CLI through clidoctor: a CLI
// whose binary is not on PATH reads as signed out and an unknown provider as
// unknown, without running anything.
func TestProjectProviderAuthProbesTheCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	models := config.ModelsConfig{}
	assert.Equal(t, clidoctor.SignedOut, projectProviderAuth(context.Background(), models, "claude"))
	assert.Equal(t, clidoctor.Unknown, projectProviderAuth(context.Background(), models, "nosuch"))
}

// A malformed model list is rejected before any provider is checked, with
// the field prefix in the error.
func TestValidateProjectModelOverrideRejectsAMalformedModelList(t *testing.T) {
	stubProjectModelProviders(t, []string{"claude"}, nil)
	called := false
	projectProviderAuth = func(context.Context, config.ModelsConfig, string) string {
		called = true
		return clidoctor.SignedIn
	}
	warnings, err := validateProjectModelOverride(context.Background(), &config.Config{}, "merge_", "claude/opus*0", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `merge_model: model "claude/opus*0": weight must be a positive whole number`)
	assert.Nil(t, warnings)
	assert.False(t, called, "a malformed list never probes a provider")
}

// A provider without a coding-skills CLI entry gets no missing-skill
// warning, while one with an entry still does.
func TestValidateProjectModelOverrideSkipsProvidersWithoutASkillsCLI(t *testing.T) {
	stubProjectModelProviders(t, []string{"claude", "codex"}, nil)
	oldCLIs := projectCLIProviders
	t.Cleanup(func() { projectCLIProviders = oldCLIs })
	projectCLIProviders = func() []codingskills.CLI {
		var clis []codingskills.CLI
		for _, cli := range oldCLIs() {
			if cli.ID != "codex" {
				clis = append(clis, cli)
			}
		}
		return clis
	}
	warnings, err := validateProjectModelOverride(context.Background(), &config.Config{}, "", "codex/gpt-5", []string{"claude/opus"})
	require.NoError(t, err)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "for claude,")
	assert.NotContains(t, warnings[0], "codex")
}
