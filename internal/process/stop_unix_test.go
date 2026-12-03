//go:build !windows

package process

import (
	"bufio"
	"syscall"
	"testing"
	"time"
)

// A child that ignores the polite termination request is killed once
// stopGrace runs out, and Stop still reports the stop as a success.
func TestStopKillsAChildThatIgnoresTerminate(t *testing.T) {
	cmd := helperCommand("ignore-term")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := Start(cmd); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = Kill(cmd) })
	// Wait until the child has installed its SIGTERM handler, or the polite
	// request could kill it before it gets the chance to ignore it.
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("child did not report ready: %q, %v", line, err)
	}

	started := time.Now()
	if err := Stop(cmd); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if elapsed := time.Since(started); elapsed < stopGrace {
		t.Fatalf("stop returned after %v, before the %v grace period: SIGTERM was not ignored", elapsed, stopGrace)
	}
	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatalf("process state = %v, want killed by SIGKILL", cmd.ProcessState)
	}
	if tracked(cmd) {
		t.Fatal("stopped process is still tracked")
	}
}

// A second shutdown signal while prepare is still running reaps every owned
// subprocess and exits at once instead of waiting for prepare to finish.
func TestShutdownContextSecondSignalDuringPrepareExits(t *testing.T) {
	cmd := helperCommand("sleep")
	if err := Start(cmd); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = Stop(cmd) })

	type exit struct {
		code          int
		trackedAtExit bool
	}
	// The fake exit returns, so ShutdownContext's goroutine carries on past
	// it; only the first exit it reports is the one under test.
	exited := make(chan exit, 2)
	previous := exitProcess
	exitProcess = func(code int) { exited <- exit{code, tracked(cmd)} }
	t.Cleanup(func() { exitProcess = previous })

	preparing := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	_, stop := ShutdownContext(func() {
		close(preparing)
		<-release
	})
	t.Cleanup(stop)

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case <-preparing:
	case <-time.After(5 * time.Second):
		t.Fatal("first SIGHUP did not run prepare")
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-exited:
		if got.code != 1 {
			t.Fatalf("exit code = %d, want 1", got.code)
		}
		if got.trackedAtExit {
			t.Fatal("child was still tracked when aviary exited")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second SIGHUP during prepare did not exit")
	}
}
