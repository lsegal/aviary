package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ReadJSON reads and unmarshals a JSON file into v.
func ReadJSON[T any](path string) (T, error) {
	var zero T
	data, err := ReadFile(path)
	if err != nil {
		return zero, fmt.Errorf("reading %s: %w", path, err)
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return zero, fmt.Errorf("parsing %s: %w", path, err)
	}
	return v, nil
}

// createTemp creates WriteJSON's temp file; tests replace it to simulate
// temp-file creation and write failures.
var createTemp = os.CreateTemp

// closeTemp closes WriteJSON's temp file after it is written; tests replace it
// to simulate a close failure, which a real *os.File cannot produce on demand.
var closeTemp = (*os.File).Close

// WriteJSON marshals v and atomically writes it to path.
// The write is atomic: data is written to a temp file then renamed.
// Parent directories are created if they do not exist.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating dir for %s: %w", path, err)
	}
	tmp, err := createTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := closeTemp(tmp); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("closing temp file: %w", err)
	}
	if err := replaceFile(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("renaming temp file: %w", err)
	}
	return nil
}

// DeleteJSON removes a JSON file.
func DeleteJSON(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("deleting %s: %w", path, err)
	}
	return nil
}

// ListJSON returns all values in dir whose file names match the given suffix.
// Typically called with suffix=".json".
func ListJSON[T any](dir string, suffix string) ([]T, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading directory %s: %w", dir, err)
	}

	var results []T
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), suffix) {
			continue
		}
		v, err := ReadJSON[T](filepath.Join(dir, e.Name()))
		if err != nil {
			// Skip corrupted files; log can be added later.
			continue
		}
		results = append(results, v)
	}
	return results, nil
}
