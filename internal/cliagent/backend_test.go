package cliagent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/llm"
)

// useBackendRegistry installs a registry with one definition that declares an
// mcp block and one that does not, neither of them claude or codex.
func useBackendRegistry(t *testing.T) {
	t.Helper()
	none := clidefs.Session{Assign: clidefs.AssignNone}
	text := clidefs.Output{Format: "text"}
	run := clidefs.Args{Run: []clidefs.Fragment{{Args: []string{"{approval}"}}, {Args: []string{"-p", "{prompt}"}}}}
	registry, err := clidefs.NewRegistry(
		clidefs.Definition{Name: "wired", Binary: "/opt/wired/bin/wired-cli", Session: none, Output: text, Args: run, MCP: &clidefs.MCP{Args: []string{"--mcp-url", "{mcpUrl}", "--token-env", "{mcpTokenEnv}"}, ToolPrefix: "mcp_{mcpName}_"}},
		clidefs.Definition{Name: "plain", Binary: "plain-cli", Session: none, Output: text, Args: run},
	)
	require.NoError(t, err)
	llm.SetCLIProviderRegistry(registry)
	t.Cleanup(func() { llm.SetCLIProviderRegistry(nil) })
}

func TestBackend_ServesAviaryTools(t *testing.T) {
	useBackendRegistry(t)
	tests := []struct {
		backend Backend
		want    bool
	}{
		// claude and codex keep Aviary's tools in their native form, whether
		// or not the registry in force defines them.
		{Claude, true},
		{Codex, true},
		{"wired", true},
		{"plain", false},
		{"unknown", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.backend), func(t *testing.T) {
			assert.Equal(t, tt.want, tt.backend.ServesAviaryTools())
		})
	}
}

func TestBackend_Binary(t *testing.T) {
	useBackendRegistry(t)
	tests := []struct {
		backend Backend
		want    string
	}{
		{"wired", "/opt/wired/bin/wired-cli"},
		{"plain", "plain-cli"},
		// Without a definition the backend's own name is the executable.
		{Claude, "claude"},
		{"unknown", "unknown"},
	}
	for _, tt := range tests {
		t.Run(string(tt.backend), func(t *testing.T) {
			assert.Equal(t, tt.want, tt.backend.Binary())
			assert.Equal(t, tt.want, Options{Backend: tt.backend}.binary())
		})
	}
	assert.Equal(t, "/override", Options{Backend: "wired", Binary: "/override"}.binary(), "an explicit binary wins")
}
