package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
)

// threadGH answers a thread's `gh api` REST reads from the next of its
// replies, repeating the last, and counts thread reads. A reply maps a path
// under repos/o/r/ to its response. Anything but a REST read fails.
type threadGH struct {
	mu      sync.Mutex
	replies []map[string]any
	calls   int
	paths   []string
}

func (f *threadGH) run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(args) < 2 || args[0] != "api" || !strings.HasPrefix(args[1], "repos/o/r/") {
		return nil, fmt.Errorf("unexpected gh call %v", args)
	}
	path := strings.TrimPrefix(args[1], "repos/o/r/")
	f.paths = append(f.paths, path)
	if path == "issues/7" {
		f.calls++
	}
	reply := f.replies[max(0, min(f.calls, len(f.replies))-1)]
	body, ok := reply[path]
	if !ok {
		return nil, fmt.Errorf("HTTP 404: %s", path)
	}
	return json.Marshal(body)
}

func (f *threadGH) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func threadTestManager(t *testing.T, fake *threadGH) *Manager {
	t.Helper()
	m := newTestManager(t)
	m.list = []config.ProjectConfig{{Target: "o/r"}}
	m.snapshot.Store(&core.Snapshot{Targets: []string{"o/r"}})
	m.ghRunCommand = fake.run
	recordLogs(t, m)
	return m
}

// fastWaits makes waits read every few milliseconds and never cache.
func fastWaits(t *testing.T) {
	t.Helper()
	interval, ttl := jobWaitInterval, threadCacheTTL
	jobWaitInterval, threadCacheTTL = 5*time.Millisecond, 0
	t.Cleanup(func() { jobWaitInterval, threadCacheTTL = interval, ttl })
}

func pullRequest(head string, comments []map[string]any, checks ...map[string]any) map[string]any {
	if comments == nil {
		comments = []map[string]any{}
	}
	if checks == nil {
		checks = []map[string]any{}
	}
	return map[string]any{
		"issues/7": map[string]any{
			"number": 7, "title": "Fix it", "body": "Closes #1", "state": "open",
			"html_url": "https://github.com/o/r/pull/7", "user": map[string]any{"login": "me"},
			"labels": []any{map[string]any{"name": "bug"}}, "pull_request": map[string]any{},
		},
		"pulls/7": map[string]any{
			"draft": false, "merged": false, "mergeable": true, "mergeable_state": "clean",
			"head": map[string]any{"ref": "fix/issue-1-x", "sha": head}, "base": map[string]any{"ref": "main"},
		},
		"pulls/7/reviews?per_page=100": []any{map[string]any{
			"id": 9, "user": map[string]any{"login": "owner"}, "body": "lgtm", "state": "APPROVED", "submitted_at": "2026-11-28T10:00:00Z",
		}},
		"issues/7/comments?per_page=100":               comments,
		"commits/" + head + "/check-runs?per_page=100": map[string]any{"check_runs": checks},
		"commits/" + head + "/status":                  map[string]any{"statuses": []any{}},
	}
}

func comment(id int, at, body string) map[string]any {
	return map[string]any{"id": id, "user": map[string]any{"login": "owner"}, "body": body, "created_at": at}
}

func checkRun(status, conclusion string) map[string]any {
	return map[string]any{"name": "test", "status": status, "conclusion": conclusion}
}

func TestThreadReadReturnsPullRequestAndNewerComments(t *testing.T) {
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", []map[string]any{
		comment(1, "2026-11-28T09:00:00Z", "first"), comment(2, "2026-11-28T11:00:00Z", "second"),
	}, checkRun("COMPLETED", "SUCCESS"))}}
	m := threadTestManager(t, fake)

	view, err := m.ThreadRead(context.Background(), "", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "pull_request", view["kind"])
	assert.Equal(t, "abc", view["head_sha"])
	assert.Equal(t, "success", view["checks_state"])
	assert.Equal(t, []string{"bug"}, view["labels"])
	assert.Len(t, view["comments"], 2)
	assert.Len(t, view["reviews"], 1)
	assert.Equal(t, "2026-11-28T11:00:00Z", view["cursor"])
	assert.Equal(t, "MERGEABLE", view["mergeable"], "mergeability is reported (#1742)")
	assert.Equal(t, "CLEAN", view["merge_state"])
	assert.Equal(t, "APPROVED", view["review_decision"])
	assert.Equal(t, "OPEN", view["state"])

	view, err = m.ThreadRead(context.Background(), "o/r", 7, "2026-11-28T10:00:00Z", false)
	require.NoError(t, err)
	comments := view["comments"].([]ThreadComment)
	require.Len(t, comments, 1)
	assert.Equal(t, "second", comments[0].Body)
	assert.Empty(t, view["reviews"])

	_, err = m.ThreadRead(context.Background(), "x/y", 7, "", false)
	assert.ErrorContains(t, err, "not a watched repository")
}

func TestThreadReadsShareTheCache(t *testing.T) {
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil)}}
	m := threadTestManager(t, fake)
	stats := &JobToolStats{}
	ctx := WithJobToolStats(context.Background(), stats)

	for range 3 {
		_, err := m.ThreadRead(ctx, "o/r", 7, "", false)
		require.NoError(t, err)
	}
	assert.Equal(t, 1, fake.count(), "reads within the cache window share one read")
	assert.Equal(t, int64(6), stats.REST.Load(), "a pull request read is six gh REST calls")
	assert.Equal(t, int64(2), stats.Cached.Load())

	stats.Calls.Store(3)
	m.LogJobTools(JobScope{Repository: "o/r", Number: 7, Stats: stats})
	assert.Contains(t, logLines(m), "Code Loop job o/r#7 GitHub reads over MCP: 3 tool calls, 6 gh REST calls, 0 comment reads, 2 answered from cache")
}

func TestPRChecksWaitsOnTheServerUntilChecksFinish(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{
		pullRequest("abc", nil, checkRun("IN_PROGRESS", "")),
		pullRequest("abc", nil, checkRun("IN_PROGRESS", "")),
		pullRequest("abc", nil, checkRun("COMPLETED", "FAILURE")),
	}}
	m := threadTestManager(t, fake)

	result, err := m.PRChecks(context.Background(), "o/r", 7, true, 60)
	require.NoError(t, err)
	assert.Equal(t, "failure", result["state"])
	assert.Equal(t, false, result["timed_out"])
	assert.Equal(t, 3, fake.count())

	result, err = m.PRChecks(context.Background(), "o/r", 7, false, 0)
	require.NoError(t, err)
	assert.Equal(t, "failure", result["state"])
}

func TestPRChecksWaitTimesOut(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil, checkRun("QUEUED", ""))}}
	m := threadTestManager(t, fake)

	start := time.Now()
	result, err := m.PRChecks(context.Background(), "o/r", 7, true, 1)
	require.NoError(t, err)
	assert.Equal(t, true, result["timed_out"])
	assert.Equal(t, "pending", result["state"])
	assert.Less(t, time.Since(start), 10*time.Second)
}

func TestWaitForSeesACommentPostedWhileWaiting(t *testing.T) {
	fastWaits(t)
	old := comment(1, "2026-11-28T09:00:00Z", "old")
	fake := &threadGH{replies: []map[string]any{
		pullRequest("abc", []map[string]any{old}),
		pullRequest("abc", []map[string]any{old}),
		pullRequest("abc", []map[string]any{old, comment(2, "2026-11-28T12:00:00Z", "please fix the test")}),
	}}
	m := threadTestManager(t, fake)

	result, err := m.WaitFor(context.Background(), "o/r", 7, WaitOptions{Events: []string{WaitComment, WaitPush}, TimeoutSeconds: 60})
	require.NoError(t, err)
	assert.Equal(t, []string{WaitComment}, result["events"])
	view := result["thread"].(map[string]any)
	comments := view["comments"].([]ThreadComment)
	require.Len(t, comments, 1)
	assert.Equal(t, "please fix the test", comments[0].Body)
	assert.Equal(t, "2026-11-28T12:00:00Z", view["cursor"])
	assert.Equal(t, 3, fake.count(), "the comment is seen on the first read after it was posted")
}

func TestWaitForSinceReportsACommentPostedBetweenCalls(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", []map[string]any{comment(2, "2026-11-28T12:00:00Z", "new")})}}
	m := threadTestManager(t, fake)

	result, err := m.WaitFor(context.Background(), "o/r", 7, WaitOptions{Since: "2026-11-28T11:00:00Z", TimeoutSeconds: 60})
	require.NoError(t, err)
	assert.Equal(t, []string{WaitComment}, result["events"])
}

func TestWaitForPushAndTimeout(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil), pullRequest("def", nil)}}
	m := threadTestManager(t, fake)
	result, err := m.WaitFor(context.Background(), "o/r", 7, WaitOptions{Events: []string{WaitPush}, TimeoutSeconds: 60})
	require.NoError(t, err)
	assert.Equal(t, []string{WaitPush}, result["events"])

	fake = &threadGH{replies: []map[string]any{pullRequest("abc", nil)}}
	m = threadTestManager(t, fake)
	result, err = m.WaitFor(context.Background(), "o/r", 7, WaitOptions{Events: []string{WaitMerge}, TimeoutSeconds: 1})
	require.NoError(t, err)
	assert.Equal(t, true, result["timed_out"])
	assert.Empty(t, result["events"])

	_, err = m.WaitFor(context.Background(), "o/r", 7, WaitOptions{Events: []string{"deploy"}, TimeoutSeconds: 1})
	assert.ErrorContains(t, err, "unknown event")
}

func TestWaitForStopsWhenTheCallIsCancelled(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil)}}
	m := threadTestManager(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := m.WaitFor(ctx, "o/r", 7, WaitOptions{TimeoutSeconds: 60})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

// unknownMergeable is pr with GitHub still computing its mergeability.
func unknownMergeable(pr map[string]any) map[string]any {
	pull := pr["pulls/7"].(map[string]any)
	pull["mergeable"], pull["mergeable_state"] = nil, "unknown"
	return pr
}

// fakeThreadClock makes the thread cache read the returned clock, which
// the test moves forward by hand.
func fakeThreadClock(t *testing.T) *time.Time {
	t.Helper()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := threadNow
	threadNow = func() time.Time { return now }
	t.Cleanup(func() { threadNow = clock })
	return &now
}

// UNKNOWN mergeability, which GitHub answers while it computes it, is
// passed on as UNKNOWN and not cached as final: the next read after
// unsettledCacheTTL asks again, with no extra query in between (#1742).
func TestUnknownMergeabilityIsReadAgainSoon(t *testing.T) {
	now := fakeThreadClock(t)
	fake := &threadGH{replies: []map[string]any{
		unknownMergeable(pullRequest("abc", nil, checkRun("QUEUED", ""))),
		pullRequest("abc", nil, checkRun("QUEUED", "")),
	}}
	m := threadTestManager(t, fake)

	view, err := m.ThreadRead(context.Background(), "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "UNKNOWN", view["mergeable"])
	assert.Equal(t, 1, fake.count(), "one query per read")

	*now = now.Add(unsettledCacheTTL)
	view, err = m.ThreadRead(context.Background(), "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "MERGEABLE", view["mergeable"])
	assert.Equal(t, "CLEAN", view["merge_state"])
	assert.Equal(t, 2, fake.count())
}

// A read taken just after a push, with no checks or unknown mergeability, is
// not cached as final: the next read after unsettledCacheTTL asks again,
// while a settled read answers for the whole threadCacheTTL (#1742).
func TestUnsettledThreadReadsAreNotCachedAsFinal(t *testing.T) {
	now := fakeThreadClock(t)
	fake := &threadGH{replies: []map[string]any{
		pullRequest("abc", nil),
		pullRequest("abc", nil, checkRun("QUEUED", "")),
	}}
	m := threadTestManager(t, fake)
	ctx := context.Background()

	view, err := m.ThreadRead(ctx, "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "none", view["checks_state"])
	view, err = m.ThreadRead(ctx, "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "none", view["checks_state"], "an immediate read still shares the query")
	assert.Equal(t, 1, fake.count())

	*now = now.Add(unsettledCacheTTL)
	view, err = m.ThreadRead(ctx, "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "pending", view["checks_state"])
	assert.Equal(t, 2, fake.count())

	*now = now.Add(unsettledCacheTTL)
	_, err = m.ThreadRead(ctx, "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, 2, fake.count(), "a settled read stays cached")
}

// Just after a push the head has no checks yet; a wait waits for CI to
// register them instead of answering "none" at once (#1742).
func TestPRChecksWaitWaitsForChecksToRegister(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{
		pullRequest("abc", nil),
		pullRequest("abc", nil),
		pullRequest("abc", nil, checkRun("QUEUED", "")),
		pullRequest("abc", nil, checkRun("COMPLETED", "SUCCESS")),
	}}
	m := threadTestManager(t, fake)

	result, err := m.PRChecks(context.Background(), "o/r", 7, true, 60)
	require.NoError(t, err)
	assert.Equal(t, "success", result["state"])
	assert.Equal(t, false, result["timed_out"])
	assert.Equal(t, 4, fake.count())
}

// A pull request whose repository runs no CI gets "none" once the grace for
// checks to register has passed, not a wait for the whole timeout.
func TestPRChecksWaitGivesUpOnChecksAfterTheGrace(t *testing.T) {
	fastWaits(t)
	grace := checksRegisterGrace
	checksRegisterGrace = 20 * time.Millisecond
	t.Cleanup(func() { checksRegisterGrace = grace })
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil)}}
	m := threadTestManager(t, fake)

	start := time.Now()
	result, err := m.PRChecks(context.Background(), "o/r", 7, true, 60)
	require.NoError(t, err)
	assert.Equal(t, "none", result["state"])
	assert.Equal(t, false, result["timed_out"])
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestThreadReadReadsIssuesAndCommitStatusesThroughREST(t *testing.T) {
	pr := pullRequest("abc", nil, checkRun("completed", "success"))
	pr["pulls/7"].(map[string]any)["mergeable"] = nil
	pr["commits/abc/status"] = map[string]any{"statuses": []any{map[string]any{"context": "ci/legacy", "state": "pending", "target_url": "https://ci"}}}
	fake := &threadGH{replies: []map[string]any{pr}}
	m := threadTestManager(t, fake)

	result, err := m.PRChecks(context.Background(), "o/r", 7, false, 0)
	require.NoError(t, err)
	assert.Equal(t, "pending", result["state"], "a pending commit status keeps the checks pending")
	assert.Equal(t, "UNKNOWN", result["mergeable"], "GitHub's null mergeable reads as UNKNOWN")
	checks := result["checks"].([]ThreadCheck)
	require.Len(t, checks, 2)
	assert.Equal(t, ThreadCheck{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}, checks[0])
	assert.Equal(t, ThreadCheck{Name: "ci/legacy", Status: "PENDING", Conclusion: "PENDING", URL: "https://ci"}, checks[1])

	issue := &threadGH{replies: []map[string]any{{
		"issues/7":                       map[string]any{"number": 7, "title": "Bug", "state": "closed", "state_reason": "completed", "user": map[string]any{"login": "me"}, "labels": []any{}},
		"issues/7/comments?per_page=100": []any{comment(1, "2026-11-28T09:00:00Z", "hi")},
	}}}
	m = threadTestManager(t, issue)
	view, err := m.ThreadRead(context.Background(), "o/r", 7, "", false)
	require.NoError(t, err)
	assert.Equal(t, "issue", view["kind"])
	assert.Equal(t, "CLOSED", view["state"])
	assert.Equal(t, "COMPLETED", view["state_reason"])
	assert.Len(t, view["comments"], 1)
	assert.Equal(t, []string{"issues/7", "issues/7/comments?per_page=100"}, issue.paths, "an issue read is gh REST only")
	_, err = m.ThreadRead(context.Background(), "o/r", 7, "", true)
	assert.ErrorContains(t, err, "not a pull request")
}
