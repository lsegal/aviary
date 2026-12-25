package channels

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDaemonHub_ReleaseUnknownPhoneIsNoop(t *testing.T) {
	h := &daemonHub{daemons: map[string]*sharedDaemon{}}
	d := h.acquire("+1")

	h.release("+2")

	assert.Equal(t, 1, d.refcount, "releasing another phone must not touch this daemon")
	assert.Same(t, d, h.daemons["+1"])
	assert.Len(t, h.daemons, 1)
}

func TestDaemonProc_ExitStatusWithoutProcessState(t *testing.T) {
	p := &daemonProc{cmd: &exec.Cmd{}, err: errors.New("wait: boom")}
	assert.Equal(t, "wait: boom", p.exitStatus())

	p = &daemonProc{cmd: &exec.Cmd{}}
	assert.Equal(t, "exited", p.exitStatus())

	d := &sharedDaemon{}
	assert.EqualError(t, d.daemonExitError(p), "signal-cli exited (exited)")
}

// exitingLaunch starts a helper that exits shortly after it is reported ready.
func exitingLaunch(ctx context.Context, t *testing.T, fd *fakeDaemon) (string, *daemonProc, error) {
	cmd := helperDaemonCommand("fail")(ctx, "", "")
	assert.NoError(t, cmd.Start())
	return fd.Addr(), watchDaemonProc(cmd), nil
}

func TestSharedDaemon_RunResetsBackoffAfterStableDaemon(t *testing.T) {
	stubRetryBackoff(t)
	daemonStableAfter = 0 // every daemon that became ready counts as stable

	fd := newFakeDaemon(t)
	defer fd.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var launches atomic.Int32
	relaunched := make(chan string, 1)
	d := &sharedDaemon{phone: "+1"}
	d.launch = func(ctx context.Context, d *sharedDaemon) (string, *daemonProc, error) {
		switch launches.Add(1) {
		case 1:
			// Doubles the backoff to 20ms.
			return "", nil, fmt.Errorf("launch failed")
		case 2:
			return exitingLaunch(ctx, t, fd)
		}
		select {
		case relaunched <- procError(d):
		default:
		}
		<-ctx.Done()
		return "", nil, ctx.Err()
	}

	done := startRun(ctx, d)

	select {
	case msg := <-relaunched:
		assert.Contains(t, msg, "signal-cli exited (exit status 1)")
		assert.True(t, strings.HasSuffix(msg, "(retrying in 10ms)"), "a stable daemon resets the backoff: %q", msg)
	case <-time.After(10 * time.Second):
		t.Fatal("run did not relaunch the exited daemon")
	}

	cancel()
	waitClosed(t, done, "run did not return after context cancellation")
}

func TestSharedDaemon_RunStopsWhenCancelledDuringExitBackoff(t *testing.T) {
	stubRetryBackoff(t)
	daemonRetryInitial = time.Hour // the retry wait only ends by cancellation

	fd := newFakeDaemon(t)
	defer fd.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var launches atomic.Int32
	d := &sharedDaemon{phone: "+1"}
	d.launch = func(ctx context.Context, _ *sharedDaemon) (string, *daemonProc, error) {
		launches.Add(1)
		return exitingLaunch(ctx, t, fd)
	}

	done := startRun(ctx, d)

	assert.Eventually(t, func() bool {
		return strings.Contains(procError(d), "(retrying in 1h0m0s)")
	}, 10*time.Second, 10*time.Millisecond, "run never began waiting to relaunch the exited daemon")

	cancel()
	waitClosed(t, done, "run did not stop waiting to relaunch after context cancellation")
	assert.Equal(t, int32(1), launches.Load(), "a cancelled supervisor must not relaunch")
	assert.Equal(t, "", d.getAddr())
}

func TestDefaultLaunchDaemon_FreePortError(t *testing.T) {
	prev := listenFreePort
	listenFreePort = func(string, string) (net.Listener, error) { return nil, errors.New("no ports") }
	t.Cleanup(func() { listenFreePort = prev })
	stubSignalCLI(t, func(context.Context, string, string) *exec.Cmd {
		t.Fatal("signal-cli must not start without a port")
		return nil
	}, time.Minute)

	addr, proc, err := defaultLaunchDaemon(context.Background(), &sharedDaemon{phone: "+1"})
	assert.EqualError(t, err, "find free port: no ports")
	assert.Empty(t, addr)
	assert.Nil(t, proc)
}

func TestDefaultLaunchDaemon_NoOutputPipeStillReportsExit(t *testing.T) {
	prev := openOutputPipe
	openOutputPipe = func() (*os.File, *os.File, error) { return nil, nil, errors.New("too many files") }
	t.Cleanup(func() { openOutputPipe = prev })
	stubSignalCLI(t, helperDaemonCommand("fail"), time.Minute)

	start := time.Now()
	addr, proc, err := defaultLaunchDaemon(context.Background(), &sharedDaemon{phone: "+1"})
	// Without a pipe there is no output to drain, so the exit is reported at
	// once and without a last line.
	assert.EqualError(t, err, "signal-cli exited (exit status 1)")
	assert.Less(t, time.Since(start), 20*time.Second)
	assert.Empty(t, addr)
	assert.Nil(t, proc)
}

func TestSharedDaemon_ListenStopsAtCancelBetweenLines(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	defer ln.Close() //nolint:errcheck

	notif := func(text string) string {
		return `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+2","dataMessage":{"message":"` + text + `"}}}}` + "\n"
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck
		// Both lines in one write, so the second is buffered when the first
		// cancels the context.
		_, _ = conn.Write([]byte(notif("first") + notif("second")))
		time.Sleep(10 * time.Second)
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &sharedDaemon{phone: "+1"}
	sub, got := messageSubscriber("+1", ln.Addr().String())
	var seen atomic.Int32
	sub.OnMessage(func(im IncomingMessage) {
		seen.Add(1)
		got <- im.Text
		cancel()
	})
	d.addSub(sub)

	done := make(chan error, 1)
	go func() { done <- d.listen(ctx, ln.Addr().String()) }()

	select {
	case err := <-done:
		assert.NoError(t, err, "listen returns nil once its context is cancelled")
	case <-time.After(10 * time.Second):
		t.Fatal("listen did not return after cancellation")
	}
	assert.Equal(t, "first", receiveText(t, got))
	assert.Equal(t, int32(1), seen.Load(), "lines after cancellation must not be fanned out")
}
