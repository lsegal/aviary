package projects

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/process"
	"github.com/lsegal/aviary/internal/projects/core"
)

// checkpointHelperEnv makes the test binary a stand-in agent: "hang" just
// waits, and any other value names a file it appends a heartbeat byte to every
// few milliseconds, so a test can see the process stop while it is paused.
const checkpointHelperEnv = "AVIARY_CHECKPOINT_HELPER"

func TestCheckpointHelperProcess(_ *testing.T) {
	mode := os.Getenv(checkpointHelperEnv)
	if mode == "" {
		return
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if mode != "hang" {
			file, err := os.OpenFile(mode, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err == nil {
				_, _ = file.Write([]byte{'.'})
				_ = file.Close()
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	os.Exit(0)
}

func checkpointHelperArgs() []string {
	return []string{"-test.run=^TestCheckpointHelperProcess$"}
}

// startHeartbeat starts a stand-in agent that keeps writing to the returned
// file, and waits until it has started writing.
func startHeartbeat(t *testing.T) (*exec.Cmd, string) {
	t.Helper()
	heartbeat := filepath.Join(t.TempDir(), "heartbeat")
	cmd := exec.Command(os.Args[0], checkpointHelperArgs()...)
	cmd.Env = append(os.Environ(), checkpointHelperEnv+"="+heartbeat)
	if err := process.Start(cmd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = process.Kill(cmd)
		_ = process.Wait(cmd)
	})
	deadline := time.Now().Add(20 * time.Second)
	for heartbeatSize(heartbeat) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("stand-in agent never started writing")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cmd, heartbeat
}

func heartbeatSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// assertHeartbeatStopped checks the stand-in agent writes nothing more once
// any write in flight when it was paused has landed.
func assertHeartbeatStopped(t *testing.T, path string) {
	t.Helper()
	time.Sleep(200 * time.Millisecond)
	before := heartbeatSize(path)
	time.Sleep(400 * time.Millisecond)
	if after := heartbeatSize(path); after != before {
		t.Fatalf("paused agent kept running: heartbeat grew from %d to %d bytes", before, after)
	}
}

// Pausing the checkpoint stops a running agent's process.
func TestActiveAgentsPauseAllPausesRunningAgent(t *testing.T) {
	cmd, heartbeat := startHeartbeat(t)
	agents := &activeAgents{}
	run := agents.add(Issue{Target: "o/r", Number: 3}, "/tmp/clone")
	agents.started(run, cmd)
	runs := agents.pauseAll()
	if len(runs) != 1 || runs[0].Number != 3 || runs[0].Checkout != "/tmp/clone" {
		t.Fatalf("runs = %+v", runs)
	}
	assertHeartbeatStopped(t, heartbeat)
}

// An agent that starts after the checkpoint paused everything is paused at
// once, so no new work begins during shutdown.
func TestActiveAgentsPausesAgentStartedDuringCheckpoint(t *testing.T) {
	agents := &activeAgents{}
	if runs := agents.pauseAll(); len(runs) != 0 {
		t.Fatalf("runs = %+v", runs)
	}
	cmd, heartbeat := startHeartbeat(t)
	run := agents.add(Issue{Target: "o/r", Number: 8}, "")
	agents.started(run, cmd)
	if run.cmd != cmd {
		t.Fatal("started did not record the agent's process")
	}
	assertHeartbeatStopped(t, heartbeat)
}

// A git command still running at its deadline is killed rather than waited
// on, so the run budget holds even for a push stuck on the network.
func TestRunCheckpointGitKillsGitAtDeadline(t *testing.T) {
	t.Setenv(checkpointHelperEnv, "hang")
	alias := fmt.Sprintf("alias.hang=!%q %s", filepath.ToSlash(os.Args[0]), strings.Join(checkpointHelperArgs(), " "))
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := runCheckpointGit(ctx, t.TempDir(), "-c", alias, "hang")
	if err == nil {
		t.Fatal("hung git succeeded")
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Fatalf("hung git took %s, want it ended at its deadline", elapsed)
	}
}

// Only the runs that have a checkpoint result are handed back, and the
// rescind phase gives up on a rescind that never returns.
func TestRescindAllStopsAtResultsAndBudget(t *testing.T) {
	var mu sync.Mutex
	var logged []string
	s := newShutdownCheckpointer(&activeAgents{}, func(format string, args ...interface{}) {
		mu.Lock()
		logged = append(logged, fmt.Sprintf(format, args...))
		mu.Unlock()
	})
	s.rescindBudget = 100 * time.Millisecond
	release := make(chan struct{})
	defer close(release)
	var rescinded []int
	s.SetRescind(func(_ context.Context, issue Issue) {
		mu.Lock()
		rescinded = append(rescinded, issue.Number)
		mu.Unlock()
		<-release // ignores cancellation, like a host that never answers
	})
	runs := []checkpointRun{
		{Target: "o/r", Number: 1, Issue: Issue{Target: "o/r", Number: 1}},
		{Target: "o/r", Number: 2, Issue: Issue{Target: "o/r", Number: 2}},
	}
	start := time.Now()
	s.rescindAll(runs, []core.CheckpointResult{{Target: "o/r", Number: 1, Outcome: checkpointPushed}})
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("rescind phase took %s, want it bounded by its budget", elapsed)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(rescinded, []int{1}) {
		t.Fatalf("rescinded %v, want only the run with a result", rescinded)
	}
	if want := "shutdown checkpoint: rescinding ownership still running after 100ms; stopping anyway"; !slices.Contains(logged, want) {
		t.Fatalf("logged = %q, want %q", logged, want)
	}
}

// A result for a run the progress does not list is still logged, without the
// detail separator when it has no detail, and leaves the progress alone.
func TestShutdownCheckpointerReportsResultOutsideProgress(t *testing.T) {
	var logged []string
	s := newShutdownCheckpointer(&activeAgents{}, func(format string, args ...interface{}) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})
	pending := core.CheckpointResult{Target: "o/r", Number: 1, Outcome: checkpointPending}
	s.progress = []core.CheckpointResult{pending}
	s.report(3, core.CheckpointResult{Target: "o/r", Number: 9, Outcome: checkpointPushed})
	if want := []string{"shutdown checkpoint: o/r#9 pushed"}; !slices.Equal(logged, want) {
		t.Fatalf("logged = %q, want %q", logged, want)
	}
	if got := s.Progress(); len(got) != 1 || got[0] != pending {
		t.Fatalf("progress = %+v, want it unchanged", got)
	}
}

// Progress is empty before the checkpoint, shows each run as pending while it
// runs, and its final outcome afterwards.
func TestShutdownCheckpointerProgress(t *testing.T) {
	agents := &activeAgents{}
	agents.add(Issue{Target: "o/r", Number: 6}, t.TempDir())
	s := newShutdownCheckpointer(agents, func(string, ...interface{}) {
		// Log output is discarded: this test only checks Progress().
	})
	if got := s.Progress(); len(got) != 0 {
		t.Fatalf("progress before the checkpoint = %+v", got)
	}
	release := make(chan struct{})
	s.git = func(context.Context, string, ...string) (string, error) {
		<-release
		return "", errors.New("fatal: no remote")
	}
	done := make(chan []core.CheckpointResult)
	go func() { done <- s.Checkpoint(exitRestart) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := s.Progress()
		if len(got) == 1 {
			if got[0].Number != 6 || got[0].Outcome != checkpointPending {
				t.Fatalf("progress while running = %+v", got)
			}
			got[0].Outcome = "changed"
			if s.Progress()[0].Outcome != checkpointPending {
				t.Fatal("Progress returned the checkpointer's own slice")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("checkpoint never reported its runs as pending")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	results := <-done
	if got := s.Progress(); !slices.Equal(got, results) || got[0].Outcome == checkpointPending {
		t.Fatalf("progress after the checkpoint = %+v, want the results %+v", got, results)
	}
}

// A run still going when the phase ends is reported once as timed out, and
// not again when it finishes late.
func TestCheckpointAllReportsLateRunsOnce(t *testing.T) {
	block := make(chan struct{})
	hang := func(_ context.Context, _ string, _ ...string) (string, error) {
		<-block
		return "", nil
	}
	var mu sync.Mutex
	reported := map[int][]string{}
	report := func(i int, result core.CheckpointResult) {
		mu.Lock()
		reported[i] = append(reported[i], result.Outcome)
		mu.Unlock()
	}
	runs := []checkpointRun{{Target: "o/r", Number: 1, Checkout: t.TempDir()}, {Target: "o/r", Number: 2}}
	checkpointAll(runs, hang, time.Hour, 200*time.Millisecond, report)
	close(block)
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(reported[0], []string{checkpointTimedOut}) || !slices.Equal(reported[1], []string{checkpointNothing}) {
		t.Fatalf("reported = %v", reported)
	}
}

// The clone sweep sees every live run's checkout except scheduled runs'.
func TestActiveAgentsCheckoutsSkipsSchedules(t *testing.T) {
	agents := &activeAgents{}
	agents.add(Issue{Target: "o/r", Number: 4}, "/tmp/four")
	agents.add(Issue{Target: "o/r", Number: 5, ScheduleID: "nightly"}, "/tmp/nightly")
	runs := agents.checkouts()
	if len(runs) != 1 || runs[0].Number != 4 || runs[0].Checkout != "/tmp/four" {
		t.Fatalf("checkouts = %+v", runs)
	}
	var none *activeAgents
	if none.checkouts() != nil {
		t.Fatal("nil tracker reported checkouts")
	}
}
