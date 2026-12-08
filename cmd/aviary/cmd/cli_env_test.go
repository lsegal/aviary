package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/codingskills"
	internalmcp "github.com/lsegal/aviary/internal/mcp"
)

// Shared helpers for end-to-end tests that run the aviary CLI and server as
// separate processes. The test binary stands in for the aviary binary:
// TestMain runs Execute when cliProcessEnv is set, so no build step or network
// access is needed.

// cliProcessEnv makes the test binary act as the aviary CLI.
const cliProcessEnv = "AVIARY_CMD_TEST_RUN_CLI"

// knownBugsEnv runs tests that are skipped until their issue is fixed.
const knownBugsEnv = "AVIARY_RUN_KNOWN_BUGS"

// skipUntilFixed skips a test that fails until issue is fixed, unless
// knownBugsEnv is set. Remove the call once the fix merges.
func skipUntilFixed(t *testing.T, issue int) {
	t.Helper()
	if os.Getenv(knownBugsEnv) == "" {
		t.Skipf("fails until https://github.com/lsegal/aviary/issues/%d is fixed; set %s=1 to run", issue, knownBugsEnv)
	}
}

// cliEnv is an isolated XDG config home shared by CLI and server processes.
type cliEnv struct {
	configHome string
	port       int
	// env is added last to every process's environment, so it overrides
	// inherited values such as PATH.
	env []string
}

func (e *cliEnv) dataDir() string { return filepath.Join(e.configHome, "aviary") }

func (e *cliEnv) serverURL() string { return "http://localhost:" + strconv.Itoa(e.port) }

// newCLIEnv creates a config home with a plain-HTTP server config on a free
// port. It is marked as past its first launch, or a server would run
// `npx skills add --global` against the real home, a process that on Windows
// outlives the server and keeps the data dir from being removed.
func newCLIEnv(t *testing.T) *cliEnv {
	t.Helper()
	e := &cliEnv{configHome: t.TempDir(), port: freePort(t)}
	require.NoError(t, os.MkdirAll(e.dataDir(), 0o750))
	e.writeConfig(t, "")
	require.NoError(t, os.WriteFile(filepath.Join(e.dataDir(), codingskills.FirstLaunchMarker), nil, 0o600))
	return e
}

// writeConfig replaces the env's aviary.yaml with its server block followed
// by extra.
func (e *cliEnv) writeConfig(t *testing.T, extra string) {
	t.Helper()
	cfg := fmt.Sprintf("server:\n  port: %d\n  no_tls: true\n  auto_update: false\n%s", e.port, extra)
	require.NoError(t, os.WriteFile(filepath.Join(e.dataDir(), "aviary.yaml"), []byte(cfg), 0o600))
}

// command returns an aviary process with only this env's config home: every
// inherited AVIARY_* and XDG_CONFIG_HOME value is dropped so nothing reaches
// the user's real config. The env's own variables are added last.
func (e *cliEnv) command(ctx context.Context, args ...string) *exec.Cmd {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	c := exec.CommandContext(ctx, exe, args...)
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(key), "AVIARY_") || strings.EqualFold(key, "XDG_CONFIG_HOME") {
			continue
		}
		c.Env = append(c.Env, kv)
	}
	c.Env = append(c.Env, cliProcessEnv+"=1", "XDG_CONFIG_HOME="+e.configHome)
	c.Env = append(c.Env, e.env...)
	return c
}

// cliResult is a finished CLI process.
type cliResult struct {
	stdout, stderr string
	code           int
}

func (r cliResult) String() string {
	return fmt.Sprintf("exit %d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
}

// captureOutput captures c's stdout and stderr. The returned finish builds
// the result from the error of c.Run or c.Wait. A nonzero exit is a result,
// not an error; any other failure is returned with the exit code set to -1.
func captureOutput(c *exec.Cmd) (finish func(error) (cliResult, error)) {
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	return func(err error) (cliResult, error) {
		res := cliResult{stdout: stdout.String(), stderr: stderr.String()}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.code = exitErr.ExitCode()
			return res, nil
		}
		if err != nil {
			res.code = -1
		}
		return res, err
	}
}

// run runs the aviary CLI with args and waits for it to exit.
func (e *cliEnv) run(t *testing.T, args ...string) cliResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := e.command(ctx, args...)
	finish := captureOutput(c)
	res, err := finish(c.Run())
	require.NoError(t, err, "running aviary %v", args)
	return res
}

// mustRun runs the aviary CLI and requires it to succeed.
func (e *cliEnv) mustRun(t *testing.T, args ...string) cliResult {
	t.Helper()
	res := e.run(t, args...)
	require.Zero(t, res.code, "aviary %v\n%s", args, res)
	return res
}

// pendingRun is a CLI process still running.
type pendingRun struct {
	done chan cliResult
}

// start runs the aviary CLI in the background.
func (e *cliEnv) start(t *testing.T, args ...string) *pendingRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	c := e.command(ctx, args...)
	finish := captureOutput(c)
	require.NoError(t, c.Start())
	p := &pendingRun{done: make(chan cliResult, 1)}
	go func() {
		defer cancel()
		res, _ := finish(c.Wait())
		p.done <- res
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-p.done:
		case <-time.After(10 * time.Second):
		}
	})
	return p
}

// wait waits for the process to exit.
func (p *pendingRun) wait(t *testing.T) cliResult {
	t.Helper()
	select {
	case res := <-p.done:
		p.done <- res
		return res
	case <-time.After(60 * time.Second):
		t.Fatal("aviary did not exit")
		return cliResult{}
	}
}

// startServer runs `aviary serve` in the env and waits until its MCP
// endpoint answers. The server stops when the test ends, or earlier when the
// returned stop is called, so a test can start it again.
func (e *cliEnv) startServer(t *testing.T) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c := e.command(ctx, "serve")
	out := &lockedBuffer{}
	c.Stdout, c.Stderr = out, out
	require.NoError(t, c.Start())
	exited := make(chan struct{})
	go func() {
		_ = c.Wait()
		close(exited)
	}()
	// Registered after TempDir, so the process is gone before its data dir is
	// removed (Windows cannot remove files an open process holds).
	stop = sync.OnceFunc(func() {
		cancel()
		<-exited
	})
	t.Cleanup(func() {
		stop()
		releaseDataDir(t, e.dataDir())
		if t.Failed() {
			t.Logf("aviary serve output:\n%s", out.String())
		}
	})

	deadline := time.Now().Add(60 * time.Second)
	for {
		select {
		case <-exited:
			t.Fatalf("aviary serve exited early:\n%s", out.String())
		default:
		}
		if code, err := e.mcpStatus(""); err == nil && code == http.StatusUnauthorized {
			if _, err := os.Stat(filepath.Join(e.dataDir(), "aviary.pid")); err == nil {
				return stop
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("aviary serve did not start:\n%s", out.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// releaseDataDir removes a stopped server's data dir on Windows, retrying
// while it is still in use. Killing the server there does not kill the
// processes it started, and one still running in the data dir, its working
// directory, keeps TempDir from removing it until that process exits.
func releaseDataDir(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		return
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		err := os.RemoveAll(dir)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Logf("data dir still in use after aviary serve exited: %v", err)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// mcpStatus posts an MCP initialize request with token as the bearer token
// and returns the response status.
func (e *cliEnv) mcpStatus(token string) (int, error) {
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"0"}}}`
	req, err := http.NewRequest(http.MethodPost, e.serverURL()+"/mcp", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// token returns the token stored in the env's data dir.
func (e *cliEnv) token(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(e.dataDir(), "token"))
	require.NoError(t, err)
	return strings.TrimSpace(string(data))
}

// serverTool calls an MCP tool on the running server, as the web UI or an
// agent would, and returns its text and whether it failed.
func (e *cliEnv) serverTool(t *testing.T, name string, args map[string]any) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := internalmcp.NewRemoteClient(ctx, e.serverURL(), e.token(t))
	require.NoError(t, err)
	defer client.Close() //nolint:errcheck
	res, err := client.CallTool(ctx, name, args)
	require.NoError(t, err)
	var text strings.Builder
	for _, c := range res.Content {
		if b, err := json.Marshal(c); err == nil {
			var tc struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(b, &tc) == nil {
				text.WriteString(tc.Text)
			}
		}
	}
	return text.String(), res.IsError
}
