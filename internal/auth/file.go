package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/gofrs/flock"
)

// FileStore is a JSON-file-backed auth store.
//
// Several processes share one credentials file: a running server and the CLI
// (`aviary auth set`, `aviary auth login`, ...) each open their own FileStore
// on it. So the file, not the in-memory map, is the source of truth: every
// read re-reads it, and every write re-reads it, applies one change, and
// replaces it atomically while holding a lock file shared across processes.
// A write never drops keys another process added.
type FileStore struct {
	path string
	mu   sync.Mutex
	data map[string]string
}

// fileLock is the cross-process lock update holds while it rewrites the file.
type fileLock interface {
	Lock() error
	Unlock() error
}

// newFileLock opens the lock file at path. Tests replace it to simulate a
// lock that cannot be taken.
var newFileLock = func(path string) fileLock { return flock.New(path) }

// tempFile is the temporary file save writes before renaming it over the
// store.
type tempFile interface {
	Name() string
	Chmod(mode os.FileMode) error
	Write(p []byte) (int, error)
	Close() error
}

// createTemp creates save's temporary file. Tests replace it to simulate
// write failures a real filesystem cannot produce on demand.
var createTemp = func(dir, pattern string) (tempFile, error) {
	return os.CreateTemp(dir, pattern)
}

// NewFileStore creates a FileStore backed by path.
// The file is created on the first write if it does not exist.
func NewFileStore(path string) (*FileStore, error) {
	s := &FileStore{path: path, data: make(map[string]string)}
	if err := s.reload(); err != nil {
		return nil, err
	}
	return s, nil
}

// reload replaces the in-memory copy with the file's current contents. A
// missing file reads as empty. Callers hold s.mu, except NewFileStore.
func (s *FileStore) reload() error {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.data = make(map[string]string)
			return nil
		}
		return fmt.Errorf("reading auth file %s: %w", s.path, err)
	}
	// A null, empty or whitespace-only file (for example one truncated by a
	// crash mid-write) reads as an empty store; never leave s.data nil.
	var data map[string]string
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &data); err != nil {
			return fmt.Errorf("credentials file %s is corrupt: %w", s.path, err)
		}
	}
	if data == nil {
		data = make(map[string]string)
	}
	s.data = data
	return nil
}

// update re-reads the file and applies change to the fresh copy, then writes
// the result, all under the cross-process lock. change returning an error
// aborts without writing.
func (s *FileStore) update(change func(map[string]string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	lock := newFileLock(s.path + ".lock")
	if err := lock.Lock(); err != nil {
		return fmt.Errorf("locking auth file %s: %w", s.path, err)
	}
	defer func() { _ = lock.Unlock() }()
	if err := s.reload(); err != nil {
		return err
	}
	if err := change(s.data); err != nil {
		return err
	}
	return s.save()
}

// save writes s.data to a temporary file and renames it over the store, so a
// concurrent reader sees either the old or the new contents, never a partial
// file.
func (s *FileStore) save() error {
	// Marshalling a map[string]string cannot fail.
	data, _ := json.MarshalIndent(s.data, "", "  ")
	tmp, err := createTemp(filepath.Dir(s.path), filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

// Set stores a credential.
func (s *FileStore) Set(key, value string) error {
	return s.update(func(m map[string]string) error {
		m[key] = value
		return nil
	})
}

// Get retrieves a credential.
func (s *FileStore) Get(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reload(); err != nil {
		return "", err
	}
	v, ok := s.data[key]
	if !ok {
		return "", &ErrNotFound{Key: key}
	}
	return v, nil
}

// Delete removes a credential.
func (s *FileStore) Delete(key string) error {
	return s.update(func(m map[string]string) error {
		if _, ok := m[key]; !ok {
			return &ErrNotFound{Key: key}
		}
		delete(m, key)
		return nil
	})
}

// List returns all stored keys sorted.
func (s *FileStore) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reload(); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}
