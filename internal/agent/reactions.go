package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// Replies and reactions (#2639).
//
// A reply stores the quoted message on the new message's ReplyTo. A reaction
// is appended to the session file as a record with no Role whose ID is the
// message reacted to, like the response markers MarkMessageResponded writes,
// and FoldMessages folds those records into the messages when the session is
// read. A message's channel ID is recorded the same way, since a reply's
// channel ID is only known once the channel has sent it.

type replyToKey struct{}
type messageEventKey struct{}
type channelMessageKey struct{}
type promptMessageKey struct{}

// WithPromptMessageID records the session message the running turn answers,
// which an agent's reaction targets by default.
func WithPromptMessageID(ctx context.Context, messageID string) context.Context {
	if messageID == "" {
		return ctx
	}
	return context.WithValue(ctx, promptMessageKey{}, messageID)
}

// PromptMessageIDFromContext returns the message WithPromptMessageID recorded.
func PromptMessageIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(promptMessageKey{}).(string)
	return v, ok && v != ""
}

// channelMessageRef is the incoming channel message a turn answers: its own
// channel message ID and the channel message ID it natively replies to.
type channelMessageRef struct {
	id      string
	replyTo string
}

// WithReplyTo records the session message the turn's prompt replies to.
func WithReplyTo(ctx context.Context, messageID string) context.Context {
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return ctx
	}
	return context.WithValue(ctx, replyToKey{}, messageID)
}

// ReplyToFromContext returns the message ID WithReplyTo recorded.
func ReplyToFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(replyToKey{}).(string)
	return v, ok && v != ""
}

// WithMessageEvent marks the turn's prompt as produced by event (such as
// domain.EventReaction) rather than typed by the user.
func WithMessageEvent(ctx context.Context, event string) context.Context {
	if event == "" {
		return ctx
	}
	return context.WithValue(ctx, messageEventKey{}, event)
}

// MessageEventFromContext returns the event WithMessageEvent recorded.
func MessageEventFromContext(ctx context.Context) string {
	v, _ := ctx.Value(messageEventKey{}).(string)
	return v
}

// WithChannelMessage records the incoming channel message a turn answers:
// its channel message ID and, when it is a native reply, the channel message
// ID it replies to. The prompt is stored with that channel ID, and its
// ReplyTo is the session message with the replied-to channel ID.
func WithChannelMessage(ctx context.Context, channelMessageID, replyToChannelMessageID string) context.Context {
	if channelMessageID == "" && replyToChannelMessageID == "" {
		return ctx
	}
	return context.WithValue(ctx, channelMessageKey{}, channelMessageRef{id: channelMessageID, replyTo: replyToChannelMessageID})
}

func channelMessageFromContext(ctx context.Context) channelMessageRef {
	v, _ := ctx.Value(channelMessageKey{}).(channelMessageRef)
	return v
}

// FoldMessages folds the marker records in a session file's lines into the
// messages they mark (response IDs, reactions, and channel message IDs) and
// returns the messages without the markers, in order.
func FoldMessages(lines []domain.Message) []domain.Message {
	out := make([]domain.Message, 0, len(lines))
	index := make(map[string]int, len(lines))
	for _, line := range lines {
		if line.Role != "" {
			if line.ID != "" {
				index[line.ID] = len(out)
			}
			out = append(out, line)
			continue
		}
		i, ok := index[line.ID]
		if !ok || line.ID == "" {
			continue
		}
		msg := &out[i]
		if line.ResponseID != "" {
			msg.ResponseID = line.ResponseID
		}
		if line.ChannelMessageID != "" {
			msg.ChannelMessageID = line.ChannelMessageID
		}
		if line.Reaction != nil {
			msg.Reactions = domain.ApplyReaction(msg.Reactions, *line.Reaction)
		}
	}
	return out
}

// readSessionMessages reads a session's folded messages.
func readSessionMessages(agentID, sessionID string) ([]domain.Message, error) {
	path := store.FindSessionPath(agentID, sessionID)
	if path == "" {
		return nil, fmt.Errorf("session %q not found", sessionID)
	}
	lines, err := store.ReadJSONL[domain.Message](path)
	if err != nil {
		return nil, err
	}
	return FoldMessages(lines), nil
}

// FindSessionMessage returns the session's message with ID messageID, with
// its markers folded in.
func FindSessionMessage(agentID, sessionID, messageID string) (domain.Message, error) {
	msgs, err := readSessionMessages(agentID, sessionID)
	if err != nil {
		return domain.Message{}, err
	}
	for _, m := range msgs {
		if m.ID == messageID {
			return m, nil
		}
	}
	return domain.Message{}, fmt.Errorf("message %q not found in session %q", messageID, sessionID)
}

// FindSessionMessageByChannelID returns the session's message whose channel
// message ID is channelMessageID.
func FindSessionMessageByChannelID(agentID, sessionID, channelMessageID string) (domain.Message, bool) {
	if channelMessageID == "" {
		return domain.Message{}, false
	}
	msgs, err := readSessionMessages(agentID, sessionID)
	if err != nil {
		return domain.Message{}, false
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].ChannelMessageID == channelMessageID {
			return msgs[i], true
		}
	}
	return domain.Message{}, false
}

// LatestSessionMessage returns the session's latest message with role, for
// recording the channel ID of a reply just delivered.
func LatestSessionMessage(agentID, sessionID string, role domain.MessageRole) (domain.Message, bool) {
	msgs, err := readSessionMessages(agentID, sessionID)
	if err != nil {
		return domain.Message{}, false
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == role {
			return msgs[i], true
		}
	}
	return domain.Message{}, false
}

// SetMessageChannelID records the channel message ID of a session message.
func SetMessageChannelID(agentID, sessionID, messageID, channelMessageID string) error {
	if messageID == "" || channelMessageID == "" {
		return nil
	}
	return appendSessionRecord(agentID, sessionID, domain.Message{ID: messageID, ChannelMessageID: channelMessageID})
}

// ReactionObserver is told about every reaction added to or removed from a
// session message, so a channel can mirror it natively.
type ReactionObserver func(agentID, sessionID string, target domain.Message, change domain.ReactionChange)

var reactionObserver ReactionObserver

// SetReactionObserver registers the observer of reactions.
func SetReactionObserver(obs ReactionObserver) {
	reactionObserver = obs
}

// maxEmojiLength bounds a reaction's emoji, which may be a multi-rune
// sequence such as a flag or a skin-tone variant.
const maxEmojiLength = 16

// ReactToMessage adds or removes a reaction on a session message, notifies
// session watchers, and tells the reaction observer so channels can mirror
// it. It returns the message reacted to, with its reactions as they now are.
func ReactToMessage(agentID, sessionID, messageID string, change domain.ReactionChange) (domain.Message, error) {
	change.Emoji = strings.TrimSpace(change.Emoji)
	if change.Emoji == "" {
		return domain.Message{}, fmt.Errorf("emoji is required")
	}
	if utf8.RuneCountInString(change.Emoji) > maxEmojiLength {
		return domain.Message{}, fmt.Errorf("emoji %q is too long", change.Emoji)
	}
	if change.By != domain.ReactorUser && change.By != domain.ReactorAgent {
		return domain.Message{}, fmt.Errorf("reaction must be by %q or %q", domain.ReactorUser, domain.ReactorAgent)
	}
	target, err := FindSessionMessage(agentID, sessionID, messageID)
	if err != nil {
		return domain.Message{}, err
	}
	if target.Role != domain.MessageRoleUser && target.Role != domain.MessageRoleAssistant {
		return domain.Message{}, fmt.Errorf("message %q cannot be reacted to", messageID)
	}
	if change.Timestamp.IsZero() {
		change.Timestamp = time.Now()
	}
	next := domain.ApplyReaction(append([]domain.MessageReaction(nil), target.Reactions...), change)
	if len(next) == len(target.Reactions) {
		// Already there, or already gone.
		return target, nil
	}
	if err := appendSessionRecord(agentID, sessionID, domain.Message{ID: messageID, Reaction: &change}); err != nil {
		return domain.Message{}, err
	}
	target.Reactions = next
	notifySessionMessage(agentID, sessionID, "")
	if reactionObserver != nil {
		reactionObserver(agentID, sessionID, target, change)
	}
	return target, nil
}

// ReactionEventPrompt is the prompt that delivers a user's reaction to the
// agent: who reacted, with which emoji, to which message.
func ReactionEventPrompt(target domain.Message, change domain.ReactionChange) string {
	who := change.Name
	if who == "" {
		who = "The user"
	}
	quote := domain.NewMessageReply(target).Content
	whose := "your message"
	if target.Role == domain.MessageRoleUser {
		whose = "a user message"
	}
	return fmt.Sprintf("[Reaction] %s reacted %s to %s (id %s): %q\n"+
		"Treat the reaction as the user's answer to that message: for example, 👍 can approve a proposal and ❌ reject it. "+
		"If no action or reply is needed, answer with exactly NO_REPLY.",
		who, change.Emoji, whose, target.ID, quote)
}

// replyContext describes the message msg replies to, for the agent's input,
// or returns "" when msg is not a reply.
func replyContext(reply *domain.MessageReply) string {
	if reply == nil || reply.ID == "" {
		return ""
	}
	sender := reply.Sender
	if sender == "" {
		sender = string(reply.Role)
	}
	return fmt.Sprintf("[In reply to message %s from %s: %q]", reply.ID, sender, reply.Content)
}

// withReplyContext prefixes content with the reply context of reply.
func withReplyContext(reply *domain.MessageReply, content string) string {
	rc := replyContext(reply)
	if rc == "" {
		return content
	}
	if content == "" {
		return rc
	}
	return rc + "\n" + content
}

// resolveReplyTo returns the reply quote for a prompt in sessionID: the
// message named by WithReplyTo, else the session message whose channel ID
// the incoming channel message natively replies to.
func resolveReplyTo(ctx context.Context, agentID, sessionID string) *domain.MessageReply {
	if id, ok := ReplyToFromContext(ctx); ok {
		if msg, err := FindSessionMessage(agentID, sessionID, id); err == nil {
			return domain.NewMessageReply(msg)
		}
		return nil
	}
	if ref := channelMessageFromContext(ctx); ref.replyTo != "" {
		if msg, ok := FindSessionMessageByChannelID(agentID, sessionID, ref.replyTo); ok {
			return domain.NewMessageReply(msg)
		}
	}
	return nil
}

// reactionsNote lists a message's reactions for the agent's history, or
// returns "" when it has none.
func reactionsNote(reactions []domain.MessageReaction) string {
	if len(reactions) == 0 {
		return ""
	}
	parts := make([]string, 0, len(reactions))
	for _, r := range reactions {
		who := r.Name
		if who == "" {
			who = r.By
		}
		parts = append(parts, r.Emoji+" by "+who)
	}
	return " [reactions: " + strings.Join(parts, ", ") + "]"
}
