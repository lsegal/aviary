package cliagent

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidefs"
)

func builtin(t *testing.T, name string) clidefs.Definition {
	t.Helper()
	registry, err := clidefs.Builtin()
	require.NoError(t, err)
	definition, ok := registry.Lookup(name)
	require.True(t, ok)
	return definition
}

func TestHeadlessMCPNativeFlags(t *testing.T) {
	args, env, cleanup, ok, err := HeadlessMCP(builtin(t, "claude"), "http://127.0.0.1:9/mcp", "tok")
	require.NoError(t, err)
	defer cleanup()
	require.True(t, ok)
	assert.Equal(t, "--mcp-config", args[0])
	assert.Contains(t, args[1], `"url":"http://127.0.0.1:9/mcp"`)
	assert.Contains(t, args[1], "${AVIARY_MCP_TOKEN}")
	assert.Equal(t, []string{"--allowedTools", "mcp__aviary"}, args[2:])
	assert.NotContains(t, args, "--strict-mcp-config", "a job keeps the user's own MCP servers")
	assert.Equal(t, []string{"AVIARY_MCP_TOKEN=tok", "AVIARY_MCP_AUTHORIZATION=Bearer tok"}, env)

	args, _, cleanup, ok, err = HeadlessMCP(builtin(t, "codex"), "http://127.0.0.1:9/mcp", "tok")
	require.NoError(t, err)
	defer cleanup()
	require.True(t, ok)
	assert.Contains(t, strings.Join(args, " "), `mcp_servers.aviary.url="http://127.0.0.1:9/mcp"`)
}

func TestHeadlessMCPDefinitionBlock(t *testing.T) {
	_, env, cleanup, ok, err := HeadlessMCP(builtin(t, "gemini"), "http://127.0.0.1:9/mcp", "tok")
	require.NoError(t, err)
	require.True(t, ok)
	var settings string
	for _, kv := range env {
		if path, found := strings.CutPrefix(kv, "GEMINI_CLI_SYSTEM_SETTINGS_PATH="); found {
			settings = path
		}
	}
	require.NotEmpty(t, settings)
	data, err := os.ReadFile(settings)
	require.NoError(t, err)
	assert.Contains(t, string(data), "http://127.0.0.1:9/mcp")
	cleanup()
	_, err = os.Stat(settings)
	assert.True(t, os.IsNotExist(err), "cleanup removes the settings file")
}

func TestHeadlessMCPWithoutServerOrSupport(t *testing.T) {
	_, _, cleanup, ok, err := HeadlessMCP(builtin(t, "claude"), "", "")
	require.NoError(t, err)
	cleanup()
	assert.False(t, ok)
	_, _, cleanup, ok, err = HeadlessMCP(builtin(t, "opencode"), "http://127.0.0.1:9/mcp", "tok")
	require.NoError(t, err)
	cleanup()
	assert.False(t, ok)
}

func TestHeadlessMCPWiringErrorRunsCleanups(t *testing.T) {
	// Temp files go to a directory of the test's own, so the allow file
	// written before the settings file fails is observable, and removed.
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	definition := clidefs.Definition{
		Name: "wiredcli",
		MCP: &clidefs.MCP{
			Args:      []string{"--settings", "{mcpFile}"},
			AllowFile: &clidefs.MCPAllowFile{Extension: ".toml", Lines: []string{`mcpName = "{mcpName}"`}},
			// NaN has no JSON form, so rendering the settings file fails
			// after the allow file was written.
			File: map[string]any{"timeout": math.NaN()},
		},
	}

	args, env, cleanup, ok, err := HeadlessMCP(definition, "http://127.0.0.1:9/mcp", "tok")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rendering the MCP settings file")
	assert.False(t, ok)
	assert.Nil(t, args)
	assert.Nil(t, env)
	require.NotNil(t, cleanup)
	cleanup()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "the allow file written before the failure is removed")
}
