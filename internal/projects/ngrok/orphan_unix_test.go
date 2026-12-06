//go:build !windows

package ngrok

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/process"
)

// The sweep is only as good as the process list it reads, so exercise the real
// platform lister and terminator against a process this test owns.
func TestPlatformProcessSweepFindsAndStopsARealProcess(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := process.Start(cmd); err != nil {
		t.Fatalf("start child process: %v", err)
	}
	reaped := make(chan struct{})
	go func() {
		defer close(reaped)
		_ = process.Wait(cmd)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-reaped
	})
	pid := cmd.Process.Pid

	processes, err := platformRunningProcesses()
	if err != nil {
		t.Fatalf("list running processes: %v", err)
	}
	found := false
	for _, entry := range processes {
		if entry.pid == pid {
			found = true
			if entry.ppid != os.Getpid() {
				t.Fatalf("process %d reported parent %d, want %d", pid, entry.ppid, os.Getpid())
			}
		}
	}
	if !found {
		t.Fatalf("process list did not include child %d", pid)
	}

	if err := platformTerminateProcess(pid); err != nil {
		t.Fatalf("terminate process %d: %v", pid, err)
	}
	if !waitFor(t, 5*time.Second, func() bool {
		select {
		case <-reaped:
			return true
		default:
			return false
		}
	}) {
		t.Fatalf("process %d survived the sweep", pid)
	}
}

func TestPlatformRunningProcessesReportsMissingPS(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	processes, err := platformRunningProcesses()
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, exec.ErrNotFound)
	}
	if processes != nil {
		t.Fatalf("processes = %v, want none", processes)
	}
}

func TestPlatformTerminateProcessReportsExitedProcess(t *testing.T) {
	cmd := exec.Command("true")
	if err := process.Start(cmd); err != nil {
		t.Fatalf("start child process: %v", err)
	}
	pid := cmd.Process.Pid
	if err := process.Wait(cmd); err != nil {
		t.Fatalf("wait for child process: %v", err)
	}

	if err := platformTerminateProcess(pid); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("error = %v, want %v", err, syscall.ESRCH)
	}
}

func TestPlatformTerminateProcessKillsProcessIgnoringSIGTERM(t *testing.T) {
	// An ignored signal stays ignored across exec, so the child is a single
	// process that only SIGKILL can stop.
	cmd := exec.Command("sh", "-c", `trap "" TERM; echo ready; exec sleep 60`)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("open child stdout: %v", err)
	}
	if err := process.Start(cmd); err != nil {
		t.Fatalf("start child process: %v", err)
	}
	waited := false
	t.Cleanup(func() {
		if !waited {
			_ = cmd.Process.Kill()
			_ = process.Wait(cmd)
		}
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("child reported %q, %v, want ready", line, err)
	}

	if err := platformTerminateProcess(cmd.Process.Pid); err != nil {
		t.Fatalf("terminate process %d: %v", cmd.Process.Pid, err)
	}
	waitErr := process.Wait(cmd)
	waited = true
	var exitErr *exec.ExitError
	if !errors.As(waitErr, &exitErr) {
		t.Fatalf("wait error = %v, want an exit error", waitErr)
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatalf("child ended with %v, want %v", exitErr, syscall.SIGKILL)
	}
}
