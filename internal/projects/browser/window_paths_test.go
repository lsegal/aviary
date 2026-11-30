package browser

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	aviarybrowser "github.com/lsegal/aviary/internal/browser"
)

// fakeWindowProcess is a Supervisor whose "process" is never started: it runs
// until the test ends it with exit or the window kills it, so run and watch can
// be driven without a browser or a DevTools endpoint.
type fakeWindowProcess struct {
	startErr error
	done     chan struct{}
	once     sync.Once
	mu       sync.Mutex
	waitErr  error
	killed   bool
}

func newFakeWindowProcess() *fakeWindowProcess {
	return &fakeWindowProcess{done: make(chan struct{})}
}

func (p *fakeWindowProcess) Start(*exec.Cmd) error { return p.startErr }

func (p *fakeWindowProcess) Wait(*exec.Cmd) error {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.waitErr
}

func (p *fakeWindowProcess) Kill(*exec.Cmd) error {
	p.mu.Lock()
	p.killed = true
	p.mu.Unlock()
	p.exit(nil)
	return nil
}

func (p *fakeWindowProcess) exit(err error) {
	p.once.Do(func() {
		p.mu.Lock()
		p.waitErr = err
		p.mu.Unlock()
		close(p.done)
	})
}

func (p *fakeWindowProcess) wasKilled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.killed
}

// startFakeWindow returns a window on a fake process whose DevTools endpoint
// refuses every connection, with the readiness wait cut down to timeout.
func startFakeWindow(t *testing.T, timeout time.Duration) (*openWindow, *fakeWindowProcess) {
	t.Helper()
	saved := windowReadyTimeout
	windowReadyTimeout = timeout
	t.Cleanup(func() {
		windowReadyTimeout = saved
	})
	process := newFakeWindowProcess()
	t.Cleanup(func() { process.exit(nil) })
	child, err := aviarybrowser.StartOwned(process, shutdownPolicy(), exec.Command("fake-browser"))
	if err != nil {
		t.Fatalf("StartOwned() error = %v", err)
	}
	port, err := aviarybrowser.FreePort()
	if err != nil {
		t.Fatalf("FreePort() error = %v", err)
	}
	return &openWindow{OwnedChild: child, baseURL: aviarybrowser.DebugURL(port)}, process
}

func awaitExited(t *testing.T, w *openWindow) {
	t.Helper()
	select {
	case <-w.Exited():
	case <-time.After(10 * time.Second):
		t.Fatal("the browser process never exited")
	}
}

func TestOpenWindowReportsAProfileDirectoryThatCannotBeCreated(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(file, "profile")
	err = OpenWindow(context.Background(), Config{Binary: executable, Profile: profile})
	if err == nil || !strings.Contains(err.Error(), "create browser profile directory") || !strings.Contains(err.Error(), profile) {
		t.Fatalf("OpenWindow() error = %v, want the profile directory failure named", err)
	}
}

func TestOpenWindowReportsABrowserThatFailsToStart(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	process := newFakeWindowProcess()
	process.startErr = errors.New("spawn refused")
	config := Config{Binary: executable, Profile: t.TempDir(), Supervisor: process}
	err = OpenWindow(context.Background(), config)
	if !errors.Is(err, process.startErr) || !strings.Contains(err.Error(), "start browser") {
		t.Fatalf("OpenWindow() error = %v, want the start failure wrapped", err)
	}
	// The profile must not stay held after a failed start.
	lock, err := aviarybrowser.LockProfile(config.Profile)
	if err != nil {
		t.Fatalf("LockProfile() after the failed start error = %v", err)
	}
	lock.Release()
}

func TestOpenWindowRunReturnsNilWhenCanceledBeforeTheBrowserIsReady(t *testing.T) {
	w, process := startFakeWindow(t, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.run(ctx, "profile"); err != nil {
		t.Fatalf("run() error = %v, want nil on cancellation", err)
	}
	awaitExited(t, w)
	if !process.wasKilled() {
		t.Fatal("a browser that never came up was left running after cancellation")
	}
}

func TestOpenWindowRunReturnsNilWhenCanceledAfterTheBrowserExited(t *testing.T) {
	w, process := startFakeWindow(t, time.Minute)
	process.exit(errors.New("signal: killed"))
	awaitExited(t, w)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.run(ctx, "profile"); err != nil {
		t.Fatalf("run() error = %v, want nil once canceled", err)
	}
	if process.wasKilled() {
		t.Fatal("an exited browser was killed again")
	}
}

func TestOpenWindowRunStopsTheBrowserAndReportsAReadinessTimeout(t *testing.T) {
	w, process := startFakeWindow(t, 50*time.Millisecond)
	err := w.run(context.Background(), "profile")
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), w.baseURL) {
		t.Fatalf("run() error = %v, want the readiness timeout for %s", err, w.baseURL)
	}
	awaitExited(t, w)
	if !process.wasKilled() {
		t.Fatal("the browser was left running after it never became ready")
	}
}

func TestOpenWindowWatchReportsABrowserThatDies(t *testing.T) {
	w, process := startFakeWindow(t, time.Minute)
	crash := errors.New("exit status 3")
	process.exit(crash)
	awaitExited(t, w)
	err := w.watch(context.Background())
	if !errors.Is(err, crash) || !strings.Contains(err.Error(), "browser exited") {
		t.Fatalf("watch() error = %v, want the exit reported", err)
	}
}

func TestOpenWindowWatchIgnoresTheExitErrorOnceCanceled(t *testing.T) {
	w, process := startFakeWindow(t, time.Minute)
	process.exit(errors.New("signal: terminated"))
	awaitExited(t, w)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Both cases are ready, so either branch may run; both must report nil.
	if err := w.watch(ctx); err != nil {
		t.Fatalf("watch() error = %v, want nil once canceled", err)
	}
}
