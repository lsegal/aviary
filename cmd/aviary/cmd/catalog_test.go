package cmd

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/models"
)

func TestDefaultCatalogURL_EmptyInGoTests(t *testing.T) {
	assert.Empty(t, defaultCatalogURL())
	assert.Empty(t, catalogURL, "tests must never download the catalog by default")
}

func TestDefaultCatalogURL_ReleaseBinaryUsesPublishedCatalog(t *testing.T) {
	prev := isGoTestProcess
	isGoTestProcess = func() bool { return false }
	t.Cleanup(func() { isGoTestProcess = prev })

	assert.Equal(t, models.CatalogURL, defaultCatalogURL())
	assert.NotEmpty(t, defaultCatalogURL())
}

// recordingHandler collects log records so a test can wait for one.
type recordingHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordingHandler) WithGroup(string) slog.Handler      { return h }

// find returns the first record with the given level and message.
func (h *recordingHandler) find(level slog.Level, msg string) (slog.Record, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.records {
		if r.Level == level && r.Message == msg {
			return r, true
		}
	}
	return slog.Record{}, false
}

// has reports whether a record with the given level and message carries the
// attribute key with value want.
func (h *recordingHandler) has(level slog.Level, msg, key, want string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.records {
		if r.Level != level || r.Message != msg {
			continue
		}
		found := false
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == key && a.Value.String() == want {
				found = true
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

func useRecordingLogger(t *testing.T) *recordingHandler {
	t.Helper()
	h := &recordingHandler{}
	prev := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return h
}

func TestRefreshCatalogInBackground_FailureWarnsAndKeepsCatalog(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusInternalServerError, "boom")
	logs := useRecordingLogger(t)
	embedded := models.List()

	refreshCatalogInBackground(context.Background())

	const msg = "model catalog update failed; using the catalog already available"
	var rec slog.Record
	require.Eventually(t, func() bool {
		var ok bool
		rec, ok = logs.find(slog.LevelWarn, msg)
		return ok
	}, 5*time.Second, 10*time.Millisecond)
	var errText string
	rec.Attrs(func(a slog.Attr) bool {
		if a.Key == "err" {
			errText = a.Value.String()
		}
		return true
	})
	assert.True(t, strings.Contains(errText, "500"), "warning should carry the HTTP failure, got %q", errText)
	assert.NoFileExists(t, catalogCachePath())
	assert.Equal(t, embedded, models.List())
	_, updated := logs.find(slog.LevelInfo, "model catalog updated")
	assert.False(t, updated)
}

func TestRefreshCatalogInBackground_SuccessLogsUpdatedPath(t *testing.T) {
	useModelsConfig(t, "")
	useCatalogServer(t, http.StatusOK, cmdTestCatalog)
	logs := useRecordingLogger(t)

	refreshCatalogInBackground(context.Background())

	// Match on the path so a stray record from another test's goroutine
	// cannot satisfy the wait.
	want := catalogCachePath()
	require.Eventually(t, func() bool {
		return logs.has(slog.LevelInfo, "model catalog updated", "path", want)
	}, 5*time.Second, 10*time.Millisecond)
	assert.FileExists(t, want)
	_, ok := models.Lookup("acme/rocket-1")
	assert.True(t, ok, "the downloaded catalog should be served")
}

func TestLoadCachedCatalog_MissingCacheKeepsEmbedded(t *testing.T) {
	useModelsConfig(t, "")
	models.UseEmbeddedCatalog()
	t.Cleanup(models.UseEmbeddedCatalog)
	logs := useRecordingLogger(t)
	embedded := models.List()

	loadCachedCatalog()

	assert.Equal(t, embedded, models.List())
	_, logged := logs.find(slog.LevelDebug, "using embedded model catalog")
	assert.True(t, logged)
}
