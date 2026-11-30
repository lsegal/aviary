package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidoctor"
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
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: "cli/claude/opus",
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
	assert.Equal(t, "codex/gpt-5", saved.Agents[0].Projects[0].Model)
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
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: "cli/claude/opus", Projects: config.AgentProjectsConfig{{Target: "o/a"}}}}}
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
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "Aviary", Model: "cli/claude/opus"}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	toolCallContains(t, d, "project_add", map[string]any{"target": "o/x", "agent": "Aviary", "model": "codex/gpt-5", "fallbacks": []string{"nosuch/m"}}, `unknown provider "nosuch"`)
	added := callJSON(t, d, "project_add", map[string]any{"target": "o/r", "agent": "Aviary", "model": "codex:gpt-5"})
	assert.Equal(t, true, added["saved"])
	assert.Nil(t, added["warnings"])
	saved, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, saved.Agents[0].Projects, 1)
	assert.Equal(t, config.ProjectConfig{Target: "o/r", Model: "codex:gpt-5"}, saved.Agents[0].Projects[0])
	assert.Equal(t, "codex/gpt-5 (from project)", m.ProjectModels()["o/r"].String())
}
