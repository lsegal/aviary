package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
)

func TestJobCLI_ListAndLogs(t *testing.T) {
	s := setupTaskCLI(t)

	out, err := runTaskCmd(t, jobListCmd)
	require.NoError(t, err)
	assert.Contains(t, out, "No jobs.")

	standup, err := s.Queue().Enqueue("bot/standup", "bot", "Summarize yesterday", "", 0, "", "")
	require.NoError(t, err)
	digest, err := s.Queue().Enqueue("bot/digest", "bot", "Send the digest", "", 0, "", "")
	require.NoError(t, err)

	out, err = runTaskCmd(t, jobListCmd)
	require.NoError(t, err)
	assert.Contains(t, out, "JOB")
	assert.Contains(t, out, standup.ID)
	assert.Contains(t, out, digest.ID)

	out, err = runTaskCmd(t, jobListCmd, "--task", "standup")
	require.NoError(t, err)
	assert.Contains(t, out, standup.ID)
	assert.NotContains(t, out, digest.ID)

	out, err = runTaskCmd(t, jobListCmd, "--task", "bot/digest", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"id": "`+digest.ID+`"`)
	assert.NotContains(t, out, standup.ID)

	out, err = runTaskCmd(t, jobLogsCmd, standup.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, out)
	assert.NotContains(t, out, "not yet implemented")

	_, err = runTaskCmd(t, jobLogsCmd, "missing-job")
	assert.ErrorContains(t, err, "job missing-job not found")
}

// startJobListServer serves a fake running Aviary MCP endpoint whose job_list
// fails for the task "broken" and otherwise replies with reply, and points the
// dispatcher at it.
func startJobListServer(t *testing.T, reply string) {
	t.Helper()
	s := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "fake-aviary"}, nil)
	s.AddTool(&sdkmcp.Tool{Name: "job_list", InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		var args map[string]string
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		if args["task"] == "broken" {
			return nil, errors.New("job store unavailable")
		}
		return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: reply}}}, nil
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return s }, &sdkmcp.StreamableHTTPOptions{JSONResponse: true}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	useRemoteDispatcher(t, srv.URL)
}

func TestJobCLI_ListToolError(t *testing.T) {
	startJobListServer(t, "[]")
	out, err := runTaskCmd(t, jobListCmd, "--task", "broken")
	require.ErrorContains(t, err, "job store unavailable")
	assert.Empty(t, out)
}

func TestJobCLI_ListMalformedJSON(t *testing.T) {
	startJobListServer(t, "not json")
	out, err := runTaskCmd(t, jobListCmd)
	require.ErrorContains(t, err, "parsing job list")
	assert.Empty(t, out)

	out, err = runTaskCmd(t, jobListCmd, "--json")
	require.NoError(t, err, "--json prints the reply without parsing it")
	assert.Equal(t, "not json\n", out)
}

func TestWriteJobTable_NewestFirstWithPlaceholders(t *testing.T) {
	old := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	jobs := []domain.Job{
		{ID: "job-old", TaskID: "bot/standup", Status: domain.JobStatusCompleted, Trigger: "schedule", CreatedAt: old},
		{ID: "job-new", Status: domain.JobStatusPending, CreatedAt: old.Add(time.Hour)},
	}
	var buf bytes.Buffer
	writeJobTable(&buf, jobs)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"JOB", "TASK", "STATUS", "TRIGGER", "CREATED"}, strings.Fields(lines[0]))
	assert.Equal(t, []string{"job-new", "-", "pending", "-"}, strings.Fields(lines[1])[:4], "a job with no task or trigger shows dashes")
	assert.Equal(t, []string{"job-old", "bot/standup", "completed", "schedule"}, strings.Fields(lines[2])[:4])
	assert.Equal(t, old.Local().Format("2006-01-02 15:04"), strings.Join(strings.Fields(lines[2])[4:], " "))
}
