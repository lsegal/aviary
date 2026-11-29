package mcp

import (
	"context"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/buildinfo"
	"github.com/lsegal/aviary/internal/projects"
)

type projectThreadReadArgs struct {
	Repository string `json:"repository,omitempty" jsonschema:"Watched OWNER/REPO; defaults to the job's repository or the only watched repository"`
	Number     int    `json:"number" jsonschema:"Issue or pull request number"`
	Since      string `json:"since,omitempty" jsonschema:"Cursor from an earlier read; only comments and reviews after it are returned"`
}

type projectPRChecksArgs struct {
	Repository     string `json:"repository,omitempty" jsonschema:"Watched OWNER/REPO; defaults to the job's repository or the only watched repository"`
	Number         int    `json:"number" jsonschema:"Pull request number"`
	Wait           bool   `json:"wait,omitempty" jsonschema:"Block on the server until no check is pending or the head moves"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"Longest wait in seconds; default 600, at most 1500"`
}

type projectWaitForArgs struct {
	Repository     string   `json:"repository,omitempty" jsonschema:"Watched OWNER/REPO; defaults to the job's repository or the only watched repository"`
	Number         int      `json:"number" jsonschema:"Issue or pull request number"`
	Events         []string `json:"events,omitempty" jsonschema:"Events to wait for: comment, review, checks, push, merge; default all"`
	Since          string   `json:"since,omitempty" jsonschema:"Cursor from an earlier read; a comment or review after it counts, so nothing posted between calls is missed"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty" jsonschema:"Longest wait in seconds; default 600, at most 1500"`
}

// registerProjectThreadTools adds the GitHub thread read and wait tools
// (#1700). A job's server passes its repository, which a call that names
// none reads, and its stats, which every call counts toward.
func registerProjectThreadTools(s *sdkmcp.Server, defaultRepository string, stats *projects.JobToolStats) {
	scoped := func(ctx context.Context, repository string) (context.Context, string) {
		if stats != nil {
			stats.Calls.Add(1)
		}
		if strings.TrimSpace(repository) == "" {
			repository = defaultRepository
		}
		return projects.WithJobToolStats(ctx, stats), repository
	}
	addTool(s, &sdkmcp.Tool{
		Name:        "project_issue_read",
		Description: "Read an issue or pull request in a watched repository: state, title, body, labels and comments, plus reviews, head, mergeability and checks summary for a pull request. Pass the returned cursor as since to get only newer comments and reviews. Reads go through the project's delivery mode and a short cache shared by every job, never the agent's own gh",
		Annotations: readOnlyTool,
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args projectThreadReadArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		ctx, repository := scoped(ctx, args.Repository)
		return projectResult(func(m *projects.Manager) (map[string]any, error) {
			return m.ThreadRead(ctx, repository, args.Number, args.Since, false)
		})
	})
	addTool(s, &sdkmcp.Tool{
		Name:        "project_pr_read",
		Description: "Read a pull request in a watched repository: state, draft, merged, mergeability, review decision, head and base, labels, comments, reviews and checks summary. Pass the returned cursor as since to get only newer comments and reviews. Refuses an issue",
		Annotations: readOnlyTool,
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args projectThreadReadArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		ctx, repository := scoped(ctx, args.Repository)
		return projectResult(func(m *projects.Manager) (map[string]any, error) {
			return m.ThreadRead(ctx, repository, args.Number, args.Since, true)
		})
	})
	addTool(s, &sdkmcp.Tool{
		Name:        "project_pr_checks",
		Description: "CI checks on a pull request's head: each check's status, conclusion and URL, and a summary state of none, pending, failure or success. With wait, blocks on the server until no check is pending, the head moves, or the timeout passes (timed_out), so the caller never polls",
		Annotations: readOnlyTool,
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args projectPRChecksArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		ctx, repository := scoped(ctx, args.Repository)
		return projectResult(func(m *projects.Manager) (map[string]any, error) {
			return m.PRChecks(ctx, repository, args.Number, args.Wait, args.TimeoutSeconds)
		})
	})
	addTool(s, &sdkmcp.Tool{
		Name:        "project_wait_for",
		Description: "Block on the server until something happens on an issue or pull request: a new comment or review (after since, or after the newest one when since is empty), a change in the checks summary, a push that moves the head, or a merge or close. Returns the events that happened, or timed_out, with the thread as of then and a cursor for the next call",
		Annotations: readOnlyTool,
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args projectWaitForArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		ctx, repository := scoped(ctx, args.Repository)
		return projectResult(func(m *projects.Manager) (map[string]any, error) {
			return m.WaitFor(ctx, repository, args.Number, projects.WaitOptions{Events: args.Events, Since: args.Since, TimeoutSeconds: args.TimeoutSeconds})
		})
	})
}

// serveScopedMCP serves a job's MCP server on the CLI endpoint; tests replace
// it to simulate an unavailable endpoint.
var serveScopedMCP = agent.ServeScopedMCP

// ServeJobTools serves one Code Loop job the GitHub read and wait tools, plus
// project_github_read for diffs and logs, on a token scoped to it. Releasing
// it revokes the token and logs what the job read.
func ServeJobTools(scope projects.JobScope) (projects.JobMCP, error) {
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "aviary", Version: buildinfo.Version}, nil)
	registerProjectThreadTools(server, scope.Repository, scope.Stats)
	addTool(server, &sdkmcp.Tool{
		Name:        "project_github_read",
		Description: "One GET of the GitHub REST API under a watched repository, by path under repos/OWNER/REPO or a github.com URL: for a diff, a file, a check run, or an Actions job log. Spends REST quota, so read state, comments and checks with project_issue_read, project_pr_read and project_pr_checks instead",
		Annotations: readOnlyTool,
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args projectGitHubReadArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		if scope.Stats != nil {
			scope.Stats.Calls.Add(1)
		}
		repository := args.Repository
		if repository == "" && args.URL == "" {
			repository = scope.Repository
		}
		return projectResult(func(m *projects.Manager) (map[string]any, error) {
			return m.GitHubRead(ctx, repository, args.Path, args.URL, args.Media)
		})
	})
	url, token, release, err := serveScopedMCP(server)
	if err != nil {
		return projects.JobMCP{}, err
	}
	return projects.JobMCP{URL: url, Token: token, Release: func() {
		release()
		if m, err := projectManager(); err == nil {
			m.LogJobTools(scope)
		}
	}}, nil
}
