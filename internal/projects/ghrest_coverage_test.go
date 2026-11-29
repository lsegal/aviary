package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scriptedGH is a GHCLI whose every call is answered by answer, recording the
// calls made.
func scriptedGH(rest *ghREST, answer func(args []string) ([]byte, error)) (GHCLI, *[][]string) {
	var calls [][]string
	run := func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, append([]string(nil), args...))
		return answer(args)
	}
	return GHCLI{Binary: "gh", runCommand: run, rest: rest}, &calls
}

func fixedREST(now time.Time) *ghREST {
	rest := newGHREST()
	rest.now = func() time.Time { return now }
	return rest
}

func TestRateLimitErrorDescribesResourceAndReset(t *testing.T) {
	reset := time.Date(2026, 11, 28, 18, 30, 0, 0, time.UTC)
	assert.Equal(t, "GitHub REST rate limit exhausted", (&rateLimitError{resource: "core"}).Error())
	assert.Equal(t, "GitHub REST rate limit exhausted", (&rateLimitError{}).Error())
	assert.Equal(t, "GitHub search rate limit exhausted", (&rateLimitError{resource: "search"}).Error())
	assert.Equal(t, "GitHub search rate limit exhausted until "+reset.Local().Format("15:04"), (&rateLimitError{resource: "search", reset: reset}).Error())
	assert.True(t, restRateLimited(fmt.Errorf("wrapped: %w", &rateLimitError{})))
	assert.False(t, restRateLimited(errors.New("other")))
}

func TestTakeCountsOnNilRESTIsZero(t *testing.T) {
	var rest *ghREST
	assert.Equal(t, apiCounts{}, rest.takeCounts())
}

func TestRestPathAndResourceClassifyCalls(t *testing.T) {
	for _, tc := range []struct {
		args []string
		path string
		ok   bool
	}{
		{[]string{"api", "repos/o/r"}, "repos/o/r", true},
		// restPath does not know flag arities, so a flag's value reads as the path.
		{[]string{"api", "-X", "POST", "repos/o/r/issues"}, "POST", true},
		{[]string{"api", "--method", "repos/o/r/labels"}, "repos/o/r/labels", true},
		{[]string{"api", "graphql", "-f", "query=x"}, "", false},
		{[]string{"api", "-i", "graphql"}, "", false},
		{[]string{"api", "-i"}, "", false},
		{[]string{"api"}, "", false},
		{[]string{"pr", "view", "1"}, "", false},
	} {
		path, ok := restPath(tc.args)
		assert.Equal(t, tc.ok, ok, "%v", tc.args)
		assert.Equal(t, tc.path, path, "%v", tc.args)
	}
	assert.Equal(t, "search", restResource("search/issues?q=x"))
	assert.Equal(t, "search", restResource("/search/issues?q=x"))
	assert.Equal(t, "core", restResource("repos/o/r/issues"))
	assert.Equal(t, "core", restResource("/repos/o/search/x"))
}

func TestConditionalGETAcceptsOnlyPlainReads(t *testing.T) {
	path, paginate, ok := conditionalGET([]string{"api", "repos/o/r", "--paginate"})
	assert.True(t, ok)
	assert.True(t, paginate)
	assert.Equal(t, "repos/o/r", path)

	path, paginate, ok = conditionalGET([]string{"api", "repos/o/r"})
	assert.True(t, ok)
	assert.False(t, paginate)
	assert.Equal(t, "repos/o/r", path)

	for _, args := range [][]string{
		{"api"},
		{"pr", "view"},
		{"api", "-X", "POST"},
		{"api", "graphql"},
		{"api", "repos/o/r", "--jq", ".x"},
	} {
		_, _, ok := conditionalGET(args)
		assert.False(t, ok, "%v", args)
	}
}

func TestParseIncludedResponseHandlesMissingStatusAndLFHeaders(t *testing.T) {
	status, header, body := parseIncludedResponse([]byte(`{"a":1}`))
	assert.Zero(t, status)
	assert.Empty(t, header)
	assert.Equal(t, `{"a":1}`, string(body))

	status, header, body = parseIncludedResponse([]byte("HTTP/1.1 200 OK\nETag: \"x\"\nbogus line\n\n[1]"))
	assert.Equal(t, 200, status)
	assert.Equal(t, map[string]string{"etag": `"x"`}, header)
	assert.Equal(t, "[1]", string(body))

	status, header, body = parseIncludedResponse([]byte("HTTP/2.0 204\r\nX-Ratelimit-Remaining: 3"))
	assert.Equal(t, 204, status)
	assert.Equal(t, "3", header["x-ratelimit-remaining"])
	assert.Nil(t, body)

	status, _, _ = parseIncludedResponse([]byte("HTTP/2.0\r\n\r\n"))
	assert.Zero(t, status, "a status line without a code reports none")
}

func TestStoreEvictsLeastRecentlyUsedEntries(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	rest := fixedREST(now)
	for i := range restCacheEntries {
		rest.cache[fmt.Sprintf("p%d", i)] = &restCacheEntry{used: now.Add(time.Duration(i) * time.Second)}
	}
	// p0 and p1 are the oldest; p0 is touched again so p1 and p2 go instead.
	rest.cache["p0"].used = now.Add(time.Hour)
	rest.store("new1", &restCacheEntry{used: now.Add(2 * time.Hour)})
	rest.store("new2", &restCacheEntry{used: now.Add(2 * time.Hour)})
	assert.Len(t, rest.cache, restCacheEntries)
	assert.Contains(t, rest.cache, "p0")
	assert.NotContains(t, rest.cache, "p1")
	assert.NotContains(t, rest.cache, "p2")
	assert.Contains(t, rest.cache, "p3")
	assert.Contains(t, rest.cache, "new1")
	assert.Contains(t, rest.cache, "new2")
}

func TestReadResetUsesKnownBudgetWithoutACall(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	rest := fixedREST(now)
	reset := now.Add(7 * time.Minute)
	rest.markExhausted("core", reset)
	g, calls := scriptedGH(rest, func([]string) ([]byte, error) { return nil, errors.New("unexpected") })
	assert.Equal(t, reset, rest.readReset(context.Background(), g, "core"))
	assert.Empty(t, *calls)
}

func TestReadResetParsesRateLimitAndFallsBack(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fallback := now.Add(secondaryRateLimitBackoff)
	reset := now.Add(20 * time.Minute).Truncate(time.Second)
	for name, tc := range map[string]struct {
		output   string
		err      error
		resource string
		want     time.Time
	}{
		"parsed":       {fmt.Sprintf(`{"resources":{"search":{"limit":30,"remaining":0,"reset":%d}}}`, reset.Unix()), nil, "search", reset},
		"call fails":   {"", errors.New("boom"), "core", fallback},
		"bad JSON":     {"not json", nil, "core", fallback},
		"missing":      {fmt.Sprintf(`{"resources":{"search":{"reset":%d}}}`, reset.Unix()), nil, "core", fallback},
		"zero reset":   {`{"resources":{"core":{"reset":0}}}`, nil, "core", fallback},
		"stale budget": {fmt.Sprintf(`{"resources":{"core":{"reset":%d}}}`, reset.Unix()), nil, "core", reset},
	} {
		t.Run(name, func(t *testing.T) {
			rest := fixedREST(now)
			if name == "stale budget" {
				// A spent budget whose reset already passed is asked again.
				rest.budgets["core"] = restBudget{known: true, remaining: 0, reset: now.Add(-time.Minute)}
			}
			g, calls := scriptedGH(rest, func([]string) ([]byte, error) { return []byte(tc.output), tc.err })
			assert.True(t, tc.want.Equal(rest.readReset(context.Background(), g, tc.resource)))
			require.Len(t, *calls, 1)
			assert.Equal(t, []string{"api", "rate_limit"}, (*calls)[0])
		})
	}
}

func TestRefusalClassifiesRateLimits(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	ctx := context.Background()
	callErr := errors.New("exit status 1")

	t.Run("secondary", func(t *testing.T) {
		rest := fixedREST(now)
		g, calls := scriptedGH(rest, func([]string) ([]byte, error) { return nil, errors.New("unexpected") })
		err := rest.refusal(ctx, g, "core", []byte("gh: You have exceeded a Secondary Rate Limit. (HTTP 403)\n"), callErr)
		require.True(t, restRateLimited(err))
		var limited *rateLimitError
		require.ErrorAs(t, err, &limited)
		assert.Equal(t, now.Add(secondaryRateLimitBackoff), limited.reset)
		assert.Contains(t, err.Error(), "Secondary Rate Limit. (HTTP 403)")
		assert.Empty(t, *calls, "a secondary limit backs off without asking rate_limit")
		assert.Error(t, rest.exhausted("core"))
	})

	t.Run("primary", func(t *testing.T) {
		rest := fixedREST(now)
		reset := now.Add(25 * time.Minute).Truncate(time.Second)
		g, calls := scriptedGH(rest, func([]string) ([]byte, error) {
			return fmt.Appendf(nil, `{"resources":{"search":{"reset":%d}}}`, reset.Unix()), nil
		})
		err := rest.refusal(ctx, g, "search", []byte("gh: API rate limit exceeded for user. (HTTP 403)"), callErr)
		var limited *rateLimitError
		require.ErrorAs(t, err, &limited)
		assert.Equal(t, "search", limited.resource)
		assert.True(t, reset.Equal(limited.reset))
		assert.Len(t, *calls, 1)
		assert.Error(t, rest.exhausted("search"))
		assert.NoError(t, rest.exhausted("core"))
	})

	t.Run("other", func(t *testing.T) {
		rest := fixedREST(now)
		g, _ := scriptedGH(rest, func([]string) ([]byte, error) { return nil, nil })
		assert.Same(t, callErr, rest.refusal(ctx, g, "core", []byte("gh: Not Found (HTTP 404)"), callErr))
		assert.NoError(t, rest.exhausted("core"))
	})
}

func TestDoRoutesCallsThroughTheSharedState(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	ctx := context.Background()

	t.Run("leaves non-REST calls to the plain runner", func(t *testing.T) {
		rest := fixedREST(now)
		g, calls := scriptedGH(rest, func([]string) ([]byte, error) { return []byte("ok"), nil })
		for _, args := range [][]string{{"pr", "view", "1"}, {"api", "graphql", "-f", "q=1"}, {"api", "rate_limit"}} {
			_, handled, err := rest.do(ctx, g, args)
			assert.False(t, handled, "%v", args)
			assert.NoError(t, err)
		}
		assert.Empty(t, *calls)
		output, err := g.run(ctx, "api", "rate_limit")
		require.NoError(t, err)
		assert.Equal(t, "ok", string(output))
		assert.Equal(t, apiCounts{}, rest.takeCounts(), "the free rate_limit endpoint is not counted")
	})

	t.Run("runs writes directly and counts them", func(t *testing.T) {
		rest := fixedREST(now)
		g, calls := scriptedGH(rest, func([]string) ([]byte, error) { return []byte(`{"id":1}`), nil })
		output, handled, err := rest.do(ctx, g, []string{"api", "repos/o/r/issues/1/comments", "-f", "body=hi"})
		require.NoError(t, err)
		assert.True(t, handled)
		assert.Equal(t, `{"id":1}`, string(output))
		assert.Equal(t, [][]string{{"api", "repos/o/r/issues/1/comments", "-f", "body=hi"}}, *calls)
		assert.Equal(t, apiCounts{REST: 1}, rest.takeCounts())
	})

	t.Run("turns a rate-limited write into a refusal", func(t *testing.T) {
		rest := fixedREST(now)
		g, _ := scriptedGH(rest, func(args []string) ([]byte, error) {
			return []byte("gh: secondary rate limit (HTTP 403)"), errors.New("exit status 1")
		})
		_, handled, err := rest.do(ctx, g, []string{"api", "search/issues?q=x", "--jq", ".items"})
		assert.True(t, handled)
		assert.True(t, restRateLimited(err))
		assert.Error(t, rest.exhausted("search"))

		// Until the backoff passes, the next search is refused without a call.
		g2, calls := scriptedGH(rest, func([]string) ([]byte, error) { return nil, errors.New("unexpected") })
		_, handled, err = rest.do(ctx, g2, []string{"api", "search/issues?q=y"})
		assert.True(t, handled)
		assert.True(t, restRateLimited(err))
		assert.Empty(t, *calls)
		assert.Equal(t, apiCounts{REST: 1, Skipped: 1}, rest.takeCounts())
	})

	t.Run("returns other write failures unchanged", func(t *testing.T) {
		rest := fixedREST(now)
		callErr := errors.New("exit status 1")
		g, _ := scriptedGH(rest, func([]string) ([]byte, error) { return []byte("gh: Not Found (HTTP 404)"), callErr })
		output, handled, err := rest.do(ctx, g, []string{"api", "-X", "DELETE", "repos/o/r/labels/x"})
		assert.True(t, handled)
		assert.Same(t, callErr, err)
		assert.Equal(t, "gh: Not Found (HTTP 404)", string(output))
	})
}

func TestGetPageReportsNonHTTPFailuresAndBodilessOutput(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	ctx := context.Background()

	rest := fixedREST(now)
	callErr := errors.New("context deadline exceeded")
	g, _ := scriptedGH(rest, func([]string) ([]byte, error) { return []byte("timed out"), callErr })
	output, err := g.run(ctx, "api", "repos/o/r/issues/1")
	assert.Same(t, callErr, err)
	assert.Equal(t, "timed out", string(output))

	rest = fixedREST(now)
	g, _ = scriptedGH(rest, func([]string) ([]byte, error) { return []byte(`{"plain":true}`), nil })
	output, err = g.run(ctx, "api", "repos/o/r/issues/1")
	require.NoError(t, err)
	assert.Equal(t, `{"plain":true}`, string(output))
	assert.Empty(t, rest.cache, "a response without headers has no ETag to cache")
}

func TestFeedCommentsReportsReadAndDecodeFailures(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	ctx := context.Background()

	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	fake.respond = func(string, string) (int, map[string]string, string) {
		return 404, nil, `{"message":"Not Found"}`
	}
	g := newRESTClient(fake, &now)
	_, err := g.ListComments(ctx, "o/r", 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Not Found")

	fake.respond = func(string, string) (int, map[string]string, string) { return 200, nil, `{"not":"a list"}` }
	g = newRESTClient(fake, &now)
	_, err = g.ListComments(ctx, "o/r", 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode")
}

func TestFeedCommentsForgetsIdleIssuesAndSortsByTimeThenID(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	at := now.Add(-time.Hour)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(2 * time.Hour)}
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		switch path {
		case "repos/o/r/issues/1/comments":
			return 200, nil, "[" + commentJSON(5, 1, "b", at) + "," + commentJSON(3, 1, "a", at) + "," + commentJSON(9, 1, "first", at.Add(-time.Minute)) + "]"
		}
		return 200, nil, "[]"
	}
	g := newRESTClient(fake, &now)
	ctx := context.Background()
	comments, err := g.ListComments(ctx, "o/r", 1)
	require.NoError(t, err)
	var bodies []string
	for _, comment := range comments {
		bodies = append(bodies, comment.Body)
	}
	assert.Equal(t, []string{"first", "a", "b"}, bodies)

	now = now.Add(commentFeedIdle + time.Minute)
	_, err = g.ListComments(ctx, "o/r", 2)
	require.NoError(t, err)
	feed := g.rest.feed("o/r", conversationFeed)
	assert.NotContains(t, feed.issues, 1, "an issue nobody asked about is forgotten")
	assert.Contains(t, feed.issues, 2)
}

func TestFeedCommentNumberReadsTheMatchingURL(t *testing.T) {
	comment := feedComment{IssueURL: "https://api.github.com/repos/o/r/issues/12", PullRequestURL: "https://api.github.com/repos/o/r/pulls/34"}
	assert.Equal(t, 12, comment.number(conversationFeed))
	assert.Equal(t, 34, comment.number(reviewFeed))
	assert.Zero(t, feedComment{IssueURL: "https://api.github.com/repos/o/r/issues/x"}.number(conversationFeed))
	assert.Zero(t, feedComment{}.number(reviewFeed))
}

func TestRefreshFeedKeepsCursorWhenListingFails(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(2 * time.Hour)}
	listing := `not json`
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		if strings.HasPrefix(path, "repos/o/r/issues/comments?") {
			return 200, nil, listing
		}
		return 200, nil, "[]"
	}
	g := newRESTClient(fake, &now)
	ctx := context.Background()
	_, err := g.ListComments(ctx, "o/r", 1)
	require.NoError(t, err)
	since := g.rest.feed("o/r", conversationFeed).since

	now = now.Add(time.Minute)
	_, err = g.ListComments(ctx, "o/r", 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode recent comments in o/r")
	assert.Equal(t, since, g.rest.feed("o/r", conversationFeed).since)
}
