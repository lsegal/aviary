// Package channels implements messaging channel integrations.
package channels

import (
	"context"
	"time"
)

// IncomingMessage represents a message received on a channel.
type IncomingMessage struct {
	Type          string // channel type: "discord", "slack", "signal", etc.
	From          string // sender ID
	SenderName    string // optional human-readable sender name
	Channel       string // channel ID or name
	ThreadTS      string // optional platform thread timestamp/root ID
	IsThreadReply bool   // true when the message is a reply inside a platform thread
	Text          string
	Attachments   []Attachment // files attached to the message, in the order sent
	ReceivedAt    time.Time
	RestrictTools []string // per-entry tool allow-list override; nil means use agent defaults, empty means no tools
	DisabledTools []string // per-channel tool deny-list override; applied after the allow-list
	Model         string   // per-entry model override; "" means use agent default
	Fallbacks     []string // per-entry fallbacks override; nil means use agent defaults
	// QuoteAuthor and QuoteText are optional fields populated by channel
	// implementations when the incoming message quotes another message.
	QuoteAuthor string
	QuoteText   string
	// MessageID is the message's own platform ID (a Signal timestamp, a
	// Slack ts, a Discord message ID), and ReplyToMessageID the platform ID
	// of the message it natively replies to, if any (#2639).
	MessageID        string
	ReplyToMessageID string
}

// Channel is the interface implemented by all messaging channel backends.
type Channel interface {
	// Start connects to the channel and begins listening. Blocks until Stop.
	Start(ctx context.Context) error
	// Stop disconnects from the channel.
	Stop()
	// Send posts a text message to the given channel/conversation.
	Send(channel, text string) error
	// OnMessage registers a callback for incoming messages.
	OnMessage(fn func(IncomingMessage))
}

// DaemonInfo describes a daemon process associated with a channel.
// For managed daemons (aviary-launched), PID and Started are populated.
// For external daemons, only Addr is set (PID=0).
type DaemonInfo struct {
	PID      int       `json:"pid"`
	Addr     string    `json:"addr"`
	Started  time.Time `json:"started"`
	External bool      `json:"external"`        // true = aviary did not launch this process
	Error    string    `json:"error,omitempty"` // last launch or exit failure of a managed daemon
}

// DaemonProvider is an optional interface implemented by channels that manage
// a subprocess daemon. Returns nil when the daemon is not currently running.
type DaemonProvider interface {
	DaemonInfo() *DaemonInfo
}

// LogSinkSetter is an optional interface for channels that capture subprocess
// stdout/stderr. The manager calls SetLogSink before starting the channel.
type LogSinkSetter interface {
	SetLogSink(s *LogSink)
}

// TypingSender is an optional interface implemented by channels that support
// typing indicators. SendTyping signals that the agent is composing a reply;
// pass stop=true to cancel the indicator. ShowTyping reports whether the typing
// indicator is enabled per the channel's configuration.
type TypingSender interface {
	ShowTyping() bool
	SendTyping(channel string, stop bool) error
}

// AssistantStatusSender is an optional interface implemented by channels that
// show a native "working" indicator on a thread while an agent run is active.
type AssistantStatusSender interface {
	ShowAssistantStatus() bool
	// SetAssistantProcessing marks the thread's agent session as processing
	// (processing=true) or moves it back to active (processing=false).
	// initiatorUserID is the user who started the run, if known.
	SetAssistantProcessing(channel, threadTS, initiatorUserID string, processing bool) error
}

// RunStopRegistrar is an optional interface implemented by channels that let
// users stop an in-flight agent run from the platform itself, such as Slack's
// native Stop control. The server registers a stop function for each run in a
// thread, and the channel calls it when a user stops that thread.
type RunStopRegistrar interface {
	// RegisterRunStop registers stop for the run in channel/threadTS and
	// returns a function that removes the registration.
	RegisterRunStop(channel, threadTS string, stop func()) (unregister func())
}

// MediaSender is an optional interface implemented by channels that support
// sending media attachments (images, files, etc.).
// filePath is the local filesystem path to the file to send.
// caption is an optional text message accompanying the file.
type MediaSender interface {
	SendMedia(channel, caption, filePath string) error
}

// GroupChatLogger is an optional interface for channels that deliver all
// incoming group messages to a callback before allowFrom filtering. The
// registered callback is invoked for every group message regardless of
// permission rules; the manager uses this to write full group transcripts
// directly into the agent session.
type GroupChatLogger interface {
	OnGroupChatMessage(fn func(IncomingMessage))
}

// MessageSenderWithID posts a message and returns an opaque message ID that
// can later be passed to MessageEditor.EditMessage. Channels that support
// in-place message editing implement this interface alongside Channel.
type MessageSenderWithID interface {
	SendAndGetID(channel, text string) (msgID string, err error)
}

// MessageEditor is an optional interface for channels that support editing
// previously posted messages in place.
type MessageEditor interface {
	EditMessage(channel, msgID, text string) error
}

// ReplyTarget names the message a native reply quotes: its platform ID, its
// author's platform ID, whether the agent sent it, and its text.
type ReplyTarget struct {
	MessageID string
	Author    string
	FromAgent bool
	Text      string
}

// ReplySender is implemented by channels that can send a message as a native
// reply to (or quote of) an earlier message, returning the sent message's ID.
type ReplySender interface {
	SendReplyAndGetID(channel string, target ReplyTarget, text string) (msgID string, err error)
}

// ThreadMessageSender posts a message into an existing platform thread and
// returns an opaque message ID that can later be edited.
type ThreadMessageSender interface {
	SendThreadMessageAndGetID(channel, threadTS, text string) (msgID string, err error)
}
