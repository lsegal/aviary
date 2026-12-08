package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
)

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, want, string(data))
}

func TestFileCopyAndMoveFollowTheReadBeforeOverwriteRule(t *testing.T) {
	for _, tool := range []string{"file_copy", "file_move"} {
		t.Run(tool, func(t *testing.T) {
			d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
			guarded := agent.WithWriteGuard(ctx)
			src, keep := filepath.Join(workspace, "src.txt"), filepath.Join(workspace, "keep.txt")
			writeTestFile(t, src, "new")
			writeTestFile(t, keep, "original")
			args := map[string]any{"source": "src.txt", "destination": "keep.txt"}

			assert.Contains(t, toolText(guarded, t, d, tool, args), "refusing to overwrite")
			assertFileContent(t, keep, "original")
			assertFileContent(t, src, "new")

			toolText(guarded, t, d, "file_read", map[string]any{"path": "keep.txt"})
			assert.Contains(t, toolText(guarded, t, d, tool, args), "replaced the existing file")
			assertFileContent(t, keep, "new")

			// A new destination needs no read and is not reported as replaced.
			out := toolText(guarded, t, d, tool, map[string]any{"source": "keep.txt", "destination": "sub/fresh.txt"})
			assert.Contains(t, out, "file "+map[string]string{"file_copy": "copied", "file_move": "moved"}[tool])
			assert.NotContains(t, out, "replaced")
			assertFileContent(t, filepath.Join(workspace, "sub", "fresh.txt"), "new")
		})
	}
}

func TestFileCopyAndMoveRefuseDirectoriesAndSameFile(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	a := filepath.Join(workspace, "a.txt")
	writeTestFile(t, a, "a")
	require.NoError(t, os.Mkdir(filepath.Join(workspace, "dir"), 0o755))

	for _, tool := range []string{"file_copy", "file_move"} {
		assert.Contains(t, toolText(ctx, t, d, tool, map[string]any{"source": "a.txt", "destination": "dir"}), "destination is a directory")
		assert.Contains(t, toolText(ctx, t, d, tool, map[string]any{"source": "a.txt", "destination": "a.txt"}), "same file")
	}
	symlinkOrSkip(t, "a.txt", filepath.Join(workspace, "in.txt"))
	for _, tool := range []string{"file_copy", "file_move"} {
		assert.Contains(t, toolText(ctx, t, d, tool, map[string]any{"source": "in.txt", "destination": "a.txt"}), "same file")
	}
	assertFileContent(t, a, "a")
}

func TestFileMoveChangesLetterCaseWithoutARead(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	writeTestFile(t, filepath.Join(workspace, "readme.md"), "x")
	if resolved, err := filepath.EvalSymlinks(filepath.Join(workspace, "README.md")); err == nil && filepath.Base(resolved) == "readme.md" {
		t.Skip("paths resolve to their on-disk case here")
	}

	out := toolText(agent.WithWriteGuard(ctx), t, d, "file_move", map[string]any{"source": "readme.md", "destination": "README.md"})
	assert.Contains(t, out, "file moved")
	assert.NotContains(t, out, "replaced")
	matches, err := filepath.Glob(filepath.Join(workspace, "README*"))
	require.NoError(t, err)
	assert.Len(t, matches, 1)
}

func TestFileMoveMissingSourceCreatesNoDirectories(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	require.NoError(t, os.MkdirAll(workspace, 0o755))
	assert.Contains(t, toolText(ctx, t, d, "file_move", map[string]any{"source": "missing.txt", "destination": "new/deep/x.txt"}), "moving file")
	assert.NoDirExists(t, filepath.Join(workspace, "new"))
}

func TestFileMoveAndDeleteActOnTheLink(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	a := filepath.Join(workspace, "a.txt")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeTestFile(t, a, "a")
	writeTestFile(t, outside, "outside")
	symlinkOrSkip(t, "a.txt", filepath.Join(workspace, "in.txt"))
	symlinkOrSkip(t, outside, filepath.Join(workspace, "out.txt"))
	symlinkOrSkip(t, "gone.txt", filepath.Join(workspace, "dangling.txt"))

	moved := filepath.Join(workspace, "moved.txt")
	assert.Contains(t, toolText(ctx, t, d, "file_move", map[string]any{"source": "in.txt", "destination": "moved.txt"}), "file moved")
	target, err := os.Readlink(moved)
	require.NoError(t, err)
	assert.Equal(t, "a.txt", target)
	assertFileContent(t, a, "a")

	for _, link := range []string{"moved.txt", "out.txt", "dangling.txt"} {
		assert.Contains(t, toolText(ctx, t, d, "file_delete", map[string]any{"path": link}), "file deleted")
		_, err := os.Lstat(filepath.Join(workspace, link))
		assert.ErrorIs(t, err, os.ErrNotExist)
	}
	assertFileContent(t, a, "a")
	assertFileContent(t, outside, "outside")
}

func TestFileMoveAndDeleteCheckTheAllowlistForLinks(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**", "!./locked/**", "!./secret.txt"})
	locked := filepath.Join(workspace, "locked")
	require.NoError(t, os.MkdirAll(locked, 0o755))
	writeTestFile(t, filepath.Join(workspace, "a.txt"), "a")
	writeTestFile(t, filepath.Join(workspace, "real.txt"), "secret")
	symlinkOrSkip(t, filepath.Join(workspace, "a.txt"), filepath.Join(locked, "link.txt"))
	// The deny rule for secret.txt resolves to real.txt, so removing the link
	// would leave real.txt readable.
	symlinkOrSkip(t, "real.txt", filepath.Join(workspace, "secret.txt"))

	for _, link := range []string{"locked/link.txt", "secret.txt"} {
		assert.Contains(t, toolText(ctx, t, d, "file_delete", map[string]any{"path": link}), "delete refused by Aviary")
		assert.Contains(t, toolText(ctx, t, d, "file_move", map[string]any{"source": link, "destination": "x.txt"}), "move source refused by Aviary")
		_, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(link)))
		assert.NoError(t, err)
	}
}

func TestFileDeleteRefusesDirectories(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./**"})
	empty := filepath.Join(workspace, "empty")
	require.NoError(t, os.MkdirAll(empty, 0o755))
	assert.Contains(t, toolText(ctx, t, d, "file_delete", map[string]any{"path": "empty"}), "path is a directory")
	assert.DirExists(t, empty)
}
