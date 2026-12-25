// Package process starts the subprocesses Aviary owns, such as CLI providers
// and the ngrok tunnel, and makes sure none of them outlives Aviary.
package process

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// childProcesses tracks every subprocess aviary owns so none of them can outlive
// the parent. Helpers such as the ngrok tunnel keep running by
// themselves once started, so aviary terminates them on every exit path it can
// observe: a normal return, a fatal os.Exit, a signal, or a panic.
var childProcesses = &processTracker{}

// processSignal is the portable subset of process signalling aviary needs.
type processSignal int

const (
	// checkSignal asks whether the process tree is still running without
	// disturbing it.
	checkSignal processSignal = iota
	// terminateSignal asks the process tree to shut down cleanly.
	terminateSignal
	// killSignal ends the process tree unconditionally.
	killSignal
	// pauseSignal suspends every process in the tree so it stops writing.
	pauseSignal
	// resumeSignal lets a paused tree run again.
	resumeSignal
)

const (
	// stopGrace is how long a child gets to exit after being asked politely,
	// before it is killed outright.
	stopGrace = 2 * time.Second
	// reapGrace is the shorter budget used while aviary itself is exiting, so
	// shutting down stays responsive.
	reapGrace = 500 * time.Millisecond
)

type processTracker struct {
	mu      sync.Mutex
	running map[*exec.Cmd]struct{}
}

func (t *processTracker) track(cmd *exec.Cmd) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running == nil {
		t.running = map[*exec.Cmd]struct{}{}
	}
	t.running[cmd] = struct{}{}
}

func (t *processTracker) forget(cmd *exec.Cmd) {
	t.mu.Lock()
	delete(t.running, cmd)
	t.mu.Unlock()
	// A child aviary no longer owns must stop being a reap target, or a platform
	// guard that reaps recorded process groups could signal a reused id.
	releaseOrphanedProcess(cmd)
}

func (t *processTracker) commands() []*exec.Cmd {
	t.mu.Lock()
	defer t.mu.Unlock()
	commands := make([]*exec.Cmd, 0, len(t.running))
	for cmd := range t.running {
		commands = append(commands, cmd)
	}
	return commands
}

// reap terminates every tracked process tree. It only signals the processes and
// never calls Wait, because the goroutine that started a child owns that call
// and reaping must not race it.
func (t *processTracker) reap() {
	commands := t.commands()
	for _, cmd := range commands {
		_ = signalProcessTree(cmd, terminateSignal)
	}
	deadline := time.Now().Add(reapGrace)
	for len(commands) > 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		alive := commands[:0]
		for _, cmd := range commands {
			if signalProcessTree(cmd, checkSignal) == nil {
				alive = append(alive, cmd)
			}
		}
		commands = alive
	}
	for _, cmd := range commands {
		_ = signalProcessTree(cmd, killSignal)
	}
	for _, cmd := range t.commands() {
		t.forget(cmd)
	}
}

// spawner starts every owned subprocess from one pinned OS thread. See
// processSpawner for why that matters.
var spawner = &processSpawner{}

// processSpawner forks owned subprocesses from a single OS thread that lives as
// long as aviary does. Linux's parent-death signal is delivered when
// the *thread* that forked the child exits, not when the process does, and Go's
// runtime retires idle threads whenever it likes. Forking from an ordinary
// goroutine would therefore kill healthy children at unpredictable moments, so
// all spawning is funnelled through one goroutine that locks its thread and
// never gives it back.
type processSpawner struct {
	once     sync.Once
	requests chan spawnRequest
}

type spawnRequest struct {
	cmd    *exec.Cmd
	result chan<- error
}

// start runs cmd.Start on the pinned spawn thread and returns its error.
func (s *processSpawner) start(cmd *exec.Cmd) error {
	s.once.Do(func() {
		s.requests = make(chan spawnRequest)
		ready := make(chan struct{})
		go func() {
			// Never unlocked and never returned from: the thread must outlive
			// every child forked on it.
			runtime.LockOSThread()
			close(ready)
			for request := range s.requests {
				request.result <- request.cmd.Start()
			}
		}()
		<-ready
	})
	result := make(chan error, 1)
	s.requests <- spawnRequest{cmd: cmd, result: result}
	return <-result
}

// adoptOrphaned is adoptOrphanedProcess, replaceable so tests can make adoption
// fail on Linux, where it never does.
var adoptOrphaned = adoptOrphanedProcess

// Start starts cmd as an owned subprocess: it runs in its own
// process group so the processes it spawns are terminated with it, it is
// tracked so aviary kills the whole tree before exiting, and the kernel is asked
// to tear it down should aviary die without running any cleanup at all.
//
// On platforms where the kernel guard can only be installed on a process that
// already exists, the child is created in a state where it has not run yet and
// adoptOrphanedProcess releases it; a child that cannot be released is killed
// rather than handed back to the caller suspended forever.
func Start(cmd *exec.Cmd) error {
	isolateProcessTree(cmd)
	guardOrphanedProcess(cmd)
	if err := spawner.start(cmd); err != nil {
		return err
	}
	childProcesses.track(cmd)
	if err := adoptOrphaned(cmd); err != nil {
		_ = signalProcessTree(cmd, killSignal)
		_ = Wait(cmd)
		return err
	}
	return nil
}

// StartDetached starts cmd, a child meant to run on its own rather than as
// an owned subprocess, such as a browser or an "open" helper, and waits for it
// in the background. Nothing else waits for such a child, and one that exits
// while aviary runs would otherwise stay a <defunct> zombie under the server
// until aviary exits (issue #1426). The returned channel closes once it has
// been reaped.
func StartDetached(cmd *exec.Cmd) (<-chan struct{}, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	reaped := make(chan struct{})
	go func() {
		defer close(reaped)
		_ = cmd.Wait()
	}()
	return reaped, nil
}

// Wait waits for a tracked child and stops tracking it.
//
// A child that exits while something it started still holds its output pipes
// leaves Wait waiting on them until cmd.WaitDelay expires, which it reports as
// exec.ErrWaitDelay. Those leftovers, typically a background shell the agent
// launched, would otherwise keep running unowned, so the rest of the child's
// process tree is killed then and the reaped PIDs are logged (#1122).
func Wait(cmd *exec.Cmd) error {
	err := cmd.Wait()
	if CleanupTimedOut(err) {
		if pids := reapLeftovers(cmd); len(pids) > 0 {
			slog.Warn("process: killed leftover processes that kept the exited child's output open", "pid", cmd.Process.Pid, "reaped", pids)
		}
	}
	childProcesses.forget(cmd)
	return err
}

// CleanupTimedOut reports whether err is Wait's report that the child exited
// successfully but its output pipes stayed open past cmd.WaitDelay. The child
// itself finished; only the processes it left behind did not.
func CleanupTimedOut(err error) bool { return errors.Is(err, exec.ErrWaitDelay) }

// CleanupTimedOutNote is what a run that finished, but whose process cleanup
// timed out, notes instead of failing.
const CleanupTimedOutNote = "process cleanup timed out: something the agent started kept its output open after it exited, and was killed"

// Run runs a tracked child to completion.
func Run(cmd *exec.Cmd) error {
	if err := Start(cmd); err != nil {
		return err
	}
	return Wait(cmd)
}

// Output runs a tracked child and returns what it wrote to standard
// output, the tracked equivalent of exec.Cmd.Output.
func Output(cmd *exec.Cmd) ([]byte, error) {
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := Run(cmd)
	return stdout.Bytes(), err
}

// CombinedOutput runs a tracked child and returns its standard
// output and standard error interleaved, the tracked equivalent of
// exec.Cmd.CombinedOutput.
func CombinedOutput(cmd *exec.Cmd) ([]byte, error) {
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	err := Run(cmd)
	return output.Bytes(), err
}

// Stop terminates a tracked child's process tree and reaps it,
// asking politely first so the child can shut itself down cleanly.
func Stop(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	_ = signalProcessTree(cmd, terminateSignal)
	exited := make(chan error, 1)
	go func() { exited <- Wait(cmd) }()
	select {
	case err := <-exited:
		return stopError(err)
	case <-time.After(stopGrace):
	}
	_ = signalProcessTree(cmd, killSignal)
	return stopError(<-exited)
}

// Pause suspends a tracked child and everything it spawned, so nothing in the
// tree runs until Resume or a kill. The shutdown checkpoint uses
// it to commit an agent's checkout without catching a half-written file.
func Pause(cmd *exec.Cmd) error { return signalProcessTree(cmd, pauseSignal) }

// Resume lets a tree suspended by Pause run again.
func Resume(cmd *exec.Cmd) error { return signalProcessTree(cmd, resumeSignal) }

// Kill ends a tracked child and everything it spawned at once, paused or not.
// It only signals and never waits, so it is safe as an exec.Cmd Cancel
// function while another goroutine is in Wait. Killing just the child would
// leave its descendants holding its output pipes, and a paused descendant
// never lets go of them, so Wait would never return.
func Kill(cmd *exec.Cmd) error { return signalProcessTree(cmd, killSignal) }

// stopError discards the failure a child reports when it dies from the signal
// aviary just sent it, which is the expected outcome of stopping it.
func stopError(err error) error {
	var exit *exec.ExitError
	if err == nil || errors.Is(err, os.ErrProcessDone) || errors.As(err, &exit) {
		return nil
	}
	return err
}

// ReapAll terminates every owned subprocess. It is safe to call more
// than once, so shutdown paths can call it defensively.
func ReapAll() { childProcesses.reap() }

// exitProcess ends aviary. It is os.Exit outside tests, which replace it so
// ExitAfterReaping can be exercised without ending the test binary.
var exitProcess = os.Exit

// ExitAfterReaping terminates every owned subprocess before exiting, because
// os.Exit runs no deferred cleanup.
func ExitAfterReaping(code int) {
	ReapAll()
	exitProcess(code)
}

// shutdownSignals are the signals that mean aviary should stop. Hangup is
// included so closing the terminal that started aviary takes its subprocesses
// down instead of leaving them behind.
var shutdownSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// watchShutdown waits for the first shutdown signal, runs prepare, cancels the
// context, and exits on a second signal. It returns without doing anything when
// the context is canceled before any signal arrives.
func watchShutdown(ctx context.Context, signals <-chan os.Signal, prepare func(), cancel context.CancelFunc) {
	select {
	case <-signals:
	case <-ctx.Done():
		return
	}
	if prepare != nil {
		prepared := make(chan struct{})
		go func() {
			defer close(prepared)
			prepare()
		}()
		select {
		case <-prepared:
		case <-signals:
			ExitAfterReaping(1)
		}
	}
	cancel()
	<-signals
	ExitAfterReaping(1)
}

// ShutdownContext returns a context that is canceled by the first shutdown
// signal, giving aviary a chance to stop its subprocesses in order. The first
// signal runs prepare, when given, before the context is canceled, so work
// that must happen while subprocesses are still alive (the shutdown
// checkpoint, issue #741) finishes first. A second signal means "now": every
// owned subprocess is killed and aviary exits immediately, even mid-prepare,
// so an impatient second Ctrl-C cannot leave an orphan behind.
func ShutdownContext(prepare func()) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	signals := make(chan os.Signal, len(shutdownSignals))
	signal.Notify(signals, shutdownSignals...)
	go watchShutdown(ctx, signals, prepare, cancel)
	return ctx, func() {
		signal.Stop(signals)
		cancel()
	}
}
