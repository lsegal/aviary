package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/models"
)

// useModelsConfig points cfgFile and the auth store at a temp dir holding the
// given YAML config, so no real user config or credentials are read.
func useModelsConfig(t *testing.T, yaml string) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	path := filepath.Join(base, "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	cfgFile = path
	t.Cleanup(func() { cfgFile = "" })
}

// newModelListServer serves an OpenAI-compatible /v1/models list and counts
// the requests it receives.
func newModelListServer(t *testing.T, ids ...string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		data := make([]map[string]string, 0, len(ids))
		for _, id := range ids {
			data = append(data, map[string]string{"id": id})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestRunModelsList_All(t *testing.T) {
	useModelsConfig(t, "")
	var out bytes.Buffer
	require.NoError(t, runModelsList(&out, ""))
	text := out.String()
	assert.Contains(t, text, "MODEL")
	assert.Contains(t, text, "INPUT")
	assert.Contains(t, text, "OUTPUT")
	assert.Contains(t, text, "TYPE")
	assert.Contains(t, text, "anthropic/claude-sonnet-4-6")
	assert.Contains(t, text, "openai-codex/gpt-6-astra")
}

// TestRunModelsList_MarksTextOnlyModels checks that a catalog model without
// image input is labelled "text only" and an image-capable one is not.
func TestRunModelsList_MarksTextOnlyModels(t *testing.T) {
	models.UseCatalog([]models.Entry{
		{ID: "openai/text-model", InputTokens: 1000, OutputTokens: 100},
		{ID: "openai/vision-model", InputTokens: 1000, OutputTokens: 100, SupportsImageInput: true},
	})
	t.Cleanup(models.UseEmbeddedCatalog)
	var out bytes.Buffer
	require.NoError(t, runModelsList(&out, "openai"))
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 3)
	assert.Contains(t, lines[1], "openai/text-model")
	assert.Contains(t, lines[1], "text only")
	assert.Contains(t, lines[2], "openai/vision-model")
	assert.NotContains(t, lines[2], "text only")
}

func TestRunModelsList_FilterProvider(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, runModelsList(&out, "openai"))
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Greater(t, len(lines), 1)
	for _, line := range lines[1:] {
		assert.True(t, strings.HasPrefix(strings.TrimSpace(line), "openai/"))
	}
}

func TestRunModelsList_UnknownProvider(t *testing.T) {
	var out bytes.Buffer
	err := runModelsList(&out, "bogus")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown provider "bogus"`)
}

func TestRunModelsList_DynamicProviderRows(t *testing.T) {
	for _, provider := range []string{"vllm", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			srv, hits := newModelListServer(t, "alpha", " ", "beta")
			useModelsConfig(t, "models:\n  providers:\n    "+provider+":\n      base_uri: "+srv.URL+"\n")

			var out bytes.Buffer
			require.NoError(t, runModelsList(&out, provider))
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			require.Len(t, lines, 3)
			assert.Equal(t, []string{"MODEL", "INPUT", "OUTPUT", "TYPE"}, strings.Fields(lines[0]))
			assert.Equal(t, []string{provider + "/alpha", "-", "-"}, strings.Fields(lines[1]))
			assert.Equal(t, []string{provider + "/beta", "-", "-"}, strings.Fields(lines[2]))
			assert.Equal(t, int32(1), hits.Load())
		})
	}
}

func TestRunModelsList_AllIncludesConfiguredDynamicProviders(t *testing.T) {
	vllm, _ := newModelListServer(t, "served-vllm")
	ollama, _ := newModelListServer(t, "served-ollama")
	useModelsConfig(t, "models:\n  providers:\n    vllm:\n      base_uri: "+vllm.URL+"\n    ollama:\n      base_uri: "+ollama.URL+"\n")

	var out bytes.Buffer
	require.NoError(t, runModelsList(&out, ""))
	text := out.String()
	assert.Contains(t, text, "anthropic/claude-sonnet-4-6")
	assert.Contains(t, text, "vllm/served-vllm")
	assert.Contains(t, text, "ollama/served-ollama")
	assert.Less(t, strings.Index(text, "vllm/served-vllm"), strings.Index(text, "ollama/served-ollama"))
}

func TestRunModelsList_DynamicProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	useModelsConfig(t, "models:\n  providers:\n    ollama:\n      base_uri: "+srv.URL+"\n")

	var out bytes.Buffer
	err := runModelsList(&out, "ollama")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ollama models")
	assert.Contains(t, err.Error(), "boom")
	assert.Empty(t, out.String(), "nothing is flushed when listing fails")
}

func TestRunModelsList_ConfigLoadError(t *testing.T) {
	useModelsConfig(t, "models: [not, a, mapping\n")

	var out bytes.Buffer
	err := runModelsList(&out, "vllm")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing config")
}

func TestListDynamicModels_StaticProviderIsSkipped(t *testing.T) {
	useModelsConfig(t, "models: [not, a, mapping\n")

	names, err := listDynamicModels("anthropic", true)
	require.NoError(t, err)
	assert.Nil(t, names)
}

func TestListDynamicModels_UnconfiguredProviderWithoutDefault(t *testing.T) {
	useModelsConfig(t, "")
	dynamicModelsContext = func() (context.Context, context.CancelFunc) {
		t.Fatal("an unconfigured provider must not be queried")
		return nil, nil
	}
	t.Cleanup(func() { dynamicModelsContext = defaultDynamicModelsContext })

	for _, provider := range []string{"vllm", "ollama"} {
		names, err := listDynamicModels(provider, false)
		require.NoError(t, err)
		assert.Nil(t, names)
	}
}

func TestListDynamicModels_UnconfiguredProviderWithDefault(t *testing.T) {
	useModelsConfig(t, "")
	// A cancelled context fails the request before it dials, so the default
	// local endpoint is targeted without touching the network.
	dynamicModelsContext = func() (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, cancel
	}
	t.Cleanup(func() { dynamicModelsContext = defaultDynamicModelsContext })

	_, err := listDynamicModels("vllm", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "http://127.0.0.1:8000/v1/models")
	assert.ErrorIs(t, err, context.Canceled)

	_, err = listDynamicModels("ollama", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ollama models")
	assert.ErrorIs(t, err, context.Canceled)
}

func TestFormatTokenCount(t *testing.T) {
	cases := map[int]string{
		0:         "0",
		999:       "999",
		1_000:     "1k",
		8_192:     "8.2k",
		200_000:   "200k",
		999_999:   "1000.0k",
		1_000_000: "1.00M",
		1_048_576: "1.05M",
		2_500_000: "2.50M",
	}
	for n, want := range cases {
		assert.Equal(t, want, formatTokenCount(n), "formatTokenCount(%d)", n)
	}
}

func TestModelsCommands_UseProviderFlag(t *testing.T) {
	srv, _ := newModelListServer(t, "from-flag")
	useModelsConfig(t, "models:\n  providers:\n    vllm:\n      base_uri: "+srv.URL+"\n")
	prev := modelsProvider
	modelsProvider = "vllm"
	t.Cleanup(func() { modelsProvider = prev })

	for _, cmd := range []*cobra.Command{modelsCmd, modelsListCmd} {
		var out bytes.Buffer
		cmd.SetOut(&out)
		require.NoError(t, cmd.RunE(cmd, nil), cmd.Name())
		cmd.SetOut(nil)
		assert.Contains(t, out.String(), "vllm/from-flag", cmd.Name())
		assert.NotContains(t, out.String(), "anthropic/", cmd.Name())
	}
}

// useCatalogServer serves body as the model catalog for the test and
// restores the embedded catalog afterwards.
func useCatalogServer(t *testing.T, status int, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	prev := catalogURL
	catalogURL = srv.URL
	t.Cleanup(func() { catalogURL = prev })
	models.UseEmbeddedCatalog()
	t.Cleanup(models.UseEmbeddedCatalog)
}

const cmdTestCatalog = `[{"id":"acme/rocket-1","input_tokens":2000,"output_tokens":100,"supports_image_input":true}]`

func TestRunModelsUpdate_DownloadsCatalogThenListsIt(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusOK, cmdTestCatalog)

	var out bytes.Buffer
	require.NoError(t, runModelsUpdate(context.Background(), &out))
	assert.Contains(t, out.String(), "Model catalog updated (1 models)")
	data, err := os.ReadFile(catalogCachePath())
	require.NoError(t, err)
	assert.Equal(t, cmdTestCatalog, string(data))
	assert.Equal(t, filepath.Join(filepath.Dir(cfgFile), "cache", "catalog.json"), catalogCachePath())

	out.Reset()
	require.NoError(t, runModelsUpdate(context.Background(), &out))
	assert.Contains(t, out.String(), "already current")

	// A later process loads the cache in place of the embedded catalog.
	models.UseEmbeddedCatalog()
	loadCachedCatalog()
	out.Reset()
	require.NoError(t, runModelsList(&out, "acme"))
	assert.Contains(t, out.String(), "acme/rocket-1")
}

func TestRunModelsUpdate_FailureReportsReasonAndKeepsCatalog(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusInternalServerError, "boom")
	embedded := models.List()

	err := runModelsUpdate(context.Background(), &bytes.Buffer{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "model catalog update failed")
	assert.Contains(t, err.Error(), "500")
	assert.NoFileExists(t, catalogCachePath())
	assert.Equal(t, embedded, models.List())
}

// Without a catalog URL, as in a Go test that sets none, the update fails
// before any request and leaves the catalog and its cache alone.
func TestRunModelsUpdate_NoCatalogURL(t *testing.T) {
	useModelsConfig(t, "")
	prev := catalogURL
	catalogURL = ""
	t.Cleanup(func() { catalogURL = prev })
	embedded := models.List()

	var out bytes.Buffer
	err := runModelsUpdate(context.Background(), &out)
	require.EqualError(t, err, "model catalog update failed: no catalog URL is configured")
	assert.Empty(t, out.String())
	assert.NoFileExists(t, catalogCachePath())
	assert.Equal(t, embedded, models.List())
}

// A failure writing the listing to the output is returned from Flush.
func TestRunModelsList_OutputWriteError(t *testing.T) {
	w := &failingWriter{}
	require.ErrorIs(t, runModelsList(w, "openai"), errToolWrite)
	assert.Equal(t, 1, w.writes, "the listing is written once, at Flush")
}

func TestRefreshCatalogInBackground_SkipsWithoutURL(t *testing.T) {
	useModelsConfig(t, "")
	prev := catalogURL
	catalogURL = ""
	t.Cleanup(func() { catalogURL = prev })
	refreshCatalogInBackground(context.Background())
	assert.NoFileExists(t, catalogCachePath())
}

func TestRefreshCatalogInBackground_DownloadsCatalog(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusOK, cmdTestCatalog)
	refreshCatalogInBackground(context.Background())
	require.Eventually(t, func() bool {
		_, ok := models.Lookup("acme/rocket-1")
		return ok
	}, 5*time.Second, 10*time.Millisecond)
	assert.FileExists(t, catalogCachePath())
}

// The update subcommand downloads the catalog using the command's context and
// writes its report to the command's output.
func TestModelsUpdateCmd_WritesReportToCommandOutput(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusOK, cmdTestCatalog)

	var out bytes.Buffer
	modelsUpdateCmd.SetOut(&out)
	modelsUpdateCmd.SetContext(context.Background())
	t.Cleanup(func() {
		modelsUpdateCmd.SetOut(nil)
		modelsUpdateCmd.SetContext(nil) //nolint:staticcheck // restore the unset context
	})
	require.NoError(t, modelsUpdateCmd.RunE(modelsUpdateCmd, nil))
	assert.Contains(t, out.String(), "Model catalog updated (1 models) at "+catalogCachePath())
	assert.FileExists(t, catalogCachePath())
}

// A command run without a context still downloads the catalog.
func TestRunModelsUpdate_NilContextUsesBackground(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusOK, cmdTestCatalog)

	var ctx context.Context
	var out bytes.Buffer
	require.NoError(t, runModelsUpdate(ctx, &out))
	assert.Contains(t, out.String(), "Model catalog updated (1 models)")
	_, ok := models.Lookup("acme/rocket-1")
	assert.True(t, ok, "the downloaded catalog is active")
}

// A write failure while reporting the update is returned, after the catalog
// was already saved.
func TestRunModelsUpdate_ReportWriteError(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusOK, cmdTestCatalog)

	err := runModelsUpdate(context.Background(), &failingWriter{})
	require.ErrorIs(t, err, errToolWrite)
	assert.FileExists(t, catalogCachePath())
}

// writeCatalogModels stops at, and returns, the first failing row write.
func TestWriteCatalogModels_WriteError(t *testing.T) {
	w := &failingWriter{ok: 1}
	err := writeCatalogModels(w, "openai")
	require.ErrorIs(t, err, errToolWrite)
	assert.Equal(t, 2, w.writes, "no rows are written after the failure")
}

// writeDynamicModels stops at, and returns, the first failing row write.
func TestWriteDynamicModels_WriteError(t *testing.T) {
	srv, _ := newModelListServer(t, "alpha", "beta", "gamma")
	useModelsConfig(t, "models:\n  providers:\n    vllm:\n      base_uri: "+srv.URL+"\n")

	w := &failingWriter{ok: 1}
	err := writeDynamicModels(w, "vllm", true)
	require.ErrorIs(t, err, errToolWrite)
	assert.Equal(t, 2, w.writes, "no rows are written after the failure")
}

// writeDynamicModels writes nothing for a provider that lists no models.
func TestWriteDynamicModels_EmptyList(t *testing.T) {
	srv, hits := newModelListServer(t)
	useModelsConfig(t, "models:\n  providers:\n    ollama:\n      base_uri: "+srv.URL+"\n")

	var out bytes.Buffer
	require.NoError(t, writeDynamicModels(&out, "ollama", true))
	assert.Empty(t, out.String())
	assert.Equal(t, int32(1), hits.Load())
}

// A provider's auth reference is resolved from the credential store and sent
// as a bearer token when listing models.
func TestListDynamicModels_ResolvesAuthReference(t *testing.T) {
	const key = "vllm:models-test-token"
	st := authStore()
	require.NoError(t, st.Set(key, "secret-token"))
	t.Cleanup(func() { _ = st.Delete(key) })

	var gotAuth atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.Store(r.Header.Get("Authorization"))
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "private"}}})
	}))
	t.Cleanup(srv.Close)
	useModelsConfig(t, "models:\n  providers:\n    vllm:\n      base_uri: "+srv.URL+"\n      auth: auth:"+key+"\n")

	names, err := listDynamicModels("vllm", false)
	require.NoError(t, err)
	assert.Equal(t, []string{"vllm/private"}, names)
	assert.Equal(t, "Bearer secret-token", gotAuth.Load())
}

// A provider whose auth reference cannot be resolved fails before any request
// is made.
func TestListDynamicModels_UnresolvableAuthReference(t *testing.T) {
	srv, hits := newModelListServer(t, "alpha")
	useModelsConfig(t, "models:\n  providers:\n    ollama:\n      base_uri: "+srv.URL+"\n      auth: auth:ollama:models-test-missing\n")

	names, err := listDynamicModels("ollama", false)
	require.Error(t, err)
	assert.Nil(t, names)
	assert.Contains(t, err.Error(), "ollama auth")
	assert.Contains(t, err.Error(), "ollama:models-test-missing")
	assert.Equal(t, int32(0), hits.Load())
}
