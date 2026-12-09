package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatConfig_DefaultsOn(t *testing.T) {
	var c ChatConfig
	assert.True(t, c.AckReactionsEnabled())
	assert.Equal(t, DefaultAckEmoji, c.AckEmojiOrDefault())
	assert.True(t, c.ShowReactionsEnabled())
	assert.True(t, c.ShowReplyQuotesEnabled())
}

func TestChatConfig_LoadsFromYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte("chat:\n  ack_reactions: false\n  ack_emoji: \"✅\"\n  show_reactions: false\n  show_reply_quotes: false\n"), 0o600))
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.False(t, cfg.Chat.AckReactionsEnabled())
	assert.Equal(t, "✅", cfg.Chat.AckEmojiOrDefault())
	assert.False(t, cfg.Chat.ShowReactionsEnabled())
	assert.False(t, cfg.Chat.ShowReplyQuotesEnabled())
	assert.False(t, hasIssue(Validate(cfg, nil), "chat"), "chat keys are known")
}
