package skills

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func TestListInstalledReturnsInstalledDirError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a path below a file reports not-exist on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// The Aviary skills dir sits below a regular file, so stat fails with
	// ENOTDIR rather than not-exist.
	t.Setenv("AVIARY_CONFIG_BASE_DIR", writeSkillFile(t, t.TempDir(), "file", "x"))
	useBuiltinFS(t, fstest.MapFS{})

	list, err := ListInstalled(&config.Config{})
	assert.Error(t, err)
	assert.False(t, os.IsNotExist(err))
	assert.Nil(t, list)
}

func TestLoadDiskReturnsStatError(t *testing.T) {
	// A NUL byte makes stat fail with an error other than not-exist.
	list, err := loadDisk(filepath.Join(t.TempDir(), "bad\x00name"))
	assert.Error(t, err)
	assert.False(t, os.IsNotExist(err))
	assert.Nil(t, list)
}

func TestLoadDiskSkipsUnreadableSkillFile(t *testing.T) {
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "good"), "SKILL.md", "---\nname: good\ndescription: Good\n---\nBody\n")
	unreadable := writeSkillFile(t, filepath.Join(root, "locked"), "SKILL.md", "---\nname: locked\n---\nBody\n")
	require.NoError(t, os.Chmod(unreadable, 0))
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0o600) })
	if f, err := os.Open(unreadable); err == nil {
		_ = f.Close()
		t.Skip("file permissions are not enforced for this user")
	}

	list, err := loadDisk(root)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "good", list[0].Name)
}

func TestWalkFollowingSymlinksSkipsUnresolvableRoot(t *testing.T) {
	called := false
	err := walkFollowingSymlinks(filepath.Join(t.TempDir(), "missing"), map[string]struct{}{}, func(string, bool) error {
		called = true
		return nil
	})
	assert.NoError(t, err)
	assert.False(t, called)
}

func TestWalkFollowingSymlinksStopsOnRootCallbackError(t *testing.T) {
	root := t.TempDir()
	writeSkillFile(t, root, "SKILL.md", "x")
	stop := errors.New("stop")
	var seen []string

	err := walkFollowingSymlinks(root, map[string]struct{}{}, func(p string, _ bool) error {
		seen = append(seen, p)
		return stop
	})
	assert.ErrorIs(t, err, stop)
	assert.Equal(t, []string{root}, seen)
}

func TestWalkFollowingSymlinksStopsOnEntryCallbackError(t *testing.T) {
	root := t.TempDir()
	first := writeSkillFile(t, root, "a.txt", "x")
	writeSkillFile(t, root, "b.txt", "x")
	stop := errors.New("stop")
	var seen []string

	err := walkFollowingSymlinks(root, map[string]struct{}{}, func(p string, isDir bool) error {
		seen = append(seen, p)
		if !isDir {
			return stop
		}
		return nil
	})
	assert.ErrorIs(t, err, stop)
	assert.Equal(t, []string{root, first}, seen)
}

func TestLogOnceLogsRepeatedMessageOnce(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	msg := "skills: log once test " + t.Name()

	logOnce(msg, "skill", "a")
	logOnce(msg, "skill", "a")
	logOnce(msg, "skill", "b")

	out := buf.String()
	assert.Equal(t, 2, strings.Count(out, msg))
	assert.Equal(t, 1, strings.Count(out, "skill=a"))
	assert.Equal(t, 1, strings.Count(out, "skill=b"))
}
