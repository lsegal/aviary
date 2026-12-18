package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// jsonlItem is the type used for JSONL round-trip tests.
type jsonlItem struct {
	ID    string `json:"id"`
	Score int    `json:"score"`
}

// TestAppendJSONL covers normal appending, file creation, open-error, and
// marshal-error paths.
func TestAppendJSONL(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	t.Run("creates_and_appends", func(t *testing.T) {
		p := filepath.Join(tmp, "append.jsonl")

		// Append first entry — file does not yet exist.
		err := AppendJSONL(p, jsonlItem{ID: "a", Score: 1})
		assert.NoError(t, err)

		// Append second entry.
		err = AppendJSONL(p, jsonlItem{ID: "b", Score: 2})
		assert.NoError(t, err)

		entries, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Equal(t, 2, len(entries))

	})

	t.Run("open_error", func(t *testing.T) {
		// Parent directory does not exist; AppendJSONL should auto-create it.
		p := filepath.Join(tmp, "nodir", "append.jsonl")
		err := AppendJSONL(p, jsonlItem{ID: "x"})
		assert.NoError(t, err)

		items, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Len(t, items, 1)
		assert.Equal(t, "x", items[0].ID)

	})

	t.Run("marshal_error", func(t *testing.T) {
		// A channel cannot be marshaled.
		p := filepath.Join(tmp, "marshal.jsonl")
		err := AppendJSONL(p, make(chan int))
		assert.Error(t, err)
		assert.True(t, strings.Contains(err.Error(), "marshaling"))

	})
}

// TestReadJSONL covers missing file, empty lines, malformed lines, and normal
// reading.
func TestReadJSONL(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	t.Run("file_not_exist", func(t *testing.T) {
		results, err := ReadJSONL[jsonlItem](filepath.Join(tmp, "nope.jsonl"))
		assert.NoError(t, err)
		assert.Nil(t, results)

	})

	t.Run("open_error_not_notexist", func(t *testing.T) {
		// Open a path of the form <file>/<name> where <file> is a regular
		// file, not a directory. This produces an open error that is NOT
		// os.IsNotExist, so ReadJSONL should propagate it.
		blocker := filepath.Join(tmp, "blocker")
		err := os.WriteFile(blocker, []byte("x"), 0o600)
		assert.NoError(t, err)

		_, err = ReadJSONL[jsonlItem](filepath.Join(blocker, "sub.jsonl"))
		if err == nil {
			// Some platforms classify this case as not-exist and ReadJSONL
			// intentionally returns nil,nil for not-exist paths.
			t.Skip("platform returns nil error for file/subpath open; skipping branch assertion")
		}
		assert.True(t, strings.Contains(err.Error(), "opening"))

	})

	t.Run("valid_lines", func(t *testing.T) {
		p := filepath.Join(tmp, "valid.jsonl")
		content := `{"id":"x","score":10}` + "\n" + `{"id":"y","score":20}` + "\n"
		err := os.WriteFile(p, []byte(content), 0o600)
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Equal(t, 2, len(results))

	})

	t.Run("empty_and_bad_lines", func(t *testing.T) {
		p := filepath.Join(tmp, "mixed.jsonl")
		// An empty line and a malformed line should both be skipped.
		content := `{"id":"ok","score":5}` + "\n" +
			"\n" +
			`not valid json` + "\n"
		err := os.WriteFile(p, []byte(content), 0o600)
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Equal(t, 1, len(results))

	})

	t.Run("empty_file", func(t *testing.T) {
		p := filepath.Join(tmp, "empty.jsonl")
		err := os.WriteFile(p, []byte{}, 0o600)
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Equal(t, 0, len(results))

	})

	t.Run("scanner_error_line_too_long", func(t *testing.T) {
		// Write a line exceeding the 16 MiB scanner buffer to trigger
		// scanner.Err() returning bufio.ErrTooLong.
		p := filepath.Join(tmp, "toolong.jsonl")
		// Build a JSON string value larger than 16 MiB.
		// The JSON line must be a single line (no embedded newlines).
		huge := make([]byte, (16<<20)+1)
		for i := range huge {
			huge[i] = 'a'
		}
		// Wrap it as a JSON string in an object so the line is valid-ish JSON
		// but way over the scanner buffer limit.
		line := []byte(`{"id":"` + string(huge) + `","score":0}` + "\n")
		err := os.WriteFile(p, line, 0o600)
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.Error(t, err)
		assert.True(t, strings.Contains(err.Error(), "reading"))

		// results may be nil or empty — either is acceptable.
		_ = results
	})
}

// TestRewriteJSONL covers the normal (temp-file) path, which uses CreateTemp
// in the sibling directory.
func TestRewriteJSONL(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	t.Run("normal", func(t *testing.T) {
		// Seed a file with some content.
		p := filepath.Join(tmp, "rewrite.jsonl")
		seed := []jsonlItem{{ID: "old", Score: 0}}
		err := RewriteJSONL(p, seed)
		assert.NoError(t, err)

		// Now rewrite with new entries.
		entries := []jsonlItem{
			{ID: "a", Score: 10},
			{ID: "b", Score: 20},
		}
		err = RewriteJSONL(p, entries)
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Equal(t, 2, len(results))

	})

	t.Run("empty_entries", func(t *testing.T) {
		p := filepath.Join(tmp, "rewrite_empty.jsonl")
		err := RewriteJSONL(p, []jsonlItem{})
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Equal(t, 0, len(results))

	})

	t.Run("fallback_rewrite_direct", func(t *testing.T) {
		// When RewriteJSONL is given a path whose parent directory does not
		// exist, os.CreateTemp will fail, which triggers rewriteDirect.
		// rewriteDirect will also fail if the parent doesn't exist, so we
		// create the parent first but then pass a path that tricks CreateTemp
		// into looking at a non-existent grandparent.
		//
		// Actually the simplest approach is to call rewriteDirect directly since
		// it is unexported but visible within the same package.
		p := filepath.Join(tmp, "direct.jsonl")
		entries := []jsonlItem{{ID: "d1", Score: 5}}
		err := rewriteDirect(p, entries)
		assert.NoError(t, err)

		results, err := ReadJSONL[jsonlItem](p)
		assert.NoError(t, err)
		assert.Len(t, results, 1)
		assert.Equal(t, "d1", results[0].ID)

	})
}

// TestRewriteDirect_Error verifies rewriteDirect returns an error when the
// target file cannot be created.
func TestRewriteDirect_Error(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	// Path whose parent does not exist.
	p := filepath.Join(tmp, "nosuchdir", "data.jsonl")
	err := rewriteDirect(p, []jsonlItem{{ID: "x"}})
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "creating"))

}

// TestRewriteDirect_EncodeError verifies rewriteDirect returns an error when
// encoding an entry fails. Since rewriteDirect is generic, we instantiate it
// with chan int, which cannot be JSON-encoded.
func TestRewriteDirect_EncodeError(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	p := filepath.Join(tmp, "encode_err.jsonl")
	err := rewriteDirect(p, []chan int{make(chan int)})
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "encoding"))

}

// TestRewriteJSONL_EncodeError verifies the encode-error branch inside the
// temp-file code path of RewriteJSONL.
func TestRewriteJSONL_EncodeError(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	// Place the file in a directory that exists so CreateTemp succeeds, then
	// pass an entry that cannot be encoded to reach the error branch.
	p := filepath.Join(tmp, "encode_err2.jsonl")
	err := RewriteJSONL(p, []chan int{make(chan int)})
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "encoding entry"))

}

// TestRewriteJSONL_DeepPath verifies that RewriteJSONL auto-creates deeply
// nested parent directories when they do not exist.
func TestRewriteJSONL_DeepPath(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	// Use a path with multiple missing parents; RewriteJSONL should create them.
	p := filepath.Join(tmp, "noexist", "sub", "file.jsonl")

	err := RewriteJSONL(p, []jsonlItem{{ID: "fb", Score: 1}})
	assert.NoError(t, err)

	items, err := ReadJSONL[jsonlItem](p)
	assert.NoError(t, err)
	assert.Len(t, items, 1)
	assert.Equal(t, "fb", items[0].ID)

}

// TestIntegration_JSONLRoundTrip exercises AppendJSONL + ReadJSONL +
// RewriteJSONL together.
func TestIntegration_JSONLRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	p := filepath.Join(tmp, "session.jsonl")

	// Append several entries.
	for i := 0; i < 5; i++ {
		err := AppendJSONL(p, jsonlItem{ID: "e", Score: i})
		assert.NoError(t, err)

	}

	all, err := ReadJSONL[jsonlItem](p)
	assert.NoError(t, err)
	assert.Equal(t, 5, len(all))

	// Compact: keep only those with Score >= 2.
	var keep []jsonlItem
	for _, e := range all {
		if e.Score >= 2 {
			keep = append(keep, e)
		}
	}
	err = RewriteJSONL(p, keep)
	assert.NoError(t, err)

	final, err := ReadJSONL[jsonlItem](p)
	assert.NoError(t, err)
	assert.Equal(t, 3, len(final))

}

// blockingFile creates a regular file and returns a path beneath it, so any
// attempt to create that path's parent directory fails on every platform.
func blockingFile(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(file, "sub", "data.jsonl")
}

// TestAppendJSONL_ParentIsFile verifies AppendJSONL reports a directory
// creation error when the parent path runs through a regular file.
func TestAppendJSONL_ParentIsFile(t *testing.T) {
	p := blockingFile(t)
	err := AppendJSONL(p, jsonlItem{ID: "x"})
	assert.ErrorContains(t, err, "creating dir for "+p)
}

// TestAppendJSONL_TargetIsDir verifies AppendJSONL reports an open error when
// the target path is an existing directory.
func TestAppendJSONL_TargetIsDir(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dir.jsonl")
	assert.NoError(t, os.Mkdir(p, 0o700))

	err := AppendJSONL(p, jsonlItem{ID: "x"})
	assert.ErrorContains(t, err, "opening "+p)
	info, statErr := os.Stat(p)
	assert.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

// TestRewriteJSONL_ParentIsFile verifies RewriteJSONL reports a directory
// creation error when the parent path runs through a regular file.
func TestRewriteJSONL_ParentIsFile(t *testing.T) {
	p := blockingFile(t)
	err := RewriteJSONL(p, []jsonlItem{{ID: "x"}})
	assert.ErrorContains(t, err, "creating dir for "+p)
}

// TestRewriteJSONL_TempFallback verifies RewriteJSONL writes the file
// directly when the temp file cannot be created.
func TestRewriteJSONL_TempFallback(t *testing.T) {
	orig := createTempFile
	t.Cleanup(func() { createTempFile = orig })
	createTempFile = func(string, string) (*os.File, error) {
		return nil, os.ErrPermission
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "fallback.jsonl")
	assert.NoError(t, os.WriteFile(p, []byte(`{"id":"old"}`+"\n"), 0o600))

	err := RewriteJSONL(p, []jsonlItem{{ID: "a", Score: 1}, {ID: "b", Score: 2}})
	assert.NoError(t, err)

	items, err := ReadJSONL[jsonlItem](p)
	assert.NoError(t, err)
	assert.Equal(t, []jsonlItem{{ID: "a", Score: 1}, {ID: "b", Score: 2}}, items)
	assertNoRewriteTemps(t, dir)
}

// TestRewriteJSONL_RenameError verifies RewriteJSONL reports a rename error
// and removes its temp file when the target is an existing directory.
func TestRewriteJSONL_RenameError(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "target.jsonl")
	assert.NoError(t, os.Mkdir(p, 0o700))
	assert.NoError(t, os.WriteFile(filepath.Join(p, "keep"), []byte("x"), 0o600))

	err := RewriteJSONL(p, []jsonlItem{{ID: "x"}})
	assert.ErrorContains(t, err, "renaming")
	assertNoRewriteTemps(t, dir)
	_, statErr := os.Stat(filepath.Join(p, "keep"))
	assert.NoError(t, statErr, "existing directory contents must be untouched")
}

// TestRewriteJSONL_EncodeErrorRemovesTemp verifies the encode-error path does
// not leave its temp file behind.
func TestRewriteJSONL_EncodeErrorRemovesTemp(t *testing.T) {
	dir := t.TempDir()
	err := RewriteJSONL(filepath.Join(dir, "x.jsonl"), []chan int{make(chan int)})
	assert.ErrorContains(t, err, "encoding entry")
	assertNoRewriteTemps(t, dir)
}

func assertNoRewriteTemps(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".tmp-rewrite-*"))
	assert.NoError(t, err)
	assert.Empty(t, matches)
}

// TestAppendJSONL_WriteError verifies AppendJSONL reports a write error and
// leaves the existing file unchanged when the opened file rejects writes.
func TestAppendJSONL_WriteError(t *testing.T) {
	orig := openAppendFile
	t.Cleanup(func() { openAppendFile = orig })
	openAppendFile = func(name string, _ int, _ os.FileMode) (*os.File, error) {
		return os.Open(name) // read-only, so Write fails
	}

	p := filepath.Join(t.TempDir(), "readonly.jsonl")
	assert.NoError(t, os.WriteFile(p, []byte(`{"id":"old"}`+"\n"), 0o600))

	err := AppendJSONL(p, jsonlItem{ID: "new"})
	assert.ErrorContains(t, err, "writing to "+p)
	data, readErr := os.ReadFile(p)
	assert.NoError(t, readErr)
	assert.Equal(t, `{"id":"old"}`+"\n", string(data))
}

// useClosedRewriteTemp makes RewriteJSONL's temp file already closed, so
// flushing buffered entries and closing it both fail.
func useClosedRewriteTemp(t *testing.T) {
	t.Helper()
	orig := createTempFile
	t.Cleanup(func() { createTempFile = orig })
	createTempFile = func(dir, pattern string) (*os.File, error) {
		f, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		return f, nil
	}
}

// TestRewriteJSONL_FlushError verifies RewriteJSONL reports a flush error,
// removes its temp file, and leaves the target untouched when buffered
// entries cannot be written.
func TestRewriteJSONL_FlushError(t *testing.T) {
	useClosedRewriteTemp(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "flush.jsonl")
	assert.NoError(t, os.WriteFile(p, []byte(`{"id":"old"}`+"\n"), 0o600))

	err := RewriteJSONL(p, []jsonlItem{{ID: "a", Score: 1}})
	assert.ErrorContains(t, err, "flushing")
	assertNoRewriteTemps(t, dir)
	items, readErr := ReadJSONL[jsonlItem](p)
	assert.NoError(t, readErr)
	assert.Equal(t, []jsonlItem{{ID: "old"}}, items)
}

// TestRewriteJSONL_CloseError verifies RewriteJSONL reports a temp-file close
// error, removes the temp file, and leaves the target untouched.
func TestRewriteJSONL_CloseError(t *testing.T) {
	useClosedRewriteTemp(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "close.jsonl")
	assert.NoError(t, os.WriteFile(p, []byte(`{"id":"old"}`+"\n"), 0o600))

	// No entries means nothing is buffered, so Flush succeeds and Close fails.
	err := RewriteJSONL(p, []jsonlItem{})
	assert.ErrorContains(t, err, "closing temp")
	assertNoRewriteTemps(t, dir)
	items, readErr := ReadJSONL[jsonlItem](p)
	assert.NoError(t, readErr)
	assert.Equal(t, []jsonlItem{{ID: "old"}}, items)
}
