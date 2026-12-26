package testenv

import (
	"bytes"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// goos and geteuid are seams so tests can take the Windows and root branches
// of SkipUnlessPermissionsEnforced on any platform.
var (
	goos    = runtime.GOOS
	geteuid = os.Geteuid
)

// SkipUnlessPermissionsEnforced skips tests that rely on POSIX permission
// bits denying access, which Windows ignores and root bypasses.
func SkipUnlessPermissionsEnforced(t testing.TB) {
	t.Helper()
	if goos == "windows" {
		t.Skip("POSIX permission bits are not enforced on Windows")
	}
	if geteuid() == 0 {
		t.Skip("root bypasses permission bits")
	}
}

// Chmod sets mode on each path until the test ends, then restores the mode
// the path had before. It skips the test where permission bits are not
// enforced, as SkipUnlessPermissionsEnforced does.
func Chmod(t testing.TB, mode os.FileMode, paths ...string) {
	t.Helper()
	SkipUnlessPermissionsEnforced(t)
	chmod(t, mode, paths)
}

// ChmodUnlessRoot is Chmod for tests that still run on Windows, where a
// read-only mode on a file sets its read-only attribute. It skips only when
// running as root on other platforms.
func ChmodUnlessRoot(t testing.TB, mode os.FileMode, paths ...string) {
	t.Helper()
	if goos != "windows" && geteuid() == 0 {
		t.Skip("root bypasses permission bits")
	}
	chmod(t, mode, paths)
}

func chmod(t testing.TB, mode os.FileMode, paths []string) {
	t.Helper()
	for _, p := range paths {
		orig, err := swapMode(p, mode)
		if err != nil {
			t.Fatalf("chmod %s: %v", p, err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, orig) })
	}
}

// swapMode sets mode on path and returns the permission bits it had before.
func swapMode(path string, mode os.FileMode) (os.FileMode, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Mode().Perm(), os.Chmod(path, mode)
}

// LogBuffer collects log output and is safe for concurrent writers.
type LogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p to the buffer.
func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns everything logged so far.
func (b *LogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Len returns the number of bytes logged so far.
func (b *LogBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}

// Reset discards everything logged so far.
func (b *LogBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

// CaptureLogs routes the default slog logger to a text handler at level for
// the rest of the test and returns the buffer it writes to. A nil level logs
// at INFO and above.
func CaptureLogs(t testing.TB, level slog.Leveler) *LogBuffer {
	t.Helper()
	buf := &LogBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// ExitedPID runs the test binary with no tests to completion and returns its
// PID, which belongs to a process that has already exited.
func ExitedPID(t testing.TB) int {
	t.Helper()
	// -test.run=^$ makes the test binary exit without running any test.
	cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // the test binary itself
	if err := cmd.Run(); err != nil {
		t.Fatalf("running a short-lived process: %v", err)
	}
	return cmd.Process.Pid
}

// SetTempDir points os.TempDir at dir on every platform until the test ends.
func SetTempDir(t testing.TB, dir string) {
	t.Helper()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
}

// BreakTempDir points os.TempDir at a directory that does not exist, so
// creating temporary files fails until the test ends. It returns that path.
func BreakTempDir(t testing.TB) string {
	t.Helper()
	missing := filepath.Join(t.TempDir(), "missing")
	SetTempDir(t, missing)
	return missing
}

// FaultyFile wraps an open file and fails whichever of Stat, Seek, and Read
// has an error set, passing the others through to the file.
type FaultyFile struct {
	*os.File
	StatErr, SeekErr, ReadErr error
}

// Stat returns StatErr when set, otherwise the file's Stat.
func (f *FaultyFile) Stat() (os.FileInfo, error) {
	if f.StatErr != nil {
		return nil, f.StatErr
	}
	return f.File.Stat()
}

// Seek returns SeekErr when set, otherwise the file's Seek.
func (f *FaultyFile) Seek(offset int64, whence int) (int64, error) {
	if f.SeekErr != nil {
		return 0, f.SeekErr
	}
	return f.File.Seek(offset, whence)
}

// Read returns ReadErr when set, otherwise the file's Read.
func (f *FaultyFile) Read(p []byte) (int, error) {
	if f.ReadErr != nil {
		return 0, f.ReadErr
	}
	return f.File.Read(p)
}
