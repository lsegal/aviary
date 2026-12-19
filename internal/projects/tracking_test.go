package projects

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// trackingIssue is issue #7 as a tracking issue with sub-issues #20 and #21 in
// the given states.
func trackingIssue(state20, state21 string) []Issue {
	issue := Issue{Number: 7, Repository: "o/r", State: "open", SubIssues: []IssueDependency{
		{Number: 20, State: state20, Repository: "o/r"},
		{Number: 21, State: state21, Repository: "o/r"},
	}}
	issue.HasSubIssues = state20 == "open" || state21 == "open"
	return []Issue{issue}
}

// trackingSource is a pausing source whose issues can be read back one at a
// time, as the run's end reads its issue's sub-issues.
type trackingSource struct {
	*fakePausingSource
	hydrated func(*Issue)
}

func (s *trackingSource) HydrateIssue(_ context.Context, _ string, issue *Issue) error {
	if s.hydrated != nil {
		s.hydrated(issue)
	}
	return nil
}

func (s *trackingSource) setBatch(issues []Issue) {
	s.fakeSource.mu.Lock()
	defer s.fakeSource.mu.Unlock()
	s.batches = [][]Issue{issues}
}

func newTrackingSource(issues []Issue) *trackingSource {
	src := pausingSource(issues)
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	return &trackingSource{fakePausingSource: src}
}

func TestEnginePausesATrackingIssueUntilItsSubIssuesCloseThenWakesIt(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := newTrackingSource(trackingIssue("open", "closed"))
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	paused := waitForPaused(t, statePath, 7, core.PausedBlocked)
	if !slices.Equal(paused.WaitingOn, []string{"#20"}) {
		t.Fatalf("paused record = %+v, want it waiting on #20", paused)
	}
	select {
	case extra := <-runner.sessions:
		t.Fatalf("a tracking issue with an open sub-issue took a slot: %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
	waitForLog(t, logs, "issue #7 not picked up: waits on sub-issues #20; paused until it closes")

	src.setBatch(trackingIssue("closed", "closed"))
	waitForSession(t, runner.sessions)
	waitForLog(t, logs, "issue #7 unpaused: its blockers are closed; dispatching it")
}

func TestEngineRestartsACompletedTrackingIssueWhoseSubIssuesAllClosed(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := newTrackingSource([]Issue{{Number: 7, Repository: "o/r", State: "open"}})
	// The completion check cannot be read, so the run is booked complete
	// with its issue still open, as a split run once was.
	src.errs = map[int]bool{7: true}
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	first := waitForSession(t, runner.sessions)
	waitForWorkStatus(t, statePath, 7, "completed")
	select {
	case extra := <-runner.sessions:
		t.Fatalf("completed work was dispatched again before its sub-issues closed: %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
	src.mu.Lock()
	src.errs = nil
	src.mu.Unlock()
	src.setBatch(trackingIssue("closed", "closed"))

	session := waitForSession(t, runner.sessions)
	if !session.Resume || session.ID != first.ID {
		t.Fatalf("session = %+v, want the completed run's session %q resumed", session, first.ID)
	}
	if !strings.Contains(session.Update, "Every sub-issue of tracking issue #7 is now closed (#20, #21)") {
		t.Fatalf("session update = %q, want the tracking-closure prompt", session.Update)
	}
	waitForLog(t, logs, "issue #7 restarting completed work: it is a tracking issue whose sub-issues #20, #21 are all closed")
}

// A sub-issue reopened after its tracking issue was booked complete puts the
// tracking issue back to waiting on it instead of leaving it suppressed.
func TestEnginePausesACompletedTrackingIssueWithAReopenedSubIssue(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := saveWorkState(statePath, map[int]workState{7: {Status: "completed", SessionID: "split", Agent: "claude"}}); err != nil {
		t.Fatal(err)
	}
	src := newTrackingSource(trackingIssue("closed", "open"))
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4)}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: &syncBuffer{}, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	paused := waitForPaused(t, statePath, 7, core.PausedBlocked)
	if !slices.Equal(paused.WaitingOn, []string{"#21"}) {
		t.Fatalf("paused record = %+v, want it waiting on #21", paused)
	}
	select {
	case extra := <-runner.sessions:
		t.Fatalf("a tracking issue with a reopened sub-issue was dispatched: %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
}

// A run that splits its issue into sub-issues ends with the issue open; it
// waits on the new sub-issues rather than being kept alive.
func TestEngineRunThatSplitsItsIssuePausesItOnTheSubIssues(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := newTrackingSource([]Issue{{Number: 7, Repository: "o/r", State: "open"}})
	src.hydrated = func(issue *Issue) {
		split := trackingIssue("open", "open")[0]
		issue.HasSubIssues, issue.SubIssues = split.HasSubIssues, split.SubIssues
	}
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	waitForSession(t, runner.sessions)
	paused := waitForPaused(t, statePath, 7, core.PausedBlocked)
	if !slices.Equal(paused.WaitingOn, []string{"#20", "#21"}) {
		t.Fatalf("paused record = %+v, want it waiting on #20 and #21", paused)
	}
	waitForLog(t, logs, "issue #7 run ended with the issue open as a tracking issue; it waits on sub-issues #20, #21")
	if got := pausedJobReason(paused); got != "waits on #20, #21" {
		t.Fatalf("paused job reason = %q", got)
	}
}

// A tracking issue's run that stalled waiting on its sub-issues waits on them,
// not on the owner, so their closing wakes it.
func TestEngineMovesAStalledTrackingIssueToWaitOnItsSubIssues(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	stalled := &core.PausedWork{Kind: core.PausedManual, Reason: core.StalledPauseReason}
	if err := saveWorkState(statePath, map[int]workState{7: {Status: "paused", SessionID: "split", Agent: "claude", Paused: stalled}}); err != nil {
		t.Fatal(err)
	}
	src := newTrackingSource(trackingIssue("open", "closed"))
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4)}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: &syncBuffer{}, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	paused := waitForPaused(t, statePath, 7, core.PausedBlocked)
	if !slices.Equal(paused.WaitingOn, []string{"#20"}) {
		t.Fatalf("paused record = %+v, want it waiting on #20", paused)
	}
	src.setBatch(trackingIssue("closed", "closed"))
	session := waitForSession(t, runner.sessions)
	if !session.Resume || !strings.Contains(session.Update, "Every sub-issue of tracking issue #7 is now closed") {
		t.Fatalf("session = %+v, want the stalled session resumed to close the tracking issue", session)
	}
}
