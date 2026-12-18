package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// createTempFile creates RewriteJSONL's temp file; tests replace it to
// exercise the direct-write fallback.
var createTempFile = os.CreateTemp

// openAppendFile opens AppendJSONL's target; tests replace it to exercise
// the write-error path.
var openAppendFile = os.OpenFile

// AppendJSONL marshals v as a single JSON line and appends it to path.
// The file (and any parent directories) are created if they do not exist.
func AppendJSONL(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshaling: %w", err)
	}
	data = append(data, '\n')

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("creating dir for %s: %w", path, err)
	}
	f, err := openAppendFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close() //nolint:errcheck

	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("writing to %s: %w", path, err)
	}
	return nil
}

// ReadJSONL reads all JSON lines from path and returns them as a slice.
func ReadJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close() //nolint:errcheck

	var results []T
	scanner := bufio.NewScanner(f)
	// Allow larger lines so media data URLs and large memory entries remain
	// readable from session history.
	scanner.Buffer(make([]byte, 1<<20), 16<<20)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var v T
		if err := json.Unmarshal(line, &v); err != nil {
			// Skip malformed lines.
			continue
		}
		results = append(results, v)
	}
	if err := scanner.Err(); err != nil {
		return results, fmt.Errorf("reading %s: %w", path, err)
	}
	return results, nil
}

// RewriteJSONL overwrites path with the given entries (used by compactor).
func RewriteJSONL[T any](path string, entries []T) error {
	// Ensure parent directory exists.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("creating dir for %s: %w", path, err)
	}
	// Write to temp file in same directory, then rename for atomicity.
	tmp, err := createTempFile(filepath.Dir(path), ".tmp-rewrite-*")
	if err != nil {
		// Fallback: write directly if temp dir creation fails.
		return rewriteDirect(path, entries)
	}
	tmpName := tmp.Name()

	w := bufio.NewWriter(tmp)
	enc := json.NewEncoder(w)
	for _, v := range entries {
		if err := enc.Encode(v); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return fmt.Errorf("encoding entry: %w", err)
		}
	}
	if err := w.Flush(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("flushing: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("closing temp: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("renaming: %w", err)
	}
	return nil
}

func rewriteDirect[T any](path string, entries []T) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path, err)
	}
	defer f.Close() //nolint:errcheck
	enc := json.NewEncoder(f)
	for _, v := range entries {
		if err := enc.Encode(v); err != nil {
			return fmt.Errorf("encoding: %w", err)
		}
	}
	return nil
}
