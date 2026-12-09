package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/store"
)

func userReaction(emoji string, remove bool) domain.ReactionChange {
	return domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: emoji, By: domain.ReactorUser}, Remove: remove}
}

func TestReactToMessage_StoresFoldsAndNotifies(t *testing.T) {
	setTestDataDir(t)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: "Shall I deploy?"}))

	var observed []domain.ReactionChange
	SetReactionObserver(func(agentID, sessionID string, target domain.Message, change domain.ReactionChange) {
		assert.Equal(t, "bot", agentID)
		assert.Equal(t, "s1", sessionID)
		assert.Equal(t, "m1", target.ID)
		observed = append(observed, change)
	})
	t.Cleanup(func() { SetReactionObserver(nil) })

	msg, err := ReactToMessage("bot", "s1", "m1", userReaction("👍", false))
	require.NoError(t, err)
	require.Len(t, msg.Reactions, 1)
	assert.Equal(t, "👍", msg.Reactions[0].Emoji)

	// The same reaction again changes nothing and is not stored twice.
	_, err = ReactToMessage("bot", "s1", "m1", userReaction("👍", false))
	require.NoError(t, err)
	_, err = ReactToMessage("bot", "s1", "m1", domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorAgent}})
	require.NoError(t, err)

	got, err := FindSessionMessage("bot", "s1", "m1")
	require.NoError(t, err)
	require.Len(t, got.Reactions, 2, "reactions persist and fold back in on read")
	assert.Equal(t, domain.ReactorUser, got.Reactions[0].By)
	assert.Equal(t, domain.ReactorAgent, got.Reactions[1].By)

	_, err = ReactToMessage("bot", "s1", "m1", userReaction("👍", true))
	require.NoError(t, err)
	got, err = FindSessionMessage("bot", "s1", "m1")
	require.NoError(t, err)
	require.Len(t, got.Reactions, 1)
	assert.Equal(t, domain.ReactorAgent, got.Reactions[0].By)
	assert.Len(t, observed, 3, "only real changes reach the observer")

	_, err = ReactToMessage("bot", "s1", "missing", userReaction("👍", false))
	assert.ErrorContains(t, err, "not found")
	_, err = ReactToMessage("bot", "s1", "m1", userReaction(" ", false))
	assert.ErrorContains(t, err, "emoji is required")
	_, err = ReactToMessage("bot", "s1", "m1", domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: "someone"}})
	assert.ErrorContains(t, err, "must be by")
}

func TestFoldMessages_MergesMarkers(t *testing.T) {
	lines := []domain.Message{
		{ID: "m1", Role: domain.MessageRoleUser, Content: "hi"},
		{ID: "m1", ResponseID: "m2"},
		{ID: "m2", Role: domain.MessageRoleAssistant, Content: "hello"},
		{ID: "m2", ChannelMessageID: "1700000000"},
		{ID: "m2", Reaction: &domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "🎉", By: domain.ReactorUser}}},
		{ID: "gone", Reaction: &domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "🎉", By: domain.ReactorUser}}},
	}
	out := FoldMessages(lines)
	require.Len(t, out, 2)
	assert.Equal(t, "m2", out[0].ResponseID)
	assert.Equal(t, "1700000000", out[1].ChannelMessageID)
	require.Len(t, out[1].Reactions, 1)
	assert.Equal(t, "🎉", out[1].Reactions[0].Emoji)
}

func TestChannelMessageIDs(t *testing.T) {
	setTestDataDir(t)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: "one"}))
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m2", Role: domain.MessageRoleUser, Content: "two"}))

	latest, ok := LatestSessionMessage("bot", "s1", domain.MessageRoleAssistant)
	require.True(t, ok)
	assert.Equal(t, "m1", latest.ID)
	require.NoError(t, SetMessageChannelID("bot", "s1", "m1", "ts-1"))
	found, ok := FindSessionMessageByChannelID("bot", "s1", "ts-1")
	require.True(t, ok)
	assert.Equal(t, "m1", found.ID)
	_, ok = FindSessionMessageByChannelID("bot", "s1", "ts-2")
	assert.False(t, ok)
}

func TestReactionEventPrompt_NamesMessageAndEmoji(t *testing.T) {
	target := domain.Message{ID: "m7", Role: domain.MessageRoleAssistant, Content: "Plan: rename the module"}
	prompt := ReactionEventPrompt(target, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "❌", By: domain.ReactorUser, Name: "Ana"}})
	assert.Contains(t, prompt, "Ana reacted ❌ to your message (id m7)")
	assert.Contains(t, prompt, "Plan: rename the module")
	assert.Contains(t, prompt, "NO_REPLY")
}

func TestNewMessageReply_TruncatesAndNamesSender(t *testing.T) {
	long := strings.Repeat("a", domain.ReplySnippetLength+10)
	reply := domain.NewMessageReply(domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: long})
	assert.Equal(t, "assistant", reply.Sender)
	assert.Equal(t, domain.ReplySnippetLength+1, len([]rune(reply.Content)), "truncated with an ellipsis")
	reply = domain.NewMessageReply(domain.Message{ID: "m2", Role: domain.MessageRoleUser, Sender: &domain.MessageSender{Name: "Ana"}, Content: "hi"})
	assert.Equal(t, "Ana", reply.Sender)
}

// A reply stores the quoted message and the model sees it before the prompt.
func TestPrompt_ReplyToQuotesMessageForModel(t *testing.T) {
	setTestDataDir(t)
	sess, err := NewSessionManager().Create("reply-agent")
	require.NoError(t, err)
	path := store.SessionPath("reply-agent", sess.ID)
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: "Option A or B?", Timestamp: time.Now()}))

	provider := &sequenceProvider{responses: [][]llm.Event{{{Type: llm.EventTypeText, Text: "B it is"}, {Type: llm.EventTypeDone}}}}
	r := NewAgentRunner(&domain.Agent{ID: "reply-agent", Model: "anthropic/test"}, &config.AgentConfig{Name: "reply-agent"}, provider, nil)
	ctx := WithReplyTo(WithSessionID(context.Background(), sess.ID), "m1")
	done := make(chan struct{})
	r.PromptWithOverrides(ctx, "B please", RunOverrides{}, func(e StreamEvent) {
		if e.Type == StreamEventDone || e.Type == StreamEventError {
			close(done)
		}
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timeout")
	}

	msgs, err := readSessionMessages("reply-agent", sess.ID)
	require.NoError(t, err)
	var prompt domain.Message
	for _, m := range msgs {
		if m.Role == domain.MessageRoleUser {
			prompt = m
		}
	}
	require.NotNil(t, prompt.ReplyTo)
	assert.Equal(t, "m1", prompt.ReplyTo.ID)
	assert.Equal(t, "Option A or B?", prompt.ReplyTo.Content)
	assert.Equal(t, "B please", prompt.Content, "the stored text stays what the user typed")

	require.NotEmpty(t, provider.requests)
	req := provider.requests[0]
	last := req.Messages[len(req.Messages)-1]
	assert.Contains(t, last.Content, `[In reply to message m1 from assistant: "Option A or B?"]`)
	assert.Contains(t, last.Content, "B please")
	assert.Equal(t, 1, strings.Count(last.Content, "In reply to"), "the quote is not repeated")
}

func TestPrompt_ChannelReplyResolvesNativeQuote(t *testing.T) {
	setTestDataDir(t)
	sess, err := NewSessionManager().Create("chan-agent")
	require.NoError(t, err)
	path := store.SessionPath("chan-agent", sess.ID)
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: "Ready?", Timestamp: time.Now()}))
	require.NoError(t, SetMessageChannelID("chan-agent", sess.ID, "m1", "111"))

	provider := &sequenceProvider{responses: [][]llm.Event{{{Type: llm.EventTypeText, Text: "ok"}, {Type: llm.EventTypeDone}}}}
	r := NewAgentRunner(&domain.Agent{ID: "chan-agent", Model: "anthropic/test"}, &config.AgentConfig{Name: "chan-agent"}, provider, nil)
	ctx := WithChannelMessage(WithSessionID(context.Background(), sess.ID), "222", "111")
	done := make(chan struct{})
	r.PromptWithOverrides(ctx, "yes", RunOverrides{}, func(e StreamEvent) {
		if e.Type == StreamEventDone || e.Type == StreamEventError {
			close(done)
		}
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timeout")
	}
	found, ok := FindSessionMessageByChannelID("chan-agent", sess.ID, "222")
	require.True(t, ok, "the prompt keeps its channel message ID")
	require.NotNil(t, found.ReplyTo)
	assert.Equal(t, "m1", found.ReplyTo.ID)
}

// runReplyTurn runs a turn in sessionID with ctx and returns the reply
// target its delivery received.
func runReplyTurn(ctx context.Context, t *testing.T, agentID, sessionID string) (*domain.Message, bool) {
	t.Helper()
	var (
		got       *domain.Message
		delivered bool
	)
	RegisterSessionDelivery(agentID, sessionID, "signal", "+5", func(_ string, replyTo *domain.Message) {
		got, delivered = replyTo, true
	})
	t.Cleanup(func() { ClearSessionDelivery(agentID, sessionID) })
	provider := &sequenceProvider{responses: [][]llm.Event{{{Type: llm.EventTypeText, Text: "ok"}, {Type: llm.EventTypeDone}}}}
	r := NewAgentRunner(&domain.Agent{ID: agentID, Model: "anthropic/test"}, &config.AgentConfig{Name: agentID}, provider, nil)
	done := make(chan struct{})
	r.PromptWithOverrides(WithSessionID(ctx, sessionID), "question", RunOverrides{}, func(e StreamEvent) {
		if e.Type == StreamEventDone || e.Type == StreamEventError {
			close(done)
		}
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timeout")
	}
	return got, delivered
}

func TestPrompt_ReplyDeliveryTargetsChannelPrompt(t *testing.T) {
	setTestDataDir(t)
	sess, err := NewSessionManager().Create("reply-agent")
	require.NoError(t, err)

	got, delivered := runReplyTurn(WithChannelMessage(context.Background(), "333", ""), t, "reply-agent", sess.ID)
	require.True(t, delivered)
	require.NotNil(t, got, "a reply to a channel message is a native reply to it")
	assert.Equal(t, "333", got.ChannelMessageID)
	assert.Equal(t, "question", got.Content)
}

func TestPrompt_ReplyDeliveryTargetsAviaryReplyTo(t *testing.T) {
	setTestDataDir(t)
	sess, err := NewSessionManager().Create("reply-agent")
	require.NoError(t, err)
	path := store.SessionPath("reply-agent", sess.ID)
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleUser, Content: "Deploy?", Timestamp: time.Now()}))
	require.NoError(t, SetMessageChannelID("reply-agent", sess.ID, "m1", "111"))

	got, delivered := runReplyTurn(WithReplyTo(context.Background(), "m1"), t, "reply-agent", sess.ID)
	require.True(t, delivered)
	require.NotNil(t, got, "reply_to names the native reply's target")
	assert.Equal(t, "m1", got.ID)
	assert.Equal(t, "111", got.ChannelMessageID)
}

func TestPrompt_ReplyDeliveryPlainWithoutChannelID(t *testing.T) {
	setTestDataDir(t)
	sess, err := NewSessionManager().Create("reply-agent")
	require.NoError(t, err)
	path := store.SessionPath("reply-agent", sess.ID)
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleUser, Content: "web only", Timestamp: time.Now()}))

	got, delivered := runReplyTurn(context.Background(), t, "reply-agent", sess.ID)
	require.True(t, delivered)
	assert.Nil(t, got, "a prompt typed in Aviary has no channel message to reply to")

	got, delivered = runReplyTurn(WithReplyTo(context.Background(), "m1"), t, "reply-agent", sess.ID)
	require.True(t, delivered)
	assert.Nil(t, got, "a reply_to target with no channel message ID sends a plain message")
}

func TestPriorLine_IncludesReplyAndReactions(t *testing.T) {
	f := historyFormatter{simpleSource: "web", lastSource: "web"}
	line := f.priorLine(domain.Message{
		ID: "m3", Role: domain.MessageRoleUser, Content: "sure",
		ReplyTo:   &domain.MessageReply{ID: "m1", Sender: "assistant", Content: "Deploy?"},
		Reactions: []domain.MessageReaction{{Emoji: "👍", By: domain.ReactorAgent}},
	})
	assert.Contains(t, line, `[In reply to message m1 from assistant: "Deploy?"]`)
	assert.Contains(t, line, "[reactions: 👍 by agent]")
}
