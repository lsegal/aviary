package projects

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/scheduler"
	"github.com/lsegal/aviary/internal/transcript"
)

// runESource lists a fixed set of issues and can be switched to fail every
// listing (each failure worded differently, so the engine's repeat-quiet poll
// error logging reports every one) or to block until the poll's context ends.
type runESource struct {
	mu      sync.Mutex
	calls   int
	issues  []Issue
	failing bool
	block   bool
	entered chan struct{}
}

func newRunESource(issues ...Issue) *runESource {
	return &runESource{issues: issues, entered: make(chan struct{}, 1)}
}

func (s *runESource) ListIssues(ctx context.Context, _ string) ([]Issue, error) {
	s.mu.Lock()
	n := s.calls
	s.calls++
	failing, block := s.failing, s.block
	issues := slices.Clone(s.issues)
	s.mu.Unlock()
	if block {
		select {
		case s.entered <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if failing {
		return nil, fmt.Errorf("runE listing failure %d", n)
	}
	return issues, nil
}

func (s *runESource) setFailing(failing bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failing = failing
}

func (s *runESource) armBlock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.block = true
}

func (s *runESource) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// runEHydratingSource is a runESource that can also read issues back, which
// turns on the engine's paused watch.
type runEHydratingSource struct{ *runESource }

func (runEHydratingSource) HydrateIssue(context.Context, string, *Issue) error { return nil }

// runEGateRunner reports each run it starts and holds it until the issue's
// gate is closed. A stubborn issue's run ignores cancellation, the way an
// agent that is slow to exit does.
type runEGateRunner struct {
	started  chan int
	mu       sync.Mutex
	gates    map[int]chan struct{}
	stubborn map[int]bool
}

func newRunEGateRunner() *runEGateRunner {
	return &runEGateRunner{started: make(chan int, 16), gates: map[int]chan struct{}{}, stubborn: map[int]bool{}}
}

func (r *runEGateRunner) gate(number int) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gates[number] == nil {
		r.gates[number] = make(chan struct{})
	}
	return r.gates[number]
}

func (r *runEGateRunner) open(number int) { close(r.gate(number)) }

func (r *runEGateRunner) Run(ctx context.Context, i Issue) error {
	r.started <- i.Number
	gate := r.gate(i.Number)
	r.mu.Lock()
	stubborn := r.stubborn[i.Number]
	r.mu.Unlock()
	if stubborn {
		<-gate
		return nil
	}
	select {
	case <-gate:
	case <-ctx.Done():
	}
	return nil
}

// runEBalancedRunner is a runEGateRunner whose models balance several
// primaries, so a retry reselects the job's model.
type runEBalancedRunner struct{ *runEGateRunner }

func (runEBalancedRunner) Balanced(string, string) bool { return true }

// runEQuotaRunner switches its session to a fallback model as it starts,
// then finishes, or with block set waits for its run to be cancelled and
// still reports success.
type runEQuotaRunner struct {
	sessions chan AgentSession
	block    bool
}

func (r *runEQuotaRunner) AgentName() string                { return "codex" }
func (r *runEQuotaRunner) Run(context.Context, Issue) error { return nil }
func (r *runEQuotaRunner) RunSessionWithOutput(ctx context.Context, _ Issue, session AgentSession, update func(AgentSession), output io.Writer) error {
	r.sessions <- session
	update(AgentSession{ID: "runE-fallback", Agent: "codex", QuotaSwitch: "runE switched to the fallback model"})
	_, _ = io.WriteString(output, "runE finished\n")
	if r.block {
		<-ctx.Done()
	}
	return nil
}

// runEStubbornRunner runs a scheduled task that ignores cancellation until
// it is released.
type runEStubbornRunner struct {
	started chan Issue
	release chan struct{}
}

func (r *runEStubbornRunner) AgentName() string                { return "codex" }
func (r *runEStubbornRunner) Run(context.Context, Issue) error { return nil }
func (r *runEStubbornRunner) RunWithOutput(_ context.Context, issue Issue, _ io.Writer) error {
	r.started <- issue
	<-r.release
	return nil
}

// runEBoard serves a project board fingerprint that tests change.
type runEBoard struct {
	mu    sync.Mutex
	calls int
	state string
	err   error
}

func (b *runEBoard) ProjectState(context.Context, string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls++
	return b.state, b.err
}

func (b *runEBoard) set(state string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state, b.err = state, err
}

func (b *runEBoard) callCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.calls
}

func runEWaitLog(t *testing.T, logs *syncBuffer, want string) {
	t.Helper()
	if !eventually(func() bool { return strings.Contains(logs.String(), want) }) {
		t.Fatalf("log never contained %q:\n%s", want, logs.String())
	}
}

func runEWaitStarted(t *testing.T, started <-chan int, want int) {
	t.Helper()
	select {
	case got := <-started:
		if got != want {
			t.Fatalf("started issue #%d, want #%d", got, want)
		}
	case <-time.After(runLoopWait):
		t.Fatalf("issue #%d was not started", want)
	}
}

func runEWaitCalls(t *testing.T, src *runESource, want int) {
	t.Helper()
	waitFor(t, fmt.Sprintf("%d issue listing(s)", want), func() bool { return src.callCount() >= want })
}

// A poll the handoff nudge runs that fails is reported as a handoff poll
// error instead of being dropped.
func TestRunEHandoffNudgePollErrorIsReported(t *testing.T) {
	src := newRunESource()
	logs := &syncBuffer{}
	w := &Engine{Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"), Issues: src, Runner: newRunEGateRunner(), Out: logs}
	stop := startEngine(t, w)
	runEWaitCalls(t, src, 1)
	src.setFailing(true)
	w.nudgePoll()
	runEWaitLog(t, logs, "handoff poll #")
	if !strings.Contains(logs.String(), "runE listing failure") {
		t.Fatalf("handoff poll error does not carry the listing failure:\n%s", logs)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// A periodic poll still running when the engine is told to stop ends the run
// cleanly rather than reporting the cancelled listing as a poll error.
func TestRunETickPollInterruptedByShutdownStopsCleanly(t *testing.T) {
	src := newRunESource()
	logs := &syncBuffer{}
	w := &Engine{Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"), Issues: src, Runner: newRunEGateRunner(), Out: logs}
	stop := startEngine(t, w)
	runEWaitCalls(t, src, 1)
	src.armBlock()
	select {
	case <-src.entered:
	case <-time.After(runLoopWait):
		t.Fatal("no periodic poll started")
	}
	if err := stop(); err != nil {
		t.Fatalf("Run = %v, want a clean stop", err)
	}
	out := logs.String()
	if !strings.Contains(out, "shutdown requested during poll; waiting for running tasks to finish") || !strings.HasSuffix(strings.TrimSpace(out), "stopped") {
		t.Fatalf("logs = %q, want the in-poll shutdown reported", out)
	}
	if strings.Contains(out, "poll #2 error") {
		t.Fatalf("the cancelled poll was reported as an error:\n%s", out)
	}
}

// With the GitHub budget low, periodic ticks are thinned out: the skipped
// ones do not poll.
func TestRunELowBudgetSkipsPeriodicTicks(t *testing.T) {
	rest := newGHREST()
	rest.record(map[string]string{"x-ratelimit-remaining": "1000", "x-ratelimit-limit": "5000", "x-ratelimit-reset": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)})
	src := newRunESource()
	logs := &syncBuffer{}
	w := &Engine{Repo: "o/r", Interval: 2 * time.Millisecond, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"), Issues: src, Runner: newRunEGateRunner(), Out: logs, githubAPI: rest}
	stop := startEngine(t, w)
	runEWaitLog(t, logs, "GitHub REST budget is low")
	runEWaitCalls(t, src, 3)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "polling every 4ms instead of every 2ms") {
		t.Fatalf("backoff log does not name the slower cadence:\n%s", logs)
	}
}

// Work deferred for capacity is polled for again when a slot frees, and a
// failure of that poll is reported.
func TestRunEFreeSlotPollErrorIsReported(t *testing.T) {
	src := newRunESource(Issue{Number: 1}, Issue{Number: 2})
	runner := newRunEGateRunner()
	logs := &syncBuffer{}
	w := &Engine{Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"), Issues: src, Runner: runner, Out: logs}
	stop := startEngine(t, w)
	runEWaitStarted(t, runner.started, 1)
	runEWaitLog(t, logs, "issue #2 not claimed: every agent slot is busy")
	src.setFailing(true)
	runner.open(1)
	// The poll the release triggers is the first after poll #1: a signal
	// left over from startup must not poll while every slot is still busy.
	runEWaitLog(t, logs, "free slot poll #2 error")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// Webhook deliveries whose refresh fails report it, and so do the follow-up
// refreshes they schedule.
func TestRunEWebhookRefreshErrorsAreReported(t *testing.T) {
	src := newRunESource()
	events := make(chan WebhookEvent)
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: src, Runner: newRunEGateRunner(), Out: logs, UseWebhooks: true, Events: events, fallbackInterval: time.Hour,
	}
	stop := startEngine(t, w)
	runEWaitCalls(t, src, 1)
	src.setFailing(true)
	sendWebhookEvent(t, events, WebhookEvent{Kind: "issues", Action: "opened", Repository: "o/r", IssueNumber: 9})
	runEWaitLog(t, logs, "webhook-triggered poll #")
	runEWaitLog(t, logs, "webhook follow-up poll #")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// A webhook refresh still listing when the engine stops ends the run
// cleanly.
func TestRunEWebhookRefreshInterruptedByShutdownStopsCleanly(t *testing.T) {
	src := newRunESource()
	events := make(chan WebhookEvent)
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: src, Runner: newRunEGateRunner(), Out: logs, UseWebhooks: true, Events: events, fallbackInterval: time.Hour,
	}
	stop := startEngine(t, w)
	runEWaitCalls(t, src, 1)
	src.armBlock()
	sendWebhookEvent(t, events, WebhookEvent{Kind: "issues", Action: "opened", Repository: "o/r", IssueNumber: 9})
	select {
	case <-src.entered:
	case <-time.After(runLoopWait):
		t.Fatal("the webhook refresh did not start")
	}
	if err := stop(); err != nil {
		t.Fatalf("Run = %v, want a clean stop", err)
	}
	if strings.Contains(logs.String(), "webhook-triggered poll") {
		t.Fatalf("the cancelled refresh was reported as an error:\n%s", logs)
	}
}

// A direct mention whose refresh fails stays pending: a second mention
// reuses the follow-up already scheduled, and a run finishing retries the
// queued mention.
func TestRunEDirectMentionPollErrorsKeepTheMentionPending(t *testing.T) {
	src := newRunESource(Issue{Number: 1})
	runner := newRunEGateRunner()
	events := make(chan WebhookEvent)
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: src, Runner: runner, Out: logs, UseWebhooks: true, Events: events, fallbackInterval: time.Hour, Identity: "SELF",
	}
	stop := startEngine(t, w)
	runEWaitStarted(t, runner.started, 1)
	src.setFailing(true)
	mention := WebhookEvent{Kind: "issue_comment", Action: "created", Repository: "o/r", IssueNumber: 7, CommentBody: "Please look @/aviary:SELF"}
	sendWebhookEvent(t, events, mention)
	runEWaitLog(t, logs, "direct-mention poll #")
	runEWaitLog(t, logs, "issue #7 direct mention is still pending; scheduling follow-up refresh")
	sendWebhookEvent(t, events, mention)
	runEWaitLog(t, logs, "issue #7 direct mention is still pending; using the scheduled follow-up refresh")
	runner.open(1)
	runEWaitLog(t, logs, "queued direct-mention poll #")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// A retried job whose run is slow to exit is not rerun when another job
// finishes; once it exits, the rerun reselects its model, and a failure of
// that rerun's poll is reported.
func TestRunERetryAfterStopWaitsForTheStoppedRunAndReselects(t *testing.T) {
	src := newRunESource(Issue{Number: 1}, Issue{Number: 2})
	gates := newRunEGateRunner()
	gates.stubborn[1] = true
	logs := &syncBuffer{}
	reporter := &snapshotReporter{}
	w := &Engine{Repo: "o/r", Interval: time.Hour, Concurrency: 2, StatePath: filepath.Join(t.TempDir(), "state.json"), Issues: src, Runner: runEBalancedRunner{gates}, Out: logs, UI: reporter}
	stop := startEngine(t, w)
	started := map[int]bool{}
	for range 2 {
		select {
		case n := <-gates.started:
			started[n] = true
		case <-time.After(runLoopWait):
			t.Fatal("both issues were not started")
		}
	}
	if !started[1] || !started[2] {
		t.Fatalf("started %v, want #1 and #2", started)
	}
	waitForJobStatus(t, reporter, 1, "active")
	retried := make(chan error, 1)
	go func() {
		retried <- w.handleJobAction(context.Background(), jobAction{Action: "retry", Target: "o/r", Number: 1})
	}()
	waitForJobStatus(t, reporter, 1, "stopping")
	// #2 finishing wakes the retry check while #1 is still stopping, so
	// nothing is rerun yet.
	gates.open(2)
	waitForJobStatus(t, reporter, 2, "complete")
	if job, _ := reporter.job(1); job.Status != "stopping" {
		t.Fatalf("#1 = %+v, want it still stopping", job)
	}
	// Round trips through the run loop give it the chance to handle #2's
	// finish while #1 is still stopping.
	for range 20 {
		if err := w.handleJobAction(context.Background(), jobAction{Action: "bogus", Target: "o/r", Number: 2}); err == nil {
			t.Fatal("an unknown action on a finished job was accepted")
		}
	}
	if strings.Contains(logs.String(), "retry poll #") {
		t.Fatalf("a retry poll ran before the stopped run exited:\n%s", logs)
	}
	src.setFailing(true)
	gates.open(1)
	select {
	case err := <-retried:
		if err != nil {
			t.Fatalf("retry: %v", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("the retry did not report the stopped run's exit")
	}
	runEWaitLog(t, logs, "retry poll #")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// Changes to the state file on disk are reloaded: a file that cannot be read
// is reported and left alone, and a failing resync poll after a good reload
// is reported.
func TestRunEStateReloadFailuresAreReported(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := newRunESource()
	logs := &syncBuffer{}
	w := &Engine{Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath, Issues: src, Runner: newRunEGateRunner(), Out: logs, reloadDebounce: 20 * time.Millisecond}
	stop := startEngine(t, w)
	// The first poll writes the state file, which the engine reloads and
	// resyncs from on its own; a corrupt file the resync poll overwrites is
	// written again.
	runEWaitLog(t, logs, "state reloaded; scheduling resync")
	if !eventually(func() bool {
		if raw, err := os.ReadFile(statePath); err != nil || string(raw) != "not json" {
			if err := os.WriteFile(statePath, []byte("not json"), 0o600); err != nil {
				t.Error(err)
				return true
			}
		}
		return strings.Contains(logs.String(), "state reload failed: ")
	}) {
		t.Fatalf("a corrupt state file was never reported:\n%s", logs)
	}
	src.setFailing(true)
	if err := os.WriteFile(statePath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	runEWaitLog(t, logs, "state reload poll #")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// In push mode a board probe that fails is logged, an organization board
// is left to its webhook, and a board change whose refresh fails reports
// the failed poll.
func TestRunEProjectBoardProbeFailuresAreReported(t *testing.T) {
	user, org := "https://github.com/users/o/projects/3", "https://github.com/orgs/o/projects/4"
	src := newRunESource()
	board := &runEBoard{err: errors.New("runE board unavailable")}
	logs := &syncBuffer{}
	w := &Engine{
		Targets: []string{user, org}, Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: src, Runner: newRunEGateRunner(), Out: logs, UseWebhooks: true, Projects: board,
		fallbackInterval: time.Hour, probeInterval: 2 * time.Millisecond,
	}
	stop := startEngine(t, w)
	runEWaitLog(t, logs, "project board probe for "+user+" failed: runE board unavailable")
	runEWaitLog(t, logs, "not probing 1 project board(s) that push board changes over webhooks: "+org)
	board.set("before", nil)
	seen := board.callCount()
	waitFor(t, "two healthy board probes", func() bool { return board.callCount() >= seen+2 })
	src.setFailing(true)
	board.set("after", nil)
	runEWaitLog(t, logs, "project board change detected for "+user+"; refreshing")
	runEWaitLog(t, logs, "project board poll #")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// In push mode reaping and the paused watch run on their own tickers, and
// their failing polls are reported.
func TestRunEReapAndPausedWatchPollErrorsAreReported(t *testing.T) {
	src := newRunESource()
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Millisecond, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: runEHydratingSource{src}, Runner: newRunEGateRunner(), Out: logs, UseWebhooks: true,
		fallbackInterval: time.Hour, reapInterval: 2 * time.Millisecond, pausedInterval: 40 * time.Millisecond,
	}
	stop := startEngine(t, w)
	runEWaitLog(t, logs, "reaping abandoned work every 2ms")
	runEWaitLog(t, logs, "watching paused work every 40ms")
	// Enough reap polls for the paused watch to tick a few times, some
	// right after a reap poll already ran the watch.
	runEWaitCalls(t, src, 100)
	src.setFailing(true)
	runEWaitLog(t, logs, "reap poll #")
	runEWaitLog(t, logs, "paused watch poll #")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// An issue job that is marked active while its run is still preparing a
// reused clone has no run to pause yet, and an unknown action on it is
// refused.
func TestRunEIssueJobRefusesPauseBeforeItsRunStartsAndUnknownActions(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	clone := makeClone(t, root, "r-gh-fix-5", "o/r")
	reg, err := loadCloneRegistry(clonesPathFor(statePath))
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.record(cloneRecord{Path: clone, Repository: "o/r", Issue: 5, Job: "o/r#5"}); err != nil {
		t.Fatal(err)
	}
	if err := saveWorkState(statePath, map[int]workState{5: {Status: "done", CheckoutDirectory: clone}}); err != nil {
		t.Fatal(err)
	}
	gitRelease := make(chan struct{})
	git := func(ctx context.Context, _ string, args ...string) (string, error) {
		select {
		case <-gitRelease:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		switch strings.Join(args, " ") {
		case "config --local --get remote.origin.url":
			return "https://github.com/o/r.git", nil
		case "for-each-ref --format=%(refname:short) refs/heads/":
			return "main", nil
		}
		return "", nil
	}
	runner := &relayRunner{sessions: make(chan AgentSession, 1), block: true}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: newRunESource(Issue{Number: 7, Target: "o/r"}), Runner: runner, checkpointGit: git, UI: &snapshotReporter{},
	}
	w.SetTempDirs([]string{root})
	stop := startEngine(t, w)
	waitForJob(t, w, 7, func(j JobSnapshot) bool { return j.Status == "active" })
	ctx := t.Context()
	if err := w.handleJobAction(ctx, jobAction{Action: "pause", Target: "o/r", Number: 7}); err == nil || err.Error() != "job is not running" {
		t.Fatalf("pause = %v, want it refused while the run prepares", err)
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "bogus", Target: "o/r", Number: 7}); err == nil || err.Error() != `unknown job action "bogus"` {
		t.Fatalf("bogus action = %v, want it refused", err)
	}
	close(gitRelease)
	if session := waitForSession(t, runner.sessions); session.CheckoutDirectory != clone {
		t.Fatalf("session = %+v, want the reused clone", session)
	}
	if job, _ := scheduledJob(w, 7); job.Status != "active" {
		t.Fatalf("job status = %q after refused actions, want active", job.Status)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func runEStartScheduled(t *testing.T, runner AgentRunner, concurrency int) (*Engine, func() error) {
	t.Helper()
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: concurrency,
		Issues: newRunESource(), Runner: runner, UI: &snapshotReporter{}, Transcripts: newTranscriptStore(""),
	}
	return w, startEngine(t, w)
}

func runEHasSystemEvent(w *Engine, key, text string) bool {
	for _, event := range w.Transcripts.For(key).Events(0) {
		if event.Kind == transcript.KindSystem && event.Text == text {
			return true
		}
	}
	return false
}

// A finished scheduled run cannot be stopped, an unknown action on it is
// refused, and a quota switch during the run is recorded on its job.
func TestRunEScheduledRunQuotaSwitchAndRefusedActions(t *testing.T) {
	runner := &runEQuotaRunner{sessions: make(chan AgentSession, 1)}
	w, stop := runEStartScheduled(t, runner, 1)
	ctx := t.Context()
	fire := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	summary, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: "bot/q", Name: "q", Project: "o/r", Prompt: "Check quota", Fire: fire}, "o/r", AgentSession{})
	if err != nil || summary != "runE finished" {
		t.Fatalf("run = %q, %v", summary, err)
	}
	number := int(fire.Unix())
	job := waitForJob(t, w, number, func(j JobSnapshot) bool { return j.Status == "complete" })
	if job.QuotaSwitch != "runE switched to the fallback model" || job.SessionID != "runE-fallback" {
		t.Fatalf("job = %+v, want the quota switch recorded", job)
	}
	if !runEHasSystemEvent(w, "o/r#"+strconv.Itoa(number), "runE switched to the fallback model") {
		t.Fatal("the quota switch is not in the job's transcript")
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "stop", Target: "o/r", Number: number}); err == nil || err.Error() != "job cannot be stopped while complete" {
		t.Fatalf("stop = %v, want it refused", err)
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "bogus", Target: "o/r", Number: number}); err == nil || err.Error() != `unknown job action "bogus"` {
		t.Fatalf("bogus action = %v, want it refused", err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// A scheduled run stopped while it still waits for a slot never starts its
// agent and fails.
func TestRunEScheduledRunStoppedWhileQueued(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 2), block: true}
	w, stop := runEStartScheduled(t, runner, 1)
	ctx := t.Context()
	first, second := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	errs := make(chan error, 2)
	for _, fire := range []time.Time{first, second} {
		go func() {
			_, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: "bot/" + fire.Format("15"), Project: "o/r", Prompt: "p", Fire: fire}, "o/r", AgentSession{})
			errs <- err
		}()
		if fire.Equal(first) {
			select {
			case <-runner.started:
			case <-time.After(runLoopWait):
				t.Fatal("the first run did not start")
			}
		}
	}
	queued := int(second.Unix())
	waitForJob(t, w, queued, func(j JobSnapshot) bool { return j.Status == "queued" })
	if err := w.handleJobAction(ctx, jobAction{Action: "stop", Target: "o/r", Number: queued}); err != nil {
		t.Fatalf("stop queued run: %v", err)
	}
	if err := <-errs; err == nil {
		t.Fatal("the stopped queued run reported success")
	}
	if job := waitForJob(t, w, queued, func(j JobSnapshot) bool { return j.Status == "failed" }); !job.Finished.After(job.Started) && !job.Finished.Equal(job.Started) {
		t.Fatalf("job = %+v", job)
	}
	select {
	case issue := <-runner.started:
		t.Fatalf("the stopped queued run started its agent: %+v", issue)
	default:
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "stop", Target: "o/r", Number: int(first.Unix())}); err != nil {
		t.Fatalf("stop running run: %v", err)
	}
	<-errs
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// Stopping a scheduled run whose agent is slow to exit reports that it is
// still stopping when the engine shuts down first.
func TestRunEScheduledStopReportsStillStoppingOnShutdown(t *testing.T) {
	runner := &runEStubbornRunner{started: make(chan Issue, 1), release: make(chan struct{})}
	w, stop := runEStartScheduled(t, runner, 1)
	fire := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	number := int(fire.Unix())
	runErr := make(chan error, 1)
	go func() {
		_, err := w.runProjectTask(context.Background(), scheduler.ProjectRun{TaskID: "bot/slow", Project: "o/r", Prompt: "p", Fire: fire}, "o/r", AgentSession{})
		runErr <- err
	}()
	select {
	case <-runner.started:
	case <-time.After(runLoopWait):
		t.Fatal("the run did not start")
	}
	stopped := make(chan error, 1)
	go func() {
		stopped <- w.handleJobAction(context.Background(), jobAction{Action: "stop", Target: "o/r", Number: number})
	}()
	waitForJob(t, w, number, func(j JobSnapshot) bool { return j.Status == "stopping" })
	engineDone := make(chan error, 1)
	go func() { engineDone <- stop() }()
	select {
	case err := <-stopped:
		if err == nil || !strings.Contains(err.Error(), "job is still stopping") || !errors.Is(err, context.Canceled) {
			t.Fatalf("stop = %v, want it still stopping", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("the stop request was never answered")
	}
	close(runner.release)
	if err := <-engineDone; err != nil {
		t.Fatal(err)
	}
	<-runErr
}

// A discussion run starts with output queued for it, records a quota
// switch, and a run stopped from the web UI fails even when its agent exits
// cleanly.
func TestRunEDiscussionQueuedOutputQuotaSwitchAndStop(t *testing.T) {
	target := "https://github.com/o/r/discussions"
	key := target + "#8"
	statePath := filepath.Join(t.TempDir(), "state.json")
	runner := &runEQuotaRunner{sessions: make(chan AgentSession, 2), block: true}
	w := &Engine{
		Targets: []string{target}, Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: newRunESource(), Discussions: &fakeDiscussionSource{batches: [][]Discussion{{{Number: 8, Title: "Q"}}}},
		Runner: runner, UI: &snapshotReporter{}, Transcripts: newTranscriptStore(""),
	}
	if err := w.jobInbox().add(key, InboxMessage{Source: "workflow bot/triage", Text: "runE queued note", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	stop := startEngine(t, w)
	first := waitForSession(t, runner.sessions)
	if !strings.Contains(first.Update, "runE queued note") || !strings.Contains(first.Update, "workflow bot/triage") {
		t.Fatalf("first session = %+v, want it started with the queued output", first)
	}
	job := waitForJob(t, w, 8, func(j JobSnapshot) bool {
		return j.Target == target && j.Status == "active" && j.QuotaSwitch != ""
	})
	if job.SessionID != "runE-fallback" {
		t.Fatalf("job = %+v, want the fallback session", job)
	}
	if !runEHasSystemEvent(w, key, "runE switched to the fallback model") {
		t.Fatal("the quota switch is not in the discussion's transcript")
	}
	if err := w.handleJobAction(t.Context(), jobAction{Action: "stop", Target: target, Number: 8}); err != nil {
		t.Fatalf("stop: %v", err)
	}
	waitForJob(t, w, 8, func(j JobSnapshot) bool { return j.Target == target && j.Status == "failed" })
	if !runEHasSystemEvent(w, key, "discussion run failed") {
		t.Fatal("the stopped discussion run was not recorded as failed")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}
