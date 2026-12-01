package filesystem

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIgnoreMatcherRules(t *testing.T) {
	m := &IgnoreMatcher{}
	for _, line := range []string{"# comment", "", "*.log", "!keep.log", "/root-only.txt", "build/", "docs/**/*.tmp", `\#hash`} {
		m.AddPattern("", line)
	}
	m.AddPattern("sub", "local.txt")

	assert.True(t, m.Ignored("a.log", false))
	assert.True(t, m.Ignored("deep/b.log", false))
	assert.False(t, m.Ignored("keep.log", false))
	assert.True(t, m.Ignored("root-only.txt", false))
	assert.False(t, m.Ignored("nested/root-only.txt", false))
	assert.True(t, m.Ignored("build", true))
	assert.False(t, m.Ignored("build", false), "dir-only patterns skip files")
	assert.True(t, m.Ignored("docs/a/b/c.tmp", false))
	assert.True(t, m.Ignored("docs/c.tmp", false))
	assert.True(t, m.Ignored("#hash", false))
	assert.True(t, m.Ignored("sub/local.txt", false))
	assert.True(t, m.Ignored("sub/deeper/local.txt", false))
	assert.False(t, m.Ignored("local.txt", false), "nested rules only apply beneath their directory")
	assert.False(t, (*IgnoreMatcher)(nil).Ignored("x", false))
}

func TestWalkFilesHonorsGitignore(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		".gitignore":       "out/\n*.bak\n",
		"a.go":             "",
		"a.bak":            "",
		"out/gen.go":       "",
		"pkg/.gitignore":   "!keep.bak\n",
		"pkg/keep.bak":     "",
		"pkg/b.go":         "",
		".git/config":      "",
		"pkg/sub/deep.txt": "",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}

	collect := func(respect bool) []string {
		var got []string
		require.NoError(t, WalkFiles(root, respect, func(rel string, _ fs.DirEntry) error {
			got = append(got, rel)
			return nil
		}))
		return got
	}
	assert.Equal(t, []string{".gitignore", "a.go", "pkg/.gitignore", "pkg/b.go", "pkg/keep.bak", "pkg/sub/deep.txt"}, collect(true))
	assert.Equal(t, []string{".gitignore", "a.bak", "a.go", "out/gen.go", "pkg/.gitignore", "pkg/b.go", "pkg/keep.bak", "pkg/sub/deep.txt"}, collect(false))
}

func TestMatchGlob(t *testing.T) {
	assert.True(t, MatchGlob("*.go", "a/b/c.go"))
	assert.True(t, MatchGlob("**/*.go", "c.go"))
	assert.True(t, MatchGlob("**/*.go", "a/b/c.go"))
	assert.False(t, MatchGlob("src/*.go", "src/a/b.go"))
	assert.True(t, MatchGlob("src/**", "src/a/b.go"))
	assert.True(t, MatchGlob("*.{ts,vue}", "web/App.vue"))
	assert.True(t, MatchGlob("./a?.txt", "ab.txt"))
	assert.True(t, MatchGlob("", "anything"))
	assert.True(t, MatchGlob("[a-c].txt", "b.txt"))
}

func TestPolicyMayAllowWithin(t *testing.T) {
	base := t.TempDir()
	p, err := NewPolicy([]string{"./sandbox/*.txt"}, base)
	require.NoError(t, err)
	resolvedBase, err := filepath.EvalSymlinks(base)
	require.NoError(t, err)
	assert.True(t, p.MayAllowWithin(filepath.Join(resolvedBase, "sandbox")))
	assert.True(t, p.MayAllowWithin(resolvedBase))
	assert.False(t, p.MayAllowWithin(filepath.Join(resolvedBase, "other")))
	assert.False(t, (*Policy)(nil).MayAllowWithin(base))
}

func TestGitignoreGlobToRegex(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		want    string
		matches []string
		misses  []string
	}{
		{pattern: "**/foo", want: `(?:.*/)?foo`, matches: []string{"foo", "a/b/foo"}, misses: []string{"afoo"}},
		{pattern: "foo/**", want: `foo(?:/.*)?`, matches: []string{"foo", "foo/a/b"}, misses: []string{"foobar"}},
		{pattern: "a/**/b", want: `a/(?:.*/)?b`, matches: []string{"a/b", "a/x/y/b"}, misses: []string{"ab"}},
		{pattern: "a**b", want: `a.*b`, matches: []string{"ab", "a/x/b"}},
		{pattern: "*.go", want: `[^/]*\.go`, matches: []string{"main.go"}, misses: []string{"a/main.go"}},
		{pattern: "?.txt", want: `[^/]\.txt`, matches: []string{"a.txt"}, misses: []string{"ab.txt", "/.txt"}},
		{pattern: "[a-c].txt", want: `[a-c]\.txt`, matches: []string{"b.txt"}, misses: []string{"d.txt"}},
		{pattern: "[!a-c].txt", want: `[^a-c]\.txt`, matches: []string{"d.txt"}, misses: []string{"a.txt"}},
		{pattern: `[\]x`, want: `[\\]x`, matches: []string{`\x`}, misses: []string{"x"}},
		{pattern: "[abc", want: `\[abc`, matches: []string{"[abc"}, misses: []string{"a"}},
		{pattern: "*.{ts,vue}", want: `[^/]*\.(?:ts|vue)`, matches: []string{"a.ts", "b.vue"}, misses: []string{"c.js"}},
		{pattern: "{a,b", want: `\{a,b`, matches: []string{"{a,b"}, misses: []string{"a"}},
		{pattern: "a.b+c(d)$", want: `a\.b\+c\(d\)\$`, matches: []string{"a.b+c(d)$"}, misses: []string{"aXb+c(d)$"}},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			got := gitignoreGlobToRegex(tc.pattern)
			assert.Equal(t, tc.want, got)
			re := regexp.MustCompile("^" + got + "$")
			for _, s := range tc.matches {
				assert.True(t, re.MatchString(s), "%q should match %q", tc.pattern, s)
			}
			for _, s := range tc.misses {
				assert.False(t, re.MatchString(s), "%q should not match %q", tc.pattern, s)
			}
		})
	}
}

func TestAddPatternSkipsEmptyAndInvalidPatterns(t *testing.T) {
	m := &IgnoreMatcher{}
	for _, line := range []string{"!", "/", "!/", "   ", "\t\r", "[z-a]"} {
		m.AddPattern("", line)
	}
	assert.Empty(t, m.rules, "patterns that are empty after trimming or compile to an invalid regexp add no rule")
	assert.False(t, m.Ignored("z", false))

	m.AddPattern("/sub/", "!/keep.txt  \r")
	require.Len(t, m.rules, 1)
	assert.Equal(t, "sub", m.rules[0].base)
	assert.True(t, m.rules[0].negated)
	assert.False(t, m.Ignored("sub/keep.txt", false))
}

func TestAddGitignoreMissingFile(t *testing.T) {
	m := &IgnoreMatcher{}
	require.NoError(t, m.AddGitignore(t.TempDir(), ""))
	assert.Empty(t, m.rules)
}

func TestAddGitignoreReportsScanError(t *testing.T) {
	dir := t.TempDir()
	content := "first.txt\n" + strings.Repeat("x", bufio.MaxScanTokenSize+1) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(content), 0o644))

	m := &IgnoreMatcher{}
	err := m.AddGitignore(dir, "")
	require.ErrorIs(t, err, bufio.ErrTooLong)
	assert.True(t, m.Ignored("first.txt", false), "lines before the error are kept")
}

func TestAddGitignoreReportsOpenError(t *testing.T) {
	// A regular file standing in for the directory makes the open fail with
	// ENOTDIR, which is not fs.ErrNotExist. Windows reports a missing path
	// instead, which AddGitignore treats as "no .gitignore".
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a file used as a directory as not existing")
	}
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o644))

	m := &IgnoreMatcher{}
	err := m.AddGitignore(file, "")
	require.Error(t, err)
	assert.False(t, errors.Is(err, fs.ErrNotExist))
}

func TestWalkFilesMissingRoot(t *testing.T) {
	called := false
	err := WalkFiles(filepath.Join(t.TempDir(), "missing"), true, func(string, fs.DirEntry) error {
		called = true
		return nil
	})
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.False(t, called)
}

func TestWalkFilesStopsOnCallbackError(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), nil, 0o644))
	}
	stop := errors.New("stop")
	var got []string
	err := WalkFiles(root, false, func(rel string, _ fs.DirEntry) error {
		got = append(got, rel)
		return stop
	})
	require.ErrorIs(t, err, stop)
	assert.Equal(t, []string{"a.txt"}, got)
}

func TestWalkFilesSkipsIgnoredNestedDirAndNonRegularFiles(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		".gitignore":               "*.tmp\n",
		"pkg/.gitignore":           "vendor/\n",
		"pkg/vendor/.gitignore":    "!*.tmp\n",
		"pkg/vendor/dep.go":        "",
		"pkg/main.go":              "",
		"pkg/scratch.tmp":          "",
		"other/vendor/kept.go":     "",
		"other/vendor/cache/x.tmp": "",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	hasLink := os.Symlink(filepath.Join(root, "pkg", "main.go"), filepath.Join(root, "link.go")) == nil

	var got []string
	require.NoError(t, WalkFiles(root, true, func(rel string, d fs.DirEntry) error {
		assert.True(t, d.Type().IsRegular(), "%s is not a regular file", rel)
		got = append(got, rel)
		return nil
	}))
	assert.Equal(t, []string{".gitignore", "other/vendor/kept.go", "pkg/.gitignore", "pkg/main.go"}, got,
		"nested dir-only rules skip only their own subtree, and the skipped dir's .gitignore is never read")
	if !hasLink {
		t.Log("symlinks unavailable; non-regular file case not exercised")
	}
}
