package codingskills

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/testenv"
)

// unreadableFS is a bundle whose listing works but whose file named fail
// cannot be read.
type unreadableFS struct {
	fstest.MapFS
	fail string
}

func (f unreadableFS) Open(name string) (fs.File, error) {
	if name == f.fail {
		return nil, fs.ErrPermission
	}
	return f.MapFS.Open(name)
}

func (f unreadableFS) ReadFile(name string) ([]byte, error) {
	if name == f.fail {
		return nil, fs.ErrPermission
	}
	return f.MapFS.ReadFile(name)
}

// TestBuiltinCLIsWarnsWhenTheDefinitionsFailToLoad shows a built-in set that
// cannot load lists no CLI providers and says why.
func TestBuiltinCLIsWarnsWhenTheDefinitionsFailToLoad(t *testing.T) {
	previous := builtinRegistry
	builtinRegistry = func() (*clidefs.Registry, error) { return nil, errors.New("bad definitions") }
	t.Cleanup(func() { builtinRegistry = previous })
	logs := testenv.CaptureLogs(t, slog.LevelWarn)

	assert.Nil(t, builtinCLIs())
	assert.Contains(t, logs.String(), "could not load the built-in agent definitions")
	assert.Contains(t, logs.String(), "bad definitions")
}

// TestDefaultManagerReportsTheRunningVersion shows the process-wide manager's
// version is the running binary's.
func TestDefaultManagerReportsTheRunningVersion(t *testing.T) {
	assert.NotEmpty(t, Default().Version())
}

// TestMatchesBundleRejectsAnUnreadableBundle shows a copy is not called
// current when its bundled counterpart cannot be read.
func TestMatchesBundleRejectsAnUnreadableBundle(t *testing.T) {
	m, _, home := newTestManager(t, "2.0.0")
	dir := filepath.Join(home, "skills")
	writeSkill(t, dir, "gh-fix", "fix v2\n")
	require.True(t, m.matchesBundle("gh-fix", filepath.Join(dir, "gh-fix")), "the copy matches a readable bundle")

	m.Bundle = unreadableFS{MapFS: testBundle, fail: ".agents/skills/gh-fix/SKILL.md"}
	assert.False(t, m.matchesBundle("gh-fix", filepath.Join(dir, "gh-fix")))
}

// noTempDir points the temporary directory at a regular file, so MkdirTemp
// fails on every platform.
func noTempDir(t *testing.T) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "not-a-dir")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, file)
	}
}

// TestInstallOnDevBuildReportsAnExtractFailure shows a development build that
// cannot write the bundled copy out installs nothing and says so.
func TestInstallOnDevBuildReportsAnExtractFailure(t *testing.T) {
	m, npx, _ := newTestManager(t, "dev", "claude")
	noTempDir(t)

	result, err := m.Install(context.Background(), Request{Missing: true})
	require.Error(t, err)
	assert.Empty(t, result.Installed)
	assert.Empty(t, npx.calls)
}

// TestExtractBundleRemovesAPartialCopy shows a bundle missing a shipped skill
// fails the extract and leaves no temporary directory behind.
func TestExtractBundleRemovesAPartialCopy(t *testing.T) {
	m, _, _ := newTestManager(t, "dev")
	tmp := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, tmp)
	}
	bundle := fstest.MapFS{}
	for name, file := range testBundle {
		if !strings.HasPrefix(name, ".agents/skills/gh-safe-merge/") {
			bundle[name] = file
		}
	}
	m.Bundle = bundle

	dir, cleanup, err := m.extractBundle()
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Empty(t, dir)
	assert.Nil(t, cleanup)
	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries, "the partial copy is removed")

	m.Bundle = unreadableFS{MapFS: testBundle, fail: ".agents/skills/gh-fix/SKILL.md"}
	_, _, err = m.extractBundle()
	require.ErrorIs(t, err, fs.ErrPermission, "a bundled file that cannot be read fails the extract")
	entries, err = os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries)

	noTempDir(t)
	m.Bundle = testBundle
	_, _, err = m.extractBundle()
	assert.Error(t, err, "a temporary directory that cannot be made fails the extract")
}

// TestInstallRetriesAnUnverifiedCopyWithoutWarningAgain shows an explicit
// install retries a copy an earlier install could not verify, still reports
// it unverified, and does not repeat the warning. A copy the CLI already has
// from before is named as outdated.
func TestInstallRetriesAnUnverifiedCopyWithoutWarningAgain(t *testing.T) {
	m, npx, home := newTestManager(t, "2.0.0", "agy")
	m.CLIs = func() []CLI {
		return []CLI{{ID: "agy", Name: "Antigravity", Target: "antigravity-cli", Binary: "agy"}}
	}
	agyDir := filepath.Join(home, ".gemini", "config", "skills")
	writeSkill(t, agyDir, "gh-fix", "fix v1\n")
	npx.skip = map[string]bool{"antigravity-cli": true}
	logs := testenv.CaptureLogs(t, slog.LevelWarn)

	req := Request{Skill: "gh-fix", Outdated: true}
	result, err := m.Install(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, []string{"gh-fix/agy"}, result.Unverified)
	assert.Contains(t, logs.String(), "(outdated)")

	logs.Reset()
	result, err = m.Install(context.Background(), req)
	require.NoError(t, err)
	assert.Len(t, npx.calls, 2, "an explicit install retries")
	assert.Equal(t, []string{"gh-fix/agy"}, result.Unverified)
	assert.Empty(t, logs.String(), "the warning is not repeated")
}

// TestInstallNamesASharedTargetOnce shows two CLI providers with the same
// skills.sh target install with one --agent flag.
func TestInstallNamesASharedTargetOnce(t *testing.T) {
	m, npx, _ := newTestManager(t, "2.0.0", "codex", "codex-beta")
	m.CLIs = func() []CLI {
		return []CLI{
			{ID: "codex", Name: "Codex", Target: "codex", Binary: "codex"},
			{ID: "codex-beta", Name: "Codex Beta", Target: "codex", Binary: "codex-beta"},
		}
	}

	result, err := m.Install(context.Background(), Request{Skill: "gh-fix", Missing: true})
	require.NoError(t, err)
	require.Len(t, npx.calls, 1)
	assert.Equal(t, []string{"--global", "--agent", "codex", "-y"}, npx.calls[0][4:])
	assert.Equal(t, []string{"gh-fix/codex", "gh-fix/codex-beta"}, result.Installed)
}

// TestUpdateToReportsNpxFailure shows a failed reinstall stops the update and
// reports nothing installed.
func TestUpdateToReportsNpxFailure(t *testing.T) {
	m, npx, home := newTestManager(t, "2.0.0", "codex")
	writeSkill(t, filepath.Join(home, ".agents", "skills"), "gh-fix", "fix v1\n")
	npx.err = errors.New("exit status 1: clone failed")

	result, err := m.UpdateTo(context.Background(), "2.1.0")
	assert.ErrorContains(t, err, "install gh-fix: exit status 1: clone failed")
	assert.Empty(t, result.Installed)
}

// TestSyncLogsTheCopiesItInstalled shows Sync names what it installed, and
// warns when an install fails.
func TestSyncLogsTheCopiesItInstalled(t *testing.T) {
	m, npx, _ := newTestManager(t, "2.0.0", "claude")
	logs := testenv.CaptureLogs(t, slog.LevelInfo)

	m.Sync(context.Background(), &config.Config{})
	assert.Contains(t, logs.String(), "coding skills: installed")
	assert.Contains(t, logs.String(), "gh-fix/claude")

	npx.err = errors.New("exit status 1: clone failed")
	m.CLIs = func() []CLI { return append(testCLIs[:1:1], CLI{ID: "codex", Name: "Codex", Target: "codex", Binary: "codex"}) }
	m.Env.LookPath = func(binary string) (string, error) { return "/usr/bin/" + binary, nil }
	logs.Reset()
	m.Sync(context.Background(), &config.Config{})
	assert.Contains(t, logs.String(), "could not install; CLI providers keep their current copies")
	assert.Contains(t, logs.String(), "clone failed")
}
