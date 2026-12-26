package projects

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/testenv"

	"github.com/lsegal/aviary/internal/projects/core"
)

// eventually polls done until it reports true or runLoopWait passes, and
// reports whether it did. The wait helpers below build on it so each can
// fail with its own description of what it last saw.
func eventually(done func() bool) bool {
	deadline := time.Now().Add(runLoopWait)
	for !done() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
	return true
}

// waitFor waits for done to report true, failing the test with what when it
// never does.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	if !eventually(done) {
		t.Fatalf("timed out waiting for %s", what)
	}
}

// waitForLog waits for logs to contain want.
func waitForLog(t *testing.T, logs *testenv.LogBuffer, want string) {
	t.Helper()
	if !eventually(func() bool { return strings.Contains(logs.String(), want) }) {
		t.Fatalf("log never said %q:\n%s", want, logs)
	}
}

// waitForWorkState waits for the work state persisted at statePath to
// satisfy ok, described by what, and returns that state.
func waitForWorkState(t *testing.T, statePath, what string, ok func(map[int]workState) bool) map[int]workState {
	t.Helper()
	var state map[int]workState
	var err error
	if !eventually(func() bool {
		state, err = loadWorkState(statePath)
		return err == nil && ok(state)
	}) {
		t.Fatalf("work state never showed %s, state=%v err=%v", what, state, err)
	}
	return state
}

// waitForWorkStatus waits for issue number to be persisted with status.
func waitForWorkStatus(t *testing.T, statePath string, number int, status string) {
	t.Helper()
	waitForWorkState(t, statePath, fmt.Sprintf("issue #%d %s", number, status), func(state map[int]workState) bool {
		return state[number].Status == status
	})
}

// waitForPaused waits for issue number to be persisted as paused with kind,
// and returns its paused record.
func waitForPaused(t *testing.T, statePath string, number int, kind string) core.PausedWork {
	t.Helper()
	state := waitForWorkState(t, statePath, fmt.Sprintf("issue #%d paused as %s", number, kind), func(state map[int]workState) bool {
		record := state[number]
		return record.Status == "paused" && record.Paused != nil && record.Paused.Kind == kind
	})
	return *state[number].Paused
}

// waitForJob waits for the engine to publish a job number that ok accepts,
// and returns it. Projects watching several targets can match the target in
// ok.
func waitForJob(t *testing.T, w *Engine, number int, ok func(JobSnapshot) bool) JobSnapshot {
	t.Helper()
	var job JobSnapshot
	if !eventually(func() bool {
		snapshot := w.published.Load()
		if snapshot == nil {
			return false
		}
		for _, candidate := range snapshot.Jobs {
			if candidate.Number == number && ok(candidate) {
				job = candidate
				return true
			}
		}
		return false
	}) {
		last, found := scheduledJob(w, number)
		t.Fatalf("job #%d never reached the expected state: %+v (found %v)", number, last, found)
	}
	return job
}

// scheduledJob returns the published job number, if there is one.
func scheduledJob(w *Engine, number int) (JobSnapshot, bool) {
	snapshot := w.published.Load()
	if snapshot == nil {
		return JobSnapshot{}, false
	}
	for _, job := range snapshot.Jobs {
		if job.Number == number {
			return job, true
		}
	}
	return JobSnapshot{}, false
}

// waitForReceive waits for a value from ch, or for ch to close, failing the
// test with what when neither happens, and returns what it received.
func waitForReceive[T any](t *testing.T, what string, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(runLoopWait):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

// waitForSession drains the next session the runner was launched with, so a
// test can tell the run it dispatched from the one it was resumed with.
func waitForSession(t *testing.T, sessions <-chan AgentSession) AgentSession {
	t.Helper()
	return waitForReceive(t, "the agent to be launched", sessions)
}
