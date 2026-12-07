package mcp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/store"
)

func TestAgentTools_UnknownAgentCreatesNothing(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())
	before := agentFiles(t)

	for _, name := range []string{"ghost", "../../escape"} {
		want := `agent "` + name + `" not found`
		for _, session := range []string{"", "work"} {
			assert.Contains(t, tcCall(t, d, "agent_run", map[string]any{"name": name, "session": session, "message": "hi"}), want)
			assert.Contains(t, tcCall(t, d, "agent_run_script", map[string]any{"agent": name, "session": session, "script": "print(1)"}), want)
			assert.Contains(t, tcCall(t, d, "agent_stop", map[string]any{"name": name, "session": session}), want)
		}
	}
	assert.Equal(t, before, agentFiles(t))
}

func TestAgentRunScript_UnknownAgentFromContext(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())
	before := agentFiles(t)

	ctx := agent.WithSessionAgentID(t.Context(), "ghost")
	assert.Contains(t, tcCallCtx(ctx, t, d, "agent_run_script", map[string]any{"script": "print(1)"}), `agent "ghost" not found`)
	assert.Equal(t, before, agentFiles(t))
}

func TestAgentStop_NeverCreatesSession(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())
	before := agentFiles(t)

	assert.Contains(t, tcCall(t, d, "agent_stop", map[string]any{"name": "beta", "session": "nosuch"}),
		`session "nosuch" not found for agent "beta"`)
	assert.Equal(t, `agent "beta" stopped (session main)`, tcCall(t, d, "agent_stop", map[string]any{"name": "beta", "session": "main"}))
	assert.Equal(t, before, agentFiles(t))
}

func TestAgentTools_ConfiguredAgentCreatesNamedSession(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())

	// A stop message returns before any model call, after the session exists.
	assert.Contains(t, tcCall(t, d, "agent_run", map[string]any{"name": "alpha", "session": "work", "message": "/stop"}), "no active work")
	assert.NotEmpty(t, store.FindSessionPath("Alpha", "work"))

	out := tcCall(t, d, "agent_run_script", map[string]any{"agent": "alpha", "session": "script", "script": "print(environment.agent_id)"})
	assert.Equal(t, "Alpha", strings.TrimSpace(out))
	assert.NotEmpty(t, store.FindSessionPath("Alpha", "script"))
}
