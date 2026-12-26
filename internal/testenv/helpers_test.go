package testenv

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkipUnlessPermissionsEnforced(t *testing.T) {
	ran := false
	t.Run("inner", func(t *testing.T) {
		SkipUnlessPermissionsEnforced(t)
		ran = true
	})
	wantRun := runtime.GOOS != "windows" && os.Geteuid() != 0
	assert.Equal(t, wantRun, ran)
}

func TestSkipUnlessPermissionsEnforcedBranches(t *testing.T) {
	tests := []struct {
		name     string
		goos     string
		euid     int
		wantSkip bool
	}{
		{name: "windows", goos: "windows", euid: 1000, wantSkip: true},
		{name: "root", goos: "linux", euid: 0, wantSkip: true},
		{name: "unprivileged", goos: "darwin", euid: 501, wantSkip: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origGOOS, origGeteuid := goos, geteuid
			t.Cleanup(func() { goos, geteuid = origGOOS, origGeteuid })
			goos = tc.goos
			geteuid = func() int { return tc.euid }

			ran := false
			skipped := false
			t.Run("inner", func(t *testing.T) {
				defer func() { skipped = t.Skipped() }()
				SkipUnlessPermissionsEnforced(t)
				ran = true
			})
			assert.Equal(t, tc.wantSkip, skipped)
			assert.Equal(t, !tc.wantSkip, ran)
		})
	}
}

func TestCaptureLogsFiltersByLevelAndRestores(t *testing.T) {
	prev := slog.Default()
	t.Run("capture", func(t *testing.T) {
		buf := CaptureLogs(t, slog.LevelWarn)
		slog.Info("quiet")
		assert.Zero(t, buf.Len())
		slog.Warn("loud", "k", "v")
		assert.Contains(t, buf.String(), `level=WARN msg=loud k=v`)
		buf.Reset()
		assert.Empty(t, buf.String())
	})
	assert.Same(t, prev, slog.Default(), "the previous default logger is restored")
}

func TestCaptureLogsDefaultsToInfo(t *testing.T) {
	buf := CaptureLogs(t, nil)
	slog.Debug("hidden")
	slog.Info("shown")
	assert.NotContains(t, buf.String(), "hidden")
	assert.Contains(t, buf.String(), "msg=shown")
}

func TestCaptureLogsConcurrentWriters(t *testing.T) {
	buf := CaptureLogs(t, slog.LevelDebug)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slog.Debug(fmt.Sprintf("line-%d", i))
			_ = buf.String()
		}()
	}
	wg.Wait()
	assert.Equal(t, 20, strings.Count(buf.String(), "msg=line-"))
}

func TestChmodAppliesModeAndRestoresOriginal(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o640))
	require.NoError(t, os.Chmod(file, 0o640))
	t.Run("inner", func(t *testing.T) {
		Chmod(t, 0o500, dir)
		Chmod(t, 0o400, file)
		assertPerm(t, 0o500, dir)
		assertPerm(t, 0o400, file)
	})
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		assertPerm(t, 0o640, file)
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.NotZero(t, info.Mode().Perm()&0o200, "the directory is writable again")
	}
}

func TestChmodSkipsWherePermissionsAreNotEnforced(t *testing.T) {
	origGOOS, origGeteuid := goos, geteuid
	t.Cleanup(func() { goos, geteuid = origGOOS, origGeteuid })
	goos = "windows"
	file := filepath.Join(t.TempDir(), "f")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	before, err := os.Stat(file)
	require.NoError(t, err)

	skipped := false
	t.Run("inner", func(t *testing.T) {
		defer func() { skipped = t.Skipped() }()
		Chmod(t, 0o400, file)
	})
	assert.True(t, skipped)
	after, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, before.Mode(), after.Mode(), "a skipped test leaves the mode alone")
}

func TestChmodUnlessRootBranches(t *testing.T) {
	tests := []struct {
		name     string
		goos     string
		euid     int
		wantSkip bool
	}{
		{name: "windows runs", goos: "windows", euid: 0, wantSkip: false},
		{name: "root skips", goos: "linux", euid: 0, wantSkip: true},
		{name: "unprivileged runs", goos: "darwin", euid: 501, wantSkip: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origGOOS, origGeteuid := goos, geteuid
			t.Cleanup(func() { goos, geteuid = origGOOS, origGeteuid })
			goos = tc.goos
			geteuid = func() int { return tc.euid }
			file := filepath.Join(t.TempDir(), "f")
			require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

			skipped := false
			t.Run("inner", func(t *testing.T) {
				defer func() { skipped = t.Skipped() }()
				ChmodUnlessRoot(t, 0o400, file)
				info, err := os.Stat(file)
				require.NoError(t, err)
				assert.Zero(t, info.Mode().Perm()&0o200, "the file is read-only")
			})
			assert.Equal(t, tc.wantSkip, skipped)
			info, err := os.Stat(file)
			require.NoError(t, err)
			assert.NotZero(t, info.Mode().Perm()&0o200, "the file is writable again")
		})
	}
}

// fatalTB records Fatalf and stops the helper the way testing.T would.
type fatalTB struct {
	testing.TB
	msg string
}

type fatalStop struct{}

func (f *fatalTB) Helper() {
	// Intentionally empty: the fake has no call-site reporting to adjust.
}

func (f *fatalTB) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
	panic(fatalStop{})
}

func TestChmodFailsForMissingPath(t *testing.T) {
	tb := &fatalTB{TB: t}
	missing := filepath.Join(t.TempDir(), "missing")
	func() {
		defer func() {
			if r := recover(); r != nil {
				_, ok := r.(fatalStop)
				require.True(t, ok, "unexpected panic: %v", r)
			}
		}()
		chmod(tb, 0o400, []string{missing})
	}()
	assert.Contains(t, tb.msg, "chmod "+missing)
}

func assertPerm(t *testing.T, want os.FileMode, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, want, info.Mode().Perm())
}

func TestExitedPID(t *testing.T) {
	pid := ExitedPID(t)
	assert.Positive(t, pid)
	assert.NotEqual(t, os.Getpid(), pid)
}

func TestExitedPIDFailsWhenTheProcessCannotRun(t *testing.T) {
	setArgv0(t, filepath.Join(t.TempDir(), "missing"))
	tb := &fatalTB{TB: t}
	func() {
		defer func() {
			if r := recover(); r != nil {
				_, ok := r.(fatalStop)
				require.True(t, ok, "unexpected panic: %v", r)
			}
		}()
		ExitedPID(tb)
	}()
	assert.Contains(t, tb.msg, "running a short-lived process")
}

func TestSetTempDir(t *testing.T) {
	dir := t.TempDir()
	SetTempDir(t, dir)
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		assert.Equal(t, dir, os.Getenv(key), key)
	}
	assert.Equal(t, dir, os.TempDir())
}

func TestBreakTempDir(t *testing.T) {
	missing := BreakTempDir(t)
	assert.Equal(t, missing, os.TempDir())
	assert.NoDirExists(t, missing)
	_, err := os.CreateTemp("", "x")
	assert.Error(t, err, "creating a temp file fails")
}

func TestFaultyFilePassesThroughWithoutErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	require.NoError(t, os.WriteFile(path, []byte("abc"), 0o600))
	file, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	f := &FaultyFile{File: file}

	info, err := f.Stat()
	require.NoError(t, err)
	assert.Equal(t, int64(3), info.Size())
	off, err := f.Seek(1, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), off)
	buf := make([]byte, 4)
	n, err := f.Read(buf)
	require.NoError(t, err)
	assert.Equal(t, "bc", string(buf[:n]))
}

func TestFaultyFileReturnsInjectedErrors(t *testing.T) {
	boom := fmt.Errorf("boom")
	f := &FaultyFile{StatErr: boom, SeekErr: boom, ReadErr: boom}

	info, err := f.Stat()
	require.ErrorIs(t, err, boom)
	assert.Nil(t, info)
	off, err := f.Seek(1, 0)
	require.ErrorIs(t, err, boom)
	assert.Zero(t, off)
	n, err := f.Read(make([]byte, 1))
	require.ErrorIs(t, err, boom)
	assert.Zero(t, n)
}
