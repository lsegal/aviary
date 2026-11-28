package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/projects/core"
)

// fakeGitHub answers `gh api -i` calls the way gh prints them, recording each
// call. respond returns the status, extra headers and body for a path, or a
// status of 0 to fail the call outright.
type fakeGitHub struct {
	mu        sync.Mutex
	calls     [][]string
	remaining int
	reset     time.Time
	respond   func(path, etag string) (int, map[string]string, string)
	graphql   func(args []string) (string, error)
}

func (f *fakeGitHub) run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), args...))
	f.mu.Unlock()
	if len(args) > 1 && args[1] == "graphql" {
		body, err := f.graphql(args)
		return []byte(body), err
	}
	if len(args) > 1 && args[1] == "rate_limit" {
		return fmt.Appendf(nil, `{"resources":{"core":{"limit":5000,"remaining":%d,"reset":%d}}}`, f.remaining, f.reset.Unix()), nil
	}
	if len(args) < 3 || args[1] != "-i" {
		return nil, fmt.Errorf("unexpected call %v", args)
	}
	path, etag := args[2], ""
	for i, arg := range args {
		if arg == "-H" && i+1 < len(args) {
			etag = strings.TrimPrefix(args[i+1], "If-None-Match: ")
		}
	}
	status, header, body := f.respond(path, etag)
	var out strings.Builder
	fmt.Fprintf(&out, "HTTP/2.0 %d X\r\n", status)
	fmt.Fprintf(&out, "X-Ratelimit-Limit: 5000\r\nX-Ratelimit-Remaining: %d\r\nX-Ratelimit-Reset: %d\r\nX-Ratelimit-Resource: core\r\n", f.remaining, f.reset.Unix())
	for name, value := range header {
		fmt.Fprintf(&out, "%s: %s\r\n", name, value)
	}
	out.WriteString("\r\n" + body)
	if status >= 400 {
		return []byte(out.String()), fmt.Errorf("exit status 1")
	}
	return []byte(out.String()), nil
}

// paths lists the REST paths called, in order.
func (f *fakeGitHub) paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var paths []string
	for _, call := range f.calls {
		if len(call) > 2 && call[1] == "-i" {
			paths = append(paths, call[2])
		}
	}
	return paths
}

func (f *fakeGitHub) clearCalls() {
	f.mu.Lock()
	f.calls = nil
	f.mu.Unlock()
}

func newRESTClient(fake *fakeGitHub, now *time.Time) GHCLI {
	rest := newGHREST()
	rest.now = func() time.Time { return *now }
	return GHCLI{Binary: "gh", runCommand: fake.run, rest: rest}
}

func commentJSON(id int64, number int, body string, at time.Time) string {
	return fmt.Sprintf(`{"id":%d,"html_url":"https://github.com/o/r/issues/%d#issuecomment-%d","body":%q,"issue_url":"https://api.github.com/repos/o/r/issues/%d","created_at":%q,"updated_at":%q,"user":{"login":"lsegal"}}`, id, number, id, body, number, at.UTC().Format(time.RFC3339), at.UTC().Format(time.RFC3339))
}

func TestListCommentsFansOutOneRepositoryListingToEveryJob(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	posted := now.Add(30 * time.Second)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		switch {
		case strings.HasPrefix(path, "repos/o/r/issues/comments?"):
			return 200, nil, "[" + commentJSON(11, 1, "new on 1", posted) + "," + commentJSON(33, 3, "new on 3", posted) + "," + commentJSON(99, 9, "unwatched", posted) + "]"
		case strings.HasPrefix(path, "repos/o/r/issues/") && strings.HasSuffix(path, "/comments"):
			return 200, nil, "[]"
		}
		return 404, nil, `{"message":"Not Found"}`
	}
	g := newRESTClient(fake, &now)
	ctx := context.Background()
	for _, number := range []int{1, 2, 3} {
		comments, err := g.ListComments(ctx, "o/r", number)
		require.NoError(t, err)
		assert.Empty(t, comments)
	}
	fake.clearCalls()
	now = now.Add(time.Minute)
	got := map[int][]string{}
	for _, number := range []int{1, 2, 3} {
		comments, err := g.ListComments(ctx, "o/r", number)
		require.NoError(t, err)
		for _, comment := range comments {
			got[number] = append(got[number], comment.Body)
		}
	}
	paths := fake.paths()
	require.Len(t, paths, 1, "three jobs share one repository-wide listing")
	assert.Contains(t, paths[0], "repos/o/r/issues/comments?")
	assert.Contains(t, paths[0], "since=2026-11-28T17%3A59%3A00Z", "the listing starts before the first full read")
	assert.Equal(t, map[int][]string{1: {"new on 1"}, 3: {"new on 3"}}, got)
}

func TestConditionalRequestReusesCachedBodyOnNotModified(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	var sent []string
	fake.respond = func(_, etag string) (int, map[string]string, string) {
		sent = append(sent, etag)
		if etag == `"v1"` {
			return 304, map[string]string{"Etag": `"v1"`}, ""
		}
		return 200, map[string]string{"Etag": `"v1"`}, `{"state":"open"}`
	}
	g := newRESTClient(fake, &now)
	for range 2 {
		output, err := g.run(context.Background(), "api", "repos/o/r/issues/1")
		require.NoError(t, err)
		assert.JSONEq(t, `{"state":"open"}`, string(output))
	}
	assert.Equal(t, []string{"", `"v1"`}, sent)
	counts := g.rest.takeCounts()
	assert.Equal(t, apiCounts{REST: 1, NotModified: 1}, counts)
}

func TestPaginatedReadFollowsLinksAndMergesPages(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		if path == "repos/o/r/issues/1/timeline?per_page=100" {
			return 200, map[string]string{"Link": `<https://api.github.com/repositories/1/issues/1/timeline?per_page=100&page=2>; rel="next"`}, `[{"a":1}]`
		}
		return 200, nil, `[{"a":2}]`
	}
	g := newRESTClient(fake, &now)
	output, err := g.run(context.Background(), "api", "repos/o/r/issues/1/timeline?per_page=100", "--paginate")
	require.NoError(t, err)
	assert.JSONEq(t, `[{"a":1},{"a":2}]`, string(output))
	assert.Equal(t, []string{"repos/o/r/issues/1/timeline?per_page=100", "repositories/1/issues/1/timeline?per_page=100&page=2"}, fake.paths())
}

func TestListCommentsFallsBackToGraphQLWhenRESTIsExhausted(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 0, reset: now.Add(12 * time.Minute)}
	fake.respond = func(string, string) (int, map[string]string, string) {
		return 403, nil, `{"message":"API rate limit exceeded for user ID 1."}` + "\ngh: API rate limit exceeded for user ID 1. (HTTP 403)"
	}
	fake.graphql = func([]string) (string, error) {
		return `{"data":{"repository":{"issueOrPullRequest":{"comments":{"nodes":[{"databaseId":5,"url":"https://github.com/o/r/issues/1#issuecomment-5","body":"please also fix X","createdAt":"2026-11-28T18:00:00Z","author":{"login":"lsegal"}}],"pageInfo":{"hasNextPage":false,"endCursor":""}}}}}}`, nil
	}
	g := newRESTClient(fake, &now)
	comments, err := g.ListComments(context.Background(), "o/r", 1)
	require.NoError(t, err)
	require.Len(t, comments, 1)
	assert.Equal(t, "please also fix X", comments[0].Body)
	assert.Equal(t, "issuecomment-5", commentKey(comments[0]), "GraphQL comments key the same as REST ones")

	status := g.rest.status()
	assert.True(t, status.Limited)
	assert.Equal(t, now.Add(12*time.Minute).Unix(), status.Reset.Unix())

	// Until the reset, REST is not called at all.
	fake.clearCalls()
	_, err = g.ListComments(context.Background(), "o/r", 1)
	require.NoError(t, err)
	assert.Empty(t, fake.paths())
	_, err = g.run(context.Background(), "api", "repos/o/r/issues/1")
	assert.True(t, errors.Is(err, errGitHubRateLimited))
	assert.Contains(t, err.Error(), "until")

	// After it, REST is used again.
	now = now.Add(13 * time.Minute)
	fake.remaining = 5000
	fake.respond = func(string, string) (int, map[string]string, string) { return 200, nil, "[]" }
	_, err = g.ListComments(context.Background(), "o/r", 1)
	require.NoError(t, err)
	assert.NotEmpty(t, fake.paths())
	assert.False(t, g.rest.status().Limited)
}

func TestCommentsPostedWhileRateLimitedArriveAfterTheReset(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	limited := false
	var listings []string
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		if strings.HasPrefix(path, "repos/o/r/issues/comments?") {
			listings = append(listings, path)
			if limited {
				return 403, nil, "gh: API rate limit exceeded (HTTP 403)"
			}
			return 200, nil, "[" + commentJSON(7, 1, "posted during the outage", now.Add(-5*time.Minute)) + "]"
		}
		return 200, nil, "[]"
	}
	fake.graphql = func([]string) (string, error) { return "", fmt.Errorf("GraphQL unavailable too") }
	g := newRESTClient(fake, &now)
	ctx := context.Background()
	_, err := g.ListComments(ctx, "o/r", 1)
	require.NoError(t, err)

	limited = true
	fake.remaining, fake.reset = 0, now.Add(10*time.Minute)
	now = now.Add(time.Minute)
	_, err = g.ListComments(ctx, "o/r", 1)
	require.Error(t, err)

	limited = false
	now = now.Add(15 * time.Minute)
	fake.remaining, fake.reset = 5000, now.Add(time.Hour)
	comments, err := g.ListComments(ctx, "o/r", 1)
	require.NoError(t, err)
	require.Len(t, comments, 1)
	assert.Equal(t, "posted during the outage", comments[0].Body)
	require.Len(t, listings, 2, "the refused listing was skipped once REST was known to be exhausted")
	assert.Equal(t, listings[0], listings[1], "the listing resumes from the cursor it had before the outage")
}

func TestBackoffFactorFollowsTheBudgetLeft(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	rest := newGHREST()
	rest.now = func() time.Time { return now }
	assert.Equal(t, 1, rest.backoffFactor(), "an unknown budget does not slow polling")
	reset := fmt.Sprint(now.Add(30 * time.Minute).Unix())
	for remaining, want := range map[string]int{"4000": 1, "1000": 2, "400": 4, "0": 4} {
		rest.record(map[string]string{"x-ratelimit-remaining": remaining, "x-ratelimit-limit": "5000", "x-ratelimit-reset": reset})
		assert.Equal(t, want, rest.backoffFactor(), "remaining %s", remaining)
	}
	now = now.Add(31 * time.Minute)
	assert.Equal(t, 1, rest.backoffFactor(), "polling recovers once the window resets")
	assert.False(t, rest.status().Limited)
}

func TestReportAPIBudgetNotifiesOncePerEpisode(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	rest := newGHREST()
	rest.now = func() time.Time { return now }
	var logs []string
	var notices []core.GitHubRateLimit
	w := &Engine{githubAPI: rest, RateLimitNotice: func(status core.GitHubRateLimit) { notices = append(notices, status) }}
	w.Out = writerFunc(func(line string) { logs = append(logs, line) })
	reset := now.Add(10 * time.Minute)
	rest.markExhausted("core", reset)
	rest.rest.Add(3)
	assert.True(t, w.reportAPIBudget(1))
	assert.False(t, w.reportAPIBudget(2))
	w.logCheckFailure("issue #%d comment check failed: %v", 1, &rateLimitError{resource: "core", reset: reset})
	require.Len(t, notices, 1)
	assert.True(t, notices[0].Limited)
	joined := strings.Join(logs, "\n")
	assert.Contains(t, joined, "poll #1 GitHub API: 3 REST; REST 0 left, resets ")
	assert.Equal(t, 1, strings.Count(joined, "GitHub rate-limited until"))
	assert.NotContains(t, joined, "comment check failed")

	now = reset.Add(time.Second)
	assert.True(t, w.reportAPIBudget(3))
	require.Len(t, notices, 2)
	assert.False(t, notices[1].Limited)
	assert.Contains(t, strings.Join(logs, "\n"), "rate limit reset")
}

func TestSkipPollTickSlowsPollingWhileTheBudgetIsLow(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	rest := newGHREST()
	rest.now = func() time.Time { return now }
	w := &Engine{githubAPI: rest, Interval: 20 * time.Second, closureInterval: time.Minute, Out: writerFunc(func(string) {})}
	rest.record(map[string]string{"x-ratelimit-remaining": "1000", "x-ratelimit-limit": "5000", "x-ratelimit-reset": fmt.Sprint(now.Add(time.Hour).Unix())})
	var polled []int
	for tick := 1; tick <= 6; tick++ {
		if !w.skipPollTick(tick) {
			polled = append(polled, tick)
		}
	}
	assert.Equal(t, []int{2, 4, 6}, polled)
	assert.Equal(t, 2*time.Minute, w.activeWorkClosureInterval())
}

type writerFunc func(string)

func (f writerFunc) Write(p []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		f(line)
	}
	return len(p), nil
}
