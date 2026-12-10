package channels

import (
	"context"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/slack-go/slack/slackevents"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func TestSignalSendAndGetIDReturnsSentTimestamp(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	fd.SetResult("send", map[string]any{"timestamp": 1712345678901})
	id, err := newSignalRPCChannel(fd.Addr()).SendAndGetID("+15550001111", "hi")
	require.NoError(t, err)
	assert.Equal(t, "1712345678901", id)
}

func TestSignalSendReaction(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	ch := NewSignalChannel("+12130000000", fd.Addr(), nil, false, false, false, false, "m", nil)

	require.NoError(t, ch.SendReaction("+15550001111", ReactionTarget{MessageID: "555", FromAgent: true}, "👍", false))
	req := fd.waitRequest(t, "sendReaction", 0)
	params := req["params"].(map[string]any)
	assert.Equal(t, "+12130000000", params["targetAuthor"], "the agent's own message is authored by its phone")
	assert.Equal(t, float64(555), params["targetSentTimestamp"])
	assert.Nil(t, params["remove"])

	require.NoError(t, ch.SendReaction("+15550001111", ReactionTarget{MessageID: "556", Author: "+15550001111"}, "👍", true))
	reqs := fd.SentRequests()
	params = reqs[len(reqs)-1]["params"].(map[string]any)
	assert.Equal(t, "+15550001111", params["targetAuthor"])
	assert.Equal(t, true, params["remove"])

	assert.Error(t, ch.SendReaction("+1", ReactionTarget{MessageID: "x", FromAgent: true}, "👍", false))
	assert.Error(t, ch.SendReaction("+1", ReactionTarget{MessageID: "5"}, "👍", false), "a user message needs its author")
}

func TestSignalSendReplyQuotesTarget(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	fd.SetResult("send", map[string]any{"timestamp": 1712345678999})
	ch := NewSignalChannel("+12130000000", fd.Addr(), nil, false, false, false, false, "m", nil)

	id, err := ch.SendReplyAndGetID("+15550001111", ReplyTarget{MessageID: "555", Author: "+15550001111", Text: "Ready?"}, "yes")
	require.NoError(t, err)
	assert.Equal(t, "1712345678999", id)
	params := fd.waitRequest(t, "send", 0)["params"].(map[string]any)
	assert.Equal(t, float64(555), params["quoteTimestamp"])
	assert.Equal(t, "+15550001111", params["quoteAuthor"])
	assert.Equal(t, "Ready?", params["quoteMessage"])
	assert.Equal(t, "yes", params["message"])

	_, err = ch.SendReplyAndGetID("+15550001111", ReplyTarget{MessageID: "556", FromAgent: true}, "again")
	require.NoError(t, err)
	reqs := fd.SentRequests()
	params = reqs[len(reqs)-1]["params"].(map[string]any)
	assert.Equal(t, "+12130000000", params["quoteAuthor"], "the agent's own message is authored by its phone")
}

func TestSignalSendReplyWithoutValidTargetIsPlain(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	ch := NewSignalChannel("+12130000000", fd.Addr(), nil, false, false, false, false, "m", nil)

	for _, target := range []ReplyTarget{{MessageID: "not-a-timestamp", FromAgent: true}, {MessageID: "555"}} {
		_, err := ch.SendReplyAndGetID("+15550001111", target, "hi")
		require.NoError(t, err)
		reqs := fd.SentRequests()
		params := reqs[len(reqs)-1]["params"].(map[string]any)
		assert.NotContains(t, params, "quoteTimestamp")
		assert.NotContains(t, params, "quoteAuthor")
	}

	_, err := ch.SendAndGetID("+15550001111", "plain")
	require.NoError(t, err)
	reqs := fd.SentRequests()
	assert.NotContains(t, reqs[len(reqs)-1]["params"].(map[string]any), "quoteTimestamp")
}

func TestDiscordReplyReferencesTarget(t *testing.T) {
	msg := discordReply("D1", ReplyTarget{MessageID: "999", Text: "Ready?"}, "yes")
	assert.Equal(t, "yes", msg.Content)
	require.NotNil(t, msg.Reference)
	assert.Equal(t, "999", msg.Reference.MessageID)
	assert.Equal(t, "D1", msg.Reference.ChannelID)
	require.NotNil(t, msg.Reference.FailIfNotExists)
	assert.False(t, *msg.Reference.FailIfNotExists, "a deleted target still gets the reply")
}

func TestDiscordSendReplyNotConnected(t *testing.T) {
	_, err := (&DiscordChannel{}).SendReplyAndGetID("D1", ReplyTarget{MessageID: "1"}, "x")
	assert.Error(t, err)
}

func TestSlackReactionNames(t *testing.T) {
	assert.Equal(t, "👍", slackReactionEmoji("+1"))
	assert.Equal(t, "👍", slackReactionEmoji("thumbsup::skin-tone-3"))
	assert.Equal(t, "❌", slackReactionEmoji("x"))
	assert.Equal(t, ":partyparrot:", slackReactionEmoji("partyparrot"))
	assert.Equal(t, "+1", slackReactionName("👍"))
	assert.Equal(t, "x", slackReactionName("❌"))
	assert.Equal(t, "partyparrot", slackReactionName(":partyparrot:"))
	assert.Equal(t, "", slackReactionName("🦜"))
}

func TestSlackReactionEventsReported(t *testing.T) {
	ch := NewSlackChannel("xapp", "xoxb", []config.AllowFromEntry{{From: "U1", AllowedGroups: "*"}}, "m", nil)
	ch.botUserID = "UBOT"
	var got []IncomingReaction
	ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
	item := slackevents.Item{Type: "message", Channel: "C1", Timestamp: "171.5"}

	ch.handleEventsAPI(nil, slackevents.EventsAPIEvent{InnerEvent: slackevents.EventsAPIInnerEvent{Data: &slackevents.ReactionAddedEvent{User: "U1", Reaction: "+1", ItemUser: "UBOT", Item: item}}})
	ch.handleEventsAPI(nil, slackevents.EventsAPIEvent{InnerEvent: slackevents.EventsAPIInnerEvent{Data: &slackevents.ReactionRemovedEvent{User: "U1", Reaction: "x", Item: item}}})
	ch.handleEventsAPI(nil, slackevents.EventsAPIEvent{InnerEvent: slackevents.EventsAPIInnerEvent{Data: &slackevents.ReactionAddedEvent{User: "UBOT", Reaction: "+1", Item: item}}})
	ch.handleEventsAPI(nil, slackevents.EventsAPIEvent{InnerEvent: slackevents.EventsAPIInnerEvent{Data: &slackevents.ReactionAddedEvent{User: "U9", Reaction: "+1", Item: item}}})

	require.Len(t, got, 2, "the bot's own and disallowed users' reactions are dropped")
	assert.Equal(t, IncomingReaction{Type: "slack", From: "U1", SenderName: "U1", Channel: "C1", TargetMessageID: "171.5", TargetAuthor: "UBOT", Emoji: "👍", Prompt: true, ReceivedAt: got[0].ReceivedAt}, got[0])
	assert.True(t, got[1].Remove)
	assert.Equal(t, "❌", got[1].Emoji)
}

func TestSlackReactionEventsIgnoredForIncompleteTargets(t *testing.T) {
	ch := NewSlackChannel("xapp", "xoxb", []config.AllowFromEntry{{From: "U1", AllowedGroups: "*"}}, "m", nil)
	var got []IncomingReaction
	ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
	item := slackevents.Item{Type: "message", Channel: "C1", Timestamp: "171.5"}

	for name, tc := range map[string]struct {
		user, reaction string
		item           slackevents.Item
	}{
		"non-message item": {"U1", "+1", slackevents.Item{Type: "file", Channel: "C1", Timestamp: "171.5"}},
		"empty channel":    {"U1", "+1", slackevents.Item{Type: "message", Timestamp: "171.5"}},
		"empty timestamp":  {"U1", "+1", slackevents.Item{Type: "message", Channel: "C1"}},
		"empty user":       {"", "+1", item},
		"empty reaction":   {"U1", "", item},
	} {
		ch.handleReaction(tc.user, tc.reaction, "", tc.item, false)
		assert.Empty(t, got, name)
	}
	ch.handleReaction("U1", "+1", "", item, false)
	assert.Len(t, got, 1, "a complete reaction is still reported")
}

func TestDiscordReactionsAndReplies(t *testing.T) {
	ch := NewDiscordChannel("tok", []config.AllowFromEntry{{From: "u1", AllowedGroups: "*"}}, "m", nil)
	var got []IncomingReaction
	ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
	ch.onReactionAdd(nil, &discordgo.MessageReactionAdd{MessageReaction: &discordgo.MessageReaction{UserID: "u1", MessageID: "m1", ChannelID: "c1", Emoji: discordgo.Emoji{Name: "👍"}}})
	ch.onReactionRemove(nil, &discordgo.MessageReactionRemove{MessageReaction: &discordgo.MessageReaction{UserID: "u1", MessageID: "m1", ChannelID: "c1", Emoji: discordgo.Emoji{Name: "blob", ID: "42"}}})
	ch.onReactionAdd(nil, &discordgo.MessageReactionAdd{MessageReaction: &discordgo.MessageReaction{UserID: "u9", MessageID: "m1", ChannelID: "c1", Emoji: discordgo.Emoji{Name: "👍"}}})
	require.Len(t, got, 2)
	assert.Equal(t, "m1", got[0].TargetMessageID)
	assert.Equal(t, "👍", got[0].Emoji)
	assert.True(t, got[0].Prompt)
	assert.True(t, got[1].Remove)
	assert.Equal(t, ":blob:", got[1].Emoji)

	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })
	ch.handleMessage(&discordgo.Message{
		ID: "m2", ChannelID: "c1", Content: "yes", Author: &discordgo.User{ID: "u1"},
		MessageReference:  &discordgo.MessageReference{MessageID: "m1"},
		ReferencedMessage: &discordgo.Message{Content: "Ship it?", Author: &discordgo.User{Username: "bot"}},
	}, "")
	msg := <-msgs
	assert.Equal(t, "m2", msg.MessageID)
	assert.Equal(t, "m1", msg.ReplyToMessageID)
	assert.Equal(t, "Ship it?", msg.QuoteText)
	assert.Equal(t, "bot", msg.QuoteAuthor)
}

// reactionChannel records the reactions sent through it and the messages
// sent with IDs.
type reactionChannel struct {
	sent     []string
	reaction []string
	nextID   string
}

func (c *reactionChannel) Start(context.Context) error { return nil }
func (c *reactionChannel) Stop() {
	// No-op: the test double holds no connection to stop.
}
func (c *reactionChannel) Send(_, text string) error { c.sent = append(c.sent, text); return nil }
func (c *reactionChannel) OnMessage(func(IncomingMessage)) {
	// No-op: the test double never receives incoming messages.
}
func (c *reactionChannel) SendAndGetID(_, text string) (string, error) {
	c.sent = append(c.sent, text)
	return c.nextID, nil
}
func (c *reactionChannel) SendReaction(channel string, target ReactionTarget, emoji string, remove bool) error {
	op := "add"
	if remove {
		op = "remove"
	}
	c.reaction = append(c.reaction, channel+"/"+target.MessageID+"/"+emoji+"/"+op)
	return nil
}

// replyChannel is a reactionChannel with native replies.
type replyChannel struct {
	reactionChannel
	replies []string
}

func (c *replyChannel) SendReplyAndGetID(channel string, target ReplyTarget, text string) (string, error) {
	c.replies = append(c.replies, channel+"/"+target.MessageID+"/"+text)
	return c.nextID, nil
}

func TestManagerSendReplyOnConfiguredChannel(t *testing.T) {
	mgr := NewManager()
	replies := &replyChannel{reactionChannel: reactionChannel{nextID: "r-1"}}
	plain := &reactionChannel{nextID: "p-1"}
	mgr.channels[channelKey("bot", "discord", "srv")] = replies
	mgr.channels[channelKey("bot", "slack", "ws")] = plain

	require.NoError(t, mgr.SendReplyOnConfiguredChannel("bot", "discord", "srv", "D1", ReplyTarget{MessageID: "m-9"}, "hi"))
	assert.Equal(t, []string{"D1/m-9/hi"}, replies.replies)
	assert.Empty(t, replies.sent)
	assert.Equal(t, "r-1", mgr.LastSentMessageID("bot", "discord", "srv", "D1"), "the reply's ID is recorded for reactions")

	require.NoError(t, mgr.SendReplyOnConfiguredChannel("bot", "discord", "srv", "D1", ReplyTarget{}, "plain"))
	assert.Equal(t, []string{"plain"}, replies.sent, "no target message sends a plain message")

	require.NoError(t, mgr.SendReplyOnConfiguredChannel("bot", "slack", "ws", "C1", ReplyTarget{MessageID: "ts"}, "hello"))
	assert.Equal(t, []string{"hello"}, plain.sent, "a channel without native replies sends a plain message")
	assert.Equal(t, "p-1", mgr.LastSentMessageID("bot", "slack", "ws", "C1"))

	assert.Error(t, mgr.SendReplyOnConfiguredChannel("bot", "discord", "missing", "D1", ReplyTarget{MessageID: "x"}, "hi"))
}

func TestManagerRecordsSentIDsAndSendsReactions(t *testing.T) {
	mgr := NewManager()
	ch := &reactionChannel{nextID: "ts-1"}
	mgr.channels[channelKey("bot", "slack", "cfg")] = ch

	require.NoError(t, mgr.SendOnConfiguredChannel("bot", "slack", "cfg", "C1", "hello"))
	assert.Equal(t, "ts-1", mgr.LastSentMessageID("bot", "slack", "cfg", "C1"))
	assert.Equal(t, "", mgr.LastSentMessageID("bot", "slack", "cfg", "C2"))

	require.NoError(t, mgr.SendReactionOnConfiguredChannel("bot", "slack", "cfg", "C1", ReactionTarget{MessageID: "ts-1"}, "👍", false))
	assert.Equal(t, []string{"C1/ts-1/👍/add"}, ch.reaction)
	assert.Error(t, mgr.SendReactionOnConfiguredChannel("bot", "slack", "missing", "C1", ReactionTarget{}, "👍", false))
}

func TestRouteSharedSlackReaction(t *testing.T) {
	ch := NewSlackChannel("xapp", "xoxb", nil, "m", nil)
	specs := []channelSpec{
		{agentName: "a", channelConfig: config.ChannelConfig{Type: "slack", ID: "one", AllowFrom: []config.AllowFromEntry{{From: "U1", AllowedGroups: "*"}}}},
		{agentName: "b", channelConfig: config.ChannelConfig{Type: "slack", ID: "two", AllowFrom: []config.AllowFromEntry{{From: "U2", AllowedGroups: "*"}}}},
	}
	var agents []string
	routeSharedSlackReaction(ch, specs, IncomingReaction{From: "U1", Channel: "C1"}, func(agentName, _, _ string, _ Channel, _ IncomingReaction) {
		agents = append(agents, agentName)
	})
	assert.Equal(t, []string{"a"}, agents)
}
