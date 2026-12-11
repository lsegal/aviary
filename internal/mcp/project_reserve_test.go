package mcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// #2698: project_update sets and clears a saved project's reserved slots,
// refusing a reserve above its own concurrency or reservations above the
// shared limit, and project_status reports it with project_slots.
func TestProjectUpdateReserve(t *testing.T) {
	d, m := setupProjects(t)
	cfg := &config.Config{Projects: config.ProjectsConfig{Concurrency: 3}, Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "o/a"}, {Target: "o/b"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)

	updated := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "reserve": 2})
	assert.Equal(t, true, updated["saved"])
	assert.EqualValues(t, 2, updated["reserve"])
	saved, err := config.Load("")
	require.NoError(t, err)
	require.NotNil(t, saved.Agents[0].Projects[0].Reserve)
	assert.Equal(t, 2, *saved.Agents[0].Projects[0].Reserve)

	status := callJSON(t, d, "project_status", map[string]any{})
	slots, ok := status["project_slots"].(map[string]any)
	require.True(t, ok, "project_status has project_slots: %v", status)
	assert.EqualValues(t, 2, slots["o/a"].(map[string]any)["reserved"])
	assert.NotContains(t, slots["o/b"], "reserved", "a project without a reservation reports none")

	toolCallContains(t, d, "project_update", map[string]any{"target": "o/b", "reserve": 2}, "reserve 4 slots in total, above the shared projects.concurrency of 3")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "concurrency": 1}, "reserve 2 is above the project's own concurrency 1")
	toolCallContains(t, d, "project_update", map[string]any{"target": "o/a", "reserve": 1, "reset_reserve": true}, "not both")

	updated = callJSON(t, d, "project_update", map[string]any{"target": "o/a", "reset_reserve": true})
	assert.EqualValues(t, 0, updated["reserve"])
	saved, err = config.Load("")
	require.NoError(t, err)
	assert.Nil(t, saved.Agents[0].Projects[0].Reserve)
	assert.Nil(t, saved.Agents[0].Projects[1].Reserve, "a refused update saved nothing")
}
