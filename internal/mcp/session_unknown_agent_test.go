package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// agentFiles lists every path under the agents directory.
func agentFiles(t *testing.T) []string {
	t.Helper()
	root := filepath.Join(store.DataDir(), store.DirAgents)
	var files []string
	require.NoError(t, filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		files = append(files, path)
		return err
	}))
	return files
}

func sessionToolsConfig() *config.Config {
	return &config.Config{Agents: []config.AgentConfig{
		{Name: "Alpha", Model: config.Models("test/x")},
		{Name: "beta", Model: config.Models("test/x")},
	}}
}

func TestSessionTools_UnknownAgentCreatesNothing(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())
	before := agentFiles(t)

	for _, tool := range []string{"session_list", "session_create", "session_stop"} {
		for _, name := range []string{"ghost", "../../escape"} {
			assert.Contains(t, tcCall(t, d, tool, map[string]any{"agent": name}), `agent "`+name+`" not found`, tool)
		}
		assert.Contains(t, tcCall(t, d, tool, map[string]any{"agent": "   "}), "required", tool)
	}
	assert.Equal(t, before, agentFiles(t))
}

func TestSessionTools_AgentNameIgnoresCase(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())

	// Alpha has no directory yet, so only the configuration knows its case.
	var created struct {
		ID      string `json:"id"`
		AgentID string `json:"agent_id"`
	}
	require.NoError(t, json.Unmarshal([]byte(tcCall(t, d, "session_create", map[string]any{"agent": " alpha "})), &created))
	assert.Equal(t, "Alpha", created.AgentID)

	listed := tcCall(t, d, "session_list", map[string]any{"agent": "ALPHA"})
	assert.Contains(t, listed, created.ID)
	assert.Contains(t, listed, `"agent_id": "Alpha"`)

	assert.Contains(t, tcCall(t, d, "session_stop", map[string]any{"agent": "alpha", "session": created.ID}), "no active work")
}

func TestSessionTools_BuiltInAgent(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())

	assert.Contains(t, tcCall(t, d, "session_create", map[string]any{"agent": config.ProjectsAgentName}), `"agent_id": "projects"`)
	assert.Contains(t, tcCall(t, d, "session_list", map[string]any{"agent": config.ProjectsAgentName}), `"name": "main"`)
}

func TestSessionStop_NeverCreatesSession(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())
	before := agentFiles(t)

	assert.Contains(t, tcCall(t, d, "session_stop", map[string]any{"agent": "beta", "session": "nosuch"}),
		`session "nosuch" not found for agent "beta"`)
	assert.Contains(t, tcCall(t, d, "session_stop", map[string]any{"agent": "beta"}), `session "main" has no active work`)
	assert.Equal(t, before, agentFiles(t))
}
