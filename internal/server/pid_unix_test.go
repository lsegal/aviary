//go:build !windows

package server

import (
	"os"
	"os/exec"
	"testing"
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
	// -test.run=^$ makes the test binary exit without running any test.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run child: %v", err)
	}
	if pid := cmd.Process.Pid; pidAlive(pid) {
		t.Errorf("pidAlive(%d) = true for an exited child", pid)
	}
}
