package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
)

// Reactions (#2639): users react through message_react, and agents through
// session_react, which acknowledges the message the agent is answering.

type messageReactArgs struct {
	Agent     string `json:"agent"`
	SessionID string `json:"session_id"`
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
	Remove    bool   `json:"remove,omitempty" jsonschema:"Remove this reaction instead of adding it"`
}

type sessionReactArgs struct {
	MessageID string `json:"message_id,omitempty" jsonschema:"The message to react to. Leave out to react to the message you are answering"`
	Emoji     string `json:"emoji,omitempty" jsonschema:"The emoji to react with. Leave out to use the configured acknowledgement emoji"`
	Remove    bool   `json:"remove,omitempty" jsonschema:"Remove your reaction instead of adding it"`
}

// messageReactionDTO is a reacted message as the tools return it.
type messageReactionDTO struct {
	MessageID string                   `json:"message_id"`
	Reactions []domain.MessageReaction `json:"reactions"`
	// Delivered reports that the reaction was sent to the agent as an event.
	Delivered bool `json:"delivered,omitempty"`
}

// chatConfig returns the chat settings of the current configuration.
var chatConfig = func() config.ChatConfig {
	cfg, err := config.Load("")
	if err != nil || cfg == nil {
		return config.ChatConfig{}
	}
	return cfg.Chat
}

// deliverReactionEvent runs a turn that tells the agent about a user's
// reaction. It runs in the background, like a channel message, so the
// reaction returns at once; its reply streams to the chat as usual.
var deliverReactionEvent = func(agentID, sessionID string, target domain.Message, change domain.ReactionChange) bool {
	d := GetDeps()
	if d.Agents == nil {
		return false
	}
	runner, ok := d.Agents.Get(agentID)
	if !ok {
		return false
	}
	ctx := agent.WithSessionID(context.Background(), sessionID)
	ctx = agent.WithMessageEvent(ctx, domain.EventReaction)
	ctx = agent.WithReplyTo(ctx, target.ID)
	go runner.PromptWithOverrides(ctx, agent.ReactionEventPrompt(target, change), agent.RunOverrides{})
	return true
}

func registerReactionTools(s *sdkmcp.Server) {
	addTool(s, &sdkmcp.Tool{
		Name: "message_react",
		Description: "Add or remove the user's emoji reaction on a chat message. " +
			"A reaction added to one of the agent's messages is delivered to the agent as an event naming the message and the emoji, " +
			"so it can act on it, for example treating 👍 as approval and ❌ as rejection",
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest, args messageReactArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		slog.Info("mcp: tool call", "component", "chat", "tool", "message_react", "agent", args.Agent, "session", args.SessionID, "message", args.MessageID)
		if strings.TrimSpace(args.SessionID) == "" {
			return nil, struct{}{}, fmt.Errorf("session_id is required")
		}
		if strings.TrimSpace(args.MessageID) == "" {
			return nil, struct{}{}, fmt.Errorf("message_id is required")
		}
		agentID, _, err := resolveAgentIdentity(args.Agent)
		if err != nil {
			return nil, struct{}{}, err
		}
		change := domain.ReactionChange{
			MessageReaction: domain.MessageReaction{Emoji: args.Emoji, By: domain.ReactorUser},
			Remove:          args.Remove,
		}
		before, err := agent.FindSessionMessage(agentID, args.SessionID, args.MessageID)
		if err != nil {
			return nil, struct{}{}, err
		}
		target, err := agent.ReactToMessage(agentID, args.SessionID, args.MessageID, change)
		if err != nil {
			return nil, struct{}{}, err
		}
		out := messageReactionDTO{MessageID: target.ID, Reactions: nonNilReactions(target.Reactions)}
		added := !args.Remove && len(target.Reactions) > len(before.Reactions)
		if added && target.Role == domain.MessageRoleAssistant {
			out.Delivered = deliverReactionEvent(agentID, args.SessionID, target, change)
		}
		return jsonResult(out)
	})

	addTool(s, &sdkmcp.Tool{
		Name: "session_react",
		Description: "React to a message in the current chat with an emoji, shown under the message and as a native reaction on channels that support them. " +
			"Use it to acknowledge an instruction (for example 👍 for \"got it\") instead of, or as well as, replying in text. " +
			"Leave out message_id to react to the message you are answering, and emoji to use the configured acknowledgement emoji",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args sessionReactArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		slog.Info("mcp: tool call", "component", "chat", "tool", "session_react", "message", args.MessageID, "emoji", args.Emoji)
		chat := chatConfig()
		if !chat.AckReactionsEnabled() {
			return nil, struct{}{}, fmt.Errorf("acknowledgement reactions are turned off (chat.ack_reactions); reply in text instead")
		}
		sessionID, ok := agent.SessionIDFromContext(ctx)
		if !ok {
			return nil, struct{}{}, fmt.Errorf("no active chat session; cannot react")
		}
		agentID, ok := agent.SessionAgentIDFromContext(ctx)
		if !ok {
			return nil, struct{}{}, fmt.Errorf("no active session agent; cannot react")
		}
		messageID := strings.TrimSpace(args.MessageID)
		if messageID == "" {
			messageID, _ = agent.PromptMessageIDFromContext(ctx)
		}
		if messageID == "" {
			return nil, struct{}{}, fmt.Errorf("message_id is required")
		}
		emoji := strings.TrimSpace(args.Emoji)
		if emoji == "" {
			emoji = chat.AckEmojiOrDefault()
		}
		target, err := agent.ReactToMessage(agentID, sessionID, messageID, domain.ReactionChange{
			MessageReaction: domain.MessageReaction{Emoji: emoji, By: domain.ReactorAgent},
			Remove:          args.Remove,
		})
		if err != nil {
			return nil, struct{}{}, err
		}
		return jsonResult(messageReactionDTO{MessageID: target.ID, Reactions: nonNilReactions(target.Reactions)})
	})
}

func nonNilReactions(r []domain.MessageReaction) []domain.MessageReaction {
	if r == nil {
		return []domain.MessageReaction{}
	}
	return r
}
