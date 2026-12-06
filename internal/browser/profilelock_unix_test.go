//go:build !windows

package browser

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

func TestLockFileWrapsOtherErrors(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "lock"))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	err = lockFile(file)
	if !errors.Is(err, syscall.EBADF) {
		t.Fatalf("lockFile on a closed file = %v, want wrapped EBADF", err)
	}
	if errors.Is(err, ErrProfileLocked) {
		t.Fatalf("lockFile on a closed file = %v, must not report a held lock", err)
	}
}

func TestChromeHoldsProfileLockTargets(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(os.Getpid())

	for _, tc := range []struct {
		name   string
		target string
		want   bool
	}{
		{"no dash", "nodash", false},
		{"another host", "other-" + host + "-" + pid, false},
		{"non-numeric pid", host + "-abc", false},
		{"zero pid", host + "-0", false},
		{"live process", host + "-" + pid, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile := t.TempDir()
			if err := os.Symlink(tc.target, filepath.Join(profile, chromeSingletonLock)); err != nil {
				t.Fatal(err)
			}
			if got := chromeHoldsProfile(profile); got != tc.want {
				t.Fatalf("chromeHoldsProfile with lock %q = %v, want %v", tc.target, got, tc.want)
			}
		})
	}
}
