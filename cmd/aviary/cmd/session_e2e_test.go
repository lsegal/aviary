package cmd

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/testenv/fakemodel"
)

// End-to-end tests for stopping and clearing a session while its reply is
// streaming (see agent_e2e_test.go). They check the session again once the
// reply would have finished, when a late write would have brought it back.

const (
	slowReplyWords = 30
	slowReplyDelay = 500 * time.Millisecond
	slowPrompt     = "tell me a long story"
)

// slowReply is a script that streams one word every slowReplyDelay.
func slowReply(fakemodel.Request) fakemodel.Response {
	words := make([]string, slowReplyWords)
	for i := range words {
		words[i] = fmt.Sprintf("word%d ", i+1)
	}
	return fakemodel.Response{Text: words, Delay: slowReplyDelay}
}

// sessionMessage is a message session_messages lists.
type sessionMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// tool calls an MCP tool on the server and requires it to succeed.
func (e *agentEnv) tool(t *testing.T, name string, args map[string]any) string {
	t.Helper()
	out, isErr := e.serverTool(t, name, args)
	require.False(t, isErr, "%s: %s", name, out)
	return out
}

// mainMessages is the messages in bot's main session.
func (e *agentEnv) mainMessages(t *testing.T) []sessionMessage {
	t.Helper()
	out := e.tool(t, "session_messages", map[string]any{"agent": "bot", "session_id": "main"})
	var msgs []sessionMessage
	require.NoError(t, json.Unmarshal([]byte(out), &msgs), out)
	return msgs
}

// mainTurn is the running turn of bot's main session.
func (e *agentEnv) mainTurn(t *testing.T) agent.ActiveTurn {
	t.Helper()
	out := e.tool(t, "session_turn", map[string]any{"agent": "bot", "session_id": "main"})
	var turn agent.ActiveTurn
	require.NoError(t, json.Unmarshal([]byte(out), &turn), out)
	return turn
}

// mainTitle is the title session_list shows for bot's main session.
func (e *agentEnv) mainTitle(t *testing.T) string {
	t.Helper()
	out := e.tool(t, "session_list", map[string]any{"agent": "bot"})
	var sessions []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &sessions), out)
	for _, s := range sessions {
		if s.ID == "main" {
			return s.Title
		}
	}
	t.Fatalf("session_list has no main session: %s", out)
	return ""
}

// startSlowReply starts a slow run in main and waits until session_turn shows
// partial text. It returns the run and a time by which the reply would have
// finished.
func (e *agentEnv) startSlowReply(t *testing.T) (*pendingRun, time.Time) {
	t.Helper()
	e.model.SetScript(slowReply)
	run := e.start(t, "agent", "run", "bot", slowPrompt)
	deadline := time.Now().Add(30 * time.Second)
	for {
		turn := e.mainTurn(t)
		if turn.Processing && len(turn.Items) > 0 && strings.Contains(turn.Items[0].Text, "word1 ") {
			return run, time.Now().Add(slowReplyWords * slowReplyDelay)
		}
		require.True(t, time.Now().Before(deadline), "session_turn never showed partial text: %+v", turn)
		time.Sleep(50 * time.Millisecond)
	}
}

// requireStopped requires the run to have ended as stopped, mid-reply.
func requireStopped(t *testing.T, run *pendingRun) {
	t.Helper()
	res := run.wait(t)
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, "agent run stopped")
	assert.NotContains(t, res.String(), fmt.Sprintf("word%d ", slowReplyWords), "the reply finished before it was stopped")
}

// requireNextPromptWorks requires a new prompt in main to get and save a
// normal reply after the messages in before.
func (e *agentEnv) requireNextPromptWorks(t *testing.T, before []sessionMessage) {
	t.Helper()
	e.model.SetScript(fakemodel.Echo("pong: "))
	e.requireReply(t, e.mustRun(t, "agent", "run", "bot", "again"), "again")
	want := append(append([]sessionMessage{}, before...),
		sessionMessage{Role: "user", Content: "again"},
		sessionMessage{Role: "assistant", Content: "pong: again"})
	assert.Equal(t, want, e.mainMessages(t))
}

func TestSessionE2E_ClearWhileStreaming(t *testing.T) {
	t.Parallel()
	e := newAgentEnv(t, "bot")
	e.mainTitle(t) // session_list creates main
	e.tool(t, "session_rename", map[string]any{"agent": "bot", "session_id": "main", "name": "Story time"})

	run, replyEnd := e.startSlowReply(t)
	require.NotEmpty(t, e.mainMessages(t), "there is a message to clear")
	out := e.tool(t, "session_clear", map[string]any{"agent": "bot", "session_id": "main"})
	assert.Contains(t, out, `session "main" cleared`)
	requireStopped(t, run)

	time.Sleep(time.Until(replyEnd))
	assert.Empty(t, e.mainMessages(t), "cleared messages came back")
	assert.False(t, e.mainTurn(t).Processing)
	assert.Equal(t, "Story time", e.mainTitle(t))

	e.requireNextPromptWorks(t, nil)
}

func TestSessionE2E_StopWhileStreamingWithoutSession(t *testing.T) {
	t.Parallel()
	e := newAgentEnv(t, "bot")

	run, replyEnd := e.startSlowReply(t)
	out := e.tool(t, "session_stop", map[string]any{"agent": "bot"})
	assert.Equal(t, `stopped 1 active run(s) in session "main"`, out)
	requireStopped(t, run)

	stopped := e.mainMessages(t)
	assert.Contains(t, stopped, sessionMessage{Role: "user", Content: slowPrompt})
	time.Sleep(time.Until(replyEnd))
	assert.Equal(t, stopped, e.mainMessages(t), "the stopped run wrote to the session later")
	assert.False(t, e.mainTurn(t).Processing)

	e.requireNextPromptWorks(t, stopped)
}

func TestSessionE2E_UnknownAgentOrSessionCreatesNothing(t *testing.T) {
	t.Parallel()
	e := newAgentEnv(t, "Alpha", "beta")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"session_list", "--agent", "ghost"}, `agent "ghost" not found`},
		{[]string{"session_create", "--agent", "typo-agent"}, `agent "typo-agent" not found`},
		{[]string{"session_create", "--agent", "../../escape"}, `agent "../../escape" not found`},
		{[]string{"session_list", "--agent", "   "}, "agent name is required"},
		{[]string{"session_stop", "--agent", "beta", "--session", "nosuch"}, `session "nosuch" not found for agent "beta"`},
		{[]string{"agent_run", "--name", "ghost", "--message", "hi"}, `agent "ghost" not found`},
		{[]string{"agent_run_script", "--agent", "ghost", "--script", "print(1)"}, `agent "ghost" not found`},
		{[]string{"agent_stop", "--name", "beta", "--session", "nosuch"}, `session "nosuch" not found for agent "beta"`},
	} {
		res := e.run(t, append([]string{"tool"}, tc.args...)...)
		assert.Equal(t, 1, res.code, "%v: %s", tc.args, res)
		assert.Contains(t, res.stderr, tc.want, "%v", tc.args)
	}

	agentsDir := filepath.Join(e.dataDir(), "agents")
	for _, name := range []string{"ghost", "typo-agent", ".._.._escape", "default"} {
		assert.NoDirExists(t, filepath.Join(agentsDir, name))
	}
	assert.NotContains(t, e.mustRun(t, "tool", "session_list", "--agent", "beta").stdout, "nosuch")
	assert.Contains(t, e.mustRun(t, "tool", "session_list", "--agent", "alpha").stdout, `"agent_id": "Alpha"`)
}
