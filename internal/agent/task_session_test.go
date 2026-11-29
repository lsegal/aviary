package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func TestEnsureTaskSession_NamesAndTitlesTheSessionAfterTheTask(t *testing.T) {
	setupSessionDir(t)

	sess, err := EnsureTaskSession("assistant", "daily-report")
	require.NoError(t, err)
	assert.Equal(t, "daily-report", sess.ID)
	assert.Equal(t, domain.SessionTypeTask, sess.Type)
	assert.Equal(t, "daily-report", SessionTitle("assistant", sess.ID))

	// The scheduler's runs share the same session.
	again, err := NewSessionManager().GetOrCreateNamedTyped("assistant", "daily-report", domain.SessionTypeTask)
	require.NoError(t, err)
	assert.Equal(t, sess.ID, again.ID)
}

func TestEnsureTaskSession_TitlesASessionFromEarlierRuns(t *testing.T) {
	setupSessionDir(t)
	sm := NewSessionManager()
	old, err := sm.GetOrCreateNamedTyped("assistant", "daily-report", domain.SessionTypeTask)
	require.NoError(t, err)
	require.NoError(t, AppendMessageToSession("assistant", old.ID, domain.MessageRoleAssistant, "report"))

	sess, err := EnsureTaskSession("assistant", "daily-report")
	require.NoError(t, err)
	assert.Equal(t, old.ID, sess.ID)
	assert.Equal(t, "daily-report", SessionTitle("assistant", sess.ID))
	lines, err := store.ReadJSONL[map[string]any](store.SessionPath("assistant", sess.ID))
	require.NoError(t, err)
	assert.Len(t, lines, 2, "earlier runs stay in the session")
}

func TestTaskSessionOwner(t *testing.T) {
	a := config.AgentConfig{Name: "assistant", Tasks: []config.TaskConfig{{Name: "a"}, {Name: "b"}}}
	assert.Equal(t, 1, TaskSessionOwner(a, &domain.Session{Name: "b", Type: domain.SessionTypeTask}))
	assert.Equal(t, -1, TaskSessionOwner(a, &domain.Session{Name: "gone", Type: domain.SessionTypeTask}), "a deleted task's session stays a chat")
	assert.Equal(t, -1, TaskSessionOwner(a, &domain.Session{Name: "b", Type: domain.SessionTypeUser}), "a chat named like a task is not owned")
	assert.Equal(t, -1, TaskSessionOwner(a, nil))
}

func TestRenameTaskSession_CarriesHistoryAndTitle(t *testing.T) {
	setupSessionDir(t)
	sess, err := EnsureTaskSession("assistant", "old")
	require.NoError(t, err)
	require.NoError(t, AppendMessageToSession("assistant", sess.ID, domain.MessageRoleAssistant, "run 1"))

	require.NoError(t, RenameTaskSession("assistant", "old", "new"))

	assert.Empty(t, store.FindSessionPath("assistant", "old"))
	moved, err := NewSessionManager().Load("assistant", "new")
	require.NoError(t, err)
	assert.Equal(t, domain.SessionTypeTask, moved.Type)
	assert.Equal(t, "new", moved.Name)
	assert.Equal(t, "new", SessionTitle("assistant", "new"))
	lines, err := store.ReadJSONL[map[string]any](store.SessionPath("assistant", "new"))
	require.NoError(t, err)
	assert.Len(t, lines, 2)
}

func TestRenameTaskSession_SkipsMissingAndNonTaskSessions(t *testing.T) {
	setupSessionDir(t)
	require.NoError(t, RenameTaskSession("assistant", "never-ran", "renamed"))
	assert.Empty(t, store.FindSessionPath("assistant", "renamed"))

	_, err := NewSessionManager().GetOrCreateNamed("assistant", "chat")
	require.NoError(t, err)
	require.NoError(t, RenameTaskSession("assistant", "chat", "other"))
	assert.Empty(t, store.FindSessionPath("assistant", "other"))
}

// blockFile makes path a non-empty directory, so writing a file there fails
// on every platform.
func blockFile(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(path, "keep"), []byte("x"), 0o600))
}

func TestEnsureTaskSession_RequiresATaskName(t *testing.T) {
	setupSessionDir(t)
	for _, name := range []string{"", "   "} {
		sess, err := EnsureTaskSession("assistant", name)
		require.EqualError(t, err, "task name is required")
		assert.Nil(t, sess)
	}
	entries, err := os.ReadDir(filepath.Dir(store.SessionPath("assistant", "x")))
	if err == nil {
		assert.Empty(t, entries, "a blank task name creates no session")
	}
}

func TestEnsureTaskSession_TrimsTheTaskName(t *testing.T) {
	setupSessionDir(t)
	sess, err := EnsureTaskSession("assistant", "  daily-report ")
	require.NoError(t, err)
	assert.Equal(t, "daily-report", sess.ID)
	assert.Equal(t, "daily-report", sess.Title)
	assert.Equal(t, "daily-report", SessionTitle("assistant", sess.ID))
}

func TestEnsureTaskSession_ReportsACreateFailure(t *testing.T) {
	setupSessionDir(t)
	// A file where the sessions directory belongs keeps the session from being created.
	sessionsDir := filepath.Dir(store.SessionPath("assistant", "daily-report"))
	require.NoError(t, os.MkdirAll(filepath.Dir(sessionsDir), 0o700))
	require.NoError(t, os.WriteFile(sessionsDir, []byte("not a dir"), 0o600))

	sess, err := EnsureTaskSession("assistant", "daily-report")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `creating session "daily-report"`)
	assert.Nil(t, sess)
}

func TestEnsureTaskSession_ReportsATitleFailure(t *testing.T) {
	setupSessionDir(t)
	blockFile(t, store.SessionMetaPath("assistant", "daily-report"))

	sess, err := EnsureTaskSession("assistant", "daily-report")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `renaming session "daily-report"`)
	assert.Nil(t, sess)
}

func TestEnsureTaskSession_RetitlesARenamedSession(t *testing.T) {
	setupSessionDir(t)
	sess, err := EnsureTaskSession("assistant", "daily-report")
	require.NoError(t, err)
	require.NoError(t, NewSessionManager().Rename("assistant", sess.ID, "Something else"))

	again, err := EnsureTaskSession("assistant", "daily-report")
	require.NoError(t, err)
	assert.Equal(t, sess.ID, again.ID)
	assert.Equal(t, "daily-report", again.Title)
	assert.Equal(t, "daily-report", SessionTitle("assistant", sess.ID))
}

func TestRenameTaskSession_IgnoresBlankAndUnchangedNames(t *testing.T) {
	setupSessionDir(t)
	_, err := EnsureTaskSession("assistant", "report")
	require.NoError(t, err)

	for _, tc := range []struct{ from, to string }{
		{"", "renamed"},
		{"report", "  "},
		{"report", "report"},
		{" report ", "report"},
	} {
		require.NoError(t, RenameTaskSession("assistant", tc.from, tc.to), "%q -> %q", tc.from, tc.to)
	}
	assert.NotEmpty(t, store.FindSessionPath("assistant", "report"), "the session stays where it was")
	assert.Empty(t, store.FindSessionPath("assistant", "renamed"))
	assert.Equal(t, "report", SessionTitle("assistant", "report"))
}

func TestRenameTaskSession_ReportsAnUnreadableSession(t *testing.T) {
	setupSessionDir(t)
	// A line longer than the session reader accepts makes the session unreadable.
	p := store.SessionPath("assistant", "old")
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
	require.NoError(t, os.WriteFile(p, []byte(strings.Repeat("x", 17<<20)), 0o600))

	err := RenameTaskSession("assistant", "old", "new")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `reading session "old"`)
	assert.Empty(t, store.FindSessionPath("assistant", "new"))
}

func TestRenameTaskSession_RefusesToOverwriteAnExistingSession(t *testing.T) {
	setupSessionDir(t)
	_, err := EnsureTaskSession("assistant", "old")
	require.NoError(t, err)
	require.NoError(t, AppendMessageToSession("assistant", "old", domain.MessageRoleAssistant, "run 1"))
	_, err = NewSessionManager().GetOrCreateNamed("assistant", "new")
	require.NoError(t, err)

	err = RenameTaskSession("assistant", "old", "new")
	require.EqualError(t, err, `session "new" already exists`)

	kept, err := NewSessionManager().Load("assistant", "old")
	require.NoError(t, err)
	assert.Equal(t, domain.SessionTypeTask, kept.Type)
	lines, err := store.ReadJSONL[map[string]any](store.SessionPath("assistant", "old"))
	require.NoError(t, err)
	assert.Len(t, lines, 2, "the task's history stays put")
	other, err := NewSessionManager().Load("assistant", "new")
	require.NoError(t, err)
	assert.NotEqual(t, domain.SessionTypeTask, other.Type, "the unrelated session is left alone")
}

func TestRenameTaskSession_ReportsAMoveFailure(t *testing.T) {
	setupSessionDir(t)
	_, err := EnsureTaskSession("assistant", "old")
	require.NoError(t, err)
	blockFile(t, store.SessionMetaPath("assistant", "new"))

	err = RenameTaskSession("assistant", "old", "new")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `moving session "old"`)
	assert.NotEmpty(t, store.FindSessionPath("assistant", "old"), "a failed move keeps the original session")
}
