package projects

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ghRoutes fakes `gh` by answering each request with the first route whose
// prefix matches its path, failing the test on any request no route covers.
type ghRoute struct {
	prefix string
	output string
	err    error
}

func ghRoutes(t *testing.T, routes ...ghRoute) GHCLI {
	t.Helper()
	return GHCLI{runCommand: func(_ context.Context, args ...string) ([]byte, error) {
		for _, route := range routes {
			if strings.HasPrefix(args[1], route.prefix) {
				return []byte(route.output), route.err
			}
		}
		t.Errorf("unexpected request %v", args)
		return nil, errors.New("unexpected request")
	}}
}

func TestGHCLIMentionReadsReportGitHubFailures(t *testing.T) {
	boom := errors.New("exit status 1")
	since := time.Date(2026, 10, 6, 6, 0, 0, 0, time.UTC)
	ctx := context.Background()
	recentComments := func(g GHCLI) error { _, err := g.RecentComments(ctx, "o/r", since); return err }
	closingIssues := func(g GHCLI) error { _, err := g.ClosingIssues(ctx, "o/r", 12); return err }
	recentReviews := func(g GHCLI) error { _, err := g.RecentReviewComments(ctx, "o/r", since); return err }
	listReviews := func(g GHCLI) error { _, err := g.ListReviewComments(ctx, "o/r", 12); return err }
	reviewCommentReaction := func(g GHCLI) error { return g.AddReviewCommentReaction(ctx, "o/r", 42, "eyes") }
	reviewReaction := func(g GHCLI) error { return g.AddReviewReaction(ctx, "o/r", "PRR_6", "eyes") }
	openPull := `[{"number":12,"updated_at":"2026-10-06T07:00:00Z"}]`
	for _, c := range []struct {
		name   string
		call   func(GHCLI) error
		routes []ghRoute
		want   string
	}{
		{"recent comments listing", recentComments, []ghRoute{{"repos/o/r/issues/comments?", "rate limited", boom}}, "list recent comments in o/r: exit status 1: rate limited"},
		{"recent comments JSON", recentComments, []ghRoute{{"repos/o/r/issues/comments?", "{", nil}}, "decode recent comments in o/r"},
		{"closing issues read", closingIssues, []ghRoute{{"repos/o/r/issues/12", "Not Found", boom}}, "read #12: exit status 1: Not Found"},
		{"closing issues JSON", closingIssues, []ghRoute{{"repos/o/r/issues/12", `{"body":`, nil}}, "decode #12"},
		{"recent review comments listing", recentReviews, []ghRoute{{"repos/o/r/pulls/comments?", "rate limited", boom}}, "list recent review comments in o/r: exit status 1: rate limited"},
		{"recent review comments JSON", recentReviews, []ghRoute{{"repos/o/r/pulls/comments?", "{", nil}}, "decode recent review comments in o/r"},
		{"open pull requests listing", recentReviews, []ghRoute{{"repos/o/r/pulls/comments?", "[]", nil}, {"repos/o/r/pulls?", "server error", boom}}, "list recently updated pull requests in o/r: exit status 1: server error"},
		{"open pull requests JSON", recentReviews, []ghRoute{{"repos/o/r/pulls/comments?", "[]", nil}, {"repos/o/r/pulls?", "{", nil}}, "decode recently updated pull requests in o/r"},
		{"recent reviews listing", recentReviews, []ghRoute{{"repos/o/r/pulls/comments?", "[]", nil}, {"repos/o/r/pulls?", openPull, nil}, {"repos/o/r/pulls/12/reviews", "gone", boom}}, "list reviews on #12: exit status 1: gone"},
		{"review comments listing", listReviews, []ghRoute{{"repos/o/r/pulls/12/comments", "gone", boom}}, "list review comments on #12: exit status 1: gone"},
		{"review comments JSON", listReviews, []ghRoute{{"repos/o/r/pulls/12/comments", "{", nil}}, "decode review comments on #12"},
		{"reviews JSON", listReviews, []ghRoute{{"repos/o/r/pulls/12/comments", "[]", nil}, {"repos/o/r/pulls/12/reviews", "{", nil}}, "decode reviews on #12"},
		{"review comment reaction", reviewCommentReaction, []ghRoute{{"repos/o/r/pulls/comments/42/reactions", "forbidden", boom}}, "react to review comment 42: exit status 1: forbidden"},
		{"review reaction", reviewReaction, []ghRoute{{"graphql", "forbidden", boom}}, "react to review PRR_6 in o/r: exit status 1: forbidden"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := c.call(ghRoutes(t, c.routes...))
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestGHCLIRecentListingsSkipCommentsWithoutANumber(t *testing.T) {
	since := time.Date(2026, 10, 6, 6, 0, 0, 0, time.UTC)
	g := ghRoutes(t,
		ghRoute{"repos/o/r/issues/comments?", `[{"id":1,"issue_url":"https://api.github.com/repos/o/r/issues/x"},{"id":2,"body":"kept","issue_url":"https://api.github.com/repos/o/r/issues/5","updated_at":"2026-10-06T07:00:00Z"}]`, nil},
		ghRoute{"repos/o/r/pulls/comments?", `[{"id":3,"pull_request_url":"https://api.github.com/repos/o/r/pulls/"},{"id":4,"body":"kept","pull_request_url":"https://api.github.com/repos/o/r/pulls/6","updated_at":"2026-10-06T07:00:00Z"}]`, nil},
		ghRoute{"repos/o/r/pulls?", `[]`, nil},
	)
	comments, err := g.RecentComments(context.Background(), "o/r", since)
	require.NoError(t, err)
	require.Len(t, comments, 1)
	assert.Equal(t, int64(2), comments[0].ID)
	assert.Equal(t, 5, comments[0].Number)

	reviews, err := g.RecentReviewComments(context.Background(), "o/r", since)
	require.NoError(t, err)
	require.Len(t, reviews, 1)
	assert.Equal(t, int64(4), reviews[0].ID)
	assert.Equal(t, 6, reviews[0].Number)
	assert.Equal(t, ReviewComment, reviews[0].Kind)
}

func TestListReviewCommentsThroughTheRESTFeedAddsReviewBodies(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	reviewsFail := false
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		switch {
		case strings.HasPrefix(path, "repos/o/r/pulls/12/reviews"):
			if reviewsFail {
				return 500, nil, `{"message":"Server Error"}`
			}
			return 200, nil, `[{"id":6,"html_url":"https://github.com/o/r/pull/12#pullrequestreview-6","body":"looks good","state":"COMMENTED","submitted_at":"2026-11-28T17:00:00Z","user":{"login":"lsegal"}}]`
		case strings.HasPrefix(path, "repos/o/r/pulls/12/comments"):
			return 200, nil, `[{"id":42,"html_url":"https://github.com/o/r/pull/12#discussion_r42","body":"inline","pull_request_url":"https://api.github.com/repos/o/r/pulls/12","created_at":"2026-11-28T17:30:00Z","updated_at":"2026-11-28T17:30:00Z","user":{"login":"lsegal"}}]`
		case strings.HasPrefix(path, "repos/o/r/pulls/comments?"):
			return 200, nil, `[]`
		}
		return 404, nil, `{"message":"Not Found"}`
	}
	g := newRESTClient(fake, &now)
	comments, err := g.ListReviewComments(context.Background(), "o/r", 12)
	require.NoError(t, err)
	require.Len(t, comments, 2)
	assert.Equal(t, "looks good", comments[0].Body, "the older review body comes first")
	assert.Equal(t, int64(6), comments[0].ID)
	assert.Equal(t, "inline", comments[1].Body)
	assert.Equal(t, int64(42), comments[1].ID)

	reviewsFail = true
	_, err = g.ListReviewComments(context.Background(), "o/r", 12)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list review comments on #12")
	assert.Contains(t, err.Error(), "list reviews on #12")
}

func TestMentionLocationNamesEachKindOfComment(t *testing.T) {
	assert.Equal(t, "a comment", mentionLocation(ConversationComment))
	assert.Equal(t, "a review comment", mentionLocation(ReviewComment))
	assert.Equal(t, "a review", mentionLocation(ReviewBody))
	assert.Empty(t, mentionLocationSuffix(ConversationComment))
	assert.Equal(t, " in a review", mentionLocationSuffix(ReviewBody))
}

func TestReviewMentionOnGitHubReportsAListingFailure(t *testing.T) {
	comments := newFakeCommentClient()
	comments.listErr = errors.New("thread down")
	found, err := reviewMentionOnGitHub(context.Background(), comments, "o/r", 12, "@/aviary:SELF", "lsegal")
	require.EqualError(t, err, "thread down")
	assert.False(t, found)
}

func TestReactToMentionLogsAFailedReaction(t *testing.T) {
	comments := newFakeCommentClient()
	comments.reactErr = errors.New("forbidden")
	var out bytes.Buffer
	w := &Engine{Identity: "SELF", Comments: comments, Out: &out}
	w.reactToMention(context.Background(), "o/r", RecentComment{ID: 42, Kind: ReviewComment, Number: 12})
	assert.Contains(t, out.String(), "o/r#12 failed to react to mention of instance SELF in a review comment: forbidden")
	assert.Empty(t, comments.reactions)
}

func TestScanMentionStreamRewindsToAMentionItCouldNotVerify(t *testing.T) {
	start := time.Date(2026, 10, 6, 6, 0, 0, 0, time.UTC)
	mentions := newFakeMentionSource()
	mentions.closingErr = errors.New("graphql down")
	var out bytes.Buffer
	w := &Engine{Identity: "SELF", AllowedCommenters: []string{"lsegal"}, Mentions: mentions, Comments: newFakeCommentClient(), Out: &out}
	scan := newMentionScan(start)
	// The listing is not in update order: a comment edited later comes
	// before the mention, so the scan's cursor has already moved past the
	// mention when verifying it fails.
	later := RecentComment{ID: 1, Kind: ReviewComment, Number: 9, Body: "unrelated", Author: "lsegal", CreatedAt: start, UpdatedAt: start.Add(10 * time.Minute)}
	mention := RecentComment{ID: 2, Kind: ReviewComment, Number: 9, Body: "@/aviary:SELF please look", Author: "lsegal", CreatedAt: start.Add(time.Minute), UpdatedAt: start.Add(time.Minute)}
	stream := mentionStream{repo: "o/r", cursor: "o/r reviews", label: "review comments", list: func(context.Context, string, time.Time) ([]RecentComment, error) {
		return []RecentComment{later, mention}, nil
	}}
	poll := mentionPoll{listed: map[string]bool{}, directMentions: map[string]bool{}}
	w.scanMentionStream(context.Background(), scan, stream, poll)

	assert.Equal(t, mention.UpdatedAt.Add(-mentionScanOverlap), scan.since["o/r reviews"], "the next scan starts back at the unverified mention")
	assert.False(t, scan.seeded["o/r reviews"], "a stopped scan does not count as seeding the cursor")
	assert.False(t, scan.handled[mentionScanKey{kind: ReviewComment, id: 2}])
	assert.Empty(t, poll.directMentions)
	assert.Contains(t, out.String(), "o/r#9 failed to read which issues it closes: graphql down")
}
