package projects

import (
	"context"
	"sync"
	"testing"
)

// startEngine runs w in the background and returns a function that stops it
// and returns what Run returned. Calling stop more than once returns the same
// error. The engine is also stopped when the test ends, so a test that does
// not need Run's error can drop stop.
func startEngine(t *testing.T, w *Engine) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- w.Run(ctx) }()
	var once sync.Once
	var runErr error
	stop = func() error {
		once.Do(func() {
			cancel()
			runErr = <-runDone
		})
		return runErr
	}
	t.Cleanup(func() { _ = stop() })
	return stop
}

// runEngine runs w in the background until the test ends, and returns once
// the engine is ready.
func runEngine(t *testing.T, w *Engine) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	var runErr error
	go func() {
		runErr = w.Run(ctx)
		close(stopped)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	readyCtx, readyCancel := context.WithTimeout(context.Background(), runLoopWait)
	defer readyCancel()
	if err := w.checkReady(readyCtx); err != nil {
		select {
		case <-stopped:
			t.Fatalf("run stopped before it was ready: %v", runErr)
		default:
		}
		t.Fatal(err)
	}
}
