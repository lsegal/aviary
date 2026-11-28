package projects

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// graphQLQueryArg returns the query a `gh api graphql` call sends.
func graphQLQueryArg(args []string) string {
	for _, arg := range args {
		if query, ok := strings.CutPrefix(arg, "query="); ok {
			return query
		}
	}
	return ""
}

var graphQLAliasPattern = regexp.MustCompile(`i(\d+):issueOrPullRequest\(number:\d+\)\{... on Issue\{[^{]*\{totalCount\} timelineItems\(itemTypes:\[CROSS_REFERENCED_EVENT\],first:100(?:,after:"([^"]*)")?\)`)

// graphQLStateResponder answers batched state queries from items, keyed by
// issue number and then by the timeline cursor asked for ("" for the first
// page). A number missing from items resolves to null, as GitHub answers an
// issue that does not exist.
func graphQLStateResponder(items map[int]map[string]string) func([]string) (string, error) {
	return func(args []string) (string, error) {
		var aliases []string
		failed := false
		for _, match := range graphQLAliasPattern.FindAllStringSubmatch(graphQLQueryArg(args), -1) {
			number, _ := strconv.Atoi(match[1])
			item, ok := items[number][match[2]]
			if !ok {
				failed = true
				item = "null"
			}
			aliases = append(aliases, fmt.Sprintf(`"i%d":%s`, number, item))
		}
		body := `{"data":{"repository":{` + strings.Join(aliases, ",") + `}}`
		if failed {
			body += `,"errors":[{"type":"NOT_FOUND","path":["repository","i404"],"message":"Could not resolve to an issue or pull request with the number of 404."}]`
		}
		body += `}`
		if failed {
			return body + "\ngh: Could not resolve to an issue or pull request.", fmt.Errorf("exit status 1")
		}
		return body, nil
	}
}

func stateItemJSON(state, body string, comments int, pulls string, next string) string {
	page := `"hasNextPage":false,"endCursor":""`
	if next != "" {
		page = fmt.Sprintf(`"hasNextPage":true,"endCursor":%q`, next)
	}
	return fmt.Sprintf(`{"state":%q,"body":%q,"comments":{"totalCount":%d},"timelineItems":{"nodes":[%s],"pageInfo":{%s}}}`, state, body, comments, pulls, page)
}

func pullNodeJSON(repo string, number int, state, body, base string, merged bool) string {
	mergedAt, mergeCommit := "null", "null"
	if merged {
		mergedAt, mergeCommit = `"2026-11-28T18:00:00Z"`, `{"oid":"m`+strconv.Itoa(number)+`"}`
	}
	return fmt.Sprintf(`{"source":{"number":%d,"state":%q,"body":%q,"isDraft":false,"mergedAt":%s,"additions":3,"deletions":1,"headRefOid":"h%d","baseRefName":%q,"totalCommentsCount":2,"mergeCommit":%s,"repository":{"nameWithOwner":%q},"baseRepository":{"defaultBranchRef":{"name":"main"}}}}`, number, state, body, mergedAt, number, base, mergeCommit, repo)
}

func (f *fakeGitHub) graphQLCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, call := range f.calls {
		if len(call) > 1 && call[1] == "graphql" {
			count++
		}
	}
	return count
}

func TestSharedWorkStateFansOutOneReadToEveryJob(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	fake.respond = func(string, string) (int, map[string]string, string) {
		return 500, nil, `{"message":"REST must not be called"}`
	}
	items := map[int]map[string]string{
		1: {"": stateItemJSON("OPEN", "fix one", 1, pullNodeJSON("o/r", 10, "OPEN", "Closes #1\n- [x] a\n- [ ] b", "main", false)+","+pullNodeJSON("o/r", 11, "OPEN", "mentions #1", "main", false), "")},
		2: {"": stateItemJSON("CLOSED", "fix two", 0, pullNodeJSON("o/r", 20, "MERGED", "Fixes #2", "main", true), "")},
		3: {"": stateItemJSON("OPEN", "fix three", 4, pullNodeJSON("fork/r", 30, "OPEN", "Closes o/r#3", "issue-2-branch", false), "")},
	}
	fake.graphql = graphQLStateResponder(items)
	g := newRESTClient(fake, &now)
	shared := withSharedWorkState(context.Background(), false)
	for _, number := range []int{1, 2, 3} {
		_, err := g.OriginatingWorkState(shared, "o/r", number)
		require.NoError(t, err)
	}

	fake.clearCalls()
	now = now.Add(30 * time.Second)
	states := map[int]OriginatingWorkState{}
	for _, number := range []int{1, 2, 3} {
		state, err := g.OriginatingWorkState(shared, "o/r", number)
		require.NoError(t, err)
		states[number] = state
	}
	assert.Equal(t, 1, fake.graphQLCalls(), "three jobs' ticks share one state read")
	assert.Empty(t, fake.paths())

	one := states[1]
	assert.Equal(t, "open", one.IssueState)
	assert.Equal(t, "fix one", one.IssueBody)
	assert.Equal(t, 1, one.IssueComments)
	require.Len(t, one.PullRequests, 1, "a pull request that only mentions the issue is not its work")
	assert.Equal(t, PullRequestWorkState{Repository: "o/r", Number: 10, State: "open", Additions: 3, Deletions: 1, HeadSHA: "h10", Comments: 2, TasksDone: 1, TasksTotal: 2}, one.PullRequests[0])

	two := states[2]
	assert.Equal(t, "closed", two.IssueState)
	require.Len(t, two.PullRequests, 1)
	merged := two.PullRequests[0]
	assert.Equal(t, "closed", merged.State, "a merged pull request reads as closed, as REST reports it")
	assert.True(t, merged.Merged)
	assert.Equal(t, "m20", merged.MergeCommitSHA)
	assert.Equal(t, time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC), merged.MergedAt)

	three := states[3]
	require.Len(t, three.PullRequests, 1, "a fork's pull request closing the issue by its full reference counts")
	assert.Equal(t, "fork/r", three.PullRequests[0].Repository)
	assert.True(t, three.PullRequests[0].Stacked)

	// Within the refresh window the batch is reused; a nudged read rereads
	// it at once and sees the closure.
	fake.clearCalls()
	items[1][""] = stateItemJSON("CLOSED", "fix one", 1, "", "")
	state, err := g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "open", state.IssueState)
	assert.Zero(t, fake.graphQLCalls())
	state, err = g.OriginatingWorkState(withSharedWorkState(context.Background(), true), "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "closed", state.IssueState)
	assert.Equal(t, 1, fake.graphQLCalls())
}

func TestSharedWorkStateFollowsTimelinePagesAndIsolatesMissingIssues(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	fake.graphql = graphQLStateResponder(map[int]map[string]string{
		1: {
			"":   stateItemJSON("OPEN", "body", 0, pullNodeJSON("o/r", 5, "CLOSED", "Closes #1", "main", false), "c1"),
			"c1": stateItemJSON("OPEN", "body", 0, pullNodeJSON("o/r", 9, "OPEN", "Closes #1", "main", false), ""),
		},
	})
	g := newRESTClient(fake, &now)
	results, err := g.graphQLWorkStates(context.Background(), "o/r", []int{1, 404})
	require.NoError(t, err, "one missing issue does not fail the others")
	require.NoError(t, results[1].err)
	var numbers []int
	for _, pullRequest := range results[1].state.PullRequests {
		numbers = append(numbers, pullRequest.Number)
	}
	assert.Equal(t, []int{5, 9}, numbers, "a pull request past the first timeline page is still found")
	require.Error(t, results[404].err)
	assert.Equal(t, "read issue #404 state through GraphQL: Could not resolve to an issue or pull request with the number of 404.", results[404].err.Error())
	assert.Equal(t, 2, fake.graphQLCalls(), "the second round reads only the issue with more pages")
}

func TestOriginatingWorkStateFallsBackToGraphQLWhenRESTIsExhausted(t *testing.T) {
	now := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 0, reset: now.Add(12 * time.Minute)}
	fake.respond = func(string, string) (int, map[string]string, string) {
		return 403, nil, `{"message":"API rate limit exceeded for user ID 1."}` + "\ngh: API rate limit exceeded for user ID 1. (HTTP 403)"
	}
	fake.graphql = graphQLStateResponder(map[int]map[string]string{
		7: {"": stateItemJSON("CLOSED", "body", 0, pullNodeJSON("o/r", 8, "MERGED", "Closes #7", "main", true), "")},
	})
	g := newRESTClient(fake, &now)
	state, err := g.OriginatingWorkState(context.Background(), "o/r", 7)
	require.NoError(t, err, "the closure check keeps working while REST is exhausted")
	assert.Equal(t, "closed", state.IssueState)
	require.Len(t, state.PullRequests, 1)
	assert.True(t, state.PullRequests[0].Merged)
	assert.Equal(t, 1, fake.graphQLCalls())
}
