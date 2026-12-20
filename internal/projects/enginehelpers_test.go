package projects

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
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

// newFinishingRunner returns the runner most engine tests share: it reports
// the claude agent and finishes its first session.
func newFinishingRunner() *finishingSessionRunner {
	return &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
}

// newFinishingEngine builds the engine fixture most engine tests share: one
// slot polling src every 5ms with a newFinishingRunner, logging to the
// returned buffer and checking closure every millisecond. Each option adjusts
// the engine before it is returned.
func newFinishingEngine(src IssueSource, statePath string, opts ...func(*Engine)) (*Engine, *finishingSessionRunner, *syncBuffer) {
	runner := newFinishingRunner()
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	for _, opt := range opts {
		opt(w)
	}
	return w, runner, logs
}

// runFinishingEngine builds a newFinishingEngine and runs it until the test
// ends.
func runFinishingEngine(t *testing.T, src IssueSource, statePath string, opts ...func(*Engine)) (*finishingSessionRunner, *syncBuffer) {
	t.Helper()
	w, runner, logs := newFinishingEngine(src, statePath, opts...)
	runEngine(t, w)
	return runner, logs
}

// withInterval sets the engine's poll interval.
func withInterval(d time.Duration) func(*Engine) {
	return func(w *Engine) { w.Interval = d }
}

// withClosureInterval sets how often the engine checks active work for
// closure.
func withClosureInterval(d time.Duration) func(*Engine) {
	return func(w *Engine) { w.closureInterval = d }
}

// withPausedInterval sets how often the engine checks paused work.
func withPausedInterval(d time.Duration) func(*Engine) {
	return func(w *Engine) { w.pausedInterval = d }
}

// withManual makes the engine's o/r repository a manual project.
func withManual(w *Engine) {
	w.Manual = core.NewManualTargets([]string{"o/r"})
}

// withBalancedRunner wraps the engine's finishing runner in a
// runDBalancedRunner.
func withBalancedRunner(w *Engine) {
	w.Runner = runDBalancedRunner{w.Runner.(*finishingSessionRunner)}
}

// assertPausedNoSlot waits for issue to be paused on its blocker waitingOn,
// then fails with took if a session starts within 50ms, since paused work
// must not take a slot.
func assertPausedNoSlot(t *testing.T, sessions <-chan AgentSession, statePath string, issue int, waitingOn, took string) {
	t.Helper()
	assertPausedOn(t, sessions, statePath, issue, []string{waitingOn}, took)
}

// assertPausedOn is assertPausedNoSlot for an issue paused on every blocker
// in waitingOn, and returns the paused record.
func assertPausedOn(t *testing.T, sessions <-chan AgentSession, statePath string, issue int, waitingOn []string, took string) core.PausedWork {
	t.Helper()
	paused := waitForPaused(t, statePath, issue, core.PausedBlocked)
	if !slices.Equal(paused.WaitingOn, waitingOn) {
		t.Fatalf("paused record = %+v, want it waiting on %v", paused, waitingOn)
	}
	select {
	case extra := <-sessions:
		t.Fatalf("%s: %+v", took, extra)
	case <-time.After(50 * time.Millisecond):
	}
	return paused
}
