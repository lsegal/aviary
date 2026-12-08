package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for `aviary auth` and `aviary token`, run as separate
// processes against a real `aviary serve` that shares their data dir (see
// cli_env_test.go).

// credentialsFile reads dataDir's credentials.json as name → value.
func credentialsFile(t *testing.T, dataDir string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dataDir, "auth", "credentials.json"))
	if os.IsNotExist(err) {
		return map[string]string{}
	}
	require.NoError(t, err)
	creds := map[string]string{}
	require.NoError(t, json.Unmarshal(data, &creds))
	return creds
}

func TestAuthTokenE2E_CredentialRoundTripWithRunningServer(t *testing.T) {
	skipUntilFixed(t, 1769)
	e := newCLIEnv(t)
	e.startServer(t)

	e.mustRun(t, "auth", "set", "k", "v-secret")
	out, isErr := e.serverTool(t, "auth_get", map[string]any{"name": "k"})
	require.False(t, isErr, "server auth_get k after `aviary auth set`: %s", out)
	assert.Contains(t, out, `"set":true`)

	out, isErr = e.serverTool(t, "auth_set", map[string]any{"name": "other", "value": "x"})
	require.False(t, isErr, out)
	list := e.mustRun(t, "auth", "list")
	assert.Contains(t, list.stdout, "k\n", "server auth_set clobbered the CLI's credential")
	assert.Contains(t, list.stdout, "other\n")

	e.mustRun(t, "auth", "delete", "k")
	out, isErr = e.serverTool(t, "auth_get", map[string]any{"name": "k"})
	assert.True(t, isErr, "server still reports k after `aviary auth delete`: %s", out)
	assert.Contains(t, out, `credential "k" not found`)
}

func TestAuthTokenE2E_TokenRotationWithRunningServer(t *testing.T) {
	skipUntilFixed(t, 1770)
	e := newCLIEnv(t)
	e.startServer(t)

	oldTok := strings.TrimSpace(e.mustRun(t, "token").stdout)
	require.Equal(t, e.token(t), oldTok)

	res := e.mustRun(t, "token", "--new")
	newTok := e.token(t)
	require.NotEqual(t, oldTok, newTok)
	assert.Contains(t, res.stdout, newTok)

	agents := e.run(t, "agent", "list")
	assert.Zero(t, agents.code, "CLI locked out after `aviary token --new`:\n%s", agents)

	code, err := e.mcpStatus(oldTok)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, code, "server still accepts the old token")
	code, err = e.mcpStatus(newTok)
	require.NoError(t, err)
	assert.NotEqual(t, http.StatusUnauthorized, code, "server rejects the new token")
}

func TestAuthTokenE2E_SetRejectsEmptyNameOrValue(t *testing.T) {
	skipUntilFixed(t, 1771)
	e := newCLIEnv(t)

	for _, args := range [][]string{{"", "v"}, {"k", ""}} {
		res := e.run(t, append([]string{"auth", "set"}, args...)...)
		assert.NotZero(t, res.code, "aviary auth set %q %q succeeded:\n%s", args[0], args[1], res)
	}
	assert.Empty(t, credentialsFile(t, e.dataDir()))
	assert.Equal(t, "No credentials stored.\n", e.mustRun(t, "auth", "list").stdout)
}

func TestAuthTokenE2E_RuntimeErrorPrintedOnceWithoutUsage(t *testing.T) {
	skipUntilFixed(t, 1772)
	e := newCLIEnv(t)

	res := e.run(t, "auth", "get", "missing")
	assert.Equal(t, 1, res.code, res.String())
	output := res.stdout + res.stderr
	assert.Equal(t, 1, strings.Count(output, `credential "missing" not found`), output)
	assert.NotContains(t, output, "Usage:")
}

func TestAuthTokenE2E_MissingCredentials(t *testing.T) {
	e := newCLIEnv(t)

	assert.Equal(t, "No credentials stored.\n", e.mustRun(t, "auth", "list").stdout)
	for _, sub := range []string{"get", "delete"} {
		res := e.run(t, "auth", sub, "nope")
		assert.Equal(t, 1, res.code, "aviary auth %s nope:\n%s", sub, res)
		assert.Contains(t, res.stderr, `credential "nope" not found`, "aviary auth %s nope", sub)
	}

	e.mustRun(t, "auth", "set", "k", "v-secret")
	assert.Equal(t, "Credential \"k\": ********\n", e.mustRun(t, "auth", "get", "k").stdout)
	assert.Equal(t, " • k\n", e.mustRun(t, "auth", "list").stdout)
	e.mustRun(t, "auth", "delete", "k")
	assert.Equal(t, "No credentials stored.\n", e.mustRun(t, "auth", "list").stdout)
}

func TestAuthTokenE2E_DataDirFlag(t *testing.T) {
	e := newCLIEnv(t)
	other := filepath.Join(t.TempDir(), "data")

	e.mustRun(t, "--data-dir", other, "auth", "set", "k", "v-secret")
	res := e.mustRun(t, "--data-dir", other, "token", "--new")
	assert.Equal(t, map[string]string{"k": "v-secret"}, credentialsFile(t, other))
	tok, err := os.ReadFile(filepath.Join(other, "token"))
	require.NoError(t, err)
	assert.Contains(t, res.stdout, strings.TrimSpace(string(tok)))
	assert.Equal(t, strings.TrimSpace(string(tok)), strings.TrimSpace(e.mustRun(t, "--data-dir", other, "token").stdout))
	assert.Equal(t, " • k\n", e.mustRun(t, "--data-dir", other, "auth", "list").stdout)

	assert.NoFileExists(t, filepath.Join(e.dataDir(), "auth", "credentials.json"))
	assert.NoFileExists(t, filepath.Join(e.dataDir(), "token"))
	assert.Equal(t, "No credentials stored.\n", e.mustRun(t, "auth", "list").stdout)
}
