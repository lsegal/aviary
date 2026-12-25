package mcp

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileGlob_RejectsMissingPatternAndPath(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	writeTestFile(t, filepath.Join(workspace, "repo", "a.txt"), "a\n")

	_, err := d.CallTool(ctx, "file_glob", map[string]any{"pattern": "  ", "path": "./repo"})
	assert.Contains(t, requireToolErrorText(t, err), "pattern is required")

	_, err = d.CallTool(ctx, "file_glob", map[string]any{"pattern": "*", "path": "./repo/missing"})
	assert.Contains(t, requireToolErrorText(t, err), "reading glob path")
}

func TestFileGlob_TruncatesAtResultCap(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	dir := filepath.Join(workspace, "repo")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for i := 0; i <= maxGlobResults; i++ {
		require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%04d.txt", i)), nil, 0o644))
	}

	out, err := d.CallTool(ctx, "file_glob", map[string]any{"pattern": "*.txt", "path": "./repo"})
	require.NoError(t, err)
	res := decodeToolJSON(t, out)
	assert.Equal(t, true, res["truncated"])
	assert.Len(t, res["files"], maxGlobResults)
}

func TestFileGrep_RejectsMissingPatternAndPath(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	writeTestFile(t, filepath.Join(workspace, "repo", "a.txt"), "a\n")

	_, err := d.CallTool(ctx, "file_grep", map[string]any{"pattern": "", "path": "./repo"})
	assert.Contains(t, requireToolErrorText(t, err), "pattern is required")

	_, err = d.CallTool(ctx, "file_grep", map[string]any{"pattern": "a", "path": "./repo/missing"})
	assert.Contains(t, requireToolErrorText(t, err), "reading grep path")
}

func TestFileGrep_LimitAppliesPerFileInFilesAndCountModes(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeTestFile(t, filepath.Join(workspace, "repo", name), "hit\nhit\n")
	}

	out, err := d.CallTool(ctx, "file_grep", map[string]any{"pattern": "hit", "path": "./repo", "mode": "files", "limit": 2})
	require.NoError(t, err)
	res := decodeToolJSON(t, out)
	assert.Equal(t, true, res["truncated"])
	assert.Equal(t, []any{"a.txt", "b.txt"}, res["files"])

	out, err = d.CallTool(ctx, "file_grep", map[string]any{"pattern": "hit", "path": "./repo", "mode": " COUNT ", "limit": 1})
	require.NoError(t, err)
	res = decodeToolJSON(t, out)
	assert.Equal(t, "count", res["mode"])
	assert.Equal(t, true, res["truncated"])
	assert.Equal(t, []any{map[string]any{"file": "a.txt", "count": float64(2)}}, res["counts"])

	out, err = d.CallTool(ctx, "file_grep", map[string]any{"pattern": "hit", "path": "./repo", "mode": "files", "limit": 10})
	require.NoError(t, err)
	res = decodeToolJSON(t, out)
	assert.Equal(t, false, res["truncated"])
	assert.Equal(t, []any{"a.txt", "b.txt", "c.txt"}, res["files"])
}

func TestFileGrep_SkipsBinaryInvalidAndOversizedFiles(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	dir := filepath.Join(workspace, "repo")
	writeTestFile(t, filepath.Join(dir, "text.txt"), "MARKER text\r\n")
	writeTestFile(t, filepath.Join(dir, "binary.bin"), "MARKER\x00binary\n")
	writeTestFile(t, filepath.Join(dir, "latin1.txt"), "MARKER \xff\xfe\n")
	big := filepath.Join(dir, "big.txt")
	writeTestFile(t, big, "MARKER big\n")
	require.NoError(t, os.Truncate(big, maxGrepFileBytes+1))

	out, err := d.CallTool(ctx, "file_grep", map[string]any{"pattern": "MARKER", "path": "./repo"})
	require.NoError(t, err)
	matches := decodeToolJSON(t, out)["matches"].([]any)
	require.Len(t, matches, 1)
	match := matches[0].(map[string]any)
	assert.Equal(t, "text.txt", match["file"])
	assert.Equal(t, "MARKER text", match["text"], "trailing CR is trimmed")
}

func TestGrepFile_ReportsStatErrorsAndSkipsNonText(t *testing.T) {
	dir := t.TempDir()
	re := regexp.MustCompile("x")

	_, err := grepFile(filepath.Join(dir, "missing.txt"), "missing.txt", re, 0)
	require.ErrorIs(t, err, os.ErrNotExist)

	big := filepath.Join(dir, "big.txt")
	writeTestFile(t, big, "x\n")
	require.NoError(t, os.Truncate(big, maxGrepFileBytes+1))
	got, err := grepFile(big, "big.txt", re, 0)
	require.NoError(t, err)
	assert.Empty(t, got)

	bin := filepath.Join(dir, "bin")
	writeTestFile(t, bin, "x\x00")
	got, err = grepFile(bin, "bin", re, 0)
	require.NoError(t, err)
	assert.Empty(t, got)

	text := filepath.Join(dir, "text.txt")
	writeTestFile(t, text, "a\nxx\nb\nc\n")
	got, err = grepFile(text, "text.txt", re, 5)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, grepMatch{File: "text.txt", Line: 2, Text: "xx", Before: []string{"a"}, After: []string{"b", "c"}, Matches: 2}, got[0])
}

// unreadableSearchRoot creates a directory under workspace that the walk
// cannot list. It skips the test where permissions cannot block reads.
func unreadableSearchRoot(t *testing.T, workspace string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not block listing on Windows or as root")
	}
	dir := filepath.Join(workspace, "repo", "locked")
	writeTestFile(t, filepath.Join(dir, "a.txt"), "hit\n")
	require.NoError(t, os.Chmod(dir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func TestFileGlob_ReportsUnreadableRoot(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	unreadableSearchRoot(t, workspace)

	_, err := d.CallTool(ctx, "file_glob", map[string]any{"pattern": "*.txt", "path": "./repo/locked"})
	msg := requireToolErrorText(t, err)
	assert.Contains(t, msg, "walking ")
	assert.Contains(t, msg, "permission denied")
}

func TestFileGrep_ReportsUnreadableRoot(t *testing.T) {
	d, ctx, workspace := setupMCPWithFilesystemAgent(t, []string{"./repo/**"})
	unreadableSearchRoot(t, workspace)

	_, err := d.CallTool(ctx, "file_grep", map[string]any{"pattern": "hit", "path": "./repo/locked"})
	msg := requireToolErrorText(t, err)
	assert.Contains(t, msg, "searching ")
	assert.Contains(t, msg, "permission denied")
}

func TestGrepFile_ReportsReadAndScanErrors(t *testing.T) {
	dir := t.TempDir()
	re := regexp.MustCompile("x")

	got, err := grepFile(dir, "dir", re, 0)
	require.Error(t, err, "a directory stats but cannot be read")
	assert.Empty(t, got)

	long := filepath.Join(dir, "long.txt")
	writeTestFile(t, long, strings.Repeat("x", maxGrepFileBytes))
	got, err = grepFile(long, "long.txt", re, 0)
	require.ErrorIs(t, err, bufio.ErrTooLong, "a single line at the size cap exceeds the scanner token limit")
	assert.Empty(t, got)
}
