package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Two FileStores on one path stand in for a running server and the CLI.
func TestFileStore_SharedFileWritesAreVisibleAndKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth", "credentials.json")
	server, err := NewFileStore(path)
	require.NoError(t, err)
	cli, err := NewFileStore(path)
	require.NoError(t, err)

	require.NoError(t, server.Set("server-key", "s"))
	require.NoError(t, cli.Set("cli-added", "v1"))

	got, err := server.Get("cli-added")
	require.NoError(t, err)
	assert.Equal(t, "v1", got)
	keys, err := server.List()
	require.NoError(t, err)
	assert.Equal(t, []string{"cli-added", "server-key"}, keys)

	// A server write after the CLI write keeps the CLI's key.
	require.NoError(t, server.Set("z", "x"))
	fresh, err := NewFileStore(path)
	require.NoError(t, err)
	keys, err = fresh.List()
	require.NoError(t, err)
	assert.Equal(t, []string{"cli-added", "server-key", "z"}, keys)

	// A delete through one store is seen by the other, and the other's next
	// write does not bring the key back.
	require.NoError(t, cli.Delete("server-key"))
	_, err = server.Get("server-key")
	assert.True(t, IsNotFound(err))
	assert.True(t, IsNotFound(server.Delete("server-key")))
	require.NoError(t, server.Set("cli-added", "v2"))
	keys, err = cli.List()
	require.NoError(t, err)
	assert.Equal(t, []string{"cli-added", "z"}, keys)
	got, err = cli.Get("cli-added")
	require.NoError(t, err)
	assert.Equal(t, "v2", got)

	// Removing the file empties every store's view.
	require.NoError(t, os.Remove(path))
	keys, err = server.List()
	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestFileStore_ConcurrentWritersKeepEveryKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	const writers, perWriter = 4, 10
	var wg sync.WaitGroup
	errs := make(chan error, writers*perWriter)
	for w := range writers {
		st, err := NewFileStore(path)
		require.NoError(t, err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range perWriter {
				errs <- st.Set(fmt.Sprintf("w%d-%d", w, i), "v")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	st, err := NewFileStore(path)
	require.NoError(t, err)
	keys, err := st.List()
	require.NoError(t, err)
	assert.Len(t, keys, writers*perWriter)

	tmps, err := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp"))
	require.NoError(t, err)
	assert.Empty(t, tmps, "atomic writes leave no temp files behind")
}

func TestFileStore_CorruptedFileAfterOpenFailsReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	st, err := NewFileStore(path)
	require.NoError(t, err)
	require.NoError(t, st.Set("a", "1"))
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	_, err = st.Get("a")
	assert.ErrorContains(t, err, "credentials file "+path+" is corrupt")
	_, err = st.List()
	assert.Error(t, err)
	// A write must not overwrite a file it cannot parse.
	assert.Error(t, st.Set("b", "2"))
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{not json", string(raw))
}

// A credentials path that exists but cannot be read as a file is an error,
// not an empty store, and the error names the path.
func TestFileStore_UnreadablePathFailsReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	require.NoError(t, os.Mkdir(path, 0o700))

	st, err := NewFileStore(path)
	assert.Nil(t, st)
	assert.ErrorContains(t, err, "reading auth file "+path)
}

// A write fails without creating anything when the credentials directory
// cannot be created because a regular file is in its place.
func TestFileStore_SetFailsWhenDirectoryCannotBeCreated(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "auth")
	path := filepath.Join(parent, "credentials.json")
	st, err := NewFileStore(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(parent, []byte("not a dir"), 0o600))

	assert.Error(t, st.Set("a", "1"))
	raw, err := os.ReadFile(parent)
	require.NoError(t, err)
	assert.Equal(t, "not a dir", string(raw))
}

// failingLock is a fileLock that cannot be taken.
type failingLock struct{ err error }

func (l failingLock) Lock() error   { return l.err }
func (l failingLock) Unlock() error { return nil }

// A write fails, leaving the store untouched, when the cross-process lock
// cannot be taken.
func TestFileStore_SetFailsWhenLockCannotBeTaken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	st, err := NewFileStore(path)
	require.NoError(t, err)
	require.NoError(t, st.Set("a", "1"))

	lockErr := errors.New("lock busy")
	var lockPath string
	orig := newFileLock
	newFileLock = func(p string) fileLock {
		lockPath = p
		return failingLock{err: lockErr}
	}
	t.Cleanup(func() { newFileLock = orig })

	err = st.Set("b", "2")
	assert.ErrorIs(t, err, lockErr)
	assert.ErrorContains(t, err, "locking auth file "+path)
	assert.Equal(t, path+".lock", lockPath)
	got, err := st.List()
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, got)
}

// save fails when its temporary file cannot be created next to the store.
func TestFileStore_SaveFailsWhenTempFileCannotBeCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "credentials.json")
	st := &FileStore{path: path, data: map[string]string{"a": "1"}}

	assert.Error(t, st.save())
	_, err := os.Stat(filepath.Dir(path))
	assert.True(t, os.IsNotExist(err), "save must not create the directory")
}

// save fails when the temporary file cannot be renamed over the store, and
// removes the temporary file instead of leaving it behind.
func TestFileStore_SaveFailsWhenRenameFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	require.NoError(t, os.Mkdir(path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(path, "keep"), []byte("x"), 0o600))
	st := &FileStore{path: path, data: map[string]string{"a": "1"}}

	assert.Error(t, st.save())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.Equal(t, []string{"credentials.json"}, names, "temporary file must be removed")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "store path must be left as it was")
}

// failingTemp is a real temporary file whose Chmod, Write or Close can be
// made to fail.
type failingTemp struct {
	*os.File
	chmodErr, writeErr, closeErr error
	closed                       bool
}

func (f *failingTemp) Chmod(mode os.FileMode) error {
	if f.chmodErr != nil {
		return f.chmodErr
	}
	return f.File.Chmod(mode)
}

func (f *failingTemp) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.File.Write(p)
}

func (f *failingTemp) Close() error {
	f.closed = true
	err := f.File.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	return err
}

// save returns a failing Chmod, Write or Close of its temporary file, closes
// and removes that file, and leaves the existing store untouched.
func TestFileStore_SaveFailsWhenTempFileWriteFails(t *testing.T) {
	boom := errors.New("boom")
	cases := map[string]func(*failingTemp){
		"chmod": func(f *failingTemp) { f.chmodErr = boom },
		"write": func(f *failingTemp) { f.writeErr = boom },
		"close": func(f *failingTemp) { f.closeErr = boom },
	}
	for name, inject := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "credentials.json")
			st, err := NewFileStore(path)
			require.NoError(t, err)
			require.NoError(t, st.Set("a", "1"))

			var tmp *failingTemp
			orig := createTemp
			createTemp = func(d, pattern string) (tempFile, error) {
				f, err := os.CreateTemp(d, pattern)
				if err != nil {
					return nil, err
				}
				tmp = &failingTemp{File: f}
				inject(tmp)
				return tmp, nil
			}
			t.Cleanup(func() { createTemp = orig })

			err = st.Set("b", "2")
			assert.ErrorIs(t, err, boom)
			require.NotNil(t, tmp)
			assert.True(t, tmp.closed, "temporary file must be closed")
			_, statErr := os.Stat(tmp.Name())
			assert.True(t, os.IsNotExist(statErr), "temporary file must be removed")

			createTemp = orig
			keys, err := st.List()
			require.NoError(t, err)
			assert.Equal(t, []string{"a"}, keys, "store must keep its old contents")
		})
	}
}
