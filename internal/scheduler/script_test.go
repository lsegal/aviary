package scheduler

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// recordingToolClient records the calls a script makes through it.
type recordingToolClient struct {
	calls  []string
	closed bool
}

func (c *recordingToolClient) ListTools(context.Context) ([]agent.ToolInfo, error) {
	return []agent.ToolInfo{{Name: "echo"}}, nil
}

func (c *recordingToolClient) CallToolText(_ context.Context, name string, _ map[string]any) (string, error) {
	c.calls = append(c.calls, name)
	return "echoed", nil
}

func (c *recordingToolClient) Close() error {
	c.closed = true
	return nil
}

// setupScriptTest gives the test its own data directory and a tool client
// factory that returns client.
func setupScriptTest(t *testing.T, client agent.ToolClient) {
	t.Helper()
	setupSchedulerDataDir(t)
	agent.SetToolClientFactory(func(context.Context) (agent.ToolClient, error) { return client, nil })
	t.Cleanup(func() { agent.SetToolClientFactory(nil) })
}

// blockSession makes appending to the session fail by putting a directory
// where its log file belongs.
func blockSession(t *testing.T, agentID, sessionID string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(store.SessionPath(agentID, sessionID), 0o700))
}

func readSession(t *testing.T, agentID, sessionID string) string {
	t.Helper()
	data, err := os.ReadFile(store.SessionPath(agentID, sessionID))
	require.NoError(t, err)
	return string(data)
}

func TestExecuteScriptJob_FallsBackToPrompt(t *testing.T) {
	client := &recordingToolClient{}
	setupScriptTest(t, client)
	job := &domain.Job{ID: "job_1", TaskID: "alpha/digest", AgentID: "alpha", SessionID: "task-session", OutputChannel: "slack:ops", Prompt: "  print(tool.echo({}))  "}
	var delivered []string
	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, func(agentName, route, text string) error {
		delivered = append(delivered, agentName+"|"+route+"|"+text)
		return nil
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, "echoed", result.Output)
	assert.Equal(t, []string{"echo"}, client.calls)
	assert.True(t, client.closed)
	assert.Equal(t, []string{"alpha|slack:ops|echoed"}, delivered)
	assert.Contains(t, readSession(t, "alpha", "task-session"), `"content":"echoed"`)
	assert.Empty(t, job.Script, "the caller's job is not modified")
}

func TestExecuteScriptJob_NoScriptContent(t *testing.T) {
	setupScriptTest(t, &recordingToolClient{})
	job := &domain.Job{ID: "job_1", TaskID: "alpha/empty", AgentID: "alpha", Script: " \n", Prompt: "\t"}
	called := false
	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, func(string, string, string) error {
		called = true
		return nil
	}, nil)
	require.EqualError(t, err, `script task "alpha/empty" has no script content`)
	assert.Equal(t, scriptExecutionResult{}, result)
	assert.False(t, called)
}

func TestExecuteScriptJob_AppendsToReplySession(t *testing.T) {
	setupScriptTest(t, &recordingToolClient{})
	job := &domain.Job{ID: "job_1", TaskID: "alpha/digest", AgentID: "alpha", ReplyAgentID: "beta", ReplySessionID: "chat", Script: `print("done")`}
	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "done", result.Output)
	assert.Contains(t, readSession(t, "beta", "chat"), `"content":"done"`)
}

func TestExecuteScriptJob_ReplySessionError(t *testing.T) {
	setupScriptTest(t, &recordingToolClient{})
	blockSession(t, "beta", "chat")
	job := &domain.Job{ID: "job_1", TaskID: "alpha/digest", AgentID: "alpha", SessionID: "task-session", OutputChannel: "slack:ops", ReplyAgentID: "beta", ReplySessionID: "chat", Script: `print("done")`}
	called := false
	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, func(string, string, string) error {
		called = true
		return nil
	}, nil)
	require.Error(t, err)
	assert.Equal(t, "done", result.Output)
	assert.False(t, called, "output is not delivered when the reply cannot be recorded")
	assert.NoFileExists(t, store.SessionPath("alpha", "task-session"))
}

func TestExecuteScriptJob_RecordTaskOutputError(t *testing.T) {
	setupScriptTest(t, &recordingToolClient{})
	blockSession(t, "alpha", "task-session")
	job := &domain.Job{ID: "job_1", TaskID: "alpha/digest", AgentID: "alpha", SessionID: "task-session", Script: `print("done")`}
	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, nil, nil)
	require.ErrorContains(t, err, "recording task output in session")
	assert.Equal(t, "done", result.Output)
}

func TestExecuteScriptJob_ScriptError(t *testing.T) {
	setupScriptTest(t, &recordingToolClient{})
	job := &domain.Job{ID: "job_1", TaskID: "alpha/digest", AgentID: "alpha", SessionID: "task-session", OutputChannel: "slack:ops", Script: `error("boom")`}
	called := false
	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, func(string, string, string) error {
		called = true
		return nil
	}, nil)
	require.ErrorContains(t, err, "running lua script task")
	assert.ErrorContains(t, err, "boom")
	assert.Empty(t, result.Output)
	assert.False(t, called)
	assert.NoFileExists(t, store.SessionPath("alpha", "task-session"))
}

func TestExecuteScriptJobOutput_ToolClientError(t *testing.T) {
	setupSchedulerDataDir(t)
	agent.SetToolClientFactory(func(context.Context) (agent.ToolClient, error) { return nil, errors.New("no tools") })
	t.Cleanup(func() { agent.SetToolClientFactory(nil) })
	job := &domain.Job{ID: "job_1", TaskID: "alpha/digest", AgentID: "alpha", Script: `print("unreached")`}
	out, err := executeScriptJobOutput(context.Background(), job, discardScriptLog)
	require.EqualError(t, err, "no tools")
	assert.Empty(t, out)

	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, nil, nil)
	require.ErrorContains(t, err, "no tools")
	assert.Empty(t, result.Output)
}

func TestExecuteScriptJobOutput_ExposesTrigger(t *testing.T) {
	setupScriptTest(t, &recordingToolClient{})
	job := &domain.Job{ID: "job_1", TaskID: "alpha/reply", AgentID: "alpha", Script: `print(trigger.channel .. "/" .. trigger.message.text)`,
		TriggerContext: &domain.TriggerContext{Channel: "team", Entry: "C1", Message: domain.TriggerMessage{Text: "hello"}}}
	out, err := executeScriptJobOutput(context.Background(), job, discardScriptLog)
	require.NoError(t, err)
	assert.Equal(t, "team/hello", out)
}

func TestScriptTrigger(t *testing.T) {
	assert.Nil(t, scriptTrigger(nil))
	got := scriptTrigger(&domain.TriggerContext{Channel: "team", Entry: "C1", Message: domain.TriggerMessage{Text: "hi"}})
	require.NotNil(t, got)
	assert.Equal(t, "team", got["channel"])
	assert.Equal(t, "C1", got["entry"])
	msg, ok := got["message"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "hi", msg["text"])
}

func TestScriptTrigger_UnencodableContext(t *testing.T) {
	// time.Time refuses to encode years past 9999, so the context has no JSON
	// form and the script sees no trigger rather than a partial one.
	tc := &domain.TriggerContext{Channel: "team", RecordedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}
	assert.Nil(t, scriptTrigger(tc))
}

func TestScriptToolClient_NilBase(t *testing.T) {
	c := &scriptToolClient{ctx: context.Background()}
	tools, err := c.ListTools(context.Background())
	require.NoError(t, err)
	assert.Nil(t, tools)
	_, err = c.CallToolText(context.Background(), "echo", nil)
	require.EqualError(t, err, "tool client not initialized")
	assert.NoError(t, c.Close())
}

func TestScriptToolClient_DelegatesToBase(t *testing.T) {
	base := &recordingToolClient{}
	c := &scriptToolClient{base: base, ctx: context.Background()}
	tools, err := c.ListTools(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []agent.ToolInfo{{Name: "echo"}}, tools)
	out, err := c.CallToolText(context.Background(), "echo", map[string]any{})
	require.NoError(t, err)
	assert.Equal(t, "echoed", out)
	assert.Equal(t, []string{"echo"}, base.calls)
	require.NoError(t, c.Close())
	assert.True(t, base.closed)
}

func TestRecordTaskOutput(t *testing.T) {
	setupSchedulerDataDir(t)
	var delivered []string
	deliver := func(_, route, text string) error {
		delivered = append(delivered, route+": "+text)
		return nil
	}

	// Without a session or a delivery target, nothing is recorded.
	require.NoError(t, recordTaskOutput(&domain.Job{AgentID: "alpha"}, "hi", deliver))
	assert.Empty(t, delivered)

	// NO_REPLY is recorded in the session but never delivered.
	job := &domain.Job{AgentID: "alpha", SessionID: "task-session", OutputChannel: "slack:ops"}
	require.NoError(t, recordTaskOutput(job, "NO_REPLY", deliver))
	assert.Empty(t, delivered)
	assert.Contains(t, readSession(t, "alpha", "task-session"), `"content":"NO_REPLY"`)

	// A nil deliver function skips delivery.
	require.NoError(t, recordTaskOutput(job, "quiet", nil))
	assert.Empty(t, delivered)

	require.NoError(t, recordTaskOutput(job, "report", deliver))
	assert.Equal(t, []string{"slack:ops: report"}, delivered)

	// Delivery errors are returned.
	err := recordTaskOutput(job, "report", func(string, string, string) error { return errors.New("send failed") })
	require.EqualError(t, err, "send failed")
}

func TestRecordTaskOutput_SessionAppendError(t *testing.T) {
	setupSchedulerDataDir(t)
	blockSession(t, "alpha", "task-session")
	called := false
	err := recordTaskOutput(&domain.Job{AgentID: "alpha", SessionID: "task-session", OutputChannel: "slack:ops"}, "report", func(string, string, string) error {
		called = true
		return nil
	})
	require.ErrorContains(t, err, "recording task output in session")
	assert.False(t, called)
}

// discardScriptLog is a script job logger for tests that do not assert on log output.
func discardScriptLog(string, ...any) {
	// Log lines are not asserted in these tests.
}
