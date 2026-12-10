package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/testcert"
)

// End-to-end tests for `aviary doctor`, run as a separate process like the
// auth and token tests (see cli_env_test.go). They cover what the section
// writers' unit tests cannot: the exit code, the summary counts and how the
// whole command behaves without a terminal.

// doctorTimeout bounds one doctor run, so a doctor that blocks on a prompt
// fails its test instead of hanging the suite.
const doctorTimeout = 45 * time.Second

// errorLine matches a line the doctor reports as an error.
var errorLine = regexp.MustCompile(`(?m)^\s*(\S+\s+)?\[ERROR\]`)

// doctorSummary matches the doctor's closing summary line.
var doctorSummary = regexp.MustCompile(`(?m)^(\d+) error\(s\), (\d+) warning\(s\)$`)

// runDoctor runs `aviary doctor` with args and env added to the process
// environment. Its stdin and stdout are never a terminal. It fails the test
// when the doctor is still running after doctorTimeout.
func (e *cliEnv) runDoctor(t *testing.T, env []string, args ...string) cliResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), doctorTimeout)
	defer cancel()
	c := e.command(ctx, append([]string{"doctor"}, args...)...)
	c.Env = append(c.Env, env...)
	c.WaitDelay = 5 * time.Second
	finish := captureOutput(c)
	res, err := finish(c.Run())
	require.NoError(t, ctx.Err(), "aviary doctor %v did not finish within %s\n%s", args, doctorTimeout, res)
	require.NoError(t, err, "running aviary doctor %v", args)
	return res
}

// summaryCounts returns the error and warning counts from the doctor's
// summary line.
func summaryCounts(t *testing.T, res cliResult) (nerrs, nwarns int) {
	t.Helper()
	m := doctorSummary.FindStringSubmatch(res.stdout)
	require.NotNil(t, m, "no summary line\n%s", res)
	_, err := fmt.Sscanf(m[1]+" "+m[2], "%d %d", &nerrs, &nwarns)
	require.NoError(t, err)
	return nerrs, nwarns
}

// fakeModelServer is an OpenAI-compatible endpoint that lists one model, as
// a local vLLM server does, and returns the config that points at it.
func fakeModelServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"test","object":"model"}]}`))
	}))
	t.Cleanup(srv.Close)
	return fmt.Sprintf("models:\n  providers:\n    vllm:\n      base_uri: %s/v1\n", srv.URL)
}

// validConfig is a config with one agent on a reachable fake model.
func validConfig(t *testing.T) string {
	return fakeModelServer(t) + "agents:\n  - name: bot\n    model: vllm/test\n"
}

func TestDoctorE2E_NoConfigFile(t *testing.T) {
	e := newCLIEnv(t)
	require.NoError(t, os.Remove(filepath.Join(e.dataDir(), "aviary.yaml")))

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, "Config\n──────\n  [WARN] file not found; using built-in defaults\n")
}

func TestDoctorE2E_NoConfigFileWarningCounted(t *testing.T) {
	e := newCLIEnv(t)
	require.NoError(t, os.Remove(filepath.Join(e.dataDir(), "aviary.yaml")))

	res := e.runDoctor(t, nil, "--disable-version-check")
	_, nwarns := summaryCounts(t, res)
	assert.Equal(t, strings.Count(res.stdout, "[WARN]"), nwarns, res.String())
	assert.NotZero(t, nwarns, res.String())
}

func TestDoctorE2E_ValidConfig(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, validConfig(t))

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, "\n0 error(s), 0 warning(s)\n", res.String())
	assert.Regexp(t, `(?m)^  Server\s+: not running$`, res.stdout)
	assert.Regexp(t, `(?m)^  vllm\s+\[OK\]$`, res.stdout)
	assert.NotContains(t, res.stdout, "Version check:")
}

func TestDoctorE2E_ValidationErrorsCounted(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, fakeModelServer(t)+`agents:
  - name: bot
    model: vllm/test
  - name: bot
    model: vllm/test
  - name: ""
    model: vllm/test
  - name: odd
    model: nosuchprovider/x
  - name: locked
    model: vllm/test
    permissions:
      preset: nosuchpreset
`)

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Equal(t, 1, res.code, res.String())
	for _, want := range []string{"duplicate", "name", "nosuchprovider", "nosuchpreset"} {
		assert.Regexp(t, `(?m)^.*\[ERROR\].*`+regexp.QuoteMeta(want), res.stdout, "no [ERROR] line mentions %q", want)
	}
	nerrs, _ := summaryCounts(t, res)
	assert.Equal(t, len(errorLine.FindAllString(res.stdout, -1)), nerrs, "summary error count differs from the [ERROR] lines printed\n%s", res)
}

func TestDoctorE2E_YAMLSyntaxError(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, "agents: [\n")

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stdout+res.stderr, "parsing config")
}

func TestDoctorE2E_YAMLSyntaxErrorFullReport(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, "agents: [\n")

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Equal(t, 1, res.code, res.String())
	output := res.stdout + res.stderr
	assert.Equal(t, 1, strings.Count(output, "parsing config"), output)
	assert.Contains(t, res.stdout, "Browser profile")
	nerrs, _ := summaryCounts(t, res)
	assert.NotZero(t, nerrs)
}

func TestDoctorE2E_UnknownKeysWarned(t *testing.T) {
	// Misspellings of model and permissions, which the loader ignores.
	typos := []string{"modle", "permisions"} //nolint:misspell // deliberate
	e := newCLIEnv(t)
	e.writeConfig(t, fakeModelServer(t)+fmt.Sprintf(`agents:
  - name: bot
    model: vllm/test
    %s: vllm/test
    %s:
      preset: minimal
`, typos[0], typos[1]))

	res := e.runDoctor(t, nil, "--disable-version-check")
	for _, key := range typos {
		assert.Regexp(t, `(?m)^.*\[WARN\].*`+key, res.stdout, "no warning for unknown key %q", key)
	}
}

func TestDoctorE2E_TLSWarnings(t *testing.T) {
	certFile, keyFile := testcert.WriteExpired(t)
	e := newCLIEnv(t)
	e.writeConfig(t, validConfig(t))

	res := e.runDoctor(t, []string{
		"AVIARY_CONFIG_SERVER_NO_TLS=false",
		"AVIARY_CONFIG_SERVER_TLS_CERT=" + certFile,
		"AVIARY_CONFIG_SERVER_TLS_KEY=" + keyFile,
		"AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS=yes",
	}, "--disable-version-check")
	assert.Regexp(t, `(?m)^.*\[WARN\].*server\.tls\.cert.*expired on 2020-01-01`, res.stdout)
	assert.Regexp(t, `(?m)^.*\[WARN\].*AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS.*"yes"`, res.stdout)
	_, nwarns := summaryCounts(t, res)
	assert.GreaterOrEqual(t, nwarns, 2)
}

func TestDoctorE2E_PartialTLSEnvIsError(t *testing.T) {
	certFile, _ := testcert.WriteExpired(t)
	e := newCLIEnv(t)
	e.writeConfig(t, validConfig(t))

	res := e.runDoctor(t, []string{
		"AVIARY_CONFIG_SERVER_NO_TLS=false",
		"AVIARY_CONFIG_SERVER_TLS_CERT=" + certFile,
		"AVIARY_CONFIG_SERVER_TLS_KEY=",
	}, "--disable-version-check")
	assert.Equal(t, 1, res.code, res.String())
	assert.Regexp(t, `(?m)^.*\[ERROR\].*server\.tls.*tls\.cert and tls\.key must both be set.*set by AVIARY_CONFIG_SERVER_TLS_CERT`, res.stdout)
	nerrs, _ := summaryCounts(t, res)
	assert.NotZero(t, nerrs)
}

func TestDoctorE2E_VersionCheckDoesNotPromptWithoutTerminal(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, validConfig(t))

	// Emulation reports a newer release without reaching the network.
	res := e.runDoctor(t, []string{"AVIARY_EMULATE_VERSIONS=1.0.0:1.1.0"})
	assert.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, "upgrade available")
	assert.NotContains(t, res.stdout, "[y/N]")
}

func TestDoctorE2E_RunningServer(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, validConfig(t))
	e.startServer(t)

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Zero(t, res.code, res.String())
	assert.Regexp(t, `(?m)^  Server\s+: running \(PID \d+`, res.stdout)
	assert.Regexp(t, `(?m)^  Startup\s+: \S`, res.stdout)
}

func TestDoctorE2E_FixArchivesOrphans(t *testing.T) {
	e := newCLIEnv(t)
	e.writeConfig(t, validConfig(t))
	// The be-nice task was deleted but its session was left behind.
	prev := store.DataDir()
	store.SetDataDir(e.dataDir())
	_, err := agent.EnsureTaskSession("bot", "be-nice")
	store.SetDataDir(prev)
	require.NoError(t, err)

	res := e.runDoctor(t, nil, "--disable-version-check")
	assert.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, "[WARN] bot/be-nice")
	_, nwarns := summaryCounts(t, res)
	assert.Equal(t, 1, nwarns, res.String())

	res = e.runDoctor(t, nil, "--disable-version-check", "--fix")
	assert.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, `[FIXED] bot/be-nice: archived as "be-nice (archived)"`)

	res = e.runDoctor(t, nil, "--disable-version-check")
	assert.Zero(t, res.code, res.String())
	assert.NotContains(t, res.stdout, "bot/be-nice")
	assert.Contains(t, res.stdout, "\n0 error(s), 0 warning(s)\n", res.String())
}
