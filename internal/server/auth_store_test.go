package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/store"
)

func writeCredentialsFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(store.SubDir(store.DirAuth), "credentials.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// TestAuthSetWithNullCredentialsFileKeepsServerRunning guards #1775: a
// server started with a credentials file holding null stores credentials
// through auth_set instead of panicking and taking the process down.
func TestAuthSetWithNullCredentialsFileKeepsServerRunning(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	path := writeCredentialsFile(t, "null")

	port := freeTCPPort(t)
	srv := New(&config.Config{Server: config.ServerConfig{Port: port, NoTLS: true}}, "tok")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Error("server did not stop")
		}
	})

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	httpClient := &http.Client{Timeout: time.Second}
	healthy := func() bool {
		resp, err := httpClient.Get(base + "/healthz")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}
	require.Eventually(t, healthy, 10*time.Second, 10*time.Millisecond, "server never answered /healthz")

	client, err := mcp.NewRemoteClient(context.Background(), base, "tok")
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	out, err := client.CallToolText(context.Background(), "auth_set", map[string]any{"name": "a", "value": "b"})
	require.NoError(t, err)
	assert.Contains(t, out, `credential "a" stored`)
	assert.True(t, healthy(), "server stopped answering after auth_set")

	st, err := auth.NewFileStore(path)
	require.NoError(t, err)
	got, err := st.Get("a")
	require.NoError(t, err)
	assert.Equal(t, "b", got)
}

// TestNewLogsCorruptCredentialsFile guards #1775: a credentials file that
// cannot be parsed is reported at startup rather than silently ignored.
func TestNewLogsCorruptCredentialsFile(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	path := writeCredentialsFile(t, "{not json")
	logs := captureLogs(t)

	New(&config.Config{Server: config.ServerConfig{Port: freeTCPPort(t), NoTLS: true}}, "tok")

	out := logs.String()
	assert.Contains(t, out, "failed to load auth store")
	assert.Contains(t, out, "is corrupt")
	assert.Contains(t, out, path)
}
