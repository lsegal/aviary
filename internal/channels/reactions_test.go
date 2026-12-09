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

func (c *reactionChannel) Start(context.Context) error     { return nil }
func (c *reactionChannel) Stop()                           {}
func (c *reactionChannel) Send(_, text string) error       { c.sent = append(c.sent, text); return nil }
func (c *reactionChannel) OnMessage(func(IncomingMessage)) {}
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
