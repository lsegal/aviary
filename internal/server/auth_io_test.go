package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
)

// failingRand replaces the random source with one that always fails.
func failingRand(t *testing.T) {
	t.Helper()
	orig := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("entropy exhausted") }
	t.Cleanup(func() { randRead = orig })
}

// fakeTokenTemp is a temporary token file whose writes or close fail.
type fakeTokenTemp struct {
	*os.File
	writeErr, closeErr error
	closed             bool
}

func (f *fakeTokenTemp) WriteString(s string) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.File.WriteString(s)
}

func (f *fakeTokenTemp) Close() error {
	f.closed = true
	if err := f.File.Close(); err != nil {
		return err
	}
	return f.closeErr
}

// useFakeTokenTemp makes writeTokenFile write through fake, which wraps a
// real temporary file so cleanup behaves as in production.
func useFakeTokenTemp(t *testing.T, fake *fakeTokenTemp) {
	t.Helper()
	orig := createTokenTemp
	createTokenTemp = func(dir, pattern string) (tokenTempFile, error) {
		f, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return nil, err
		}
		fake.File = f
		return fake, nil
	}
	t.Cleanup(func() { createTokenTemp = orig })
}

// assertNoTokenOrTempFiles checks a failed write left neither a token nor a
// leftover temporary file behind.
func assertNoTokenOrTempFiles(t *testing.T) {
	t.Helper()
	_, err := os.Stat(tokenPath())
	assert.True(t, os.IsNotExist(err), "no token file is written")
	entries, err := os.ReadDir(filepath.Dir(tokenPath()))
	require.NoError(t, err)
	for _, e := range entries {
		assert.False(t, strings.HasSuffix(e.Name(), ".tmp"), "leftover temp file %s", e.Name())
	}
}

func TestGenerateTokenReportsRandomSourceFailure(t *testing.T) {
	setupServerDataDir(t)
	failingRand(t)

	tok, err := GenerateToken()
	require.Error(t, err)
	assert.Empty(t, tok)
	assert.Contains(t, err.Error(), "generating token")
	assert.Contains(t, err.Error(), "entropy exhausted")
	assertNoTokenOrTempFiles(t)
}

func TestLoadOrGenerateTokenReportsGenerateFailure(t *testing.T) {
	setupServerDataDir(t)
	failingRand(t)

	tok, generated, err := LoadOrGenerateToken()
	require.Error(t, err)
	assert.Empty(t, tok)
	assert.False(t, generated)
	assert.Contains(t, err.Error(), "generating token")
}

func TestGenerateTokenReportsMissingDataDir(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "missing"))

	tok, err := GenerateToken()
	require.Error(t, err)
	assert.Empty(t, tok)
	assert.Contains(t, err.Error(), "saving token")
	assert.NoDirExists(t, store.DataDir(), "a failed save does not create the data directory")
}

func TestWriteTokenFileReportsWriteFailure(t *testing.T) {
	setupServerDataDir(t)
	fake := &fakeTokenTemp{writeErr: errors.New("disk full")}
	useFakeTokenTemp(t, fake)

	err := writeTokenFile(tokenPath(), "aviary_tok_x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disk full")
	assert.True(t, fake.closed, "the temp file is closed after a failed write")
	assertNoTokenOrTempFiles(t)
}

func TestWriteTokenFileReportsCloseFailure(t *testing.T) {
	setupServerDataDir(t)
	fake := &fakeTokenTemp{closeErr: errors.New("flush failed")}
	useFakeTokenTemp(t, fake)

	err := writeTokenFile(tokenPath(), "aviary_tok_x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "flush failed")
	assertNoTokenOrTempFiles(t)
}

func TestWriteTokenFileReportsRenameFailure(t *testing.T) {
	setupServerDataDir(t)
	// A non-empty directory at the token path cannot be replaced by a file.
	require.NoError(t, os.MkdirAll(filepath.Join(tokenPath(), "keep"), 0o700))

	err := writeTokenFile(tokenPath(), "aviary_tok_x")
	require.Error(t, err)
	info, statErr := os.Stat(tokenPath())
	require.NoError(t, statErr)
	assert.True(t, info.IsDir(), "the existing path is left in place")
	entries, err := os.ReadDir(filepath.Dir(tokenPath()))
	require.NoError(t, err)
	for _, e := range entries {
		assert.False(t, strings.HasSuffix(e.Name(), ".tmp"), "leftover temp file %s", e.Name())
	}
}

func TestLiveTokenKeepsLastTokenWhenPathBecomesDirectory(t *testing.T) {
	setupServerDataDir(t)
	tok, err := GenerateToken()
	require.NoError(t, err)
	live := newLiveToken(tokenPath(), tok)

	require.NoError(t, os.Remove(tokenPath()))
	require.NoError(t, os.Mkdir(tokenPath(), 0o700))
	bumpTokenMTime(t, time.Second)
	assert.Equal(t, tok, live.Get(), "an unreadable token path keeps the last token")
}

func TestAuthResolverReportsUnreadableStore(t *testing.T) {
	setupServerDataDir(t)
	// A directory where the credentials file belongs cannot be read.
	require.NoError(t, os.MkdirAll(filepath.Join(store.SubDir(store.DirAuth), "credentials.json"), 0o700))

	val, err := makeAuthResolver()("auth:anthropic:default")
	require.Error(t, err)
	assert.Empty(t, val)
	assert.Contains(t, err.Error(), "opening auth store")
}
