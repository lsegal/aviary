package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDataDir_UserHomeFallback verifies that outside a Go test home, with no
// XDG_CONFIG_HOME or override, DataDir resolves to ~/.config/aviary.
func TestDataDir_UserHomeFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	prev := goTestConfigHome
	goTestConfigHome = func() string { return "" }
	t.Cleanup(func() { goTestConfigHome = prev })

	assert.Equal(t, filepath.Join(home, ".config", "aviary"), DataDir())
}

// TestWorkspaceDir_GetwdFailure verifies WorkspaceDir falls back to "." when
// the working directory cannot be determined.
func TestWorkspaceDir_GetwdFailure(t *testing.T) {
	prev := getwd
	getwd = func() (string, error) { return "", errors.New("getwd failed") }
	t.Cleanup(func() { getwd = prev })

	assert.Equal(t, ".", WorkspaceDir())
}

// TestDeletedSessionsPath verifies the tombstone log lives in the usage dir.
func TestDeletedSessionsPath(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	assert.Equal(t, filepath.Join(tmp, "aviary", DirUsage, "deleted_sessions.jsonl"), DeletedSessionsPath())
}

// TestWriteAgentFile_ParentIsFile verifies a write fails when a regular file
// occupies the place of the target's parent directory.
func TestWriteAgentFile_ParentIsFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, WriteAgentFile("blocked", "notes", "a file, not a dir"))

	err := WriteAgentFile("blocked", "notes/todo.md", "content")
	require.Error(t, err)
	got, readErr := ReadAgentFile("blocked", "notes")
	require.NoError(t, readErr)
	assert.Equal(t, "a file, not a dir", got)
}

// TestDeleteAgentFile_InvalidPath verifies paths outside the agent directory
// are rejected before anything is removed.
func TestDeleteAgentFile_InvalidPath(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	outside := filepath.Join(tmp, "aviary", DirAgents, "keep.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(outside), 0o700))
	require.NoError(t, os.WriteFile(outside, []byte("x"), 0o600))

	for _, file := range []string{"", "  ", ".", "../keep.txt", outside} {
		assert.Error(t, DeleteAgentFile("victim", file), "file %q", file)
	}
	assert.FileExists(t, outside)
}

// TestRenameAgentFile_DestinationParentIsFile verifies a rename fails, leaving
// the source in place, when the destination's parent is a regular file.
func TestRenameAgentFile_DestinationParentIsFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, WriteAgentFile("mover", "a.txt", "source"))
	require.NoError(t, WriteAgentFile("mover", "dir", "a file"))

	require.Error(t, RenameAgentFile("mover", "a.txt", "dir/b.txt"))
	got, err := ReadAgentFile("mover", "a.txt")
	require.NoError(t, err)
	assert.Equal(t, "source", got)
}

// TestReadAgentFile_EscapeRejected verifies reads cannot leave the agent dir.
func TestReadAgentFile_EscapeRejected(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	_, err := ReadAgentFile("reader", "../other/AGENTS.md")
	assert.EqualError(t, err, "file must stay within the agent directory")
}

// TestListAgentFiles_WalkError verifies a walk error other than a missing
// agent directory is returned instead of a partial list.
func TestListAgentFiles_WalkError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions do not block reads on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, WriteAgentFile("lister", "locked/secret.txt", "x"))
	locked := filepath.Join(AgentDir("lister"), "locked")
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	files, err := ListAgentFiles("lister")
	require.Error(t, err)
	assert.True(t, errors.Is(err, fs.ErrPermission), "err = %v", err)
	assert.Nil(t, files)
}

// TestJobLookup_SkipsNonDirectoryAgentEntries verifies FindJobPath and
// AllJobDirs ignore stray files under agents/.
func TestJobLookup_SkipsNonDirectoryAgentEntries(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	agentsDir := filepath.Join(tmp, "aviary", DirAgents)
	require.NoError(t, os.MkdirAll(agentsDir, 0o700))
	// Sorted before the real agent, so the loop must skip it and continue.
	require.NoError(t, os.WriteFile(filepath.Join(agentsDir, "0-stray.txt"), []byte("x"), 0o600))
	job := JobPath("worker", "job-1")
	require.NoError(t, os.MkdirAll(filepath.Dir(job), 0o700))
	require.NoError(t, os.WriteFile(job, []byte("{}"), 0o600))

	assert.Equal(t, job, FindJobPath("job-1"))
	assert.Equal(t, []string{filepath.Dir(job)}, AllJobDirs())
}
