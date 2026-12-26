package projects

import (
	"context"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/testenv"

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
func newFinishingEngine(src IssueSource, statePath string, opts ...func(*Engine)) (*Engine, *finishingSessionRunner, *testenv.LogBuffer) {
	runner := newFinishingRunner()
	logs := &testenv.LogBuffer{}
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
func runFinishingEngine(t *testing.T, src IssueSource, statePath string, opts ...func(*Engine)) (*finishingSessionRunner, *testenv.LogBuffer) {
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
	w.Runner = newRunDBalancedRunner(w.Runner.(*finishingSessionRunner))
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

// namedSessionRunner is a session runner that names its agent.
type namedSessionRunner interface {
	AgentRunner
	SessionAgentRunner
	AgentName() string
}

// withOutput lets a session runner run under a UI reporter, which launches
// sessions through RunSessionWithOutput. The output is dropped.
type withOutput struct{ namedSessionRunner }

func (r withOutput) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}

// seedReusableClone makes an o/r clone named r-gh-fix-5 under root that
// issue #5 left behind: rec, with its Path set to the clone, is recorded in
// the clone registry next to statePath and #5's work state is saved as done
// in it. It returns the clone's path.
func seedReusableClone(t *testing.T, statePath, root string, rec cloneRecord) string {
	t.Helper()
	clone := makeClone(t, root, "r-gh-fix-5", "o/r")
	reg, err := loadCloneRegistry(clonesPathFor(statePath))
	if err != nil {
		t.Fatal(err)
	}
	rec.Path = clone
	if err := reg.record(rec); err != nil {
		t.Fatal(err)
	}
	if err := saveWorkState(statePath, map[int]workState{5: {Status: "done", CheckoutDirectory: clone}}); err != nil {
		t.Fatal(err)
	}
	return clone
}

// originGit is a checkpointGit for an o/r clone with only a main branch. It
// runs before, when set, ahead of every git call, and fails the call with the
// error before returns.
func originGit(before func(ctx context.Context, dir string) error) checkpointGit {
	return func(ctx context.Context, dir string, args ...string) (string, error) {
		if before != nil {
			if err := before(ctx, dir); err != nil {
				return "", err
			}
		}
		switch strings.Join(args, " ") {
		case "config --local --get remote.origin.url":
			return "https://github.com/o/r.git", nil
		case "for-each-ref --format=%(refname:short) refs/heads/":
			return "main", nil
		}
		return "", nil
	}
}

// newReusedCloneEngine is an engine for o/r that runs #7 with runner, may
// reuse clones under root, and prepares them with git.
func newReusedCloneEngine(statePath, root string, runner AgentRunner, git checkpointGit) *Engine {
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Target: "o/r"}}}}, Runner: runner,
		checkpointGit: git,
	}
	w.SetTempDirs([]string{root})
	return w
}
