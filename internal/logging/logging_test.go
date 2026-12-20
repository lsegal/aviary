package logging

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/lsegal/aviary/internal/store"
)

func setTestDataDir(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	store.SetDataDir(tmp)
	t.Cleanup(func() { store.SetDataDir("") })
}

func TestLogDir(t *testing.T) {
	setTestDataDir(t)
	assert.Equal(t, filepath.Join(store.DataDir(), "logs"), LogDir())
}

func TestLogFilePath(t *testing.T) {
	setTestDataDir(t)
	p := LogFilePath()
	want := filepath.Join(LogDir(), "aviary.log")
	assert.Equal(t, want, p)

}

func TestTeeHandler_Enabled(t *testing.T) {
	tests := []struct {
		name           string
		levelA, levelB slog.Level
		query          slog.Level
		want           bool
	}{
		{"debug enabled by b", slog.LevelWarn, slog.LevelDebug, slog.LevelDebug, true},
		{"warn enabled by both", slog.LevelWarn, slog.LevelDebug, slog.LevelWarn, true},
		{"error enabled by both", slog.LevelWarn, slog.LevelDebug, slog.LevelError, true},
		{"debug disabled by both", slog.LevelError, slog.LevelError, slog.LevelDebug, false},
		{"info disabled by both", slog.LevelError, slog.LevelError, slog.LevelInfo, false},
		{"error at both thresholds", slog.LevelError, slog.LevelError, slog.LevelError, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: tt.levelA})
			b := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: tt.levelB})
			h := &teeHandler{a: a, b: b}
			assert.Equal(t, tt.want, h.Enabled(context.Background(), tt.query))
		})
	}
}

func TestTeeHandler_Handle_WritesToBoth(t *testing.T) {
	var bufA, bufB bytes.Buffer
	a := slog.NewTextHandler(&bufA, &slog.HandlerOptions{Level: slog.LevelDebug})
	b := slog.NewTextHandler(&bufB, &slog.HandlerOptions{Level: slog.LevelDebug})
	h := &teeHandler{a: a, b: b}

	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "hello world", 0)
	err := h.Handle(context.Background(), rec)
	assert.NoError(t, err)

	assert.True(t, strings.Contains(bufA.String(), "hello world"))
	assert.True(t, strings.Contains(bufB.String(), "hello world"))

}

func TestTeeHandler_WithAttrs(t *testing.T) {
	var bufA, bufB bytes.Buffer
	a := slog.NewTextHandler(&bufA, &slog.HandlerOptions{Level: slog.LevelDebug})
	b := slog.NewTextHandler(&bufB, &slog.HandlerOptions{Level: slog.LevelDebug})
	h := &teeHandler{a: a, b: b}

	h2 := h.WithAttrs([]slog.Attr{slog.String("key", "val")})
	assert.NotNil(t, h2)

	th2, ok := h2.(*teeHandler)
	assert.True(t, ok)
	assert.NotNil(t, th2.a)
	assert.NotNil(t, th2.b)

	// Writing via th2 should include the attr in the output.
	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "attributed", 0)
	_ = th2.Handle(context.Background(), rec)
	assert.True(t, strings.Contains(bufA.String(), "val"))
	assert.True(t, strings.Contains(bufB.String(), "val"))

}

func TestTeeHandler_WithGroup(t *testing.T) {
	var bufA, bufB bytes.Buffer
	a := slog.NewTextHandler(&bufA, &slog.HandlerOptions{Level: slog.LevelDebug})
	b := slog.NewTextHandler(&bufB, &slog.HandlerOptions{Level: slog.LevelDebug})
	h := &teeHandler{a: a, b: b}

	h2 := h.WithGroup("mygroup")
	assert.NotNil(t, h2)

	th2, ok := h2.(*teeHandler)
	assert.True(t, ok)
	assert.NotNil(t, th2.a)
	assert.NotNil(t, th2.b)

	// After WithGroup, record with attrs should contain the group name in output.
	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "grouped", 0)
	rec.AddAttrs(slog.String("field", "value"))
	_ = th2.Handle(context.Background(), rec)
	assert.True(t, strings.Contains(bufA.String(), "mygroup"))
	assert.True(t, strings.Contains(bufB.String(), "mygroup"))

}

func TestTeeHandler_WithAttrs_Empty(t *testing.T) {
	var buf bytes.Buffer
	a := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	b := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	h := &teeHandler{a: a, b: b}

	// Empty attrs should work without panic.
	h2 := h.WithAttrs([]slog.Attr{})
	assert.NotNil(t, h2)

}

func TestInit(t *testing.T) {
	tmp := t.TempDir()
	store.SetDataDir(tmp)
	defer store.SetDataDir("")

	// Reset once so Init() actually runs.
	once = sync.Once{}

	err := Init()
	assert.NoError(t, err)

	// Log file should now exist.
	_, serr := os.Stat(LogFilePath())
	assert.Nil(t, serr)

	// Close logging so the test temp dir can be cleaned up on Windows.
	Shutdown()

}

// captureStderr runs fn with os.Stderr redirected to a pipe and returns
// everything written to it.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	assert.NoError(t, err)
	os.Stderr = w
	defer func() { os.Stderr = origStderr }()

	fn()

	assert.NoError(t, w.Close())
	os.Stderr = origStderr
	out, err := io.ReadAll(r)
	assert.NoError(t, err)
	assert.NoError(t, r.Close())
	return string(out)
}

func TestInit_DoesNotWriteToStderr(t *testing.T) {
	setTestDataDir(t)
	Shutdown()
	t.Cleanup(Shutdown)

	out := captureStderr(t, func() {
		assert.NoError(t, Init())
		slog.Info("file only")
	})
	assert.Empty(t, out)
}

func TestEnableConsole_WritesToStderr(t *testing.T) {
	setTestDataDir(t)
	Shutdown()
	t.Cleanup(Shutdown)

	out := captureStderr(t, func() {
		assert.NoError(t, Init())
		EnableConsole()
		slog.Info("console enabled")
		FlushConsole(time.Minute)
	})
	assert.Contains(t, out, "console enabled")
}

func TestInitMemory_KeepsLogsOutOfTheDataDir(t *testing.T) {
	setTestDataDir(t)
	Shutdown()
	t.Cleanup(Shutdown)
	assert.NoError(t, InitMemory())
	slog.Info("kept in memory", "component", "test")

	data, end, ok := MemoryLog()
	assert.True(t, ok)
	assert.Contains(t, string(data), `"msg":"kept in memory"`)
	assert.Equal(t, int64(len(data)), end)
	_, err := os.Stat(LogDir())
	assert.True(t, os.IsNotExist(err), "InitMemory created %s", LogDir())

	// A later Init leaves logs in memory.
	assert.NoError(t, Init())
	_, _, ok = MemoryLog()
	assert.True(t, ok)

	Shutdown()
	_, _, ok = MemoryLog()
	assert.False(t, ok)
}

func TestMemoryLog_KeepsTheLatestWholeLines(t *testing.T) {
	m := newMemoryLog(10)
	_, _ = m.Write([]byte("aaaa\nbbbb\n"))
	_, _ = m.Write([]byte("cccc\n"))
	data, end := m.snapshot()
	assert.Equal(t, "bbbb\ncccc\n", string(data))
	assert.Equal(t, int64(15), end)
}

func TestInit_ReportsLogDirError(t *testing.T) {
	// A data dir that is a regular file makes creating logs/ under it fail.
	dataFile := filepath.Join(t.TempDir(), "data")
	assert.NoError(t, os.WriteFile(dataFile, nil, 0o600))
	store.SetDataDir(dataFile)
	t.Cleanup(func() { store.SetDataDir("") })
	Shutdown()
	t.Cleanup(Shutdown)

	err := Init()
	assert.Error(t, err)
	// The error sticks, and nothing was set up.
	assert.Equal(t, err, Init())
	mu.Lock()
	defer mu.Unlock()
	assert.Nil(t, rotLogger)
	assert.Nil(t, stopRotate)
}

func TestInit_ReportsLogFileError(t *testing.T) {
	setTestDataDir(t)
	// A directory where the log file belongs cannot be opened for writing.
	assert.NoError(t, os.MkdirAll(LogFilePath(), 0o700))
	Shutdown()
	t.Cleanup(Shutdown)

	err := Init()
	assert.Error(t, err)
	assert.Equal(t, err, Init())
	mu.Lock()
	defer mu.Unlock()
	assert.Nil(t, rotLogger)
	assert.Nil(t, stopRotate)
}

func TestEnableConsole_WithoutInitLeavesLoggingAlone(t *testing.T) {
	Shutdown()
	t.Cleanup(Shutdown)
	before := slog.Default()

	out := captureStderr(t, func() {
		EnableConsole()
		FlushConsole(time.Minute)
	})
	assert.Empty(t, out)
	assert.Same(t, before, slog.Default())
	mu.Lock()
	defer mu.Unlock()
	assert.Nil(t, console)
}

func TestUntilMidnight(t *testing.T) {
	d := untilMidnight()
	assert.Greater(t, d, time.Duration(0))
	// A day can run 25 hours across a daylight saving change.
	assert.LessOrEqual(t, d, 25*time.Hour)
	next := time.Now().Add(d).Round(time.Second)
	assert.Equal(t, 0, next.Hour()*3600+next.Minute()*60+next.Second())
}

func TestDailyRotate_RotatesWhenTheWaitPasses(t *testing.T) {
	dir := t.TempDir()
	l := &lumberjack.Logger{Filename: filepath.Join(dir, "aviary.log")}
	t.Cleanup(func() { _ = l.Close() })
	_, err := l.Write([]byte("before midnight\n"))
	assert.NoError(t, err)

	// The first wait ends at once; the second call reports that rotation ran
	// and then waits until stop.
	// wait runs only on dailyRotate's goroutine.
	waits := make(chan struct{}, 2)
	calls := 0
	wait := func() time.Duration {
		calls++
		waits <- struct{}{}
		if calls == 1 {
			return 0
		}
		return time.Hour
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		dailyRotate(l, stop, wait)
		close(done)
	}()

	for range 2 {
		select {
		case <-waits:
		case <-time.After(10 * time.Second):
			t.Fatal("dailyRotate did not rotate")
		}
	}
	close(stop)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("dailyRotate did not stop")
	}

	entries, err := os.ReadDir(dir)
	assert.NoError(t, err)
	var backups []string
	for _, e := range entries {
		if e.Name() != "aviary.log" {
			backups = append(backups, e.Name())
		}
	}
	if assert.Len(t, backups, 1) {
		data, err := os.ReadFile(filepath.Join(dir, backups[0]))
		assert.NoError(t, err)
		assert.Equal(t, "before midnight\n", string(data))
	}
	data, err := os.ReadFile(filepath.Join(dir, "aviary.log"))
	assert.NoError(t, err)
	assert.Empty(t, data)
}
