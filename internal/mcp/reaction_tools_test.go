package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/testenv/fakemodel"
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

func TestChatConfig_LoadsChatSettings(t *testing.T) {
	base := useTempStore(t)
	path := filepath.Join(base, "aviary", "aviary.yaml")

	assert.Equal(t, config.ChatConfig{}, chatConfig(), "a missing config file yields the zero chat settings")

	require.NoError(t, os.WriteFile(path, []byte("chat:\n  ack_emoji: \"✅\"\n  ack_reactions: false\n"), 0o600))
	chat := chatConfig()
	assert.Equal(t, "✅", chat.AckEmoji)
	assert.False(t, chat.AckReactionsEnabled())

	require.NoError(t, os.WriteFile(path, []byte("chat: [not, a, map\n"), 0o600))
	assert.Equal(t, config.ChatConfig{}, chatConfig(), "an unreadable config file yields the zero chat settings")
}

func TestDeliverReactionEvent_WithoutAgent(t *testing.T) {
	target := domain.Message{ID: "a1", Role: domain.MessageRoleAssistant, Content: "OK?"}
	change := domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorUser}}

	useInProcessDispatch(t, &Deps{})
	assert.False(t, deliverReactionEvent("bot", "s1", target, change), "no agent manager")

	useInProcessDispatch(t, &Deps{Agents: agent.NewManager(nil)})
	assert.False(t, deliverReactionEvent("ghost", "s1", target, change), "unknown agent")
}

func TestDeliverReactionEvent_RunsAgentTurn(t *testing.T) {
	_, model := setupScriptedAgent(t)
	model.SetScript(fakemodel.Reply("NO_REPLY"))

	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "main")
	require.NoError(t, err)
	target := domain.Message{ID: "a1", Role: domain.MessageRoleAssistant, Content: "Proposal: call it core. OK?"}
	require.NoError(t, store.AppendJSONL(store.SessionPath("bot", sess.ID), target))
	change := domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorUser}}

	require.True(t, deliverReactionEvent("bot", sess.ID, target, change))
	var event domain.Message
	require.Eventually(t, func() bool {
		msgs, err := store.ReadJSONL[domain.Message](store.SessionPath("bot", sess.ID))
		if err != nil {
			return false
		}
		for _, m := range msgs {
			if m.Event == domain.EventReaction {
				event = m
				return true
			}
		}
		return false
	}, 10*time.Second, 20*time.Millisecond, "the reaction turn is recorded in the session it names")
	assert.Contains(t, event.Content, "[Reaction] The user reacted 👍 to your message (id a1)")
	require.Eventually(t, func() bool { return len(model.Requests()) > 0 }, 10*time.Second, 20*time.Millisecond)
	assert.Contains(t, model.LastPrompt(), "reacted 👍", "the reaction prompt reaches the model")
	require.NotNil(t, event.ReplyTo, "the turn replies to the reacted message")
	assert.Equal(t, "a1", event.ReplyTo.ID)
}

func callToolError(ctx context.Context, t *testing.T, d *Dispatcher, tool string, args map[string]any) string {
	t.Helper()
	out, err := d.CallTool(ctx, tool, args)
	require.Error(t, err, "%s returned %s", tool, out)
	return err.Error()
}

func TestMessageReact_ArgumentAndLookupErrors(t *testing.T) {
	d, sessionID, events := setupReactions(t, config.ChatConfig{})
	ctx := context.Background()

	assert.Contains(t, callToolError(ctx, t, d, "message_react", map[string]any{"agent": "bot", "session_id": " ", "message_id": "a1", "emoji": "👍"}), "session_id is required")
	assert.Contains(t, callToolError(ctx, t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": " ", "emoji": "👍"}), "message_id is required")
	assert.Contains(t, callToolError(ctx, t, d, "message_react", map[string]any{"agent": " ", "session_id": sessionID, "message_id": "a1", "emoji": "👍"}), "agent is required")
	assert.Contains(t, callToolError(ctx, t, d, "message_react", map[string]any{"agent": "bot", "session_id": "missing", "message_id": "a1", "emoji": "👍"}), "missing")
	// The message exists, but storing a reaction without an emoji fails.
	assert.Contains(t, callToolError(ctx, t, d, "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "a1", "emoji": " "}), "emoji is required")

	assert.Empty(t, *events, "a failed reaction is not delivered")
	assert.Empty(t, reactionsOf(t, d, sessionID, "a1"))
}

func TestMessageReact_RemovingUnreactedReturnsEmptyList(t *testing.T) {
	d, sessionID, events := setupReactions(t, config.ChatConfig{})
	raw, err := d.CallTool(context.Background(), "message_react", map[string]any{"agent": "bot", "session_id": sessionID, "message_id": "a1", "emoji": "👍", "remove": true})
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &out), raw)
	reactions, ok := out["reactions"].([]any)
	require.True(t, ok, "a message without reactions encodes an empty list, not null: %s", raw)
	assert.Empty(t, reactions)
	assert.NotContains(t, out, "delivered")
	assert.Empty(t, *events)
}

func TestSessionReact_ContextAndLookupErrors(t *testing.T) {
	d, sessionID, _ := setupReactions(t, config.ChatConfig{})
	withSession := agent.WithSessionID(context.Background(), sessionID)
	withAgent := agent.WithSessionAgentID(withSession, "bot")

	assert.Contains(t, callToolError(withSession, t, d, "session_react", map[string]any{"message_id": "u1"}), "no active session agent")
	assert.Contains(t, callToolError(withAgent, t, d, "session_react", map[string]any{}), "message_id is required",
		"without a message being answered, the agent has to name one")
	assert.Contains(t, callToolError(withAgent, t, d, "session_react", map[string]any{"message_id": "nope"}), "nope")
	assert.Empty(t, reactionsOf(t, d, sessionID, "u1"))
}

func TestNonNilReactions(t *testing.T) {
	got := nonNilReactions(nil)
	require.NotNil(t, got)
	assert.Empty(t, got)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Equal(t, "[]", string(raw))

	in := []domain.MessageReaction{{Emoji: "👍", By: domain.ReactorUser}}
	assert.Equal(t, in, nonNilReactions(in))
}
