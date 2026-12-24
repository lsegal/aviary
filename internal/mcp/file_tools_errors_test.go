package mcp

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
)

// skipUnlessPermissionsEnforced skips tests that rely on Unix permission bits,
// which Windows ignores and root bypasses.
func skipUnlessPermissionsEnforced(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses permission bits")
	}
}

// chmodForTest changes path's mode and restores a writable mode on cleanup so
// t.TempDir can remove it.
func chmodForTest(t *testing.T, path string, mode os.FileMode, restore os.FileMode) {
	t.Helper()
	require.NoError(t, os.Chmod(path, mode))
	t.Cleanup(func() { _ = os.Chmod(path, restore) })
}

func TestFileReadAndCopyReportUnreadableFiles(t *testing.T) {
	skipUnlessPermissionsEnforced(t)
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	locked := filepath.Join(workspace, "locked.txt")
	writeTestFile(t, locked, "secret")
	chmodForTest(t, locked, 0, 0o644)

	assert.Contains(t, toolText(ctx, t, d, "file_read", map[string]any{"path": "locked.txt"}), "reading file:")
	assert.Contains(t, toolText(ctx, t, d, "file_copy", map[string]any{"source": "locked.txt", "destination": "copy.txt"}), "reading source file:")
	assert.NoFileExists(t, filepath.Join(workspace, "copy.txt"))
}

func TestFileWriteReportsAParentThatIsAFile(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	writeTestFile(t, filepath.Join(workspace, "plain.txt"), "plain")

	out := toolText(ctx, t, d, "file_write", map[string]any{"path": "plain.txt/child.txt", "content": "x"})
	assert.Contains(t, out, "creating parent directories")
	assertFileContent(t, filepath.Join(workspace, "plain.txt"), "plain")
}

func TestFileDeleteAndMoveReportAReadOnlyDirectory(t *testing.T) {
	skipUnlessPermissionsEnforced(t)
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	frozen := filepath.Join(workspace, "frozen")
	require.NoError(t, os.MkdirAll(frozen, 0o755))
	inside := filepath.Join(frozen, "a.txt")
	writeTestFile(t, inside, "a")
	writeTestFile(t, filepath.Join(workspace, "b.txt"), "b")
	chmodForTest(t, frozen, 0o555, 0o755)

	assert.Contains(t, toolText(ctx, t, d, "file_delete", map[string]any{"path": "frozen/a.txt"}), "deleting file:")
	assertFileContent(t, inside, "a")

	assert.Contains(t, toolText(ctx, t, d, "file_move", map[string]any{"source": "b.txt", "destination": "frozen/b.txt"}), "moving file:")
	assertFileContent(t, filepath.Join(workspace, "b.txt"), "b")
	assert.NoFileExists(t, filepath.Join(frozen, "b.txt"))
}

func TestFileToolsReportUnresolvablePaths(t *testing.T) {
	t.Run("path through a symlink loop", func(t *testing.T) {
		d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
		require.NoError(t, os.MkdirAll(workspace, 0o755))
		symlinkOrSkip(t, "loop", filepath.Join(workspace, "loop"))

		assert.Contains(t, toolText(ctx, t, d, "file_read", map[string]any{"path": "loop/x.txt"}), "resolving symlinks")
	})

	t.Run("allowlist rule through a symlink loop", func(t *testing.T) {
		d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./loop/**"})
		require.NoError(t, os.MkdirAll(workspace, 0o755))
		symlinkOrSkip(t, "loop", filepath.Join(workspace, "loop"))

		assert.Contains(t, toolText(ctx, t, d, "file_read", map[string]any{"path": "a.txt"}), "invalid allowlist rule")
	})

	t.Run("granted directory through a symlink loop", func(t *testing.T) {
		d, ctx, _ := setupMCPWithFilesystemAgent(t, []string{"./**"})
		dir := t.TempDir()
		loop := filepath.Join(dir, "loop")
		symlinkOrSkip(t, "loop", loop)

		out := toolText(agent.WithFilesystemGrant(ctx, loop), t, d, "file_read", map[string]any{"path": "a.txt"})
		assert.Contains(t, out, "invalid allowlist rule")
	})
}
