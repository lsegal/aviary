package domain

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestSessionDeletable(t *testing.T) {
	tests := []struct {
		typ  SessionType
		want bool
	}{
		{SessionTypeMain, false},
		{SessionTypeHidden, false},
		{SessionTypeChannel, true},
		{SessionTypeTask, true},
		{SessionTypeUser, true},
		{"", true},
		{"custom", true},
	}
	for _, tt := range tests {
		t.Run(string(tt.typ), func(t *testing.T) {
			s := &Session{Type: tt.typ}
			assert.Equal(t, tt.want, s.Deletable())
		})
	}
}

func TestNewMessageSender(t *testing.T) {
	tests := []struct {
		name        string
		id          string
		senderName  string
		participant bool
		want        *MessageSender
	}{
		{name: "both empty", want: nil},
		{name: "both whitespace", id: "  \t", senderName: "\n ", participant: true, want: nil},
		{name: "id and name", id: "u1", senderName: "Alice", participant: true, want: &MessageSender{ID: "u1", Name: "Alice", Participant: true}},
		{name: "trims whitespace", id: "  u1 ", senderName: "\tAlice\n", want: &MessageSender{ID: "u1", Name: "Alice"}},
		{name: "name falls back to id", id: " u1 ", senderName: "   ", participant: true, want: &MessageSender{ID: "u1", Name: "u1", Participant: true}},
		{name: "name without id", senderName: " Bob ", want: &MessageSender{Name: "Bob"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, NewMessageSender(tt.id, tt.senderName, tt.participant))
		})
	}
}

func TestNewMessageReply(t *testing.T) {
	long := strings.Repeat("é", ReplySnippetLength+10)
	exact := strings.Repeat("日", ReplySnippetLength)
	tests := []struct {
		name string
		msg  Message
		want *MessageReply
	}{
		{
			name: "trims content and uses sender name",
			msg:  Message{ID: "m1", Role: MessageRoleUser, Sender: &MessageSender{ID: "u1", Name: "Alice"}, Content: "  hello\n"},
			want: &MessageReply{ID: "m1", Role: MessageRoleUser, Sender: "Alice", Content: "hello"},
		},
		{
			name: "sender name wins over assistant role",
			msg:  Message{ID: "m2", Role: MessageRoleAssistant, Sender: &MessageSender{Name: "Bot"}, Content: "hi"},
			want: &MessageReply{ID: "m2", Role: MessageRoleAssistant, Sender: "Bot", Content: "hi"},
		},
		{
			name: "assistant role fallback",
			msg:  Message{ID: "m3", Role: MessageRoleAssistant, Content: "answer"},
			want: &MessageReply{ID: "m3", Role: MessageRoleAssistant, Sender: "assistant", Content: "answer"},
		},
		{
			name: "user role fallback for sender with empty name",
			msg:  Message{ID: "m4", Role: MessageRoleUser, Sender: &MessageSender{ID: "u1"}, Content: "q"},
			want: &MessageReply{ID: "m4", Role: MessageRoleUser, Sender: "user", Content: "q"},
		},
		{
			name: "system role has no sender",
			msg:  Message{ID: "m5", Role: MessageRoleSystem, Content: "note"},
			want: &MessageReply{ID: "m5", Role: MessageRoleSystem, Content: "note"},
		},
		{
			name: "system role with empty sender name has no sender",
			msg:  Message{ID: "m6", Role: MessageRoleSystem, Sender: &MessageSender{}, Content: "note"},
			want: &MessageReply{ID: "m6", Role: MessageRoleSystem, Content: "note"},
		},
		{
			name: "content at the limit is kept whole",
			msg:  Message{ID: "m7", Role: MessageRoleUser, Content: " " + exact + " "},
			want: &MessageReply{ID: "m7", Role: MessageRoleUser, Sender: "user", Content: exact},
		},
		{
			name: "long multi-byte content is cut on rune boundary",
			msg:  Message{ID: "m8", Role: MessageRoleUser, Content: long},
			want: &MessageReply{ID: "m8", Role: MessageRoleUser, Sender: "user", Content: strings.Repeat("é", ReplySnippetLength) + "…"},
		},
		{
			name: "empty message",
			msg:  Message{},
			want: &MessageReply{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewMessageReply(tt.msg)
			assert.Equal(t, tt.want, got)
			assert.True(t, utf8.ValidString(got.Content))
		})
	}
}

func TestApplyReaction(t *testing.T) {
	thumbsUser := MessageReaction{Emoji: "👍", By: ReactorUser, Name: "Alice"}
	thumbsAgent := MessageReaction{Emoji: "👍", By: ReactorAgent}
	heartUser := MessageReaction{Emoji: "❤️", By: ReactorUser, Name: "Alice"}
	tests := []struct {
		name      string
		reactions []MessageReaction
		change    ReactionChange
		want      []MessageReaction
	}{
		{
			name:   "add to empty",
			change: ReactionChange{MessageReaction: thumbsUser},
			want:   []MessageReaction{thumbsUser},
		},
		{
			name:      "add new reaction appends",
			reactions: []MessageReaction{thumbsUser},
			change:    ReactionChange{MessageReaction: heartUser},
			want:      []MessageReaction{thumbsUser, heartUser},
		},
		{
			name:      "duplicate add is a no-op",
			reactions: []MessageReaction{thumbsUser, heartUser},
			change:    ReactionChange{MessageReaction: thumbsUser},
			want:      []MessageReaction{thumbsUser, heartUser},
		},
		{
			name:      "same emoji by a different reactor is distinct",
			reactions: []MessageReaction{thumbsUser},
			change:    ReactionChange{MessageReaction: thumbsAgent},
			want:      []MessageReaction{thumbsUser, thumbsAgent},
		},
		{
			name:      "same emoji by a different user name is distinct",
			reactions: []MessageReaction{thumbsUser},
			change:    ReactionChange{MessageReaction: MessageReaction{Emoji: "👍", By: ReactorUser, Name: "Bob"}},
			want:      []MessageReaction{thumbsUser, {Emoji: "👍", By: ReactorUser, Name: "Bob"}},
		},
		{
			name:      "remove existing",
			reactions: []MessageReaction{thumbsUser, thumbsAgent, heartUser},
			change:    ReactionChange{MessageReaction: thumbsAgent, Remove: true},
			want:      []MessageReaction{thumbsUser, heartUser},
		},
		{
			name:      "remove missing is a no-op",
			reactions: []MessageReaction{thumbsUser},
			change:    ReactionChange{MessageReaction: heartUser, Remove: true},
			want:      []MessageReaction{thumbsUser},
		},
		{
			name:      "remove only matches the exact reactor",
			reactions: []MessageReaction{thumbsUser},
			change:    ReactionChange{MessageReaction: thumbsAgent, Remove: true},
			want:      []MessageReaction{thumbsUser},
		},
		{
			name:   "remove from empty",
			change: ReactionChange{MessageReaction: thumbsUser, Remove: true},
			want:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ApplyReaction(tt.reactions, tt.change))
		})
	}
}

func TestApplyReactionRemoveKeepsInputIntact(t *testing.T) {
	a := MessageReaction{Emoji: "a", By: ReactorUser}
	b := MessageReaction{Emoji: "b", By: ReactorUser}
	c := MessageReaction{Emoji: "c", By: ReactorAgent}
	input := []MessageReaction{a, b, c}

	got := ApplyReaction(input, ReactionChange{MessageReaction: a, Remove: true})

	assert.Equal(t, []MessageReaction{b, c}, got)
	assert.Equal(t, []MessageReaction{a, b, c}, input, "removal must not shift later elements in the caller's slice")

	got[0].Emoji = "changed"
	assert.Equal(t, "b", input[1].Emoji, "result must not share the input's backing array")
}
