package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects"
)

// breakConfigLoad replaces aviary.yaml with YAML config.Load rejects.
func breakConfigLoad(t *testing.T) {
	t.Helper()
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("agents: [\n"), 0o600))
}

// breakConfigSave leaves aviary.yaml loadable but makes config.Save fail:
// a file where its backups directory goes stops the backup rotation.
func breakConfigSave(t *testing.T) {
	t.Helper()
	backups := filepath.Join(filepath.Dir(config.DefaultPath()), "backups")
	require.NoError(t, os.RemoveAll(backups))
	require.NoError(t, os.WriteFile(backups, []byte("not a directory"), 0o600))
}

// savedProjectConfig saves and reconciles one agent owning project o/a.
func savedProjectConfig(t *testing.T, m *projects.Manager) *config.Config {
	t.Helper()
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "o/a"}}}}}
	require.NoError(t, config.Save("", cfg))
	m.Reconcile(cfg)
	return cfg
}

func toolCallFails(t *testing.T, d *Dispatcher, tool string, args map[string]any, want string) {
	t.Helper()
	out, err := d.CallTool(context.Background(), tool, args)
	require.Error(t, err, "%s succeeded: %s", tool, out)
	assert.Contains(t, err.Error(), want)
}

func TestProjectTools_HandlerErrors(t *testing.T) {
	d, _ := setupProjects(t)

	// With the engine off, a retry fails at the scheduled-job check before
	// it reaches the engine.
	toolCallFails(t, d, "project_job_retry", map[string]any{"target": "o/a", "number": 1}, "no projects are being watched")

	toolCallFails(t, d, "project_add", map[string]any{"target": "o/r", "runtime": true, "merge_fallbacks": []any{"cli/codex"}},
		"merge_fallbacks apply only with merge_model set")

	toolCallFails(t, d, "project_issue_comment", map[string]any{"repository": "o/a", "number": 1, "text": "x", "earlier_images": []any{3}},
		"earlier image 3")
	toolCallFails(t, d, "project_issue_create", map[string]any{"repository": "o/a", "text": "x", "earlier_images": []any{3}},
		"earlier image 3")

	toolCallFails(t, d, "project_issue_backfill_media", map[string]any{"repository": "o/a", "numbers": []any{1}}, "no projects are being watched")
	toolCallFails(t, d, "project_github_read", map[string]any{"path": "pulls/1"}, "no repositories are watched")
	toolCallFails(t, d, "project_site_fetch", map[string]any{"url": "ftp://example.com"}, "give an http or https URL")
}

func TestProjectAdd_RuntimeWatchRejected(t *testing.T) {
	d, m := setupProjects(t)
	toolCallFails(t, d, "project_add", map[string]any{"target": "o/r", "runtime": true, "agent": "nobody"}, "nobody")
	assert.False(t, m.IsSavedProject("o/r"))
	status := callJSON(t, d, "project_status", map[string]any{})
	assert.NotContains(t, status["modes"], "o/r", "a rejected watch is not recorded")
}

func TestProjectTools_ConfigSaveFailures(t *testing.T) {
	d, m := setupProjects(t)
	savedProjectConfig(t, m)
	breakConfigSave(t)

	toolCallFails(t, d, "project_add", map[string]any{"target": "o/b", "agent": "coder"}, "backup")
	toolCallFails(t, d, "project_remove", map[string]any{"target": "o/a"}, "backup")
	toolCallFails(t, d, "project_github_use_polling", map[string]any{}, "backup")
	toolCallFails(t, d, "project_update", map[string]any{"target": "o/a", "mode": "manual"}, "backup")

	saved, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, saved.Agents[0].Projects, 1, "nothing was written")
	assert.Equal(t, "o/a", saved.Agents[0].Projects[0].Target)
	assert.Empty(t, saved.Agents[0].Projects[0].Mode)
	assert.Empty(t, saved.Projects.Delivery)
}

func TestProjectTools_ConfigLoadFailures(t *testing.T) {
	d, m := setupProjects(t)
	savedProjectConfig(t, m)
	breakConfigLoad(t)

	toolCallFails(t, d, "project_remove", map[string]any{"target": "o/a"}, "parsing config")
	toolCallFails(t, d, "project_github_use_polling", map[string]any{}, "parsing config")
	toolCallFails(t, d, "project_update", map[string]any{"target": "o/a", "model": "cli/codex"}, "parsing config")
	toolCallFails(t, d, "project_update", map[string]any{"target": "o/a", "merge_model": "cli/codex"}, "parsing config")
	toolCallFails(t, d, "project_update", map[string]any{"target": "o/a", "mode": "manual"}, "parsing config")
}

func TestProjectUpdate_ConcurrencyResult(t *testing.T) {
	d, m := setupProjects(t)
	savedProjectConfig(t, m)

	updated := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "concurrency": 1})
	assert.Equal(t, true, updated["saved"])
	assert.EqualValues(t, 1, updated["concurrency"])
	assert.Equal(t, config.ProjectModeSourceProject, updated["concurrency_source"])
	saved, err := config.Load("")
	require.NoError(t, err)
	require.NotNil(t, saved.Agents[0].Projects[0].Concurrency)
	assert.Equal(t, 1, *saved.Agents[0].Projects[0].Concurrency)

	updated = callJSON(t, d, "project_update", map[string]any{"target": "o/a", "reset_concurrency": true})
	assert.Equal(t, config.ProjectModeSourceGlobal, updated["concurrency_source"])
	assert.EqualValues(t, saved.Projects.EffectiveConcurrency(), updated["concurrency"])
	saved, err = config.Load("")
	require.NoError(t, err)
	assert.Nil(t, saved.Agents[0].Projects[0].Concurrency)
}

// A saved project that also has a runtime watch takes its mode on the watch
// while a saved-only setting is still written; the saved entry keeps its own
// mode.
func TestProjectUpdate_RuntimeAndSavedSettings(t *testing.T) {
	d, m := setupProjects(t)
	savedProjectConfig(t, m)
	require.NoError(t, m.AddWatchInBackground(projects.Watch{Targets: []string{"o/a"}}))

	updated := callJSON(t, d, "project_update", map[string]any{"target": "o/a", "mode": "manual", "concurrency": 2})
	assert.Equal(t, true, updated["runtime"])
	assert.Equal(t, true, updated["saved"])
	assert.Equal(t, "manual", updated["mode"])
	saved, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, saved.Agents[0].Projects[0].Mode, "the runtime watch holds the mode")
	require.NotNil(t, saved.Agents[0].Projects[0].Concurrency)
	assert.Equal(t, 2, *saved.Agents[0].Projects[0].Concurrency)
}
