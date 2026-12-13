package channels

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/lsegal/aviary/internal/config"
)

// signalDaemonHelperEnv selects the helper-process mode that stands in for
// signal-cli. The test binary re-executes itself with this variable set.
const signalDaemonHelperEnv = "AVIARY_SIGNAL_DAEMON_HELPER"

// TestSignalDaemonHelperProcess is not a real test: it runs only as a child
// process started by helperDaemonCommand. Mode "listen" accepts TCP
// connections on the address after "--" and writes a log line to stdout and
// stderr; mode "fail" prints an error and exits 1; mode "idle" does nothing. Both exit on their own after a while so a
// leaked child never outlives the test run.
func TestSignalDaemonHelperProcess(_ *testing.T) {
	mode := os.Getenv(signalDaemonHelperEnv)
	if mode == "" {
		return
	}
	switch mode {
	case "listen":
		runListenHelper()
	case "fail":
		_, _ = fmt.Fprintln(os.Stdout, "starting")
		_, _ = fmt.Fprintln(os.Stderr, "fatal: account not registered")
		os.Exit(1)
	}
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

// runListenHelper accepts and closes TCP connections on the address after
// "--" in the background and reports readiness on stdout and stderr.
func runListenHelper() {
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	ln, err := net.Listen("tcp", args[len(args)-1])
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "helper listen:", err)
		os.Exit(2)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close() //nolint:errcheck
		}
	}()
	_, _ = fmt.Fprintln(os.Stdout, "helper stdout ready")
	_, _ = fmt.Fprintln(os.Stderr, "helper stderr ready")
}

// helperDaemonCommand returns a signalCLICommand replacement that re-executes
// the test binary in the given helper mode instead of running signal-cli.
func helperDaemonCommand(mode string) func(ctx context.Context, phone, addr string) *exec.Cmd {
	return func(ctx context.Context, phone, addr string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSignalDaemonHelperProcess$", "--", phone, addr)
		cmd.Env = append(os.Environ(), signalDaemonHelperEnv+"="+mode)
		return cmd
	}
}

// stubSignalCLI swaps signalCLICommand and daemonReadyTimeout for the test.
func stubSignalCLI(t *testing.T, cmd func(ctx context.Context, phone, addr string) *exec.Cmd, timeout time.Duration) {
	t.Helper()
	prevCmd, prevTimeout := signalCLICommand, daemonReadyTimeout
	signalCLICommand, daemonReadyTimeout = cmd, timeout
	t.Cleanup(func() { signalCLICommand, daemonReadyTimeout = prevCmd, prevTimeout })
}

// startIdleHelper starts a helper process that does nothing until killed.
func startIdleHelper(ctx context.Context, t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := helperDaemonCommand("idle")(ctx, "", "")
	assert.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd
}

// idleLaunch is a launch stub body: it starts an idle helper process, sends
// its watched daemonProc on procs, and reports fd as the daemon address.
func idleLaunch(ctx context.Context, t *testing.T, fd *fakeDaemon, procs chan<- *daemonProc) (string, *daemonProc, error) {
	proc := watchDaemonProc(startIdleHelper(ctx, t))
	procs <- proc
	return fd.Addr(), proc, nil
}

// startRun runs d.run(ctx) in the background and returns a channel closed
// when run returns.
func startRun(ctx context.Context, d *sharedDaemon) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		d.run(ctx)
		close(done)
	}()
	return done
}

// startRunLoop runs d.runLoop(ctx, addr) in the background and returns a
// channel closed when runLoop returns.
func startRunLoop(ctx context.Context, d *sharedDaemon, addr string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		d.runLoop(ctx, addr)
		close(done)
	}()
	return done
}

// sinkSubscriber returns a subscriber channel with its own log sink.
func sinkSubscriber() (*SignalChannel, *LogSink) {
	sink := newLogSink()
	ch := &SignalChannel{done: make(chan struct{})}
	ch.SetLogSink(sink)
	return ch, sink
}

// waitForLine waits until sink has recorded line.
func waitForLine(t *testing.T, sink *LogSink, line string) {
	t.Helper()
	assert.Eventually(t, func() bool {
		history, _, unsub := sink.Subscribe()
		unsub()
		for _, h := range history {
			if h == line {
				return true
			}
		}
		return false
	}, 10*time.Second, 10*time.Millisecond, "sink never received %q", line)
}

// countRequests reports how many requests fd has received for method.
func countRequests(fd *fakeDaemon, method string) int {
	n := 0
	for _, r := range fd.Requests() {
		if r["method"] == method {
			n++
		}
	}
	return n
}

// dropConns closes every connection fd has accepted, simulating signal-cli
// dropping its clients.
func (fd *fakeDaemon) dropConns() {
	fd.mu.Lock()
	conns := fd.conns
	fd.conns = nil
	fd.mu.Unlock()
	for _, c := range conns {
		c.Close() //nolint:errcheck
	}
}

// messageSubscriber returns a subscriber that accepts messages from anyone and
// reports their text on the returned channel.
func messageSubscriber(phone, addr string) (*SignalChannel, chan string) {
	ch := NewSignalChannel(phone, addr, []config.AllowFromEntry{{From: "*"}}, false, false, false, false, "m", nil)
	got := make(chan string, 8)
	ch.OnMessage(func(im IncomingMessage) { got <- im.Text })
	return ch, got
}

func receiveText(t *testing.T, got <-chan string) string {
	t.Helper()
	select {
	case text := <-got:
		return text
	case <-time.After(10 * time.Second):
		t.Fatal("subscriber received no message")
		return ""
	}
}

// ── writeToSinks / streamToSinks ─────────────────────────────────────────────

func TestSharedDaemon_WriteToSinks(t *testing.T) {
	d := &sharedDaemon{phone: "+1"}
	sub1, sink1 := sinkSubscriber()
	sub2, sink2 := sinkSubscriber()
	noSink := &SignalChannel{done: make(chan struct{})}
	d.addSub(sub1)
	d.addSub(noSink)
	d.addSub(sub2)

	d.writeToSinks("first")
	d.removeSub(sub2)
	d.writeToSinks("second")

	h1, _, unsub1 := sink1.Subscribe()
	unsub1()
	h2, _, unsub2 := sink2.Subscribe()
	unsub2()
	assert.Equal(t, []string{"first", "second"}, h1)
	assert.Equal(t, []string{"first"}, h2)
}

type trackingReadCloser struct {
	io.Reader
	closed atomic.Bool
}

func (r *trackingReadCloser) Close() error {
	r.closed.Store(true)
	return nil
}

func TestSharedDaemon_StreamToSinks(t *testing.T) {
	d := &sharedDaemon{phone: "+1"}
	sub, sink := sinkSubscriber()
	d.addSub(sub)
	d.addSub(&SignalChannel{done: make(chan struct{})})

	r := &trackingReadCloser{Reader: strings.NewReader("line one\nline two\n")}
	d.streamToSinks(r)

	history, _, unsub := sink.Subscribe()
	unsub()
	assert.Equal(t, []string{"line one", "line two"}, history)
	assert.True(t, r.closed.Load(), "streamToSinks must close its reader")
}

// ── fanOut ───────────────────────────────────────────────────────────────────

func TestSharedDaemon_FanOut(t *testing.T) {
	d := &sharedDaemon{phone: "+1"}
	sub1, got1 := messageSubscriber("+1", "")
	sub2, got2 := messageSubscriber("+1", "")
	d.addSub(sub1)
	d.addSub(sub2)

	d.fanOut([]byte(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+2","dataMessage":{"message":"hello all"}}}}`))

	assert.Contains(t, receiveText(t, got1), "hello all")
	assert.Contains(t, receiveText(t, got2), "hello all")
}

// ── listen ───────────────────────────────────────────────────────────────────

func TestSharedDaemon_ListenConfiguresAndFansOut(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	fd.SetResult("listAccounts", []map[string]string{{"number": "+1", "uuid": "uuid-1"}})

	d := &sharedDaemon{phone: "+1"}
	sub1, got1 := messageSubscriber("+1", fd.Addr())
	sub2, got2 := messageSubscriber("+1", fd.Addr())
	d.addSub(sub1)
	d.addSub(sub2)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.listen(ctx, fd.Addr()) }()

	// updateConfiguration arrives on the listen connection once it is open,
	// followed by one listAccounts lookup per subscriber.
	assert.Eventually(t, func() bool {
		return countRequests(fd, "updateConfiguration") == 1 && countRequests(fd, "listAccounts") == 2
	}, 10*time.Second, 10*time.Millisecond)
	for _, r := range fd.Requests() {
		if r["method"] == "updateConfiguration" {
			assert.Equal(t, map[string]any{"linkPreviews": true}, r["params"])
		}
	}

	fd.PushNotification("+2", "fan me out")
	assert.Contains(t, receiveText(t, got1), "fan me out")
	assert.Contains(t, receiveText(t, got2), "fan me out")

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err, "listen returns nil once its context is cancelled")
	case <-time.After(10 * time.Second):
		t.Fatal("listen did not return after context cancellation")
	}
}

func TestSharedDaemon_ListenDialError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	addr := ln.Addr().String()
	ln.Close() //nolint:errcheck

	d := &sharedDaemon{phone: "+1"}
	err = d.listen(context.Background(), addr)
	assert.ErrorContains(t, err, "dial:")
}

func TestSharedDaemon_ListenReturnsNilOnEOF(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()

	d := &sharedDaemon{phone: "+1"}
	done := make(chan error, 1)
	go func() { done <- d.listen(context.Background(), fd.Addr()) }()

	assert.Eventually(t, func() bool {
		fd.mu.Lock()
		defer fd.mu.Unlock()
		return len(fd.conns) == 1
	}, 10*time.Second, 10*time.Millisecond)
	fd.dropConns()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("listen did not return after the server closed the connection")
	}
}

func TestSharedDaemon_ListenReadError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	defer ln.Close() //nolint:errcheck
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck
		// A line longer than the scanner's 2 MiB limit is a read error.
		_, _ = conn.Write([]byte(strings.Repeat("x", 3*1024*1024)))
	}()

	d := &sharedDaemon{phone: "+1"}
	err = d.listen(context.Background(), ln.Addr().String())
	assert.ErrorContains(t, err, "read:")
}

// ── runLoop ──────────────────────────────────────────────────────────────────

func TestSharedDaemon_RunLoopReconnectsAfterDrop(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()

	d := &sharedDaemon{phone: "+1"}
	sub, got := messageSubscriber("+1", "")
	d.addSub(sub)

	ctx, cancel := context.WithCancel(context.Background())
	done := startRunLoop(ctx, d, fd.Addr())

	assert.Eventually(t, func() bool { return countRequests(fd, "updateConfiguration") == 1 }, 10*time.Second, 10*time.Millisecond)
	fd.dropConns()
	assert.Eventually(t, func() bool { return countRequests(fd, "updateConfiguration") == 2 }, 10*time.Second, 10*time.Millisecond,
		"runLoop should reconnect after the daemon drops the connection")

	fd.PushNotification("+2", "after reconnect")
	assert.Contains(t, receiveText(t, got), "after reconnect")

	cancel()
	waitClosed(t, done, "runLoop did not return after context cancellation")
}

func TestSharedDaemon_RunLoopRetriesDialErrorsUntilCancelled(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	addr := ln.Addr().String()
	ln.Close() //nolint:errcheck

	prev := reconnectDelay
	reconnectDelay = time.Hour
	t.Cleanup(func() { reconnectDelay = prev })

	d := &sharedDaemon{phone: "+1"}
	ctx, cancel := context.WithCancel(context.Background())
	done := startRunLoop(ctx, d, addr)

	// With an hour-long delay, only cancellation can end the retry wait.
	time.Sleep(100 * time.Millisecond)
	cancel()
	waitClosed(t, done, "runLoop did not stop waiting to reconnect after context cancellation")
}

// ── run ──────────────────────────────────────────────────────────────────────

func TestSharedDaemon_RunRecordsAndClearsProcess(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var launches atomic.Int32
	procs := make(chan *daemonProc, 1)
	d := &sharedDaemon{phone: "+1", launch: func(ctx context.Context, _ *sharedDaemon) (string, *daemonProc, error) {
		launches.Add(1)
		return idleLaunch(ctx, t, fd, procs)
	}}

	done := startRun(ctx, d)

	proc := <-procs
	cmd := proc.cmd
	assert.Eventually(t, func() bool { return countRequests(fd, "updateConfiguration") == 1 }, 10*time.Second, 10*time.Millisecond)
	assert.Equal(t, fd.Addr(), d.getAddr())
	assert.Equal(t, cmd.Process.Pid, daemonPID(d))
	d.procMu.RLock()
	started := d.procStarted
	d.procMu.RUnlock()
	assert.False(t, started.IsZero())

	cancel()
	waitClosed(t, done, "run did not return after context cancellation")

	assert.Equal(t, int32(1), launches.Load())
	assert.Equal(t, "", d.getAddr())
	assert.Equal(t, 0, daemonPID(d))
	assert.NotNil(t, cmd.ProcessState, "run must wait for the killed daemon process")
}

// ── defaultLaunchDaemon ──────────────────────────────────────────────────────

func TestDefaultLaunchDaemon_ReadyStreamsOutput(t *testing.T) {
	stubSignalCLI(t, helperDaemonCommand("listen"), 30*time.Second)

	d := &sharedDaemon{phone: "+15550001111"}
	sub, sink := sinkSubscriber()
	d.addSub(sub)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addr, proc, err := defaultLaunchDaemon(ctx, d)
	assert.NoError(t, err)
	if proc == nil {
		t.FailNow()
	}
	defer proc.stop()

	args := proc.cmd.Args
	assert.True(t, strings.HasPrefix(addr, "127.0.0.1:"), "addr %q", addr)
	assert.Equal(t, []string{"--", "+15550001111", addr}, args[len(args)-3:])
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	assert.NoError(t, err, "daemon should be accepting connections once launch returns")
	if conn != nil {
		conn.Close() //nolint:errcheck
	}
	waitForLine(t, sink, "helper stdout ready")
	waitForLine(t, sink, "helper stderr ready")
}

func TestDefaultLaunchDaemon_StartError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-signal-cli")
	stubSignalCLI(t, func(ctx context.Context, _, _ string) *exec.Cmd {
		return exec.CommandContext(ctx, missing)
	}, 30*time.Second)

	addr, cmd, err := defaultLaunchDaemon(context.Background(), &sharedDaemon{phone: "+1"})
	assert.ErrorContains(t, err, "start signal-cli:")
	assert.Empty(t, addr)
	assert.Nil(t, cmd)
}

func TestDefaultLaunchDaemon_NotReadyTimeout(t *testing.T) {
	stubSignalCLI(t, helperDaemonCommand("idle"), 300*time.Millisecond)

	start := time.Now()
	addr, cmd, err := defaultLaunchDaemon(context.Background(), &sharedDaemon{phone: "+1"})
	assert.ErrorContains(t, err, "daemon did not become ready within 300ms")
	assert.Empty(t, addr)
	assert.Nil(t, cmd)
	assert.Less(t, time.Since(start), 20*time.Second)
}

func TestDefaultLaunchDaemon_ContextCancelled(t *testing.T) {
	stubSignalCLI(t, helperDaemonCommand("idle"), time.Minute)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	addr, cmd, err := defaultLaunchDaemon(ctx, &sharedDaemon{phone: "+1"})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, addr)
	assert.Nil(t, cmd)
}

func TestDefaultLaunchDaemon_ExitBeforeReadyFailsFast(t *testing.T) {
	stubSignalCLI(t, helperDaemonCommand("fail"), time.Minute)

	d := &sharedDaemon{phone: "+15550000002"}
	sub, sink := sinkSubscriber()
	d.addSub(sub)

	start := time.Now()
	addr, proc, err := defaultLaunchDaemon(context.Background(), d)
	assert.Less(t, time.Since(start), 20*time.Second, "launch must not wait out the readiness timeout")
	assert.ErrorContains(t, err, "signal-cli exited (exit status 1): fatal: account not registered")
	assert.Empty(t, addr)
	assert.Nil(t, proc)
	waitForLine(t, sink, "fatal: account not registered")
}

// stubRetryBackoff shortens the supervisor backoff for the test.
func stubRetryBackoff(t *testing.T) {
	t.Helper()
	prevMin, prevMax, prevStable := daemonRetryInitial, daemonRetryMax, daemonStableAfter
	daemonRetryInitial, daemonRetryMax, daemonStableAfter = 10*time.Millisecond, 40*time.Millisecond, time.Hour
	t.Cleanup(func() { daemonRetryInitial, daemonRetryMax, daemonStableAfter = prevMin, prevMax, prevStable })
}

func procError(d *sharedDaemon) string {
	d.procMu.RLock()
	defer d.procMu.RUnlock()
	return d.procErr
}

func TestSharedDaemon_RunRetriesFailedLaunchAndReportsError(t *testing.T) {
	stubRetryBackoff(t)
	fd := newFakeDaemon(t)
	defer fd.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var launches atomic.Int32
	errSeen := make(chan string, 1)
	d := &sharedDaemon{phone: "+1"}
	d.launch = func(ctx context.Context, d *sharedDaemon) (string, *daemonProc, error) {
		switch launches.Add(1) {
		case 1:
			return "", nil, fmt.Errorf("signal-cli exited (exit status 1): fatal: account not registered")
		case 2:
			errSeen <- procError(d)
			return "", nil, fmt.Errorf("signal-cli exited (exit status 1): fatal: account not registered")
		}
		return fd.Addr(), watchDaemonProc(startIdleHelper(ctx, t)), nil
	}

	done := startRun(ctx, d)

	select {
	case msg := <-errSeen:
		assert.Equal(t, "signal-cli exited (exit status 1): fatal: account not registered (retrying in 10ms)", msg)
	case <-time.After(10 * time.Second):
		t.Fatal("run did not retry the failed launch")
	}
	assert.Eventually(t, func() bool { return d.getAddr() == fd.Addr() }, 10*time.Second, 10*time.Millisecond)
	assert.Empty(t, procError(d), "a successful launch clears the error")

	cancel()
	waitClosed(t, done, "run did not return after context cancellation")
	assert.Equal(t, int32(3), launches.Load())
}

func TestSharedDaemon_RunRelaunchesAfterDaemonExits(t *testing.T) {
	stubRetryBackoff(t)
	fd := newFakeDaemon(t)
	defer fd.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var launches atomic.Int32
	relaunched := make(chan string, 1)
	d := &sharedDaemon{phone: "+1"}
	d.launch = func(ctx context.Context, d *sharedDaemon) (string, *daemonProc, error) {
		if launches.Add(1) == 1 {
			// A daemon that exits on its own shortly after becoming ready.
			cmd := helperDaemonCommand("fail")(ctx, "", "")
			assert.NoError(t, cmd.Start())
			return fd.Addr(), watchDaemonProc(cmd), nil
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
		assert.Contains(t, msg, "(retrying in 10ms)")
	case <-time.After(10 * time.Second):
		t.Fatal("run did not relaunch the exited daemon")
	}
	assert.Equal(t, 0, daemonPID(d))
	assert.Equal(t, "", d.getAddr())

	cancel()
	waitClosed(t, done, "run did not return after context cancellation")
}

// ── shared daemon lifetime across subscribers ────────────────────────────────

// seedHubDaemon registers a sharedDaemon with a stub launcher in the global
// hub so the next Start for phone uses it.
func seedHubDaemon(t *testing.T, phone string, launch launchDaemonFuncType) *sharedDaemon {
	t.Helper()
	d := &sharedDaemon{phone: phone, launch: launch}
	globalDaemonHub.mu.Lock()
	globalDaemonHub.daemons[phone] = d
	globalDaemonHub.mu.Unlock()
	t.Cleanup(func() {
		globalDaemonHub.mu.Lock()
		if globalDaemonHub.daemons[phone] == d {
			if d.cancel != nil {
				d.cancel()
			}
			delete(globalDaemonHub.daemons, phone)
		}
		globalDaemonHub.mu.Unlock()
	})
	return d
}

// startSignalChannel runs ch.Start(ctx) in the background and returns a
// channel closed when Start returns.
func startSignalChannel(ctx context.Context, ch *SignalChannel) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		_ = ch.Start(ctx)
		close(done)
	}()
	return done
}

func waitClosed(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal(what)
	}
}

func daemonPID(d *sharedDaemon) int {
	d.procMu.RLock()
	defer d.procMu.RUnlock()
	return d.procPID
}

// Restarting the channel whose Start launched a shared daemon must not stop the
// daemon while another channel still uses it (#2748).
func TestSharedDaemon_SurvivesStarterRestart(t *testing.T) {
	const phone = "+15552748001"
	fd := newFakeDaemon(t)
	defer fd.Close()

	var launches atomic.Int32
	procs := make(chan *daemonProc, 4)
	d := seedHubDaemon(t, phone, func(ctx context.Context, _ *sharedDaemon) (string, *daemonProc, error) {
		launches.Add(1)
		return idleLaunch(ctx, t, fd, procs)
	})

	starterCtx, cancelStarter := context.WithCancel(context.Background())
	defer cancelStarter()
	starter := NewSignalChannel(phone, "", nil, false, false, false, false, "m", nil)
	starterDone := startSignalChannel(starterCtx, starter)
	proc := <-procs
	cmd := proc.cmd
	assert.Eventually(t, func() bool { return daemonPID(d) == cmd.Process.Pid }, 10*time.Second, 10*time.Millisecond)

	otherCtx, cancelOther := context.WithCancel(context.Background())
	defer cancelOther()
	other := NewSignalChannel(phone, "", nil, false, false, false, false, "m", nil)
	otherDone := startSignalChannel(otherCtx, other)
	assert.Eventually(t, func() bool {
		globalDaemonHub.mu.Lock()
		defer globalDaemonHub.mu.Unlock()
		return d.refcount == 2
	}, 10*time.Second, 10*time.Millisecond)

	// Restart the starter the way Manager.Restart does: cancel its context and
	// start a fresh channel for the same key.
	cancelStarter()
	waitClosed(t, starterDone, "starter Start did not return after its context was cancelled")
	restartCtx, cancelRestart := context.WithCancel(context.Background())
	defer cancelRestart()
	restarted := NewSignalChannel(phone, "", nil, false, false, false, false, "m", nil)
	restartedDone := startSignalChannel(restartCtx, restarted)

	assert.Never(t, func() bool { return daemonPID(d) != cmd.Process.Pid }, 500*time.Millisecond, 10*time.Millisecond,
		"the shared daemon must keep running after one subscriber restarts")
	select {
	case <-proc.exited:
		t.Error("the shared signal-cli must not be killed")
	default:
	}
	assert.Equal(t, int32(1), launches.Load())
	assert.Same(t, d, restarted.daemon.Load())
	assert.Equal(t, fd.Addr(), restarted.getAddr())

	// The daemon stops once the last subscriber leaves.
	cancelOther()
	cancelRestart()
	waitClosed(t, otherDone, "other Start did not return")
	waitClosed(t, restartedDone, "restarted Start did not return")
	assert.Eventually(t, func() bool { return daemonPID(d) == 0 }, 10*time.Second, 10*time.Millisecond)
	globalDaemonHub.mu.Lock()
	_, stillRegistered := globalDaemonHub.daemons[phone]
	globalDaemonHub.mu.Unlock()
	assert.False(t, stillRegistered)
}

// A shared daemon whose launch failed keeps retrying on its own while
// subscribers remain, instead of staying dead until another Start.
func TestSharedDaemon_RetriesFailedLaunchWhileSubscribed(t *testing.T) {
	stubRetryBackoff(t)
	const phone = "+15552748002"
	fd := newFakeDaemon(t)
	defer fd.Close()

	var launches atomic.Int32
	procs := make(chan *daemonProc, 4)
	d := seedHubDaemon(t, phone, func(ctx context.Context, sd *sharedDaemon) (string, *daemonProc, error) {
		if launches.Add(1) == 1 {
			return failingLaunch(ctx, sd)
		}
		return idleLaunch(ctx, t, fd, procs)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := NewSignalChannel(phone, "", nil, false, false, false, false, "m", nil)
	done := startSignalChannel(ctx, ch)

	var cmd *exec.Cmd
	select {
	case proc := <-procs:
		cmd = proc.cmd
	case <-time.After(10 * time.Second):
		t.Fatal("the shared daemon did not retry its failed launch")
	}
	assert.Eventually(t, func() bool { return daemonPID(d) == cmd.Process.Pid }, 10*time.Second, 10*time.Millisecond)
	assert.Equal(t, int32(2), launches.Load())
	assert.Empty(t, ch.DaemonInfo().Error, "a successful relaunch clears the launch error")

	cancel()
	waitClosed(t, done, "Start did not return")
	assert.Eventually(t, func() bool { return daemonPID(d) == 0 }, 10*time.Second, 10*time.Millisecond)
}
