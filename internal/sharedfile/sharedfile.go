// Package sharedfile reads files without blocking others from deleting or
// replacing them, which a plain os.Open does on Windows.
package sharedfile

import "io"

// ReadFile reads the whole file at path through Open.
func ReadFile(path string) ([]byte, error) {
	f, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck
	return io.ReadAll(f)
}
