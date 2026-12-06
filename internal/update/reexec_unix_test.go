//go:build !windows

package update

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

const reexecHelperEnv = "AVIARY_TEST_REEXEC_HELPER"

func TestReexecMissingExecutable(t *testing.T) {
	err := Reexec(filepath.Join(t.TempDir(), "missing"), []string{"serve"}, os.Environ())
	if !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("Reexec error = %v, want ENOENT", err)
	}
}

// TestReexecReplacesProcess runs Reexec in a child test binary, because a
// successful exec would replace the process running the tests.
func TestReexecReplacesProcess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestReexecHelperProcess$") //nolint:gosec
	cmd.Env = append(os.Environ(), reexecHelperEnv+"=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("helper process: %v\nstdout: %s\nstderr: %s", err, &stdout, &stderr)
	}

	want := strings.Join([]string{
		strconv.Itoa(cmd.Process.Pid),
		"2",
		"first",
		"second arg",
		"new value",
		"unset",
	}, "\n") + "\n"
	if got := stdout.String(); got != want {
		t.Fatalf("output after exec = %q, want %q", got, want)
	}
}

// TestReexecHelperProcess is the child of TestReexecReplacesProcess. The shell
// it becomes prints its PID, arguments and environment; the helper variable is
// unset there because Reexec passes only the given environment.
func TestReexecHelperProcess(t *testing.T) {
	if os.Getenv(reexecHelperEnv) != "1" {
		t.Skip("only runs as the child of TestReexecReplacesProcess")
	}
	script := `printf '%s\n' "$$" "$#" "$@" "$REEXEC_VALUE" "${` + reexecHelperEnv + `-unset}"`
	err := Reexec("/bin/sh", []string{"-c", script, "sh", "first", "second arg"}, []string{"REEXEC_VALUE=new value"})
	t.Fatalf("Reexec returned: %v", err)
}
