package models

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testCatalog = `[{"id":"acme/rocket-1","input_tokens":1000,"output_tokens":100}]`

// useEmbeddedAfter restores the embedded catalog when the test ends.
func useEmbeddedAfter(t *testing.T) {
	t.Helper()
	UseEmbeddedCatalog()
	t.Cleanup(UseEmbeddedCatalog)
}

func serveBody(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestParseCatalogRejectsInvalid(t *testing.T) {
	for name, data := range map[string]string{
		"not json":    "<html>",
		"object":      `{"id":"acme/x"}`,
		"empty":       `[]`,
		"no provider": `[{"id":"rocket"}]`,
		"no model":    `[{"id":"acme/"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseCatalog([]byte(data))
			assert.Error(t, err)
		})
	}
}

func TestCachePath(t *testing.T) {
	assert.Equal(t, filepath.Join("base", "cache", "catalog.json"), CachePath("base"))
}

func TestLoadCachedCatalogServesValidCache(t *testing.T) {
	useEmbeddedAfter(t)
	path := filepath.Join(t.TempDir(), "catalog.json")
	require.NoError(t, os.WriteFile(path, []byte(testCatalog), 0o600))

	require.NoError(t, LoadCachedCatalog(path))
	assert.Equal(t, []string{"acme/rocket-1"}, List())
	assert.Equal(t, []string{"acme"}, Providers())
}

func TestLoadCachedCatalogIgnoresInvalidOrMissingCache(t *testing.T) {
	useEmbeddedAfter(t)
	embedded := List()
	dir := t.TempDir()
	bad := filepath.Join(dir, "catalog.json")
	require.NoError(t, os.WriteFile(bad, []byte("{not a catalog"), 0o600))

	assert.Error(t, LoadCachedCatalog(bad))
	assert.Equal(t, embedded, List())
	assert.Error(t, LoadCachedCatalog(filepath.Join(dir, "missing.json")))
	assert.Equal(t, embedded, List())
}

func TestUpdateCatalogWritesCacheAndServesIt(t *testing.T) {
	useEmbeddedAfter(t)
	path := CachePath(t.TempDir())
	url := serveBody(t, http.StatusOK, testCatalog)

	result, err := UpdateCatalog(context.Background(), nil, url, path)
	require.NoError(t, err)
	assert.Equal(t, Updated, result)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, testCatalog, string(data))
	assert.Equal(t, []string{"acme/rocket-1"}, List())

	result, err = UpdateCatalog(context.Background(), nil, url, path)
	require.NoError(t, err)
	assert.Equal(t, AlreadyCurrent, result)
}

func TestUpdateCatalogFailureKeepsCacheAndCatalog(t *testing.T) {
	useEmbeddedAfter(t)
	path := CachePath(t.TempDir())
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(testCatalog), 0o600))
	require.NoError(t, LoadCachedCatalog(path))

	for name, url := range map[string]string{
		"http error":  serveBody(t, http.StatusNotFound, "not found"),
		"invalid":     serveBody(t, http.StatusOK, "<html>oops</html>"),
		"unreachable": "http://127.0.0.1:1/catalog.json",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := UpdateCatalog(context.Background(), nil, url, path)
			require.Error(t, err)
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, testCatalog, string(data))
			assert.Equal(t, []string{"acme/rocket-1"}, List())
		})
	}
}
