package projects

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A restart picks a new balanced model only when the target's models balance
// several primaries (issue #2718).
func TestReassignAgentOnlyForBalancedTargets(t *testing.T) {
	w := &Engine{Runner: balancedRunner(map[string]string{}, "")}
	spec, assigned, ok := w.reassignAgent("o/r")
	if !ok || spec != "claude/opus" || assigned != "assigned claude/opus (round_robin 1/2)" {
		t.Fatalf("reassignAgent(o/r) = %q, %q, %v", spec, assigned, ok)
	}
	if spec, assigned, ok := w.reassignAgent("o/other"); ok || spec != "" || assigned != "" {
		t.Fatalf("unbalanced target reassigned: %q, %q, %v", spec, assigned, ok)
	}
	unbalanced := &assigningRunner{}
	w = &Engine{Runner: unbalanced}
	if _, _, ok := w.reassignAgent("o/r"); ok || unbalanced.assigned != 0 {
		t.Fatalf("runner without Balanced reassigned (ok %v, assignments %d)", ok, unbalanced.assigned)
	}
}

type kindAgentRunner struct{ fakeRunner }

func (*kindAgentRunner) AgentNameForKind(target, kind string) string { return target + ":" + kind }

type namedAgentRunner struct{ fakeRunner }

func (*namedAgentRunner) AgentName() string { return "codex/gpt-5" }

func TestNewJobAgentFallsBackThroughIdentifiers(t *testing.T) {
	w := &Engine{Runner: &kindAgentRunner{}}
	if spec, assigned := w.newJobAgent("o/r", "merge"); spec != "o/r:merge" || assigned != "" {
		t.Fatalf("merge job agent = %q, %q", spec, assigned)
	}
	w = &Engine{Runner: &namedAgentRunner{}}
	if spec, assigned := w.newJobAgent("o/r", ""); spec != "codex/gpt-5" || assigned != "" {
		t.Fatalf("fix job agent = %q, %q", spec, assigned)
	}
	w = &Engine{Runner: &fakeRunner{}}
	if spec, assigned := w.newJobAgent("o/r", ""); spec != "" || assigned != "" {
		t.Fatalf("anonymous runner agent = %q, %q", spec, assigned)
	}
}

func TestRestartTimerResetsStoppedAndConsumedTimers(t *testing.T) {
	stopped := time.NewTimer(time.Hour)
	stopped.Stop()
	restartTimer(stopped, time.Millisecond)
	select {
	case <-stopped.C:
	case <-time.After(10 * time.Second):
		t.Fatal("restarted stopped timer never fired")
	}

	// The timer above has fired and its tick was read; restarting it far out
	// must leave nothing pending on its channel.
	restartTimer(stopped, time.Hour)
	select {
	case <-stopped.C:
		t.Fatal("restarted timer delivered a stale tick")
	default:
	}
	stopped.Stop()
}

func TestHandleJobActionHonorsContextWhileRunIsBusy(t *testing.T) {
	w := &Engine{}
	close(w.readyChan())

	// Nothing receives the request: the send gives up with the context.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := w.handleJobAction(ctx, jobAction{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unreceived action error = %v", err)
	}

	// Run takes the request but never replies.
	received := make(chan struct{})
	go func() {
		<-w.jobActionRequests()
		close(received)
	}()
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := w.handleJobAction(ctx, jobAction{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unanswered action error = %v", err)
	}
	<-received
}

func TestCheckReadyReturnsCanceledContext(t *testing.T) {
	w := &Engine{notReadyWait: time.Hour}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.checkReady(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("checkReady = %v, want context.Canceled", err)
	}
}

func TestAwaitStoppedRunReportsAgentStillStopping(t *testing.T) {
	w := &Engine{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	w.awaitStoppedRun(ctx, 7, make(chan struct{}), done)
	err := <-done
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "job is still stopping") {
		t.Fatalf("awaitStoppedRun error = %v", err)
	}
}

func TestAcquireSlotGivesUpQueuedWaiterOnCancel(t *testing.T) {
	sem := newConcurrencySemaphore(1)
	if err := sem.acquire(context.Background(), "o/r"); err != nil {
		t.Fatal(err)
	}
	w := &Engine{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.acquireSlot(ctx, sem, "o/r"); !errors.Is(err, context.Canceled) {
		t.Fatalf("acquireSlot = %v, want context.Canceled", err)
	}
	sem.mu.Lock()
	waiting := len(sem.waiters)
	sem.mu.Unlock()
	if waiting != 0 {
		t.Fatalf("cancelled waiter left %d queued", waiting)
	}
}

func writeStateFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadScopedWorkStateFiltersAndDecodesLegacyRecords(t *testing.T) {
	path := writeStateFile(t, `{
		"o/r#1": {"status": "running", "agent": "claude/opus"},
		"o/r#2": true,
		"o/r#3": false,
		"o/other#4": {"status": "running"},
		"#5": {"status": "running"},
		"nohash": {"status": "running"}
	}`)
	got, err := loadScopedWorkState(path, []string{"o/r"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["o/r#1"].Agent != "claude/opus" || got["o/r#2"].Status != "completed" {
		t.Fatalf("loaded state = %+v", got)
	}

	all, err := loadScopedWorkState(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := all["o/other#4"]; !ok || len(all) != 3 {
		t.Fatalf("unscoped state = %+v", all)
	}
}

func TestLoadScopedWorkStateErrors(t *testing.T) {
	if got, err := loadScopedWorkState("", nil); err != nil || len(got) != 0 {
		t.Fatalf("empty path = %+v, %v", got, err)
	}
	if got, err := loadScopedWorkState(filepath.Join(t.TempDir(), "missing.json"), nil); err != nil || len(got) != 0 {
		t.Fatalf("missing file = %+v, %v", got, err)
	}
	if _, err := loadScopedWorkState(writeStateFile(t, "{not json"), nil); err == nil {
		t.Fatal("corrupt state file loaded without error")
	}
	_, err := loadScopedWorkState(writeStateFile(t, `{"o/r#1": "running"}`), nil)
	if err == nil || !strings.Contains(err.Error(), `decode state issue "o/r#1"`) {
		t.Fatalf("undecodable record error = %v", err)
	}
}

func TestSaveScopedWorkStateErrors(t *testing.T) {
	if err := saveScopedWorkState("", map[string]workState{"o/r#1": {}}, nil); err != nil {
		t.Fatalf("empty path = %v", err)
	}
	corrupt := writeStateFile(t, "{not json")
	if err := saveScopedWorkState(corrupt, map[string]workState{"o/r#1": {Status: "running"}}, []string{"o/r"}); err == nil {
		t.Fatal("saved over a corrupt state file without error")
	}
	if raw, _ := os.ReadFile(corrupt); string(raw) != "{not json" {
		t.Fatalf("corrupt state file rewritten to %q", raw)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	err := saveScopedWorkState(path, map[string]workState{"nohash": {}}, nil)
	if err == nil || !strings.Contains(err.Error(), `invalid scoped state key "nohash"`) {
		t.Fatalf("invalid key error = %v", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("invalid state written: %v", statErr)
	}
}

func TestWebhookMentionKeysWithoutTarget(t *testing.T) {
	if keys := webhookMentionKeys(WebhookEvent{Repository: "o/r"}); keys != nil {
		t.Fatalf("issue comment without a number = %q", keys)
	}
	if keys := webhookMentionKeys(WebhookEvent{OnPullRequest: true, IssueNumber: 3, ClosesIssues: []int{1}}); keys != nil {
		t.Fatalf("pull request comment without a repository = %q", keys)
	}
}

func TestLogWebhookEventNamesIssueAndReviewDeliveries(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{Out: &out}
	w.logWebhookEvent(WebhookEvent{Kind: "issues", Repository: "o/r", Action: "opened", IssueNumber: 4, IssueTitle: "Broken"})
	w.logWebhookEvent(WebhookEvent{Kind: "pull_request_review", Repository: "o/r", Action: "submitted", IssueNumber: 9})
	logs := out.String()
	for _, want := range []string{
		`webhook issues received (repository: o/r, action: opened, issue: #4 "Broken")`,
		"webhook review received (repository: o/r, action: submitted, pull request: #9)",
	} {
		if !strings.Contains(logs, want) {
			t.Fatalf("logs missing %q:\n%s", want, logs)
		}
	}
}

type failingClosureChecker struct{}

func (failingClosureChecker) OriginatingWorkState(context.Context, string, int) (OriginatingWorkState, error) {
	return OriginatingWorkState{}, errors.New("github unavailable")
}

func TestMergedWorkStateReportsNothingOnReadError(t *testing.T) {
	if _, number, ok := mergedWorkState(context.Background(), failingClosureChecker{}, Issue{Target: "o/r", Number: 3}); ok || number != 0 {
		t.Fatalf("mergedWorkState on error = %d, %v", number, ok)
	}
}

// A mention that cannot be reverified on GitHub does not authorize a run.
func TestVerifyWebhookMentionRejectsUnverifiableMention(t *testing.T) {
	comments := newFakeCommentClient()
	comments.listErr = errors.New("github unavailable")
	var out bytes.Buffer
	w := &Engine{Comments: comments, AllowedCommenters: []string{"octocat"}, Out: &out}
	event := WebhookEvent{Repository: "o/r", IssueNumber: 5, CommentAuthor: "octocat"}
	if w.verifyWebhookMention(context.Background(), event, ConversationComment) {
		t.Fatal("unverifiable mention authorized a run")
	}
	if !strings.Contains(out.String(), "issue #5 failed to verify direct mention") || !strings.Contains(out.String(), "github unavailable") {
		t.Fatalf("logs = %s", out.String())
	}
}

// An authorized mention that names no issue to run starts nothing.
func TestAcceptWebhookMentionWithoutIssueToRun(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{Identity: "ABCD1234", AllowedCommenters: []string{"octocat"}, Out: &out}
	mentions := newMentionScan(time.Now())
	direct := map[string]bool{}

	review := WebhookEvent{Kind: "pull_request_review", Action: "submitted", Repository: "o/r", IssueNumber: 9, OnPullRequest: true, CommentBody: "@/aviary:ABCD1234 please fix", CommentAuthor: "octocat"}
	if key, ok := w.acceptWebhookMention(context.Background(), review, mentions, direct); ok || key != "" {
		t.Fatalf("review on a pull request closing nothing = %q, %v", key, ok)
	}
	if !strings.Contains(out.String(), "pull request #9 directly mentioned instance ABCD1234") || !strings.Contains(out.String(), "closes no issue to run") {
		t.Fatalf("logs = %s", out.String())
	}

	comment := WebhookEvent{Kind: "issue_comment", Action: "created", Repository: "o/r", CommentBody: "@/aviary:ABCD1234 please fix", CommentAuthor: "octocat"}
	if key, ok := w.acceptWebhookMention(context.Background(), comment, mentions, direct); ok || key != "" {
		t.Fatalf("comment naming no issue = %q, %v", key, ok)
	}
	if len(direct) != 0 {
		t.Fatalf("direct mentions recorded: %v", direct)
	}
}
