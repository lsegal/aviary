//go:build !windows

package process

import (
	"bytes"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A child that exits while a background process it started still holds its
// output has that process killed once WaitDelay expires, and the reaped PID
// logged (#1122).
func TestWaitReapsLeftoversHoldingOutput(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	var output bytes.Buffer
	cmd := exec.Command("sh", "-c", "sleep 30 & echo $!")
	cmd.Stdout = &output
	cmd.WaitDelay = 200 * time.Millisecond
	if err := Start(cmd); err != nil {
		t.Fatal(err)
	}
	if err := Wait(cmd); !CleanupTimedOut(err) {
		t.Fatalf("Wait() = %v, want the WaitDelay expiry", err)
	}
	leftover, err := strconv.Atoi(strings.TrimSpace(output.String()))
	if err != nil {
		t.Fatalf("leftover PID %q: %v", output.String(), err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(leftover, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("leftover process %d is still running", leftover)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(logs.String(), strconv.Itoa(leftover)) {
		t.Fatalf("logs = %q, want the reaped PID %d", logs.String(), leftover)
	}
}

// A command that never started has no process group to reap.
func TestReapLeftoversIgnoresUnstartedCommands(t *testing.T) {
	unstarted := exec.Command("sleep", "30")
	isolateProcessTree(unstarted)
	for name, cmd := range map[string]*exec.Cmd{"nil": nil, "unstarted": unstarted} {
		if pids := reapLeftovers(cmd); pids != nil {
			t.Errorf("reapLeftovers(%s command) = %v, want nil", name, pids)
		}
	}
}

// A child that shares aviary's process group is left alone, because killing
// its group would take aviary down too.
func TestReapLeftoversSparesChildInSharedGroup(t *testing.T) {
	cmd := exec.Command("cat")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pids := reapLeftovers(cmd)
	// cat exits cleanly at end of input only when nothing killed it.
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Errorf("child exited with %v, want it to survive until its input closed", err)
	}
	if pids != nil {
		t.Errorf("reapLeftovers() = %v, want nil", pids)
	}
}

func TestGroupMembers(t *testing.T) {
	pgid := syscall.Getpgrp()
	if pids := groupMembers(pgid); !slices.Contains(pids, os.Getpid()) {
		t.Fatalf("groupMembers(%d) = %v, want it to include this process %d", pgid, pids, os.Getpid())
	}
	t.Setenv("PATH", t.TempDir())
	if pids := groupMembers(pgid); pids != nil {
		t.Fatalf("groupMembers(%d) without ps = %v, want nil", pgid, pids)
	}
}
