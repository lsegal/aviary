package channels

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
)

func TestSanitizeMediaName(t *testing.T) {
	tests := []struct {
		name        string
		fileName    string
		contentType string
		want        string
	}{
		{"empty with known type", "", "image/png", "attachment.png"},
		{"empty with jpeg type", "", "image/jpeg", "attachment.jpg"},
		{"empty with unknown type", "", "application/x-aviary-unknown", "attachment"},
		{"empty without type", "", "", "attachment"},
		{"whitespace only", "   ", "text/plain", "attachment.txt"},
		{"path components", "nested/dir/report.pdf", "", "report.pdf"},
		{"trailing slash", "nested/dir/", "", "dir"},
		{"reserved characters", `x*y?z"<>|:w.txt`, "", "x_y_z_____w.txt"},
		{"dot", ".", "", "attachment"},
		{"blank base name", "nested/ /", "", "attachment"},
		{"plain name", " photo.png ", "image/png", "photo.png"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, sanitizeMediaName(tt.fileName, tt.contentType))
		})
	}
}

func TestMediaName(t *testing.T) {
	assert.Equal(t, "attachment", mediaName())
	assert.Equal(t, "attachment", mediaName("", "  ", "\t"))
	assert.Equal(t, "first.txt", mediaName("  first.txt  ", "second.txt"))
	assert.Equal(t, "second.txt", mediaName("", " ", "second.txt"))
}

func TestIngestLocalMedia_Errors(t *testing.T) {
	useTempDataDir(t)

	_, err := ingestLocalMedia("signal", "  ", "a.txt", "")
	require.EqualError(t, err, "source path is required")

	_, err = ingestLocalMedia("signal", filepath.Join(t.TempDir(), "missing"), "a.txt", "")
	require.Error(t, err)
	assert.True(t, os.IsNotExist(err))

	_, err = ingestLocalMedia("signal", t.TempDir(), "dir", "")
	require.Error(t, err, "reading a directory must fail")

	big := filepath.Join(t.TempDir(), "big.bin")
	f, err := os.Create(big)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(maxSavedIncomingMediaBytes+1))
	require.NoError(t, f.Close())
	_, err = ingestLocalMedia("signal", big, "big.bin", "")
	require.EqualError(t, err, "attachment exceeds 50.0 MB")

	entries, err := os.ReadDir(store.IncomingMediaDir("signal"))
	if err == nil {
		assert.Empty(t, entries, "failed ingests must not save files")
	}
}

func TestIngestLocalMedia_UsesSourceBaseNameWhenNameBlank(t *testing.T) {
	useTempDataDir(t)
	source := writeSource(t, "notes.txt", []byte("hello"))

	att, err := ingestLocalMedia("signal", source, " ", "")
	require.NoError(t, err)
	assert.Equal(t, "notes.txt", att.Name)
	assert.Equal(t, "text/plain", att.ContentType)
	assert.Equal(t, int64(5), att.Size)
	assert.Empty(t, att.DataURL)
	saved, err := os.ReadFile(att.Path)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(saved))
}

func TestPersistIncomingMedia_RejectsEmptyAndOversized(t *testing.T) {
	useTempDataDir(t)

	_, err := persistIncomingMedia("signal", "a.txt", "text/plain", nil)
	require.EqualError(t, err, "attachment is empty")

	_, err = persistIncomingMedia("signal", "a.bin", "", make([]byte, maxSavedIncomingMediaBytes+1))
	require.EqualError(t, err, "attachment exceeds 50.0 MB")

	_, err = os.Stat(store.IncomingMediaDir("signal"))
	assert.True(t, os.IsNotExist(err), "rejected data must not create the media directory")
}

func TestPersistIncomingMedia_ContentTypeDetection(t *testing.T) {
	useTempDataDir(t)

	t.Run("from extension when octet-stream", func(t *testing.T) {
		att, err := persistIncomingMedia("signal", "readme.md", "application/octet-stream", []byte("# hi"))
		require.NoError(t, err)
		assert.Equal(t, "text/markdown", att.ContentType)
		assert.Empty(t, att.DataURL)
	})

	t.Run("from bytes without extension", func(t *testing.T) {
		att, err := persistIncomingMedia("signal", "blob", "", pngBytes)
		require.NoError(t, err)
		assert.Equal(t, "image/png", att.ContentType)
		assert.Equal(t, "blob", att.Name)
		assert.Equal(t, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(pngBytes), att.DataURL)
	})

	t.Run("from bytes without name", func(t *testing.T) {
		att, err := persistIncomingMedia("signal", "", "", []byte("plain words"))
		require.NoError(t, err)
		assert.Equal(t, "text/plain", att.ContentType)
		assert.Equal(t, "attachment.txt", att.Name)
		assert.Empty(t, att.DataURL)
	})

	t.Run("given type is normalized", func(t *testing.T) {
		att, err := persistIncomingMedia("signal", "pic", " Image/PNG; charset=binary", pngBytes)
		require.NoError(t, err)
		assert.Equal(t, "image/png", att.ContentType)
		assert.True(t, strings.HasPrefix(att.DataURL, "data:image/png;base64,"))
		assert.True(t, strings.HasPrefix(att.Path, store.IncomingMediaDir("signal")))
		assert.True(t, strings.HasSuffix(att.Path, "_pic"))
	})

	t.Run("non-image gets no data URL", func(t *testing.T) {
		att, err := persistIncomingMedia("signal", "doc.pdf", "application/pdf", []byte("%PDF-1.4"))
		require.NoError(t, err)
		assert.Equal(t, "application/pdf", att.ContentType)
		assert.Empty(t, att.DataURL)
	})
}

func TestPersistIncomingMedia_DirectoryCreateFailure(t *testing.T) {
	// A data dir that is a regular file makes the media directory uncreatable.
	blocker := writeSource(t, "not-a-dir", []byte("x"))
	store.SetDataDir(blocker)
	t.Cleanup(func() { store.SetDataDir("") })

	_, err := persistIncomingMedia("signal", "a.txt", "text/plain", []byte("hello"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating incoming media directory")
}

func TestIngestRemoteMedia_Success(t *testing.T) {
	useTempDataDir(t)
	var gotAuth, gotAgent, gotBlank string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAgent = r.Header.Get("User-Agent")
		gotBlank = r.Header.Get("X-Blank")
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	t.Cleanup(srv.Close)

	att, err := ingestRemoteMedia(context.Background(), "slack", srv.URL+"/file", "shot.png", "",
		map[string]string{"Authorization": "Bearer token", "X-Blank": " ", " ": "ignored"})
	require.NoError(t, err)
	assert.Equal(t, "Bearer token", gotAuth)
	assert.Equal(t, "Aviary/1.0", gotAgent)
	assert.Empty(t, gotBlank)
	assert.Equal(t, "image/png", att.ContentType)
	assert.Equal(t, "shot.png", att.Name)
	assert.NotEmpty(t, att.DataURL)
	saved, err := os.ReadFile(att.Path)
	require.NoError(t, err)
	assert.Equal(t, pngBytes, saved)
}

func TestIngestRemoteMedia_GivenContentTypeWinsAndDeadlineKept(t *testing.T) {
	useTempDataDir(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	att, err := ingestRemoteMedia(ctx, "slack", srv.URL, "data", "application/json", nil)
	require.NoError(t, err)
	assert.Equal(t, "application/json", att.ContentType)
	assert.Empty(t, att.DataURL)
}

func TestIngestRemoteMedia_Errors(t *testing.T) {
	useTempDataDir(t)

	_, err := ingestRemoteMedia(context.Background(), "slack", " ", "a", "", nil)
	require.EqualError(t, err, "media URL is required")

	_, err = ingestRemoteMedia(context.Background(), "slack", "http://bad host/", "a", "", nil)
	require.Error(t, err, "malformed URL must fail")

	for _, status := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusInternalServerError, http.StatusMultipleChoices} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("nope"))
		}))
		_, err = ingestRemoteMedia(context.Background(), "slack", srv.URL, "a", "", nil)
		srv.Close()
		require.Error(t, err)
		assert.EqualError(t, err, fmt.Sprintf("download failed: %d %s", status, http.StatusText(status)))
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(empty.Close)
	_, err = ingestRemoteMedia(context.Background(), "slack", empty.URL, "a", "", nil)
	require.EqualError(t, err, "attachment is empty")

	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	_, err = ingestRemoteMedia(context.Background(), "slack", closedURL, "a", "", nil)
	require.Error(t, err, "unreachable server must fail")

	entries, err := os.ReadDir(store.IncomingMediaDir("slack"))
	if err == nil {
		assert.Empty(t, entries, "failed downloads must not save files")
	}
}

func TestIngestRemoteMedia_TruncatedBodyFails(t *testing.T) {
	useTempDataDir(t)
	// Declaring more bytes than are written makes the server close the
	// connection early, so reading the body fails with an unexpected EOF.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1024")
		_, _ = w.Write([]byte("short"))
	}))
	t.Cleanup(srv.Close)

	_, err := ingestRemoteMedia(context.Background(), "slack", srv.URL, "a.txt", "text/plain", nil)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)

	entries, err := os.ReadDir(store.IncomingMediaDir("slack"))
	if err == nil {
		assert.Empty(t, entries, "a truncated download must not save a file")
	}
}

func TestPersistIncomingMedia_WriteFailure(t *testing.T) {
	useTempDataDir(t)
	// A file name longer than any file system allows for one path component
	// lets the directory be created but makes writing the file fail.
	name := strings.Repeat("a", 300) + ".txt"

	_, err := persistIncomingMedia("signal", name, "text/plain", []byte("hello"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "writing incoming media")

	entries, err := os.ReadDir(store.IncomingMediaDir("signal"))
	require.NoError(t, err, "the media directory is still created")
	assert.Empty(t, entries)
}
