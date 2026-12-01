package models

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestDownloadCatalogErrors(t *testing.T) {
	oversized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), maxCatalogBytes+1))
	}))
	t.Cleanup(oversized.Close)
	truncated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("[{"))
	}))
	t.Cleanup(truncated.Close)

	for name, tc := range map[string]struct {
		url  string
		want string
	}{
		"bad url":       {url: "http://bad\x7furl/catalog.json", want: "invalid control character"},
		"truncated":     {url: truncated.URL, want: "unexpected EOF"},
		"too large":     {url: oversized.URL, want: fmt.Sprintf("larger than %d bytes", maxCatalogBytes)},
		"status not ok": {url: serveBody(t, http.StatusTeapot, "no"), want: "418"},
	} {
		t.Run(name, func(t *testing.T) {
			data, err := downloadCatalog(context.Background(), http.DefaultClient, tc.url)
			require.Error(t, err)
			assert.Nil(t, data)
			assert.Contains(t, err.Error(), "downloading catalog")
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestUpdateCatalogOversizedDownloadKeepsCache(t *testing.T) {
	useEmbeddedAfter(t)
	path := CachePath(t.TempDir())
	require.NoError(t, writeFileAtomic(path, []byte(testCatalog)))
	require.NoError(t, LoadCachedCatalog(path))
	url := serveBody(t, http.StatusOK, testCatalog+strings.Repeat(" ", maxCatalogBytes))

	_, err := UpdateCatalog(context.Background(), nil, url, path)
	require.ErrorContains(t, err, "larger than")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, testCatalog, string(data))
	assert.Equal(t, []string{"acme/rocket-1"}, List())
}

func TestUpdateCatalogCacheErrorsKeepCatalog(t *testing.T) {
	useEmbeddedAfter(t)
	embedded := List()
	url := serveBody(t, http.StatusOK, testCatalog)

	t.Run("cache path is a directory", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "catalog.json")
		require.NoError(t, os.Mkdir(path, 0o750))

		result, err := UpdateCatalog(context.Background(), nil, url, path)
		require.ErrorContains(t, err, "reading cached catalog")
		assert.Zero(t, result)
		assert.Equal(t, embedded, List())
		info, statErr := os.Stat(path)
		require.NoError(t, statErr)
		assert.True(t, info.IsDir())
	})

	t.Run("cache cannot be written", func(t *testing.T) {
		orig := createTempFile
		t.Cleanup(func() { createTempFile = orig })
		createErr := errors.New("no temp files")
		createTempFile = func(string, string) (tempFile, error) { return nil, createErr }
		path := CachePath(t.TempDir())

		result, err := UpdateCatalog(context.Background(), nil, url, path)
		require.ErrorIs(t, err, createErr)
		assert.ErrorContains(t, err, "caching catalog")
		assert.Zero(t, result)
		assert.Equal(t, embedded, List())
		assert.NoFileExists(t, path)
	})
}

// failingTempFile wraps a real temporary file and fails Write or Close.
type failingTempFile struct {
	*os.File
	writeErr, closeErr error
}

func (f *failingTempFile) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.File.Write(p)
}

func (f *failingTempFile) Close() error {
	err := f.File.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	return err
}

func TestWriteFileAtomicFailuresLeaveNoFiles(t *testing.T) {
	writeErr := errors.New("disk full")
	closeErr := errors.New("close failed")
	for name, tc := range map[string]struct {
		file    failingTempFile
		wantErr error
	}{
		"write fails": {file: failingTempFile{writeErr: writeErr}, wantErr: writeErr},
		"close fails": {file: failingTempFile{closeErr: closeErr}, wantErr: closeErr},
	} {
		t.Run(name, func(t *testing.T) {
			orig := createTempFile
			t.Cleanup(func() { createTempFile = orig })
			createTempFile = func(dir, pattern string) (tempFile, error) {
				f, err := os.CreateTemp(dir, pattern)
				if err != nil {
					return nil, err
				}
				tc.file.File = f
				return &tc.file, nil
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "catalog.json")

			err := writeFileAtomic(path, []byte(testCatalog))
			require.ErrorIs(t, err, tc.wantErr)
			entries, readErr := os.ReadDir(dir)
			require.NoError(t, readErr)
			assert.Empty(t, entries, "temporary file and target must not remain")
		})
	}
}

func TestWriteFileAtomicFilesystemErrors(t *testing.T) {
	t.Run("parent is a file", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "parent")
		require.NoError(t, os.WriteFile(parent, []byte("file"), 0o600))

		require.Error(t, writeFileAtomic(filepath.Join(parent, "catalog.json"), []byte(testCatalog)))
		data, err := os.ReadFile(parent)
		require.NoError(t, err)
		assert.Equal(t, "file", string(data))
	})

	t.Run("temp file cannot be created", func(t *testing.T) {
		orig := createTempFile
		t.Cleanup(func() { createTempFile = orig })
		createErr := errors.New("no temp files")
		createTempFile = func(string, string) (tempFile, error) { return nil, createErr }

		dir := t.TempDir()
		require.ErrorIs(t, writeFileAtomic(filepath.Join(dir, "catalog.json"), []byte(testCatalog)), createErr)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("target is a non-empty directory", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "catalog.json")
		require.NoError(t, os.MkdirAll(filepath.Join(path, "child"), 0o750))

		require.Error(t, writeFileAtomic(path, []byte(testCatalog)))
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, entries, 1, "temporary file must be removed")
		assert.Equal(t, "catalog.json", entries[0].Name())
	})

	t.Run("replaces an existing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "catalog.json")
		require.NoError(t, os.WriteFile(path, []byte("old"), 0o600))

		require.NoError(t, writeFileAtomic(path, []byte(testCatalog)))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, testCatalog, string(data))
	})
}
