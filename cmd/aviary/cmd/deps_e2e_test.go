package cmd

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/transcribe"
)

// End-to-end tests for `aviary deps status` and `aviary deps install`, run as
// separate processes like the auth and token tests. Model downloads go to a
// local fake server (see modelServerEnv), and whisper-cli and ffmpeg are
// placed in the deps directory so no package manager ever runs.

// modelServerEnv, when set in a CLI process, sends every request of the
// default HTTP client to this URL instead, so model downloads never leave
// localhost.
const modelServerEnv = "AVIARY_CMD_TEST_MODEL_SERVER"

// useModelServer points the default HTTP client at the URL in
// modelServerEnv, keeping each request's path. It is called by TestMain in
// CLI processes.
func useModelServer() {
	raw := os.Getenv(modelServerEnv)
	if raw == "" {
		return
	}
	target, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	http.DefaultClient.Transport = redirectTransport{target: target, base: http.DefaultTransport}
}

// redirectTransport sends every request to target.
type redirectTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = t.target.Scheme, t.target.Host
	req.Host = t.target.Host
	return t.base.RoundTrip(req)
}

// whisperModelServer serves ggml model files and counts requests by path.
type whisperModelServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests map[string]int
	// slow models send part of their body and then stall until the client
	// goes away.
	slow map[string]bool
}

func newWhisperModelServer(t *testing.T) *whisperModelServer {
	t.Helper()
	s := &whisperModelServer{requests: map[string]int{}, slow: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *whisperModelServer) serve(w http.ResponseWriter, r *http.Request) {
	name := path.Base(r.URL.Path)
	s.mu.Lock()
	s.requests[name]++
	slow := s.slow[name]
	s.mu.Unlock()
	if !strings.HasPrefix(name, "ggml-") || !strings.HasSuffix(name, ".bin") {
		http.NotFound(w, r)
		return
	}
	if slow {
		w.Header().Set("Content-Length", "1073741824")
		_, _ = w.Write(bytes.Repeat([]byte{0}, 64<<10))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	_, _ = w.Write(fakeModelBody(name))
}

func fakeModelBody(file string) []byte { return []byte("fake whisper model " + file) }

// totalRequests is the number of requests the server has seen.
func (s *whisperModelServer) totalRequests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.requests {
		n += c
	}
	return n
}

// depsEnv is a cliEnv whose processes download from a fake model server.
type depsEnv struct {
	*cliEnv
	models *whisperModelServer
	// pathDir is the only directory on the processes' PATH. It is empty, so
	// no real package manager can be found.
	pathDir string
	env     []string
}

func newDepsEnv(t *testing.T) *depsEnv {
	t.Helper()
	return &depsEnv{cliEnv: newCLIEnv(t), models: newWhisperModelServer(t), pathDir: t.TempDir()}
}

// setConfig replaces aviary.yaml with the server config plus extra.
func (e *depsEnv) setConfig(t *testing.T, extra string) {
	t.Helper()
	cfg := fmt.Sprintf("server:\n  port: %d\n  no_tls: true\n  auto_update: false\n%s", e.port, extra)
	require.NoError(t, os.WriteFile(filepath.Join(e.dataDir(), "aviary.yaml"), []byte(cfg), 0o600))
}

// installFakeBinaries puts whisper-cli and ffmpeg in dataDir's deps
// directory, where Detect finds them before PATH, so install has no
// packages to install.
func installFakeBinaries(t *testing.T, dataDir string) {
	t.Helper()
	bin := filepath.Join(dataDir, "deps", "bin")
	require.NoError(t, os.MkdirAll(bin, 0o750))
	for _, name := range []string{"whisper-cli", "ffmpeg"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("fake"), 0o700)) //nolint:gosec // test stand-in, never run
	}
}

func modelsDir(dataDir string) string { return filepath.Join(dataDir, "deps", "whisper") }

func (e *depsEnv) command(ctx context.Context, args ...string) *exec.Cmd {
	c := e.cliEnv.command(ctx, args...)
	c.Env = append(c.Env, modelServerEnv+"="+e.models.URL, "PATH="+e.pathDir)
	c.Env = append(c.Env, e.env...)
	return c
}

func (e *depsEnv) run(t *testing.T, args ...string) cliResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := e.command(ctx, args...)
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	err := c.Run()
	res := cliResult{stdout: stdout.String(), stderr: stderr.String()}
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.code = exitErr.ExitCode()
	} else {
		require.NoError(t, err, "running aviary %v", args)
	}
	return res
}

func (e *depsEnv) mustRun(t *testing.T, args ...string) cliResult {
	t.Helper()
	res := e.run(t, args...)
	require.Zero(t, res.code, "aviary %v\n%s", args, res)
	return res
}

// modelLine is the status line for model at path.
func modelLine(model, state, path string) string {
	return fmt.Sprintf("  model        %s %s  %s\n", model, state, path)
}

func downloadTemps(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".download-*"))
	require.NoError(t, err)
	return matches
}

func TestDepsE2EStatusUsesConfiguredModel(t *testing.T) {
	e := newDepsEnv(t)
	e.setConfig(t, "transcription:\n  model: small\n")

	res := e.mustRun(t, "deps", "status")
	path := filepath.Join(modelsDir(e.dataDir()), "ggml-small.bin")
	assert.Contains(t, res.stdout, modelLine("small", "missing", path), res.String())
	assert.Contains(t, res.stdout, "Run `aviary deps install` to install what is missing.")
	assert.Zero(t, e.models.totalRequests(), "status must not download anything")
}

func TestDepsE2EStatusDataDir(t *testing.T) {
	e := newDepsEnv(t)
	e.setConfig(t, "transcription:\n  model: small\n")
	other := t.TempDir()

	res := e.mustRun(t, "--data-dir", other, "deps", "status")
	path := filepath.Join(modelsDir(other), "ggml-small.bin")
	assert.Contains(t, res.stdout, modelLine("small", "missing", path), res.String())
	assert.NotContains(t, res.stdout, modelsDir(e.dataDir()))
}

func TestDepsE2EStatusConfigFlag(t *testing.T) {
	e := newDepsEnv(t)
	e.setConfig(t, "transcription:\n  model: small\n")
	alt := filepath.Join(t.TempDir(), "other.yaml")
	require.NoError(t, os.WriteFile(alt, []byte("transcription:\n  model: tiny.en\n"), 0o600))

	res := e.mustRun(t, "--config", alt, "deps", "status")
	path := filepath.Join(modelsDir(e.dataDir()), "ggml-tiny.en.bin")
	assert.Contains(t, res.stdout, modelLine("tiny.en", "missing", path), res.String())
	assert.NotContains(t, res.stdout, "small")
}

func TestDepsE2EStatusModelEnv(t *testing.T) {
	t.Run("used without a configured model", func(t *testing.T) {
		e := newDepsEnv(t)
		e.env = []string{transcribe.ModelEnv + "=medium"}

		res := e.mustRun(t, "deps", "status")
		path := filepath.Join(modelsDir(e.dataDir()), "ggml-medium.bin")
		assert.Contains(t, res.stdout, modelLine("medium", "missing", path), res.String())
	})
	t.Run("config wins over env", func(t *testing.T) {
		e := newDepsEnv(t)
		e.setConfig(t, "transcription:\n  model: small\n")
		e.env = []string{transcribe.ModelEnv + "=medium"}

		res := e.mustRun(t, "deps", "status")
		path := filepath.Join(modelsDir(e.dataDir()), "ggml-small.bin")
		assert.Contains(t, res.stdout, modelLine("small", "missing", path), res.String())
		assert.NotContains(t, res.stdout, "medium")
	})
}

func TestDepsE2EInvalidConfigIsReported(t *testing.T) {
	skipUntilFixed(t, 2448)
	cases := []struct {
		name   string
		config string
		args   []string
	}{
		{name: "type error", config: "transcription:\n  model: tiny\nserver:\n  port: \"abc\"\n"},
		{name: "unparseable", config: "transcription:\n  model: \"base.en\n"},
		{name: "missing --config file", args: []string{"--config", filepath.Join(t.TempDir(), "missing.yaml")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newDepsEnv(t)
			installFakeBinaries(t, e.dataDir())
			if tc.config != "" {
				require.NoError(t, os.WriteFile(filepath.Join(e.dataDir(), "aviary.yaml"), []byte(tc.config), 0o600))
			}
			for _, sub := range []string{"status", "install"} {
				res := e.run(t, append(append([]string{}, tc.args...), "deps", sub)...)
				assert.NotZero(t, res.code, "deps %s\n%s", sub, res)
				assert.Contains(t, res.stdout+res.stderr, ".yaml", "deps %s should name the config\n%s", sub, res)
				assert.NotContains(t, res.stdout, transcribe.DefaultModel, "deps %s fell back to the default model\n%s", sub, res)
			}
			assert.Zero(t, e.models.totalRequests(), "nothing may be downloaded")
			assert.NoFileExists(t, filepath.Join(modelsDir(e.dataDir()), "ggml-"+transcribe.DefaultModel+".bin"))
		})
	}
}

func TestDepsE2EInstallUnknownModel(t *testing.T) {
	e := newDepsEnv(t)
	installFakeBinaries(t, e.dataDir())
	e.setConfig(t, "transcription:\n  model: BASE.EN\n")

	res := e.run(t, "deps", "install")
	assert.NotZero(t, res.code, res.String())
	assert.Contains(t, res.stdout+res.stderr, "choose a model such as base.en", res.String())
	assert.Zero(t, e.models.totalRequests(), "an unknown model must not be downloaded")
	entries, err := os.ReadDir(modelsDir(e.dataDir()))
	if err == nil {
		assert.Empty(t, entries, "the models directory should stay empty")
	} else {
		assert.ErrorIs(t, err, os.ErrNotExist)
	}
}

func TestDepsE2EInstallDownloadsModelOnce(t *testing.T) {
	e := newDepsEnv(t)
	installFakeBinaries(t, e.dataDir())
	e.setConfig(t, "transcription:\n  model: small\n")
	path := filepath.Join(modelsDir(e.dataDir()), "ggml-small.bin")

	res := e.mustRun(t, "deps", "install")
	assert.Contains(t, res.stdout, "Downloading whisper model small\n", res.String())
	assert.Contains(t, res.stdout, modelLine("small", "downloaded", path), res.String())
	assert.NotContains(t, res.stdout, "Installing ", "no packages should be installed")
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, fakeModelBody("ggml-small.bin"), got)
	assert.Equal(t, 1, e.models.totalRequests())
	assert.Empty(t, downloadTemps(t, modelsDir(e.dataDir())))

	res = e.mustRun(t, "deps", "status")
	assert.Contains(t, res.stdout, modelLine("small", "downloaded", path), res.String())
	assert.NotContains(t, res.stdout, "Run `aviary deps install`")

	res = e.mustRun(t, "deps", "install")
	assert.NotContains(t, res.stdout, "Downloading", res.String())
	assert.Equal(t, 1, e.models.totalRequests(), "a second install must not download again")
}

func TestDepsE2EInterruptedInstallLeavesNoTempFile(t *testing.T) {
	skipUntilFixed(t, 2449)
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot send an interrupt to a child process")
	}
	e := newDepsEnv(t)
	installFakeBinaries(t, e.dataDir())
	e.setConfig(t, "transcription:\n  model: large-v3\n")
	e.models.mu.Lock()
	e.models.slow["ggml-large-v3.bin"] = true
	e.models.mu.Unlock()
	dir := modelsDir(e.dataDir())

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := e.command(ctx, "deps", "install")
	out := &lockedBuffer{}
	c.Stdout, c.Stderr = out, out
	require.NoError(t, c.Start())
	exited := make(chan struct{})
	go func() {
		_ = c.Wait()
		close(exited)
	}()

	require.Eventually(t, func() bool {
		for _, tmp := range downloadTemps(t, dir) {
			if info, err := os.Stat(tmp); err == nil && info.Size() > 0 {
				return true
			}
		}
		return false
	}, 30*time.Second, 50*time.Millisecond, "download never started:\n%s", out.String())

	require.NoError(t, c.Process.Signal(os.Interrupt))
	select {
	case <-exited:
	case <-time.After(20 * time.Second):
		_ = c.Process.Kill()
		<-exited
		t.Fatalf("deps install did not stop after an interrupt:\n%s", out.String())
	}
	assert.Empty(t, downloadTemps(t, dir), "interrupted download left a temp file:\n%s", out.String())
	assert.NoFileExists(t, filepath.Join(dir, "ggml-large-v3.bin"))
}

func TestDepsE2ERejectsExtraArguments(t *testing.T) {
	e := newDepsEnv(t)
	installFakeBinaries(t, e.dataDir())
	for _, sub := range []string{"status", "install"} {
		res := e.run(t, "deps", sub, "foo", "bar")
		assert.NotZero(t, res.code, "deps %s foo bar\n%s", sub, res)
		assert.Contains(t, res.stderr, `unknown command "foo"`, res.String())
		assert.NotContains(t, res.stdout, "Transcription", "deps %s ran despite extra arguments", sub)
	}
	assert.Zero(t, e.models.totalRequests())
}
