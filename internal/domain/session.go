package domain

import (
	"strings"
	"time"
)

// SessionType identifies the kind of session.
type SessionType string

// SessionType values.
const (
	SessionTypeMain    SessionType = "main"
	SessionTypeChannel SessionType = "channel"
	SessionTypeTask    SessionType = "task"
	SessionTypeUser    SessionType = "user"
	// SessionTypeHidden is a persisted session kept out of the Chats list,
	// such as the Code Loop prompt chat.
	SessionTypeHidden SessionType = "hidden"
)

// Session represents a conversation with an agent.
type Session struct {
	ID      string      `json:"id,omitempty"`
	AgentID string      `json:"agent_id,omitempty"`
	Name    string      `json:"name,omitempty"`    // human-readable name; "main" for the default session
	TaskID  string      `json:"task_id,omitempty"` // set for task sessions
	Type    SessionType `json:"type,omitempty"`    // main, channel, task, hidden, or user (default)
	// Title is the display name generated from the first prompt or set by a
	// rename; empty until then. Name stays the session's lookup key.
	Title string `json:"title,omitempty"`
	// LastMessageAt is when the last user or assistant message was sent.
	LastMessageAt *time.Time `json:"last_message_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Deletable reports whether the session may be deleted. Main Chat, which
// channels and other features look up by name, and hidden sessions such as
// the Code Loop prompt chat are permanent; they can only be cleared.
func (s *Session) Deletable() bool {
	return s.Type != SessionTypeMain && s.Type != SessionTypeHidden
}

// MessageRole identifies who sent a message.
type MessageRole string

// MessageRole values.
const (
	MessageRoleUser      MessageRole = "user"
	MessageRoleAssistant MessageRole = "assistant"
	MessageRoleSystem    MessageRole = "system"
	MessageRoleTool      MessageRole = "tool"
)

// MessageSender identifies the user who authored a session message.
// Participant=false marks context-only users whose messages should be
// retained in history but not treated as active conversation participants.
type MessageSender struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Participant bool   `json:"participant"`
}

// NewMessageSender constructs a normalized sender payload.
func NewMessageSender(id, name string, participant bool) *MessageSender {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	if id == "" && name == "" {
		return nil
	}
	if name == "" {
		name = id
	}
	return &MessageSender{ID: id, Name: name, Participant: participant}
}

// Message represents a single message in a session.
type Message struct {
	ID         string         `json:"id"`
	Role       MessageRole    `json:"role"`
	Sender     *MessageSender `json:"sender,omitempty"`
	Content    string         `json:"content"`
	MediaURLs  []string       `json:"media_urls,omitempty"`
	Model      string         `json:"model,omitempty"`       // LLM model used; only set on assistant messages
	ResponseID string         `json:"response_id,omitempty"` // ID of the assistant message that responded to this prompt
	// Workflows lists the workflows that handled this channel message in
	// place of the agent's chat reply.
	Workflows []MessageWorkflow `json:"workflows,omitempty"`
	// ReplyTo is the earlier message this one replies to (quotes).
	ReplyTo *MessageReply `json:"reply_to,omitempty"`
	// Reactions are the emoji reactions on this message. They are stored as
	// reaction records (see Reaction) and folded in when the session is read.
	Reactions []MessageReaction `json:"reactions,omitempty"`
	// Reaction marks a reaction record: a record with no Role whose ID is
	// the message reacted to, adding or removing one reaction.
	Reaction *ReactionChange `json:"reaction,omitempty"`
	// Event names what produced a user message other than the user typing
	// it, such as EventReaction for a reaction delivered to the agent.
	Event string `json:"event,omitempty"`
	// ChannelMessageID is the message's ID on its channel (a Slack ts, a
	// Discord message ID, a Signal timestamp), used to map native replies
	// and reactions.
	// JobID is the scheduled job whose run wrote the message, so a run's log
	// is its own slice of a session that every run of its task shares.
	JobID            string    `json:"job_id,omitempty"`
	ChannelMessageID string    `json:"channel_message_id,omitempty"`
	Timestamp        time.Time `json:"timestamp"`
}

// EventReaction marks the user message that delivers a reaction to the agent.
const EventReaction = "reaction"

// Reactor values: who placed a reaction.
const (
	ReactorUser  = "user"
	ReactorAgent = "agent"
)

// MessageReply is the message a reply quotes: its ID, who sent it, and the
// start of its text.
type MessageReply struct {
	ID      string      `json:"id"`
	Role    MessageRole `json:"role,omitempty"`
	Sender  string      `json:"sender,omitempty"`
	Content string      `json:"content,omitempty"`
}

// MessageReaction is one emoji reaction on a message.
type MessageReaction struct {
	Emoji string `json:"emoji"`
	// By is ReactorUser or ReactorAgent.
	By string `json:"by"`
	// Name is the reacting user's name, when known.
	Name      string    `json:"name,omitempty"`
	Timestamp time.Time `json:"timestamp,omitzero"`
}

// ReactionChange adds or removes one reaction.
type ReactionChange struct {
	MessageReaction
	Remove bool `json:"remove,omitempty"`
}

// ReplySnippetLength bounds how much of a quoted message a reply keeps.
const ReplySnippetLength = 500

// NewMessageReply returns the reply quote of msg.
func NewMessageReply(msg Message) *MessageReply {
	content := strings.TrimSpace(msg.Content)
	if r := []rune(content); len(r) > ReplySnippetLength {
		content = string(r[:ReplySnippetLength]) + "…"
	}
	sender := ""
	switch {
	case msg.Sender != nil && msg.Sender.Name != "":
		sender = msg.Sender.Name
	case msg.Role == MessageRoleAssistant:
		sender = "assistant"
	case msg.Role == MessageRoleUser:
		sender = "user"
	}
	return &MessageReply{ID: msg.ID, Role: msg.Role, Sender: sender, Content: content}
}

// ApplyReaction applies change to reactions and returns the result. Adding
// a reaction the same reactor already placed, or removing one that is not
// there, changes nothing.
func ApplyReaction(reactions []MessageReaction, change ReactionChange) []MessageReaction {
	idx := -1
	for i, r := range reactions {
		if r.Emoji == change.Emoji && r.By == change.By && r.Name == change.Name {
			idx = i
			break
		}
	}
	switch {
	case change.Remove && idx >= 0:
		return append(reactions[:idx:idx], reactions[idx+1:]...)
	case !change.Remove && idx < 0:
		return append(reactions, change.MessageReaction)
	}
	return reactions
}

// MessageWorkflow is a workflow that handled a channel message, and its run.
type MessageWorkflow struct {
	TaskID string `json:"task_id"`
	Name   string `json:"name"`
	JobID  string `json:"job_id,omitempty"`
}
