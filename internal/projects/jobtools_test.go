package projects

import (
	"errors"
	"path"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	aviary "github.com/lsegal/aviary"
)

func TestJobToolsHandsTheCLIAScopedServer(t *testing.T) {
	var scopes []JobScope
	released := 0
	r := CommandRunner{Repo: "o/r", Delivery: DeliveryBrowser, JobTools: func(scope JobScope) (JobMCP, error) {
		scopes = append(scopes, scope)
		return JobMCP{URL: "http://127.0.0.1:1/mcp", Token: "secret", Release: func() { released++ }}, nil
	}}
	issue := Issue{Number: 12, Target: "o/r"}

	args, env, release := r.jobTools(builtinDefinition(t, "claude"), issue)
	require.Len(t, scopes, 1)
	assert.Equal(t, "o/r", scopes[0].Repository)
	assert.Equal(t, 12, scopes[0].Number)
	assert.NotNil(t, scopes[0].Stats)
	assert.Contains(t, args, "--mcp-config")
	assert.Contains(t, env, "AVIARY_MCP_TOKEN=secret")
	assert.NotContains(t, strings.Join(args, " "), "secret", "the token stays off the command line")
	release()
	assert.Equal(t, 1, released)

	prompt := jobPrompt(r, issue, AgentSession{JobTools: true})
	assert.Contains(t, prompt, "Aviary MCP tools: available. This project reads GitHub through browser delivery.")
	assert.Contains(t, prompt, "project_pr_checks")
	recovered := jobPrompt(r, issue, AgentSession{Resume: true, JobTools: true})
	assert.Contains(t, recovered, "Aviary MCP tools: available.")
}

func TestJobToolsFallBackToGHWithoutAServer(t *testing.T) {
	r := CommandRunner{Repo: "o/r"}
	issue := Issue{Number: 12, Target: "o/r"}
	args, env, release := r.jobTools(builtinDefinition(t, "claude"), issue)
	release()
	assert.Empty(t, args)
	assert.Empty(t, env)
	assert.NotContains(t, jobPrompt(r, issue, AgentSession{}), "Aviary MCP tools")

	// A scheduled prompt is not an issue's job and gets no tools.
	r.JobTools = func(JobScope) (JobMCP, error) {
		t.Fatal("a scheduled run was served job tools")
		return JobMCP{}, nil
	}
	args, _, release = r.jobTools(builtinDefinition(t, "claude"), Issue{Number: 1, Target: "o/r", Prompt: "Summarize"})
	release()
	assert.Empty(t, args)
}

// The skills recognize the line the job prompt adds, prefer the MCP tools
// when it is there, and keep gh as the fallback when it is not.
func TestSkillsPreferJobToolsAndFallBackToGH(t *testing.T) {
	marker := strings.TrimSpace(strings.SplitN(jobToolsPrompt(CommandRunner{}, AgentSession{JobTools: true}), ".", 2)[0]) + "."
	require.Equal(t, "Aviary MCP tools: available.", marker)
	data, err := aviary.CodingSkills.ReadFile(path.Join(aviary.CodingSkillsRoot, "gh-fix", "SKILL.md"))
	require.NoError(t, err)
	skill := string(data)
	assert.Contains(t, skill, "`"+marker+"`")
	for _, tool := range jobToolNames {
		assert.Contains(t, skill, "`"+tool+"`")
	}
	assert.Contains(t, skill, "Without that line, or when the `aviary` MCP server's tools are missing from your tool list, use `gh`")
	for _, name := range []string{"gh-safe-merge", "gh-discuss", "gh-create"} {
		data, err := aviary.CodingSkills.ReadFile(path.Join(aviary.CodingSkillsRoot, name, "SKILL.md"))
		require.NoError(t, err)
		assert.Contains(t, string(data), "Aviary's MCP tools are available", name)
	}
}

func TestSetJobToolServerStoresTheServer(t *testing.T) {
	m := newTestManager(t)
	assert.Nil(t, m.jobToolServer.Load(), "a new manager serves no job tools")

	var served []JobScope
	m.SetJobToolServer(func(scope JobScope) (JobMCP, error) {
		served = append(served, scope)
		return JobMCP{URL: "http://127.0.0.1:1/mcp", Token: "t"}, nil
	})
	stored := m.jobToolServer.Load()
	require.NotNil(t, stored)

	r := CommandRunner{Repo: "o/r", JobTools: *stored}
	args, _, release := r.jobTools(builtinDefinition(t, "claude"), Issue{Number: 3, Target: "o/r"})
	release()
	require.Len(t, served, 1)
	assert.Equal(t, 3, served[0].Number)
	assert.Contains(t, args, "--mcp-config")
}

func TestJobToolsDefaultsTheTargetToTheRunnerRepo(t *testing.T) {
	var scopes []JobScope
	r := CommandRunner{Repo: "owner/default", JobTools: func(scope JobScope) (JobMCP, error) {
		scopes = append(scopes, scope)
		return JobMCP{URL: "http://127.0.0.1:1/mcp", Token: "t"}, nil
	}}
	args, _, release := r.jobTools(builtinDefinition(t, "claude"), Issue{Number: 7})
	release() // a server without Release still yields a callable release
	require.Len(t, scopes, 1)
	assert.Equal(t, "owner/default", scopes[0].Repository)
	assert.Contains(t, args, "--mcp-config")
}

func TestJobToolsServeNothingWhenTheServerFails(t *testing.T) {
	r := CommandRunner{Repo: "o/r", JobTools: func(JobScope) (JobMCP, error) {
		return JobMCP{}, errors.New("no listener")
	}}
	args, env, release := r.jobTools(builtinDefinition(t, "claude"), Issue{Number: 5, Target: "o/r"})
	assert.Nil(t, args)
	assert.Nil(t, env)
	require.NotNil(t, release)
	release()
}

func TestJobToolsReleaseTheServerWhenTheCLICannotTakeIt(t *testing.T) {
	released := 0
	r := CommandRunner{Repo: "o/r", JobTools: func(JobScope) (JobMCP, error) {
		// No token, so the CLI cannot be handed the server.
		return JobMCP{URL: "http://127.0.0.1:1/mcp", Release: func() { released++ }}, nil
	}}
	args, env, release := r.jobTools(builtinDefinition(t, "claude"), Issue{Number: 5, Target: "o/r"})
	assert.Nil(t, args)
	assert.Nil(t, env)
	assert.Equal(t, 0, released, "the server is not released before the run ends")
	release()
	assert.Equal(t, 1, released)
}

func TestLogJobToolsLogsOnlyRunsThatCalledTools(t *testing.T) {
	m := newTestManager(t)
	recordLogs(t, m)

	m.LogJobTools(JobScope{Repository: "o/r", Number: 1})
	m.LogJobTools(JobScope{Repository: "o/r", Number: 2, Stats: &JobToolStats{}})
	lines, _ := m.logsSince(0, 0)
	assert.Empty(t, lines, "runs without stats or tool calls log nothing")

	stats := &JobToolStats{}
	stats.Calls.Store(4)
	stats.REST.Store(3)
	stats.Comments.Store(2)
	stats.Cached.Store(1)
	m.LogJobTools(JobScope{Repository: "o/r", Number: 9, Stats: stats})
	lines, _ = m.logsSince(0, 0)
	assert.Equal(t, []string{"Code Loop job o/r#9 GitHub reads over MCP: 4 tool calls, 3 gh REST calls, 2 comment reads, 1 answered from cache"}, lines)
}
