package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/projects"
)

// lockedBuffer is a log sink safe to write from the MCP endpoint's handler
// goroutines while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureSlog(t *testing.T) *lockedBuffer {
	t.Helper()
	logs := &lockedBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return logs
}

// connectJobMCP connects an MCP client to a job's endpoint with its token.
func connectJobMCP(jm projects.JobMCP) (*sdkmcp.ClientSession, error) {
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "client"}, nil)
	return client.Connect(context.Background(), &sdkmcp.StreamableClientTransport{
		Endpoint:             jm.URL,
		HTTPClient:           &http.Client{Transport: &bearerTransport{base: http.DefaultTransport, token: jm.Token}},
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}, nil)
}

// A job's endpoint serves exactly the thread tools plus project_github_read,
// counts every call toward the job, reads the job's repository by default,
// and stops answering once released, logging what the job read.
func TestServeJobToolsServesAScopedEndpoint(t *testing.T) {
	setupJobToolProjects(t, "browser", map[string]string{
		"pulls/7/files": `[{"filename":"internal/mcp/project_job_tools.go"}]`,
		"pulls/7":       `{"number":7,"title":"Fix it"}`,
	})
	logs := captureSlog(t)

	scope := projects.JobScope{Repository: "o/r", Number: 7, Stats: &projects.JobToolStats{}}
	jm, err := ServeJobTools(scope)
	require.NoError(t, err)
	require.NotNil(t, jm.Release)
	assert.Contains(t, jm.URL, "http://127.0.0.1:")
	assert.NotEmpty(t, jm.Token)
	released := false
	t.Cleanup(func() {
		if !released {
			jm.Release()
		}
	})

	session, err := connectJobMCP(jm)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	listed, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	assert.Equal(t, []string{"project_github_read", "project_issue_read", "project_pr_checks", "project_pr_read", "project_wait_for"}, names)

	res, text := callJobTool(t, session, "project_github_read", map[string]any{"path": "pulls/7/files"})
	require.False(t, res.IsError, text)
	var read map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &read), text)
	assert.Equal(t, "o/r", read["repository"], "a read naming no repository reads the job's")
	assert.Equal(t, "pulls/7/files", read["path"])
	assert.Equal(t, []any{map[string]any{"filename": "internal/mcp/project_job_tools.go"}}, read["data"])
	assert.Equal(t, int64(1), scope.Stats.Calls.Load())

	res, text = callJobTool(t, session, "project_github_read", map[string]any{"url": "https://github.com/o/r/pull/7"})
	require.False(t, res.IsError, text)
	require.NoError(t, json.Unmarshal([]byte(text), &read), text)
	assert.Equal(t, "o/r", read["repository"], "a url read takes the url's repository")
	assert.Equal(t, map[string]any{"number": float64(7), "title": "Fix it"}, read["data"])

	res, text = callJobTool(t, session, "project_github_read", map[string]any{"path": "pulls/8"})
	assert.True(t, res.IsError, "a failed read is an error, not an empty answer")
	assert.Contains(t, text, "gh: Not Found (HTTP 404)")

	res, text = callJobTool(t, session, "project_github_read", map[string]any{"path": "pulls/7", "repository": "x/y"})
	assert.True(t, res.IsError)
	assert.Contains(t, text, "x/y is not a watched repository", "an explicit repository is not replaced by the job's")

	res, text = callJobTool(t, session, "project_pr_read", map[string]any{"number": 9})
	assert.True(t, res.IsError)
	assert.Contains(t, text, "read o/r#9", "thread tools also default to the job's repository")
	assert.Equal(t, int64(5), scope.Stats.Calls.Load(), "every tool call counts toward the job")

	jm.Release()
	released = true
	assert.Contains(t, logs.String(), "Code Loop job o/r#7 GitHub reads over MCP: 5 tool calls")

	_, err = connectJobMCP(jm)
	require.Error(t, err, "a released token is refused")
	assert.Contains(t, err.Error(), "Unauthorized")
	_, err = session.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: "project_github_read", Arguments: map[string]any{"path": "pulls/7"}})
	require.Error(t, err, "an open session stops answering once its token is revoked")
	assert.Equal(t, int64(5), scope.Stats.Calls.Load())
}

// A job without stats still gets working tools, and releasing it logs nothing.
func TestServeJobToolsWithoutStats(t *testing.T) {
	setupJobToolProjects(t, "browser", map[string]string{"pulls/7": `{"number":7}`})
	logs := captureSlog(t)

	jm, err := ServeJobTools(projects.JobScope{Repository: "o/r", Number: 7})
	require.NoError(t, err)
	session, err := connectJobMCP(jm)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	res, text := callJobTool(t, session, "project_github_read", map[string]any{"path": "pulls/7"})
	require.False(t, res.IsError, text)
	assert.Contains(t, text, `"repository": "o/r"`)

	jm.Release()
	assert.NotContains(t, logs.String(), "GitHub reads over MCP")
}

// When the CLI MCP endpoint cannot be served, the job gets the error and no
// endpoint.
func TestServeJobToolsReportsAnUnavailableEndpoint(t *testing.T) {
	prev := serveScopedMCP
	t.Cleanup(func() { serveScopedMCP = prev })
	var served *sdkmcp.Server
	serveScopedMCP = func(server *sdkmcp.Server) (string, string, func(), error) {
		served = server
		return "", "", nil, errors.New("starting CLI MCP listener: address in use")
	}

	jm, err := ServeJobTools(projects.JobScope{Repository: "o/r", Number: 7, Stats: &projects.JobToolStats{}})
	require.EqualError(t, err, "starting CLI MCP listener: address in use")
	assert.NotNil(t, served, "the job's server is built before it is served")
	assert.Equal(t, projects.JobMCP{}, jm)
}
