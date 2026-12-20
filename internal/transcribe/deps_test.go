package transcribe

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTool writes an executable script named name into a temp dir and makes
// lookPath find it (and nothing else). The script records its arguments to
// the returned file, prints output, and exits with code.
func fakeTool(t *testing.T, name, output string, code int) (argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args.txt")
	var path, script string
	if runtime.GOOS == "windows" {
		path = filepath.Join(dir, name+".bat")
		var lines strings.Builder
		lines.WriteString("@echo off\r\necho %*>>\"" + argsFile + "\"\r\n")
		for line := range strings.SplitSeq(output, "\n") {
			lines.WriteString("echo " + line + "\r\n")
		}
		lines.WriteString("exit /b " + strconv.Itoa(code) + "\r\n")
		script = lines.String()
	} else {
		path = filepath.Join(dir, name)
		script = "#!/bin/sh\necho \"$@\" >> '" + argsFile + "'\nprintf '%s\\n' '" + strings.ReplaceAll(output, "\n", "' '") + "'\nexit " + strconv.Itoa(code) + "\n"
	}
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755)) //nolint:gosec // test script must be executable
	orig := lookPath
	lookPath = func(n string) (string, error) {
		if n == name {
			return path, nil
		}
		return "", errors.New("not found")
	}
	t.Cleanup(func() { lookPath = orig })
	return argsFile
}

// useGOOS makes installPackages choose the package manager for os.
func useGOOS(t *testing.T, os string) {
	t.Helper()
	orig := goos
	goos = os
	t.Cleanup(func() { goos = orig })
}

func readArgs(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(strings.ReplaceAll(string(data), "\r", "")), "\n") {
		lines = append(lines, strings.TrimSpace(line))
	}
	return lines
}

func TestInstallPackages_BrewSuccessLogsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("brew is not used on Windows")
	}
	args := fakeTool(t, "brew", "installed whisper-cpp\ninstalled ffmpeg", 0)
	var log []string
	err := installPackages(context.Background(), []string{"whisper-cpp", "ffmpeg"}, func(s string) { log = append(log, s) })
	require.NoError(t, err)
	assert.Equal(t, []string{"install whisper-cpp ffmpeg"}, readArgs(t, args))
	assert.Equal(t, []string{"installed whisper-cpp\ninstalled ffmpeg"}, log)
}

func TestInstallPackages_BrewFailureReportsFirstLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("brew is not used on Windows")
	}
	fakeTool(t, "brew", "Error: no formula ffmpeg\nsecond line", 1)
	err := installPackages(context.Background(), []string{"ffmpeg"}, func(string) { t.Fatal("failure must not log output") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "brew install ffmpeg failed")
	assert.Contains(t, err.Error(), "Error: no formula ffmpeg")
	assert.NotContains(t, err.Error(), "second line")
}

func TestInstallPackages_WingetInstallsEachPackageByID(t *testing.T) {
	useGOOS(t, "windows")
	args := fakeTool(t, "winget", "ok", 0)
	err := installPackages(context.Background(), []string{"whisper-cpp", "ffmpeg"}, func(string) {
		// no-op: this test does not inspect installer progress output
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"install --silent --accept-package-agreements --accept-source-agreements --id ggerganov.whisper.cpp",
		"install --silent --accept-package-agreements --accept-source-agreements --id Gyan.FFmpeg",
	}, readArgs(t, args))
}

func TestInstallPackages_WingetFailureReportsFirstLine(t *testing.T) {
	useGOOS(t, "windows")
	fakeTool(t, "winget", "No package found\nmore", 1)
	err := installPackages(context.Background(), []string{"ffmpeg"}, func(string) {
		// no-op: this test does not inspect installer progress output
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "winget install Gyan.FFmpeg failed")
	assert.Contains(t, err.Error(), "No package found")
}

func TestInstallPackages_NoPackageManager(t *testing.T) {
	useTempDataDir(t)
	stubPath(t)
	err := installPackages(context.Background(), []string{"whisper-cpp", "ffmpeg"}, func(string) { t.Fatal("nothing should be logged") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no supported package manager found")
	assert.Contains(t, err.Error(), "whisper-cpp and ffmpeg")
	assert.Contains(t, err.Error(), filepath.Join(DepsDir(), "bin"))
}

// useModelServer points model downloads at handler.
func useModelServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	orig := modelBaseURL
	modelBaseURL = srv.URL + "/"
	t.Cleanup(func() { modelBaseURL = orig })
}

// assertNoDownload checks that dest and no temporary download file exist.
func assertNoDownload(t *testing.T, dest string) {
	t.Helper()
	assert.NoFileExists(t, dest)
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(dest), ".download-*"))
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestDownloadModel_Non200(t *testing.T) {
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	})
	dest := filepath.Join(t.TempDir(), "models", "ggml-tiny.bin")
	err := downloadModel(context.Background(), "tiny", dest, discardLog)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "downloading model tiny")
	assert.Contains(t, err.Error(), "404")
	assert.NoDirExists(t, filepath.Dir(dest))
}

func TestDownloadModel_TruncatedBodyLeavesNoFile(t *testing.T) {
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("partial"))
	})
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	err := downloadModel(context.Background(), "tiny", dest, discardLog)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "downloading model tiny")
	assertNoDownload(t, dest)
}

func TestDownloadModel_UnwritableDestination(t *testing.T) {
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("model-bytes"))
	})
	// The destination's parent is a regular file, so no directory can be made.
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	dest := filepath.Join(blocker, "ggml-tiny.bin")
	require.Error(t, downloadModel(context.Background(), "tiny", dest, discardLog))
	assert.NoFileExists(t, dest)
}

func TestDownloadModel_DestinationIsDirectory(t *testing.T) {
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("model-bytes"))
	})
	// A non-empty directory at dest makes the final rename fail.
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.NoError(t, os.MkdirAll(filepath.Join(dest, "keep"), 0o755))
	require.Error(t, downloadModel(context.Background(), "tiny", dest, discardLog))
	assert.DirExists(t, filepath.Join(dest, "keep"))
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(dest), ".download-*"))
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestDownloadModel_ConnectionError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	orig := modelBaseURL
	modelBaseURL = url + "/"
	t.Cleanup(func() { modelBaseURL = orig })
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	err := downloadModel(context.Background(), "tiny", dest, discardLog)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "downloading model tiny")
	assertNoDownload(t, dest)
}

func TestDownloadModel_InvalidURL(t *testing.T) {
	orig := modelBaseURL
	modelBaseURL = "://bad/"
	t.Cleanup(func() { modelBaseURL = orig })
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.Error(t, downloadModel(context.Background(), "tiny", dest, discardLog))
	assertNoDownload(t, dest)
}

func discardLog(string) {
	// Tests that don't check progress drop its lines.
}

func TestDownloadModel_CancelRemovesTempFile(t *testing.T) {
	sent := make(chan struct{})
	useModelServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		close(sent)
		<-r.Context().Done()
	})
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-sent
		cancel()
	}()
	err := downloadModel(ctx, "tiny", dest, discardLog)
	require.ErrorIs(t, err, context.Canceled)
	assertNoDownload(t, dest)
}

func TestDownloadModel_RemovesStaleDownloads(t *testing.T) {
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("model-bytes"))
	})
	dir := t.TempDir()
	stale := filepath.Join(dir, ".download-111")
	fresh := filepath.Join(dir, ".download-222")
	require.NoError(t, os.WriteFile(stale, []byte("old"), 0o600))
	require.NoError(t, os.WriteFile(fresh, []byte("in progress"), 0o600))
	old := time.Now().Add(-2 * staleDownloadAge)
	require.NoError(t, os.Chtimes(stale, old, old))

	dest := filepath.Join(dir, "ggml-tiny.bin")
	require.NoError(t, downloadModel(context.Background(), "tiny", dest, discardLog))

	assert.NoFileExists(t, stale)
	assert.FileExists(t, fresh, "a recently written download may belong to another process")
	data, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, "model-bytes", string(data))
	if runtime.GOOS != "windows" {
		info, err := os.Stat(dest)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	}
}

func TestDownloadModel_LogsProgress(t *testing.T) {
	body := strings.Repeat("x", 4096)
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		for i := 0; i < len(body); i += 1024 {
			_, _ = w.Write([]byte(body[i : i+1024]))
			w.(http.Flusher).Flush()
		}
	})
	var lines []string
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.NoError(t, downloadModel(context.Background(), "tiny", dest, func(l string) { lines = append(lines, l) }))
	require.NotEmpty(t, lines)
	assert.Equal(t, "Downloaded 4.0 KiB of 4.0 KiB (100%)", lines[len(lines)-1])
}

func TestDownloadModel_LogsProgressWithoutLength(t *testing.T) {
	orig := progressInterval
	progressInterval = 0
	t.Cleanup(func() { progressInterval = orig })
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		// Flushing before the body is complete makes the response chunked,
		// so the client sees no Content-Length.
		_, _ = w.Write([]byte("model"))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("-bytes"))
	})
	var lines []string
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.NoError(t, downloadModel(context.Background(), "tiny", dest, func(l string) { lines = append(lines, l) }))
	require.NotEmpty(t, lines)
	assert.Equal(t, "Downloaded 11 B", lines[len(lines)-1])
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[int64]string{
		0:          "0 B",
		1023:       "1023 B",
		1024:       "1.0 KiB",
		43055348:   "41.1 MiB",
		3095033483: "2.9 GiB",
		5 << 40:    "5.0 TiB",
		5 << 50:    "5120.0 TiB",
	} {
		assert.Equal(t, want, formatBytes(n), "formatBytes(%d)", n)
	}
}

func TestDetect_EmptyModelFileIsAProblem(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	path := filepath.Join(t.TempDir(), "empty.bin")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	st := Detect(path)
	assert.False(t, st.Model.Downloaded)
	assert.Equal(t, "is empty", st.Model.Problem)
	assert.Equal(t, []string{"whisper model " + path}, st.Missing())
}

func TestFindBinary_WindowsUsesExeInDepsDir(t *testing.T) {
	useTempDataDir(t)
	stubPath(t)
	useGOOS(t, "windows")
	bin := filepath.Join(DepsDir(), "bin", "ffmpeg.exe")
	require.NoError(t, os.MkdirAll(filepath.Dir(bin), 0o755))
	require.NoError(t, os.WriteFile(bin, []byte("exe"), 0o755)) //nolint:gosec // test binary must be executable
	got := findBinary("ffmpeg", "ffmpeg")
	assert.Equal(t, Binary{Name: "ffmpeg", Installed: true, Path: bin}, got)

	// Without the suffix the same file is not found on another platform.
	useGOOS(t, "linux")
	assert.Equal(t, Binary{Name: "ffmpeg"}, findBinary("ffmpeg", "ffmpeg"))
}

// usePackageInstall replaces the package manager for one test.
func usePackageInstall(t *testing.T, fn func(context.Context, []string, func(string)) error) {
	t.Helper()
	orig := packageInstall
	packageInstall = fn
	t.Cleanup(func() { packageInstall = orig })
}

func TestInstall_ReportsPackageInstallFailure(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "ffmpeg")
	writeModel(t, "base.en")
	var got []string
	usePackageInstall(t, func(_ context.Context, pkgs []string, _ func(string)) error {
		got = pkgs
		return errors.New("brew exploded")
	})
	var log []string
	st, err := Install(context.Background(), "base.en", func(l string) { log = append(log, l) })
	require.EqualError(t, err, "brew exploded")
	assert.Equal(t, []string{"whisper-cpp"}, got)
	assert.Equal(t, []string{"Installing whisper-cpp"}, log)
	assert.False(t, st.Whisper.Installed)
	assert.True(t, st.Model.Downloaded)
}

func TestInstall_MissingModelPathIsNotDownloaded(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	useModelServer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("a model path must not be downloaded")
	})
	path := filepath.Join(t.TempDir(), "missing.bin")
	st, err := Install(context.Background(), path, nil)
	require.EqualError(t, err, "model file "+path+" does not exist; put a ggml model there or choose a model such as "+DefaultModel)
	assert.False(t, st.Model.Downloaded)
	assert.NoFileExists(t, path)
}

func TestInstall_UnknownModelNameIsNotDownloaded(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	useModelServer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("an unknown model must not be downloaded")
	})
	_, err := Install(context.Background(), "huge", nil)
	require.EqualError(t, err, "model huge is not at "+ModelPath("huge")+"; download it there or choose a model such as "+DefaultModel)
}

func TestInstall_ReportsDownloadFailure(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	})
	var log []string
	st, err := Install(context.Background(), "tiny", func(l string) { log = append(log, l) })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tiny")
	assert.Contains(t, err.Error(), "404")
	assert.Equal(t, []string{"Downloading whisper model tiny"}, log)
	assert.False(t, st.Model.Downloaded)
	assert.NoFileExists(t, st.Model.Path)
}

// serveModel makes the model server answer with body.
func serveModel(t *testing.T, body string) {
	t.Helper()
	useModelServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	})
}

func TestDownloadModel_CreateTempFailure(t *testing.T) {
	serveModel(t, "model-bytes")
	orig := createTemp
	createTemp = func(string, string) (*os.File, error) { return nil, errors.New("disk full") }
	t.Cleanup(func() { createTemp = orig })
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.EqualError(t, downloadModel(context.Background(), "tiny", dest, discardLog), "disk full")
	assertNoDownload(t, dest)
}

func TestDownloadModel_CloseFailure(t *testing.T) {
	serveModel(t, "model-bytes")
	orig := closeFile
	closeFile = func(f *os.File) error {
		require.NoError(t, f.Close())
		return errors.New("flush failed")
	}
	t.Cleanup(func() { closeFile = orig })
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.EqualError(t, downloadModel(context.Background(), "tiny", dest, discardLog), "flush failed")
	assertNoDownload(t, dest)
}

func TestDownloadModel_ChmodFailure(t *testing.T) {
	serveModel(t, "model-bytes")
	orig := chmod
	var chmodded string
	chmod = func(name string, _ os.FileMode) error {
		chmodded = name
		return errors.New("permission denied")
	}
	t.Cleanup(func() { chmod = orig })
	dest := filepath.Join(t.TempDir(), "ggml-tiny.bin")
	require.EqualError(t, downloadModel(context.Background(), "tiny", dest, discardLog), "permission denied")
	assert.True(t, strings.HasPrefix(filepath.Base(chmodded), downloadPrefix), chmodded)
	assertNoDownload(t, dest)
}

func TestDownloadProgress_FinishLogsUnloggedTotal(t *testing.T) {
	var lines []string
	p := &downloadProgress{total: 100, logf: func(l string) { lines = append(lines, l) }, last: time.Now()}
	_, err := p.Write(make([]byte, 5))
	require.NoError(t, err)
	assert.Empty(t, lines, "5 of 100 bytes is under a tenth")
	p.finish()
	assert.Equal(t, []string{"Downloaded 5 B of 100 B (5%)"}, lines)
	p.finish()
	assert.Len(t, lines, 1, "finish does not repeat a total already logged")
}
