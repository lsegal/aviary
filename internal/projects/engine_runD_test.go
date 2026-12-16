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
)

// runDBalancedRunner is a finishingSessionRunner whose models balance several
// primaries, so a restart or a retry picks the job's model again.
type runDBalancedRunner struct {
	*finishingSessionRunner
}

func (runDBalancedRunner) Balanced(string, string) bool { return true }

func (runDBalancedRunner) AssignAgent(string, string) (string, string) {
	return "codex/gpt-5", "round_robin 2/2"
}

// runDBalancedBlockingRunner balances like runDBalancedRunner but keeps every
// run going until it is cancelled.
type runDBalancedBlockingRunner struct {
	fakeSessionRunner
}

func (*runDBalancedBlockingRunner) Balanced(string, string) bool { return true }

func (*runDBalancedBlockingRunner) AssignAgent(string, string) (string, string) {
	return "codex/gpt-5", "round_robin 2/2"
}

// runDSessionDroppingRunner loses its session the way a quota switch that
// reports no new session does. With dropOnCancel it does so only once its run
// is cancelled; otherwise its first run drops the session and returns at
// once, and later runs block until cancelled.
type runDSessionDroppingRunner struct {
	agent        string
	dropOnCancel bool
	sessions     chan AgentSession
	mu           sync.Mutex
	calls        int
}

func (r *runDSessionDroppingRunner) AgentName() string                { return r.agent }
func (r *runDSessionDroppingRunner) Run(context.Context, Issue) error { return nil }
func (r *runDSessionDroppingRunner) RunSession(ctx context.Context, _ Issue, session AgentSession, update func(AgentSession)) error {
	r.mu.Lock()
	r.calls++
	n := r.calls
	r.mu.Unlock()
	r.sessions <- session
	if r.dropOnCancel {
		<-ctx.Done()
		update(AgentSession{QuotaSwitch: "switched to a fallback model"})
		return nil
	}
	if n == 1 {
		update(AgentSession{QuotaSwitch: "switched to a fallback model"})
		return nil
	}
	<-ctx.Done()
	return nil
}

// runDStatuser records status moves and fails the ones in fail.
type runDStatuser struct {
	mu       sync.Mutex
	statuses []string
	fail     map[string]bool
}

func (s *runDStatuser) SetIssueStatus(_ context.Context, _ string, _ Issue, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses = append(s.statuses, status)
	if s.fail[status] {
		return errors.New("board unavailable")
	}
	return nil
}

// runDFailingRunner fails every run, first calling before if set.
type runDFailingRunner struct {
	runs   chan int
	before func()
}

func (r runDFailingRunner) Run(_ context.Context, issue Issue) error {
	if r.before != nil {
		r.before()
	}
	r.runs <- issue.Number
	return errors.New("agent crashed")
}

// runDBlockState replaces the work state file with a non-empty directory, so
// every later save of the work state fails.
func runDBlockState(t *testing.T, statePath string) {
	t.Helper()
	// The engine may still be saving the file, so a save landing between the
	// remove and the mkdir puts it back; retry until the directory holds.
	waitFor(t, "the state path to be blocked by a directory", func() bool {
		if err := os.Remove(statePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false
		}
		return os.MkdirAll(filepath.Join(statePath, "blocker"), 0o700) == nil
	})
}

// runDJobStatus reads the published status of job number.
func runDJobStatus(w *Engine, number int) string {
	snapshot := w.published.Load()
	if snapshot == nil {
		return ""
	}
	for _, job := range snapshot.Jobs {
		if job.Number == number {
			return job.Status
		}
	}
	return ""
}

// A pull request closed without merging restarts a job whose models balance
// several primaries on a newly assigned model in a fresh session (issue
// #2718), rather than resuming the rejected attempt.
func TestRunDRestartsRejectedWorkOnANewlyAssignedModel(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}}
	src.state = OriginatingWorkState{IssueState: "OPEN", PullRequests: []PullRequestWorkState{{Number: 9, State: "OPEN"}}}
	runner := &runDBalancedBlockingRunner{fakeSessionRunner: fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 4)}}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)
	waitForSession(t, runner.sessions)

	src.mu.Lock()
	src.state = OriginatingWorkState{IssueState: "OPEN", PullRequests: []PullRequestWorkState{{Number: 9, State: "CLOSED"}}}
	src.mu.Unlock()
	restarted := waitForSession(t, runner.sessions)
	if restarted.Resume || restarted.Agent != "codex/gpt-5" || !strings.Contains(restarted.Update, "Pull request #9 for issue #7 was closed without merging") {
		t.Fatalf("restarted session = %+v, want a fresh codex/gpt-5 session told why", restarted)
	}
	waitForLog(t, logs, "issue #7 restarting on a newly assigned model for a fresh attempt")
	state := waitForWorkState(t, statePath, "the reassigned model saved", func(state map[int]workState) bool {
		return state[7].Agent == "codex/gpt-5" && state[7].Assignment != ""
	})
	if state[7].Status != "active" {
		t.Fatalf("restarted work = %+v, want it active", state[7])
	}
}

// An update that arrives once the run's session can no longer be resumed
// stops the run instead of resuming a session that is gone.
func TestRunDStopsWhenAnUpdateCannotReachItsSession(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}}
	src.state = OriginatingWorkState{IssueState: "OPEN", IssueBody: "original"}
	runner := &runDSessionDroppingRunner{agent: "claude", dropOnCancel: true, sessions: make(chan AgentSession, 4)}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)
	waitForSession(t, runner.sessions)

	src.mu.Lock()
	src.state = OriginatingWorkState{IssueState: "OPEN", IssueBody: "edited"}
	src.mu.Unlock()
	waitForLog(t, logs, "issue #7 cannot resume its session to deliver the update; stopping instead")
	waitForWorkStatus(t, statePath, 7, "failed")
	select {
	case extra := <-runner.sessions:
		t.Fatalf("a run whose session was lost was resumed: %+v", extra)
	default:
	}
}

// A keepalive for a run whose session cannot be resumed restarts the agent in
// a fresh session instead of resuming one that is gone.
func TestRunDKeepaliveRestartsAnAgentWhoseSessionWasLost(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}}
	src.state = OriginatingWorkState{IssueState: "OPEN"}
	runner := &runDSessionDroppingRunner{agent: "claude", sessions: make(chan AgentSession, 4)}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)
	waitForSession(t, runner.sessions)
	restarted := waitForSession(t, runner.sessions)
	if restarted.Resume || restarted.Update != "" {
		t.Fatalf("keepalive session = %+v, want a fresh launch", restarted)
	}
	waitForLog(t, logs, "issue #7 keepalive: the agent finished but the issue is still open, and its session cannot be resumed; restarting the agent")
}

// A run that errors after its pull request merged records that pull request
// on its job card when the card did not know it yet, and its project item
// still moves to Done even when that move fails.
func TestRunDRecordsTheMergedPullRequestOfAFailedRun(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := pausingSource([]Issue{{Number: 7, Repository: "o/r"}})
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	runner := runDFailingRunner{runs: make(chan int, 4), before: func() {
		src.mu.Lock()
		src.states[7] = mergedState()
		src.mu.Unlock()
	}}
	status := &runDStatuser{fail: map[string]bool{"Done": true}}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Status: status, Out: logs, UI: &snapshotReporter{}, closureInterval: time.Hour,
	}
	runEngine(t, w)

	waitForWorkStatus(t, statePath, 7, "completed")
	waitForLog(t, logs, "issue #7 run ended with an error, but pull request #15 merged and closed the issue; completing it")
	waitForLog(t, logs, "issue #7 failed to update project status: board unavailable")
	job := waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "complete" })
	if job.PullRequest != 15 {
		t.Fatalf("job card = %+v, want pull request #15 recorded", job)
	}
}

// A failed run resets its project item for the next attempt, and a failure to
// do so is logged without changing the run's outcome.
func TestRunDLogsAFailedProjectStatusReset(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeSource{batches: [][]Issue{{{Number: 7}}}}
	runner := runDFailingRunner{runs: make(chan int, 4)}
	status := &runDStatuser{fail: map[string]bool{core.ProjectReadyState("", ""): true}}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Status: status, Out: logs,
	}
	runEngine(t, w)

	waitForWorkStatus(t, statePath, 7, "failed")
	waitForLog(t, logs, "issue #7 failed to reset project status: board unavailable")
	waitForLog(t, logs, "issue #7 failed: agent crashed")
}

// rateLimitedFailingSource fails every listing.
type runDFailingSource struct{}

func (runDFailingSource) ListIssues(context.Context, string) ([]Issue, error) {
	return nil, errors.New("listing unavailable")
}

// A failed poll that starts a rate-limit episode still reports it, so the
// boards show the rate-limit banner even though the poll published nothing
// else.
func TestRunDReportsARateLimitEpisodeOnAFailedPoll(t *testing.T) {
	rest := newGHREST()
	rest.markExhausted("core", time.Now().Add(time.Hour))
	logs := &syncBuffer{}
	var mu sync.Mutex
	var notices []core.GitHubRateLimit
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: runDFailingSource{}, Runner: &fakeRunner{release: make(chan struct{})}, Out: logs, githubAPI: rest,
		RateLimitNotice: func(status core.GitHubRateLimit) {
			mu.Lock()
			notices = append(notices, status)
			mu.Unlock()
		},
	}
	runEngine(t, w)
	waitForLog(t, logs, "GitHub rate-limited until")
	waitForLog(t, logs, "listing unavailable")
	mu.Lock()
	defer mu.Unlock()
	if len(notices) != 1 || !notices[0].Limited {
		t.Fatalf("rate-limit notices = %+v, want one limited notice", notices)
	}
}

// runDOwnershipEngine runs issue #7 with webhooks on, answering ownership asks
// as SELF, and returns once #7 was dispatched.
func runDOwnershipEngine(t *testing.T, source IssueSource, comments *fakeCommentClient, events chan WebhookEvent, logs *syncBuffer) {
	t.Helper()
	runner := &fakeRunner{release: make(chan struct{}), dispatched: make(chan int, 1)}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: source, Runner: runner, UseWebhooks: true, Events: events, Out: logs,
		fallbackInterval: time.Hour, closureInterval: time.Hour, Identity: "SELF", Comments: comments,
	}
	runEngine(t, w)
	select {
	case <-runner.dispatched:
	case <-time.After(runLoopWait):
		t.Fatal("issue #7 was not dispatched")
	}
}

// An ask about a pull request whose work state cannot be read is not
// answered: the failed read is logged and this instance stays quiet.
func TestRunDStaysQuietWhenAPullRequestAskCannotBeChecked(t *testing.T) {
	source := &fakeClosureSource{
		fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7, Repository: "o/r"}}}},
		state:      OriginatingWorkState{IssueState: "open"},
	}
	comments := newFakeCommentClient()
	events := make(chan WebhookEvent)
	logs := &syncBuffer{}
	runDOwnershipEngine(t, source, comments, events, logs)

	source.mu.Lock()
	source.err = errors.New("graphql unavailable")
	source.mu.Unlock()
	sendWebhookEvent(t, events, WebhookEvent{Kind: "issue_comment", Action: "created", Repository: "o/r", IssueNumber: 42, CommentBody: signComment(askClaimBody, "OTHER")})
	waitForLog(t, logs, "issue #7 failed to check whether pull request #42 continues it: graphql unavailable")
	waitForLog(t, logs, "issue #42 instance OTHER asked who owns it; not ours, staying quiet")
	if posted, _ := comments.ListComments(t.Context(), "o/r", 42); len(posted) != 0 {
		t.Fatalf("pull request comments = %+v, want no answer", posted)
	}
}

// A presence answer that cannot be posted is logged.
func TestRunDLogsAFailedOwnershipAnswer(t *testing.T) {
	source := &fakeSource{batches: [][]Issue{{{Number: 7, Repository: "o/r"}}}}
	comments := newFakeCommentClient()
	events := make(chan WebhookEvent)
	logs := &syncBuffer{}
	runDOwnershipEngine(t, source, comments, events, logs)

	comments.mu.Lock()
	comments.postErr = errors.New("comment rejected")
	comments.mu.Unlock()
	sendWebhookEvent(t, events, WebhookEvent{Kind: "issue_comment", Action: "created", Repository: "o/r", IssueNumber: 7, CommentBody: signComment(askClaimBody, "OTHER")})
	waitForLog(t, logs, "issue #7 instance OTHER asked who owns it; answering")
	waitForLog(t, logs, "issue #7 failed to respond to ownership ask: comment rejected")
}

// runDPausable starts an engine running issue #7 on runner until ctx ends, and
// returns once #7 was dispatched and a channel closed when Run returns.
func runDPausable(ctx context.Context, t *testing.T, w *Engine, runner *pausableRunner) <-chan struct{} {
	t.Helper()
	stopped := make(chan struct{})
	go func() {
		_ = w.Run(ctx)
		close(stopped)
	}()
	select {
	case <-runner.sessions:
	case <-time.After(runLoopWait):
		t.Fatal("issue #7 was not dispatched")
	}
	return stopped
}

// A pause whose run outlives the engine replies that the job is still
// stopping, rather than waiting forever on an agent that has not exited.
func TestRunDPauseRepliesWhenTheEngineStopsFirst(t *testing.T) {
	src := pausingSource([]Issue{{Number: 7, Title: "7", Repository: "o/r"}})
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	runner := &pausableRunner{checkout: t.TempDir(), sessions: make(chan Issue, 4), exit: make(chan struct{})}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: src, Runner: runDOutput{runner}, Out: logs, UI: &snapshotReporter{}, closureInterval: time.Hour, checkpointGit: (&recordingGit{}).run,
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := runDPausable(ctx, t, w, runner)
	t.Cleanup(func() {
		cancel()
		select {
		case <-runner.exit:
		default:
			close(runner.exit)
		}
		<-stopped
	})

	paused := make(chan error, 1)
	go func() { paused <- w.handleJobAction(t.Context(), jobAction{Action: "pause", Target: "o/r", Number: 7}) }()
	waitFor(t, "the job to start stopping", func() bool { return runDJobStatus(w, 7) == "stopping" })
	cancel()
	select {
	case err := <-paused:
		if err == nil || !strings.Contains(err.Error(), "job is still stopping") {
			t.Fatalf("pause error = %v, want the job reported still stopping", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("pause never replied after the engine stopped")
	}
}

// A pause that loses the race to the issue closing finds the run ended
// without a manual pause, and says so.
func TestRunDPauseReportsARunThatFinishedFirst(t *testing.T) {
	src := pausingSource([]Issue{{Number: 7, Title: "7", Repository: "o/r"}})
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	runner := &runDUnresumableRunner{sessions: make(chan Issue, 4), exit: make(chan struct{})}
	logs := &syncBuffer{}
	statePath := filepath.Join(t.TempDir(), "state.json")
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, UI: &snapshotReporter{}, closureInterval: time.Millisecond,
	}
	runEngine(t, w)
	t.Cleanup(func() {
		select {
		case <-runner.exit:
		default:
			close(runner.exit)
		}
	})
	select {
	case <-runner.sessions:
	case <-time.After(runLoopWait):
		t.Fatal("issue #7 was not dispatched")
	}

	src.mu.Lock()
	src.states[7] = OriginatingWorkState{IssueState: "closed"}
	src.mu.Unlock()
	waitForLog(t, logs, "issue #7 stopping agent:")
	paused := make(chan error, 1)
	go func() { paused <- w.handleJobAction(t.Context(), jobAction{Action: "pause", Target: "o/r", Number: 7}) }()
	waitFor(t, "the job to start stopping", func() bool { return runDJobStatus(w, 7) == "stopping" })
	close(runner.exit)
	select {
	case err := <-paused:
		if err == nil || !strings.Contains(err.Error(), "job finished before it could be paused") {
			t.Fatalf("pause error = %v, want the finished run reported", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("pause never replied")
	}
	state, err := loadWorkState(statePath)
	if err != nil || state[7].Status == "paused" {
		t.Fatalf("state = %+v, %v; want #7 not paused", state[7], err)
	}
}

// runDUnresumableRunner runs like pausableRunner but never reports a session,
// so a closure stops its run rather than being relayed into it.
type runDUnresumableRunner struct {
	sessions chan Issue
	exit     chan struct{}
}

func (*runDUnresumableRunner) AgentName() string { return "codex" }
func (r *runDUnresumableRunner) Run(ctx context.Context, issue Issue) error {
	r.sessions <- issue
	<-ctx.Done()
	<-r.exit
	return ctx.Err()
}

// A pause of a run that never announced a checkout checkpoints nothing, and
// does so with the real git runner when no override is set.
func TestRunDPauseWithoutACheckoutUsesTheDefaultGit(t *testing.T) {
	src := pausingSource([]Issue{{Number: 7, Title: "7", Repository: "o/r"}})
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	runner := &pausableRunner{sessions: make(chan Issue, 4), exit: make(chan struct{})}
	close(runner.exit)
	logs := &syncBuffer{}
	statePath := filepath.Join(t.TempDir(), "state.json")
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Hour,
	}
	runEngine(t, w)
	select {
	case <-runner.sessions:
	case <-time.After(runLoopWait):
		t.Fatal("issue #7 was not dispatched")
	}
	if err := w.handleJobAction(t.Context(), jobAction{Action: "pause", Target: "o/r", Number: 7}); err != nil {
		t.Fatalf("pause failed: %v\n%s", err, logs)
	}
	waitForPaused(t, statePath, 7, core.PausedManual)
	waitForLog(t, logs, "issue #7 paused from web UI; its agent has exited; checkpoint nothing to push: no checkout yet")
}

// A pause whose checkpoint finds nothing new to push logs the outcome alone.
func TestRunDPauseLogsACheckpointWithoutDetail(t *testing.T) {
	src := pausingSource([]Issue{{Number: 7, Title: "7", Repository: "o/r"}})
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	runner := &pausableRunner{checkout: t.TempDir(), sessions: make(chan Issue, 4), exit: make(chan struct{})}
	close(runner.exit)
	git := func(_ context.Context, _ string, args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "rev-parse --is-inside-work-tree":
			return "true", nil
		case "symbolic-ref --quiet --short HEAD":
			return "fix", nil
		case "rev-parse --abbrev-ref --symbolic-full-name @{upstream}":
			return "origin/fix", nil
		case "config branch.fix.remote":
			return "origin", nil
		case "symbolic-ref --quiet refs/remotes/origin/HEAD":
			return "refs/remotes/origin/main", nil
		case "ls-remote --heads origin refs/heads/fix":
			return "abc123\trefs/heads/fix", nil
		case "merge-base --is-ancestor abc123 HEAD", "status --porcelain":
			return "", nil
		case "rev-list --count abc123..HEAD":
			return "0", nil
		}
		return "", errors.New("unexpected git " + strings.Join(args, " "))
	}
	logs := &syncBuffer{}
	statePath := filepath.Join(t.TempDir(), "state.json")
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Hour, checkpointGit: git,
	}
	runEngine(t, w)
	select {
	case <-runner.sessions:
	case <-time.After(runLoopWait):
		t.Fatal("issue #7 was not dispatched")
	}
	if err := w.handleJobAction(t.Context(), jobAction{Action: "pause", Target: "o/r", Number: 7}); err != nil {
		t.Fatalf("pause failed: %v\n%s", err, logs)
	}
	waitForLog(t, logs, "issue #7 paused from web UI; its agent has exited; checkpoint nothing to push\n")
}

// A discussion job is only ever stopped; any other action is refused.
func TestRunDRefusesNonStopActionsOnDiscussions(t *testing.T) {
	target := "https://github.com/o/r/discussions"
	ds := &fakeDiscussionSource{batches: [][]Discussion{{{Number: 9, Title: "Q"}}}}
	r := &fakeRunner{release: make(chan struct{}), dispatched: make(chan int, 1)}
	w := &Engine{
		Repo: target, Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: &fakeSource{batches: [][]Issue{{}}}, Discussions: ds, Runner: r, Out: &syncBuffer{}, UI: &snapshotReporter{},
	}
	runEngine(t, w)
	select {
	case <-r.dispatched:
	case <-time.After(runLoopWait):
		t.Fatal("discussion was not dispatched")
	}
	job := waitForJob(t, w, 9, func(JobSnapshot) bool { return true })
	for _, action := range []string{"retry", "pause"} {
		err := w.handleJobAction(t.Context(), jobAction{Action: action, Target: job.Target, Number: 9})
		if err == nil || !strings.Contains(err.Error(), "discussion jobs can only be stopped") {
			t.Fatalf("%s error = %v, want it refused", action, err)
		}
	}
	close(r.release)
}

// Retrying a completed job whose models balance several primaries reruns it
// in a fresh session on a newly picked model, while stopping it is refused.
func TestRunDRetriesACompletedJobOnAFreshSession(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeSource{batches: [][]Issue{{{Number: 7}}}}
	runner := runDBalancedRunner{&finishingSessionRunner{agent: "codex", sessions: make(chan AgentSession, 4), finish: 1}}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, UI: &snapshotReporter{},
	}
	runEngine(t, w)
	waitForSession(t, runner.sessions)
	waitForWorkStatus(t, statePath, 7, "completed")
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "complete" })

	if err := w.handleJobAction(t.Context(), jobAction{Action: "stop", Target: "o/r", Number: 7}); err == nil || !strings.Contains(err.Error(), "job cannot be stopped while complete") {
		t.Fatalf("stop error = %v, want it refused", err)
	}
	if err := w.handleJobAction(t.Context(), jobAction{Action: "retry", Target: "o/r", Number: 7}); err != nil {
		t.Fatalf("retry failed: %v\n%s", err, logs)
	}
	rerun := waitForSession(t, runner.sessions)
	if rerun.Resume {
		t.Fatalf("rerun session = %+v, want a fresh session", rerun)
	}
	waitForLog(t, logs, "issue #7 retry requested from web UI; rerunning gh-fix")
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "active" })
}

// Clearing a paused job still answers when its project item cannot be reset
// or its state cannot be saved, and says why.
func TestRunDStopOfAPausedJobReportsStatusAndSaveFailures(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := manuallyPausedUnlisted(t, statePath)
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
	status := &runDStatuser{fail: map[string]bool{core.ProjectReadyState("", ""): true}}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src.fakePausingSource, Runner: runner, Status: status, Out: logs, UI: &snapshotReporter{}, closureInterval: time.Hour,
	}
	runEngine(t, w)
	pollTwice(t, w, src.fakeSource, logs)
	waitForPaused(t, statePath, 7, core.PausedManual)
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "paused" })

	runDBlockState(t, statePath)
	err := w.handleJobAction(t.Context(), jobAction{Action: "stop", Target: "o/r", Number: 7})
	if err == nil || !strings.Contains(err.Error(), "saving state") {
		t.Fatalf("stop error = %v, want the save failure reported", err)
	}
	waitForLog(t, logs, "issue #7 failed to reset project status: board unavailable")
	if err := w.handleJobAction(t.Context(), jobAction{Action: "stop", Target: "o/r", Number: 7}); err == nil || !strings.Contains(err.Error(), "job not found") {
		t.Fatalf("second stop error = %v, want the job card gone", err)
	}
}

// Retrying a paused job that the poll cannot requeue puts its pause back, and
// reports when the state cannot be saved. A balanced job's session is cleared
// for the retry but comes back with the pause.
func TestRunDRetryOfAnUnrequeuedPauseReportsASaveFailure(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := manuallyPausedUnlisted(t, statePath)
	runner := runDBalancedRunner{&finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src.fakePausingSource, Runner: runner, Out: logs, UI: &snapshotReporter{}, closureInterval: time.Hour,
	}
	runEngine(t, w)
	pollTwice(t, w, src.fakeSource, logs)
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "paused" })

	runDBlockState(t, statePath)
	err := w.handleJobAction(t.Context(), jobAction{Action: "retry", Target: "o/r", Number: 7})
	if err == nil || !strings.Contains(err.Error(), "saving state") {
		t.Fatalf("retry error = %v, want the save failure reported\n%s", err, logs)
	}
	waitForLog(t, logs, "issue #7 retry requested from web UI; clearing its pause and rerunning gh-fix")
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "paused" })
	select {
	case extra := <-runner.sessions:
		t.Fatalf("the unlisted paused job ran: %+v", extra)
	default:
	}
}

// Retrying a job on a manual project records a fix request for the poll to
// read it back, and reports when that request cannot be saved.
func TestRunDManualRetryReportsAFixRequestFailure(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := manuallyPausedUnlisted(t, statePath)
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Manual: core.NewManualTargets([]string{"o/r"}), Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, UI: &snapshotReporter{}, closureInterval: time.Hour,
	}
	blocked := fileBlockedPath(t, "fix-requests.json")
	w.fixesOnce.Do(func() { w.fixes = &fixRequests{path: blocked} })
	runEngine(t, w)
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "paused" })
	// Tracking the restored pause already failed to save; forget it so the
	// retry's own request is the one that has to be written.
	waitForLog(t, logs, "issue #7 could not be tracked")
	fixes := w.fixRequests()
	fixes.mu.Lock()
	fixes.items = nil
	fixes.mu.Unlock()

	if err := w.handleJobAction(t.Context(), jobAction{Action: "retry", Target: "o/r", Number: 7}); err == nil || !strings.Contains(err.Error(), "fix-requests.json") {
		t.Fatalf("retry error = %v, want the fix request failure reported\n%s", err, logs)
	}
	waitForPaused(t, statePath, 7, core.PausedManual)
	if job := waitForJob(t, w, 7, func(JobSnapshot) bool { return true }); job.Status != "paused" {
		t.Fatalf("job = %+v, want it still paused", job)
	}
}

// While a poll waits for a slot to dispatch queued work, a retry that needs a
// poll of its own is refused, a queued job cannot be retried at all, and
// pausing a queued job reports a state that cannot be saved.
func TestRunDJobActionsWhileAPollWaitsForASlot(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	saved := `{"o/r#8": {"status": "active", "sessionId": "session-8", "agent": "codex"}, "o/r#9": {"status": "paused", "sessionId": "session-9", "agent": "codex", "paused": {"kind": "manual"}}}`
	if err := os.WriteFile(statePath, []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}
	src := &fakeSource{batches: [][]Issue{{{Number: 7, Title: "7"}, {Number: 8, Title: "8"}}}}
	runner := &pausableRunner{sessions: make(chan Issue, 4), exit: make(chan struct{})}
	close(runner.exit)
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runDOutput{runner}, Out: logs, UI: &snapshotReporter{},
	}
	runEngine(t, w)
	if issue := <-runner.sessions; issue.Number != 7 {
		t.Fatalf("dispatched #%d first, want #7", issue.Number)
	}
	waitForLog(t, logs, "issue #8 queued")
	waitForJob(t, w, 9, func(job JobSnapshot) bool { return job.Status == "paused" })

	err := w.handleJobAction(t.Context(), jobAction{Action: "retry", Target: "o/r", Number: 9})
	if err == nil || !strings.Contains(err.Error(), "waits for a free slot") {
		t.Fatalf("retry of #9 error = %v, want it refused while the poll waits", err)
	}
	err = w.handleJobAction(t.Context(), jobAction{Action: "retry", Target: "o/r", Number: 8})
	if err == nil || !strings.Contains(err.Error(), "job cannot be retried while queued") {
		t.Fatalf("retry of #8 error = %v, want it refused while queued", err)
	}

	runDBlockState(t, statePath)
	err = w.handleJobAction(t.Context(), jobAction{Action: "pause", Target: "o/r", Number: 8})
	if err == nil || !strings.Contains(err.Error(), "saving state") {
		t.Fatalf("pause of #8 error = %v, want the save failure reported", err)
	}
	waitForJob(t, w, 8, func(job JobSnapshot) bool { return job.Status == "paused" })
}

// A job still preparing its reused clone has no run to cancel yet, so a stop
// or a retry of it is refused rather than reported as done.
func TestRunDStopAndRetryRefuseAJobStillPreparingItsClone(t *testing.T) {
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
	preparing := make(chan struct{}, 1)
	release := make(chan struct{})
	git := func(ctx context.Context, _ string, args ...string) (string, error) {
		select {
		case preparing <- struct{}{}:
		default:
		}
		select {
		case <-release:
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
	runner := &fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 1)}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Target: "o/r"}}}}, Runner: runDOutput{runner}, Out: logs, UI: &snapshotReporter{},
		checkpointGit: git,
	}
	w.SetTempDirs([]string{root})
	runEngine(t, w)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	select {
	case <-preparing:
	case <-time.After(runLoopWait):
		t.Fatal("the reused clone was never prepared")
	}
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "active" })
	for _, action := range []string{"stop", "retry"} {
		if err := w.handleJobAction(t.Context(), jobAction{Action: action, Target: "o/r", Number: 7}); err == nil || !strings.Contains(err.Error(), "job is not running") {
			t.Fatalf("%s error = %v, want it refused", action, err)
		}
	}
	close(release)
	if session := waitForSession(t, runner.sessions); session.CheckoutDirectory != clone {
		t.Fatalf("session = %+v, want the job to run in its reused clone", session)
	}
}

// runDSessionRunner is a session runner that names its agent.
type runDSessionRunner interface {
	AgentRunner
	SessionAgentRunner
	AgentName() string
}

// runDOutput lets a session runner run under a UI reporter, which launches
// sessions through RunSessionWithOutput.
type runDOutput struct{ runDSessionRunner }

func (r runDOutput) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}

func (r runDBalancedRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}
