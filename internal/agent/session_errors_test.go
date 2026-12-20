package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// blockWithDir puts a non-empty directory at path, so reading, replacing, or
// removing path as a file fails.
func blockWithDir(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(path, "keep"), []byte("x"), 0o600))
}

// blockWithFile puts a regular file at path, so it cannot be used as a
// directory.
func blockWithFile(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
}

// makeReadOnly removes write permission from paths until the test ends.
// Permissions do not stop root or Windows writes, so the test is skipped there.
func makeReadOnly(t *testing.T, paths ...string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("write permissions are not enforced here")
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		require.NoError(t, err)
		mode := info.Mode().Perm()
		require.NoError(t, os.Chmod(p, mode&^0o222))
		t.Cleanup(func() { _ = os.Chmod(p, mode) })
	}
}

// skipListErrorOnWindows skips tests that need List to fail: Windows reports
// reading a file as a directory as not found, which List treats as empty.
func skipListErrorOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a file read as a directory as not found")
	}
}

func sessionsDir(agentID string) string {
	return filepath.Join(store.AgentDir(agentID), "sessions")
}

func TestCreate_FailsWhenSessionsDirIsAFile(t *testing.T) {
	setTestDataDir(t)
	blockWithFile(t, sessionsDir("bot"))
	sm := NewSessionManager()

	sess, err := sm.Create("bot")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, "creating session")

	sess, err = sm.CreateWithName("bot", "notes")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, `creating session "notes"`)
}

func TestLoad_ReportsFailedHeaderRepair(t *testing.T) {
	setTestDataDir(t)
	p := store.SessionPath("bot", "notes")
	require.NoError(t, store.AppendJSONL(p, domain.Message{ID: "msg_1", Role: domain.MessageRoleUser, Content: "hi"}))
	makeReadOnly(t, p, filepath.Dir(p))

	sess, err := NewSessionManager().Load("bot", "notes")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, "missing its header and repairing it failed")
	lines, err := store.ReadJSONL[map[string]any](p)
	require.NoError(t, err)
	assert.Len(t, lines, 1, "the unrepaired file keeps only its message")
}

func TestList_FailsWhenSessionsDirIsAFile(t *testing.T) {
	skipListErrorOnWindows(t)
	setTestDataDir(t)
	blockWithFile(t, sessionsDir("bot"))

	sessions, err := NewSessionManager().List("bot")
	assert.Nil(t, sessions)
	assert.ErrorContains(t, err, "listing sessions")
}

func TestList_PutsMainFirstWhenItSortsAfterAnother(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "zeta")
	require.NoError(t, err)
	_, err = sm.GetOrCreate("bot")
	require.NoError(t, err)
	_, err = sm.GetOrCreateNamed("bot", "alpha")
	require.NoError(t, err)

	sessions, err := sm.List("bot")
	require.NoError(t, err)
	names := make([]string, 0, len(sessions))
	for _, s := range sessions {
		names = append(names, s.Name)
	}
	assert.Equal(t, []string{"main", "zeta", "alpha"}, names)
}

func TestDelete_FailsWhenSessionFileIsUnreadable(t *testing.T) {
	setTestDataDir(t)
	blockWithDir(t, store.SessionPath("bot", "notes"))

	assert.ErrorContains(t, NewSessionManager().Delete("bot", "notes"), `reading session "notes"`)
}

func TestDelete_FailsWhenSidecarCannotBeRemoved(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	blockWithDir(t, store.SessionMetaPath("bot", "notes"))

	assert.ErrorContains(t, sm.Delete("bot", "notes"), `deleting session "notes"`)
	assert.NoFileExists(t, store.SessionPath("bot", "notes"))
	assert.DirExists(t, store.SessionMetaPath("bot", "notes"))
}

func TestDelete_FailsWhenSessionFileCannotBeRemoved(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	makeReadOnly(t, sessionsDir("bot"))

	assert.ErrorContains(t, sm.Delete("bot", "notes"), `deleting session "notes"`)
	assert.FileExists(t, store.SessionPath("bot", "notes"))
}

func TestClear_FailsWhenSessionFileIsUnreadable(t *testing.T) {
	setTestDataDir(t)
	blockWithDir(t, store.SessionPath("bot", "notes"))

	assert.ErrorContains(t, NewSessionManager().Clear("bot", "notes"), `reading session "notes"`)
}

func TestClear_FailsWhenSessionFileCannotBeRewritten(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	require.NoError(t, AppendMessageToSession("bot", "notes", domain.MessageRoleUser, "hi"))
	p := store.SessionPath("bot", "notes")
	makeReadOnly(t, p, filepath.Dir(p))

	assert.ErrorContains(t, sm.Clear("bot", "notes"), `clearing session "notes"`)
	lines, err := store.ReadJSONL[map[string]any](p)
	require.NoError(t, err)
	assert.Len(t, lines, 2, "the message is kept")
}

func TestClear_FailsWhenMetadataCannotBeWritten(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	blockWithDir(t, store.SessionMetaPath("bot", "notes"))
	require.NoError(t, AppendMessageToSession("bot", "notes", domain.MessageRoleUser, "hi"))

	assert.ErrorContains(t, sm.Clear("bot", "notes"), `clearing session "notes"`)
	lines, err := store.ReadJSONL[map[string]any](store.SessionPath("bot", "notes"))
	require.NoError(t, err)
	assert.Len(t, lines, 1, "the messages were cleared before the metadata write failed")
}

func TestRelocate_FailsWhenSessionFileIsUnreadable(t *testing.T) {
	setTestDataDir(t)
	blockWithDir(t, store.SessionPath("bot", "notes"))

	sess, err := NewSessionManager().Archive("bot", "notes", "Notes")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, `moving session "notes"`)
}

func TestRelocate_FailsWhenTargetCannotBeWritten(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	blockWithDir(t, store.SessionPath("bot", "moved"))

	sess, err := sm.relocate("bot", "notes", "moved", "moved", "", "", false)
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, `moving session "notes"`)
	assert.FileExists(t, store.SessionPath("bot", "notes"), "the original session is kept")
}

func TestRekey_FailsWhenChannelsCannotMove(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "slack:C1")
	require.NoError(t, err)
	require.NoError(t, store.SetSessionChannel("bot", "slack:C1", "slack", "work", "C1"))
	blockWithDir(t, store.SessionChannelsPath("bot", "slack:C2"))

	sess, err := sm.Rekey("bot", "slack:C1", "slack:C2")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, `moving session "slack:C1"`)
	assert.FileExists(t, store.SessionPath("bot", "slack:C1"), "the original session is kept")
}

func TestRelocate_FailsWhenOriginalCannotBeRemoved(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreate("bot")
	require.NoError(t, err)

	sess, err := sm.relocate("bot", "main", "moved", "moved", "", "", false)
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, "cannot be deleted")
	assert.FileExists(t, store.SessionPath("bot", "main"))
}

func TestFind_ReportsListErrorsAndMissingSessions(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)

	sess, err := sm.find("bot", "gone")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, `moved session "gone" not found`)

	skipListErrorOnWindows(t)
	blockWithFile(t, sessionsDir("other"))
	sess, err = sm.find("other", "notes")
	assert.Nil(t, sess)
	assert.ErrorContains(t, err, "listing sessions")
}

func TestAppendMessage_KeepsMessageWhenMetadataWriteFails(t *testing.T) {
	setTestDataDir(t)
	_, err := NewSessionManager().GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	blockWithDir(t, store.SessionMetaPath("bot", "notes"))

	require.NoError(t, AppendMessageToSession("bot", "notes", domain.MessageRoleUser, "hi"))
	msgs, err := store.ReadJSONL[domain.Message](store.SessionPath("bot", "notes"))
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	assert.Equal(t, "hi", msgs[1].Content)
}

func TestAppendReply_FailsForDeletedSession(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	sess, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	require.NoError(t, sm.Delete("bot", sess.ID))

	assert.ErrorContains(t, AppendReplyToSession("bot", sess.ID, "late"), "was deleted")
	assert.NoFileExists(t, store.SessionPath("bot", sess.ID))
}

func TestAppendMessage_FailsWhenHeaderCannotBeWritten(t *testing.T) {
	setTestDataDir(t)
	require.NoError(t, os.MkdirAll(sessionsDir("bot"), 0o700))
	makeReadOnly(t, sessionsDir("bot"))

	assert.Error(t, AppendMessageToSession("bot", "notes", domain.MessageRoleUser, "hi"))
	assert.NoFileExists(t, store.SessionPath("bot", "notes"))
}

func TestUnansweredUserMessageID_EmptyWhenSessionIsUnreadable(t *testing.T) {
	setTestDataDir(t)
	blockWithDir(t, store.SessionPath("bot", "notes"))

	assert.Empty(t, UnansweredUserMessageID("bot", "notes", "hi", nil))
}
