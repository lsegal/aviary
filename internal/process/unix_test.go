//go:build !windows

package process

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// A child reading aviary's terminal stays in aviary's process group, so it is
// not stopped with SIGTTIN; any other stdin gets a group of its own.
func TestIsolateProcessTreeKeepsTerminalStdinInGroup(t *testing.T) {
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close() })

	original := isTerminal
	t.Cleanup(func() { isTerminal = original })
	var checked uintptr
	isTerminal = func(fd uintptr) bool {
		checked = fd
		return true
	}

	cmd := exec.Command("true")
	cmd.Stdin = stdin
	isolateProcessTree(cmd)
	if checked != stdin.Fd() {
		t.Fatalf("isTerminal checked fd %d, want stdin fd %d", checked, stdin.Fd())
	}
	if cmd.SysProcAttr != nil {
		t.Fatalf("SysProcAttr = %+v, want nil for a terminal stdin", cmd.SysProcAttr)
	}

	isTerminal = func(uintptr) bool { return false }
	cmd = exec.Command("true")
	cmd.Stdin = stdin
	isolateProcessTree(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Fatalf("SysProcAttr = %+v, want Setpgid for a non-terminal stdin", cmd.SysProcAttr)
	}
}

// reapLeftovers never kills aviary's own process group, even when a command
// claims it as its isolated group.
func TestReapLeftoversSkipsOwnProcessGroup(t *testing.T) {
	own, err := os.FindProcess(syscall.Getpgrp())
	if err != nil {
		t.Fatal(err)
	}
	cmd := &exec.Cmd{Process: own, SysProcAttr: &syscall.SysProcAttr{Setpgid: true}}
	if pids := reapLeftovers(cmd); pids != nil {
		t.Fatalf("reapLeftovers(own group) = %v, want nil", pids)
	}
}

// Once a child's whole group has exited there is nothing left to kill, and
// reapLeftovers reports no leftovers.
func TestReapLeftoversReportsNothingForExitedGroup(t *testing.T) {
	cmd := exec.Command("true")
	isolateProcessTree(cmd)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(-cmd.Process.Pid, 0); err == nil {
		t.Fatalf("process group %d still exists after the child exited", cmd.Process.Pid)
	}
	if pids := reapLeftovers(cmd); pids != nil {
		t.Fatalf("reapLeftovers(exited group) = %v, want nil", pids)
	}
}
