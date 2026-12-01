package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSaveKeyFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	return path
}

func TestSaveKeyKeepsCommentsAndOrder(t *testing.T) {
	path := writeSaveKeyFile(t, "# top\nbrowser:\n  binary: /opt/chromium # pinned\nserver:\n  port: 16999\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 17001

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# top\nbrowser:\n  binary: /opt/chromium # pinned\nserver:\n  port: 17001\n", string(data))
	backup, err := os.ReadFile(filepath.Join(filepath.Dir(path), "backups", "aviary.yml.bak.1"))
	require.NoError(t, err)
	assert.Contains(t, string(backup), "port: 16999")
}

func TestSaveKeyFillsEmptyParentMapping(t *testing.T) {
	path := writeSaveKeyFile(t, "server: # settings\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 9000

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "# settings")
	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9000, got.Server.Port)
}

func TestSaveKeyRemovesOmittedValue(t *testing.T) {
	path := writeSaveKeyFile(t, "# keep\nbrowser:\n  cdp_port: 9333\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Browser.CDPPort = 0

	require.NoError(t, SaveKey(path, cfg, []string{"browser", "cdp_port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "# keep")
	assert.NotContains(t, string(data), "cdp_port")
}

func TestSaveKeyFallsBackToSaveForMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := &Config{}
	cfg.Server.Port = 9001

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9001, got.Server.Port)
}

func TestSaveKeyFallsBackWhenParentIsNotMapping(t *testing.T) {
	path := writeSaveKeyFile(t, "server: 5\n")
	cfg := &Config{}
	cfg.Server.Port = 9002

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9002, got.Server.Port)
}
