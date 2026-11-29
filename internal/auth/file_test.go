package auth

import (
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
