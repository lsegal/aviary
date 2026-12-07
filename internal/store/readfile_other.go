//go:build !windows

package store

import "os"

// replaceFile renames oldpath over newpath.
func replaceFile(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
