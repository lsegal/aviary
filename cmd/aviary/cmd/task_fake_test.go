package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
	internalmcp "github.com/lsegal/aviary/internal/mcp"
)

// fakeTaskReply is what a fake task tool answers.
type fakeTaskReply struct {
	text    string
	isError bool
}

// fakeTaskTools points the CLI dispatcher at a fake MCP server whose task
// tools answer with replies, and records the arguments each tool received.
func fakeTaskTools(t *testing.T, replies map[string]fakeTaskReply) map[string]map[string]any {
	t.Helper()
	calls := map[string]map[string]any{}
	s := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "fake-aviary"}, nil)
	for _, name := range []string{"task_list", "task_update", "task_preview", "task_run", "task_stop"} {
		s.AddTool(&sdkmcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
			args := map[string]any{}
			_ = json.Unmarshal(req.Params.Arguments, &args)
			calls[name] = args
			r := replies[name]
			return &sdkmcp.CallToolResult{IsError: r.isError, Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: r.text}}}, nil
		})
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return s }, &sdkmcp.StreamableHTTPOptions{JSONResponse: true}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	useRemoteDispatcher(t, srv.URL)
	return calls
}

func TestTaskList_ToolErrorFailsCommand(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_list": {text: "scheduler unavailable", isError: true}})

	out, err := runTaskCmd(t, taskListCmd)

	var toolErr *internalmcp.ToolError
	require.ErrorAs(t, err, &toolErr)
	assert.Contains(t, err.Error(), "scheduler unavailable")
	assert.Empty(t, out)
}

func TestTaskList_MalformedJSONFailsCommand(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_list": {text: "not json"}})

	out, err := runTaskCmd(t, taskListCmd)

	require.ErrorContains(t, err, "parsing task list")
	assert.Empty(t, out)
}

func TestTaskList_EmptyListPrintsMessage(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_list": {text: "[]"}})

	out, err := runTaskCmd(t, taskListCmd)

	require.NoError(t, err)
	assert.Equal(t, "No scheduled tasks.\n", out)
}

func TestTaskList_WatchTaskWithoutNextRun(t *testing.T) {
	tasks := []domain.ScheduledTask{{ID: "bot/notes", Watch: "*.md", Project: "lsegal/aviary", Enabled: true}}
	data, err := json.Marshal(tasks)
	require.NoError(t, err)
	fakeTaskTools(t, map[string]fakeTaskReply{"task_list": {text: string(data)}})

	out, err := runTaskCmd(t, taskListCmd)

	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2)
	assert.Equal(t, []string{"bot/notes", "lsegal/aviary:", "watch", "*.md", "-", "-"}, strings.Fields(lines[1]))
}

func TestTaskTrigger(t *testing.T) {
	assert.Equal(t, "daily at 09:00", taskTrigger(domain.ScheduledTask{Description: "daily at 09:00", Watch: "*.md"}),
		"a description wins over the watch glob")
	assert.Equal(t, "watch *.go", taskTrigger(domain.ScheduledTask{Watch: "*.go"}))
	assert.Equal(t, "", taskTrigger(domain.ScheduledTask{}))
}

func TestTaskNextRun(t *testing.T) {
	next := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	assert.Equal(t, "disabled", taskNextRun(domain.ScheduledTask{NextRun: &next}))
	assert.Equal(t, "-", taskNextRun(domain.ScheduledTask{Enabled: true}))
	assert.Equal(t, next.Local().Format("2006-01-02 15:04"), taskNextRun(domain.ScheduledTask{Enabled: true, NextRun: &next}))
}

func TestTaskUpdate_NoFlagsFailsWithoutCallingTool(t *testing.T) {
	calls := fakeTaskTools(t, nil)

	out, err := runTaskCmd(t, taskUpdateCmd, "nightly")

	require.EqualError(t, err, "nothing to update; pass at least one flag")
	assert.Empty(t, out)
	assert.NotContains(t, calls, "task_update")
}

func TestTaskPreview_RawOutputWhenNotJSON(t *testing.T) {
	calls := fakeTaskTools(t, map[string]fakeTaskReply{"task_preview": {text: "plain preview text"}})

	out, err := runTaskCmd(t, taskPreviewCmd, "nightly")

	require.NoError(t, err)
	assert.Equal(t, "plain preview text\n", out)
	assert.Equal(t, "nightly", calls["task_preview"]["name"])
}

func TestTaskPreview_NoUpcomingFires(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_preview": {text: `{"description":"once at 2020-01-01 00:00 (UTC)","next":[]}`}})

	out, err := runTaskCmd(t, taskPreviewCmd, "--start-at", "2020-01-01T00:00")

	require.NoError(t, err)
	assert.Equal(t, "once at 2020-01-01 00:00 (UTC)\n  no upcoming fires\n", out)
}

func TestTaskPreview_ToolErrorFailsCommand(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_preview": {text: "bad trigger", isError: true}})

	out, err := runTaskCmd(t, taskPreviewCmd, "--every", "nope")

	require.ErrorContains(t, err, "bad trigger")
	assert.Empty(t, out)
}

func TestTaskRun_PrintsPlainResult(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_run": {text: "task queued behind an active run"}})

	out, err := runTaskCmd(t, taskRunCmd, "nightly")

	require.NoError(t, err)
	assert.Equal(t, "task queued behind an active run\n", out)
}

func TestTaskRun_PrintsStartedJob(t *testing.T) {
	fakeTaskTools(t, map[string]fakeTaskReply{"task_run": {text: `{"id":"job-1","task_id":"bot/nightly"}`}})

	out, err := runTaskCmd(t, taskRunCmd, "nightly")

	require.NoError(t, err)
	assert.Equal(t, "Started task \"bot/nightly\" (job job-1).\n", out)
}

func TestTaskStop_ToolErrorFailsCommand(t *testing.T) {
	calls := fakeTaskTools(t, map[string]fakeTaskReply{"task_stop": {text: "no running jobs for bot/nightly", isError: true}})

	out, err := runTaskCmd(t, taskStopCmd, "bot/nightly")

	var toolErr *internalmcp.ToolError
	require.ErrorAs(t, err, &toolErr)
	assert.Contains(t, err.Error(), "no running jobs for bot/nightly")
	assert.Empty(t, out)
	assert.Equal(t, "bot/nightly", calls["task_stop"]["name"])
}
