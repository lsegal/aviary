package filesystem

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPolicyOrderedRulesAndNegation(t *testing.T) {
	workspace := t.TempDir()

	policy, err := NewPolicy([]string{
		"./**",
		"!./secret/**",
		"./secret/allowed.txt",
	}, workspace)
	require.NoError(t, err)

	allowed, err := ResolvePath("./README.md", workspace)
	require.NoError(t, err)
	assert.True(t, policy.Allows(allowed))

	denied, err := ResolvePath("./secret/plan.md", workspace)
	require.NoError(t, err)
	assert.False(t, policy.Allows(denied))

	restored, err := ResolvePath("./secret/allowed.txt", workspace)
	require.NoError(t, err)
	assert.True(t, policy.Allows(restored))
}

func TestPolicySpecialPrefixes(t *testing.T) {
	dataDir := t.TempDir()
	workspace := t.TempDir()
	store.SetDataDir(dataDir)
	t.Cleanup(func() { store.SetDataDir("") })
	t.Setenv("AVIARY_CONFIG_BASE_DIR", dataDir)

	policy, err := NewPolicy([]string{"~/**", "@/**", "!@/token"}, workspace)
	require.NoError(t, err)

	cfgFile, err := ResolvePath("@/notes/test.md", workspace)
	require.NoError(t, err)
	assert.True(t, policy.Allows(cfgFile))

	tokenFile, err := ResolvePath("@/token", workspace)
	require.NoError(t, err)
	assert.False(t, policy.Allows(tokenFile))

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	homeFile, err := ResolvePath(filepath.Join(home, "documents", "x.txt"), workspace)
	require.NoError(t, err)
	assert.True(t, policy.Allows(homeFile))
}

func TestResolvePathBlocksTraversalOutsideResolvedBase(t *testing.T) {
	workspace := t.TempDir()

	targetDir := t.TempDir()
	linkPath := filepath.Join(workspace, "linked")
	require.NoError(t, os.Symlink(targetDir, linkPath))

	resolved, err := ResolvePath("./linked/../linked/secret.txt", workspace)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(normalizePath(resolved), normalizePath(filepath.Join(filepath.Base(targetDir), "secret.txt"))))
	assert.NotContains(t, resolved, workspace)
}

func TestResolvePathRejectsDriveRelativePaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific path semantics")
	}
	_, err := ResolvePath(`C:temp\file.txt`, "")
	require.Error(t, err)
}

func TestPolicyCanonicalizesWorkspacePrefixBeforeMatching(t *testing.T) {
	realWorkspace := t.TempDir()
	linkRoot := t.TempDir()
	linkWorkspace := filepath.Join(linkRoot, "workspace-link")
	if err := os.Symlink(realWorkspace, linkWorkspace); err != nil {
		t.Skipf("symlink setup unavailable: %v", err)
	}

	policy, err := NewPolicy([]string{"./sandbox/**"}, linkWorkspace)
	require.NoError(t, err)

	resolved, err := ResolvePath("./sandbox/demo.txt", linkWorkspace)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(normalizePath(resolved), normalizePath(filepath.Join(filepath.Base(realWorkspace), "sandbox", "demo.txt"))))
	assert.True(t, policy.Allows(resolved))
}

func TestPolicyFromAgentNilSafe(t *testing.T) {
	policy, err := PolicyFromAgent(&config.AgentConfig{Name: "bot"}, "")
	require.NoError(t, err)
	allowed, err := ResolvePath(filepath.Join(t.TempDir(), "x.txt"), "")
	require.NoError(t, err)
	assert.False(t, policy.Allows(allowed))
}

func TestPolicyDecideNamesTheRule(t *testing.T) {
	workspace := t.TempDir()
	policy, err := NewPolicy([]string{"./**", "!./secret/**"}, workspace)
	require.NoError(t, err)

	denied, err := ResolvePath("./secret/plan.md", workspace)
	require.NoError(t, err)
	allowed, rule := policy.Decide(denied)
	assert.False(t, allowed)
	assert.Equal(t, "!./secret/**", rule)

	outside, err := ResolvePath(filepath.Join(t.TempDir(), "x"), workspace)
	require.NoError(t, err)
	allowed, rule = policy.Decide(outside)
	assert.False(t, allowed)
	assert.Empty(t, rule)
}

func TestExpandRulesForAnotherEnforcer(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "docs"), 0o700))
	rules, err := ExpandRules([]string{"./docs/**", "!./docs/secret.md", "./docs", "", "@/**"}, workspace)
	require.NoError(t, err)
	docs := filepath.Join(workspace, "docs")
	assert.Equal(t, []ExpandedRule{
		{Pattern: filepath.Join(docs, "**"), Dir: docs},
		{Pattern: filepath.Join(docs, "secret.md"), Dir: docs, Negated: true},
		{Pattern: docs, Dir: docs},
		{Pattern: filepath.Join(config.BaseDir(), "**"), Dir: config.BaseDir()},
	}, rules)
}

func TestGlobToRegex(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    string
		match   []string
		noMatch []string
	}{
		{"single star stays in segment", "/a/*.go", `^/a/[^/]*\.go$`, []string{"/a/x.go", "/a/.go"}, []string{"/a/b/x.go", "/a/x.gox"}},
		{"double star crosses segments", "/a/**", `^/a/.*$`, []string{"/a/b", "/a/b/c/d"}, []string{"/b/a"}},
		{"question mark is one char", "/a/?.txt", `^/a/[^/]\.txt$`, []string{"/a/x.txt"}, []string{"/a/xy.txt", "/a//.txt"}},
		{"character class kept", "/a/[bc].md", `^/a/[bc]\.md$`, []string{"/a/b.md", "/a/c.md"}, []string{"/a/d.md"}},
		{"unclosed bracket is literal", "/a/[b", `^/a/\[b$`, []string{"/a/[b"}, []string{"/a/b"}},
		{"regex metacharacters escaped", `/a/x.+()|{}^$\`, `^/a/x\.\+\(\)\|\{\}\^\$\\$`, []string{`/a/x.+()|{}^$\`}, []string{"/a/xx+()|{}^$"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := globToRegex(tt.pattern)
			assert.Equal(t, tt.want, got)
			re := regexp.MustCompile(got)
			for _, s := range tt.match {
				assert.True(t, re.MatchString(s), "expected %q to match %q", got, s)
			}
			for _, s := range tt.noMatch {
				assert.False(t, re.MatchString(s), "expected %q not to match %q", got, s)
			}
		})
	}
}

func TestSplitPathParts(t *testing.T) {
	sep := string(filepath.Separator)
	assert.Nil(t, splitPathParts(""))
	assert.Equal(t, []string{"a", "b"}, splitPathParts("a/b"))
	assert.Equal(t, []string{sep, "a", "b"}, splitPathParts(sep+"a"+sep+sep+"b"+sep))
	assert.Equal(t, []string{"a", "b", "c"}, splitPathParts(`a\b/c`))

	if runtime.GOOS != "windows" {
		return
	}
	assert.Equal(t, []string{"C:"}, splitPathParts("C:"))
	assert.Equal(t, []string{`C:\`, "a", "b"}, splitPathParts(`C:\a\b`))
	assert.Equal(t, []string{"C:", "a"}, splitPathParts(`C:a`))
	assert.Equal(t, []string{`\\host\share\`, "dir"}, splitPathParts(`\\host\share\dir`))
}

func TestJoinPathPartsRoundTrip(t *testing.T) {
	assert.Empty(t, joinPathParts(nil))
	path := filepath.Join(t.TempDir(), "a", "b")
	assert.Equal(t, path, joinPathParts(splitPathParts(path)))
}

func TestJoinBasePreservingGlob(t *testing.T) {
	base := filepath.Join(t.TempDir(), "base")
	assert.Equal(t, base, joinBasePreservingGlob(base, ""))
	assert.Equal(t, base, joinBasePreservingGlob(base, `/\/`))
	assert.Equal(t, filepath.Join(base, "sub", "*.go"), joinBasePreservingGlob(base, `/sub\*.go`))
	assert.Equal(t, filepath.Join(base, "**", "x?"), joinBasePreservingGlob(base, "**/x?"))
}

func TestNormalizePath(t *testing.T) {
	got := normalizePath(filepath.Join("Dir", "Sub", "..", "File.TXT"))
	if runtime.GOOS == "windows" {
		assert.Equal(t, "dir/file.txt", got)
	} else {
		assert.Equal(t, "Dir/File.TXT", got)
	}
}

func TestResolvePathErrors(t *testing.T) {
	workspace := t.TempDir()

	_, err := ResolvePath("   ", workspace)
	require.ErrorContains(t, err, "path is required")
}

func TestResolvePathTakesGlobCharactersLiterally(t *testing.T) {
	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	policy, err := NewPolicy([]string{"./app/**", "!./app/s/**"}, workspace)
	require.NoError(t, err)
	for _, name := range []string{"[slug]", "[...rest]", "[unclosed", "*", "what?"} {
		got, err := ResolvePath("app/"+name+"/page.tsx", workspace)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(realWorkspace, "app", name, "page.tsx"), got)
		assert.True(t, policy.Allows(got), name)
	}
}

func TestPolicyEscapedRuleNamesBracketedDirectory(t *testing.T) {
	workspace := t.TempDir()
	policy, err := NewPolicy([]string{"./app/[[]slug]/**", "!./app/[[]slug]/secret.txt"}, workspace)
	require.NoError(t, err)
	for path, want := range map[string]bool{
		"app/[slug]/page.tsx":   true,
		"app/[slug]/secret.txt": false,
		"app/s/page.tsx":        false,
		"app/[id]/page.tsx":     false,
	} {
		resolved, err := ResolvePath(path, workspace)
		require.NoError(t, err)
		assert.Equal(t, want, policy.Allows(resolved), path)
	}
	for path, want := range map[string]bool{"app": true, "app/[slug]": true, "app/s": false} {
		resolved, err := ResolvePath(path, workspace)
		require.NoError(t, err)
		assert.Equal(t, want, policy.MayAllowWithin(resolved), path)
	}
}

func TestPolicyBaseDirWithBracketsIsLiteral(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "[site]")
	docs := filepath.Join(workspace, "docs")
	require.NoError(t, os.MkdirAll(docs, 0o700))
	policy, err := NewPolicy([]string{"./**", "!./secret.txt"}, workspace)
	require.NoError(t, err)

	inside, err := ResolvePath("docs/a.md", workspace)
	require.NoError(t, err)
	assert.True(t, policy.Allows(inside))
	assert.True(t, policy.MayAllowWithin(filepath.Dir(inside)))
	secret, err := ResolvePath("secret.txt", workspace)
	require.NoError(t, err)
	assert.False(t, policy.Allows(secret))
	sibling, err := ResolvePath("s/a.md", parent)
	require.NoError(t, err)
	assert.False(t, policy.Allows(sibling), "the base directory is not a character class")

	rules, err := ExpandRules([]string{"./docs/**", "./docs"}, workspace)
	require.NoError(t, err)
	assert.Equal(t, []ExpandedRule{
		{Pattern: filepath.Join(EscapeGlob(docs), "**"), Dir: docs},
		{Pattern: EscapeGlob(docs), Dir: docs},
	}, rules)
}

func TestPolicyResolvesSymlinksInBracketedDirectories(t *testing.T) {
	workspace := t.TempDir()
	target := filepath.Join(workspace, "[real]")
	require.NoError(t, os.MkdirAll(target, 0o700))
	require.NoError(t, os.Mkdir(filepath.Join(workspace, "[app]"), 0o700))
	if err := os.Symlink(target, filepath.Join(workspace, "[app]", "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	policy, err := NewPolicy([]string{"./**", "!./[[]app]/link/**"}, workspace)
	require.NoError(t, err)
	for _, path := range []string{"[app]/link/key", "[real]/key"} {
		resolved, err := ResolvePath(path, workspace)
		require.NoError(t, err)
		assert.False(t, policy.Allows(resolved), path)
	}
}

func TestResolvePathRelativeAndNonexistent(t *testing.T) {
	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)

	got, err := ResolvePath("missing/dir/../file.txt", workspace)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(realWorkspace, "missing", "file.txt"), got)

	require.NoError(t, os.WriteFile(filepath.Join(workspace, "exists.txt"), nil, 0o600))
	got, err = ResolvePath("exists.txt", workspace)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(realWorkspace, "exists.txt"), got)
}

func TestResolvePathDefaultsToWorkspaceDir(t *testing.T) {
	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	store.SetWorkspaceDir(workspace)
	t.Cleanup(func() { store.SetWorkspaceDir("") })

	got, err := ResolvePath("notes.md", "")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(realWorkspace, "notes.md"), got)

	policy, err := NewPolicy([]string{"./*.md"}, "")
	require.NoError(t, err)
	assert.True(t, policy.Allows(got))
}

func TestResolvePathSymlinkLoopFails(t *testing.T) {
	workspace := t.TempDir()
	loop := filepath.Join(workspace, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Skipf("symlink setup unavailable: %v", err)
	}

	_, err := ResolvePath("./loop/file.txt", workspace)
	require.ErrorContains(t, err, "resolving symlinks")

	_, err = NewPolicy([]string{"./loop/**"}, workspace)
	require.ErrorContains(t, err, `invalid allowlist rule "./loop/**"`)

	_, err = NewPolicy([]string{"./loop"}, workspace)
	require.ErrorContains(t, err, `invalid allowlist rule "./loop"`)
}

func TestHomePrefixWithoutHomeDirFails(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "")
	if _, err := os.UserHomeDir(); err == nil {
		t.Skip("home directory still resolvable on this platform")
	}

	_, err := ResolvePath("~/notes.txt", t.TempDir())
	require.ErrorContains(t, err, "resolving home dir")

	_, err = NewPolicy([]string{"~/**"}, t.TempDir())
	require.ErrorContains(t, err, `invalid allowlist rule "~/**"`)

	_, err = ExpandRules([]string{"~/**"}, t.TempDir())
	require.ErrorContains(t, err, `invalid allowlist rule "~/**"`)
}

func TestNewPolicyRejectsInvalidCharacterClass(t *testing.T) {
	_, err := NewPolicy([]string{"./**", "./[z-a]"}, t.TempDir())
	require.ErrorContains(t, err, `compiling allowlist rule "./[z-a]"`)
}

func TestNewPolicySkipsBlankRulesAndTrimsNegation(t *testing.T) {
	workspace := t.TempDir()
	policy, err := NewPolicy([]string{"", "   ", "./**", "!   ./private/**"}, workspace)
	require.NoError(t, err)
	require.Len(t, policy.rules, 2)
	assert.True(t, policy.rules[1].negated)

	private, err := ResolvePath("./private/key", workspace)
	require.NoError(t, err)
	allowed, rule := policy.Decide(private)
	assert.False(t, allowed)
	assert.Equal(t, "!   ./private/**", rule)

	public, err := ResolvePath("./public/readme", workspace)
	require.NoError(t, err)
	allowed, rule = policy.Decide(public)
	assert.True(t, allowed)
	assert.Equal(t, "./**", rule)
}

func TestNilPolicyDeniesEverything(t *testing.T) {
	var policy *Policy
	allowed, rule := policy.Decide(t.TempDir())
	assert.False(t, allowed)
	assert.Empty(t, rule)
	assert.False(t, policy.Allows(t.TempDir()))
	assert.False(t, policy.MayAllowWithin(t.TempDir()))
}

func TestMayAllowWithin(t *testing.T) {
	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	policy, err := NewPolicy([]string{"./src/deep/*.go", "!./secret/**"}, workspace)
	require.NoError(t, err)

	assert.True(t, policy.MayAllowWithin(realWorkspace), "ancestor of an allowed pattern")
	assert.True(t, policy.MayAllowWithin(filepath.Join(realWorkspace, "src", "deep")), "directory a glob matches beneath")
	assert.False(t, policy.MayAllowWithin(filepath.Join(realWorkspace, "secret")), "negated rules never allow")
	assert.False(t, policy.MayAllowWithin(filepath.Join(realWorkspace, "other")))
}

func TestPolicyFromAgent(t *testing.T) {
	workspace := t.TempDir()
	inside, err := ResolvePath("./data/x.txt", workspace)
	require.NoError(t, err)

	for name, cfg := range map[string]*config.AgentConfig{
		"nil config":         nil,
		"nil filesystem":     {Permissions: &config.PermissionsConfig{}},
		"empty allowed list": {Permissions: &config.PermissionsConfig{Filesystem: &config.FilesystemPermissionsConfig{}}},
	} {
		t.Run(name, func(t *testing.T) {
			policy, err := PolicyFromAgent(cfg, workspace)
			require.NoError(t, err)
			assert.False(t, policy.Allows(inside))
		})
	}

	t.Run("allowed paths relative to agent dir", func(t *testing.T) {
		cfg := &config.AgentConfig{Permissions: &config.PermissionsConfig{
			Filesystem: &config.FilesystemPermissionsConfig{AllowedPaths: []string{"./data/**"}},
		}}
		policy, err := PolicyFromAgent(cfg, workspace)
		require.NoError(t, err)
		assert.True(t, policy.Allows(inside))
		outside, err := ResolvePath("./other/x.txt", workspace)
		require.NoError(t, err)
		assert.False(t, policy.Allows(outside))
	})

	t.Run("invalid rule", func(t *testing.T) {
		cfg := &config.AgentConfig{Permissions: &config.PermissionsConfig{
			Filesystem: &config.FilesystemPermissionsConfig{AllowedPaths: []string{"./[z-a]"}},
		}}
		_, err := PolicyFromAgent(cfg, workspace)
		require.Error(t, err)
	})
}

func TestDeniesWithin(t *testing.T) {
	var nilPolicy *Policy
	assert.Empty(t, nilPolicy.DeniesWithin(t.TempDir()))

	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)

	allowOnly, err := NewPolicy([]string{"./**", "./b/**"}, workspace)
	require.NoError(t, err)
	assert.Empty(t, allowOnly.DeniesWithin(realWorkspace), "allow rules never deny")

	policy, err := NewPolicy([]string{
		"./**",
		"!./a/bc/**",
		"  !./a/b/secret/**  ",
		"!./a/b/keys/*.pem",
	}, workspace)
	require.NoError(t, err)

	dirB := filepath.Join(realWorkspace, "a", "b")
	assert.Equal(t, "!./a/b/keys/*.pem", policy.DeniesWithin(dirB), "last matching deny rule wins")
	assert.Equal(t, "!./a/b/keys/*.pem", policy.DeniesWithin(dirB+string(filepath.Separator)), "trailing separator is ignored")
	assert.Equal(t, "!./a/b/secret/**", policy.DeniesWithin(filepath.Join(dirB, "secret")), "returned as written, trimmed")
	assert.Equal(t, "!./a/bc/**", policy.DeniesWithin(filepath.Join(realWorkspace, "a", "bc")))
	assert.Equal(t, "!./a/b/keys/*.pem", policy.DeniesWithin(filepath.Join(realWorkspace, "a")))
	assert.Empty(t, policy.DeniesWithin(filepath.Join(realWorkspace, "a", "b", "keys", "x")), "rule is not beneath the directory")
	assert.Empty(t, policy.DeniesWithin(filepath.Join(realWorkspace, "other")))

	sibling, err := NewPolicy([]string{"!./a/bc/**"}, workspace)
	require.NoError(t, err)
	assert.Empty(t, sibling.DeniesWithin(dirB), "a sibling sharing a name prefix is not beneath the directory")
}

func TestDeniesWithinEscapesGlobCharactersInDirectory(t *testing.T) {
	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	bracketed := filepath.Join(realWorkspace, "[slug]")
	require.NoError(t, os.MkdirAll(bracketed, 0o755))

	policy, err := NewPolicy([]string{"./**", "!" + EscapeGlob(filepath.Join(bracketed, "private")) + "/**"}, workspace)
	require.NoError(t, err)
	assert.NotEmpty(t, policy.DeniesWithin(bracketed))
	assert.Empty(t, policy.DeniesWithin(filepath.Join(realWorkspace, "s")), "the directory's brackets are literal, not a class")
}

func TestResolveLinkPath(t *testing.T) {
	workspace := t.TempDir()
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "file.txt"), []byte("x"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "dir"), 0o755))

	got, err := ResolveLinkPath("file.txt", workspace)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(realWorkspace, "file.txt"), got, "a regular file relative to baseDir")

	got, err = ResolveLinkPath(filepath.Join(workspace, "missing", "x.txt"), "")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(realWorkspace, "missing", "x.txt"), got, "a missing path keeps its missing parts")

	_, err = ResolveLinkPath("  ", workspace)
	require.ErrorContains(t, err, "path is required")

	if err := os.Symlink(filepath.Join(workspace, "file.txt"), filepath.Join(workspace, "file-link")); err != nil {
		t.Skipf("symlink setup unavailable: %v", err)
	}
	require.NoError(t, os.Symlink(filepath.Join(workspace, "dir"), filepath.Join(workspace, "dir-link")))
	require.NoError(t, os.Symlink(filepath.Join(workspace, "nowhere"), filepath.Join(workspace, "dangling")))

	for _, name := range []string{"file-link", "dir-link", "dangling"} {
		got, err := ResolveLinkPath("./"+name, workspace)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(realWorkspace, name), got, "%s resolves to the link itself", name)

		if name == "dangling" {
			_, err := ResolvePath("./"+name, workspace)
			require.Error(t, err, "ResolvePath cannot follow a dangling link")
			continue
		}
		target, err := ResolvePath("./"+name, workspace)
		require.NoError(t, err)
		assert.NotEqual(t, got, target, "ResolvePath follows %s", name)
	}

	require.NoError(t, os.Symlink(filepath.Join(workspace, "dir", "inner"), filepath.Join(workspace, "dir", "inner-link")))
	got, err = ResolveLinkPath(filepath.Join(workspace, "dir-link", "inner-link"), workspace)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(realWorkspace, "dir", "inner-link"), got, "a symlinked parent resolves to its target")
}

func TestResolveLinkPathThroughSymlinkLoopFails(t *testing.T) {
	workspace := t.TempDir()
	loop := filepath.Join(workspace, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Skipf("symlink setup unavailable: %v", err)
	}
	// child is not a link, so it resolves through its parent, which loops.
	_, err := ResolveLinkPath(filepath.Join(loop, "child"), workspace)
	require.ErrorContains(t, err, "resolving symlinks")
}

// fakeVolumes makes volumeName report a "C:" drive prefix on every host.
func fakeVolumes(t *testing.T) {
	t.Helper()
	old := volumeName
	t.Cleanup(func() { volumeName = old })
	volumeName = func(path string) string {
		if strings.HasPrefix(path, "C:") {
			return "C:"
		}
		return ""
	}
}

func TestSplitPathPartsWithVolume(t *testing.T) {
	fakeVolumes(t)
	sep := string(filepath.Separator)
	assert.Equal(t, []string{"C:"}, splitPathParts("C:"))
	assert.Equal(t, []string{"C:" + sep, "a", "b"}, splitPathParts("C:/a/b"))
	assert.Equal(t, []string{"C:", "a"}, splitPathParts("C:a"))
}

func TestExpandPathRejectsDriveRelativeVolume(t *testing.T) {
	fakeVolumes(t)
	_, err := ResolvePath("C:temp/file.txt", t.TempDir())
	require.ErrorContains(t, err, "drive-relative paths are not allowed: C:temp/file.txt")
	_, err = NewPolicy([]string{"C:*.txt"}, t.TempDir())
	require.ErrorContains(t, err, `invalid allowlist rule "C:*.txt"`)
}

func TestNormalizePathFoldsCaseOnWindows(t *testing.T) {
	old := goos
	t.Cleanup(func() { goos = old })
	goos = "windows"
	assert.Equal(t, "dir/file.txt", normalizePath(filepath.Join("Dir", "Sub", "..", "File.TXT")))
	goos = "linux"
	assert.Equal(t, "Dir/File.TXT", normalizePath(filepath.Join("Dir", "Sub", "..", "File.TXT")))
}

func TestResolvePathAbsoluteError(t *testing.T) {
	old := absPath
	t.Cleanup(func() { absPath = old })
	absPath = func(string) (string, error) { return "", os.ErrPermission }
	_, err := ResolvePath("file.txt", t.TempDir())
	require.ErrorIs(t, err, os.ErrPermission)
	require.ErrorContains(t, err, "resolving absolute path")
}

func TestResolvePathWithNoExistingAncestorFails(t *testing.T) {
	workspace := t.TempDir()
	link := filepath.Join(workspace, "link")
	symlinkErr := os.Symlink(filepath.Join(workspace, "target"), link)

	old := lstatAncestor
	t.Cleanup(func() { lstatAncestor = old })
	lstatAncestor = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }

	missing := filepath.Join(workspace, "missing")
	_, err := ResolvePath(missing, "")
	require.ErrorContains(t, err, "no existing ancestor for path "+missing)

	if symlinkErr != nil {
		t.Skipf("symlink setup unavailable: %v", symlinkErr)
	}
	// The link itself is found, but its parent directory cannot be resolved.
	_, err = ResolveLinkPath(link, "")
	require.ErrorContains(t, err, "no existing ancestor for path "+workspace)
}

func TestNegatedRuleFoldsCase(t *testing.T) {
	workspace, err := ResolvePath(t.TempDir(), "")
	require.NoError(t, err)
	policy, err := NewPolicy([]string{"!Secret/**"}, workspace)
	require.NoError(t, err)
	require.Len(t, policy.rules, 1)
	rule := policy.rules[0]
	require.NotNil(t, rule.folded)
	upper := normalizePath(filepath.Join(workspace, "SECRET", "x"))
	assert.True(t, rule.folded.MatchString(upper), "the folded matcher ignores case")
	assert.Equal(t, goos == "windows", rule.matcher.MatchString(upper), "the plain matcher keeps case except where paths are lowercased")
}
