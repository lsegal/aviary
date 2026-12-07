package logging

import (
	"bytes"
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

// consoleQueueLines is how many log lines wait for a console that is not
// keeping up before further ones are dropped from it.
const consoleQueueLines = 4096

// consoleWriter writes log lines to the console from its own goroutine.
// Terminals stop reading: one that is paused, scrolled back, or starved of
// CPU leaves a write to it blocked for minutes, and a log call that waited
// for it would hold up every request that logs and every lock held around a
// log call (issue #2551). Write therefore never blocks. Lines past the queue
// are dropped from the console only, and counted there once it reads again;
// the log file has them all.
type consoleWriter struct {
	w       io.Writer
	queue   chan consoleItem
	stop    chan struct{}
	dropped atomic.Int64
}

// consoleItem is a line to write, or with flushed set, a request to close it
// once every earlier line is written.
type consoleItem struct {
	line    []byte
	flushed chan struct{}
}

func newConsoleWriter(w io.Writer, queue int) *consoleWriter {
	c := &consoleWriter{w: w, queue: make(chan consoleItem, queue), stop: make(chan struct{})}
	go c.run()
	return c
}

func (c *consoleWriter) Write(p []byte) (int, error) {
	select {
	case c.queue <- consoleItem{line: bytes.Clone(p)}:
	default:
		c.dropped.Add(1)
	}
	return len(p), nil
}

func (c *consoleWriter) run() {
	for {
		select {
		case <-c.stop:
			return
		case item := <-c.queue:
			if item.flushed != nil {
				c.noteDropped()
				close(item.flushed)
				continue
			}
			_, _ = c.w.Write(item.line)
			if len(c.queue) == 0 {
				c.noteDropped()
			}
		}
	}
}

func (c *consoleWriter) noteDropped() {
	if n := c.dropped.Swap(0); n > 0 {
		_, _ = fmt.Fprintf(c.w, "(%d log lines not shown: the console was not keeping up; see the log file)\n", n)
	}
}

// flush waits until every line written so far is on the console, or for
// timeout when the console is not reading.
func (c *consoleWriter) flush(timeout time.Duration) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	flushed := make(chan struct{})
	select {
	case c.queue <- consoleItem{flushed: flushed}:
	case <-timer.C:
		return
	}
	select {
	case <-flushed:
	case <-timer.C:
	}
}

// close stops the goroutine once its current write returns. Later writes
// are dropped.
func (c *consoleWriter) close() { close(c.stop) }
