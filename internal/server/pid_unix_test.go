//go:build !windows

package server

import (
	"os"
	"testing"

	"github.com/lsegal/aviary/internal/testenv"
)

func TestPidAliveRunningProcess(t *testing.T) {
	if !pidAlive(os.Getpid()) {
		t.Error("pidAlive = false for the test's own process")
	}
}

// PID 1 always runs. Unless the test runs as root, signaling it fails with
// EPERM, which still means the process exists.
func TestPidAliveProcessOfAnotherUser(t *testing.T) {
	if !pidAlive(1) {
		t.Error("pidAlive = false for PID 1")
	}
}

func TestPidAliveExitedProcess(t *testing.T) {
	if pid := testenv.ExitedPID(t); pidAlive(pid) {
		t.Errorf("pidAlive(%d) = true for an exited child", pid)
	}
}
