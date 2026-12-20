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

	"github.com/lsegal/aviary/internal/store"
)

// runCCorruptState overwrites the work state file with JSON that cannot be
// read back, so every later scoped save of it fails.
func runCCorruptState(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Error(err)
	}
}

// runCStepRunner applies one session update per step the test sends, then
// runs until its context ends.
type runCStepRunner struct {
	agent    string
	started  chan AgentSession
	steps    chan func(update func(AgentSession))
	stepDone chan struct{}
}

func (r *runCStepRunner) AgentName() string                { return r.agent }
func (r *runCStepRunner) Run(context.Context, Issue) error { return nil }
func (r *runCStepRunner) RunSession(ctx context.Context, _ Issue, session AgentSession, update func(AgentSession)) error {
	r.started <- session
	for {
		select {
		case step := <-r.steps:
			step(update)
			r.stepDone <- struct{}{}
		case <-ctx.Done():
			return nil
		}
	}
}

func (r *runCStepRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}

func (r *runCStepRunner) do(t *testing.T, step func(update func(AgentSession))) {
	t.Helper()
	select {
	case r.steps <- step:
	case <-time.After(runLoopWait):
		t.Fatal("runner never took the step")
	}
	select {
	case <-r.stepDone:
	case <-time.After(runLoopWait):
		t.Fatal("runner never finished the step")
	}
}

func TestRunCSessionUpdatesReachTheJobCardAndWorkState(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	logs := &syncBuffer{}
	runner := &runCStepRunner{agent: "claude", started: make(chan AgentSession, 1), steps: make(chan func(func(AgentSession))), stepDone: make(chan struct{})}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "seven"}}}}, Runner: runner, Out: logs, UI: &snapshotReporter{},
	}
	runEngine(t, w)
	waitForSession(t, runner.started)

	// gh calls a run made are added to its card.
	runner.do(t, func(update func(AgentSession)) { update(AgentSession{GHCalls: 3, GHFallbacks: 1}) })
	runner.do(t, func(update func(AgentSession)) { update(AgentSession{GHCalls: 2}) })
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.GHCalls == 5 && job.GHFallbacks == 1 })

	// A quota wait shows the job waiting until it is over.
	runner.do(t, func(update func(AgentSession)) { update(AgentSession{QuotaWait: "waits for quota until 5pm"}) })
	waitForJob(t, w, 7, func(job JobSnapshot) bool {
		return job.Status == "waiting" && job.WaitReason == "waits for quota until 5pm"
	})
	waitForLog(t, logs, "issue #7 waits for quota until 5pm")
	runner.do(t, func(update func(AgentSession)) { update(AgentSession{QuotaWaitOver: true}) })
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "active" && job.WaitReason == "" })
	// A second end of the wait changes nothing.
	runner.do(t, func(update func(AgentSession)) { update(AgentSession{QuotaWaitOver: true}) })

	// A quota switch moves the job, and its saved session, to the fallback.
	runner.do(t, func(update func(AgentSession)) {
		update(AgentSession{QuotaSwitch: "switched to codex (claude is out of quota)", Agent: "codex", ID: "fallback-1"})
	})
	waitForJob(t, w, 7, func(job JobSnapshot) bool {
		return job.Agent == "codex" && job.SessionID == "fallback-1" && job.QuotaSwitch == "switched to codex (claude is out of quota)"
	})
	waitForLog(t, logs, "issue #7 switched to codex (claude is out of quota)")
	state := waitForWorkState(t, statePath, "the fallback session", func(state map[int]workState) bool {
		return state[7].SessionID == "fallback-1"
	})
	if state[7].Agent != "codex" || state[7].Status != "active" {
		t.Fatalf("work state = %+v, want the active fallback session on codex", state[7])
	}

	// Saves that fail are logged, and the card still follows the session.
	runCCorruptState(t, statePath)
	runner.do(t, func(update func(AgentSession)) {
		update(AgentSession{QuotaSwitch: "switched back to claude", Agent: "claude", ID: "fallback-2"})
	})
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.SessionID == "fallback-2" })
	runner.do(t, func(update func(AgentSession)) { update(AgentSession{ID: "reported-3"}) })
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.SessionID == "reported-3" })
	if got := strings.Count(logs.String(), "issue #7 failed to save agent session"); got < 2 {
		t.Fatalf("logged %d failed agent session save(s), want both:\n%s", got, logs)
	}
}

// runCTargetRunner names its agent per target rather than once.
type runCTargetRunner struct {
	sessions chan AgentSession
	targets  chan string
}

func (r *runCTargetRunner) AgentNameFor(target string) string {
	r.targets <- target
	return "codex"
}
func (r *runCTargetRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}
func (r *runCTargetRunner) Run(context.Context, Issue) error { return nil }
func (r *runCTargetRunner) RunSession(ctx context.Context, _ Issue, session AgentSession, _ func(AgentSession)) error {
	r.sessions <- session
	<-ctx.Done()
	return nil
}

func TestRunCNewJobTakesTheAgentItsTargetNames(t *testing.T) {
	runner := &runCTargetRunner{sessions: make(chan AgentSession, 1), targets: make(chan string, 8)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "seven"}}}}, Runner: runner, Out: &syncBuffer{}, UI: &snapshotReporter{},
	}
	runEngine(t, w)
	session := waitForSession(t, runner.sessions)
	if session.Agent != "codex" {
		t.Fatalf("session agent = %q, want the one its target named", session.Agent)
	}
	if target := <-runner.targets; target != "o/r" {
		t.Fatalf("agent asked for target %q, want o/r", target)
	}
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Agent == "codex" })
}

func TestRunCClaimCommentFailuresAreLoggedAndTheJobStillRuns(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(*fakeCommentClient)
		want  string
	}{
		"reading the latest comment": {setup: func(c *fakeCommentClient) { c.listErr = errors.New("list boom") }, want: "issue #7 failed to check its latest ownership claim: list boom"},
		"posting the claim":          {setup: func(c *fakeCommentClient) { c.postErr = errors.New("post boom") }, want: "issue #7 failed to post ownership claim: post boom"},
	} {
		t.Run(name, func(t *testing.T) {
			comments := newFakeCommentClient()
			tc.setup(comments)
			logs := &syncBuffer{}
			runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 1)}
			w := &Engine{
				Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
				Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "seven"}}}}, Runner: runner, Out: logs,
				Comments: comments, Identity: "SELF",
			}
			runEngine(t, w)
			waitForSession(t, runner.sessions)
			waitForLog(t, logs, tc.want)
		})
	}
}

func TestRunCIssueLeftUnclaimedWhenFreeSlotsAreReservedForOthers(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	runner := &heldRunner{sessions: make(chan Issue, 4), finish: make(chan struct{})}
	comments := newFakeCommentClient()
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 2, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "7"}, {Number: 8, Title: "8"}}}}, Runner: runner, Out: logs,
		Comments: comments, Identity: "SELF",
	}
	w.SetProjectReserves(map[string]int{"o/other": 1})
	runEngine(t, w)
	waitForHeldIssue(t, runner, logs, 7)
	waitForLog(t, logs, "issue #8 not claimed: it waits for a free slot: the 1 free slot(s) are reserved for other projects, such as o/other")
	if got := claimsOn(t, comments, 8); got != 0 {
		t.Fatalf("#8 got %d claim comment(s) while the free slot was reserved:\n%s", got, logs)
	}
	saved, err := store.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "o/r#8") {
		t.Fatalf("#8 has a work record while it only waits for a slot: %s", saved)
	}
}

// runCCorruptingSource corrupts the work state while it lists issues.
type runCCorruptingSource struct {
	*fakeSource
	t         *testing.T
	statePath string
}

func (s *runCCorruptingSource) ListIssues(ctx context.Context, target string) ([]Issue, error) {
	runCCorruptState(s.t, s.statePath)
	return s.fakeSource.ListIssues(ctx, target)
}

func TestRunCPollFailsWhenItsStateCannotBeSaved(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	logs := &syncBuffer{}
	runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 1)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &runCCorruptingSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}, t: t, statePath: statePath},
		Runner: runner, Out: logs,
	}
	runEngine(t, w)
	waitForLog(t, logs, "initial poll #1 error: saving state:")
	select {
	case session := <-runner.sessions:
		t.Fatalf("an issue was dispatched after its poll failed to save: %+v", session)
	default:
	}
}

// runCCorruptingStatuser accepts the In Progress status, then corrupts the
// work state so the dispatch's own save of it fails.
type runCCorruptingStatuser struct {
	t         *testing.T
	statePath string
}

func (s *runCCorruptingStatuser) SetIssueStatus(context.Context, string, Issue, string) error {
	runCCorruptState(s.t, s.statePath)
	return nil
}

func TestRunCDispatchStopsWhenTheClaimCannotBeSaved(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	logs := &syncBuffer{}
	runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 1)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7}}}}, Runner: runner, Out: logs,
		Status: &runCCorruptingStatuser{t: t, statePath: statePath},
	}
	runEngine(t, w)
	waitForLog(t, logs, "initial poll #1 error:")
	select {
	case session := <-runner.sessions:
		t.Fatalf("the job ran though its claim was never saved: %+v", session)
	default:
	}
	// The slot it took is given back.
	if free := w.slots.Load().free(); free != 1 {
		t.Fatalf("free slots = %d, want the claimed slot released", free)
	}
}

// runCCorruptingComments corrupts the work state the first time the run's
// issue watch snapshots the conversation, after the job's claim was saved.
type runCCorruptingComments struct {
	*fakeCommentClient
	t         *testing.T
	statePath string
	once      sync.Once
}

func (c *runCCorruptingComments) ListComments(ctx context.Context, repo string, number int) ([]Comment, error) {
	if state, err := loadWorkState(c.statePath); err == nil && state[number].Status == "active" {
		c.once.Do(func() { runCCorruptState(c.t, c.statePath) })
	}
	return c.fakeCommentClient.ListComments(ctx, repo, number)
}

func TestRunCRememberedCommentsSaveFailureIsLogged(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	logs := &syncBuffer{}
	comments := &runCCorruptingComments{fakeCommentClient: newFakeCommentClient(), t: t, statePath: statePath}
	if err := comments.PostComment(context.Background(), "o/r", 7, "an earlier comment"); err != nil {
		t.Fatal(err)
	}
	runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 1)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7}}}}, Runner: runner, Out: logs,
		Comments: comments, Identity: "SELF",
	}
	runEngine(t, w)
	waitForSession(t, runner.sessions)
	waitForLog(t, logs, "issue #7 failed to save work state")
}

// runCOutputSessionRunner is a fakeSessionRunner a UI-backed engine runs
// through its output-capturing entry point.
type runCOutputSessionRunner struct{ *fakeSessionRunner }

func (r runCOutputSessionRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}

func TestRunCReusedCloneThatCannotBeResetIsDropped(t *testing.T) {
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
	// Resetting the clone fails, and so does saving that the job dropped it.
	git := func(context.Context, string, ...string) (string, error) {
		runCCorruptState(t, statePath)
		return "", errors.New("git boom")
	}
	logs := &syncBuffer{}
	reporter := &snapshotReporter{}
	runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 1)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Target: "o/r"}}}}, Runner: runCOutputSessionRunner{runner}, Out: logs, UI: reporter,
		checkpointGit: git,
	}
	w.SetTempDirs([]string{root})
	runEngine(t, w)

	session := waitForSession(t, runner.sessions)
	if session.ReusedClone || session.CheckoutDirectory != "" {
		t.Fatalf("session = %+v, want a fresh clone instead of the one that failed to reset", session)
	}
	waitForLog(t, logs, "issue #7 could not reuse clone "+clone)
	waitForLog(t, logs, "issue #7 failed to save work state")
	job := waitForJob(t, w, 7, func(job JobSnapshot) bool { return strings.Contains(job.Log, "the agent clones fresh instead") })
	if job.CheckoutDirectory != "" {
		t.Fatalf("job checkout = %q, want it cleared", job.CheckoutDirectory)
	}
}

func TestRunCQueuedResumedJobLetsTheEngineStop(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := saveWorkState(statePath, map[int]workState{
		7: {Status: "active", SessionID: "session-7", Agent: "codex"},
		8: {Status: "active", SessionID: "session-8", Agent: "codex"},
	}); err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{}
	runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 2)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7}, {Number: 8}}}}, Runner: runner, Out: logs,
	}
	stop := startEngine(t, w)
	first := waitForSession(t, runner.sessions)
	if !first.Resume {
		t.Fatalf("first session = %+v, want a resumed one", first)
	}
	waitForLog(t, logs, "queued (tasks: 1 running, 1 queued)")
	if err := stop(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() = %v, want a clean stop", err)
	}
	select {
	case session := <-runner.sessions:
		t.Fatalf("the queued job ran after the engine stopped: %+v", session)
	default:
	}
	state, err := loadWorkState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if state[8].Status != "active" || state[8].SessionID != "session-8" {
		t.Fatalf("#8 state = %+v, want the queued job left active to resume after a restart", state[8])
	}
}

func TestRunCEngineStopDuringAWakeupWaitDoesNotResumeTheAgent(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	runner := &wakeupRunner{
		sessions: make(chan AgentSession, 4),
		wakeups:  []*scheduledWakeup{{Delay: time.Hour, Prompt: "check CI", Reason: "watching CI run"}},
	}
	reporter := &snapshotReporter{}
	src := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}}
	src.state = OriginatingWorkState{IssueState: "OPEN"}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Active: &activeAgents{}, Out: &syncBuffer{}, UI: reporter,
		closureInterval: time.Hour, wakeupDelayOverride: time.Hour,
	}
	stop := startEngine(t, w)
	waitForSession(t, runner.sessions)
	waitForJobStatus(t, reporter, 7, "waiting")
	if err := stop(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() = %v, want a clean stop", err)
	}
	if calls := runner.callCount(); calls != 1 {
		t.Fatalf("agent ran %d times, want the wait cut short without resuming it", calls)
	}
	state, err := loadWorkState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if state[7].SessionID == "" || state[7].Agent != "claude" {
		t.Fatalf("state = %+v, want the waiting session kept", state[7])
	}
}

// runCNamelessWakeupRunner names no agent, so its session cannot be resumed,
// and schedules a wakeup on its first run.
type runCNamelessWakeupRunner struct {
	mu    sync.Mutex
	calls int
}

func (r *runCNamelessWakeupRunner) Run(context.Context, Issue) error { return nil }
func (r *runCNamelessWakeupRunner) RunSession(context.Context, Issue, AgentSession, func(AgentSession)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.calls == 1 {
		return &scheduledWakeup{Delay: time.Minute, Prompt: "check CI", Reason: "watching CI run"}
	}
	return nil
}

func TestRunCWakeupOfAnUnresumableSessionFinishesTheRun(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	logs := &syncBuffer{}
	runner := &runCNamelessWakeupRunner{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7}}}}, Runner: runner, Out: logs,
		wakeupDelayOverride: time.Millisecond,
	}
	runEngine(t, w)
	waitForLog(t, logs, "issue #7 agent scheduled a wakeup, but its session cannot be resumed; treating the run as finished")
	waitForWorkState(t, statePath, "#7 no longer active", func(state map[int]workState) bool {
		return state[7].Status != "" && state[7].Status != "active"
	})
	runner.mu.Lock()
	calls := runner.calls
	runner.mu.Unlock()
	if calls != 1 {
		t.Fatalf("agent ran %d times, want the wakeup dropped", calls)
	}
}

// runCHeldCheckSource holds the first issue state read made by a job's issue
// watcher (the only reader using the shared batch), ignoring cancellation,
// until the test releases it.
type runCHeldCheckSource struct {
	*fakeSource
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (s *runCHeldCheckSource) OriginatingWorkState(ctx context.Context, _ string, _ int) (OriginatingWorkState, error) {
	if sharedWorkStateRead(ctx) == 0 {
		return OriginatingWorkState{IssueState: "open"}, nil
	}
	first := false
	s.once.Do(func() { first = true })
	if first {
		close(s.entered)
		<-s.release
	}
	return OriginatingWorkState{IssueState: "open"}, nil
}

// A run's issue watcher saves the work state, so stopping the engine waits
// for it rather than returning while it can still write beside the state file
// (issue #2985).
func TestRunCStopWaitsForAJobsIssueWatcher(t *testing.T) {
	source := &runCHeldCheckSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "7"}}}}, entered: make(chan struct{}), release: make(chan struct{})}
	released := false
	release := func() {
		if !released {
			released = true
			close(source.release)
		}
	}
	t.Cleanup(release)
	runner := &heldRunner{sessions: make(chan Issue, 1), finish: make(chan struct{})}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: source, Runner: runner, Out: &syncBuffer{}, Comments: newFakeCommentClient(), Identity: "SELF",
	}
	stop := startEngine(t, w)
	select {
	case <-source.entered:
	case <-time.After(runLoopWait):
		t.Fatal("the issue watcher never read the issue state")
	}
	stopped := make(chan error, 1)
	go func() { stopped <- stop() }()
	select {
	case err := <-stopped:
		t.Fatalf("engine stopped (%v) while its issue watcher was still running", err)
	case <-time.After(200 * time.Millisecond):
	}
	release()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("engine stopped with %v", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("engine never stopped after its issue watcher finished")
	}
}
