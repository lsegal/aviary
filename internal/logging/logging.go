// Package logging provides structured logging utilities for Aviary.
package logging

import (
	"bytes"
	"context"
	"io"
	stdlog "log"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/lsegal/aviary/internal/store"
)

var (
	once       sync.Once
	initErr    error
	rotLogger  *lumberjack.Logger
	memory     *memoryLog
	console    *consoleWriter
	mu         sync.Mutex
	stopRotate chan struct{}
)

// LogDir returns Aviary's log directory.
func LogDir() string {
	return filepath.Join(store.DataDir(), "logs")
}

// LogFilePath returns the primary structured log file.
func LogFilePath() string {
	return filepath.Join(LogDir(), "aviary.log")
}

// Init configures global slog + stdlib log output to write to Aviary's log
// file. Console logging is disabled by default and can be enabled explicitly
// for long-running server processes.
func Init() error {
	once.Do(func() {
		if err := os.MkdirAll(LogDir(), 0o700); err != nil {
			initErr = err
			return
		}

		// Ensure the file exists immediately (lumberjack creates it lazily).
		f, err := os.OpenFile(LogFilePath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			initErr = err
			return
		}
		_ = f.Close()

		rotLogger = &lumberjack.Logger{
			Filename: LogFilePath(),
			MaxSize:  50, // megabytes
			Compress: true,
		}

		stop := make(chan struct{})
		stopRotate = stop
		go dailyRotate(rotLogger, stop, untilMidnight)

		configureLocked(false)
	})

	return initErr
}

// memoryLogBytes is how much of the latest log output InitMemory keeps.
const memoryLogBytes = 4 << 20

// InitMemory configures global slog + stdlib log output like Init, but keeps
// the latest output in memory instead of a file, for processes such as
// `aviary watch` whose data directory is removed when they exit: no log
// file holds that directory open. Whichever of Init and InitMemory runs
// first wins.
func InitMemory() error {
	once.Do(func() {
		mu.Lock()
		defer mu.Unlock()
		memory = newMemoryLog(memoryLogBytes)
		configureLocked(false)
	})
	return initErr
}

// MemoryLog returns the output InitMemory has kept and the total number of
// bytes ever written, so data covers the bytes [end-len(data), end). ok is
// false when logs go to the log file instead.
func MemoryLog() (data []byte, end int64, ok bool) {
	mu.Lock()
	m := memory
	mu.Unlock()
	if m == nil {
		return nil, 0, false
	}
	data, end = m.snapshot()
	return data, end, true
}

// memoryLog keeps the latest max bytes written to it, trimmed to whole
// lines.
type memoryLog struct {
	mu    sync.Mutex
	buf   []byte
	total int64
	max   int
}

func newMemoryLog(maxBytes int) *memoryLog {
	return &memoryLog{max: maxBytes}
}

func (m *memoryLog) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, p...)
	m.total += int64(len(p))
	if over := len(m.buf) - m.max; over > 0 {
		// Cut after the newline ending the line that byte over-1 is in.
		cut := over
		if i := bytes.IndexByte(m.buf[over-1:], '\n'); i >= 0 {
			cut = over + i
		}
		m.buf = append([]byte(nil), m.buf[cut:]...)
	}
	return len(p), nil
}

func (m *memoryLog) snapshot() ([]byte, int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return bytes.Clone(m.buf), m.total
}

// untilMidnight returns how long it is from now until the next local
// midnight.
func untilMidnight() time.Duration {
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	return time.Until(next)
}

// dailyRotate rotates l each time wait's duration passes, which is midnight
// each day with untilMidnight, until stop is closed.
func dailyRotate(l *lumberjack.Logger, stop <-chan struct{}, wait func() time.Duration) {
	for {
		timer := time.NewTimer(wait())
		select {
		case <-stop:
			timer.Stop()
			return
		case <-timer.C:
			_ = l.Rotate()
		}
	}
}

// EnableConsole mirrors slog + stdlib logs to stderr in addition to the log
// file. This is intended for the foreground server command, not short-lived
// CLI commands. Logging never waits for the console, so call FlushConsole
// before the process exits.
func EnableConsole() {
	mu.Lock()
	defer mu.Unlock()
	configureLocked(true)
}

// FlushConsole waits until every line logged so far is on the console, for
// at most timeout. It does nothing without EnableConsole.
func FlushConsole(timeout time.Duration) {
	mu.Lock()
	c := console
	mu.Unlock()
	if c != nil {
		c.flush(timeout)
	}
}

// Shutdown closes any open log file and resets logging state. This is intended
// for use in tests so temporary log files can be removed.
func Shutdown() {
	mu.Lock()
	defer mu.Unlock()

	if stopRotate != nil {
		close(stopRotate)
		stopRotate = nil
	}

	if rotLogger != nil {
		_ = rotLogger.Close()
		rotLogger = nil
	}
	memory = nil
	closeConsoleLocked()

	stdlog.SetOutput(os.Stderr)
	stderrHandler := NewOrderedTextHandler(os.Stderr, slog.LevelDebug)
	slog.SetDefault(slog.New(stderrHandler))

	once = sync.Once{}
	initErr = nil
}

// closeConsoleLocked stops the console writer. mu must be held.
func closeConsoleLocked() {
	if console != nil {
		console.close()
		console = nil
	}
}

func configureLocked(withConsole bool) {
	var sink io.Writer
	switch {
	case rotLogger != nil:
		sink = rotLogger
	case memory != nil:
		sink = memory
	default:
		return
	}

	fileHandler := NewOrderedJSONHandler(sink, slog.LevelDebug)
	handler := slog.Handler(fileHandler)
	output := sink
	closeConsoleLocked()
	if withConsole {
		console = newConsoleWriter(os.Stderr, consoleQueueLines)
		stderrHandler := NewOrderedTextHandler(console, slog.LevelDebug)
		handler = &teeHandler{a: stderrHandler, b: fileHandler}
		output = io.MultiWriter(console, sink)
	}

	slog.SetDefault(slog.New(handler))
	stdlog.SetFlags(stdlog.LstdFlags | stdlog.Lmicroseconds)
	stdlog.SetOutput(output)
}

type teeHandler struct {
	a slog.Handler
	b slog.Handler
}

func (t *teeHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return t.a.Enabled(ctx, level) || t.b.Enabled(ctx, level)
}

func (t *teeHandler) Handle(ctx context.Context, rec slog.Record) error {
	_ = t.a.Handle(ctx, rec)
	_ = t.b.Handle(ctx, rec)
	return nil
}

func (t *teeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &teeHandler{a: t.a.WithAttrs(attrs), b: t.b.WithAttrs(attrs)}
}

func (t *teeHandler) WithGroup(name string) slog.Handler {
	return &teeHandler{a: t.a.WithGroup(name), b: t.b.WithGroup(name)}
}
