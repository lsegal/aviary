package clidefs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withoutUserHome makes os.UserHomeDir fail for the rest of the test.
func withoutUserHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "")
	if _, err := os.UserHomeDir(); err == nil {
		t.Skip("os.UserHomeDir cannot be made to fail on " + runtime.GOOS)
	}
}

// unreadable removes read permission from dir for the rest of the test, and
// skips where permissions do not stop reading a directory.
func unreadable(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX directory permissions")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads directories regardless of permissions")
	}
	require.NoError(t, os.Chmod(dir, 0o300))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

// TestOverlayReportsAnUnknownUserHome shows a Default or Outside path under ~/
// is reported, not guessed at, when the user's home directory is unknown.
func TestOverlayReportsAnUnknownUserHome(t *testing.T) {
	withoutUserHome(t)
	t.Setenv("X_HOME", "")

	_, err := expandHome("~/.x")
	require.Error(t, err)

	_, err = ConfigHome{Env: "X_HOME", Default: "~/.x", Private: []string{"s.json"}}.Overlay(t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "locating the X_HOME directory")

	outside := ConfigHome{
		Env: "X_HOME", Default: filepath.Join(t.TempDir(), "home"), Private: []string{"s.json"},
		Outside: map[string]string{"s.json": "~/.s.json"},
	}
	_, err = outside.Overlay(t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "preparing the X_HOME overlay")
}

// TestOverlayReportsAnUnreadableOverlay shows an overlay directory that cannot
// be listed is reported rather than refreshed blindly.
func TestOverlayReportsAnUnreadableOverlay(t *testing.T) {
	home, base := t.TempDir(), t.TempDir()
	t.Setenv("X_HOME", home)
	configHome := ConfigHome{Env: "X_HOME", Default: "~/.x", Private: []string{"s.json"}}
	dir, err := configHome.Overlay(base)
	require.NoError(t, err)

	unreadable(t, dir)
	_, err = configHome.Overlay(base)
	require.ErrorIs(t, err, os.ErrPermission)
}

// TestOverlayReportsAnUnreadableUserDirectory shows a user directory that
// cannot be listed is reported, since its entries could not be linked.
func TestOverlayReportsAnUnreadableUserDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("X_HOME", home)
	unreadable(t, home)

	_, err := ConfigHome{Env: "X_HOME", Default: "~/.x", Private: []string{"s.json"}}.Overlay(t.TempDir())
	require.ErrorIs(t, err, os.ErrPermission)
}

// TestOverlayReportsAnEntryItCannotLink shows a failure to link one of the
// user's entries into the overlay is reported with the variable it was for.
func TestOverlayReportsAnEntryItCannotLink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("X_HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, "auth.json"), []byte("{}"), 0o600))
	configHome := ConfigHome{Env: "X_HOME", Default: "~/.x", Private: []string{"s.json"}}

	// The fill removes the overlay, so there is nowhere to link into.
	_, err := configHome.overlay(t.TempDir(), func(_, dst string) error {
		return os.RemoveAll(filepath.Dir(dst))
	}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "preparing the X_HOME overlay")
}

// TestConfigHomeReportsATrustedListItCannotWrite shows the overlay's list of
// trusted workspaces is reported when it cannot be replaced.
func TestConfigHomeReportsATrustedListItCannotWrite(t *testing.T) {
	home, _ := trustHome(t)
	base := t.TempDir()
	overlay, err := home.Overlay(base)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(overlay, trustedFile, "inner"), 0o700))

	_, err = home.Overlay(base, t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "trusting the workspace in the X_HOME overlay")
}

// TestReadSettingsReportsAnUnreadableFile shows settings that exist but cannot
// be read are reported, not treated as empty.
func TestReadSettingsReportsAnUnreadableFile(t *testing.T) {
	_, err := WorkspaceTrust{File: "s.json"}.readSettings(t.TempDir())
	require.Error(t, err)

	settings, err := WorkspaceTrust{File: "s.json"}.readSettings(filepath.Join(t.TempDir(), "missing.json"))
	require.NoError(t, err)
	assert.Empty(t, settings)
}

// TestWriteReplacingReportsFailures shows writeReplacing reports a directory
// it cannot create its temporary file in, and a path it cannot replace,
// leaving no temporary file behind.
func TestWriteReplacingReportsFailures(t *testing.T) {
	root := t.TempDir()
	require.Error(t, writeReplacing(filepath.Join(root, "missing", "s.json"), []byte("{}")))

	target := filepath.Join(root, "s.json")
	require.NoError(t, os.MkdirAll(filepath.Join(target, "inner"), 0o700))
	require.Error(t, writeReplacing(target, []byte("{}")))
	assertOnlyEntries(t, root, "s.json")

	require.NoError(t, writeReplacing(filepath.Join(root, "ok.json"), []byte("{}")))
	data, err := os.ReadFile(filepath.Join(root, "ok.json"))
	require.NoError(t, err)
	assert.Equal(t, "{}", string(data))
}

// TestRefreshCopyReportsFailures shows refreshCopy reports a destination
// directory that is missing and a destination it cannot replace, leaving no
// temporary file behind.
func TestRefreshCopyReportsFailures(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src.json")
	require.NoError(t, os.WriteFile(src, []byte("{}"), 0o600))

	require.Error(t, refreshCopy(src, filepath.Join(root, "missing", "s.json")))

	dst := filepath.Join(root, "dst")
	require.NoError(t, os.MkdirAll(filepath.Join(dst, "s.json", "inner"), 0o700))
	require.Error(t, refreshCopy(src, filepath.Join(dst, "s.json")))
	assertOnlyEntries(t, dst, "s.json")
}

// TestCopyFileReportsFailures shows copyFile reports a source it cannot open
// and a destination that already exists, leaving the destination untouched.
func TestCopyFileReportsFailures(t *testing.T) {
	root := t.TempDir()
	require.ErrorIs(t, copyFile(filepath.Join(root, "missing"), filepath.Join(root, "out")), os.ErrNotExist)
	assert.NoFileExists(t, filepath.Join(root, "out"))

	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	require.NoError(t, os.WriteFile(src, []byte("new"), 0o600))
	require.NoError(t, os.WriteFile(dst, []byte("old"), 0o600))
	require.ErrorIs(t, copyFile(src, dst), os.ErrExist)
	data, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "old", string(data))
}

// TestCopyFileReportsAReadFailure shows a source that opens but cannot be
// read is reported, and the partial copy is closed. /proc/self/mem is such a
// file on Linux: reading it at offset 0 fails.
func TestCopyFileReportsAReadFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs Linux's /proc/self/mem, a regular file whose reads fail")
	}
	src := "/proc/self/mem"
	if _, err := os.Stat(src); err != nil {
		t.Skipf("%s unavailable: %v", src, err)
	}
	require.Error(t, copyFile(src, filepath.Join(t.TempDir(), "out")))
}

// assertOnlyEntries asserts dir holds exactly the named entries.
func assertOnlyEntries(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	assert.ElementsMatch(t, names, got)
}
