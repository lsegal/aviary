package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ghCovRoute answers one fake gh call.
type ghCovRoute func(args []string) ([]byte, error)

// ghCovReply is a route that always answers out and err.
func ghCovReply(out string, err error) ghCovRoute {
	return func([]string) ([]byte, error) { return []byte(out), err }
}

// ghCovKey names a gh call: the REST path of `gh api PATH`, "graphql" for a
// GraphQL query, and the first two words of any other command.
func ghCovKey(args []string) string {
	switch {
	case len(args) > 1 && args[0] == "api":
		return args[1]
	case len(args) > 1:
		return args[0] + " " + args[1]
	case len(args) == 1:
		return args[0]
	}
	return ""
}

// ghCovFake is a GHCLI whose gh calls are answered by routes keyed by
// ghCovKey. It records every call and fails the test on an unrouted one.
func ghCovFake(t *testing.T, routes map[string]ghCovRoute) (GHCLI, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var calls []string
	return GHCLI{runCommand: func(_ context.Context, args ...string) ([]byte, error) {
		key := ghCovKey(args)
		mu.Lock()
		calls = append(calls, key)
		mu.Unlock()
		route, ok := routes[key]
		if !ok {
			t.Errorf("unexpected gh call %q", strings.Join(args, " "))
			return nil, errors.New("unexpected gh call")
		}
		return route(args)
	}}, &calls
}

var errGHCov = errors.New("exit status 1")

func TestRESTWorkStateReportsEachReadAndDecodeFailure(t *testing.T) {
	ctx := context.Background()
	const issuePath, timelinePath, pullPath = "repos/o/r/issues/7", "repos/o/r/issues/7/timeline?per_page=100", "repos/o/r/pulls/8"
	issueOK := ghCovReply(`{"state":"open","body":"b","comments":2}`, nil)
	timelineOK := ghCovReply(`[{"event":"cross-referenced","source":{"issue":{"number":8,"body":"Closes #7","repository":{"full_name":"o/r"},"pull_request":{}}}}]`, nil)
	cases := []struct {
		name   string
		routes map[string]ghCovRoute
		want   string
	}{
		{"issue read", map[string]ghCovRoute{issuePath: ghCovReply("HTTP 404\n", errGHCov)}, "read issue #7 state: exit status 1: HTTP 404"},
		{"issue decode", map[string]ghCovRoute{issuePath: ghCovReply("{", nil)}, "decode issue #7 state"},
		{"timeline read", map[string]ghCovRoute{issuePath: issueOK, timelinePath: ghCovReply("HTTP 502", errGHCov)}, "read issue #7 timeline: exit status 1: HTTP 502"},
		{"timeline decode", map[string]ghCovRoute{issuePath: issueOK, timelinePath: ghCovReply(`{"not":"a list"}`, nil)}, "decode issue #7 timeline"},
		{"pull read", map[string]ghCovRoute{issuePath: issueOK, timelinePath: timelineOK, pullPath: ghCovReply("HTTP 403", errGHCov)}, "read pull request o/r#8 state for issue #7: exit status 1: HTTP 403"},
		{"pull decode", map[string]ghCovRoute{issuePath: issueOK, timelinePath: timelineOK, pullPath: ghCovReply(`{"state":5}`, nil)}, "decode pull request o/r#8 state"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gh, _ := ghCovFake(t, tc.routes)
			_, err := gh.OriginatingWorkState(ctx, "o/r", 7)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}

	t.Run("pull decode names the issue", func(t *testing.T) {
		gh, _ := ghCovFake(t, cases[5].routes)
		_, err := gh.OriginatingWorkState(ctx, "o/r", 7)
		assert.ErrorContains(t, err, "for issue #7")
	})
}

func TestPullRequestStateReadsAndReportsFailures(t *testing.T) {
	ctx := context.Background()
	gh, _ := ghCovFake(t, map[string]ghCovRoute{"repos/o/r/pulls/3": ghCovReply("HTTP 404", errGHCov)})
	_, err := gh.PullRequestState(ctx, "o/r", 3)
	assert.ErrorContains(t, err, "read pull request o/r#3 state: exit status 1: HTTP 404")

	gh, _ = ghCovFake(t, map[string]ghCovRoute{"repos/o/r/pulls/3": ghCovReply(`{"state":"closed","merged_at":"2026-01-02T03:04:05Z","merge_commit_sha":"abc","head":{"sha":"h"}}`, nil)})
	state, err := gh.PullRequestState(ctx, "o/r", 3)
	require.NoError(t, err)
	assert.True(t, state.Merged)
	assert.Equal(t, "abc", state.MergeCommitSHA)
	assert.Equal(t, "h", state.HeadSHA)
}

func TestListIssuesProjectAndErrorPaths(t *testing.T) {
	ctx := context.Background()
	t.Run("invalid target", func(t *testing.T) {
		gh, calls := ghCovFake(t, nil)
		_, err := gh.ListIssues(ctx, "not a target")
		require.Error(t, err)
		assert.Empty(t, *calls)
	})
	t.Run("user project list fails", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply("", errGHCov)})
		_, err := gh.ListIssues(ctx, "https://github.com/users/o/projects/3")
		assert.EqualError(t, err, "list project items: exit status 1")
	})
	t.Run("repository project", func(t *testing.T) {
		gh, calls := ghCovFake(t, map[string]ghCovRoute{
			"project item-list":                          ghCovReply(`{"items":[{"id":"PVTI_1","status":"Todo","content":{"type":"Issue","number":4,"title":"t","body":"","repository":"o/r"}},{"id":"PVTI_2","content":{"type":"DraftIssue"}}]}`, nil),
			"repos/o/r/issues/4/dependencies/blocked_by": ghCovReply(`[]`, nil),
			"repos/o/r/issues/4/sub_issues":              ghCovReply(`[{"state":"open"}]`, nil),
		})
		issues, err := gh.ListIssues(ctx, "https://github.com/o/r/projects/2")
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, 4, issues[0].Number)
		assert.Equal(t, "PVTI_1", issues[0].ProjectItemID)
		assert.Equal(t, "Todo", issues[0].ProjectStatus)
		assert.True(t, issues[0].HasSubIssues)
		assert.Equal(t, "project item-list", (*calls)[0])
	})
	t.Run("repository project list fails", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"project item-list": ghCovReply("boom", errGHCov)})
		_, err := gh.ListIssues(ctx, "https://github.com/o/r/projects/2")
		assert.EqualError(t, err, "list project items: exit status 1: boom")
	})
}

func TestListUnansweredDiscussionsErrors(t *testing.T) {
	ctx := context.Background()
	gh, _ := ghCovFake(t, nil)
	_, err := gh.ListUnansweredDiscussions(ctx, "::")
	require.Error(t, err)

	gh, _ = ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply("rate limited", errGHCov)})
	_, err = gh.ListUnansweredDiscussions(ctx, "https://github.com/o/r/discussions")
	assert.EqualError(t, err, "list discussions for o/r: exit status 1: rate limited")

	gh, _ = ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply("not json", nil)})
	_, err = gh.ListUnansweredDiscussions(ctx, "https://github.com/o/r/discussions")
	assert.ErrorContains(t, err, "decode discussions for o/r")
}

// ghCovGit runs git in dir for a test, skipping when git is unavailable.
func ghCovGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
}

func TestExpandTargetAndOriginTargetReadTheCheckoutOrigin(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", dir)
	ghCovGit(t, dir, "init", "-q")
	t.Chdir(dir)

	_, ok := OriginTarget()
	assert.False(t, ok, "a checkout without an origin remote has no target")
	_, err := ExpandTarget("projects:5")
	assert.ErrorContains(t, err, `has no GitHub "origin" remote`)
	got, err := ExpandTarget("o/r")
	require.NoError(t, err)
	assert.Equal(t, "o/r", got)

	ghCovGit(t, dir, "remote", "add", "origin", "https://github.com/acme/widgets.git")
	repo, ok := OriginTarget()
	assert.True(t, ok)
	assert.Equal(t, "acme/widgets", repo)
	got, err = ExpandTarget("projects:5")
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/acme/widgets/projects/5", got)
	got, err = ExpandTarget("discussions:q-a")
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/acme/widgets/discussions/categories/q-a", got)
}

func TestExpandTargetShorthandRejectsInvalidRepository(t *testing.T) {
	_, err := expandTargetShorthand("projects:o r/x/1", func() (string, bool) { return "", false })
	assert.EqualError(t, err, `target "projects:o r/x/1" does not name a valid OWNER/REPO`)
}

// ghCovProjectPage is one GraphQL page of project items for owner ("user" or
// "organization"), holding numbers as issue items.
func ghCovProjectPage(owner string, numbers []int, next bool, cursor string) string {
	nodes := make([]map[string]any, 0, len(numbers))
	for _, number := range numbers {
		nodes = append(nodes, map[string]any{
			"id":               fmt.Sprintf("PVTI_%d", number),
			"fieldValueByName": map[string]any{"name": "Todo"},
			"content":          map[string]any{"__typename": "Issue", "number": number, "repository": map[string]any{"nameWithOwner": "o/r"}, "state": "OPEN"},
		})
	}
	page := map[string]any{"data": map[string]any{owner: map[string]any{"projectV2": map[string]any{"items": map[string]any{
		"nodes":    nodes,
		"pageInfo": map[string]any{"hasNextPage": next, "endCursor": cursor},
	}}}}}
	out, _ := json.Marshal(page)
	return string(out)
}

// ghCovArg returns the value of a `-F name=value` argument.
func ghCovArg(args []string, name string) string {
	for _, arg := range args {
		if value, ok := strings.CutPrefix(arg, name+"="); ok {
			return value
		}
	}
	return ""
}

func TestListProjectItemFieldsOrganizationsAndPagination(t *testing.T) {
	ctx := context.Background()
	orgProject := "https://github.com/orgs/o/projects/4"

	t.Run("organization board pages", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": func(args []string) ([]byte, error) {
			if !strings.Contains(strings.Join(args, " "), "organization(login:$login)") {
				return nil, errors.New("query does not read an organization")
			}
			if ghCovArg(args, "after") == "" {
				return []byte(ghCovProjectPage("organization", []int{1}, true, "c1")), nil
			}
			return []byte(ghCovProjectPage("organization", []int{2}, false, "")), nil
		}})
		state, err := gh.ProjectState(ctx, orgProject)
		require.NoError(t, err)
		assert.Len(t, state, 64)
	})
	t.Run("pagination that does not advance", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply(ghCovProjectPage("organization", []int{1}, true, ""), nil)})
		_, err := gh.ProjectState(ctx, orgProject)
		assert.EqualError(t, err, "list project items: pagination did not advance")
	})
	t.Run("undecodable page", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply("<html>", nil)})
		_, err := gh.ProjectState(ctx, orgProject)
		assert.ErrorContains(t, err, "decode project items")
	})
	t.Run("stops at 1000 items", func(t *testing.T) {
		pages := 0
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": func(args []string) ([]byte, error) {
			pages++
			numbers := make([]int, 100)
			for i := range numbers {
				numbers[i] = pages*1000 + i
			}
			return []byte(ghCovProjectPage("user", numbers, true, fmt.Sprintf("c%d", pages))), nil
		}})
		items, err := gh.listProjectItems(ctx, target{Owner: "o", ProjectID: "3", ProjectOwnerType: "users", IsProject: true}, "", false)
		require.NoError(t, err)
		assert.Len(t, items, 1000)
		assert.Equal(t, 10, pages)
	})
	t.Run("unknown owner type", func(t *testing.T) {
		gh, calls := ghCovFake(t, nil)
		_, err := gh.listProjectItems(ctx, target{Owner: "o", ProjectID: "3", ProjectOwnerType: "teams", IsProject: true}, "", false)
		assert.EqualError(t, err, `unknown project owner type "teams"`)
		assert.Empty(t, *calls)
	})
}

func TestProjectStateErrors(t *testing.T) {
	ctx := context.Background()
	gh, _ := ghCovFake(t, nil)
	_, err := gh.ProjectState(ctx, "not a target")
	require.Error(t, err)
	_, err = gh.ProjectState(ctx, "o/r")
	assert.EqualError(t, err, `project state requires a project target, got "o/r"`)

	gh, _ = ghCovFake(t, map[string]ghCovRoute{"project item-list": ghCovReply("", errGHCov)})
	_, err = gh.ProjectState(ctx, "https://github.com/o/r/projects/2")
	assert.EqualError(t, err, "list project items: exit status 1")
}

func TestProjectItemListErrorExplainsMissingScope(t *testing.T) {
	err := projectItemListError([]byte("missing required scopes [read:project]"), errGHCov)
	assert.ErrorIs(t, err, errGHCov)
	assert.ErrorContains(t, err, "gh auth refresh -s read:project")

	err = projectItemListError([]byte(" HTTP 502 \n"), errGHCov)
	assert.EqualError(t, err, "list project items: exit status 1: HTTP 502")
}

func TestHydrateIssueSkipsAndReportsFailures(t *testing.T) {
	ctx := context.Background()
	gh, calls := ghCovFake(t, nil)
	require.NoError(t, gh.HydrateIssue(ctx, "", &Issue{Number: 1}))
	require.NoError(t, gh.HydrateIssue(ctx, "o/r", nil))
	require.NoError(t, gh.HydrateIssue(ctx, "o/r", &Issue{}))
	assert.Empty(t, *calls)

	gh, _ = ghCovFake(t, map[string]ghCovRoute{"repos/o/r/issues/2": ghCovReply("HTTP 404", errGHCov)})
	assert.EqualError(t, gh.HydrateIssue(ctx, "o/r", &Issue{Number: 2}), "read issue #2: exit status 1: HTTP 404")

	gh, _ = ghCovFake(t, map[string]ghCovRoute{"repos/o/r/issues/2": ghCovReply(`{"title":5}`, nil)})
	assert.ErrorContains(t, gh.HydrateIssue(ctx, "o/r", &Issue{Number: 2}), "decode issue #2")
}

func TestLoadDependenciesReportsEachFailure(t *testing.T) {
	ctx := context.Background()
	const blockedBy, subIssues, dependency = "repos/o/r/issues/9/dependencies/blocked_by", "repos/o/r/issues/9/sub_issues", "repos/o/r/issues/5"
	cases := []struct {
		name   string
		body   string
		routes map[string]ghCovRoute
		want   string
	}{
		{"dependency read", "Depends on #5", map[string]ghCovRoute{dependency: ghCovReply("", errGHCov)}, "read dependency #5 for issue #9: exit status 1"},
		{"dependency decode", "Depends on #5", map[string]ghCovRoute{dependency: ghCovReply("x", nil)}, "decode dependency #5 for issue #9"},
		{"blocked_by read", "", map[string]ghCovRoute{blockedBy: ghCovReply("HTTP 404", errGHCov)}, "list dependencies for issue #9: exit status 1: HTTP 404"},
		{"blocked_by decode", "", map[string]ghCovRoute{blockedBy: ghCovReply("{}", nil)}, "decode dependencies for issue #9"},
		{"sub-issues read", "", map[string]ghCovRoute{blockedBy: ghCovReply("[]", nil), subIssues: ghCovReply("HTTP 500", errGHCov)}, "list sub-issues for issue #9: exit status 1: HTTP 500"},
		{"sub-issues decode", "", map[string]ghCovRoute{blockedBy: ghCovReply("[]", nil), subIssues: ghCovReply("{}", nil)}, "decode sub-issues for issue #9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gh, _ := ghCovFake(t, tc.routes)
			_, err := gh.loadAllDependencies(ctx, "o/r", []Issue{{Number: 9, Body: tc.body}})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestRepositoryFromAPIURLRejectsMalformedPaths(t *testing.T) {
	assert.Equal(t, "o/r", repositoryFromAPIURL("https://api.github.com/repos/o/r"))
	assert.Empty(t, repositoryFromAPIURL("https://api.github.com/users/o"))
	assert.Empty(t, repositoryFromAPIURL("https://api.github.com/repos/o"))
	assert.Empty(t, repositoryFromAPIURL("https://api.github.com/repos/o/r/extra"))
}

func TestListCommentsReportsUndecodableResponse(t *testing.T) {
	gh, _ := ghCovFake(t, map[string]ghCovRoute{"repos/o/r/issues/3/comments": ghCovReply("{}", nil)})
	_, err := gh.ListComments(context.Background(), "o/r", 3)
	assert.ErrorContains(t, err, "decode comments on #3")
}

// ghCovStatusRoutes answers the project view and field list that moving an
// item's status reads, recording each item-edit's arguments in edits.
func ghCovStatusRoutes(edits *[]string) map[string]ghCovRoute {
	return map[string]ghCovRoute{
		"project view":       ghCovReply(`{"id":"PVT_1"}`, nil),
		"project field-list": ghCovReply(`{"fields":[{"id":"F_title","name":"Title"},{"id":"F_status","name":"Status","options":[{"id":"O_todo","name":"Todo"},{"id":"O_done","name":"Done"}]}]}`, nil),
		"project item-edit": func(args []string) ([]byte, error) {
			*edits = append(*edits, strings.Join(args, " "))
			return nil, nil
		},
	}
}

func TestSetIssueStatusFindsProjectItems(t *testing.T) {
	ctx := context.Background()
	t.Run("invalid target", func(t *testing.T) {
		gh, _ := ghCovFake(t, nil)
		require.Error(t, gh.SetIssueStatus(ctx, "not a target", Issue{Number: 1}, "Done"))
	})
	t.Run("repository issue on two pages of boards", func(t *testing.T) {
		var edits []string
		routes := ghCovStatusRoutes(&edits)
		routes["graphql"] = func(args []string) ([]byte, error) {
			if ghCovArg(args, "endCursor") == "" {
				return []byte(`{"data":{"repository":{"issue":{"projectItems":{"nodes":[{"id":"PVTI_a","project":{"number":3,"owner":{"login":"o"}}}],"pageInfo":{"hasNextPage":true,"endCursor":"c1"}}}}}}`), nil
			}
			return []byte(`{"data":{"repository":{"issue":{"projectItems":{"nodes":[{"id":"PVTI_b","project":{"number":4,"owner":{"login":"o"}}}],"pageInfo":{"hasNextPage":false}}}}}}`), nil
		}
		gh, _ := ghCovFake(t, routes)
		require.NoError(t, gh.SetIssueStatus(ctx, "o/r", Issue{Number: 6}, "Done"))
		require.Len(t, edits, 2)
		assert.Contains(t, edits[0], "--id PVTI_a --field-id F_status --project-id PVT_1 --single-select-option-id O_done")
		assert.Contains(t, edits[1], "--id PVTI_b")
	})
	t.Run("repository issue board listing fails", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply("HTTP 401", errGHCov)})
		assert.EqualError(t, gh.SetIssueStatus(ctx, "o/r", Issue{Number: 6}, "Done"), "list projects for issue #6: exit status 1: HTTP 401")
	})
	t.Run("repository issue board listing undecodable", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply("nope", nil)})
		assert.ErrorContains(t, gh.SetIssueStatus(ctx, "o/r", Issue{Number: 6}, "Done"), "decode projects for issue #6")
	})
	t.Run("repository issue pagination does not advance", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"graphql": ghCovReply(`{"data":{"repository":{"issue":{"projectItems":{"nodes":[],"pageInfo":{"hasNextPage":true,"endCursor":""}}}}}}`, nil)})
		assert.EqualError(t, gh.SetIssueStatus(ctx, "o/r", Issue{Number: 6}, "Done"), "list projects for issue #6: pagination did not advance")
	})
	t.Run("project issue looked up by number", func(t *testing.T) {
		var edits []string
		routes := ghCovStatusRoutes(&edits)
		routes["project item-list"] = ghCovReply(`{"items":[{"id":"PVTI_other","content":{"type":"Issue","number":2}},{"id":"PVTI_mine","content":{"type":"Issue","number":6}}]}`, nil)
		gh, _ := ghCovFake(t, routes)
		require.NoError(t, gh.SetIssueStatus(ctx, "https://github.com/users/o/projects/3", Issue{Number: 6}, "Todo"))
		require.Len(t, edits, 1)
		assert.Contains(t, edits[0], "--id PVTI_mine --field-id F_status --project-id PVT_1 --single-select-option-id O_todo")
	})
	t.Run("project item listing fails", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"project item-list": ghCovReply("", errGHCov)})
		assert.EqualError(t, gh.SetIssueStatus(ctx, "https://github.com/users/o/projects/3", Issue{Number: 6}, "Done"), "list project items: exit status 1")
	})
	t.Run("issue not on the board", func(t *testing.T) {
		gh, _ := ghCovFake(t, map[string]ghCovRoute{"project item-list": ghCovReply(`{"items":[{"id":"PVTI_other","content":{"type":"Issue","number":2}}]}`, nil)})
		err := gh.SetIssueStatus(ctx, "https://github.com/users/o/projects/3", Issue{Number: 6}, "Done")
		assert.ErrorIs(t, err, errProjectIssueNotFound)
		assert.ErrorContains(t, err, "issue #6 is not in project 3")
	})
}

func TestProjectStatusOptionSkipsOtherFields(t *testing.T) {
	fields := []projectField{
		{ID: "F_title", Name: "Title"},
		{ID: "F_status", Name: "Status", Options: []projectFieldOption{{ID: "O_ready", Name: "Ready"}}},
	}
	field, option := projectStatusOption(fields, "Todo", true)
	assert.Equal(t, "F_status", field)
	assert.Equal(t, "O_ready", option, "Todo falls back to Ready")

	field, option = projectStatusOption(fields[:1], "Todo", true)
	assert.Empty(t, field, "a board without a Status field has no option")
	assert.Empty(t, option)
}
