package server

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// Native channel replies and reactions (#2639). Incoming native replies
// carry the replied-to message's channel ID, which the agent package
// resolves to the stored message. Each delivered reply's channel ID is
// recorded on its session message, so reactions on either side can name
// the same message: an incoming native reaction is stored on the session
// message, and a reaction added in Aviary is sent to the channel.

// reactionChannelSender is the part of *channels.Manager that reply and
// reaction mapping uses.
type reactionChannelSender interface {
	LastSentMessageID(agentName, channelType, configuredID, channelID string) string
	SendReactionOnConfiguredChannel(agentName, channelType, configuredID, channelID string, target channels.ReactionTarget, emoji string, remove bool) error
}

// runReactionEvent runs the turn that delivers a reaction to the agent. It
// runs in the background, as a channel message does. Replaced in tests.
var runReactionEvent = func(runner *agent.AgentRunner, ctx context.Context, prompt string) {
	go runner.PromptWithOverrides(ctx, prompt, agent.RunOverrides{})
}

// incomingReactions holds the reactions being stored because a channel
// reported them, so the reaction observer does not send them back to the
// channel they came from.
var incomingReactions sync.Map

func reactionKey(agentID, sessionID, messageID string, change domain.ReactionChange) string {
	remove := "add"
	if change.Remove {
		remove = "remove"
	}
	return strings.Join([]string{agentID, sessionID, messageID, change.Emoji, change.By, change.Name, remove}, "\x00")
}

// recordReplyChannelID records the channel ID of the reply a turn that began
// at started delivered, on the session's latest assistant message.
func recordReplyChannelID(agentID, sessionID, channelMessageID string, started time.Time) {
	if sessionID == "" || channelMessageID == "" {
		return
	}
	msg, ok := agent.LatestSessionMessage(agentID, sessionID, domain.MessageRoleAssistant)
	if !ok || msg.ChannelMessageID != "" || msg.Timestamp.Before(started) {
		return
	}
	if err := agent.SetMessageChannelID(agentID, sessionID, msg.ID, channelMessageID); err != nil {
		slog.Debug("server: failed to record reply channel id", "session", sessionID, "err", err)
	}
}

// replyChannelID returns the channel ID of the reply just delivered on the
// channel, or "".
func (s *Server) replyChannelID(agentName, channelType, configuredID, channelID string) string {
	if s.reactionChannels == nil {
		return ""
	}
	return s.reactionChannels.LastSentMessageID(agentName, channelType, configuredID, channelID)
}

// incomingReactionSessionID returns the existing session a channel
// reaction belongs to, or "" when there is none. A reaction never creates a
// session.
func incomingReactionSessionID(agentID string, cc config.ChannelConfig, r channels.IncomingReaction) string {
	base := r.Type + ":" + r.Channel
	names := []string{base}
	if r.Type == "slack" && config.BoolOr(cc.SeparateTopLevelSessions, false) {
		// A reaction on a thread's root names the thread's own session.
		names = append([]string{base + ":" + r.TargetMessageID}, names...)
	}
	for _, name := range names {
		if store.FindSessionPath(agentID, name) == "" {
			continue
		}
		if sess, err := agent.NewSessionManager().GetOrCreateNamed(agentID, name); err == nil && sess != nil {
			return sess.ID
		}
	}
	return ""
}

// handleIncomingReaction stores a native reaction on the session message it
// targets and, when it was added to one of the agent's messages and the
// channel delivers reactions (react_to_emoji), runs a turn telling the agent
// about it.
func (s *Server) handleIncomingReaction(ctx context.Context, agentName, channelType, configuredID string, r channels.IncomingReaction) {
	agentID := agentName
	cc, _ := s.findChannelConfig(agentName, channelType, configuredID)
	sessionID := incomingReactionSessionID(agentID, cc, r)
	if sessionID == "" {
		return
	}
	target, ok := agent.FindSessionMessageByChannelID(agentID, sessionID, r.TargetMessageID)
	if !ok {
		return
	}
	change := domain.ReactionChange{
		MessageReaction: domain.MessageReaction{
			Emoji:     r.Emoji,
			By:        domain.ReactorUser,
			Name:      firstNonEmpty(r.SenderName, r.From),
			Timestamp: r.ReceivedAt,
		},
		Remove: r.Remove,
	}
	key := reactionKey(agentID, sessionID, target.ID, change)
	incomingReactions.Store(key, struct{}{})
	updated, err := agent.ReactToMessage(agentID, sessionID, target.ID, change)
	incomingReactions.Delete(key)
	if err != nil {
		slog.Debug("server: failed to store channel reaction", "type", channelType, "session", sessionID, "err", err)
		return
	}
	added := !r.Remove && len(updated.Reactions) > len(target.Reactions)
	if !added || target.Role != domain.MessageRoleAssistant || !r.Prompt || !config.BoolOr(cc.ReactToEmoji, true) {
		return
	}
	if s.agents == nil {
		return
	}
	runner, ok := s.agents.Get(agentName)
	if !ok {
		return
	}
	evCtx := agent.WithChannelSession(ctx, channelType, configuredID, r.Channel)
	evCtx = agent.WithSessionSender(evCtx, domain.NewMessageSender(r.From, r.SenderName, true))
	evCtx = agent.WithSessionID(evCtx, sessionID)
	evCtx = agent.WithMessageEvent(evCtx, domain.EventReaction)
	evCtx = agent.WithReplyTo(evCtx, target.ID)
	runReactionEvent(runner, evCtx, agent.ReactionEventPrompt(target, change))
}

// isLocalReaction reports whether a reaction was placed in Aviary, by the
// agent or a web or CLI user, rather than reported by a channel, whose
// reactions carry the reacting user's name.
func isLocalReaction(r domain.MessageReaction) bool {
	return r.By == domain.ReactorAgent || (r.By == domain.ReactorUser && r.Name == "")
}

// mirrorReaction sends a reaction placed in Aviary to the channels of the
// session, as a native reaction on the message's channel copy. Reactions a
// channel reported are not sent back.
func (s *Server) mirrorReaction(agentID, sessionID string, target domain.Message, change domain.ReactionChange) {
	if s.reactionChannels == nil || target.ChannelMessageID == "" || !isLocalReaction(change.MessageReaction) {
		return
	}
	if _, incoming := incomingReactions.Load(reactionKey(agentID, sessionID, target.ID, change)); incoming {
		return
	}
	if change.Remove {
		// The channel shows one reaction per emoji from the agent's account;
		// it stays while another local reactor still has that emoji.
		for _, r := range target.Reactions {
			if r.Emoji == change.Emoji && isLocalReaction(r) {
				return
			}
		}
	}
	chCfg, err := store.ReadSessionChannels(agentID, sessionID)
	if err != nil {
		return
	}
	rt := channels.ReactionTarget{MessageID: target.ChannelMessageID, FromAgent: target.Role == domain.MessageRoleAssistant}
	if target.Sender != nil {
		rt.Author = target.Sender.ID
	}
	for _, ch := range chCfg.Channels {
		if ch.ConfiguredID == "" || ch.ID == "" {
			continue
		}
		if err := s.reactionChannels.SendReactionOnConfiguredChannel(agentID, ch.Type, ch.ConfiguredID, ch.ID, rt, change.Emoji, change.Remove); err != nil {
			slog.Debug("server: failed to send channel reaction", "type", ch.Type, "session", sessionID, "err", err)
		}
	}
}
