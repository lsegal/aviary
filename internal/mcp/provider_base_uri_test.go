package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/testenv/fakemodel"
)

// saveBaseURIConfig saves a config whose agent "beta" runs on an Ollama
// endpoint at baseURI.
func saveBaseURIConfig(t *testing.T, baseURI string) {
	t.Helper()
	useTempStore(t)
	require.NoError(t, config.Save("", &config.Config{
		Agents: []config.AgentConfig{{Name: "beta", Model: config.Models("ollama/llama3")}},
		Models: config.ModelsConfig{Providers: map[string]config.ProviderConfig{
			"ollama": {BaseURI: baseURI},
		}},
	}))
}

func TestInProcessAgentRunUsesConfiguredBaseURI(t *testing.T) {
	model := fakemodel.New(fakemodel.Reply("hello from base_uri"))
	saveBaseURIConfig(t, model.Serve(t))
	d := useInProcessDispatch(t, &Deps{})
	// Leave the deps for the dispatcher to build, as a CLI run does.
	globalDeps, depsSet = &Deps{}, false
	t.Cleanup(func() {
		agent.SetToolClientFactory(nil)
		if mgr := globalDeps.Agents; mgr != nil {
			mgr.Stop()
		}
	})

	out, err := d.CallTool(context.Background(), "agent_run", map[string]any{"name": "beta", "message": "hi"})
	require.NoError(t, err)
	assert.Equal(t, "hello from base_uri", out)
	assert.NotEmpty(t, model.Requests())
}

func TestConfigValidatePingsConfiguredBaseURI(t *testing.T) {
	paths := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case paths <- r.URL.Path:
		default:
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"llama3"}]}`))
	}))
	t.Cleanup(srv.Close)
	saveBaseURIConfig(t, srv.URL)
	clearPing := func() {
		providerPingMu.Lock()
		defer providerPingMu.Unlock()
		delete(providerPingCache, "ollama")
	}
	clearPing()
	t.Cleanup(clearPing)
	d := useInProcessDispatch(t, &Deps{Agents: agent.NewManager(nil)})

	_, err := d.CallTool(context.Background(), "config_validate", map[string]any{})
	require.NoError(t, err)
	// The ping runs in the background; a later call reports its result.
	require.Eventually(t, func() bool {
		providerPingMu.RLock()
		defer providerPingMu.RUnlock()
		_, cached := providerPingCache["ollama"]
		return cached
	}, 10*time.Second, 10*time.Millisecond)

	out, err := d.CallTool(context.Background(), "config_validate", map[string]any{})
	require.NoError(t, err)
	assert.NotContains(t, out, "models.ollama")
	select {
	case path := <-paths:
		assert.Equal(t, "/v1/models", path)
	default:
		t.Fatal("config_validate did not reach the configured base_uri")
	}
}

func TestTaskCompilationUsesConfiguredBaseURI(t *testing.T) {
	model := fakemodel.New(fakemodel.Reply(`{"steps":[{"kind":"deterministic","deterministic":true}]}`))
	saveBaseURIConfig(t, model.Serve(t))

	provider, err := compileTaskProvider("ollama/llama3")
	require.NoError(t, err)
	_, err = analyzeTaskDeterminism(context.Background(), provider, "ollama/llama3", "check the site", "", nil, false)
	require.NoError(t, err)
	assert.NotEmpty(t, model.Requests())
}

func TestCompileTaskProviderReportsUnreadableConfig(t *testing.T) {
	useTempStore(t)
	require.NoError(t, config.Save("", &config.Config{}))
	tcCorruptConfig(t)

	_, err := compileTaskProvider("ollama/llama3")
	require.ErrorContains(t, err, "loading config")
}
