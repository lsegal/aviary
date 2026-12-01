package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for `aviary config <key> <value>`, run as a separate
// process like the auth and token tests in auth_token_e2e_test.go.

// TestConfigE2E_SetRejectsInvalidValues covers #2046: a set that would make
// `aviary serve` refuse to start exits non-zero and leaves aviary.yaml as it
// was, while a valid set still saves.
func TestConfigE2E_SetRejectsInvalidValues(t *testing.T) {
	e := newCLIEnv(t)
	path := filepath.Join(e.dataDir(), "aviary.yaml")
	original, err := os.ReadFile(path)
	require.NoError(t, err)

	for _, args := range [][]string{
		{"config", "server.port", "99999"},
		{"config", "server.port", "--", "-5"},
		{"config", "agents", "[{name: bot, model: x/y}]"},
	} {
		res := e.run(t, args...)
		assert.NotZero(t, res.code, "aviary %v\n%s", args, res)
		assert.Contains(t, res.stderr, "[ERROR]", "aviary %v\n%s", args, res)
		assert.Contains(t, res.stderr, "config not saved", "aviary %v\n%s", args, res)
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, string(original), string(got), "aviary %v changed aviary.yaml", args)
	}

	e.mustRun(t, "config", "server.port", "8123")
	res := e.mustRun(t, "config", "server.port")
	assert.Equal(t, "8123\n", res.stdout)
}
