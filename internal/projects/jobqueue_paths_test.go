package projects

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/store"
)

// sessionQueueRunner is a queueRunner that runs agents in sessions, handing
// each session it is given to sessions and reporting report back to the
// engine as the run starts.
type sessionQueueRunner struct {
	*queueRunner
	agent    string
	report   AgentSession
	sessions chan AgentSession
}

func (r *sessionQueueRunner) AgentName() string { return r.agent }

func (r *sessionQueueRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), output io.Writer) error {
	r.sessions <- session
	update(r.report)
	return r.RunWithOutput(ctx, issue, output)
}

// breakQueueFile puts a non-empty directory where the engine saves its job
// queue under dir, so saving or removing the queue fails.
func breakQueueFile(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "queue.json")
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// waitForLog waits for the engine's log to contain want.
func waitForLog(t *testing.T, out *syncBuffer, want string) {
	t.Helper()
	if !eventually(func() bool { return strings.Contains(out.String(), want) }) {
		t.Fatalf("log never contained %q:\n%s", want, out.String())
	}
}

// A queued job whose agent takes an assigned session is given a fresh session
// ID and the output already waiting for it, and its card follows the session,
// checkout, model switch and GitHub calls the agent reports.
func TestQueuedJobRunsInAnAssignedSession(t *testing.T) {
	dir := t.TempDir()
	runner := &sessionQueueRunner{
		queueRunner: newQueueRunner(),
		agent:       "fake-agent",
		report: AgentSession{
			ID: "reported-session", Agent: "other-agent", CheckoutDirectory: "/tmp/clone",
			GHCalls: 3, GHFallbacks: 1, QuotaSwitch: "switched fake-agent → other-agent (quota)",
		},
		sessions: make(chan AgentSession, 1),
	}
	w := newQueueEngine(runner, dir, 1, &fakeSource{batches: [][]Issue{{}}})
	if err := w.jobInbox().add("o/r#5", InboxMessage{Source: "workflow bot/triage", Text: "triage found a duplicate", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	startQueueEngineOn(t, w)
	queueJob(t, w, SkillDiscuss, 5)

	var session AgentSession
	select {
	case session = <-runner.sessions:
	case <-time.After(runLoopWait):
		t.Fatal("the queued job never started a session")
	}
	if session.Agent != "fake-agent" || len(session.ID) != 36 {
		t.Fatalf("session = %+v, want fake-agent with a generated ID", session)
	}
	if !strings.Contains(session.Update, queuedInboxIntro(queuedJob{Skill: SkillDiscuss, Number: 5})) || !strings.Contains(session.Update, "triage found a duplicate") {
		t.Fatalf("session update = %q, want the waiting output", session.Update)
	}
	if pending := w.jobInbox().pending("o/r#5"); pending != 0 {
		t.Fatalf("%d message(s) still wait after the run took them", pending)
	}
	waitStarted(t, runner.queueRunner)
	waitForJob(t, w, 5, func(j JobSnapshot) bool {
		return j.SessionID == "reported-session" && j.Agent == "other-agent" && j.CheckoutDirectory == "/tmp/clone" &&
			j.GHCalls == 3 && j.GHFallbacks == 1
	})
	runner.finish <- nil
	waitForJob(t, w, 5, func(j JobSnapshot) bool { return j.Status == "complete" })
}

// Stopping a discuss job still waiting for a slot takes it off the board and
// out of the queue without running it.
func TestStoppingAWaitingDiscussTakesItOffTheBoard(t *testing.T) {
	runner := newQueueRunner()
	w, _ := startQueueEngine(t, runner, t.TempDir(), 1)
	queueJob(t, w, SkillDiscuss, 4, 9)
	running := waitStarted(t, runner).Number
	waiting := 4 + 9 - running
	waitForJob(t, w, waiting, func(j JobSnapshot) bool { return j.Status == "queued" })
	if err := queueAction(t, w, "stop", waiting); err != nil {
		t.Fatal(err)
	}
	if !eventually(func() bool { _, found := scheduledJob(w, waiting); return !found }) {
		t.Fatalf("stopped waiting discuss #%d is still on the board", waiting)
	}
	for _, item := range w.jobQueue().list() {
		if item.Number == waiting {
			t.Fatalf("stopped waiting discuss is still queued: %+v", item)
		}
	}
	runner.finish <- nil
	waitForJob(t, w, running, func(j JobSnapshot) bool { return j.Status == "complete" })
	select {
	case issue := <-runner.started:
		t.Fatalf("stopped #%d ran", issue.Number)
	case <-time.After(100 * time.Millisecond):
	}
}

// QueueJobs gives up with its context's error when the Run loop takes too
// long to take the request or to answer it.
func TestQueueJobsGivesUpWhenItsContextEnds(t *testing.T) {
	request := QueueRequest{Target: "o/r", Skill: SkillDiscuss, Numbers: []int{1}}
	t.Run("before the Run loop takes the request", func(t *testing.T) {
		w := &Engine{Repo: "o/r"}
		close(w.readyChan())
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		if _, err := w.QueueJobs(ctx, request); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want the deadline", err)
		}
	})
	t.Run("before the Run loop answers", func(t *testing.T) {
		w := &Engine{Repo: "o/r"}
		close(w.readyChan())
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-w.queueRequestsChan()
			cancel()
		}()
		if _, err := w.QueueJobs(ctx, request); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want the cancellation", err)
		}
	})
}

// A paused job saved with no queued time comes back paused after a restart,
// and Retry resumes it as the discuss job it was.
func TestRestoredPausedDiscussResumes(t *testing.T) {
	dir := t.TempDir()
	saved := []queuedJob{{Skill: SkillDiscuss, Target: "o/r", Repository: "o/r", Number: 6, Title: "Help", Paused: true}}
	if err := store.WriteJSON(filepath.Join(dir, "queue.json"), saved); err != nil {
		t.Fatal(err)
	}
	runner := newQueueRunner()
	w, _ := startQueueEngine(t, runner, dir, 1)
	job := waitForJob(t, w, 6, func(j JobSnapshot) bool { return j.Status == "paused" })
	if job.Kind != core.JobKindDiscuss || job.Title != "Help" || job.Started.IsZero() {
		t.Fatalf("restored job = %+v", job)
	}
	select {
	case issue := <-runner.started:
		t.Fatalf("paused #%d ran after the restart", issue.Number)
	case <-time.After(100 * time.Millisecond):
	}
	if err := queueAction(t, w, "retry", 6); err != nil {
		t.Fatal(err)
	}
	if issue := waitStarted(t, runner); issue.Number != 6 || issue.Skill != SkillDiscuss {
		t.Fatalf("resumed run = #%d (%s), want discuss #6", issue.Number, issue.Skill)
	}
	if items := w.jobQueue().list(); len(items) != 1 || items[0].Paused {
		t.Fatalf("queue after resuming = %+v", items)
	}
	runner.finish <- nil
	waitForJob(t, w, 6, func(j JobSnapshot) bool { return j.Status == "complete" })
}

// Queueing reports a job queue it cannot save, and queues nothing.
func TestQueueJobsReportsAnUnsavableQueue(t *testing.T) {
	dir := t.TempDir()
	breakQueueFile(t, dir)
	runner := newQueueRunner()
	w, _ := startQueueEngine(t, runner, dir, 1)
	ctx, cancel := context.WithTimeout(context.Background(), runLoopWait)
	defer cancel()
	_, err := w.QueueJobs(ctx, QueueRequest{Target: "o/r", Skill: SkillSafeMerge, Numbers: []int{1}})
	if err == nil || !strings.Contains(err.Error(), "saving the job queue") {
		t.Fatalf("err = %v, want the queue save failure", err)
	}
	if _, found := scheduledJob(w, 1); found {
		t.Fatal("an unsaved merge is on the board")
	}
}

// Dashboard actions that cannot save the job queue report it and leave the
// card as it was; a run that cannot save its pause logs it.
func TestQueuedJobActionsReportAnUnsavableQueue(t *testing.T) {
	dir := t.TempDir()
	runner := newQueueRunner()
	out := &syncBuffer{}
	w := newQueueEngine(runner, dir, 1, &fakeSource{batches: [][]Issue{{}}})
	w.Out = out
	startQueueEngineOn(t, w)
	queueJob(t, w, SkillSafeMerge, 1, 2, 3, 4)
	waitStarted(t, runner)
	if err := queueAction(t, w, "pause", 2); err != nil {
		t.Fatal(err)
	}
	runner.finish <- errors.New("exit status 1")
	waitForJob(t, w, 1, func(j JobSnapshot) bool { return j.Status == "failed" })
	if issue := waitStarted(t, runner); issue.Number != 3 {
		t.Fatalf("started #%d after #1, want #3", issue.Number)
	}
	waitForJob(t, w, 4, func(j JobSnapshot) bool { return j.Status == "queued" })

	breakQueueFile(t, dir)
	for _, c := range []struct {
		action string
		number int
		status string
	}{
		{"pause", 4, "queued"},
		{"retry", 2, "paused"},
		{"retry", 1, "failed"},
		{"stop", 4, "queued"},
	} {
		if err := queueAction(t, w, c.action, c.number); err == nil {
			t.Fatalf("%s #%d saved a queue it cannot save", c.action, c.number)
		}
		if job, _ := scheduledJob(w, c.number); job.Status != c.status {
			t.Fatalf("refused %s left #%d %s, want %s", c.action, c.number, job.Status, c.status)
		}
	}

	// Pausing the running merge stops it, but its pause cannot be saved.
	if err := queueAction(t, w, "pause", 3); err != nil {
		t.Fatal(err)
	}
	waitForJob(t, w, 3, func(j JobSnapshot) bool { return j.Status == "paused" })
	waitForLog(t, out, "o/r#3: saving its pause")

	// Once the queue saves again, stopping the paused merge takes it off the
	// board, and no merge whose card is not queued starts.
	if err := os.RemoveAll(filepath.Join(dir, "queue.json")); err != nil {
		t.Fatal(err)
	}
	if err := queueAction(t, w, "stop", 2); err != nil {
		t.Fatal(err)
	}
	if _, found := scheduledJob(w, 2); found {
		t.Fatal("a stopped paused merge is still on the board")
	}
	select {
	case issue := <-runner.started:
		t.Fatalf("#%d started with no queued card", issue.Number)
	case <-time.After(100 * time.Millisecond):
	}
}

// A finished run that cannot remove itself from the job queue logs it and
// still records how it ended.
func TestFinishedQueuedJobLogsAnUnsavableQueue(t *testing.T) {
	dir := t.TempDir()
	runner := newQueueRunner()
	out := &syncBuffer{}
	w := newQueueEngine(runner, dir, 1, &fakeSource{batches: [][]Issue{{}}})
	w.Out = out
	startQueueEngineOn(t, w)
	queueJob(t, w, SkillSafeMerge, 7)
	waitStarted(t, runner)
	breakQueueFile(t, dir)
	runner.finish <- nil
	waitForJob(t, w, 7, func(j JobSnapshot) bool { return j.Status == "complete" })
	waitForLog(t, out, "o/r#7: removing it from the job queue")
}

// A pause whose run has not exited by the time the engine stops reports the
// job as still stopping.
func TestQueuedJobPauseReportsARunStillStopping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	const key = "o/r#5"
	var cause error
	l := &queueLoop{
		w: &Engine{}, ctx: ctx,
		jobMu:         &sync.Mutex{},
		jobs:          map[string]JobSnapshot{key: {Kind: core.JobKindMerge, Target: "o/r", Number: 5, PullRequest: 5, Status: "active"}},
		workMu:        &sync.Mutex{},
		cancellations: map[string]context.CancelCauseFunc{key: func(err error) { cause = err }},
		runExits:      map[string]chan struct{}{key: make(chan struct{})},
		publish:       func() {},
	}
	done := make(chan error, 1)
	l.action(jobActionRequest{action: core.JobAction{Action: "pause"}, done: done}, key, l.jobs[key])
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "job is still stopping") {
			t.Fatalf("err = %v, want the job still stopping", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("the pause never answered")
	}
	if !errors.Is(cause, errQueuedJobPaused) {
		t.Fatalf("run cancelled with %v, want the pause", cause)
	}
	if status := l.jobs[key].Status; status != "stopping" {
		t.Fatalf("status = %q, want stopping", status)
	}
}

func TestQueuedSkill(t *testing.T) {
	if got := queuedSkill(core.JobKindMerge); got != SkillSafeMerge {
		t.Fatalf("merge skill = %q", got)
	}
	if got := queuedSkill(core.JobKindDiscuss); got != SkillDiscuss {
		t.Fatalf("discuss skill = %q", got)
	}
}
