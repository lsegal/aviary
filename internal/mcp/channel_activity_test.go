package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func TestChannelActivityNamesSendersFromMembers(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	dm, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:D1")
	require.NoError(t, err)
	group, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	// Alice's first message only recorded her raw ID; a later one, on another
	// conversation, carries her name.
	require.NoError(t, agent.AppendMediaMessageToSessionWithSender("bot", dm.ID, domain.MessageRoleUser, "see attached", []string{"data:image/png;base64,AAAA", "/tmp/notes.pdf"}, domain.NewMessageSender("+15550001", "+15550001", true)))
	require.NoError(t, agent.AppendWorkflowMessageToSession("bot", group.ID, "the app crashed", nil, domain.NewMessageSender("+15550001", "Alice", true), []domain.MessageWorkflow{{TaskID: "bot/triage", Name: "triage"}}, time.Now()))
	require.NoError(t, agent.AppendMessageToSessionWithSender("bot", group.ID, domain.MessageRoleUser, "who am i", domain.NewMessageSender("U9", "U9", true)))
	require.NoError(t, agent.AppendMessageToSession("bot", group.ID, domain.MessageRoleAssistant, "on it"))

	raw, err := d.CallTool(ctx, "channel_activity", map[string]any{"agent": "bot", "channel": "Team"})
	require.NoError(t, err)
	var got channelActivity
	require.NoError(t, json.Unmarshal([]byte(raw), &got))

	assert.Equal(t, 3, got.Messages24h, "the agent's own messages are not counted")
	assert.NotEmpty(t, got.LastActivity)
	require.Len(t, got.Messages, 3)
	assert.Equal(t, "Alice", got.Messages[0].Sender, "named from her later message, never her number")
	assert.Equal(t, "D1", got.Messages[0].Entry)
	assert.Equal(t, []string{"image", "file"}, got.Messages[0].Attachments)
	assert.Equal(t, "Alice", got.Messages[1].Sender)
	assert.Equal(t, []string{"triage"}, got.Messages[1].Workflows)
	assert.Empty(t, got.Messages[2].Sender, "a sender known only by ID stays unnamed")

	raw, err = d.CallTool(ctx, "channel_activity", map[string]any{"agent": "bot", "channel": "Team", "limit": 1})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(raw), &got))
	require.Len(t, got.Messages, 1)
	assert.Equal(t, "who am i", got.Messages[0].Text)
	assert.Equal(t, 3, got.Messages24h)

	raw, err = d.CallTool(ctx, "workflow_preview", map[string]any{"agent": "bot", "channel": "Team", "entry": "D1"})
	require.NoError(t, err)
	var preview []workflowPreviewMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &preview))
	require.Len(t, preview, 1)
	assert.Equal(t, "Alice", preview[0].Sender, "the preview names senders the same way")
}

func TestChannelActivityEmpty(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	raw, err := d.CallTool(context.Background(), "channel_activity", map[string]any{"agent": "bot", "channel": "Team"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"messages_24h":0,"messages":[]}`, raw)
}

func TestChannelActivityUnknownChannel(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	ctx := context.Background()

	_, err := d.CallTool(ctx, "channel_activity", map[string]any{"agent": "bot", "channel": "Nope"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `agent "bot" has no channel named "Nope"`)

	_, err = d.CallTool(ctx, "channel_activity", map[string]any{"agent": "ghost", "channel": "Team"})
	require.Error(t, err)
}

func TestChannelActivityListingFails(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	addTeamChannel(t)
	errListing := errors.New("listing sessions: disk gone")
	orig := channelSessions
	channelSessions = func(config.AgentConfig, int) ([]*domain.Session, error) { return nil, errListing }
	t.Cleanup(func() { channelSessions = orig })

	_, err := d.CallTool(context.Background(), "channel_activity", map[string]any{"agent": "bot", "channel": "Team"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disk gone")
}

// A session listed for the channel whose file has since vanished, or whose
// path can no longer be read as JSONL, is skipped; the rest still count.
func TestReadChannelHistorySkipsMissingAndUnreadableSessions(t *testing.T) {
	setupDispatcherWithScheduler(t)
	addTeamChannel(t)

	group, err := agent.NewSessionManager().GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSessionWithSender("bot", group.ID, domain.MessageRoleUser, "still here", domain.NewMessageSender("U1", "Bob", true)))

	gone := &domain.Session{ID: "gone", AgentID: "bot", Name: "slack:C2"}
	unreadable := &domain.Session{ID: "unreadable", AgentID: "bot", Name: "slack:C3"}
	// A directory at the session path exists but cannot be read as lines.
	require.NoError(t, os.MkdirAll(store.SessionPath("bot", unreadable.ID), 0o700))
	require.Empty(t, store.FindSessionPath("bot", gone.ID))
	require.NotEmpty(t, store.FindSessionPath("bot", unreadable.ID))
	_, statErr := os.Stat(filepath.Dir(store.SessionPath("bot", gone.ID)))
	require.NoError(t, statErr)

	orig := channelSessions
	channelSessions = func(config.AgentConfig, int) ([]*domain.Session, error) {
		return []*domain.Session{gone, unreadable, group}, nil
	}
	t.Cleanup(func() { channelSessions = orig })

	cfg, a, idx, err := loadChannel("bot", "Team")
	require.NoError(t, err)
	require.NotNil(t, cfg)
	h, err := readChannelHistory(a, idx, "")
	require.NoError(t, err)
	require.Len(t, h.Messages, 1)
	assert.Equal(t, "still here", h.Messages[0].Message.Content)
	assert.Equal(t, "Bob", h.Messages[0].Sender)
	assert.Equal(t, "C1", h.Messages[0].Entry)
	assert.False(t, h.LastActivity.IsZero())
}

func TestMediaKind(t *testing.T) {
	for u, want := range map[string]string{
		"data:image/png;base64,AA":           "image",
		"data:audio/ogg;base64,AA":           "audio",
		"data:application/pdf;name=a;base64": "file",
		"/media/clip.MP4":                    "video",
		"https://x.test/a.jpg?size=2":        "image",
		"/tmp/notes":                         "file",
	} {
		assert.Equal(t, want, mediaKind(u), u)
	}
}
