package agent

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func TestReactionContextHelpers_EmptyValuesLeaveContextUnchanged(t *testing.T) {
	ctx := context.Background()

	assert.Equal(t, ctx, WithPromptMessageID(ctx, ""))
	assert.Equal(t, ctx, WithReplyTo(ctx, "  "))
	assert.Equal(t, ctx, WithMessageEvent(ctx, ""))
	assert.Equal(t, ctx, WithChannelMessage(ctx, "", ""))

	id, ok := PromptMessageIDFromContext(ctx)
	assert.False(t, ok)
	assert.Empty(t, id)
	id, ok = ReplyToFromContext(ctx)
	assert.False(t, ok)
	assert.Empty(t, id)
	assert.Empty(t, MessageEventFromContext(ctx))
	assert.Equal(t, channelMessageRef{}, channelMessageFromContext(ctx))
}

func TestReactionContextHelpers_RoundTripValues(t *testing.T) {
	ctx := WithPromptMessageID(context.Background(), "m1")
	ctx = WithReplyTo(ctx, " m0 ")
	ctx = WithMessageEvent(ctx, domain.EventReaction)
	ctx = WithChannelMessage(ctx, "", "ts-9")

	id, ok := PromptMessageIDFromContext(ctx)
	assert.True(t, ok)
	assert.Equal(t, "m1", id)
	id, ok = ReplyToFromContext(ctx)
	assert.True(t, ok)
	assert.Equal(t, "m0", id, "the reply ID is trimmed")
	assert.Equal(t, domain.EventReaction, MessageEventFromContext(ctx))
	assert.Equal(t, channelMessageRef{replyTo: "ts-9"}, channelMessageFromContext(ctx),
		"a native reply without its own channel ID is still recorded")
}

func TestSessionMessageHelpers_MissingSession(t *testing.T) {
	setTestDataDir(t)

	_, err := FindSessionMessage("bot", "nope", "m1")
	assert.ErrorContains(t, err, `session "nope" not found`)
	_, ok := LatestSessionMessage("bot", "nope", domain.MessageRoleUser)
	assert.False(t, ok)
	_, ok = FindSessionMessageByChannelID("bot", "nope", "ts-1")
	assert.False(t, ok)
	_, err = ReactToMessage("bot", "nope", "m1", userReaction("👍", false))
	assert.ErrorContains(t, err, "not found")
}

func TestSessionMessageHelpers_UnreadableSession(t *testing.T) {
	setTestDataDir(t)
	// A directory where the session file belongs exists but cannot be read
	// as JSONL on any platform.
	require.NoError(t, os.MkdirAll(store.SessionPath("bot", "s1"), 0o700))

	_, err := FindSessionMessage("bot", "s1", "m1")
	assert.Error(t, err)
	assert.NotContains(t, err.Error(), "not found")
	_, ok := LatestSessionMessage("bot", "s1", domain.MessageRoleUser)
	assert.False(t, ok)
	_, ok = FindSessionMessageByChannelID("bot", "s1", "ts-1")
	assert.False(t, ok)
}

func TestLatestSessionMessage_NoMessageWithRole(t *testing.T) {
	setTestDataDir(t)
	require.NoError(t, store.AppendJSONL(store.SessionPath("bot", "s1"), domain.Message{ID: "m1", Role: domain.MessageRoleUser, Content: "hi"}))

	_, ok := LatestSessionMessage("bot", "s1", domain.MessageRoleAssistant)
	assert.False(t, ok)
	got, ok := LatestSessionMessage("bot", "s1", domain.MessageRoleUser)
	require.True(t, ok)
	assert.Equal(t, "m1", got.ID)
}

func TestSetMessageChannelID_EmptyIDsWriteNothing(t *testing.T) {
	setTestDataDir(t)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: "one"}))
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	require.NoError(t, SetMessageChannelID("bot", "s1", "", "ts-1"))
	require.NoError(t, SetMessageChannelID("bot", "s1", "m1", ""))

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	_, ok := FindSessionMessageByChannelID("bot", "s1", "")
	assert.False(t, ok, "an empty channel ID never matches")
}

func TestFindSessionMessageByChannelID_PrefersLatest(t *testing.T) {
	setTestDataDir(t)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleUser, Content: "one"}))
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m2", Role: domain.MessageRoleAssistant, Content: "two"}))
	require.NoError(t, SetMessageChannelID("bot", "s1", "m1", "ts-1"))
	require.NoError(t, SetMessageChannelID("bot", "s1", "m2", "ts-1"))

	got, ok := FindSessionMessageByChannelID("bot", "s1", "ts-1")
	require.True(t, ok)
	assert.Equal(t, "m2", got.ID)
}

func TestReactToMessage_RejectsInvalidChanges(t *testing.T) {
	setTestDataDir(t)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "sys", Role: domain.MessageRoleSystem, Content: "rules"}))
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleUser, Content: "hi"}))

	_, err := ReactToMessage("bot", "s1", "m1", userReaction(strings.Repeat("😀", maxEmojiLength+1), false))
	assert.ErrorContains(t, err, "too long")
	_, err = ReactToMessage("bot", "s1", "sys", userReaction("👍", false))
	assert.ErrorContains(t, err, "cannot be reacted to")

	// Removing a reaction that is not there changes nothing and stores nothing.
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	msg, err := ReactToMessage("bot", "s1", "m1", userReaction("👍", true))
	require.NoError(t, err)
	assert.Empty(t, msg.Reactions)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestReactToMessage_KeepsGivenTimestampWithoutObserver(t *testing.T) {
	setTestDataDir(t)
	SetReactionObserver(nil)
	require.NoError(t, store.AppendJSONL(store.SessionPath("bot", "s1"), domain.Message{ID: "m1", Role: domain.MessageRoleUser, Content: "hi"}))

	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	change := userReaction(" 🎉 ", false)
	change.Timestamp = at
	msg, err := ReactToMessage("bot", "s1", "m1", change)
	require.NoError(t, err)
	require.Len(t, msg.Reactions, 1)
	assert.Equal(t, "🎉", msg.Reactions[0].Emoji, "the emoji is trimmed")
	assert.True(t, msg.Reactions[0].Timestamp.Equal(at))
}

func TestReactionEventPrompt_UserMessageAndDefaults(t *testing.T) {
	target := domain.Message{ID: "m3", Role: domain.MessageRoleUser}
	prompt := ReactionEventPrompt(target, userReaction("👍", false))
	assert.True(t, strings.HasPrefix(prompt, `[Reaction] The user reacted 👍 to a user message (id m3): ""`), prompt)

	prompt = ReactionEventPrompt(domain.Message{ID: "m4", Role: domain.MessageRoleAssistant, Content: "ok"}, userReaction("❌", true))
	assert.Contains(t, prompt, `The user reacted ❌ to your message (id m4): "ok"`)
}

func TestReplyContext(t *testing.T) {
	assert.Empty(t, replyContext(nil))
	assert.Empty(t, replyContext(&domain.MessageReply{Content: "no id"}))
	assert.Equal(t, `[In reply to message m1 from assistant: "hi"]`,
		replyContext(&domain.MessageReply{ID: "m1", Role: domain.MessageRoleAssistant, Content: "hi"}),
		"the role names a sender-less reply")
	assert.Equal(t, `[In reply to message m1 from Ana: "hi"]`,
		replyContext(&domain.MessageReply{ID: "m1", Role: domain.MessageRoleUser, Sender: "Ana", Content: "hi"}))

	reply := &domain.MessageReply{ID: "m1", Sender: "Ana", Content: "hi"}
	assert.Equal(t, "body", withReplyContext(nil, "body"))
	assert.Equal(t, `[In reply to message m1 from Ana: "hi"]`, withReplyContext(reply, ""))
	assert.Equal(t, "[In reply to message m1 from Ana: \"hi\"]\nbody", withReplyContext(reply, "body"))
}

func TestResolveReplyTo(t *testing.T) {
	setTestDataDir(t)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, store.AppendJSONL(path, domain.Message{ID: "m1", Role: domain.MessageRoleAssistant, Content: "one"}))
	require.NoError(t, SetMessageChannelID("bot", "s1", "m1", "ts-1"))

	assert.Nil(t, resolveReplyTo(context.Background(), "bot", "s1"))

	reply := resolveReplyTo(WithReplyTo(context.Background(), "m1"), "bot", "s1")
	require.NotNil(t, reply)
	assert.Equal(t, "m1", reply.ID)
	assert.Nil(t, resolveReplyTo(WithReplyTo(context.Background(), "missing"), "bot", "s1"),
		"an unknown reply ID yields no quote")

	reply = resolveReplyTo(WithChannelMessage(context.Background(), "ts-2", "ts-1"), "bot", "s1")
	require.NotNil(t, reply)
	assert.Equal(t, "m1", reply.ID)
	assert.Nil(t, resolveReplyTo(WithChannelMessage(context.Background(), "ts-2", "ts-unknown"), "bot", "s1"))
	assert.Nil(t, resolveReplyTo(WithChannelMessage(context.Background(), "ts-2", ""), "bot", "s1"))
}
