package filesystem

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(name), 0o600))
	}
}

func allows(t *testing.T, policy *Policy, path, workspace string) bool {
	t.Helper()
	resolved, err := ResolvePath(path, workspace)
	require.NoError(t, err)
	return policy.Allows(resolved)
}

func TestDenyRulesCoverOtherLetterCase(t *testing.T) {
	workspace := t.TempDir()
	writeFiles(t, workspace, ".env", "secrets/key.txt", "secrets/open.txt", "sub/Token", "caf\u00e9/key.txt")
	if !ignoresCase(filepath.Join(workspace, ".env")) {
		t.Skip("case-sensitive filesystem")
	}
	policy, err := NewPolicy([]string{
		"./**", "!./.env", "!./SECRETS/**", "./secrets/open.txt", "!./**/token", "!./new.key", "!./caf\u00e9/**",
	}, workspace)
	require.NoError(t, err)

	for _, path := range []string{
		".env", ".ENV", "secrets/key.txt", "Secrets/KEY.txt",
		"sub/Token", "sub/TOKEN", // the rule's glob spells it differently from the disk
		"new.key", "New.Key", "missing/Token", // not on disk yet
	} {
		assert.False(t, allows(t, policy, path, workspace), path)
	}
	assert.True(t, allows(t, policy, "Secrets/Open.txt", workspace), "a later allow rule still applies")
	assert.True(t, allows(t, policy, "Sub/readme.md", workspace))

	// The decomposed spelling names the same directory on APFS.
	if _, err := os.Stat(filepath.Join(workspace, "cafe\u0301")); err == nil {
		assert.False(t, allows(t, policy, "cafe\u0301/key.txt", workspace))
	}
}

func TestDenyRulesKeepLetterCaseOnCaseSensitiveFilesystem(t *testing.T) {
	workspace := t.TempDir()
	writeFiles(t, workspace, ".env")
	if ignoresCase(filepath.Join(workspace, ".env")) {
		t.Skip("case-insensitive filesystem")
	}
	writeFiles(t, workspace, ".ENV")
	policy, err := NewPolicy([]string{"./**", "!./.env"}, workspace)
	require.NoError(t, err)
	assert.False(t, allows(t, policy, ".env", workspace))
	assert.True(t, allows(t, policy, ".ENV", workspace))
}

func TestOnDiskNamePrefersCaseVariantOverHardLink(t *testing.T) {
	workspace := t.TempDir()
	writeFiles(t, workspace, "key.txt")
	if !ignoresCase(filepath.Join(workspace, "key.txt")) {
		t.Skip("case-sensitive filesystem")
	}
	if err := os.Link(filepath.Join(workspace, "key.txt"), filepath.Join(workspace, "alias")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	assert.Equal(t, "key.txt", onDiskName(filepath.Join(workspace, "KEY.TXT")))
	assert.Equal(t, "alias", onDiskName(filepath.Join(workspace, "alias")))
	assert.Equal(t, "missing", onDiskName(filepath.Join(workspace, "missing")))
	assert.Equal(t, "x", onDiskName(filepath.Join(workspace, "nodir", "x")))
}
