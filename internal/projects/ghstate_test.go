package projects

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stateRepo is a repository's issues and pull requests as the REST API
// serves them to the state feed, with ETags so unchanged reads answer 304.
type stateRepo struct {
	issues map[int]*stateIssue
	pulls  map[int]*statePull
}

type stateIssue struct {
	state, body string
	comments    int
	updated     time.Time
	// crossRefs are the pull requests its timeline shows cross-referencing
	// it, as OWNER/REPO#N.
	crossRefs []string
}

type statePull struct {
	repo, state, body, base string
	merged                  bool
	updated                 time.Time
}

func (s *stateRepo) respond(path, etag string) (int, map[string]string, string) {
	body, ok := s.body(path)
	if !ok {
		return 404, nil, `{"message":"Not Found"}`
	}
	sum := sha256.Sum256([]byte(body))
	tag := fmt.Sprintf(`"%x"`, sum[:8])
	if etag == tag {
		return 304, map[string]string{"Etag": tag}, ""
	}
	return 200, map[string]string{"Etag": tag}, body
}

func (s *stateRepo) body(path string) (string, bool) {
	mustJSON := func(v any) string {
		out, _ := json.Marshal(v)
		return string(out)
	}
	if strings.HasPrefix(path, "repos/o/r/issues?") {
		var items []map[string]any
		for number, issue := range s.issues {
			items = append(items, map[string]any{"number": number, "body": issue.body, "updated_at": issue.updated})
		}
		for key, pull := range s.pulls {
			if pull.repo == "o/r" {
				items = append(items, map[string]any{"number": key, "body": pull.body, "updated_at": pull.updated, "pull_request": map[string]any{}})
			}
		}
		slices.SortFunc(items, func(a, b map[string]any) int {
			if order := b["updated_at"].(time.Time).Compare(a["updated_at"].(time.Time)); order != 0 {
				return order
			}
			return a["number"].(int) - b["number"].(int)
		})
		return mustJSON(items[:min(len(items), stateFeedPage)]), true
	}
	if rest, ok := strings.CutPrefix(path, "repos/o/r/issues/"); ok {
		number, suffix, _ := strings.Cut(rest, "/")
		n, _ := strconv.Atoi(number)
		issue := s.issues[n]
		if issue == nil {
			return "", false
		}
		if suffix == "" {
			return mustJSON(map[string]any{"state": issue.state, "body": issue.body, "comments": issue.comments}), true
		}
		var events []map[string]any
		for _, ref := range issue.crossRefs {
			repo, num, _ := strings.Cut(ref, "#")
			pn, _ := strconv.Atoi(num)
			pull := s.pulls[pn]
			events = append(events, map[string]any{"event": "cross-referenced", "source": map[string]any{"issue": map[string]any{
				"number": pn, "state": pull.state, "body": pull.body, "repository": map[string]any{"full_name": repo}, "pull_request": map[string]any{},
			}}})
		}
		return mustJSON(events), true
	}
	for _, repo := range []string{"o/r", "fork/r"} {
		if num, ok := strings.CutPrefix(path, "repos/"+repo+"/pulls/"); ok {
			n, _ := strconv.Atoi(num)
			pull := s.pulls[n]
			if pull == nil || pull.repo != repo {
				return "", false
			}
			object := map[string]any{"state": pull.state, "body": pull.body, "draft": false, "additions": 3, "deletions": 1,
				"comments": 2, "review_comments": 0, "head": map[string]any{"sha": "h" + num},
				"base": map[string]any{"ref": pull.base, "repo": map[string]any{"default_branch": "main"}}}
			if pull.merged {
				object["merged_at"] = "2026-11-28T18:00:00Z"
				object["merge_commit_sha"] = "m" + num
			}
			return mustJSON(object), true
		}
	}
	return "", false
}

// assertOnlyREST fails when any recorded call was not a gh REST read.
func assertOnlyREST(t *testing.T, fake *fakeGitHub) {
	t.Helper()
	fake.mu.Lock()
	defer fake.mu.Unlock()
	for _, call := range fake.calls {
		rest := len(call) > 2 && call[0] == "api" && call[1] == "-i" && strings.HasPrefix(call[2], "repos/")
		rateLimit := len(call) == 2 && call[0] == "api" && call[1] == "rate_limit"
		assert.True(t, rest || rateLimit, "every state read is gh REST, got %v", call)
	}
}

func readPaths(fake *fakeGitHub) (listings int, others []string) {
	for _, path := range fake.paths() {
		if strings.HasPrefix(path, "repos/o/r/issues?") {
			listings++
			continue
		}
		others = append(others, path)
	}
	return listings, others
}

func TestSharedWorkStateFansOutOneListingToEveryJob(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	repo := &stateRepo{
		issues: map[int]*stateIssue{
			1: {state: "open", body: "fix one", comments: 1, updated: now.Add(-time.Hour), crossRefs: []string{"o/r#10", "o/r#11"}},
			2: {state: "closed", body: "fix two", updated: now.Add(-time.Hour), crossRefs: []string{"o/r#20"}},
			3: {state: "open", body: "fix three", comments: 4, updated: now.Add(-time.Hour), crossRefs: []string{"fork/r#30"}},
		},
		pulls: map[int]*statePull{
			10: {repo: "o/r", state: "open", body: "Closes #1\n- [x] a\n- [ ] b", base: "main", updated: now.Add(-time.Hour)},
			11: {repo: "o/r", state: "open", body: "mentions #1", base: "main", updated: now.Add(-time.Hour)},
			20: {repo: "o/r", state: "closed", body: "Fixes #2", base: "main", merged: true, updated: now.Add(-time.Hour)},
			30: {repo: "fork/r", state: "open", body: "Closes o/r#3", base: "issue-2-branch", updated: now.Add(-time.Hour)},
		},
	}
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour), respond: repo.respond}
	g := newRESTClient(fake, &now)
	shared := withSharedWorkState(context.Background(), false)
	states := map[int]OriginatingWorkState{}
	for _, number := range []int{1, 2, 3} {
		state, err := g.OriginatingWorkState(shared, "o/r", number)
		require.NoError(t, err)
		states[number] = state
	}

	one := states[1]
	assert.Equal(t, "open", one.IssueState)
	assert.Equal(t, "fix one", one.IssueBody)
	assert.Equal(t, 1, one.IssueComments)
	require.Len(t, one.PullRequests, 1, "a pull request that only mentions the issue is not its work")
	assert.Equal(t, PullRequestWorkState{Repository: "o/r", Number: 10, State: "open", Additions: 3, Deletions: 1, HeadSHA: "h10", Comments: 2, TasksDone: 1, TasksTotal: 2}, one.PullRequests[0])
	require.Len(t, states[2].PullRequests, 1)
	assert.True(t, states[2].PullRequests[0].Merged)
	assert.Equal(t, "m20", states[2].PullRequests[0].MergeCommitSHA)
	require.Len(t, states[3].PullRequests, 1, "a fork's pull request closing the issue by its full reference counts")
	assert.Equal(t, "fork/r", states[3].PullRequests[0].Repository)
	assert.True(t, states[3].PullRequests[0].Stacked)

	// Nothing changed: the three jobs' ticks share one listing, answered 304.
	fake.clearCalls()
	g.rest.takeCounts()
	now = now.Add(30 * time.Second)
	for _, number := range []int{1, 2, 3} {
		_, err := g.OriginatingWorkState(shared, "o/r", number)
		require.NoError(t, err)
	}
	listings, others := readPaths(fake)
	assert.Equal(t, 1, listings, "three jobs' ticks share one listing")
	assert.Empty(t, others, "an unchanged repository rereads no issue")
	assert.Equal(t, apiCounts{NotModified: 1}, g.rest.takeCounts())

	// Pull request #10 merges: only its issue is read again.
	fake.clearCalls()
	now = now.Add(30 * time.Second)
	repo.pulls[10].state, repo.pulls[10].merged, repo.pulls[10].updated = "closed", true, now
	for _, number := range []int{1, 2, 3} {
		state, err := g.OriginatingWorkState(shared, "o/r", number)
		require.NoError(t, err)
		states[number] = state
	}
	listings, others = readPaths(fake)
	assert.Equal(t, 1, listings)
	for _, path := range others {
		assert.True(t, strings.HasPrefix(path, "repos/o/r/issues/1") || strings.HasPrefix(path, "repos/o/r/pulls/10"), "only issue #1's state is reread, got %s", path)
	}
	require.Len(t, states[1].PullRequests, 1)
	assert.True(t, states[1].PullRequests[0].Merged)

	// A new pull request that closes issue #2 rereads issue #2.
	fake.clearCalls()
	now = now.Add(30 * time.Second)
	repo.pulls[21] = &statePull{repo: "o/r", state: "open", body: "Closes #2", base: "main", updated: now}
	repo.issues[2].crossRefs = append(repo.issues[2].crossRefs, "o/r#21")
	state, err := g.OriginatingWorkState(shared, "o/r", 2)
	require.NoError(t, err)
	assert.Len(t, state.PullRequests, 2)
	_, others = readPaths(fake)
	assert.Contains(t, others, "repos/o/r/issues/2")
	assert.NotContains(t, others, "repos/o/r/issues/1")
	assert.NotContains(t, others, "repos/o/r/issues/3")
	assertOnlyREST(t, fake)
}

func TestSharedWorkStateNudgeRereadsTheIssueAtOnce(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	repo := &stateRepo{
		issues: map[int]*stateIssue{1: {state: "open", body: "b", updated: now.Add(-time.Hour)}},
		pulls:  map[int]*statePull{},
	}
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour), respond: repo.respond}
	g := newRESTClient(fake, &now)
	shared := withSharedWorkState(context.Background(), false)
	_, err := g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)

	repo.issues[1].state, repo.issues[1].updated = "closed", now
	fake.clearCalls()
	state, err := g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "open", state.IssueState, "within the refresh window the shared read is reused")
	assert.Empty(t, fake.paths())

	state, err = g.OriginatingWorkState(withSharedWorkState(context.Background(), true), "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "closed", state.IssueState)
	assert.Contains(t, fake.paths(), "repos/o/r/issues/1")
	assertOnlyREST(t, fake)
}

func TestSharedWorkStateRereadsEveryIssueWhenTheListingMaySkipUpdates(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	repo := &stateRepo{issues: map[int]*stateIssue{1: {state: "open", body: "b", updated: now.Add(-time.Hour)}}, pulls: map[int]*statePull{}}
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour), respond: repo.respond}
	g := newRESTClient(fake, &now)
	shared := withSharedWorkState(context.Background(), false)
	_, err := g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)

	// A full page of newer updates hides whether issue #1 changed.
	now = now.Add(30 * time.Second)
	for i := range stateFeedPage {
		repo.issues[1000+i] = &stateIssue{state: "open", updated: now}
	}
	repo.issues[1].state = "closed"
	fake.clearCalls()
	state, err := g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "closed", state.IssueState)
	assertOnlyREST(t, fake)
}

func TestOriginatingWorkStateWaitsForTheResetWhenRESTIsExhausted(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 0, reset: now.Add(12 * time.Minute)}
	fake.respond = func(string, string) (int, map[string]string, string) {
		return 403, nil, `{"message":"API rate limit exceeded for user ID 1."}` + "\ngh: API rate limit exceeded for user ID 1. (HTTP 403)"
	}
	g := newRESTClient(fake, &now)
	for _, ctx := range []context.Context{context.Background(), withSharedWorkState(context.Background(), false)} {
		_, err := g.OriginatingWorkState(ctx, "o/r", 7)
		require.Error(t, err)
		assert.True(t, errors.Is(err, errGitHubRateLimited), "%v", err)
	}
	assertOnlyREST(t, fake)
}
