package filesystem

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// fakeFS stands in for a case-insensitive filesystem, so the spelling lookups
// run the same way on every CI host.
type fakeFS struct {
	listings map[string][][]string // directory -> Readdirnames batches
	listErr  map[string]error      // returned with a directory's last batch
	files    map[string]string     // every spelling that opens -> file identity
	lstatErr map[string]error      // forced Lstat failures
	lstats   []string              // paths passed to Lstat, in order
}

type fakeInfo struct {
	fs.FileInfo
	id string
}

type fakeDir struct {
	batches [][]string
	err     error
}

func (d *fakeDir) Readdirnames(int) ([]string, error) {
	if len(d.batches) == 0 {
		return nil, io.EOF
	}
	batch := d.batches[0]
	d.batches = d.batches[1:]
	if len(d.batches) == 0 && d.err != nil {
		return batch, d.err
	}
	return batch, nil
}

func (d *fakeDir) Close() error { return nil }

func useFakeFS(t *testing.T, f *fakeFS) *fakeFS {
	t.Helper()
	oldOpen, oldLstat, oldSame := openDir, lstat, sameFile
	t.Cleanup(func() { openDir, lstat, sameFile = oldOpen, oldLstat, oldSame })
	openDir = func(name string) (dirLister, error) {
		batches, ok := f.listings[name]
		if !ok {
			return nil, os.ErrNotExist
		}
		return &fakeDir{batches: append([][]string(nil), batches...), err: f.listErr[name]}, nil
	}
	lstat = func(name string) (os.FileInfo, error) {
		f.lstats = append(f.lstats, name)
		if err := f.lstatErr[name]; err != nil {
			return nil, err
		}
		if id, ok := f.files[name]; ok {
			return fakeInfo{id: id}, nil
		}
		return nil, os.ErrNotExist
	}
	sameFile = func(a, b os.FileInfo) bool {
		return a.(fakeInfo).id == b.(fakeInfo).id
	}
	return f
}

var fakeRoot = filepath.Join(string(filepath.Separator), "ws")

func fakePath(names ...string) string {
	return filepath.Join(append([]string{fakeRoot}, names...)...)
}

func TestOnDiskNameUnreadableDirectoryKeepsName(t *testing.T) {
	f := useFakeFS(t, &fakeFS{})
	assert.Equal(t, "Readme.MD", onDiskName(fakePath("Readme.MD")))
	assert.Empty(t, f.lstats, "nothing to compare without a listing")
}

func TestOnDiskNameListedNameTakesFastPath(t *testing.T) {
	f := useFakeFS(t, &fakeFS{
		listings: map[string][][]string{fakeRoot: {{"a", "b"}, {"README.md", "c"}}},
	})
	assert.Equal(t, "README.md", onDiskName(fakePath("README.md")))
	assert.Empty(t, f.lstats, "a listed name needs no Lstat")
}

func TestOnDiskNameCaseOnlyMatch(t *testing.T) {
	useFakeFS(t, &fakeFS{
		listings: map[string][][]string{fakeRoot: {{"other.txt", "README.md"}}},
		files: map[string]string{
			fakePath("other.txt"): "other",
			fakePath("README.md"): "readme",
			fakePath("readme.MD"): "readme",
		},
	})
	assert.Equal(t, "README.md", onDiskName(fakePath("readme.MD")))
}

func TestOnDiskNameCaseOnlyMatchBeatsHardLink(t *testing.T) {
	useFakeFS(t, &fakeFS{
		// The hard link is listed first, so only the case-only pass keeps it out.
		listings: map[string][][]string{fakeRoot: {{"alias", "key.txt"}}},
		files: map[string]string{
			fakePath("alias"):   "key",
			fakePath("key.txt"): "key",
			fakePath("KEY.TXT"): "key",
		},
	})
	assert.Equal(t, "key.txt", onDiskName(fakePath("KEY.TXT")))
}

func TestOnDiskNameUnicodeSpellingAfterCaseOnlyPass(t *testing.T) {
	nfc, nfd := "café", "café"
	useFakeFS(t, &fakeFS{
		// CAFÉ folds to the requested name but is another file; the decomposed
		// spelling is the same file and is found by the second pass.
		listings: map[string][][]string{fakeRoot: {{"CAFÉ", nfd}}},
		files: map[string]string{
			fakePath("CAFÉ"): "upper",
			fakePath(nfd):         "cafe",
			fakePath(nfc):         "cafe",
		},
	})
	assert.Equal(t, nfd, onDiskName(fakePath(nfc)))
}

func TestOnDiskNameLstatFailureKeepsName(t *testing.T) {
	f := useFakeFS(t, &fakeFS{
		listings: map[string][][]string{fakeRoot: {{"README.md"}}},
		files:    map[string]string{fakePath("README.md"): "readme"},
		lstatErr: map[string]error{fakePath("readme.md"): errors.New("permission denied")},
	})
	assert.Equal(t, "readme.md", onDiskName(fakePath("readme.md")))
	assert.Equal(t, []string{fakePath("readme.md")}, f.lstats, "candidates are skipped once the file itself fails")
}

func TestOnDiskNameMissingFileKeepsName(t *testing.T) {
	useFakeFS(t, &fakeFS{
		listings: map[string][][]string{fakeRoot: {{"README.md"}}},
		files:    map[string]string{fakePath("README.md"): "readme"},
	})
	assert.Equal(t, "new.txt", onDiskName(fakePath("new.txt")))
}

func TestOnDiskNameNoCandidateIsSameFile(t *testing.T) {
	useFakeFS(t, &fakeFS{
		listings: map[string][][]string{fakeRoot: {{"README.md", "gone"}}},
		files: map[string]string{
			fakePath("README.md"): "readme",
			fakePath("Readme.md"): "other", // opens, but as a different file
		},
	})
	assert.Equal(t, "Readme.md", onDiskName(fakePath("Readme.md")))
}

func TestOnDiskNameReadErrorUsesNamesReadSoFar(t *testing.T) {
	useFakeFS(t, &fakeFS{
		listings: map[string][][]string{fakeRoot: {{"a"}, {"Notes.txt"}}},
		listErr:  map[string]error{fakeRoot: errors.New("read failed")},
		files: map[string]string{
			fakePath("a"):         "a",
			fakePath("Notes.txt"): "notes",
			fakePath("notes.txt"): "notes",
		},
	})
	assert.Equal(t, "Notes.txt", onDiskName(fakePath("notes.txt")))
}

func TestIgnoresCaseNoLettersUpToRoot(t *testing.T) {
	f := useFakeFS(t, &fakeFS{})
	assert.False(t, ignoresCase(filepath.Join(string(filepath.Separator), "1", "2")))
	assert.Empty(t, f.lstats, "names without letters are never probed")
}

func TestIgnoresCaseSwappedTwinMissing(t *testing.T) {
	useFakeFS(t, &fakeFS{
		files: map[string]string{fakePath("Dir"): "dir", fakePath("Dir", "123"): "num"},
	})
	assert.False(t, ignoresCase(fakePath("Dir", "123")))
}

func TestIgnoresCaseSwappedTwinIsSameFile(t *testing.T) {
	f := useFakeFS(t, &fakeFS{
		// Missing names are skipped up to the nearest existing ancestor.
		files: map[string]string{fakeRoot: "ws", filepath.Join(string(filepath.Separator), "WS"): "ws"},
	})
	assert.True(t, ignoresCase(fakePath("Missing", "x")))
	assert.Equal(t, []string{
		fakePath("Missing", "x"), fakePath("Missing"), fakeRoot, filepath.Join(string(filepath.Separator), "WS"),
	}, f.lstats)
}

func TestIgnoresCaseSwappedTwinIsOtherFile(t *testing.T) {
	useFakeFS(t, &fakeFS{
		files: map[string]string{fakePath(".env"): "lower", fakePath(".ENV"): "upper"},
	})
	assert.False(t, ignoresCase(fakePath(".env")))
}
