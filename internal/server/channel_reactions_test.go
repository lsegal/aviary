package server

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// fakeReactionChannels reports a fixed sent message ID and records the
// reactions sent through it.
type fakeReactionChannels struct {
	mu      sync.Mutex
	lastID  string
	reacted []string
	targets []channels.ReactionTarget
	err     error
}

func (f *fakeReactionChannels) LastSentMessageID(_, _, _, _ string) string { return f.lastID }

func (f *fakeReactionChannels) SendReactionOnConfiguredChannel(agentName, channelType, configuredID, channelID string, target channels.ReactionTarget, emoji string, remove bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	op := "add"
	if remove {
		op = "remove"
	}
	f.reacted = append(f.reacted, agentName+"/"+channelType+"/"+configuredID+"/"+channelID+"/"+target.MessageID+"/"+emoji+"/"+op)
	f.targets = append(f.targets, target)
	return f.err
}

func (f *fakeReactionChannels) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reacted...)
}

// reactionServer is a workflow-less server with a Slack channel whose
// session slack:C1 holds one exchange: a user message and the agent's
// reply, which has the channel ID ts-reply.
func reactionServer(t *testing.T, chCfg config.ChannelConfig) (*Server, *fakeReactionChannels, string) {
	t.Helper()
	srv := newWorkflowServer(t)
	if chCfg.Type != "" {
		srv.cfg.Agents[0].Channels[0] = chCfg
	}
	fake := &fakeReactionChannels{lastID: "ts-reply"}
	srv.reactionChannels = fake
	agent.SetReactionObserver(srv.mirrorReaction)
	t.Cleanup(func() { agent.SetReactionObserver(nil) })
	sendSlack(t, srv, "U1", "hello")
	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	return srv, fake, sess.ID
}

func latestAssistant(t *testing.T, sessionID string) domain.Message {
	t.Helper()
	msg, ok := agent.LatestSessionMessage("bot", sessionID, domain.MessageRoleAssistant)
	require.True(t, ok)
	return msg
}

func captureReactionEvents(t *testing.T) *[]string {
	t.Helper()
	var prompts []string
	prev := runReactionEvent
	runReactionEvent = func(_ *agent.AgentRunner, ctx context.Context, prompt string) {
		sid, _ := agent.SessionIDFromContext(ctx)
		replyTo, _ := agent.ReplyToFromContext(ctx)
		chType, _, chID, _ := agent.ChannelSessionFromContext(ctx)
		prompts = append(prompts, sid+"|"+replyTo+"|"+chType+":"+chID+"|"+agent.MessageEventFromContext(ctx)+"|"+prompt)
	}
	t.Cleanup(func() { runReactionEvent = prev })
	return &prompts
}

func TestChannelReplyRecordsChannelIDs(t *testing.T) {
	_, _, sessionID := reactionServer(t, config.ChannelConfig{})
	reply := latestAssistant(t, sessionID)
	assert.Equal(t, "ts-reply", reply.ChannelMessageID)
}

func TestIncomingNativeReplyBecomesQuotedReply(t *testing.T) {
	srv, _, sessionID := reactionServer(t, config.ChannelConfig{})
	reply := latestAssistant(t, sessionID)

	srv.handleIncomingChannelMessage(context.Background(), "bot", "slack", "team", stubChannel{}, channels.IncomingMessage{
		Type: "slack", Channel: "C1", From: "U1", SenderName: "Alice", Text: "yes, do it",
		MessageID: "ts-user", ReplyToMessageID: "ts-reply", QuoteAuthor: "bot", QuoteText: "Shall I?", ReceivedAt: time.Now(),
	})
	if runner, ok := srv.agents.Get("bot"); ok {
		runner.Wait()
	}
	msg, ok := agent.FindSessionMessageByChannelID("bot", sessionID, "ts-user")
	require.True(t, ok)
	assert.Equal(t, "yes, do it", msg.Content, "the quote is carried by reply_to, not the text")
	require.NotNil(t, msg.ReplyTo)
	assert.Equal(t, reply.ID, msg.ReplyTo.ID)
}

func TestIncomingNativeReplyToUnknownMessageKeepsQuoteText(t *testing.T) {
	srv, _, sessionID := reactionServer(t, config.ChannelConfig{})
	srv.handleIncomingChannelMessage(context.Background(), "bot", "slack", "team", stubChannel{}, channels.IncomingMessage{
		Type: "slack", Channel: "C1", From: "U1", SenderName: "Alice", Text: "agreed",
		MessageID: "ts-user2", ReplyToMessageID: "ts-unknown", QuoteAuthor: "Bob", QuoteText: "lunch?", ReceivedAt: time.Now(),
	})
	if runner, ok := srv.agents.Get("bot"); ok {
		runner.Wait()
	}
	msg, ok := agent.FindSessionMessageByChannelID("bot", sessionID, "ts-user2")
	require.True(t, ok)
	assert.Equal(t, "Bob: lunch?\n\nagreed", msg.Content)
	assert.Nil(t, msg.ReplyTo)
}

func TestIncomingReactionIsStoredAndDeliveredWithoutEcho(t *testing.T) {
	srv, fake, sessionID := reactionServer(t, config.ChannelConfig{})
	events := captureReactionEvents(t)
	reply := latestAssistant(t, sessionID)

	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: "👍", Prompt: true,
	})

	got := latestAssistant(t, sessionID)
	require.Len(t, got.Reactions, 1)
	assert.Equal(t, domain.MessageReaction{Emoji: "👍", By: domain.ReactorUser, Name: "Alice"}, domain.MessageReaction{Emoji: got.Reactions[0].Emoji, By: got.Reactions[0].By, Name: got.Reactions[0].Name})
	assert.Empty(t, fake.sent(), "a channel's reaction is not sent back to it")
	require.Len(t, *events, 1)
	assert.Contains(t, (*events)[0], sessionID+"|"+reply.ID+"|slack:C1|"+domain.EventReaction+"|[Reaction] Alice reacted 👍")

	// Removing it updates the message and runs no turn.
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: "👍", Remove: true, Prompt: true,
	})
	assert.Empty(t, latestAssistant(t, sessionID).Reactions)
	assert.Len(t, *events, 1)
	assert.Empty(t, fake.sent())
}

func TestIncomingReactionWithoutPromptIsOnlyStored(t *testing.T) {
	off := false
	srv, _, sessionID := reactionServer(t, config.ChannelConfig{Type: "slack", ID: "team", Name: "Team", ReactToEmoji: &off})
	events := captureReactionEvents(t)

	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: "🎉", Prompt: true,
	})
	assert.Len(t, latestAssistant(t, sessionID).Reactions, 1)
	assert.Empty(t, *events, "react_to_emoji off stores the reaction without a turn")

	// Unknown targets and conversations without a session are ignored.
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{Type: "slack", From: "U1", Channel: "C1", TargetMessageID: "nope", Emoji: "🎉"})
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{Type: "slack", From: "U1", Channel: "C404", TargetMessageID: "ts-reply", Emoji: "🎉"})
	assert.Empty(t, store.FindSessionPath("bot", "slack:C404"))
}

func TestLocalReactionsAreMirroredToTheChannel(t *testing.T) {
	_, fake, sessionID := reactionServer(t, config.ChannelConfig{})
	reply := latestAssistant(t, sessionID)

	_, err := agent.ReactToMessage("bot", sessionID, reply.ID, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorAgent}})
	require.NoError(t, err)
	_, err = agent.ReactToMessage("bot", sessionID, reply.ID, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorUser}})
	require.NoError(t, err)
	// The web user removes theirs; the agent's 👍 keeps the channel's.
	_, err = agent.ReactToMessage("bot", sessionID, reply.ID, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorUser}, Remove: true})
	require.NoError(t, err)
	_, err = agent.ReactToMessage("bot", sessionID, reply.ID, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorAgent}, Remove: true})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"bot/slack/team/C1/ts-reply/👍/add",
		"bot/slack/team/C1/ts-reply/👍/add",
		"bot/slack/team/C1/ts-reply/👍/remove",
	}, fake.sent())
	assert.True(t, fake.targets[0].FromAgent)

	// A message with no channel copy has nothing to react to.
	user, ok := agent.LatestSessionMessage("bot", sessionID, domain.MessageRoleUser)
	require.True(t, ok)
	_, err = agent.ReactToMessage("bot", sessionID, user.ID, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👀", By: domain.ReactorAgent}})
	require.NoError(t, err)
	assert.Len(t, fake.sent(), 3)
}

// threadSession creates the thread session slack:C1:<root> holding a user
// root message and the agent's reply, with the given channel IDs.
func threadSession(t *testing.T, root, reply string) string {
	t.Helper()
	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1:"+root)
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleUser, "question "+root))
	user, ok := agent.LatestSessionMessage("bot", sess.ID, domain.MessageRoleUser)
	require.True(t, ok)
	require.NoError(t, agent.SetMessageChannelID("bot", sess.ID, user.ID, root))
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleAssistant, "answer "+root))
	require.NoError(t, agent.SetMessageChannelID("bot", sess.ID, latestAssistant(t, sess.ID).ID, reply))
	return sess.ID
}

func TestIncomingReactionOnNonRootThreadMessage(t *testing.T) {
	on := true
	srv, fake, mainID := reactionServer(t, config.ChannelConfig{Type: "slack", ID: "team", Name: "Team", SeparateTopLevelSessions: &on})
	events := captureReactionEvents(t)
	threadSession(t, "100.1", "100.2")
	threadID := threadSession(t, "200.1", "200.2")
	sessionsBefore, err := agent.NewSessionManager().List("bot")
	require.NoError(t, err)

	// A reaction on the agent's reply inside a thread, not the thread's root.
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "200.2", Emoji: "👍", Prompt: true,
	})
	reply := latestAssistant(t, threadID)
	require.Len(t, reply.Reactions, 1)
	assert.Equal(t, "👍", reply.Reactions[0].Emoji)
	assert.Empty(t, latestAssistant(t, mainID).Reactions)
	assert.Empty(t, fake.sent())
	require.Len(t, *events, 1)
	assert.Contains(t, (*events)[0], threadID+"|"+reply.ID+"|slack:C1|"+domain.EventReaction+"|[Reaction] Alice reacted 👍")

	// The thread root and the main session's messages are still found.
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "200.1", Emoji: "👀",
	})
	root, ok := agent.FindSessionMessageByChannelID("bot", threadID, "200.1")
	require.True(t, ok)
	assert.Len(t, root.Reactions, 1)
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: "🎉",
	})
	assert.Len(t, latestAssistant(t, mainID).Reactions, 1)

	// Unknown messages create no session.
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", Channel: "C1", TargetMessageID: "300.1", Emoji: "🎉",
	})
	sessionsAfter, err := agent.NewSessionManager().List("bot")
	require.NoError(t, err)
	assert.Len(t, sessionsAfter, len(sessionsBefore))
	assert.Empty(t, store.FindSessionPath("bot", "slack:C1:300.1"))
}

func TestRecordReplyChannelIDKeepsAnExistingChannelID(t *testing.T) {
	_, _, sessionID := reactionServer(t, config.ChannelConfig{})
	reply := latestAssistant(t, sessionID)
	require.Equal(t, "ts-reply", reply.ChannelMessageID)

	recordReplyChannelID("bot", sessionID, "ts-other", time.Time{})
	recordReplyChannelID("bot", "", "ts-other", time.Time{})
	recordReplyChannelID("bot", sessionID, "", time.Time{})
	assert.Equal(t, "ts-reply", latestAssistant(t, sessionID).ChannelMessageID)
}

func TestRecordReplyChannelIDIgnoresRepliesOlderThanTheTurn(t *testing.T) {
	_ = newWorkflowServer(t)
	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C9")
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleAssistant, "old reply"))

	recordReplyChannelID("bot", sess.ID, "ts-late", time.Now().Add(time.Hour))
	assert.Empty(t, latestAssistant(t, sess.ID).ChannelMessageID)

	recordReplyChannelID("bot", sess.ID, "ts-late", time.Time{})
	assert.Equal(t, "ts-late", latestAssistant(t, sess.ID).ChannelMessageID)
}

func TestReplyChannelIDWithoutReactionChannels(t *testing.T) {
	srv := newWorkflowServer(t)
	srv.reactionChannels = nil
	assert.Empty(t, srv.replyChannelID("bot", "slack", "team", "C1"))
	srv.reactionChannels = &fakeReactionChannels{lastID: "ts-1"}
	assert.Equal(t, "ts-1", srv.replyChannelID("bot", "slack", "team", "C1"))
}

func TestIncomingReactionWithoutRunnerIsOnlyStored(t *testing.T) {
	srv, _, sessionID := reactionServer(t, config.ChannelConfig{})
	events := captureReactionEvents(t)
	agents := srv.agents
	t.Cleanup(func() { srv.agents = agents })

	srv.agents = agent.NewManager(nil)
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: "👍", Prompt: true,
	})
	srv.agents = nil
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: "🎉", Prompt: true,
	})

	assert.Len(t, latestAssistant(t, sessionID).Reactions, 2)
	assert.Empty(t, *events, "no runner, no turn")
}

func TestMirrorReactionNoOpPaths(t *testing.T) {
	srv, fake, sessionID := reactionServer(t, config.ChannelConfig{})
	reply := latestAssistant(t, sessionID)
	change := domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorAgent}}

	// A reaction being stored because a channel reported it is not echoed.
	key := reactionKey("bot", sessionID, reply.ID, change)
	incomingReactions.Store(key, struct{}{})
	srv.mirrorReaction("bot", sessionID, reply, change)
	incomingReactions.Delete(key)

	// A channel user's reaction is not sent back.
	srv.mirrorReaction("bot", sessionID, reply, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👍", By: domain.ReactorUser, Name: "Alice"}})

	// No reaction channels configured.
	srv.reactionChannels = nil
	srv.mirrorReaction("bot", sessionID, reply, change)
	srv.reactionChannels = fake
	assert.Empty(t, fake.sent())

	// Unreadable session channels and incomplete channel entries send nothing.
	require.NoError(t, os.WriteFile(store.SessionChannelsPath("bot", sessionID), []byte("{"), 0o600))
	srv.mirrorReaction("bot", sessionID, reply, change)
	assert.Empty(t, fake.sent())
	require.NoError(t, store.WriteSessionChannels(&store.SessionChannelsConfig{AgentID: "bot", SessionID: sessionID, Channels: []store.SessionChannel{
		{Type: "slack", ID: "C1"},
		{Type: "slack", ConfiguredID: "team"},
		{Type: "slack", ConfiguredID: "team", ID: "C2"},
	}}))
	srv.mirrorReaction("bot", sessionID, reply, change)
	assert.Equal(t, []string{"bot/slack/team/C2/ts-reply/👍/add"}, fake.sent())
}

func TestMirrorReactionSendErrorIsLoggedAndCarriesAuthor(t *testing.T) {
	srv, fake, sessionID := reactionServer(t, config.ChannelConfig{})
	fake.err = errors.New("channel offline")
	user, ok := agent.LatestSessionMessage("bot", sessionID, domain.MessageRoleUser)
	require.True(t, ok)
	user.ChannelMessageID = "ts-user"
	user.Sender = domain.NewMessageSender("U1", "Alice", true)

	assert.NotPanics(t, func() {
		srv.mirrorReaction("bot", sessionID, user, domain.ReactionChange{MessageReaction: domain.MessageReaction{Emoji: "👀", By: domain.ReactorAgent}})
	})
	require.Equal(t, []string{"bot/slack/team/C1/ts-user/👀/add"}, fake.sent())
	assert.Equal(t, "U1", fake.targets[0].Author)
	assert.False(t, fake.targets[0].FromAgent)
}

func TestRunReactionEventRunsTheTurnInTheBackground(t *testing.T) {
	srv, _, sessionID := reactionServer(t, config.ChannelConfig{})
	runner, ok := srv.agents.Get("bot")
	require.True(t, ok)
	before := latestAssistant(t, sessionID).ID

	runReactionEvent(runner, agent.WithSessionID(context.Background(), sessionID), "[Reaction] Alice reacted 👍")

	// The turn answers in the session; the test agent has no provider, so the
	// answer is the no-provider notice.
	require.Eventually(t, func() bool {
		msg, ok := agent.LatestSessionMessage("bot", sessionID, domain.MessageRoleAssistant)
		return ok && msg.ID != before
	}, 10*time.Second, 10*time.Millisecond)
	runner.Wait()
	assert.Contains(t, latestAssistant(t, sessionID).Content, "no LLM provider")
}

func TestRecordReplyChannelIDLogsAFailedWrite(t *testing.T) {
	_ = newWorkflowServer(t)
	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C8")
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleAssistant, "reply"))
	prev := setMessageChannelID
	t.Cleanup(func() { setMessageChannelID = prev })
	var calls []string
	setMessageChannelID = func(agentID, sessionID, _, channelMessageID string) error {
		calls = append(calls, agentID+"/"+sessionID+"/"+channelMessageID)
		return errors.New("disk full")
	}

	assert.NotPanics(t, func() { recordReplyChannelID("bot", sess.ID, "ts-1", time.Time{}) })
	assert.Equal(t, []string{"bot/" + sess.ID + "/ts-1"}, calls)
	assert.Empty(t, latestAssistant(t, sess.ID).ChannelMessageID)
}

func TestIncomingReactionTargetSkipsUnreadableSessions(t *testing.T) {
	_ = newWorkflowServer(t)
	// A directory where the session file should be exists but cannot be read.
	require.NoError(t, os.MkdirAll(store.SessionPath("bot", "slack:C7"), 0o700))

	_, _, ok := incomingReactionTarget("bot", config.ChannelConfig{}, channels.IncomingReaction{Type: "slack", Channel: "C7", TargetMessageID: "ts-1"})
	assert.False(t, ok)
}

func TestIncomingReactionTargetWithUnlistableSessions(t *testing.T) {
	_ = newWorkflowServer(t)
	on := true
	prev := listSessions
	t.Cleanup(func() { listSessions = prev })
	var listed []string
	listSessions = func(_ *agent.SessionManager, agentID string) ([]*domain.Session, error) {
		listed = append(listed, agentID)
		return nil, errors.New("sessions unreadable")
	}

	_, _, ok := incomingReactionTarget("bot", config.ChannelConfig{SeparateTopLevelSessions: &on}, channels.IncomingReaction{Type: "slack", Channel: "C1", TargetMessageID: "ts-1"})
	assert.False(t, ok)
	assert.Equal(t, []string{"bot"}, listed, "thread sessions are searched only after the named sessions miss")
}

func TestIncomingReactionThatCannotBeStoredRunsNoTurn(t *testing.T) {
	srv, fake, sessionID := reactionServer(t, config.ChannelConfig{})
	events := captureReactionEvents(t)

	// A reaction with no emoji is rejected by the store.
	srv.handleIncomingReaction(context.Background(), "bot", "slack", "team", channels.IncomingReaction{
		Type: "slack", From: "U1", SenderName: "Alice", Channel: "C1", TargetMessageID: "ts-reply", Emoji: " ", Prompt: true,
	})
	assert.Empty(t, latestAssistant(t, sessionID).Reactions)
	assert.Empty(t, *events)
	assert.Empty(t, fake.sent())
	_, incoming := incomingReactions.Load(reactionKey("bot", sessionID, latestAssistant(t, sessionID).ID, domain.ReactionChange{
		MessageReaction: domain.MessageReaction{Emoji: " ", By: domain.ReactorUser, Name: "Alice"},
	}))
	assert.False(t, incoming, "the pending incoming marker is cleared on failure")
}
