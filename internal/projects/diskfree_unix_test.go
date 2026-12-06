//go:build !windows

package projects

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDiskFreeBytesExistingDirectory(t *testing.T) {
	if _, err := diskFreeBytes(t.TempDir()); err != nil {
		t.Fatalf("diskFreeBytes on an existing directory: %v", err)
	}
}

func TestDiskFreeBytesMissingPath(t *testing.T) {
	free, err := diskFreeBytes(filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("diskFreeBytes error = %v, want os.ErrNotExist", err)
	}
	if free != 0 {
		t.Fatalf("diskFreeBytes = %d on error, want 0", free)
	}
}
