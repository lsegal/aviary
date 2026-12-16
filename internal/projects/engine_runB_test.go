package projects

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/scheduler"
)

// runBWriteState saves work as the engine's state file at path.
func runBWriteState(t *testing.T, path string, work map[string]workState) {
	t.Helper()
	raw, err := json.Marshal(work)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// runBStatuser records every status it is asked to set and fails each one
// named in fail.
type runBStatuser struct {
	mu       sync.Mutex
	statuses []string
	fail     string
}

func (s *runBStatuser) SetIssueStatus(_ context.Context, _ string, _ Issue, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses = append(s.statuses, status)
	if status == s.fail {
		return errors.New("project board unavailable")
	}
	return nil
}

func (s *runBStatuser) set(status string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, got := range s.statuses {
		if got == status {
			return true
		}
	}
	return false
}

// runBStateSource lists issues from its fakeSource and answers each issue's
// work state from states, failing the numbers in errs.
type runBStateSource struct {
	*fakeSource
	mu     sync.Mutex
	states map[int]OriginatingWorkState
	errs   map[int]bool
	reads  map[int]int
}

func runBSource(batches ...[]Issue) *runBStateSource {
	return &runBStateSource{fakeSource: &fakeSource{batches: batches}, states: map[int]OriginatingWorkState{}, errs: map[int]bool{}, reads: map[int]int{}}
}

func (s *runBStateSource) OriginatingWorkState(_ context.Context, _ string, number int) (OriginatingWorkState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads[number]++
	if s.errs[number] {
		return OriginatingWorkState{}, errors.New("read failed")
	}
	return s.states[number], nil
}

func (s *runBStateSource) setState(number int, state OriginatingWorkState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[number] = state
}

func (s *runBStateSource) readCount(number int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads[number]
}

func TestRunBRejectsInvalidConfiguration(t *testing.T) {
	corrupt := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(corrupt, []byte(`{"o/r#7": 5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	badFailed := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(badFailed, []byte(`{"o/r#abc": {"status": "failed"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		w    *Engine
		want string
	}{
		{"no targets", &Engine{Interval: time.Hour, Concurrency: 1}, "at least one target is required"},
		{"invalid target", &Engine{Targets: []string{"not-a-repo"}, Interval: time.Hour, Concurrency: 1}, "target must be OWNER/REPO or a GitHub repository/project URL"},
		{"zero interval", &Engine{Repo: "o/r", Concurrency: 1}, "interval must be positive"},
		{"zero concurrency", &Engine{Repo: "o/r", Interval: time.Hour}, "concurrency must be positive"},
		{"unreadable state", &Engine{Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: corrupt, Issues: &fakeSource{batches: [][]Issue{{}}}, Runner: &fakeRunner{}}, `decode state issue "o/r#7": json: cannot unmarshal number into Go value of type bool`},
		{"failed work naming no issue", &Engine{Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: badFailed, Issues: &fakeSource{batches: [][]Issue{{}}}, Runner: &fakeRunner{}}, `invalid failed work key "o/r#abc": strconv.Atoi: parsing "abc": invalid syntax`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.w.Run(t.Context())
			if err == nil {
				t.Fatal("Run accepted an invalid configuration")
			}
			if err.Error() != test.want {
				t.Fatalf("Run error = %q, want %q", err, test.want)
			}
		})
	}
}

// A run without an output writer logs to io.Discard instead of failing.
func TestRunBDiscardsLogsWithoutAnOutput(t *testing.T) {
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: &fakeSource{batches: [][]Issue{{}}}, Runner: &fakeRunner{release: make(chan struct{})},
	}
	runEngine(t, w)
	if w.Out != io.Discard {
		t.Fatalf("Out = %v, want io.Discard", w.Out)
	}
}

// runBCountingReporter counts the snapshots that reach the UI.
type runBCountingReporter struct{ snapshotReporter }

func (r *runBCountingReporter) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.snapshots)
}

// Two publishes can overlap; the one that read the jobs first but reaches the
// store last is dropped, so it never replaces the newer snapshot (issue
// #1501). The published snapshot also carries the webhook and GitHub session
// readings.
func TestRunBPublishDropsASnapshotOvertakenByANewerOne(t *testing.T) {
	reporter := &runBCountingReporter{}
	var sessionCalls, quotaReads atomic.Int32
	var webhookCalls atomic.Int32
	held := make(chan struct{})
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: filepath.Join(t.TempDir(), "state.json"),
		Issues: &fakeSource{batches: [][]Issue{{}}}, Runner: &fakeRunner{release: make(chan struct{})}, Out: &syncBuffer{},
		UI: reporter, UseWebhooks: true, Events: make(chan WebhookEvent),
		WebhookOnline: func() bool { webhookCalls.Add(1); return false },
		// Every quota reading differs, so the quota refresher keeps
		// publishing from its own goroutine beside the run loop.
		Quota: func(context.Context) map[string]string {
			return map[string]string{"codex": strconv.Itoa(int(quotaReads.Add(1)))}
		},
		GitHubSession: func() core.GitHubSession {
			if sessionCalls.Add(1) != 1 {
				return core.GitHubSession{SignedOut: true, URL: "https://github.com/login"}
			}
			// Hold the first publish between reading the jobs and storing
			// its snapshot until the other goroutine has stored two more:
			// the second of them read the jobs after the held one did.
			start := reporter.count()
			eventually(func() bool { return reporter.count() >= start+2 })
			close(held)
			return core.GitHubSession{URL: "held"}
		},
	}
	w.quotas.interval = time.Millisecond
	stop := startEngine(t, w)
	select {
	case <-held:
	case <-time.After(runLoopWait):
		t.Fatal("no publish was held")
	}
	waitFor(t, "publishes after the held one", func() bool { return sessionCalls.Load() >= 10 })
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	snapshot := w.published.Load()
	if snapshot == nil || !snapshot.GitHub.SignedOut || snapshot.WebhookOnline || !snapshot.UseWebhooks {
		t.Fatalf("published snapshot = %+v", snapshot)
	}
	if webhookCalls.Load() == 0 {
		t.Fatal("publish never asked whether webhooks are online")
	}
	reporter.mu.Lock()
	defer reporter.mu.Unlock()
	for _, reported := range reporter.snapshots {
		if reported.GitHub.URL == "held" {
			t.Fatal("the overtaken snapshot reached the UI")
		}
	}
}

// runBOutputRunner is pausableRunner for an engine with a UI, which launches
// sessions with their output.
type runBOutputRunner struct{ *pausableRunner }

func (r runBOutputRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}

// startRunBQueuedEngine runs #7 in the only slot while #8, owned from an
// earlier run, waits in the queue for it.
func startRunBQueuedEngine(t *testing.T) (*Engine, *pausableRunner, *syncBuffer, func() error) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	runBWriteState(t, statePath, map[string]workState{"o/r#8": {Status: "active", SessionID: "session-8", Agent: "codex"}})
	runner := &pausableRunner{sessions: make(chan Issue, 4), exit: make(chan struct{})}
	close(runner.exit)
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "7"}, {Number: 8, Title: "8"}}}}, Runner: runBOutputRunner{runner}, Out: logs, UI: &snapshotReporter{},
	}
	stop := startEngine(t, w)
	select {
	case issue := <-runner.sessions:
		if issue.Number != 7 {
			t.Fatalf("dispatched #%d first, want #7", issue.Number)
		}
	case <-time.After(runLoopWait):
		t.Fatalf("#7 was never dispatched:\n%s", logs)
	}
	waitForLog(t, logs, "issue #8 queued")
	return w, runner, logs, stop
}

// While a dispatch waits for a slot, the run loop still answers scheduled
// runs, queued merges, and settings changes; raising the job slots starts
// the waiting issue at once (issue #771).
func TestRunBQueuedIssueServesRequestsWhileWaitingForASlot(t *testing.T) {
	w, runner, logs, _ := startRunBQueuedEngine(t)

	taskCtx, cancelTask := context.WithCancel(context.Background())
	taskDone := make(chan error, 1)
	fire := time.Unix(1_800_000_000, 0)
	go func() {
		_, err := w.runProjectTask(taskCtx, scheduler.ProjectRun{TaskID: "bot/triage", Name: "triage", Project: "o/r", Prompt: "Triage", Fire: fire}, "o/r", AgentSession{})
		taskDone <- err
	}()
	t.Cleanup(func() {
		cancelTask()
		<-taskDone
	})
	waitForLog(t, logs, "scheduled run o/r#1800000000 queued for schedule bot/triage")
	scheduled := waitForJob(t, w, 1800000000, func(job JobSnapshot) bool { return job.Kind == core.JobKindSchedule })
	if scheduled.Status != "queued" {
		t.Fatalf("scheduled run = %+v, want it queued behind the busy slot", scheduled)
	}

	outcomes := queueJob(t, w, SkillSafeMerge, 1201)
	if len(outcomes) != 1 || !outcomes[0].Queued {
		t.Fatalf("queue outcomes = %+v", outcomes)
	}
	waitForJob(t, w, 1201, func(job JobSnapshot) bool { return job.Kind == core.JobKindMerge && job.Status == "queued" })

	ctx, cancel := context.WithTimeout(context.Background(), runLoopWait)
	defer cancel()
	// A settings change wakes the merge queue, which republishes the board
	// while #8 still waits.
	reporter := w.UI.(*snapshotReporter)
	reporter.mu.Lock()
	before := len(reporter.snapshots)
	reporter.mu.Unlock()
	on := true
	if settings, err := w.ApplySettings(ctx, SettingsUpdate{NoChangelog: &on}); err != nil || !settings.NoChangelog {
		t.Fatalf("turning on no_changelog = %+v, %v", settings, err)
	}
	waitFor(t, "the merge queue to republish after the settings change", func() bool {
		reporter.mu.Lock()
		defer reporter.mu.Unlock()
		return len(reporter.snapshots) > before
	})
	two := 2
	settings, err := w.ApplySettings(ctx, SettingsUpdate{Concurrency: &two})
	if err != nil || settings.Concurrency != 2 {
		t.Fatalf("raising the job slots = %+v, %v", settings, err)
	}
	select {
	case issue := <-runner.sessions:
		if issue.Number != 8 {
			t.Fatalf("the freed slot went to #%d, want the waiting #8", issue.Number)
		}
	case <-time.After(runLoopWait):
		t.Fatalf("raising the job slots did not start the waiting #8:\n%s", logs)
	}
}

// Shutting down while a dispatch waits for a slot gives up the wait and
// returns cleanly, leaving the queued issue's work to resume next time.
func TestRunBQueuedIssueGivesUpItsWaitOnShutdown(t *testing.T) {
	w, _, logs, stop := startRunBQueuedEngine(t)
	if err := stop(); err != nil {
		t.Fatalf("Run = %v, want a clean shutdown:\n%s", err, logs)
	}
	state, err := loadWorkState(w.StatePath)
	if err != nil || state[8].Status != "active" || state[8].SessionID != "session-8" {
		t.Fatalf("queued #8 after shutdown = %+v, %v", state[8], err)
	}
}

// runBBalancedRunner balances every job across two primaries, assigning
// codex/gpt-5 each time, and runs each session until it is cancelled.
type runBBalancedRunner struct {
	mu       sync.Mutex
	assigned int
	sessions chan AgentSession
}

func (r *runBBalancedRunner) AgentName() string                { return "codex" }
func (r *runBBalancedRunner) Run(context.Context, Issue) error { return nil }
func (r *runBBalancedRunner) Balanced(string, string) bool     { return true }

func (r *runBBalancedRunner) AssignAgent(string, string) (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.assigned++
	return "codex/gpt-5", "round_robin 2/2"
}

func (r *runBBalancedRunner) assignments() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.assigned
}

func (r *runBBalancedRunner) RunSession(ctx context.Context, _ Issue, session AgentSession, _ func(AgentSession)) error {
	r.sessions <- session
	<-ctx.Done()
	return nil
}

// A pull request closed unmerged while its issue is open restarts the run in
// a fresh session on a newly balanced model, recorded in the work state and
// the job (issue #2718).
func TestRunBRestartsARejectedRunOnANewlyAssignedModel(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}}
	src.state = OriginatingWorkState{IssueState: "OPEN", PullRequests: []PullRequestWorkState{{Number: 9, State: "OPEN"}}}
	runner := &runBBalancedRunner{sessions: make(chan AgentSession, 4)}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	first := waitForSession(t, runner.sessions)
	src.mu.Lock()
	src.state = OriginatingWorkState{IssueState: "OPEN", PullRequests: []PullRequestWorkState{{Number: 9, State: "CLOSED"}}}
	src.mu.Unlock()
	fresh := waitForSession(t, runner.sessions)
	if fresh.Resume || fresh.Agent != "codex/gpt-5" || !strings.Contains(fresh.Update, "Pull request #9 for issue #7 was closed without merging") {
		t.Fatalf("restart session = %+v (first %+v)", fresh, first)
	}
	if runner.assignments() < 2 {
		t.Fatalf("the restart did not pick its model again: %d assignments", runner.assignments())
	}
	waitForLog(t, logs, "issue #7 restarting on a newly assigned model for a fresh attempt")
	waitForLog(t, logs, "o/r#7 assigned codex/gpt-5 (round_robin 2/2)")
	waitForWorkState(t, statePath, "the restart's assignment", func(state map[int]workState) bool {
		return state[7].Status == "active" && state[7].Agent == "codex/gpt-5" && state[7].Assignment == "assigned codex/gpt-5 (round_robin 2/2)"
	})
}

// A manual pause whose issue closed is finished even though the project
// board cannot be updated; the failure is only logged.
func TestRunBFinishesAClosedManualPauseDespiteAStatusError(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	runBWriteState(t, statePath, map[string]workState{"o/r#7": {Status: "paused", SessionID: "session-7", Agent: "codex", Paused: &core.PausedWork{Kind: core.PausedManual}}})
	src := runBSource([]Issue{})
	src.setState(7, OriginatingWorkState{IssueState: "closed"})
	statuses := &runBStatuser{fail: "Done"}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: &fakeRunner{release: make(chan struct{})}, Out: logs, Status: statuses,
	}
	runEngine(t, w)

	waitForWorkStatus(t, statePath, 7, "completed")
	waitForLog(t, logs, "issue #7 unpaused: issue #7 was closed; its paused work is finished")
	waitForLog(t, logs, "issue #7 failed to update project status: project board unavailable")
	if !statuses.set("Done") {
		t.Fatal("the finished pause never asked for Done")
	}
}

// A job that failed in this run and whose pull request merges later is
// counted as completed instead of failed, its merge is recorded in usage,
// and a project board error is only logged (issues #685 and #787).
func TestRunBCompletesAFailedJobWhenItsPullRequestMerges(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := runBSource([]Issue{{Number: 7, Repository: "o/r"}}, []Issue{})
	src.setState(7, OriginatingWorkState{IssueState: "open", PullRequests: []PullRequestWorkState{{Number: 15, State: "open"}}})
	statuses := &runBStatuser{fail: "Done"}
	var usageMu sync.Mutex
	var usage []domain.UsageRecord
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: teardownFailingRunner{runs: make(chan int, 4)}, Out: logs, Status: statuses, UI: &snapshotReporter{},
		closureInterval: time.Millisecond,
		RecordUsage: func(record domain.UsageRecord) {
			usageMu.Lock()
			defer usageMu.Unlock()
			usage = append(usage, record)
		},
	}
	runEngine(t, w)

	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "failed" })
	// The failed work is read back by later polls that no longer list it.
	before := src.readCount(7)
	waitFor(t, "failed #7 read back", func() bool { return src.readCount(7) > before+1 })

	src.setState(7, OriginatingWorkState{IssueState: "closed", PullRequests: []PullRequestWorkState{{Number: 15, State: "closed", Merged: true, MergedAt: time.Now(), Additions: 12, Deletions: 3}}})
	waitForJob(t, w, 7, func(job JobSnapshot) bool { return job.Status == "complete" })
	waitForWorkStatus(t, statePath, 7, "completed")
	waitForLog(t, logs, "issue #7 failed run reconciled: pull request #15 merged and closed the issue; its job is done")
	waitForLog(t, logs, "issue #7 failed to update project status: project board unavailable")
	snapshot := w.published.Load()
	if snapshot.Failed != 0 || snapshot.Completed != 1 {
		t.Fatalf("counts after the merge: failed %d, completed %d", snapshot.Failed, snapshot.Completed)
	}
	usageMu.Lock()
	defer usageMu.Unlock()
	var merged *domain.ProjectUsage
	for _, record := range usage {
		if record.Project != nil && record.Project.Outcome == domain.ProjectOutcomeMerged {
			merged = record.Project
		}
	}
	if merged == nil || merged.Issue != "o/r#7" || merged.Additions != 12 || merged.Deletions != 3 {
		t.Fatalf("merge usage = %+v (all %+v)", merged, usage)
	}
}

// Work paused on its open blocker resumes as soon as the blocker has an open
// pull request to stack on.
func TestRunBResumesABlockedPauseOnItsBlockersPullRequest(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	runBWriteState(t, statePath, map[string]workState{"o/r#7": {Status: "paused", SessionID: "session-7", Agent: "claude", Paused: &core.PausedWork{Kind: core.PausedBlocked, WaitingOn: []string{"#12"}}}})
	// #12 has the open pull request #14.
	src := pausingSource(blockedOn12("open"))
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4)}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs,
	}
	runEngine(t, w)

	waitForSession(t, runner.sessions)
	waitForLog(t, logs, "issue #7 depends on #12 (open); stacking it on pull request #14")
	waitForWorkStatus(t, statePath, 7, "active")
}

// A direct mention on a paused job goes to the Code Loop agent, and the job
// stays paused.
func TestRunBRoutesAMentionOnAPausedJob(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	runBWriteState(t, statePath, map[string]workState{"o/r#7": {Status: "paused", SessionID: "session-7", Agent: "codex", Paused: &core.PausedWork{Kind: core.PausedManual}}})
	src := &fakeSource{batches: [][]Issue{{{Number: 7}}}}
	runner := &fakeRunner{release: make(chan struct{}), dispatched: make(chan int, 4)}
	comments := newFakeCommentClient()
	mentions := newFakeMentionSource()
	prompts := make(chan string, 4)
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Identity: "SELF", AllowedCommenters: []string{"lsegal"},
		Comments: comments, Mentions: mentions, Out: logs,
		RouteMention: func(_ context.Context, prompt string) error {
			prompts <- prompt
			return nil
		},
	}
	runEngine(t, w)
	waitForLog(t, logs, "issue #7 paused: paused by owner")

	body := "Please revisit this @/aviary:SELF"
	comments.inject("o/r", 7, Comment{Body: body, Author: "lsegal", CreatedAt: time.Now()})
	mentions.add("o/r", RecentComment{ID: 42, Number: 7, Body: body, Author: "lsegal", UpdatedAt: time.Now()})
	select {
	case prompt := <-prompts:
		if !strings.Contains(prompt, "issuecomment-42") {
			t.Fatalf("prompt = %q", prompt)
		}
	case n := <-runner.dispatched:
		t.Fatalf("a mention on paused work dispatched #%d", n)
	case <-time.After(runLoopWait):
		t.Fatalf("the mention never reached the Code Loop agent:\n%s", logs)
	}
	waitForLog(t, logs, "issue #7 direct mention of instance SELF on its paused job sent to the Code Loop agent")
	waitForScans(t, mentions, 3)
	select {
	case n := <-runner.dispatched:
		t.Fatalf("a routed mention dispatched paused #%d", n)
	default:
	}
	waitForPaused(t, statePath, 7, core.PausedManual)
}

// Completed work whose pull request is closed without merging while the
// issue is still open starts a fresh attempt.
func TestRunBRestartsCompletedWorkWhosePullRequestWasRejected(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	src := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7}}}}}
	// Closed behind a merged pull request, as a finished run leaves it; the
	// listing still returns the issue, as GitHub's index lags.
	src.state = OriginatingWorkState{IssueState: "closed", PullRequests: []PullRequestWorkState{{Number: 8, State: "closed", Merged: true}}}
	runner := &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4), finish: 1}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: runner, Out: logs, closureInterval: time.Millisecond,
	}
	runEngine(t, w)

	waitForSession(t, runner.sessions)
	waitForWorkStatus(t, statePath, 7, "completed")
	src.mu.Lock()
	src.state = OriginatingWorkState{IssueState: "open", PullRequests: []PullRequestWorkState{{Number: 8, State: "closed"}}}
	src.mu.Unlock()
	restarted := waitForSession(t, runner.sessions)
	if !strings.Contains(restarted.Update, "Pull request #8 for issue #7 was closed without merging") {
		t.Fatalf("the restart was not told why: %+v", restarted)
	}
	waitForLog(t, logs, "issue #7 restarting completed work: pull request #8 was closed without merging while the issue is still open; starting a fresh attempt")
}

// Read-backs of paused and failed work the poll no longer lists skip records
// whose keys name no issue and ones whose state cannot be read, leaving them
// as they were.
func TestRunBReadBacksSkipInvalidKeysAndUnreadableWork(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	manual := &core.PausedWork{Kind: core.PausedManual}
	runBWriteState(t, statePath, map[string]workState{
		"o/r#abc": {Status: "paused", Paused: manual},
		"o/r#8":   {Status: "paused", SessionID: "session-8", Agent: "codex", Paused: manual},
		"o/r#0":   {Status: "failed"},
		"o/r#9":   {Status: "failed"},
	})
	src := runBSource([]Issue{})
	src.errs[8], src.errs[9] = true, true
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: 5 * time.Millisecond, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: &fakeRunner{release: make(chan struct{})}, Out: logs,
	}
	runEngine(t, w)

	waitFor(t, "unreadable work read back on several polls", func() bool { return src.readCount(8) >= 3 && src.readCount(9) >= 3 })
	if reads := src.readCount(0); reads != 0 {
		t.Fatalf("a key naming no issue was read back %d times", reads)
	}
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]workState
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["o/r#8"].Status != "paused" || saved["o/r#9"].Status != "failed" || saved["o/r#abc"].Status != "paused" || saved["o/r#0"].Status != "failed" {
		t.Fatalf("skipped work changed: %+v", saved)
	}
}
