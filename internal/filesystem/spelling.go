package filesystem

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

// onDiskPath returns an existing, symlink-free path with each name spelled as
// its directory lists it. A case-insensitive filesystem opens the same file
// under other spellings, which filepath.EvalSymlinks keeps except on Windows.
func onDiskPath(path string) string {
	parent := filepath.Dir(path)
	if runtime.GOOS == "windows" || parent == path {
		return path
	}
	return filepath.Join(onDiskPath(parent), onDiskName(path))
}

// onDiskName returns the name path's directory lists it under, or the name as
// given when the directory cannot be read.
func onDiskName(path string) string {
	dir, name := filepath.Dir(path), filepath.Base(path)
	f, err := os.Open(dir)
	if err != nil {
		return name
	}
	defer f.Close() //nolint:errcheck
	var names []string
	for {
		batch, err := f.Readdirnames(1024)
		if slices.Contains(batch, name) {
			return name
		}
		names = append(names, batch...)
		if err != nil {
			break
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return name
	}
	// Names that differ only in case come first, so that another hard link to
	// the same file is not taken for it. The rest covers Unicode spellings.
	for _, caseOnly := range []bool{true, false} {
		for _, candidate := range names {
			if strings.EqualFold(candidate, name) != caseOnly {
				continue
			}
			if other, err := os.Lstat(filepath.Join(dir, candidate)); err == nil && os.SameFile(info, other) {
				return candidate
			}
		}
	}
	return name
}

// ignoresCase reports whether the filesystem holding path ignores letter case,
// judged by its nearest existing ancestor (or itself) whose name has letters.
func ignoresCase(path string) bool {
	for {
		dir, name := filepath.Dir(path), filepath.Base(path)
		if dir == path {
			return false
		}
		if swapped := swapCase(name); swapped != name {
			if info, err := os.Lstat(path); err == nil {
				other, err := os.Lstat(filepath.Join(dir, swapped))
				return err == nil && os.SameFile(info, other)
			}
		}
		path = dir
	}
}

func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, s)
}
