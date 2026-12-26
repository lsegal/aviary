package memory

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lsegal/aviary/internal/store"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupWorkspaceUnderFile points the workspace at a path whose parent is a
// regular file, so the notes directory can never be created.
func setupWorkspaceUnderFile(t *testing.T) {
	t.Helper()
	setupMemoryDir(t)
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	store.SetWorkspaceDir(filepath.Join(blocker, "workspace"))
}

// setupNotesPathAsDir makes the notes path itself a directory, so it cannot be
// read or written as a file.
func setupNotesPathAsDir(t *testing.T) {
	t.Helper()
	setupMemoryDir(t)
	require.NoError(t, os.MkdirAll(store.NotesPath("pool1"), 0o700))
}

func TestGetNotes_ReadErrorWhenPathIsDirectory(t *testing.T) {
	setupNotesPathAsDir(t)

	got, err := New().GetNotes("pool1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading notes for pool pool1")
	assert.Empty(t, got)
}

func TestSetNotes_CreatesMissingWorkspaceDir(t *testing.T) {
	setupMemoryDir(t)
	ws := filepath.Join(t.TempDir(), "nested", "workspace")
	store.SetWorkspaceDir(ws)

	m := New()
	require.NoError(t, m.SetNotes("pool1", "first"))
	require.NoError(t, m.SetNotes("pool1", "replaced"))

	data, err := os.ReadFile(filepath.Join(ws, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "replaced", string(data))
}

func TestSetNotes_ErrorWhenDirCannotBeCreated(t *testing.T) {
	setupWorkspaceUnderFile(t)

	err := New().SetNotes("pool1", "content")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating notes dir")
}

func TestSetNotes_ErrorWhenPathIsDirectory(t *testing.T) {
	setupNotesPathAsDir(t)

	require.Error(t, New().SetNotes("pool1", "content"))
	info, err := os.Stat(store.NotesPath("pool1"))
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "notes path should be left untouched")
}

func TestAppendNote_ErrorWhenPathIsDirectory(t *testing.T) {
	setupNotesPathAsDir(t)

	err := New().AppendNote("pool1", "note")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading notes for pool pool1")
}

func TestAppendNote_ErrorWhenDirCannotBeCreated(t *testing.T) {
	setupWorkspaceUnderFile(t)

	// Unix reports ENOTDIR from the read; Windows reports the path as missing
	// and fails at directory creation instead. Either way nothing is written.
	require.Error(t, New().AppendNote("pool1", "note"))
	_, err := os.Stat(store.NotesPath("pool1"))
	assert.Error(t, err)
}

func TestAppendNote_ErrorWhenWorkspaceIsDanglingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	setupMemoryDir(t)
	// A dangling symlink reads as a missing notes file, but MkdirAll cannot
	// create a directory where the link already sits.
	ws := filepath.Join(t.TempDir(), "workspace")
	require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "missing"), ws))
	store.SetWorkspaceDir(ws)

	err := New().AppendNote("pool1", "note")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating notes dir")
	_, statErr := os.Stat(store.NotesPath("pool1"))
	assert.True(t, os.IsNotExist(statErr), "nothing should be written")
}

func TestAppendNote_ExistingContent(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		note     string
		want     string
	}{
		{"without trailing newline", "- one", "two", "- one\n- two\n"},
		{"with trailing newline", "- one\n", "two", "- one\n- two\n"},
		{"with several trailing newlines", "- one\n\n\n", "two", "- one\n- two\n"},
		{"note is trimmed", "- one", "  two \n", "- one\n- two\n"},
		{"comments are kept", "<!-- hint -->\n- one\n", "two", "<!-- hint -->\n- one\n- two\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupMemoryDir(t)
			m := New()
			require.NoError(t, os.WriteFile(store.NotesPath("pool1"), []byte(tt.existing), 0o600))

			require.NoError(t, m.AppendNote("pool1", tt.note))

			data, err := os.ReadFile(store.NotesPath("pool1"))
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(data))
		})
	}
}

func TestAppendNote_EmptyFile(t *testing.T) {
	setupMemoryDir(t)
	require.NoError(t, os.WriteFile(store.NotesPath("pool1"), []byte("\n\n"), 0o600))

	require.NoError(t, New().AppendNote("pool1", "only"))

	data, err := os.ReadFile(store.NotesPath("pool1"))
	require.NoError(t, err)
	assert.Equal(t, "- only\n", string(data))
}
