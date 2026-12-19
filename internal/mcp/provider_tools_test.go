package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidoctor"
	"github.com/lsegal/aviary/internal/config"
)

// cliNames returns the names provider_cli_list reported, failing the test on
// any CLI the empty PATH should have left uninstalled.
func cliNames(t *testing.T, result map[string]any) []string {
	t.Helper()
	clis, ok := result["clis"].([]any)
	require.True(t, ok, result)
	var names []string
	for _, raw := range clis {
		cli := raw.(map[string]any)
		names = append(names, cli["name"].(string))
		assert.Equal(t, false, cli["installed"], cli["name"])
		assert.Equal(t, "missing", cli["status"], cli["name"])
	}
	return names
}

func TestProviderCLIListReportsEveryDefinition(t *testing.T) {
	d, _ := setupProjects(t)
	t.Setenv("PATH", t.TempDir())
	names := cliNames(t, callJSON(t, d, "provider_cli_list", map[string]any{}))
	for _, want := range []string{"agy", "claude", "cline", "codex", "gemini", "muse", "opencode"} {
		assert.Contains(t, names, want)
	}
	// Aviary runs its own agents in-process; it is not a provider (#494).
	assert.NotContains(t, names, "aviary")
}

// The CLI providers are core providers: they are listed with no Code Loop
// manager at all, and user-defined CLIs come from models.cli_definitions.
func TestProviderCLIListWithoutProjectsReadsModelsDefinitions(t *testing.T) {
	d, _ := setupProjects(t)
	SetDeps(&Deps{})
	t.Setenv("PATH", t.TempDir())
	require.NoError(t, config.Save("", &config.Config{Models: config.ModelsConfig{
		CLIDefinitions: map[string]any{"acme": map[string]any{
			"binary":  "acme-cli",
			"session": map[string]any{"assign": "none"},
			"output":  map[string]any{"format": "text"},
			"args":    map[string]any{"run": []any{map[string]any{"args": []any{"{prompt}"}}}},
		}},
	}}))
	names := cliNames(t, callJSON(t, d, "provider_cli_list", map[string]any{}))
	assert.Contains(t, names, "acme")
	assert.Contains(t, names, "codex")
}

func TestProviderCLIListRejectsInvalidDefinitions(t *testing.T) {
	d, _ := setupProjects(t)
	require.NoError(t, config.Save("", &config.Config{Models: config.ModelsConfig{
		CLIDefinitions: map[string]any{"acme": map[string]any{"name": "other"}},
	}}))
	toolCallContains(t, d, "provider_cli_list", map[string]any{}, "cli_definitions")
}

// stubCLIStatuses replaces the CLI doctor for one test and records the model
// cache each call was handed.
func stubCLIStatuses(t *testing.T, statuses []clidoctor.Status, err error) *[]*clidoctor.ModelCache {
	t.Helper()
	orig := cliStatuses
	t.Cleanup(func() { cliStatuses = orig })
	var caches []*clidoctor.ModelCache
	cliStatuses = func(_ context.Context, _ map[string]any, models *clidoctor.ModelCache) ([]clidoctor.Status, error) {
		caches = append(caches, models)
		return statuses, err
	}
	return &caches
}

// stubInvalidateCLIModels counts provider_cli_list's cache invalidations.
func stubInvalidateCLIModels(t *testing.T) *int {
	t.Helper()
	orig := invalidateCLIModels
	t.Cleanup(func() { invalidateCLIModels = orig })
	calls := 0
	invalidateCLIModels = func() { calls++ }
	return &calls
}

func TestProviderCLIListReportsNilStatusesAsEmptyList(t *testing.T) {
	d, _ := setupProjects(t)
	caches := stubCLIStatuses(t, nil, nil)
	invalidations := stubInvalidateCLIModels(t)

	out, err := d.CallTool(context.Background(), "provider_cli_list", map[string]any{})
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	assert.Equal(t, map[string]any{"clis": []any{}}, result)
	assert.Equal(t, []*clidoctor.ModelCache{cliModelCache}, *caches, "the doctor serves models from the server's cache")
	assert.Zero(t, *invalidations, "cached model lists are kept without refresh_models")
}

func TestProviderCLIListRefreshModelsInvalidatesCache(t *testing.T) {
	d, _ := setupProjects(t)
	caches := stubCLIStatuses(t, []clidoctor.Status{{Name: "codex"}}, nil)
	invalidations := stubInvalidateCLIModels(t)

	result := callJSON(t, d, "provider_cli_list", map[string]any{"refresh_models": true})
	clis, ok := result["clis"].([]any)
	require.True(t, ok, result)
	require.Len(t, clis, 1)
	assert.Equal(t, "codex", clis[0].(map[string]any)["name"])
	assert.Equal(t, 1, *invalidations)
	assert.Len(t, *caches, 1)
}

func TestProviderCLIListReturnsDoctorError(t *testing.T) {
	d, _ := setupProjects(t)
	stubCLIStatuses(t, []clidoctor.Status{{Name: "codex"}}, errors.New("doctor exploded"))

	out, err := d.CallTool(context.Background(), "provider_cli_list", map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "doctor exploded")
	assert.Empty(t, out, "no partial listing accompanies the error")
}

func TestProviderCLIListReturnsConfigLoadError(t *testing.T) {
	d, _ := setupProjects(t)
	caches := stubCLIStatuses(t, nil, nil)
	invalidations := stubInvalidateCLIModels(t)
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("models: [unterminated\n"), 0o600))

	out, err := d.CallTool(context.Background(), "provider_cli_list", map[string]any{"refresh_models": true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing config")
	assert.Empty(t, out)
	assert.Empty(t, *caches, "the doctor does not run without a config")
	assert.Zero(t, *invalidations, "a failed load leaves the model cache alone")
}

// fakeModelsCLI installs a fake CLI named fake on an isolated PATH whose
// models probe lists the lines of the returned file, and defines it in the
// config provider_cli_list loads.
func fakeModelsCLI(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI needs a POSIX shell")
	}
	dir := t.TempDir()
	modelsFile := filepath.Join(dir, "models.txt")
	require.NoError(t, os.WriteFile(modelsFile, []byte("alpha\n"), 0o644))
	script := "#!/bin/sh\nif [ \"$1\" = models ]; then while read -r line; do echo \"$line\"; done < '" + modelsFile + "'; else echo 1.0.0; fi\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aviary-test-fake-cli"), []byte(script), 0o755))
	t.Setenv("PATH", dir)
	require.NoError(t, config.Save("", &config.Config{Models: config.ModelsConfig{
		CLIDefinitions: map[string]any{"fake": map[string]any{
			"binary":  "aviary-test-fake-cli",
			"session": map[string]any{"assign": "none"},
			"output":  map[string]any{"format": "text"},
			"args":    map[string]any{"run": []any{map[string]any{"args": []any{"{prompt}"}}}},
			"doctor":  map[string]any{"models": []any{"{binary}", "models"}},
		}},
	}}))
	return modelsFile
}

// fakeCLIModels returns the models provider_cli_list reported for fake.
func fakeCLIModels(t *testing.T, d *Dispatcher, args map[string]any) []any {
	t.Helper()
	result := callJSON(t, d, "provider_cli_list", args)
	clis, ok := result["clis"].([]any)
	require.True(t, ok, result)
	for _, raw := range clis {
		cli := raw.(map[string]any)
		if cli["name"] == "fake" {
			assert.Equal(t, true, cli["installed"], cli)
			models, _ := cli["models"].([]any)
			return models
		}
	}
	t.Fatalf("provider_cli_list has no fake entry: %v", result)
	return nil
}

// TestProviderCLIListRefreshModelsDropsServerCache runs the real doctor and the
// real default invalidateCLIModels: a cached model list is served until
// refresh_models drops the server's cache, which makes the CLI be asked again.
func TestProviderCLIListRefreshModelsDropsServerCache(t *testing.T) {
	d, _ := setupProjects(t)
	modelsFile := fakeModelsCLI(t)
	origCache := cliModelCache
	t.Cleanup(func() { cliModelCache = origCache })
	cliModelCache = clidoctor.NewModelCache(time.Hour)

	assert.Equal(t, []any{"fake/alpha"}, fakeCLIModels(t, d, map[string]any{}))
	require.NoError(t, os.WriteFile(modelsFile, []byte("beta\n"), 0o644))
	assert.Equal(t, []any{"fake/alpha"}, fakeCLIModels(t, d, map[string]any{}), "the cached list is served without refresh_models")
	assert.Equal(t, []any{"fake/beta"}, fakeCLIModels(t, d, map[string]any{"refresh_models": true}), "refresh_models asks the CLI again")
	assert.Equal(t, []any{"fake/beta"}, fakeCLIModels(t, d, map[string]any{}), "the refreshed list is cached")
}
