package mcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// #2050: project_add refuses an invalid target and a second spelling of a
// watched repository, saving a repository URL as OWNER/REPO.
func TestProjectAddValidatesAndNormalizesTargets(t *testing.T) {
	d, m := setupProjects(t)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("cli/codex")}, {Name: "other", Model: config.Models("cli/codex")}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	for _, target := range []string{"../../etc", "a b/c;d"} {
		toolCallContains(t, d, "project_add", map[string]any{"target": target, "agent": "bot", "mode": "manual"}, "target must be OWNER/REPO or a GitHub repository/project URL")
	}

	added := callJSON(t, d, "project_add", map[string]any{"target": "https://github.com/foo/bar.git", "agent": "bot", "mode": "manual"})
	assert.Equal(t, "foo/bar", added["target"])
	for _, target := range []string{"foo/bar", "https://github.com/foo/bar", "https://github.com/Foo/Bar.git"} {
		toolCallContains(t, d, "project_add", map[string]any{"target": target, "agent": "bot", "mode": "manual"}, `by agent "bot"`)
		toolCallContains(t, d, "project_add", map[string]any{"target": target, "agent": "other", "mode": "manual"}, `by agent "bot"`)
	}

	saved, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, []string{"foo/bar"}, saved.Agents[0].Projects.Targets())
	assert.Empty(t, saved.Agents[1].Projects)
}

// #2050: project_update and project_remove find a saved project by any
// spelling of its repository.
func TestProjectUpdateAndRemoveMatchTargetSpellings(t *testing.T) {
	d, m := setupProjects(t)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "https://github.com/foo/bar"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	updated := callJSON(t, d, "project_update", map[string]any{"target": "foo/bar", "mode": "manual"})
	assert.Equal(t, "https://github.com/foo/bar", updated["target"])
	saved, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "manual", saved.Agents[0].Projects[0].Mode)

	removed := callJSON(t, d, "project_remove", map[string]any{"target": "https://github.com/foo/bar.git"})
	assert.Equal(t, true, removed["removed"])
	saved, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, saved.Agents[0].Projects)
}
