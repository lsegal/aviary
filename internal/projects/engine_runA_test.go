package projects

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// runAWaitDone waits for done to close, failing the test after a generous
// deadline.
func runAWaitDone(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(runLoopWait):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// runAChecker is a WorkClosureChecker answering from a function.
type runAChecker struct {
	read func(ctx context.Context, repo string, number int) (OriginatingWorkState, error)
}

func (c runAChecker) OriginatingWorkState(ctx context.Context, repo string, number int) (OriginatingWorkState, error) {
	return c.read(ctx, repo, number)
}

func TestRunAFreshAgentSessionAssignsIDOnlyWhenTheAgentTakesOne(t *testing.T) {
	// An agent no CLI provider defines is handed a generated ID.
	fresh := freshAgentSession("runa-unknown-agent", "do it")
	if fresh.Agent != "runa-unknown-agent" || fresh.Update != "do it" {
		t.Fatalf("fresh = %+v, want the agent and instruction kept", fresh)
	}
	if len(fresh.ID) != 36 || strings.Count(fresh.ID, "-") != 4 {
		t.Fatalf("fresh.ID = %q, want a generated UUID", fresh.ID)
	}
	if other := freshAgentSession("runa-unknown-agent", "do it"); other.ID == fresh.ID {
		t.Fatalf("two fresh sessions share ID %q", fresh.ID)
	}
}

func TestRunAAcquireSlotServicesSettingsWhileWaiting(t *testing.T) {
	w := &Engine{Concurrency: 1, Out: io.Discard}
	sem := newConcurrencySemaphore(1)
	if !sem.tryAcquire("o/r") {
		t.Fatal("the only slot should be free")
	}
	acquired := make(chan error, 1)
	go func() { acquired <- w.acquireSlot(context.Background(), sem, "o/r") }()
	two := 2
	request := settingsRequest{update: SettingsUpdate{Concurrency: &two}, done: make(chan settingsResult, 1)}
	// The request channel is unbuffered, so this send only completes once the
	// waiting acquireSlot takes it.
	select {
	case w.settingsRequestsChan() <- request:
	case <-time.After(runLoopWait):
		t.Fatal("acquireSlot never serviced the settings request")
	}
	result := <-request.done
	if result.err != nil {
		t.Fatalf("settings result error = %v", result.err)
	}
	select {
	case err := <-acquired:
		if err != nil {
			t.Fatalf("acquireSlot = %v, want the slot the raised limit freed", err)
		}
	case <-time.After(runLoopWait):
		t.Fatal("acquireSlot did not take the slot the raised limit freed")
	}
	if w.Concurrency != 2 || sem.globalLimit() != 2 {
		t.Fatalf("concurrency = %d, limit = %d, want both raised to 2", w.Concurrency, sem.globalLimit())
	}
}

func TestRunABeginNegotiationRefusesASecondHandshake(t *testing.T) {
	w := &Engine{}
	if !w.beginNegotiation("o/r#1") {
		t.Fatal("the first handshake should be reserved")
	}
	if w.beginNegotiation("o/r#1") {
		t.Fatal("a second handshake for the same issue must be refused")
	}
	if !w.beginNegotiation("o/r#2") {
		t.Fatal("another issue's handshake should be reserved")
	}
	w.endNegotiation("o/r#1")
	if !w.beginNegotiation("o/r#1") {
		t.Fatal("a handshake should be reservable again once the first ended")
	}
}

func TestRunAPeriodicReapStandsDownWhenClaimsCannotBeRead(t *testing.T) {
	comments := newFakeCommentClient()
	comments.listErr = errors.New("list down")
	logs := &syncBuffer{}
	w := &Engine{Comments: comments, Identity: "SELF", Out: logs, ownershipWait: func(context.Context) bool {
		t.Error("a periodic reap that cannot read claims must not negotiate")
		return true
	}}
	issue := Issue{Number: 4, Repository: "o/r", Target: "o/r"}
	seen := map[string]bool{}
	result, full := w.negotiateContestedIssuesWithin(context.Background(), []pendingIssue{{issue: issue, contested: true}}, contestedReap{seen: seen, room: 1})
	w.awaitNegotiations()
	if len(result) != 0 || full {
		t.Fatalf("result = %+v, full = %v; want the issue left for a later poll", result, full)
	}
	if !seen["o/r#4"] {
		t.Fatal("the issue should stay seen so the next poll treats it as contested")
	}
	if !strings.Contains(logs.String(), "issue #4 reap check failed: list down") {
		t.Fatalf("log = %q, want the failed reap check", logs)
	}
	if comments.posts != 0 {
		t.Fatalf("posts = %d, want none", comments.posts)
	}
}

func runARescindedComments() *fakeCommentClient {
	comments := newFakeCommentClient()
	now := time.Now()
	comments.inject("o/r", 1, Comment{Body: signComment(startingClaimBody, "OTHER"), CreatedAt: now})
	comments.inject("o/r", 1, Comment{Body: signComment(stoppingClaimBody, "OTHER"), CreatedAt: now})
	return comments
}

func TestRunARescindedWorkWaitsForAFreeSlot(t *testing.T) {
	comments := runARescindedComments()
	logs := &syncBuffer{}
	w := &Engine{Comments: comments, Identity: "SELF", Out: logs}
	seen := map[string]bool{}
	pending := []pendingIssue{{issue: Issue{Number: 1, Repository: "o/r", Target: "o/r"}, contested: true}}
	result, full := w.negotiateContestedIssuesWithin(context.Background(), pending, contestedReap{seen: seen, room: 0})
	if len(result) != 0 || !full {
		t.Fatalf("result = %+v, full = %v; want the rescinded issue left for lack of room", result, full)
	}
	if !strings.Contains(logs.String(), "issue #1 not claimed: every agent slot is busy") {
		t.Fatalf("log = %q, want the capacity message", logs)
	}
	if comments.posts != 0 || !seen["o/r#1"] {
		t.Fatalf("posts = %d, seen = %v; want no claim and the issue kept seen", comments.posts, seen)
	}
}

func TestRunARescindedWorkClaimFailureIsLogged(t *testing.T) {
	comments := runARescindedComments()
	comments.postErr = errors.New("post down")
	logs := &syncBuffer{}
	w := &Engine{Comments: comments, Identity: "SELF", Out: logs}
	pending := []pendingIssue{{issue: Issue{Number: 1, Repository: "o/r", Target: "o/r"}, contested: true}}
	result, full := w.negotiateContestedIssuesWithin(context.Background(), pending, contestedReap{seen: map[string]bool{}, room: 1})
	if len(result) != 0 || full {
		t.Fatalf("result = %+v, full = %v; want the issue dropped after the failed claim", result, full)
	}
	if !strings.Contains(logs.String(), "issue #1 ownership was rescinded but claiming it failed: post down") {
		t.Fatalf("log = %q, want the failed claim", logs)
	}
}

// Two candidates for the same issue in one reap start one handshake: the
// second finds the first's negotiation already reserved.
func TestRunADuplicateContestedIssueNegotiatesOnce(t *testing.T) {
	comments := newFakeCommentClient()
	logs := &syncBuffer{}
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	arrived := make(chan struct{})
	checker := runAChecker{read: func(context.Context, string, int) (OriginatingWorkState, error) {
		mu.Lock()
		calls++
		if calls == 2 {
			close(arrived)
		}
		mu.Unlock()
		// Hold both reap goroutines here until each has passed the in-flight
		// check, so both reach beginNegotiation.
		select {
		case <-arrived:
		case <-time.After(runLoopWait):
		}
		return OriginatingWorkState{}, nil
	}}
	w := &Engine{Comments: comments, Identity: "SELF", Out: logs, ownershipWait: func(context.Context) bool {
		<-release
		return true
	}}
	issue := Issue{Number: 6, Repository: "o/r", Target: "o/r"}
	pending := []pendingIssue{{issue: issue, contested: true}, {issue: issue, contested: true}}
	result, full := w.negotiateContestedIssuesWithin(context.Background(), pending, contestedReap{checker: checker, seen: map[string]bool{}, room: 2})
	if len(result) != 0 || full {
		t.Fatalf("result = %+v, full = %v; want both left to the background handshake", result, full)
	}
	if !w.negotiationInFlight("o/r#6") {
		t.Fatal("one handshake should be in flight")
	}
	close(release)
	w.awaitNegotiations()
	if got := strings.Count(logs.String(), "issue #6 negotiating ownership in the background"); got != 1 {
		t.Fatalf("background negotiations = %d, want 1:\n%s", got, logs)
	}
	posted, _ := comments.ListComments(context.Background(), "o/r", 6)
	asks := 0
	for _, comment := range posted {
		if kind, _, ok := parseClaim(comment.Body); ok && kind == claimAsking {
			asks++
		}
	}
	if asks != 1 {
		t.Fatalf("asks = %d, want one: %+v", asks, posted)
	}
}

// runADiscussions lists discussions per target, failing for targets in fail.
type runADiscussions struct {
	lists map[string][]Discussion
	fail  map[string]error
}

func (d runADiscussions) ListUnansweredDiscussions(_ context.Context, target string) ([]Discussion, error) {
	if err := d.fail[target]; err != nil {
		return nil, err
	}
	return d.lists[target], nil
}

func TestRunAPollDiscussionsSkipsFailedInFlightAndFullTargets(t *testing.T) {
	broken := "https://github.com/o/broken/discussions"
	busy := "https://github.com/o/busy/discussions"
	logs := &syncBuffer{}
	w := &Engine{Out: logs, Discussions: runADiscussions{
		lists: map[string][]Discussion{busy: {{Number: 1, Title: "running"}, {Number: 2, Title: "waiting"}}},
		fail:  map[string]error{broken: errors.New("graphql down")},
	}}
	sem := newConcurrencySemaphore(4)
	sem.setProjectLimits(map[string]int{busy: 1})
	if !sem.tryAcquire(busy) {
		t.Fatal("busy should have a free slot")
	}
	runningKey, waitingKey := discussionWorkKey(busy, 1), discussionWorkKey(busy, 2)
	active := map[string]string{runningKey: "discussion"}
	var wg sync.WaitGroup
	var workMu sync.Mutex
	ran := false
	w.pollDiscussions(context.Background(), 3, []string{broken, busy}, discussionDispatch{
		sem: sem, wg: &wg, workMu: &workMu, active: active,
		run: func(context.Context, Issue) error { ran = true; return nil },
	})
	wg.Wait()
	if ran {
		t.Fatal("no discussion should have run")
	}
	out := logs.String()
	if !strings.Contains(out, "poll #3 failed while listing discussions for "+broken+": graphql down") {
		t.Fatalf("log = %q, want the listing failure", out)
	}
	if !strings.Contains(out, "discussion #2 not dispatched yet: it waits for a free slot in "+busy+" (1/1 running)") {
		t.Fatalf("log = %q, want the full project message", out)
	}
	if strings.Contains(out, "discussion #1") {
		t.Fatalf("log = %q, want the in-flight discussion skipped silently", out)
	}
	if _, ok := active[runningKey]; !ok {
		t.Fatal("the in-flight discussion must keep its claim")
	}
	if _, ok := active[waitingKey]; ok {
		t.Fatal("the discussion held back by its project limit must hand back its claim")
	}
}

func TestRunAWatchLogsAFailedInitialClosureCheck(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs, closureInterval: time.Hour}
	ctx, cancel := context.WithCancelCause(context.Background())
	checker := runAChecker{read: func(context.Context, string, int) (OriginatingWorkState, error) {
		return OriginatingWorkState{}, errors.New("state down")
	}}
	ready, done := make(chan struct{}), make(chan struct{})
	observed := false
	go func() {
		defer close(done)
		w.watchForIssueUpdates(ctx, Issue{Number: 2, Target: "o/r"}, issueWatch{checker: checker, observed: func(OriginatingWorkState) { observed = true }}, cancel, ready)
	}()
	runAWaitDone(t, "the watch to start", ready)
	cancel(nil)
	runAWaitDone(t, "the watch to stop", done)
	if !strings.Contains(logs.String(), "issue #2 initial closure check failed: state down") {
		t.Fatalf("log = %q, want the failed initial check", logs)
	}
	if observed {
		t.Fatal("a failed read must not be observed")
	}
}

func TestRunAWatchStopsWorkClosedBeforeItStarted(t *testing.T) {
	w := &Engine{Out: io.Discard, closureInterval: time.Hour}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	checker := runAChecker{read: func(context.Context, string, int) (OriginatingWorkState, error) {
		return OriginatingWorkState{IssueState: "CLOSED"}, nil
	}}
	ready, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		w.watchForIssueUpdates(ctx, Issue{Number: 3, Target: "o/r"}, issueWatch{checker: checker}, cancel, ready)
	}()
	runAWaitDone(t, "the watch to stop the run", done)
	if cause := context.Cause(ctx); !errors.Is(cause, errWorkClosedByUser) || !strings.Contains(cause.Error(), "issue #3 was closed without a merge") {
		t.Fatalf("cause = %v, want the closure", cause)
	}
}

func TestRunAWatchRelaysInboxOnANudgeAndLogsFailedChecks(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs, closureInterval: time.Hour, StatePath: filepath.Join(t.TempDir(), "state.json"), Transcripts: newTranscriptStore("")}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	var mu sync.Mutex
	reads := 0
	checker := runAChecker{read: func(context.Context, string, int) (OriginatingWorkState, error) {
		mu.Lock()
		defer mu.Unlock()
		reads++
		if reads == 1 {
			return OriginatingWorkState{IssueState: "open"}, nil
		}
		return OriginatingWorkState{}, errors.New("tick down")
	}}
	nudge := make(chan struct{})
	issue := Issue{Number: 5, Target: "o/r", Repository: "o/r"}
	ready, done := make(chan struct{}), make(chan struct{})
	relay := false
	var relayMu sync.Mutex
	go func() {
		defer close(done)
		w.watchForIssueUpdates(ctx, issue, issueWatch{checker: checker, nudge: nudge, resumable: func() bool {
			relayMu.Lock()
			defer relayMu.Unlock()
			return relay
		}}, cancel, ready)
	}()
	runAWaitDone(t, "the watch to start", ready)
	// A nudged tick whose read fails logs it and keeps watching.
	nudge <- struct{}{}
	waitForLog(t, logs, "issue #5 closure check failed: tick down")
	if err := w.jobInbox().add("o/r#5", InboxMessage{Source: "workflow bot/triage", Text: "build is red", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	relayMu.Lock()
	relay = true
	relayMu.Unlock()
	nudge <- struct{}{}
	runAWaitDone(t, "the watch to relay the inbox", done)
	update, ok := workUpdateFor(context.Cause(ctx))
	if !ok || !strings.Contains(update.instruction, "build is red") {
		t.Fatalf("cause = %v, want the inbox relayed", context.Cause(ctx))
	}
}

// runAComments is a comment client whose reads fail for pull request failing.
type runAComments struct {
	*fakeCommentClient
	failing int
}

func (c runAComments) ListComments(ctx context.Context, repo string, number int) ([]Comment, error) {
	if number == c.failing {
		return nil, errors.New("comments down")
	}
	return c.fakeCommentClient.ListComments(ctx, repo, number)
}

func (c runAComments) ListReviewComments(ctx context.Context, repo string, number int) ([]Comment, error) {
	if number == c.failing {
		return nil, errors.New("reviews down")
	}
	return c.fakeCommentClient.ListReviewComments(ctx, repo, number)
}

func TestRunANewCommentsSkipsNonPullRequestsAndLogsFailedReads(t *testing.T) {
	inner := newFakeCommentClient()
	since := time.Now().Add(-time.Minute)
	inner.inject("o/r", 2, Comment{ID: 21, Author: "alice", Body: "on the issue", CreatedAt: time.Now()})
	inner.injectReview("o/r", 8, Comment{ID: 81, Author: "bob", Body: "on the pull request", CreatedAt: time.Now()})
	logs := &syncBuffer{}
	w := &Engine{Comments: runAComments{fakeCommentClient: inner, failing: 7}, Identity: "SELF", Out: logs}
	issue := Issue{Number: 2, Target: "o/r", Repository: "o/r"}
	pulls := []PullRequestWorkState{
		{Number: 0},
		{Number: 2, Repository: "o/r"},
		{Number: 7, Repository: "o/r"},
		{Number: 8, Repository: "o/r"},
	}
	got := w.newComments(context.Background(), commentScope{repo: "o/r", issue: issue, pullRequests: pulls}, issueWatch{since: since}, map[string]bool{})
	if len(got) != 2 || got[0].number != 2 || got[1].number != 8 {
		t.Fatalf("relays = %+v, want the issue comment and the review on #8", got)
	}
	out := logs.String()
	for _, want := range []string{
		"issue #2 pull request #7 comment check failed: comments down",
		"issue #2 pull request #7 review check failed: reviews down",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("log = %q, want %q", out, want)
		}
	}
	if inner.lists != 2 {
		t.Fatalf("comment lists = %d, want the issue and #8 only", inner.lists)
	}
}

func TestRunANewCommentsPromptCountsAndTruncates(t *testing.T) {
	issue := Issue{Number: 4}
	long := strings.Repeat("x", maxRelayedCommentLength+10)
	prompt := newCommentsPrompt(issue, []relayedComment{
		{Comment: Comment{Author: "alice", Body: "short"}, number: 4},
		{Comment: Comment{Author: "bob", Body: long, URL: "https://example.test/c/1"}, number: 9},
	})
	for _, want := range []string{
		"2 new comments were posted while you were working on issue #4.",
		"New comment from @alice on issue #4:",
		"New comment from @bob on pull request #9 (https://example.test/c/1):",
		"> " + strings.Repeat("x", maxRelayedCommentLength) + "\n",
		"[comment truncated; read the rest on GitHub]",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%.300s", want, prompt)
		}
	}
	if strings.Contains(prompt, strings.Repeat("x", maxRelayedCommentLength+1)) {
		t.Fatal("the long comment should be cut at the limit")
	}
}

func TestRunAConfirmIssueClosedStopsQuietlyOnCancel(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs}
	ctx, cancel := context.WithCancel(context.Background())
	checker := runAChecker{read: func(context.Context, string, int) (OriginatingWorkState, error) {
		cancel()
		return OriginatingWorkState{}, errors.New("canceled read")
	}}
	closed, answered, held, last := w.confirmIssueClosed(ctx, checker, Issue{Number: 3, Target: "o/r"})
	if closed || answered || held != nil || last.IssueState != "" {
		t.Fatalf("confirmIssueClosed = %v, %v, %v, %+v; want nothing on cancel", closed, answered, held, last)
	}
	if strings.Contains(logs.String(), "completion check failed") {
		t.Fatalf("log = %q, want a cancelled read left unlogged", logs)
	}
}

func TestRunAPausedWakeLogsAFailedReadOnce(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs}
	checker := runAChecker{read: func(context.Context, string, int) (OriginatingWorkState, error) {
		return OriginatingWorkState{}, errors.New("read down")
	}}
	paused := core.PausedWork{Kind: core.PausedPullRequest}
	issue := Issue{Number: 8, Target: "o/r", Repository: "o/r", State: "open"}
	for range 2 {
		_, _, _, own := w.pausedWake(context.Background(), checker, paused, issue)
		if own != nil {
			t.Fatalf("own = %+v, want none from a failed read", own)
		}
	}
	if got := strings.Count(logs.String(), "issue #8 paused-work check failed: read down"); got != 1 {
		t.Fatalf("failed-read logs = %d, want 1:\n%s", got, logs)
	}
	// A cancelled context leaves the failure unlogged.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.forgetLogged("paused-check-o/r#8")
	w.pausedWake(ctx, checker, paused, issue)
	if got := strings.Count(logs.String(), "paused-work check failed"); got != 1 {
		t.Fatalf("failed-read logs = %d after a cancelled read, want still 1", got)
	}
}

func TestRunAWatchForCompetingClaimWithoutCommentsReturns(t *testing.T) {
	w := &Engine{closureInterval: time.Millisecond}
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.watchForCompetingClaim(context.Background(), ownershipTarget{Repo: "o/r", Number: 1}, 1, time.Now(), func(error) {
			// No cancel is expected: without a comment client the watch returns before cancelling.
		})
	}()
	runAWaitDone(t, "the watch with no comment client to return", done)
}

func TestRunAWatchForCompetingClaimLogsFailedReads(t *testing.T) {
	comments := newFakeCommentClient()
	comments.listErr = errors.New("list down")
	logs := &syncBuffer{}
	w := &Engine{Comments: comments, Identity: "SELF", Out: logs, closureInterval: time.Millisecond}
	ctx, cancel := context.WithCancelCause(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.watchForCompetingClaim(ctx, ownershipTarget{Repo: "o/r", Number: 1}, 1, time.Now(), cancel)
	}()
	waitForLog(t, logs, "issue #1 competing claim check failed: list down")
	if context.Cause(ctx) != nil {
		t.Fatalf("cause = %v, want a failed read not to cancel the run", context.Cause(ctx))
	}
	cancel(nil)
	runAWaitDone(t, "the watch to stop", done)
}

func TestRunAWatchPollProgressNeedsAnInterval(t *testing.T) {
	w := &Engine{Out: io.Discard}
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.watchPollProgress(context.Background(), 0, time.Now(), func() time.Time {
			t.Error("a run with no interval must not be watched")
			return time.Time{}
		})
	}()
	runAWaitDone(t, "watchPollProgress to return", done)
}

func TestRunAWebhookContinuationSweepSkipsInvalidAndSelfReferences(t *testing.T) {
	sweep := webhookContinuationSweep(WebhookEvent{Kind: "issues", Action: "closed", Repository: "o/r", IssueNumber: 3, MentionedIssues: []int{0, -1, 3, 5}})
	if len(sweep) != 1 || !sweep["o/r#5"] {
		t.Fatalf("sweep = %v, want only o/r#5", sweep)
	}
	sweep = webhookContinuationSweep(WebhookEvent{Kind: "pull_request", Action: "closed", Repository: "o/r", IssueNumber: 3, MentionedIssues: []int{3}})
	if !sweep["o/r#3"] {
		t.Fatalf("sweep = %v, want a pull request's own number kept", sweep)
	}
}

func TestRunALogWebhookEventNamesProjectAndDiscussionDeliveries(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs}
	w.logWebhookEvent(WebhookEvent{Kind: "projects_v2_item", Action: "edited"})
	w.logWebhookEvent(WebhookEvent{Kind: "discussion", Action: "created", Repository: "o/r", DiscussionNumber: 12, DiscussionTitle: "How?"})
	out := logs.String()
	for _, want := range []string{
		"webhook project item received (action: edited)",
		`webhook discussion received (repository: o/r, action: created, discussion: #12 "How?")`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("log = %q, want %q", out, want)
		}
	}
}

func TestRunAResetFailedWorkRejectsInvalidKeys(t *testing.T) {
	w := &Engine{Out: io.Discard}
	for _, key := range []string{"nohash", "#5", "o/r#x"} {
		err := w.resetFailedWork(context.Background(), map[string]workState{key: {Status: "failed"}})
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("invalid failed work key %q", key)) {
			t.Errorf("resetFailedWork(%q) = %v, want an invalid key error", key, err)
		}
	}
	if err := w.resetFailedWork(context.Background(), map[string]workState{"nohash": {Status: "complete"}}); err != nil {
		t.Errorf("work that did not fail should be skipped, got %v", err)
	}
}

// runATargetRunner names its agent per target only.
type runATargetRunner struct{}

func (runATargetRunner) Run(context.Context, Issue) error { return nil }
func (runATargetRunner) AgentNameFor(target string) string {
	return "agent-for-" + target
}

func TestRunANewJobAgentUsesTheTargetIdentifier(t *testing.T) {
	w := &Engine{Runner: runATargetRunner{}}
	for _, kind := range []string{"", "merge"} {
		spec, assignment := w.newJobAgent("o/r", kind)
		if spec != "agent-for-o/r" || assignment != "" {
			t.Errorf("newJobAgent(%q) = %q, %q; want the target's agent", kind, spec, assignment)
		}
	}
}

func TestRunADecodeProjectItemsRejectsMalformedOutput(t *testing.T) {
	if _, err := decodeProjectItems([]byte("not json"), nil); err == nil || !strings.Contains(err.Error(), "decode project items") {
		t.Fatalf("err = %v, want a decode error", err)
	}
	items, err := decodeProjectItems([]byte(`[{"id":"PVTI_1"}]`), nil)
	if err != nil || len(items) != 1 || items[0].ID != "PVTI_1" {
		t.Fatalf("items = %+v, err = %v; want the bare list decoded", items, err)
	}
}

// runAStackSource reports a failing stacked pull request probe.
type runAStackSource struct {
	*fakeSource
	err error
}

func (s runAStackSource) StacksEnabled(context.Context, string) (bool, error) {
	return true, s.err
}

func TestRunAStacksEnabledTreatsAFailedProbeAsDisabled(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs, Issues: runAStackSource{fakeSource: &fakeSource{}, err: errors.New("probe down")}}
	if w.stacksEnabled(context.Background(), "o/r") {
		t.Fatal("a failed probe should read as disabled")
	}
	if !strings.Contains(logs.String(), "could not read stacked pull request setting for o/r: probe down") {
		t.Fatalf("log = %q, want the failed probe", logs)
	}
}

func TestRunAStackableOnDependencyIgnoresAnUnreadableBlocker(t *testing.T) {
	logs := &syncBuffer{}
	w := &Engine{Out: logs, Issues: runAStackSource{fakeSource: &fakeSource{}}}
	checker := runAChecker{read: func(_ context.Context, repo string, number int) (OriginatingWorkState, error) {
		return OriginatingWorkState{}, fmt.Errorf("read %s#%d down", repo, number)
	}}
	issue := Issue{Number: 9, Target: "o/r", Repository: "o/r", DependsOn: []IssueDependency{{Number: 4, State: "open", Repository: "o/r"}}}
	if base, ok := w.stackableOnDependency(context.Background(), checker, issue); ok || base != 0 {
		t.Fatalf("stackableOnDependency = %d, %v; want no stacking base", base, ok)
	}
	if !strings.Contains(logs.String(), "issue #9 could not read pull requests for #4: read o/r#4 down") {
		t.Fatalf("log = %q, want the failed blocker read", logs)
	}
}
