package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// stalledConsole is a terminal that stops reading until released.
type stalledConsole struct {
	writing chan struct{}
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	buf     bytes.Buffer
}

func newStalledConsole() *stalledConsole {
	return &stalledConsole{writing: make(chan struct{}), release: make(chan struct{})}
}

func (s *stalledConsole) Write(p []byte) (int, error) {
	s.once.Do(func() { close(s.writing) })
	<-s.release
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

// Issue #2551: a terminal that stopped reading froze every request that
// logged. Were Write to wait for the console, this would never finish.
func TestConsoleWriter_StalledConsoleNeverBlocksLogging(t *testing.T) {
	console := newStalledConsole()
	c := newConsoleWriter(console, 2)
	defer c.close()
	var file bytes.Buffer
	log := slog.New(&teeHandler{a: NewOrderedTextHandler(c, slog.LevelDebug), b: NewOrderedJSONHandler(&file, slog.LevelDebug)})

	log.Info("line 0")
	<-console.writing
	for range 9 {
		log.Info("later line")
	}
	assert.Equal(t, 10, strings.Count(file.String(), "\n"), "the log file has every line")

	// One line is being written and two are queued; the rest are dropped.
	close(console.release)
	c.flush(time.Minute)
	console.mu.Lock()
	defer console.mu.Unlock()
	assert.Equal(t, 2, strings.Count(console.buf.String(), "later line"))
	assert.Contains(t, console.buf.String(), "(7 log lines not shown")
}

func TestConsoleWriter_FlushGivesUpOnAStalledConsole(t *testing.T) {
	console := newStalledConsole()
	c := newConsoleWriter(console, 1)
	defer c.close()
	defer close(console.release)
	_, _ = c.Write([]byte("stuck\n"))
	<-console.writing
	c.flush(time.Millisecond) // the request queues but is never reached
	c.flush(time.Millisecond) // the queue is full
}
