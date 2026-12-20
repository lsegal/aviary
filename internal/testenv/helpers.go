package testenv

import (
	"bytes"
	"log/slog"
	"os"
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
