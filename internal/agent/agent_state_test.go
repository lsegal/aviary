package agent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
)

// agentListState returns the state List reports for the named agent.
func agentListState(t *testing.T, m *Manager, name string) domain.AgentState {
	t.Helper()
	for _, a := range m.List() {
		if a.Name == name {
			return a.State
		}
	}
	t.Fatalf("agent %q not listed", name)
	return ""
}

// List reports an agent as running while a prompt is in flight and idle
// once it finishes (issue #1941).
func TestManager_ListReportsRunningWhilePromptActive(t *testing.T) {
	setTestDataDir(t)
	provider := newBlockingProvider()
	m := NewManager(nil)
	runner := newTestRunner(m, "gamma", "gamma", provider)
	m.order = []string{"gamma"}
	t.Cleanup(runner.Wait)

	assert.Equal(t, domain.AgentStateIdle, agentListState(t, m, "gamma"))

	runner.Prompt(context.Background(), "slow")
	select {
	case <-provider.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("prompt never reached the provider")
	}
	assert.Equal(t, domain.AgentStateRunning, agentListState(t, m, "gamma"))
	assert.NotEqual(t, domain.AgentStateRunning, runner.Agent().State, "List reports a snapshot without changing the runner's agent")

	close(provider.release)
	runner.Wait()
	assert.Equal(t, domain.AgentStateIdle, agentListState(t, m, "gamma"))
}

// A runner that replaced another on a config change reports running while
// its predecessor still finishes a prompt.
func TestAgentRunner_StateIncludesPredecessorPrompts(t *testing.T) {
	setTestDataDir(t)
	provider := newBlockingProvider()
	m := NewManager(nil)
	old := newTestRunner(m, "gamma", "gamma", provider)
	t.Cleanup(old.Wait)

	old.Prompt(context.Background(), "slow")
	select {
	case <-provider.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("prompt never reached the provider")
	}
	next := newTestRunner(m, "gamma", "gamma", &mockProvider{})
	next.succeed(old)
	assert.Equal(t, domain.AgentStateRunning, next.State())

	close(provider.release)
	next.Wait()
	assert.Equal(t, domain.AgentStateIdle, next.State())
}

// A runner shut down by Aviary reports stopped. A stop request leaves the
// agent usable, so it reports idle again.
func TestAgentRunner_StateStopped(t *testing.T) {
	runner := NewAgentRunner(&domain.Agent{ID: "gamma", Name: "gamma"}, nil, &mockProvider{}, nil)
	require.Equal(t, domain.AgentStateIdle, runner.State())
	runner.Stop()
	assert.Equal(t, domain.AgentStateIdle, runner.State(), "a stopped agent still takes prompts")
	runner.Interrupt()
	assert.Equal(t, domain.AgentStateStopped, runner.State())
}
