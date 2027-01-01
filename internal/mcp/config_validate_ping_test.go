package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
)

type validateIssue struct {
	Level   string `json:"level"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func callConfigValidate(t *testing.T, d *Dispatcher) []validateIssue {
	t.Helper()
	out, err := d.CallTool(context.Background(), "config_validate", map[string]any{})
	require.NoError(t, err)
	var issues []validateIssue
	require.NoError(t, json.Unmarshal([]byte(out), &issues))
	return issues
}

func clearProviderPings(t *testing.T, providers ...string) {
	t.Helper()
	reset := func() {
		providerPingMu.Lock()
		defer providerPingMu.Unlock()
		for _, p := range providers {
			delete(providerPingCache, p)
		}
	}
	reset()
	t.Cleanup(reset)
}

func TestConfigValidateReportsPendingPing(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte(`{"data":[{"id":"llama3"}]}`))
	}))
	t.Cleanup(srv.Close)
	saveBaseURIConfig(t, srv.URL)
	clearProviderPings(t, "ollama")
	// Let the background ping finish before the cache is cleared again.
	t.Cleanup(func() {
		close(release)
		require.Eventually(t, func() bool {
			_, active := providerPingActive.Load("ollama")
			return !active
		}, 10*time.Second, 10*time.Millisecond)
	})
	d := useInProcessDispatch(t, &Deps{Agents: agent.NewManager(nil)})

	issues := callConfigValidate(t, d)
	assert.Contains(t, issues, validateIssue{Level: string(config.LevelWarning), Field: "models.ollama", Message: "provider connectivity check pending"})
}

func TestConfigValidateDoesNotRepeatModelIssuesAsPingErrors(t *testing.T) {
	useTempStore(t)
	require.NoError(t, config.Save("", &config.Config{Agents: []config.AgentConfig{
		{Name: "creds", Model: config.Models("anthropic/claude-sonnet-4-5"), Fallbacks: []string{"noslash", "bogusprov/x", "openai/gpt-5"}},
	}}))
	clearProviderPings(t, "anthropic", "bogusprov", "openai")
	d := useInProcessDispatch(t, &Deps{Agents: agent.NewManager(nil)})

	check := func(issues []validateIssue) {
		t.Helper()
		var anthropic int
		fields := map[string]string{}
		for _, iss := range issues {
			assert.False(t, strings.HasPrefix(iss.Field, "models."), "unexpected provider issue %+v", iss)
			if strings.Contains(iss.Message, "anthropic:default") {
				anthropic++
			}
			fields[iss.Field] = iss.Level
		}
		assert.Equal(t, 1, anthropic)
		assert.Equal(t, string(config.LevelWarning), fields["agents[0].model"])
		assert.Equal(t, string(config.LevelError), fields["agents[0].fallbacks[0]"])
		assert.Equal(t, string(config.LevelError), fields["agents[0].fallbacks[1]"])
		assert.Equal(t, string(config.LevelWarning), fields["agents[0].fallbacks[2]"])
	}
	check(callConfigValidate(t, d))
	// No ping is started for these providers, so a later call is unchanged.
	time.Sleep(50 * time.Millisecond)
	check(callConfigValidate(t, d))
	for _, p := range []string{"anthropic", "bogusprov", "openai"} {
		_, active := providerPingActive.Load(p)
		assert.False(t, active, p)
	}
}
