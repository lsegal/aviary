package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/llm"
)

// skipUnlessPermissionsEnforced skips tests that rely on a read-only
// directory refusing writes, which Windows and root do not honor.
func skipUnlessPermissionsEnforced(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
}

// readOnlyDir makes dir read-only for the rest of the test.
func readOnlyDir(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o750) })
}

// failingYAMLMarshaler cannot be encoded as YAML.
type failingYAMLMarshaler struct{}

func (failingYAMLMarshaler) MarshalYAML() (any, error) {
	return nil, errors.New("cannot encode")
}

func TestTaskConfigUnmarshalYAMLErrors(t *testing.T) {
	var task TaskConfig
	err := yaml.Unmarshal([]byte("[not, a, task]"), &task)
	require.Error(t, err)

	err = yaml.Unmarshal([]byte("name: t\nrun_agent: [a, b]\n"), &task)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot unmarshal")
}

func TestSchedulerConfigUnmarshalJSONError(t *testing.T) {
	var s SchedulerConfig
	require.Error(t, s.UnmarshalJSON([]byte(`{"precompute_tasks":"yes"}`)))
	require.Error(t, s.UnmarshalJSON([]byte(`{`)))
}

func TestProviderOptions(t *testing.T) {
	var nilCfg *Config
	opts, ok := nilCfg.ProviderOptions("openai")
	assert.False(t, ok)
	assert.Equal(t, llm.ProviderOptions{}, opts)

	cfg := &Config{Models: ModelsConfig{Providers: map[string]ProviderConfig{
		"openai": {Auth: "auth:openai:default", BaseURI: "http://localhost:1234/v1"},
	}}}
	opts, ok = cfg.ProviderOptions("  openai ")
	assert.True(t, ok)
	assert.Equal(t, llm.ProviderOptions{Auth: "auth:openai:default", BaseURI: "http://localhost:1234/v1"}, opts)

	opts, ok = cfg.ProviderOptions("anthropic")
	assert.False(t, ok)
	assert.Equal(t, llm.ProviderOptions{}, opts)
}

func TestEffectiveAgentModel(t *testing.T) {
	models := ModelsConfig{Defaults: &ModelDefaults{Model: Models("openai/gpt-5", "anthropic/claude-opus-5-5")}}
	assert.Equal(t, "openai/gpt-5", EffectiveAgentModel(AgentConfig{}, models))
	assert.Equal(t, "anthropic/claude-sonnet-5-5",
		EffectiveAgentModel(AgentConfig{Model: Models("anthropic/claude-sonnet-5-5")}, models))
	assert.Empty(t, EffectiveAgentModel(AgentConfig{}, ModelsConfig{}))
}

func TestExpandHomePathWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "")
	assert.Equal(t, "~/notes", ExpandHomePath("~/notes"))
}

func TestNormalizeDropsEmptyModelDefaults(t *testing.T) {
	cfg := &Config{Models: ModelsConfig{Defaults: &ModelDefaults{}}}
	normalize(cfg)
	assert.Nil(t, cfg.Models.Defaults)
}

func TestDefaultPathHomeFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	orig := goTestConfigHome
	goTestConfigHome = func() string { return "" }
	t.Cleanup(func() { goTestConfigHome = orig })

	assert.Equal(t, filepath.Join(home, ".config", "aviary", "aviary.yaml"), DefaultPath())
}

func TestApplyFoldedStyleNilNode(t *testing.T) {
	assert.NotPanics(t, func() { applyFoldedStyle(nil, false) })
}

func TestSaveErrors(t *testing.T) {
	t.Run("config dir is a file", func(t *testing.T) {
		dir := t.TempDir()
		blocker := filepath.Join(dir, "blocker")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))
		err := Save(filepath.Join(blocker, "aviary.yaml"), &Config{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "creating config dir")
	})

	t.Run("backup fails", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "aviary.yaml")
		require.NoError(t, os.Mkdir(path, 0o750))
		err := Save(path, &Config{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reading existing config for backup")
	})

	t.Run("unencodable value", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "aviary.yaml")
		cfg := &Config{Models: ModelsConfig{CLIDefinitions: map[string]any{"bad": failingYAMLMarshaler{}}}}
		err := Save(path, cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "building config yaml node")
		_, statErr := os.Stat(path)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("write fails", func(t *testing.T) {
		skipUnlessPermissionsEnforced(t)
		dir := t.TempDir()
		readOnlyDir(t, dir)
		err := Save(filepath.Join(dir, "aviary.yaml"), &Config{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "writing config")
	})
}

func TestBackupConfigFileErrors(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		require.NoError(t, os.WriteFile(path, []byte("server: {}\n"), 0o600))
		return path, filepath.Join(dir, "backups")
	}

	t.Run("backups is a file", func(t *testing.T) {
		path, backups := setup(t)
		require.NoError(t, os.WriteFile(backups, nil, 0o600))
		err := backupConfigFile(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "creating backup dir")
	})

	t.Run("oldest backup cannot be removed", func(t *testing.T) {
		path, backups := setup(t)
		oldest := filepath.Join(backups, "aviary.yml.bak.5")
		require.NoError(t, os.MkdirAll(oldest, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(oldest, "keep"), nil, 0o600))
		err := backupConfigFile(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "removing oldest backup")
	})

	t.Run("rotation fails", func(t *testing.T) {
		skipUnlessPermissionsEnforced(t)
		path, backups := setup(t)
		require.NoError(t, os.MkdirAll(backups, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(backups, "aviary.yml.bak.1"), []byte("old"), 0o600))
		readOnlyDir(t, backups)
		err := backupConfigFile(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rotating backup 1")
	})

	t.Run("backup write fails", func(t *testing.T) {
		skipUnlessPermissionsEnforced(t)
		path, backups := setup(t)
		require.NoError(t, os.MkdirAll(backups, 0o750))
		readOnlyDir(t, backups)
		err := backupConfigFile(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "writing config backup")
	})
}

func TestRestoreLatestBackupErrors(t *testing.T) {
	t.Run("backup is unreadable", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "backups", "aviary.yml.bak.1"), 0o750))
		err := RestoreLatestBackup(filepath.Join(dir, "aviary.yaml"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reading latest config backup")
	})

	t.Run("config path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "backups"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "backups", "aviary.yml.bak.1"), []byte("server: {}\n"), 0o600))
		path := filepath.Join(dir, "aviary.yaml")
		require.NoError(t, os.Mkdir(path, 0o750))
		err := RestoreLatestBackup(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "restoring config from backup")
	})
}

func TestLoadErrors(t *testing.T) {
	t.Run("alternate file unreadable", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, "aviary.yml"), 0o750))
		_, err := Load(filepath.Join(dir, "aviary.yaml"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reading config "+filepath.Join(dir, "aviary.yml"))
	})

	t.Run("malformed yaml", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "aviary.yaml")
		require.NoError(t, os.WriteFile(path, []byte("server: [unclosed\n"), 0o600))
		_, err := Load(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "parsing config "+path)
	})
}

func TestLoadKeepsInlineTasksWhenTaskFilesFail(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AVIARY_CONFIG_BASE_DIR", dir)
	path := filepath.Join(dir, "aviary.yaml")
	// "[" makes the agent's task-file glob pattern malformed.
	require.NoError(t, os.WriteFile(path, []byte(`agents:
  - name: "bad["
    tasks:
      - name: inline
        prompt: hello
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Len(t, cfg.Agents, 1)
	require.Len(t, cfg.Agents[0].Tasks, 1)
	assert.Equal(t, "inline", cfg.Agents[0].Tasks[0].Name)
}
