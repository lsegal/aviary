//go:build !windows

package sharedfile

import "os"

// Open opens path for reading. Outside Windows an open file never blocks its
// deletion or replacement.
func Open(path string) (*os.File, error) {
	return os.Open(path)
}
