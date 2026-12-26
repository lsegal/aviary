package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// breakAgentDir replaces agentID's data directory with a regular file, so
// creating or appending to any of its sessions fails.
func breakAgentDir(t *testing.T, agentID string) {
	t.Helper()
	dir := store.AgentDir(agentID)
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, []byte("not a directory"), 0o600))
}

func TestAgentRunner_PromptMediaPersistsAttachments(t *testing.T) {
	setTestDataDir(t)
	useToolClient(t, &stubToolClient{}, nil)
	prov := &captureProvider{}
	runner := NewAgentRunner(&domain.Agent{ID: "agent_media", Name: "media", Model: "test/model"}, &config.AgentConfig{Name: "media"}, prov, nil)
	image := "data:image/png;base64,iVBORw0KGgo="

	done := make(chan StreamEventType, 1)
	runner.PromptMedia(WithSessionID(context.Background(), "media-sess"), "look", []string{image}, func(e StreamEvent) {
		switch e.Type {
		case StreamEventDone, StreamEventError, StreamEventStop:
			done <- e.Type
		}
	})
	select {
	case typ := <-done:
		assert.Equal(t, StreamEventDone, typ)
	case <-time.After(20 * time.Second):
		t.Fatal("timeout waiting for the turn to end")
	}
	runner.Wait()

	require.Len(t, prov.requests, 1)
	msgs := sessionMessages(t, "agent_media", "media-sess")
	require.NotEmpty(t, msgs)
	assert.Equal(t, domain.MessageRoleUser, msgs[0].Role)
	assert.Equal(t, "look", msgs[0].Content)
	assert.Equal(t, []string{image}, msgs[0].MediaURLs, "the user message keeps its attachment")
}

func TestAgentRunner_ResolveSessionIDFallsBackWhenSessionsCannotBeCreated(t *testing.T) {
	setTestDataDir(t)
	breakAgentDir(t, "agent_broken")
	runner := NewAgentRunner(&domain.Agent{ID: "agent_broken", Name: "broken"}, &config.AgentConfig{Name: "broken"}, nil, nil)

	assert.Equal(t, "main", runner.resolveSessionID(context.Background()))
	ctx := WithChannelSession(context.Background(), "slack", "work", "C123")
	assert.Equal(t, "slack:C123", runner.resolveSessionID(ctx), "a channel prompt falls back to its channel session name")
}

func TestAgentRunner_AppendSessionMessageSkipsAndReportsFailures(t *testing.T) {
	setTestDataDir(t)
	runner := NewAgentRunner(&domain.Agent{ID: "agent_append", Name: "append"}, &config.AgentConfig{Name: "append"}, nil, nil)
	assert.Empty(t, runner.appendSessionMessage(context.Background(), "", sessionMessage{role: domain.MessageRoleUser, content: "hi"}), "no session, nothing stored")

	breakAgentDir(t, "agent_append")
	assert.Empty(t, runner.appendSessionMessage(context.Background(), "sess", sessionMessage{role: domain.MessageRoleUser, content: "hi"}), "a failed write returns no message ID")
}

func TestLoadMemoryContext_CommentOnlyNotesAreEmpty(t *testing.T) {
	setTestDataDir(t)
	runner := NewAgentRunner(&domain.Agent{ID: "agent_notes", Name: "notes"}, &config.AgentConfig{Name: "notes", Memory: "team"}, nil, nil)
	notesPath := store.NotesPath("team")
	require.NoError(t, os.MkdirAll(filepath.Dir(notesPath), 0o700))
	require.NoError(t, os.WriteFile(notesPath, []byte("<!-- template guidance only -->\n\n"), 0o600))

	assert.Empty(t, runner.loadMemoryContext("anything"))
}

func TestLoadSessionConversation_NothingToReplay(t *testing.T) {
	setTestDataDir(t)
	runner := NewAgentRunner(&domain.Agent{ID: "agent_conv", Name: "conv"}, &config.AgentConfig{Name: "conv"}, nil, nil)

	require.NoError(t, AppendMessageToSession("agent_conv", "tools-only", domain.MessageRoleTool, `{"name":"x"}`))
	assert.Nil(t, runner.loadSessionConversation("tools-only", 10), "tool records are not conversation turns")

	require.NoError(t, AppendMessageToSession("agent_conv", "single", domain.MessageRoleUser, "hello"))
	assert.Nil(t, runner.loadSessionConversation("single", 10), "a lone message without channel metadata needs no context block")
}

func TestConversationMessages_TrimsToLimitAndEndsOnUser(t *testing.T) {
	lines := []domain.Message{
		{ID: "1", Role: domain.MessageRoleUser, Content: "one"},
		{ID: "2", Role: domain.MessageRoleAssistant, Content: "two"},
		{ID: "3", Role: domain.MessageRoleTool, Content: "tool"},
		{ID: "4", Role: domain.MessageRoleUser, Content: "  "},
		{ID: "5", Role: domain.MessageRoleUser, Content: "five"},
		{ID: "6", Role: domain.MessageRoleSystem, Content: "six"},
		{ID: "7", Role: domain.MessageRoleAssistant, Content: "seven"},
	}
	ids := func(msgs []domain.Message) []string {
		out := make([]string, 0, len(msgs))
		for _, m := range msgs {
			out = append(out, m.ID)
		}
		return out
	}
	assert.Equal(t, []string{"2", "5"}, ids(conversationMessages(lines, 4)), "keeps the latest four, then drops trailing non-user turns")
	assert.Equal(t, []string{"1", "2", "5"}, ids(conversationMessages(lines, 0)))
	assert.Empty(t, conversationMessages(lines[5:], 0))

	assert.False(t, isConversationMessage(domain.Message{Role: domain.MessageRoleUser}))
	assert.True(t, isConversationMessage(domain.Message{Role: domain.MessageRoleUser, MediaURLs: []string{"https://x/y.png"}}))
	assert.False(t, isConversationMessage(domain.Message{Role: domain.MessageRoleTool, Content: "x"}))
}

func TestHistoryFormatter_EdgeCases(t *testing.T) {
	runner := &AgentRunner{agent: &domain.Agent{ID: "a"}}
	assert.Empty(t, runner.channelPrimaryID(&store.SessionChannel{Type: "slack", ID: "C1"}), "no config, no primary")

	f := historyFormatter{simpleSource: "web", lastSource: "web"}
	assert.Empty(t, f.priorLine(domain.Message{Role: domain.MessageRoleUser, Content: "  "}))

	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	line := f.lastLine(domain.Message{Role: domain.MessageRoleUser, Content: "hi", Timestamp: ts, Sender: &domain.MessageSender{}})
	assert.Equal(t, "[2026-01-02 03:04:05] (group, source=web) <user> hi", line, "a sender with no name or ID uses the role label")
}

func TestHistoricalMedia_UnnamedDocument(t *testing.T) {
	pdf := "data:application/pdf;base64,JVBERi0="
	name, isFile := historicalAttachmentName(pdf)
	assert.True(t, isFile)
	assert.Empty(t, name)
	assert.Equal(t, "see\n[prior file attached]", annotateHistoricalMedia("see", []string{pdf}, true))
}

func TestExecuteToolCall_SharedCallIsNoted(t *testing.T) {
	setTestDataDir(t)
	runner := NewAgentRunner(&domain.Agent{ID: "agent_shared", Name: "shared"}, &config.AgentConfig{Name: "shared"}, nil, nil)
	args := map[string]any{"q": "x"}
	key := "agent_shared\x00shared-sess\x00search\x00" + `{"q":"x"}`
	call := &inflightToolCall{done: make(chan struct{}), text: "the result"}
	close(call.done)
	inflightToolCalls.mu.Lock()
	inflightToolCalls.calls[key] = call
	inflightToolCalls.mu.Unlock()
	t.Cleanup(func() {
		inflightToolCalls.mu.Lock()
		delete(inflightToolCalls.calls, key)
		inflightToolCalls.mu.Unlock()
	})

	client := &stubToolClient{call: func(context.Context, string, map[string]any) (string, error) {
		t.Error("a shared call does not run again")
		return "", nil
	}}
	var events []StreamEvent
	env := toolCallEnv{emit: func(e StreamEvent) { events = append(events, e) }, client: client, sessionID: "shared-sess"}
	got, stop := runner.executeToolCall(context.Background(), env, "search", args)
	assert.False(t, stop)
	assert.Equal(t, sharedToolCallNote+"the result", got)
	require.NotEmpty(t, events)
	last := events[len(events)-1]
	require.NotNil(t, last.Tool)
	assert.True(t, strings.HasPrefix(last.Tool.Result, sharedToolCallNote))
}

func TestScoreNoteLines_SkipsBlankAndHeadingLines(t *testing.T) {
	got := scoreNoteLines([]string{"", "-  ", "# cats heading", "- cats are great", "dogs"}, []string{"cats"})
	require.Len(t, got, 1)
	assert.Equal(t, "cats are great", got[0].text)
	assert.Equal(t, 3, got[0].idx)
}

func TestLoadRules_MissingRulesFileIsInlineText(t *testing.T) {
	setTestDataDir(t)
	missing := filepath.Join(store.AgentDir("agent_rules_missing"), "missing.md")
	runner := NewAgentRunner(&domain.Agent{ID: "agent_rules_missing", Name: "rules"}, &config.AgentConfig{Name: "rules", Rules: missing}, nil, nil)

	content, ok := runner.loadRulesFile(missing)
	assert.False(t, ok)
	assert.Empty(t, content)
	assert.Equal(t, missing, runner.loadRules(), "a missing rules file is treated as inline text")
}

func TestAgentRunner_FallbacksReturnsACopy(t *testing.T) {
	runner := NewAgentRunner(&domain.Agent{ID: "agent_fb", Name: "fb", Fallbacks: []string{"a/one", "b/two"}}, &config.AgentConfig{Name: "fb"}, nil, nil)
	got := runner.Fallbacks()
	assert.Equal(t, []string{"a/one", "b/two"}, got)
	got[0] = "changed"
	assert.Equal(t, []string{"a/one", "b/two"}, runner.Fallbacks(), "callers cannot change the agent's fallbacks")
}
