package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func TestSnapshotUsageSession(t *testing.T) {
	setupSessionDir(t)
	m := NewSessionManager()
	sess, err := m.CreateWithName("bot", "")
	require.NoError(t, err)

	t.Run("an untitled chat is a new chat", func(t *testing.T) {
		u := &domain.UsageRecord{AgentID: "bot", SessionID: sess.ID}
		snapshotUsageSession(context.Background(), u)
		assert.Equal(t, "New chat", u.SessionName)
		assert.Equal(t, domain.UsageKindChat, u.SessionKind)
	})

	t.Run("a titled chat takes its title", func(t *testing.T) {
		require.NoError(t, m.Rename("bot", sess.ID, "Plan the trip"))
		u := &domain.UsageRecord{AgentID: "bot", SessionID: sess.ID, Channel: "slack"}
		snapshotUsageSession(context.Background(), u)
		assert.Equal(t, "Plan the trip", u.SessionName)
		assert.Equal(t, "slack", u.SessionOwner)
	})

	t.Run("main chat", func(t *testing.T) {
		main, err := m.GetOrCreate("bot")
		require.NoError(t, err)
		u := &domain.UsageRecord{AgentID: "bot", SessionID: main.ID}
		snapshotUsageSession(context.Background(), u)
		assert.Equal(t, "Main Chat", u.SessionName)
	})

	t.Run("a task run", func(t *testing.T) {
		u := &domain.UsageRecord{AgentID: "bot", SessionID: "x", Task: "bot/digest"}
		snapshotUsageSession(context.Background(), u)
		assert.Equal(t, UsageSession{Name: "digest", Kind: domain.UsageKindTask, Owner: "bot/digest"},
			UsageSession{Name: u.SessionName, Kind: u.SessionKind, Owner: u.SessionOwner})
	})

	t.Run("a workflow run", func(t *testing.T) {
		u := &domain.UsageRecord{AgentID: "bot", SessionID: "x", Task: "bot/triage", Channel: "Team Slack"}
		snapshotUsageSession(context.Background(), u)
		assert.Equal(t, UsageSession{Name: "triage", Kind: domain.UsageKindWorkflow, Owner: "Team Slack"},
			UsageSession{Name: u.SessionName, Kind: u.SessionKind, Owner: u.SessionOwner})
	})

	t.Run("the caller names the run", func(t *testing.T) {
		want := UsageSession{Name: "Fix the parser", Kind: domain.UsageKindJob, Owner: "o/r#1"}
		u := &domain.UsageRecord{AgentID: "bot", SessionID: sess.ID, Task: "bot/digest"}
		snapshotUsageSession(WithUsageSession(context.Background(), want), u)
		assert.Equal(t, want, UsageSession{Name: u.SessionName, Kind: u.SessionKind, Owner: u.SessionOwner})
	})
}

func TestSessionDeleteRecordsTombstone(t *testing.T) {
	setupSessionDir(t)
	m := NewSessionManager()
	sess, err := m.CreateWithName("bot", "")
	require.NoError(t, err)
	require.NoError(t, m.Rename("bot", sess.ID, "Weekly notes"))
	moved, err := m.CreateWithName("bot", "")
	require.NoError(t, err)

	_, err = m.Archive("bot", moved.ID, "Old")
	require.NoError(t, err)
	require.NoError(t, m.Delete("bot", sess.ID))

	got, err := store.ReadJSONL[domain.DeletedSession](store.DeletedSessionsPath())
	require.NoError(t, err)
	require.Len(t, got, 1, "archiving moves a session rather than deleting it")
	assert.Equal(t, "bot", got[0].AgentID)
	assert.Equal(t, sess.ID, got[0].SessionID)
	assert.Equal(t, "Weekly notes", got[0].Name)
	assert.False(t, got[0].DeletedAt.IsZero())
}

func TestRecordSessionsDeleted(t *testing.T) {
	setupSessionDir(t)
	sess, err := NewSessionManager().CreateWithName("bot", "named")
	require.NoError(t, err)
	RecordSessionsDeleted("bot", []*domain.Session{sess})
	got, err := store.ReadJSONL[domain.DeletedSession](store.DeletedSessionsPath())
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "named", got[0].Name)
}

func TestWithUsageSession(t *testing.T) {
	t.Run("an empty session leaves the context unchanged", func(t *testing.T) {
		ctx := context.Background()
		assert.Equal(t, ctx, WithUsageSession(ctx, UsageSession{}))
		_, ok := usageSessionFromContext(WithUsageSession(ctx, UsageSession{}))
		assert.False(t, ok)
	})

	t.Run("a context without a usage session has none", func(t *testing.T) {
		got, ok := usageSessionFromContext(context.Background())
		assert.False(t, ok)
		assert.Equal(t, UsageSession{}, got)
	})

	t.Run("a partly filled session is stored", func(t *testing.T) {
		want := UsageSession{Owner: "o/r#2"}
		got, ok := usageSessionFromContext(WithUsageSession(context.Background(), want))
		assert.True(t, ok)
		assert.Equal(t, want, got)
	})
}

func TestSessionDisplayName(t *testing.T) {
	tests := []struct {
		name  string
		sess  domain.Session
		title string
		want  string
	}{
		{"title wins and is trimmed", domain.Session{ID: "s1", Name: "x", Type: domain.SessionTypeMain}, "  Trip  ", "Trip"},
		{"blank title is ignored", domain.Session{ID: "s1", Type: domain.SessionTypeMain}, "   ", "Main Chat"},
		{"main chat", domain.Session{ID: "main", Name: "main", Type: domain.SessionTypeMain}, "", "Main Chat"},
		{"task session takes its task name even when it is the ID", domain.Session{ID: "digest", Name: "digest", Type: domain.SessionTypeTask}, "", "digest"},
		{"unnamed task session is a new chat", domain.Session{ID: "t1", Type: domain.SessionTypeTask}, "", "New chat"},
		{"named chat", domain.Session{ID: "s1", Name: "Notes"}, "", "Notes"},
		{"name equal to its ID is a new chat", domain.Session{ID: "s1", Name: "s1"}, "", "New chat"},
		{"no name is a new chat", domain.Session{ID: "s1"}, "", "New chat"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := tt.sess
			assert.Equal(t, tt.want, SessionDisplayName(&sess, tt.title))
		})
	}
}

func TestLiveSessionName(t *testing.T) {
	setupSessionDir(t)
	m := NewSessionManager()

	t.Run("empty IDs have no name", func(t *testing.T) {
		assert.Empty(t, LiveSessionName("", ""))
		assert.Empty(t, LiveSessionName("bot", ""))
		assert.Empty(t, LiveSessionName("", "s1"))
	})

	t.Run("a missing session has no name", func(t *testing.T) {
		assert.Empty(t, LiveSessionName("bot", "does-not-exist"))
	})

	t.Run("a named session takes its name", func(t *testing.T) {
		sess, err := m.CreateWithName("bot", "Research")
		require.NoError(t, err)
		assert.Equal(t, "Research", LiveSessionName("bot", sess.ID))
	})

	t.Run("a title wins over the name", func(t *testing.T) {
		sess, err := m.CreateWithName("bot", "Research 2")
		require.NoError(t, err)
		require.NoError(t, m.Rename("bot", sess.ID, "Renamed"))
		assert.Equal(t, "Renamed", LiveSessionName("bot", sess.ID))
	})

	t.Run("an unreadable session has no name", func(t *testing.T) {
		require.NoError(t, os.MkdirAll(store.SessionPath("bot", "broken"), 0o700))
		assert.Empty(t, LiveSessionName("bot", "broken"))
	})
}

func TestRecordSessionDeletedWithoutUsageDir(t *testing.T) {
	setupSessionDir(t)
	usageDir := filepath.Dir(store.DeletedSessionsPath())
	require.NoError(t, os.RemoveAll(usageDir))
	require.NoError(t, os.WriteFile(usageDir, []byte("not a directory"), 0o600))

	assert.NotPanics(t, func() { recordSessionDeleted("bot", "s1", "Notes") })

	data, err := os.ReadFile(usageDir)
	require.NoError(t, err)
	assert.Equal(t, "not a directory", string(data), "a failed tombstone write must not clobber what is there")
}
