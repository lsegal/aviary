package cmd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/scheduler"
)

func taskIDs(s *scheduler.Scheduler) []string {
	var ids []string
	for _, task := range s.ListTasks() {
		ids = append(ids, task.ID)
	}
	return ids
}

func TestTaskCLI_AddOmittedAgentTargetsSoleAgent(t *testing.T) {
	s := setupAgentsCLI(t, "bot")

	_, err := runTaskCmd(t, taskAddCmd, "sole-standup", "Summarize yesterday", "--at", "09:00")
	require.NoError(t, err)
	assert.Contains(t, taskIDs(s), "bot/sole-standup")
}

func TestTaskCLI_AddOmittedAgentWithSeveralAgentsListsThem(t *testing.T) {
	s := setupAgentsCLI(t, "bot", "helper")

	_, err := runTaskCmd(t, taskAddCmd, "multi-standup", "Summarize yesterday", "--at", "09:00")
	assert.EqualError(t, err, "an agent is required when more than one exists; name one of: bot, helper")
	assert.NotContains(t, taskIDs(s), "bot/multi-standup")
	assert.NotContains(t, taskIDs(s), "helper/multi-standup")

	_, err = runTaskCmd(t, taskAddCmd, "helper", "multi-standup", "Summarize yesterday", "--at", "09:00")
	require.NoError(t, err)
	assert.Contains(t, taskIDs(s), "helper/multi-standup")
}

func TestResolveAgentArg(t *testing.T) {
	setupAgentsCLI(t, "bot")
	name, err := resolveAgentArg(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, "bot", name)

	// An explicit name is used as given, even one that does not exist.
	name, err = resolveAgentArg(t.Context(), "other")
	require.NoError(t, err)
	assert.Equal(t, "other", name)

	setupAgentsCLI(t)
	_, err = resolveAgentArg(t.Context(), "")
	assert.EqualError(t, err, "no agents are configured")
}

func TestSplitAgentArg(t *testing.T) {
	setupAgentsCLI(t, "bot")

	agent, rest, err := splitAgentArg(t.Context(), []string{"daily"}, 2)
	require.NoError(t, err)
	assert.Equal(t, "bot", agent)
	assert.Equal(t, []string{"daily"}, rest)

	agent, rest, err = splitAgentArg(t.Context(), []string{"helper", "daily"}, 2)
	require.NoError(t, err)
	assert.Equal(t, "helper", agent)
	assert.Equal(t, []string{"daily"}, rest)
}

func TestAgentCLI_OmittedAgentWithSeveralAgents(t *testing.T) {
	setupAgentsCLI(t, "bot", "helper")
	_, err := runTaskCmd(t, agentRunCmd, "hello")
	assert.ErrorContains(t, err, "name one of: bot, helper")
	_, err = runTaskCmd(t, agentStopCmd)
	assert.ErrorContains(t, err, "name one of: bot, helper")
	_, err = runTaskCmd(t, agentTemplateSyncCmd)
	assert.ErrorContains(t, err, "name one of: bot, helper")
	_, err = runTaskCmd(t, configMoveTaskToFileCmd, "daily")
	assert.ErrorContains(t, err, "name one of: bot, helper")
}

// startAgentListServer starts a fake Aviary MCP server whose agent_list tool
// replies with text, or fails with err when err is non-nil, and points the
// CLI's dispatcher at it.
func startAgentListServer(t *testing.T, text string, err error) {
	t.Helper()
	s := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "fake-aviary"}, nil)
	s.AddTool(&sdkmcp.Tool{Name: "agent_list", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		if err != nil {
			return nil, err
		}
		return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: text}}}, nil
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return s }, &sdkmcp.StreamableHTTPOptions{JSONResponse: true}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	useRemoteDispatcher(t, srv.URL)
}

func TestResolveAgentArg_AgentListReplies(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		err     error
		want    string
		wantErr string
	}{
		{name: "sole agent", text: `[{"name":"bot"}]`, want: "bot"},
		{name: "code loop agent does not count", text: `[{"name":"` + config.ProjectsAgentName + `"},{"name":"bot"}]`, want: "bot"},
		{name: "only the code loop agent", text: `[{"name":"` + config.ProjectsAgentName + `"}]`, wantErr: "no agents are configured"},
		{name: "several agents", text: `[{"name":"bot"},{"name":"helper"},{"name":"` + config.ProjectsAgentName + `"}]`, wantErr: "an agent is required when more than one exists; name one of: bot, helper"},
		{name: "malformed list", text: "not json", wantErr: "reading agent list: invalid character 'o' in literal null (expecting 'u')"},
		{name: "tool call fails", err: errors.New("agent list exploded"), wantErr: "agent list exploded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startAgentListServer(t, tt.text, tt.err)
			got, err := resolveAgentArg(t.Context(), "")
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
