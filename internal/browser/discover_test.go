package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultStatBinaryReportsExistence(t *testing.T) {
	existing := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(existing, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	if err := statBinary(existing); err != nil {
		t.Fatalf("statBinary(%q) = %v, want nil", existing, err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if err := statBinary(missing); !os.IsNotExist(err) {
		t.Fatalf("statBinary(%q) = %v, want a not-exist error", missing, err)
	}
}

// fakeCandidates replaces the well-known install locations and makes every
// PATH lookup fail, recording each path statBinary is asked about.
func fakeCandidates(t *testing.T, candidates []string) *[]string {
	t.Helper()
	previousLook, previousStat, previousCandidates := lookPath, statBinary, candidatePaths
	t.Cleanup(func() { lookPath, statBinary, candidatePaths = previousLook, previousStat, previousCandidates })
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	candidatePaths = func() []string { return candidates }
	var statted []string
	stat := previousStat
	statBinary = func(path string) error {
		statted = append(statted, path)
		return stat(path)
	}
	return &statted
}

func TestFindBinarySkipsEmptyCandidatePaths(t *testing.T) {
	installed := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(installed, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	statted := fakeCandidates(t, []string{"", installed})
	path, err := FindBinary("")
	if err != nil {
		t.Fatalf("FindBinary: %v", err)
	}
	if path != installed {
		t.Fatalf("found %q, want %q", path, installed)
	}
	if len(*statted) != 1 || (*statted)[0] != installed {
		t.Fatalf("statBinary called with %q, want only %q", *statted, installed)
	}
}

func TestFindBinaryReportsNotFoundWhenEveryCandidateFails(t *testing.T) {
	dir := t.TempDir()
	missing := []string{"", filepath.Join(dir, "chrome"), filepath.Join(dir, "msedge")}
	statted := fakeCandidates(t, missing)
	path, err := FindBinary("")
	if err == nil {
		t.Fatalf("FindBinary returned %q, want an error", path)
	}
	if !strings.Contains(err.Error(), "no Chrome, Chromium or Edge installation found") {
		t.Fatalf("error %q does not report the missing browser", err)
	}
	if len(*statted) != 2 {
		t.Fatalf("statBinary called with %q, want the two non-empty candidates", *statted)
	}
}
