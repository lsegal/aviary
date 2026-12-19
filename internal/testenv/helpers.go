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
