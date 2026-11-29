package projects

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/clidefs"
)

// A Code Loop job reads and waits on GitHub through Aviary's MCP (#1700)
// rather than polling it with gh itself: about ten concurrent jobs each
// looping on gh pr checks and gh api spent the user's whole REST quota, and
// Code Loop then stopped hearing owner comments. Each job's CLI is handed a
// scoped MCP endpoint serving the read and wait tools, which read through the
// project's delivery mode and a cache every job shares, and wait on the
// server so the agent never loops.

// JobScope is the job a set of MCP tools is served to.
type JobScope struct {
	// Repository and Number are the issue or pull request the job works.
	Repository string
	Number     int
	// Stats counts the job's GitHub reads through the tools, logged when
	// its tools are released.
	Stats *JobToolStats
}

// JobToolStats counts what a job's MCP tools asked of GitHub.
type JobToolStats struct {
	// Calls is the tool calls the job made.
	Calls atomic.Int64
	// REST is the `gh api` REST calls its reads made, and Comments the
	// comment lists read through the project's delivery source.
	REST, Comments atomic.Int64
	// Cached is the reads answered from the shared cache.
	Cached atomic.Int64
}

// JobMCP is a job's MCP endpoint: its URL, the bearer token that scopes it to
// the job, and Release, which revokes the token.
type JobMCP struct {
	URL, Token string
	Release    func()
}

// JobToolServer serves the read and wait tools to one job.
type JobToolServer func(JobScope) (JobMCP, error)

// SetJobToolServer makes engines started from now on hand each job's CLI the
// tools serve serves. Without one jobs read GitHub with gh themselves.
func (m *Manager) SetJobToolServer(serve JobToolServer) {
	m.jobToolServer.Store(&serve)
}

// LogJobTools records in the Code Loop log what a finished run's tools
// read, so each job's GitHub use can be measured.
func (m *Manager) LogJobTools(scope JobScope) {
	if scope.Stats == nil || scope.Stats.Calls.Load() == 0 {
		return
	}
	m.logf("Code Loop job %s#%d GitHub reads over MCP: %d tool calls, %d gh REST calls, %d comment reads, %d answered from cache",
		scope.Repository, scope.Number, scope.Stats.Calls.Load(), scope.Stats.REST.Load(), scope.Stats.Comments.Load(), scope.Stats.Cached.Load())
}

// jobTools serves issue's job its MCP tools and renders how definition's CLI
// is handed them. It returns no arguments when there are no tools to serve
// or the CLI cannot take them, and release always stops serving them.
func (r CommandRunner) jobTools(definition clidefs.Definition, issue Issue) (args, env []string, release func()) {
	release = func() { // no tools are served yet, so there is nothing to release
	}
	if r.JobTools == nil || issue.Number <= 0 || issue.Prompt != "" {
		return nil, nil, release
	}
	target := issue.Target
	if target == "" {
		target = r.Repo
	}
	tools, err := r.JobTools(JobScope{Repository: issueRepository(target, issue), Number: issue.Number, Stats: &JobToolStats{}})
	if err != nil {
		return nil, nil, release
	}
	if tools.Release != nil {
		release = tools.Release
	}
	args, env, cleanup, ok, err := cliagent.HeadlessMCP(definition, tools.URL, tools.Token)
	if err != nil || !ok {
		return nil, nil, release
	}
	stop := release
	return args, env, func() {
		cleanup()
		stop()
	}
}

// jobToolNames are the MCP tools a job is told to read and wait through.
var jobToolNames = []string{"project_issue_read", "project_pr_read", "project_pr_checks", "project_wait_for", "project_github_read"}

// jobToolsPrompt tells a run that was handed the job tools that it was, and
// how the project reads GitHub, so its skill takes the MCP path instead of
// guessing.
func jobToolsPrompt(r CommandRunner, session AgentSession) string {
	if !session.JobTools {
		return ""
	}
	delivery := r.Delivery
	if delivery == "" {
		delivery = DeliveryBrowser
	}
	return fmt.Sprintf("\n\nAviary MCP tools: available. This project reads GitHub through %s delivery. Use the `%s` MCP server's %s for every GitHub read and wait (issue and pull request state, comments, reviews, mergeability and CI checks); they wait on the server, so never poll GitHub with gh in a loop. Use gh and git only for writes.",
		delivery, cliagent.MCPServerName, strings.Join(jobToolNames, ", "))
}
