package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

type reactionEvent struct {
	agentID, sessionID string
	target             domain.Message
	change             domain.ReactionChange
}

// setupReactions returns a dispatcher with a session holding a user message
// u1 and an assistant reply a1, and records reaction events delivered to
// the agent instead of running a turn.
func setupReactions(t *testing.T, chat config.ChatConfig) (*Dispatcher, string, *[]reactionEvent) {
	t.Helper()
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	require.NoError(t, store.EnsureDirs())
	useInProcessDispatch(t, &Deps{})

	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "main")
	require.NoError(t, err)
	path := store.SessionPath("bot", sess.ID)
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "u1", Role: domain.MessageRoleUser, Content: "Rename the module"}))
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "a1", Role: domain.MessageRoleAssistant, Content: "Proposal: call it core. OK?"}))

	var events []reactionEvent
	prevDeliver, prevChat := deliverReactionEvent, chatConfig
	deliverReactionEvent = func(agentID, sessionID string, target domain.Message, change domain.ReactionChange) bool {
		events = append(events, reactionEvent{agentID, sessionID, target, change})
		return true
	}
	chatConfig = func() config.ChatConfig { return chat }
	t.Cleanup(func() { deliverReactionEvent, chatConfig = prevDeliver, prevChat })
	return NewDispatcher("https://localhost:16677", ""), sess.ID, &events
}

func sessionMessagesOf(t *testing.T, d *Dispatcher, sessionID string) []map[string]any {
	t.Helper()
	raw, err := d.CallTool(context.Background(), "session_messages", map[string]any{"agent": "bot", "session_id": sessionID})
	require.NoError(t, err)
	var out []map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &out), raw)
	return out
}

func reactionsOf(t *testing.T, d *Dispatcher, sessionID, messageID string) []any {
	t.Helper()
	for _, m := range sessionMessagesOf(t, d, sessionID) {
		if m["id"] == messageID {
			r, _ := m["reactions"].([]any)
			return r
		}
	}
	require.FailNow(t, "message not listed", messageID)
	return nil
}

func TestMessageReact_StoresAndDeliversToAgent(t *testing.T) {
	d, sessionID, events := setupReactions(t, config.ChatConfig{})

	out := callJSON(t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "a1", "emoji": "❌"})
	assert.Equal(t, true, out["delivered"])
	require.Len(t, *events, 1, "a reaction on the agent's message reaches the agent")
	ev := (*events)[0]
	assert.Equal(t, "a1", ev.target.ID)
	assert.Equal(t, "❌", ev.change.Emoji)
	assert.Equal(t, domain.ReactorUser, ev.change.By)

	reactions := reactionsOf(t, d, sessionID, "a1")
	require.Len(t, reactions, 1, "the reaction is stored with the message")
	assert.Equal(t, "❌", reactions[0].(map[string]any)["emoji"])

	// Reacting to the user's own message, repeating, or removing does not
	// prompt the agent.
	callJSON(t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "u1", "emoji": "👍"})
	callJSON(t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "a1", "emoji": "❌"})
	callJSON(t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "a1", "emoji": "❌", "remove": true})
	assert.Len(t, *events, 1)
	assert.Empty(t, reactionsOf(t, d, sessionID, "a1"))
	assert.Len(t, reactionsOf(t, d, sessionID, "u1"), 1)

	toolCallContains(t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "nope", "emoji": "👍"}, "not found")
	toolCallContains(t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "emoji": "👍"}, "message_id")
}

func TestSessionReact_AgentAcknowledges(t *testing.T) {
	d, sessionID, events := setupReactions(t, config.ChatConfig{AckEmoji: "✅"})
	ctx := agent.WithPromptMessageID(agent.WithSessionAgentID(agent.WithSessionID(context.Background(), sessionID), "bot"), "u1")

	_, err := d.CallTool(ctx, "session_react", map[string]any{})
	require.NoError(t, err)
	reactions := reactionsOf(t, d, sessionID, "u1")
	require.Len(t, reactions, 1, "with no arguments the agent reacts to the message it answers with the configured emoji")
	r := reactions[0].(map[string]any)
	assert.Equal(t, "✅", r["emoji"])
	assert.Equal(t, "agent", r["by"])
	assert.Empty(t, *events, "the agent's own reaction is not delivered back to it")

	_, err = d.CallTool(ctx, "session_react", map[string]any{"message_id": "a1", "emoji": "🎉"})
	require.NoError(t, err)
	assert.Len(t, reactionsOf(t, d, sessionID, "a1"), 1)

	toolCallContains(t, d, "session_react", map[string]any{}, "no active chat session")
}

func TestSessionReact_DisabledByConfig(t *testing.T) {
	off := false
	d, sessionID, _ := setupReactions(t, config.ChatConfig{AckReactions: &off})
	ctx := agent.WithPromptMessageID(agent.WithSessionAgentID(agent.WithSessionID(context.Background(), sessionID), "bot"), "u1")
	_, err := d.CallTool(ctx, "session_react", map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "chat.ack_reactions")
	assert.Empty(t, reactionsOf(t, d, sessionID, "u1"))
}

func TestSessionMessages_ListsReplyAndEvent(t *testing.T) {
	d, sessionID, _ := setupReactions(t, config.ChatConfig{})
	path := store.SessionPath("bot", sessionID)
	require.NoError(t, store.AppendJSONL(path, domain.Message{
		ID: "u2", Role: domain.MessageRoleUser, Content: "yes",
		ReplyTo: &domain.MessageReply{ID: "a1", Role: domain.MessageRoleAssistant, Sender: "assistant", Content: "Proposal: call it core. OK?"},
	}))
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "u3", Role: domain.MessageRoleUser, Content: "[Reaction] ...", Event: domain.EventReaction}))

	msgs := sessionMessagesOf(t, d, sessionID)
	require.Len(t, msgs, 4)
	reply, _ := msgs[2]["reply_to"].(map[string]any)
	require.NotNil(t, reply)
	assert.Equal(t, "a1", reply["id"])
	assert.Equal(t, "Proposal: call it core. OK?", reply["content"])
	assert.Equal(t, "reaction", msgs[3]["event"])
}

func TestAgentRun_RejectsUnknownReplyTo(t *testing.T) {
	d := tcSetup(t, sessionToolsConfig())
	assert.Contains(t, tcCall(t, d, "agent_run", map[string]any{"name": "alpha", "message": "hi", "reply_to": "msg_missing"}), "reply_to")
}
