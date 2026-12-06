package fswatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeWatcher fails its first Adds with errs and records every call.
type fakeWatcher struct {
	errs  []error
	calls []string
}

func (f *fakeWatcher) Add(name string) error {
	f.calls = append(f.calls, "add "+name)
	if len(f.errs) == 0 {
		return nil
	}
	err := f.errs[0]
	f.errs = f.errs[1:]
	return err
}

func (f *fakeWatcher) Remove(name string) error {
	f.calls = append(f.calls, "remove "+name)
	return fsnotify.ErrNonExistentWatch
}

func vanished(dir string) error {
	return fmt.Errorf("%q: %w", filepath.Join(dir, ".tmp-1"), os.ErrNotExist)
}

func TestAddDirRetriesWhenAnEntryVanishes(t *testing.T) {
	dir := t.TempDir()
	w := &fakeWatcher{errs: []error{vanished(dir)}}

	require.NoError(t, AddDir(w, dir))
	assert.Equal(t, []string{"add " + dir, "remove " + dir, "add " + dir}, w.calls)
}

func TestAddDirDropsThePartialWatchOfASymlinkTarget(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	link := filepath.Join(base, "link")
	require.NoError(t, os.Mkdir(target, 0o750))
	if err := os.Symlink("target", link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	w := &fakeWatcher{errs: []error{vanished(link)}}

	require.NoError(t, AddDir(w, link))
	assert.Equal(t, []string{"add " + link, "remove " + link, "remove " + target, "add " + link}, w.calls)
}

func TestAddDirDoesNotRetryAMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	w := &fakeWatcher{errs: []error{vanished(dir)}}

	require.ErrorIs(t, AddDir(w, dir), os.ErrNotExist)
	assert.Equal(t, []string{"add " + dir, "remove " + dir}, w.calls)
}

func TestAddDirDoesNotRetryOtherErrors(t *testing.T) {
	dir := t.TempDir()
	failure := errors.New("too many open files")
	w := &fakeWatcher{errs: []error{failure}}

	require.ErrorIs(t, AddDir(w, dir), failure)
	assert.Equal(t, []string{"add " + dir}, w.calls)
}

func TestAddDirGivesUpEventually(t *testing.T) {
	dir := t.TempDir()
	w := &fakeWatcher{}
	for range addAttempts + 1 {
		w.errs = append(w.errs, vanished(dir))
	}

	require.ErrorIs(t, AddDir(w, dir), os.ErrNotExist)
	assert.Len(t, w.errs, 1)
}

// TestAddDirReportsWritesWhileFilesVanish adds a real watch while temp files
// come and go, then checks that the watch covers a file that was already there.
func TestAddDirReportsWritesWhileFilesVanish(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "z.yaml")
	require.NoError(t, os.WriteFile(path, []byte("a"), 0o600))

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			tmp := filepath.Join(dir, fmt.Sprintf(".tmp-%d", i))
			_ = os.WriteFile(tmp, nil, 0o600)
			_ = os.Remove(tmp)
			time.Sleep(time.Millisecond)
		}
	}()

	fw, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer fw.Close() //nolint:errcheck
	addErr := AddDir(fw, dir)
	close(stop)
	<-stopped
	require.NoError(t, addErr)

	require.NoError(t, os.WriteFile(path, []byte("b"), 0o600))
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-fw.Events:
			if event.Name == path && event.Has(fsnotify.Write) {
				return
			}
		case <-deadline:
			require.FailNow(t, "no write event for a file that existed before the watch")
		}
	}
}
