package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects"
)

// prFixture is GitHub's REST answers for o/r#7, by path under repos/o/r/:
// an open pull request with one finished check run, one queued check run and
// one pending commit status.
var prFixture = map[string]string{
	"issues/7": `{"number":7,"title":"Fix it","body":"Closes #1","state":"open","html_url":"https://github.com/o/r/pull/7",
"user":{"login":"me"},"labels":[],"pull_request":{}}`,
	"pulls/7": `{"draft":false,"merged":false,"mergeable":true,"mergeable_state":"unstable",
"head":{"ref":"fix/issue-1-x","sha":"bc5762ab"},"base":{"ref":"main"}}`,
	"pulls/7/reviews?per_page=100":   `[]`,
	"issues/7/comments?per_page=100": `[]`,
	"commits/bc5762ab/check-runs?per_page=100": `{"check_runs":[
{"name":"Detect Changes","status":"completed","conclusion":"success","details_url":"https://github.com/o/r/actions/runs/1/job/1"},
{"name":"Go Tests","status":"queued","conclusion":null,"details_url":"https://github.com/o/r/actions/runs/1/job/2"}]}`,
	"commits/bc5762ab/status": `{"statuses":[{"context":"ci/external","state":"pending","target_url":"https://ci.example/7"}]}`,
}

// setupJobToolProjects watches o/r under delivery, with GitHub answering each
// REST read from replies by path under repos/o/r/.
func setupJobToolProjects(t *testing.T, delivery string, replies map[string]string) {
	t.Helper()
	d, m := setupProjects(t)
	require.NoError(t, config.Save("", &config.Config{Agents: []config.AgentConfig{{Name: "coder", Model: "cli/claude/opus"}}}))
	callJSON(t, d, "project_add", map[string]any{"target": "o/r", "agent": "coder"})
	if delivery == "poll" {
		assert.Equal(t, "poll", callJSON(t, d, "project_github_use_polling", map[string]any{})["delivery"])
	}
	m.SetGHRunCommand(func(_ context.Context, args ...string) ([]byte, error) {
		if len(args) < 2 || args[0] != "api" {
			return nil, fmt.Errorf("unexpected gh call %v", args)
		}
		endpoint := args[1]
		if endpoint == "--method" && len(args) >= 4 {
			endpoint = args[3]
		}
		if !strings.HasPrefix(endpoint, "repos/o/r/") {
			return nil, fmt.Errorf("unexpected gh call %v", args)
		}
		reply, ok := replies[strings.TrimPrefix(endpoint, "repos/o/r/")]
		if !ok {
			return nil, fmt.Errorf("gh: Not Found (HTTP 404): %s", endpoint)
		}
		return []byte(reply), nil
	})
}

// jobToolSession serves the thread tools the way a job's server does, scoped
// to o/r, with GitHub answering each REST read from replies by path.
func jobToolSession(t *testing.T, delivery string, replies map[string]string) (*sdkmcp.ClientSession, *projects.JobToolStats) {
	t.Helper()
	setupJobToolProjects(t, delivery, replies)
	stats := &projects.JobToolStats{}
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "aviary"}, nil)
	registerProjectThreadTools(server, "o/r", stats)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "client"}, nil)
	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	ctx := context.Background()
	_, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session, stats
}

// callJobTool calls tool and returns its result, which must carry its answer
// as text content and no structured content.
func callJobTool(t *testing.T, session *sdkmcp.ClientSession, tool string, args map[string]any) (*sdkmcp.CallToolResult, string) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err)
	assert.Nil(t, res.StructuredContent, "%s sends no structured content, which clients show in place of the text (#1742)", tool)
	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*sdkmcp.TextContent)
	require.True(t, ok)
	return res, text.Text
}

// A job's thread tools answer with the pull request's data, checks and
// mergeability, under browser and poll delivery alike, never with {} (#1742).
func TestJobThreadToolsReturnDataNotAnEmptyObject(t *testing.T) {
	wantChecks := []any{
		map[string]any{"name": "Detect Changes", "status": "COMPLETED", "conclusion": "SUCCESS", "url": "https://github.com/o/r/actions/runs/1/job/1"},
		map[string]any{"name": "Go Tests", "status": "QUEUED", "url": "https://github.com/o/r/actions/runs/1/job/2"},
		map[string]any{"name": "ci/external", "status": "PENDING", "conclusion": "PENDING", "url": "https://ci.example/7"},
	}
	for _, delivery := range []string{"browser", "poll"} {
		t.Run(delivery, func(t *testing.T) {
			session, stats := jobToolSession(t, delivery, prFixture)

			listed, err := session.ListTools(context.Background(), nil)
			require.NoError(t, err)
			for _, tool := range listed.Tools {
				assert.Nil(t, tool.OutputSchema, "%s advertises no output schema", tool.Name)
			}

			res, text := callJobTool(t, session, "project_pr_read", map[string]any{"number": 7})
			require.False(t, res.IsError, text)
			var read map[string]any
			require.NoError(t, json.Unmarshal([]byte(text), &read), text)
			assert.Equal(t, "o/r", read["repository"], "a call naming no repository reads the job's")
			assert.Equal(t, "bc5762ab", read["head_sha"])
			assert.Equal(t, "pending", read["checks_state"])
			assert.Equal(t, "MERGEABLE", read["mergeable"])
			assert.Equal(t, "UNSTABLE", read["merge_state"])

			res, text = callJobTool(t, session, "project_pr_checks", map[string]any{"number": 7, "repository": "o/r"})
			require.False(t, res.IsError, text)
			var checks map[string]any
			require.NoError(t, json.Unmarshal([]byte(text), &checks), text)
			assert.Equal(t, "pending", checks["state"])
			assert.Equal(t, wantChecks, checks["checks"])
			assert.Equal(t, "MERGEABLE", checks["mergeable"])
			assert.Equal(t, "UNSTABLE", checks["merge_state"])

			res, text = callJobTool(t, session, "project_issue_read", map[string]any{"number": 7})
			require.False(t, res.IsError, text)
			assert.Contains(t, text, `"head_sha": "bc5762ab"`)
			assert.Equal(t, int64(3), stats.Calls.Load())
		})
	}
}

// A call that cannot answer is an explicit error with its reason, never {}.
func TestJobThreadToolsSurfaceErrors(t *testing.T) {
	session, _ := jobToolSession(t, "browser", map[string]string{})
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"project_pr_read", map[string]any{"number": 9}, "read o/r#9: gh: Not Found (HTTP 404)"},
		{"project_pr_checks", map[string]any{"number": 9}, "read o/r#9: gh: Not Found (HTTP 404)"},
		{"project_issue_read", map[string]any{"number": 9, "repository": "x/y"}, "x/y is not a watched repository"},
		{"project_wait_for", map[string]any{"number": 0}, "number is required"},
	} {
		res, text := callJobTool(t, session, tc.tool, tc.args)
		assert.True(t, res.IsError, tc.tool)
		assert.Contains(t, text, tc.want, tc.tool)
		assert.NotEqual(t, "{}", text, tc.tool)
	}
}

func TestProjectResultRefusesAnEmptyAnswer(t *testing.T) {
	setupProjects(t)
	res, _, err := projectResult(func(*projects.Manager) (map[string]any, error) { return map[string]any{}, nil })
	assert.Nil(t, res)
	assert.ErrorContains(t, err, "returned no data")
	res, _, err = projectResult(func(*projects.Manager) (map[string]any, error) { return nil, nil })
	assert.Nil(t, res)
	assert.ErrorContains(t, err, "returned no data")
	res, _, err = projectResult(func(*projects.Manager) ([]string, error) { return []string{}, nil })
	require.NoError(t, err)
	assert.Equal(t, "[]", res.Content[0].(*sdkmcp.TextContent).Text, "an empty list is an answer")
}
