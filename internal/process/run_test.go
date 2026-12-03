package process

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestRunHelperProcess is not a real test: the tests below run the test binary
// as a child that behaves as AVIARY_RUN_HELPER asks.
func TestRunHelperProcess(_ *testing.T) {
	switch os.Getenv("AVIARY_RUN_HELPER") {
	case "":
		return
	case "output":
		_, _ = os.Stdout.WriteString("to stdout\n")
		_, _ = os.Stderr.WriteString("to stderr\n")
		os.Exit(0)
	case "fail":
		_, _ = os.Stderr.WriteString("failing\n")
		os.Exit(3)
	case "sleep":
		time.Sleep(60 * time.Second)
		os.Exit(0)
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
}

func helperCommand(mode string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunHelperProcess$")
	cmd.Env = append(os.Environ(), "AVIARY_RUN_HELPER="+mode)
	return cmd
}

func tracked(cmd *exec.Cmd) bool {
	for _, c := range childProcesses.commands() {
		if c == cmd {
			return true
		}
	}
	return false
}

func missingBinary(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "no-such-binary")
}

func TestCombinedOutputInterleavesStdoutAndStderr(t *testing.T) {
	cmd := helperCommand("output")
	output, err := CombinedOutput(cmd)
	if err != nil {
		t.Fatalf("combined output: %v", err)
	}
	got := strings.ReplaceAll(string(output), "\r\n", "\n")
	if !strings.Contains(got, "to stdout\n") || !strings.Contains(got, "to stderr\n") {
		t.Fatalf("output = %q, want both streams", got)
	}
	if tracked(cmd) {
		t.Fatal("finished process is still tracked")
	}
}

func TestCombinedOutputReportsNonZeroExit(t *testing.T) {
	output, err := CombinedOutput(helperCommand("fail"))
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("err = %v, want exit status 3", err)
	}
	if !strings.Contains(string(output), "failing") {
		t.Fatalf("output = %q, want the child's stderr", output)
	}
}

func TestRunSucceedsAndStopsTracking(t *testing.T) {
	cmd := helperCommand("output")
	if err := Run(cmd); err != nil {
		t.Fatalf("run: %v", err)
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		t.Fatalf("process state = %v, want success", cmd.ProcessState)
	}
	if tracked(cmd) {
		t.Fatal("finished process is still tracked")
	}
}

func TestRunReportsNonZeroExit(t *testing.T) {
	cmd := helperCommand("fail")
	err := Run(cmd)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("err = %v, want exit status 3", err)
	}
	if tracked(cmd) {
		t.Fatal("failed process is still tracked")
	}
}

func TestStartMissingBinaryFailsWithoutTracking(t *testing.T) {
	cmd := exec.Command(missingBinary(t))
	if err := Start(cmd); err == nil {
		t.Fatal("start of a missing binary succeeded")
	}
	if cmd.Process != nil {
		t.Fatal("a process was created for a missing binary")
	}
	if tracked(cmd) {
		t.Fatal("process that never started is tracked")
	}
}

func TestRunMissingBinaryReturnsStartError(t *testing.T) {
	cmd := exec.Command(missingBinary(t))
	if err := Run(cmd); err == nil {
		t.Fatal("run of a missing binary succeeded")
	}
	if tracked(cmd) {
		t.Fatal("process that never started is tracked")
	}
}

func TestStartDetachedMissingBinaryFails(t *testing.T) {
	reaped, err := StartDetached(exec.Command(missingBinary(t)))
	if err == nil {
		t.Fatal("detached start of a missing binary succeeded")
	}
	if reaped != nil {
		t.Fatal("got a reaped channel for a child that never started")
	}
}

func TestKillEndsARunningChild(t *testing.T) {
	cmd := helperCommand("sleep")
	if err := Start(cmd); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = Stop(cmd) })
	if err := Kill(cmd); err != nil {
		t.Fatalf("kill running child: %v", err)
	}
	waited := make(chan error, 1)
	go func() { waited <- Wait(cmd) }()
	select {
	case err := <-waited:
		if err == nil {
			t.Fatal("killed child exited normally")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("killed child never exited")
	}
	if cmd.ProcessState == nil || cmd.ProcessState.Success() {
		t.Fatalf("process state = %v, want a failed exit", cmd.ProcessState)
	}
	if tracked(cmd) {
		t.Fatal("killed process is still tracked")
	}
}

func TestKillAlreadyExitedChildReportsDone(t *testing.T) {
	cmd := helperCommand("output")
	if err := Run(cmd); err != nil {
		t.Fatalf("run: %v", err)
	}
	if err := Kill(cmd); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("kill exited child = %v, want os.ErrProcessDone", err)
	}
}

func TestKillNeverStartedChildReportsDone(t *testing.T) {
	if err := Kill(exec.Command(missingBinary(t))); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("kill unstarted child = %v, want os.ErrProcessDone", err)
	}
}

func TestStopNeverStartedChildIsANoOp(t *testing.T) {
	if err := Stop(nil); err != nil {
		t.Fatalf("stop nil: %v", err)
	}
	if err := Stop(exec.Command(missingBinary(t))); err != nil {
		t.Fatalf("stop unstarted: %v", err)
	}
}

func TestExitAfterReapingReapsBeforeExiting(t *testing.T) {
	cmd := helperCommand("sleep")
	if err := Start(cmd); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = Stop(cmd) })
	var trackedAtExit bool
	codes := []int{}
	previous := exitProcess
	exitProcess = func(code int) {
		trackedAtExit = tracked(cmd)
		codes = append(codes, code)
	}
	t.Cleanup(func() { exitProcess = previous })

	ExitAfterReaping(7)

	if len(codes) != 1 || codes[0] != 7 {
		t.Fatalf("exit codes = %v, want [7]", codes)
	}
	if trackedAtExit {
		t.Fatal("child was still tracked when aviary exited")
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case err := <-waited:
		if err == nil {
			t.Fatal("reaped child exited normally")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("child survived ExitAfterReaping")
	}
}
