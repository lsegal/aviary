package channels

import (
	"strings"
	"time"
)

// Native reactions (#2639): channels that support them report reactions
// through ReactionReceiver and send them through ReactionSender.

// IncomingReaction is an emoji reaction added to or removed from a message
// on a channel.
type IncomingReaction struct {
	Type       string // channel type: "discord", "slack", "signal"
	From       string // reacting user's ID
	SenderName string // reacting user's display name, when known
	Channel    string // channel or conversation ID
	// TargetMessageID is the platform ID of the message reacted to, and
	// TargetAuthor its author's platform ID, when the platform reports it.
	TargetMessageID string
	TargetAuthor    string
	Emoji           string
	Remove          bool
	// Prompt reports whether the channel delivers the reaction to the agent
	// as an event when it is added to one of the agent's messages.
	Prompt     bool
	ReceivedAt time.Time
}

// ReactionReceiver is implemented by channels that report native reactions.
type ReactionReceiver interface {
	OnReaction(fn func(IncomingReaction))
}

// ReactionTarget names the message a reaction is sent to: its platform ID,
// its author's platform ID, and whether the agent sent it.
type ReactionTarget struct {
	MessageID string
	Author    string
	FromAgent bool
}

// ReactionSender is implemented by channels that can add and remove native
// reactions as the agent's account.
type ReactionSender interface {
	SendReaction(channel string, target ReactionTarget, emoji string, remove bool) error
}

// slackEmojiNames maps Slack's names for common emoji to the emoji, so a
// reaction reads the same in Aviary as on the platform. Names not listed
// pass through as ":name:".
var slackEmojiNames = map[string]string{
	"+1":                    "👍",
	"thumbsup":              "👍",
	"-1":                    "👎",
	"thumbsdown":            "👎",
	"heart":                 "❤️",
	"x":                     "❌",
	"white_check_mark":      "✅",
	"heavy_check_mark":      "✔️",
	"eyes":                  "👀",
	"joy":                   "😂",
	"smile":                 "😄",
	"tada":                  "🎉",
	"fire":                  "🔥",
	"pray":                  "🙏",
	"rocket":                "🚀",
	"thinking_face":         "🤔",
	"ok_hand":               "👌",
	"clap":                  "👏",
	"warning":               "⚠️",
	"question":              "❓",
	"raised_hands":          "🙌",
	"wave":                  "👋",
	"100":                   "💯",
	"cry":                   "😢",
	"open_mouth":            "😮",
	"slightly_smiling_face": "🙂",
}

// slackEmojiPreferred is the Slack name sent for each mapped emoji.
var slackEmojiPreferred = map[string]string{
	"👍": "+1",
	"👎": "-1",
}

// slackReactionEmoji converts a Slack reaction name to an emoji. A skin-tone
// suffix such as "::skin-tone-2" is dropped.
func slackReactionEmoji(name string) string {
	name = strings.Trim(strings.TrimSpace(name), ":")
	if i := strings.Index(name, "::"); i >= 0 {
		name = name[:i]
	}
	if e, ok := slackEmojiNames[name]; ok {
		return e
	}
	return ":" + name + ":"
}

// slackReactionName converts an emoji to the Slack reaction name, or
// returns "" when it has none.
func slackReactionName(emoji string) string {
	emoji = strings.TrimSpace(emoji)
	if strings.HasPrefix(emoji, ":") && strings.HasSuffix(emoji, ":") && len(emoji) > 2 {
		return strings.Trim(emoji, ":")
	}
	if name, ok := slackEmojiPreferred[emoji]; ok {
		return name
	}
	for name, e := range slackEmojiNames {
		if e == emoji {
			return name
		}
	}
	return ""
}
