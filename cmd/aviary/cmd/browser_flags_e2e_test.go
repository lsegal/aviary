package cmd

import (
	"fmt"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// With no server running, the browser setting flags override the config's
// browser section.
func TestBrowserFlagsE2E_OverrideConfigWithoutServer(t *testing.T) {
	e := newCLIEnv(t)
	dir := t.TempDir()
	configBinary := filepath.Join(dir, "config-chrome")
	cliBinary := filepath.Join(dir, "cli-chrome")
	e.writeConfig(t, fmt.Sprintf("browser:\n  binary: %s\n", configBinary))
	port := strconv.Itoa(freePort(t))

	res := e.run(t, "browser", "open", "https://example.com", "--browser-binary", cliBinary, "--cdp-port", port, "--profile-directory", "Work")
	require.NotZero(t, res.code, "%s", res)
	assert.Contains(t, res.stderr, strconv.Quote(cliBinary), "%s", res)
	assert.NotContains(t, res.stderr, "config-chrome", "%s", res)

	res = e.run(t, "browser", "tabs", "--cdp-port", port)
	require.NotZero(t, res.code, "%s", res)
	assert.Contains(t, res.stderr, "chrome not running at http://127.0.0.1:"+port, "%s", res)
}

// A running server uses its own browser settings, so the CLI rejects the
// browser setting flags instead of dropping them.
func TestBrowserFlagsE2E_RejectedWithRunningServer(t *testing.T) {
	e := newCLIEnv(t)
	e.startServer(t)

	for _, tc := range []struct{ flag, value string }{
		{"--browser-binary", filepath.Join(t.TempDir(), "cli-chrome")},
		{"--cdp-port", strconv.Itoa(freePort(t))},
		{"--profile-directory", "Work"},
	} {
		res := e.run(t, "browser", "tabs", tc.flag, tc.value, "--server", e.serverURL())
		require.NotZero(t, res.code, "%s", res)
		assert.Contains(t, res.stderr, tc.flag+" cannot be used while the Aviary server is running", "%s", res)
	}
}
