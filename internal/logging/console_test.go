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

func TestConsoleWriter_FlushGivesUpOnAStalledConsole(_ *testing.T) {
	console := newStalledConsole()
	c := newConsoleWriter(console, 1)
	defer c.close()
	defer close(console.release)
	_, _ = c.Write([]byte("stuck\n"))
	<-console.writing
	c.flush(time.Millisecond) // the request queues but is never reached
	c.flush(time.Millisecond) // the queue is full
}

// signalingConsole is a terminal that stops reading until released, then
// reports every write it completes.
type signalingConsole struct {
	release chan struct{}
	started chan struct{}
	once    sync.Once
	wrote   chan string
}

func (s *signalingConsole) Write(p []byte) (int, error) {
	s.once.Do(func() { close(s.started) })
	<-s.release
	s.wrote <- string(p)
	return len(p), nil
}

// Once the console reads again, the drop notice follows the last queued line
// as soon as the queue runs dry, without waiting for a flush, and appears once.
func TestConsoleWriter_NotesDroppedLinesWhenQueueDrains(t *testing.T) {
	console := &signalingConsole{release: make(chan struct{}), started: make(chan struct{}), wrote: make(chan string, 16)}
	c := newConsoleWriter(console, 2)
	defer c.close()

	_, _ = c.Write([]byte("a\n"))
	<-console.started
	for _, line := range []string{"b\n", "c\n", "d\n", "e\n"} {
		_, _ = c.Write([]byte(line))
	}
	assert.Equal(t, int64(2), c.dropped.Load(), "d and e do not fit the queue")

	close(console.release)
	for _, want := range []string{"a\n", "b\n", "c\n"} {
		assert.Equal(t, want, <-console.wrote)
	}
	assert.Equal(t, "(2 log lines not shown: the console was not keeping up; see the log file)\n", <-console.wrote)
	assert.Zero(t, c.dropped.Load())

	_, _ = c.Write([]byte("f\n"))
	assert.Equal(t, "f\n", <-console.wrote)
	c.flush(time.Minute)
	assert.Empty(t, console.wrote, "nothing was dropped since the notice")
}
