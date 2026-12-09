// Package sessiontarget manages persisted session delivery targets.
package sessiontarget

import (
	"log/slog"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// sender is the part of *channels.Manager that session delivery uses.
type sender interface {
	SendThreadOnConfiguredChannel(agentName, channelType, configuredID, channelID, threadTS, text string) error
	SendOnConfiguredChannel(agentName, channelType, configuredID, channelID, text string) error
	SendReplyOnConfiguredChannel(agentName, channelType, configuredID, channelID string, target channels.ReplyTarget, text string) error
	RouteDelivery(channelType, channelID, text string) error
	SendMediaOnConfiguredChannel(agentName, channelType, configuredID, channelID, caption, filePath string) error
	RouteMediaDelivery(channelType, channelID, caption, filePath string) error
}

// Register wires the session's text and media delivery to the configured
// target described by the sidecar entry.
func Register(agentID, agentName, sessionID string, target store.SessionChannel, mgr *channels.Manager) {
	if mgr == nil {
		return
	}
	register(agentID, agentName, sessionID, target, mgr)
}

func register(agentID, agentName, sessionID string, target store.SessionChannel, mgr sender) {
	if sessionID == "" || target.Type == "" || target.ID == "" {
		return
	}

	agent.RegisterSessionDelivery(agentID, sessionID, target.Type, target.ID, textDelivery(agentName, sessionID, target, mgr))

	agent.RegisterSessionMediaDelivery(agentID, sessionID, target.Type, target.ID, func(caption, path string) {
		deliverPath := path
		if staged, err := channels.StageOutgoingMedia(target.Type, path); err == nil {
			deliverPath = staged
		} else {
			slog.Warn("session target: failed to stage outgoing media", "agent", agentName, "session", sessionID, "type", target.Type, "path", path, "err", err)
		}

		var err error
		if target.ConfiguredID != "" {
			err = mgr.SendMediaOnConfiguredChannel(agentName, target.Type, target.ConfiguredID, target.ID, caption, deliverPath)
		} else {
			err = mgr.RouteMediaDelivery(target.Type, target.ID, caption, deliverPath)
		}
		if err != nil {
			slog.Warn("session target: failed to deliver media", "agent", agentName, "session", sessionID, "type", target.Type, "configured_id", target.ConfiguredID, "target", target.ID, "err", err)
		}
	})
}

// textDelivery sends a session's text to target, as a native reply when it
// answers a message with a channel message ID.
func textDelivery(agentName, sessionID string, target store.SessionChannel, mgr sender) agent.SessionDelivery {
	return func(text string, replyTo *domain.Message) {
		var err error
		if target.Type == "slack" && target.ThreadTS != "" && target.ConfiguredID != "" {
			err = mgr.SendThreadOnConfiguredChannel(agentName, target.Type, target.ConfiguredID, target.ID, target.ThreadTS, text)
		} else if target.ConfiguredID != "" && replyTo != nil && replyTo.ChannelMessageID != "" {
			err = mgr.SendReplyOnConfiguredChannel(agentName, target.Type, target.ConfiguredID, target.ID, replyTarget(*replyTo), text)
		} else if target.ConfiguredID != "" {
			err = mgr.SendOnConfiguredChannel(agentName, target.Type, target.ConfiguredID, target.ID, text)
		} else {
			err = mgr.RouteDelivery(target.Type, target.ID, text)
		}
		if err != nil {
			slog.Warn("session target: failed to deliver text", "agent", agentName, "session", sessionID, "type", target.Type, "configured_id", target.ConfiguredID, "target", target.ID, "err", err)
		}
	}
}

// replyTarget names msg's channel copy for a native reply.
func replyTarget(msg domain.Message) channels.ReplyTarget {
	rt := channels.ReplyTarget{
		MessageID: msg.ChannelMessageID,
		FromAgent: msg.Role == domain.MessageRoleAssistant,
		Text:      msg.Content,
	}
	if msg.Sender != nil {
		rt.Author = msg.Sender.ID
	}
	return rt
}

// Set persists a single target in the session sidecar and registers it with
// the live channel manager when available.
func Set(agentID, agentName, sessionID string, target store.SessionChannel, mgr *channels.Manager) error {
	if err := store.SetSessionChannelTarget(agentID, sessionID, target); err != nil {
		return err
	}
	Register(agentID, agentName, sessionID, target, mgr)
	return nil
}
