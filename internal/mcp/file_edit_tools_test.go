package mcp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
)

// skipUnlessPermissionsEnforced skips tests that rely on POSIX permission bits
// denying access, which Windows ignores and root bypasses.
func skipUnlessPermissionsEnforced(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses permission bits")
	}
}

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
	skipUnlessPermissionsEnforced(t)
	_, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./sandbox/**"})
	path := filepath.Join(workspace, "sandbox", "secret.txt")
	writeTestFile(t, path, "a\n")
	require.NoError(t, os.Chmod(path, 0o000))
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	_, _, err := applyFileEdits(ctx, "./sandbox/secret.txt", []fileEditOp{{OldString: "a", NewString: "b"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading file:")
	assert.ErrorIs(t, err, os.ErrPermission)
}

func TestApplyFileEdits_WriteFailureLeavesFileUnchanged(t *testing.T) {
	skipUnlessPermissionsEnforced(t)
	_, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./sandbox/**"})
	dir := filepath.Join(workspace, "sandbox", "ro")
	path := filepath.Join(dir, "file.txt")
	writeTestFile(t, path, "alpha\n")
	require.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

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
