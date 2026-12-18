package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSetting(t *testing.T) {
	orig := readBuildInfo
	t.Cleanup(func() { readBuildInfo = orig })

	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc123"},
			{Key: "vcs.modified", Value: "true"},
		}}, true
	}
	assert.Equal(t, "abc123", buildSetting("vcs.revision"))
	assert.Equal(t, "true", buildSetting("vcs.modified"))
	assert.Empty(t, buildSetting("vcs.time"), "a missing setting is empty")

	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	assert.Empty(t, buildSetting("vcs.revision"), "a binary without build info has no settings")
}

func TestCheckModeRejectsUnknownMode(t *testing.T) {
	check, err := CheckMode(context.Background(), nil, InstallType("nightly"))
	assert.EqualError(t, err, `unknown upgrade mode "nightly"`)
	assert.Equal(t, CheckResult{}, check)
}

func TestThrottledCheckDoesNotCacheCancelledCheck(t *testing.T) {
	ClearCache()
	t.Cleanup(ClearCache)

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := throttledCheck(ctx, false, func() (CheckResult, error) {
		calls++
		cancel()
		return CheckResult{}, ctx.Err()
	})
	assert.ErrorIs(t, err, context.Canceled)

	out, err := throttledCheck(context.Background(), false, func() (CheckResult, error) {
		calls++
		return CheckResult{LatestVersion: "v1.0.0"}, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, "v1.0.0", out.LatestVersion)
	assert.Equal(t, 2, calls, "a check cut off by its caller must not be reused")
}

func TestThrottledCheckGivesUpWaitingWhenCancelled(t *testing.T) {
	checkSem <- struct{}{} // another check is running
	t.Cleanup(func() { <-checkSem })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := throttledCheck(ctx, false, func() (CheckResult, error) {
		t.Error("check ran while another check held the slot")
		return CheckResult{}, nil
	})
	assert.ErrorContains(t, err, "waiting for another version check")
	assert.ErrorIs(t, err, context.Canceled)
}

func TestBinaryNameFor(t *testing.T) {
	assert.Equal(t, "aviary.exe", binaryNameFor("windows"))
	assert.Equal(t, "aviary", binaryNameFor("linux"))
	assert.Equal(t, "aviary", binaryNameFor("darwin"))
}

func TestInstallFailsWhenNoVersionResolves(t *testing.T) {
	// A dev build with no checkout reports no latest version and no error.
	withGitMode(t, "dev", "", false)
	target := filepath.Join(t.TempDir(), "aviary")

	_, err := Install(context.Background(), InstallOptions{TargetPath: target})
	assert.EqualError(t, err, "unable to resolve target version")
	assert.NoFileExists(t, target)
}

// serveRelease serves checksums.txt listing archive for tag v1.4.0, and the
// archive itself unless serveAsset is false. It returns the host's URL.
func serveRelease(t *testing.T, archive []byte, serveAsset bool) string {
	t.Helper()
	asset := assetBaseName("v1.4.0", runtime.GOOS, runtime.GOARCH) + ".tar.gz"
	sum := sha256.Sum256(archive)
	prefix := "/" + DefaultRepo + "/releases/download/v1.4.0/"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == prefix+checksumsAsset:
			_, _ = fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), asset)
		case r.URL.Path == prefix+asset && serveAsset:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func installOldBinary(t *testing.T) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "aviary")
	require.NoError(t, os.WriteFile(target, []byte("old binary"), 0o755))
	return target
}

func assertOldBinary(t *testing.T, target string) {
	t.Helper()
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "old binary", string(got), "a failed install must leave the binary alone")
}

func TestInstallErrors(t *testing.T) {
	useReleaseBuild(t, "1.2.3")
	forceDirectDownload(t)
	ctx := context.Background()

	t.Run("temp dir unavailable", func(t *testing.T) {
		base := serveRelease(t, releaseArchive(t, "new binary"), true)
		missing := filepath.Join(t.TempDir(), "missing")
		t.Setenv("TMPDIR", missing)
		t.Setenv("TMP", missing)
		t.Setenv("TEMP", missing)
		target := installOldBinary(t)
		_, err := Install(ctx, InstallOptions{Version: "1.4.0", TargetPath: target, DownloadBase: base})
		assert.ErrorContains(t, err, "creating temp dir")
		assertOldBinary(t, target)
	})

	t.Run("asset download fails", func(t *testing.T) {
		base := serveRelease(t, releaseArchive(t, "new binary"), false)
		target := installOldBinary(t)
		_, err := Install(ctx, InstallOptions{Version: "1.4.0", TargetPath: target, DownloadBase: base})
		assert.ErrorContains(t, err, "HTTP 404")
		assertOldBinary(t, target)
	})

	t.Run("archive has no binary", func(t *testing.T) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: "README.md", Mode: 0o644, Size: 4}))
		_, err := tw.Write([]byte("docs"))
		require.NoError(t, err)
		require.NoError(t, tw.Close())
		require.NoError(t, gz.Close())
		base := serveRelease(t, buf.Bytes(), true)
		target := installOldBinary(t)
		_, err = Install(ctx, InstallOptions{Version: "1.4.0", TargetPath: target, DownloadBase: base})
		assert.ErrorContains(t, err, "not found in release archive")
		assertOldBinary(t, target)
	})

	t.Run("target cannot be created", func(t *testing.T) {
		base := serveRelease(t, releaseArchive(t, "new binary"), true)
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))
		_, err := Install(ctx, InstallOptions{Version: "1.4.0", TargetPath: filepath.Join(blocker, "aviary"), DownloadBase: base})
		assert.ErrorContains(t, err, "creating target dir")
	})
}

func TestDownloadFileTruncatedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Promise more bytes than are sent, so reading the body fails.
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("short"))
	}))
	t.Cleanup(srv.Close)

	err := downloadFile(context.Background(), srv.Client(), srv.URL, filepath.Join(t.TempDir(), "asset"))
	assert.ErrorContains(t, err, "writing download file")
}

func TestExtractBinaryTruncatedEntry(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "aviary", Mode: 0o755, Size: 1024}))
	_, err := tw.Write([]byte("partial"))
	require.NoError(t, err)
	// Close only the gzip stream, so the tar entry stays short of its size.
	require.NoError(t, gz.Close())
	archive := filepath.Join(dir, "release.tar.gz")
	require.NoError(t, os.WriteFile(archive, buf.Bytes(), 0o600))

	_, err = extractBinary(archive, dir, "aviary")
	assert.ErrorContains(t, err, "extracting binary")
}

func TestReplaceFileErrors(t *testing.T) {
	originalRename, originalAttempts := renameFile, renameAttempts
	renameAttempts = 1
	t.Cleanup(func() { renameFile, renameAttempts = originalRename, originalAttempts })

	t.Run("target dir cannot be created", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))
		err := replaceFile(filepath.Join(t.TempDir(), "src"), filepath.Join(blocker, "aviary"))
		assert.ErrorContains(t, err, "creating target dir")
	})

	t.Run("existing binary cannot be backed up", func(t *testing.T) {
		renameFile = func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, ".bak") {
				return errors.New("backup denied")
			}
			return originalRename(oldpath, newpath)
		}
		t.Cleanup(func() { renameFile = originalRename })
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		target := filepath.Join(dir, "aviary")
		require.NoError(t, os.WriteFile(src, []byte("new binary"), 0o755))
		require.NoError(t, os.WriteFile(target, []byte("old binary"), 0o755))

		err := replaceFile(src, target)
		assert.ErrorContains(t, err, "backing up existing binary: backup denied")
		assertOldBinary(t, target)
		assert.FileExists(t, src, "the new binary is kept when the swap is refused")
	})
}

func TestInstallBinaryCopyErrors(t *testing.T) {
	originalRename, originalAttempts := renameFile, renameAttempts
	renameAttempts = 1
	t.Cleanup(func() { renameFile, renameAttempts = originalRename, originalAttempts })
	// Every first rename crosses devices, forcing the copy fallback.
	exdevOnce := func() {
		calls := 0
		renameFile = func(oldpath, newpath string) error {
			calls++
			if calls == 1 {
				return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
			}
			return originalRename(oldpath, newpath)
		}
	}

	t.Run("source cannot be read", func(t *testing.T) {
		exdevOnce()
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		require.NoError(t, os.Mkdir(src, 0o755))
		targetDir := filepath.Join(dir, "out")
		require.NoError(t, os.Mkdir(targetDir, 0o755))

		err := installBinary(src, filepath.Join(targetDir, "aviary"))
		assert.ErrorContains(t, err, "copying source binary")
		entries, readErr := os.ReadDir(targetDir)
		require.NoError(t, readErr)
		assert.Empty(t, entries, "the staged copy must be cleaned up")
	})

	t.Run("source cannot be opened", func(t *testing.T) {
		skipWithoutPermissionChecks(t)
		exdevOnce()
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		require.NoError(t, os.WriteFile(src, []byte("bin"), 0o000))

		err := installBinary(src, filepath.Join(dir, "aviary"))
		assert.ErrorContains(t, err, "opening source binary")
		assert.NoFileExists(t, filepath.Join(dir, "aviary"))
	})

	t.Run("source cannot be removed", func(t *testing.T) {
		skipWithoutPermissionChecks(t)
		exdevOnce()
		srcDir := t.TempDir()
		src := filepath.Join(srcDir, "src")
		require.NoError(t, os.WriteFile(src, []byte("new binary"), 0o755))
		require.NoError(t, os.Chmod(srcDir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(srcDir, 0o755) })
		target := filepath.Join(t.TempDir(), "aviary")

		err := installBinary(src, target)
		assert.ErrorContains(t, err, "removing source binary")
		got, readErr := os.ReadFile(target)
		require.NoError(t, readErr)
		assert.Equal(t, "new binary", string(got), "the binary is installed before the source cleanup fails")
	})
}

// skipWithoutPermissionChecks skips tests that rely on Unix file permissions,
// which Windows and the root user do not enforce.
func skipWithoutPermissionChecks(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not enforce Unix file permissions")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permissions")
	}
}
