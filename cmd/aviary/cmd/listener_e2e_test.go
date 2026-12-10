package cmd

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for a config change that rotates the server's listener,
// run against a real `aviary serve` (see cli_env_test.go).

// holdPort listens on a free localhost port until the test ends and returns
// the port.
func holdPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

// healthz reports whether the server answers /healthz on port.
func healthz(port int) bool {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://localhost:" + strconv.Itoa(port) + "/healthz")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// loggedError reports whether the server's log file has an error-level entry
// that mentions text.
func (e *cliEnv) loggedError(t *testing.T, text string) bool {
	t.Helper()
	f, err := os.Open(filepath.Join(e.dataDir(), "logs", "aviary.log"))
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var entry struct {
			Level string `json:"level"`
		}
		line := scanner.Text()
		if json.Unmarshal([]byte(line), &entry) == nil && entry.Level == "ERROR" && strings.Contains(line, text) {
			return true
		}
	}
	return false
}

// requireListenerKept requires the server, after a config change moved
// server.port to busy, to log the failed bind and keep answering on its old
// port.
func (e *cliEnv) requireListenerKept(t *testing.T, busy int) {
	t.Helper()
	busyAddr := ":" + strconv.Itoa(busy)
	require.Eventually(t, func() bool { return e.loggedError(t, busyAddr) }, 30*time.Second, 200*time.Millisecond,
		"no error logged for the busy port %d", busy)
	assert.True(t, healthz(e.port), "server stopped answering on its old port %d", e.port)
	// Still answering after any further reload settles.
	time.Sleep(time.Second)
	assert.True(t, healthz(e.port), "server stopped answering on its old port %d", e.port)
	assert.FileExists(t, filepath.Join(e.dataDir(), "aviary.pid"))
}

func TestListenerE2E_RotationToBusyPortKeepsServer(t *testing.T) {
	t.Parallel()

	t.Run("config file edit", func(t *testing.T) {
		t.Parallel()
		e := newCLIEnv(t)
		e.startServer(t)
		require.True(t, healthz(e.port))
		busy := holdPort(t)
		cfg := filepath.Join(e.dataDir(), "aviary.yaml")
		data, err := os.ReadFile(cfg)
		require.NoError(t, err)
		moved := strings.Replace(string(data), "port: "+strconv.Itoa(e.port), "port: "+strconv.Itoa(busy), 1)
		require.NotEqual(t, string(data), moved)
		require.NoError(t, os.WriteFile(cfg, []byte(moved), 0o600))
		e.requireListenerKept(t, busy)
	})

	t.Run("config_save", func(t *testing.T) {
		t.Parallel()
		e := newCLIEnv(t)
		e.startServer(t)
		require.True(t, healthz(e.port))
		busy := holdPort(t)
		out, isErr := e.serverTool(t, "config_get", nil)
		require.False(t, isErr, out)
		var cfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &cfg))
		server, ok := cfg["server"].(map[string]any)
		require.True(t, ok, out)
		server["port"] = busy
		raw, err := json.Marshal(cfg)
		require.NoError(t, err)
		out, isErr = e.serverTool(t, "config_save", map[string]any{"config": string(raw)})
		require.False(t, isErr, out)
		e.requireListenerKept(t, busy)
	})
}
