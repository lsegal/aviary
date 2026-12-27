package process

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type blockingWriter struct {
	release chan struct{}
	mu      sync.Mutex
	got     strings.Builder
	err     error
}

func (w *blockingWriter) Write(p []byte) (int, error) {
	<-w.release
	w.mu.Lock()
	defer w.mu.Unlock()
	w.got.Write(p)
	return len(p), w.err
}

func TestOutputDrainWritesReturnWhileConsumerIsBlocked(t *testing.T) {
	out := &blockingWriter{release: make(chan struct{})}
	drain := NewOutputDrain(out)
	finished := make(chan struct{})
	go func() {
		for _, line := range []string{"one\n", "two\n", "three\n"} {
			if _, err := drain.Write([]byte(line)); err != nil {
				t.Errorf("Write() error = %v", err)
			}
		}
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("Write blocked on the stalled consumer")
	}
	close(out.release)
	if err := drain.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := out.got.String(); got != "one\ntwo\nthree\n" {
		t.Fatalf("delivered %q, want every write in order", got)
	}
	if _, err := drain.Write([]byte("late")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Write after Close error = %v, want io.ErrClosedPipe", err)
	}
}

func TestOutputDrainCloseReportsConsumerError(t *testing.T) {
	failure := errors.New("disk full")
	out := &blockingWriter{release: make(chan struct{}), err: failure}
	close(out.release)
	drain := NewOutputDrain(out)
	_, _ = drain.Write([]byte("x"))
	if err := drain.Close(); !errors.Is(err, failure) {
		t.Fatalf("Close() error = %v, want %v", err, failure)
	}
}

// parkSignalLocker is the drain's sync.Cond locker in tests that need to know
// when the drain goroutine has parked. sync.Cond.Wait is the only caller of
// the Cond's Unlock (run and Write unlock the mutex directly), so every
// Unlock here means the goroutine is now waiting for more output.
type parkSignalLocker struct {
	mu     *sync.Mutex
	parked chan struct{}
}

func (l *parkSignalLocker) Lock() { l.mu.Lock() }

func (l *parkSignalLocker) Unlock() {
	l.parked <- struct{}{}
	l.mu.Unlock()
}

// chunkWriter reports every chunk it receives on a channel.
type chunkWriter struct {
	chunks chan string
}

func (w *chunkWriter) Write(p []byte) (int, error) {
	w.chunks <- string(p)
	return len(p), nil
}

func TestOutputDrainParksBetweenBatchesAndResumesOnWrite(t *testing.T) {
	out := &chunkWriter{chunks: make(chan string, 1)}
	drain := &OutputDrain{out: out, done: make(chan struct{})}
	parked := make(chan struct{}, 1)
	drain.ready = sync.NewCond(&parkSignalLocker{mu: &drain.mu, parked: parked})
	go drain.run()

	waitFor := func(what string, ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for the drain to %s", what)
		}
	}
	receive := func(want string) {
		t.Helper()
		select {
		case got := <-out.chunks:
			if got != want {
				t.Fatalf("delivered %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %q to be delivered", want)
		}
	}

	waitFor("park before any output", parked)
	for _, line := range []string{"first\n", "second\n"} {
		if _, err := drain.Write([]byte(line)); err != nil {
			t.Fatalf("Write(%q) error = %v", line, err)
		}
		receive(line)
		waitFor("park again after delivering "+line, parked)
	}
	if n, err := drain.Write(nil); n != 0 || err != nil {
		t.Fatalf("Write(nil) = %d, %v; want 0, nil", n, err)
	}
	if err := drain.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	select {
	case got := <-out.chunks:
		t.Fatalf("delivered unexpected chunk %q after Close", got)
	default:
	}
}
