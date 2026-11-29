package projects

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
)

// threadGH answers the thread GraphQL query with the next of its replies,
// repeating the last, and counts the queries.
type threadGH struct {
	mu      sync.Mutex
	replies []map[string]any
	calls   int
}

func (f *threadGH) run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(args) < 2 || args[0] != "api" || args[1] != "graphql" {
		return nil, errors.New("unexpected gh call")
	}
	reply := f.replies[min(f.calls, len(f.replies)-1)]
	f.calls++
	return json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"issueOrPullRequest": reply}}})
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
	return map[string]any{
		"__typename": "PullRequest", "number": 7, "title": "Fix it", "body": "Closes #1", "state": "OPEN",
		"url": "https://github.com/o/r/pull/7", "isDraft": false, "merged": false, "mergeable": "MERGEABLE",
		"mergeStateStatus": "CLEAN", "reviewDecision": "", "headRefName": "fix/issue-1-x", "headRefOid": head,
		"baseRefName": "main", "author": map[string]any{"login": "me"},
		"labels":   map[string]any{"nodes": []any{map[string]any{"name": "bug"}}},
		"comments": map[string]any{"nodes": comments},
		"reviews": map[string]any{"nodes": []any{map[string]any{
			"databaseId": 9, "author": map[string]any{"login": "owner"}, "body": "lgtm", "state": "APPROVED", "submittedAt": "2026-11-28T10:00:00Z",
		}}},
		"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{
			"statusCheckRollup": map[string]any{"contexts": map[string]any{"nodes": checks}},
		}}}},
	}
}

func comment(id int, at, body string) map[string]any {
	return map[string]any{"databaseId": id, "author": map[string]any{"login": "owner"}, "body": body, "createdAt": at}
}

func checkRun(status, conclusion string) map[string]any {
	return map[string]any{"__typename": "CheckRun", "name": "test", "status": status, "conclusion": conclusion}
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
	assert.Equal(t, 1, fake.count(), "reads within the cache window share one query")
	assert.Equal(t, int64(1), stats.GraphQL.Load())
	assert.Equal(t, int64(2), stats.Cached.Load())

	stats.Calls.Store(3)
	m.LogJobTools(JobScope{Repository: "o/r", Number: 7, Stats: stats})
	assert.Contains(t, logLines(m), "Code Loop job o/r#7 GitHub reads over MCP: 3 tool calls, 1 GraphQL queries, 0 comment reads, 2 answered from cache")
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

	result, err := m.WaitFor(context.Background(), "o/r", 7, []string{WaitComment, WaitPush}, "", 60)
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

	result, err := m.WaitFor(context.Background(), "o/r", 7, nil, "2026-11-28T11:00:00Z", 60)
	require.NoError(t, err)
	assert.Equal(t, []string{WaitComment}, result["events"])
}

func TestWaitForPushAndTimeout(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil), pullRequest("def", nil)}}
	m := threadTestManager(t, fake)
	result, err := m.WaitFor(context.Background(), "o/r", 7, []string{WaitPush}, "", 60)
	require.NoError(t, err)
	assert.Equal(t, []string{WaitPush}, result["events"])

	fake = &threadGH{replies: []map[string]any{pullRequest("abc", nil)}}
	m = threadTestManager(t, fake)
	result, err = m.WaitFor(context.Background(), "o/r", 7, []string{WaitMerge}, "", 1)
	require.NoError(t, err)
	assert.Equal(t, true, result["timed_out"])
	assert.Empty(t, result["events"])

	_, err = m.WaitFor(context.Background(), "o/r", 7, []string{"deploy"}, "", 1)
	assert.ErrorContains(t, err, "unknown event")
}

func TestWaitForStopsWhenTheCallIsCancelled(t *testing.T) {
	fastWaits(t)
	fake := &threadGH{replies: []map[string]any{pullRequest("abc", nil)}}
	m := threadTestManager(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := m.WaitFor(ctx, "o/r", 7, nil, "", 60)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

// unknownMergeable is pr with GitHub still computing its mergeability.
func unknownMergeable(pr map[string]any) map[string]any {
	pr["mergeable"], pr["mergeStateStatus"] = "UNKNOWN", "UNKNOWN"
	return pr
}

// GitHub answers UNKNOWN mergeability until the first query has it computed,
// so a read asks once more shortly after rather than reporting UNKNOWN (#1742).
func TestThreadReadRereadsUnknownMergeability(t *testing.T) {
	delay := mergeableRetryDelay
	mergeableRetryDelay = time.Millisecond
	t.Cleanup(func() { mergeableRetryDelay = delay })
	fake := &threadGH{replies: []map[string]any{
		unknownMergeable(pullRequest("abc", nil, checkRun("QUEUED", ""))),
		pullRequest("abc", nil, checkRun("QUEUED", "")),
	}}
	m := threadTestManager(t, fake)

	view, err := m.ThreadRead(context.Background(), "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "MERGEABLE", view["mergeable"])
	assert.Equal(t, "CLEAN", view["merge_state"])
	assert.Equal(t, 2, fake.count())
}

// UNKNOWN mergeability that GitHub keeps reporting is passed on as UNKNOWN.
func TestThreadReadReportsUnknownWhenGitHubDoes(t *testing.T) {
	delay := mergeableRetryDelay
	mergeableRetryDelay = time.Millisecond
	t.Cleanup(func() { mergeableRetryDelay = delay })
	fake := &threadGH{replies: []map[string]any{unknownMergeable(pullRequest("abc", nil, checkRun("QUEUED", "")))}}
	m := threadTestManager(t, fake)

	view, err := m.ThreadRead(context.Background(), "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "UNKNOWN", view["mergeable"])
	assert.Equal(t, 2, fake.count(), "one re-read, not a loop")
}

// A read taken just after a push, with no checks or unknown mergeability, is
// not cached as final: the next read after unsettledCacheTTL asks again,
// while a settled read answers for the whole threadCacheTTL (#1742).
func TestUnsettledThreadReadsAreNotCachedAsFinal(t *testing.T) {
	unsettled := unsettledCacheTTL
	unsettledCacheTTL = 20 * time.Millisecond
	t.Cleanup(func() { unsettledCacheTTL = unsettled })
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

	time.Sleep(30 * time.Millisecond)
	view, err = m.ThreadRead(ctx, "o/r", 7, "", true)
	require.NoError(t, err)
	assert.Equal(t, "pending", view["checks_state"])
	assert.Equal(t, 2, fake.count())

	time.Sleep(30 * time.Millisecond)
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
