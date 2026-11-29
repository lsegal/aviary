package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// staticToken returns a token getter that always reports tok.
func staticToken(tok string) func() string {
	return func() string { return tok }
}

// bumpTokenMTime moves the token file's modification time forward, so a
// rewrite is seen as a change even on file systems with coarse timestamps.
func bumpTokenMTime(t *testing.T, by time.Duration) {
	t.Helper()
	info, err := os.Stat(tokenPath())
	require.NoError(t, err)
	at := info.ModTime().Add(by)
	require.NoError(t, os.Chtimes(tokenPath(), at, at))
}

func bearerStatus(h http.Handler, tok string) int {
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr.Code
}

func TestLiveTokenFollowsRotation(t *testing.T) {
	setupServerDataDir(t)
	old, err := GenerateToken()
	require.NoError(t, err)

	live := newLiveToken(tokenPath(), old)
	h := BearerMiddleware(live.Get, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	assert.Equal(t, http.StatusOK, bearerStatus(h, old))

	rotated, err := GenerateToken()
	require.NoError(t, err)
	bumpTokenMTime(t, time.Second)

	assert.Equal(t, http.StatusOK, bearerStatus(h, rotated), "the rotated token is accepted without a restart")
	assert.Equal(t, http.StatusUnauthorized, bearerStatus(h, old), "the old token stops working")

	login := LoginHandler(live.Get, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"token":"`+old+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	login.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusUnauthorized, rr.Code, "web UI login rejects the old token")
}

func TestLiveTokenKeepsLastTokenWhenFileIsUnusable(t *testing.T) {
	setupServerDataDir(t)
	tok, err := GenerateToken()
	require.NoError(t, err)
	live := newLiveToken(tokenPath(), tok)

	require.NoError(t, os.WriteFile(tokenPath(), nil, 0o600))
	bumpTokenMTime(t, time.Second)
	assert.Equal(t, tok, live.Get(), "an empty file keeps the last token")

	require.NoError(t, os.Remove(tokenPath()))
	assert.Equal(t, tok, live.Get(), "a missing file keeps the last token")
}

func TestLiveTokenStartsFromGivenToken(t *testing.T) {
	setupServerDataDir(t)
	_, err := GenerateToken()
	require.NoError(t, err)

	live := newLiveToken(tokenPath(), "aviary_tok_started")
	assert.Equal(t, "aviary_tok_started", live.Get(), "a file unchanged since startup does not replace the token")
}

func TestBearerMiddlewareRejectsEmptyCurrentToken(t *testing.T) {
	h := BearerMiddleware(staticToken(""), nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	assert.Equal(t, http.StatusUnauthorized, bearerStatus(h, ""))
}

func TestLoadTokenReportsEmptyAndUnreadableFiles(t *testing.T) {
	setupServerDataDir(t)

	require.NoError(t, os.WriteFile(tokenPath(), []byte("\n"), 0o600))
	_, err := LoadToken()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is empty")

	require.NoError(t, os.Remove(tokenPath()))
	require.NoError(t, os.Mkdir(tokenPath(), 0o700))
	_, err = LoadToken()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading token")
	assert.NotContains(t, err.Error(), "no token found")
}

func TestGenerateTokenLeavesNoTempFiles(t *testing.T) {
	setupServerDataDir(t)
	_, err := GenerateToken()
	require.NoError(t, err)

	info, err := os.Stat(tokenPath())
	require.NoError(t, err)
	if os.PathSeparator == '/' {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(tokenPath()))
	require.NoError(t, err)
	for _, e := range entries {
		assert.False(t, strings.HasSuffix(e.Name(), ".tmp"), "leftover temp file %s", e.Name())
	}
}
