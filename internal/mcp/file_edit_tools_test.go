package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/testenv"
)

func TestApplyFileEdits_RefusesMissingPathAndDirectory(t *testing.T) {
	_, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./sandbox/**"})
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "sandbox", "dir"), 0o755))
	edit := []fileEditOp{{OldString: "a", NewString: "b"}}

	_, _, err := applyFileEdits(ctx, "./sandbox/missing.txt", edit)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading file metadata")
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.NoFileExists(t, filepath.Join(workspace, "sandbox", "missing.txt"), "a failed edit must not create the file")

	_, _, err = applyFileEdits(ctx, "./sandbox/dir", edit)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "path is a directory")
}

func TestApplyFileEdits_ReportsUnreadableFile(t *testing.T) {
	testenv.SkipUnlessPermissionsEnforced(t)
	_, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./sandbox/**"})
	path := filepath.Join(workspace, "sandbox", "secret.txt")
	writeTestFile(t, path, "a\n")
	testenv.Chmod(t, 0o000, path)

	_, _, err := applyFileEdits(ctx, "./sandbox/secret.txt", []fileEditOp{{OldString: "a", NewString: "b"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading file:")
	assert.ErrorIs(t, err, os.ErrPermission)
}

func TestApplyFileEdits_WriteFailureLeavesFileUnchanged(t *testing.T) {
	testenv.SkipUnlessPermissionsEnforced(t)
	_, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./sandbox/**"})
	dir := filepath.Join(workspace, "sandbox", "ro")
	path := filepath.Join(dir, "file.txt")
	writeTestFile(t, path, "alpha\n")
	testenv.Chmod(t, 0o555, dir)

	_, _, err := applyFileEdits(ctx, "./sandbox/ro/file.txt", []fileEditOp{{OldString: "alpha", NewString: "beta"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating temporary file")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "alpha\n", string(data))
}

func TestWriteFileAtomic_FailsWhenParentIsAFile(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "notadir")
	require.NoError(t, os.WriteFile(parent, []byte("x"), 0o644))

	err := writeFileAtomic(filepath.Join(parent, "child.txt"), []byte("data"), 0o644)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating parent directories")

	data, err := os.ReadFile(parent)
	require.NoError(t, err)
	assert.Equal(t, "x", string(data))
}

func TestWriteFileAtomic_FailsWhenRenamingOntoDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	require.NoError(t, os.MkdirAll(filepath.Join(target, "inner"), 0o755))

	err := writeFileAtomic(target, []byte("data"), 0o644)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "replacing file")

	info, err := os.Stat(target)
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "the directory must survive the failed replace")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "the temporary file must be cleaned up")
	assert.Equal(t, "target", entries[0].Name())
}

func TestWriteFileAtomic_CreatesParentsAndSetsMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "file.txt")
	require.NoError(t, writeFileAtomic(path, []byte("hello"), 0o600))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(data))
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestUnifiedDiff_TruncatesLargeDiffs(t *testing.T) {
	var before, after strings.Builder
	for i := 0; i < 4000; i++ {
		before.WriteString("old line with some padding text\n")
		after.WriteString("new line with some padding text\n")
	}

	diff := unifiedDiff("dir/file.txt", before.String(), after.String())
	assert.LessOrEqual(t, len(diff), maxDiffBytes+64)
	assert.True(t, strings.HasPrefix(diff, "--- a/dir/file.txt\n+++ b/dir/file.txt\n"), diff[:80])

	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	trailer := lines[len(lines)-1]
	assert.Regexp(t, `^\.\.\. diff truncated \(\d+ bytes total\)$`, trailer)
	body := strings.TrimSuffix(diff, trailer+"\n")
	assert.True(t, strings.HasSuffix(body, "\n"), "truncation must cut at a line boundary")
	assert.LessOrEqual(t, len(body), maxDiffBytes)
}

func TestUnifiedDiff_SmallDiffIsNotTruncated(t *testing.T) {
	diff := unifiedDiff("f.txt", "a\r\nb\r\n", "a\r\nc\r\n")
	assert.NotContains(t, diff, "truncated")
	assert.NotContains(t, diff, "\r")
	assert.Contains(t, diff, "-b\n")
	assert.Contains(t, diff, "+c\n")
}

func TestFileReadSessionKey(t *testing.T) {
	ctx := context.Background()
	assert.Equal(t, "agent:", fileReadSessionKey(ctx))
	assert.Equal(t, "agent:bot", fileReadSessionKey(agent.WithSessionAgentID(ctx, "bot")))
	assert.Equal(t, "session:s1", fileReadSessionKey(agent.WithSessionAgentID(agent.WithSessionID(ctx, "s1"), "bot")))
}

func TestFileReadTracker_RecordIgnoresMissingPathAndKeysByAgent(t *testing.T) {
	tracker := &fileReadTracker{reads: map[string]map[string]time.Time{}}
	ctx := agent.WithSessionAgentID(context.Background(), "bot")

	tracker.record(ctx, filepath.Join(t.TempDir(), "missing.txt"))
	assert.Empty(t, tracker.reads, "a path that cannot be stat'd must not be recorded")

	path := filepath.Join(t.TempDir(), "seen.txt")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	info, err := os.Stat(path)
	require.NoError(t, err)
	tracker.record(ctx, path)
	require.Contains(t, tracker.reads, "agent:bot")
	assert.True(t, tracker.reads["agent:bot"][path].Equal(info.ModTime()))

	guarded := agent.WithWriteGuard(ctx)
	assert.NoError(t, tracker.checkOverwrite(guarded, path))
}

// failingTempFile wraps a real temporary file and fails Write or Close on demand.
type failingTempFile struct {
	*os.File
	writeErr error
	closeErr error
}

func (f *failingTempFile) Write(b []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.File.Write(b)
}

func (f *failingTempFile) Close() error {
	err := f.File.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	return err
}

func stubAtomicTemp(t *testing.T, writeErr, closeErr error) {
	t.Helper()
	orig := createAtomicTemp
	t.Cleanup(func() { createAtomicTemp = orig })
	createAtomicTemp = func(dir, pattern string) (atomicTempFile, error) {
		f, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return nil, err
		}
		return &failingTempFile{File: f, writeErr: writeErr, closeErr: closeErr}, nil
	}
}

// assertAtomicWriteFailed checks that a failed writeFileAtomic left the original
// file intact and removed its temporary file.
func assertAtomicWriteFailed(t *testing.T, dir, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "original", string(data))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "the temporary file must be cleaned up")
	assert.Equal(t, filepath.Base(path), entries[0].Name())
}

func TestWriteFileAtomic_ReportsTempFileFailures(t *testing.T) {
	diskFull := errors.New("disk full")
	tests := []struct {
		name     string
		writeErr error
		closeErr error
		chmodErr error
		want     string
	}{
		{name: "write", writeErr: diskFull, want: "writing file: disk full"},
		{name: "close", closeErr: diskFull, want: "writing file: disk full"},
		{name: "chmod", chmodErr: diskFull, want: "setting file mode: disk full"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "file.txt")
			require.NoError(t, os.WriteFile(path, []byte("original"), 0o644))
			stubAtomicTemp(t, tt.writeErr, tt.closeErr)
			if tt.chmodErr != nil {
				orig := chmodFile
				t.Cleanup(func() { chmodFile = orig })
				chmodFile = func(string, os.FileMode) error { return tt.chmodErr }
			}

			err := writeFileAtomic(path, []byte("replacement"), 0o644)
			require.Error(t, err)
			assert.EqualError(t, err, tt.want)
			assert.ErrorIs(t, err, diskFull)
			assertAtomicWriteFailed(t, dir, path)
		})
	}
}
