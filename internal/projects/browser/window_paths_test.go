package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

// A profile lock that cannot be opened is not another run holding the
// profile, so it is reported as is rather than as a lock conflict.
func TestOpenWindowReportsAProfileLockThatCannotBeOpened(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	profile := t.TempDir()
	// A directory where the lock file belongs cannot be opened for writing.
	if err := os.Mkdir(filepath.Join(profile, "aviary-browser.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	process := newFakeWindowProcess()
	err = OpenWindow(context.Background(), Config{Binary: executable, Profile: profile, Supervisor: process})
	if err == nil || errors.Is(err, aviarybrowser.ErrProfileLocked) || !strings.Contains(err.Error(), "open browser profile lock") {
		t.Fatalf("OpenWindow() error = %v, want the lock file failure reported", err)
	}
	if strings.Contains(err.Error(), "stop that run first") {
		t.Fatalf("OpenWindow() error = %v, want no advice about another run", err)
	}
}

func TestOpenWindowReportsAPortThatCannotBeReserved(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	portErr := errors.New("no ports left")
	previous := freePort
	freePort = func() (int, error) { return 0, portErr }
	t.Cleanup(func() { freePort = previous })
	process := newFakeWindowProcess()
	process.startErr = errors.New("the browser must not be started")
	config := Config{Binary: executable, Profile: t.TempDir(), Supervisor: process}
	if err := OpenWindow(context.Background(), config); !errors.Is(err, portErr) {
		t.Fatalf("OpenWindow() error = %v, want the port failure", err)
	}
	// The profile must not stay held after the failure.
	lock, err := aviarybrowser.LockProfile(config.Profile)
	if err != nil {
		t.Fatalf("LockProfile() after the port failure error = %v", err)
	}
	lock.Release()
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

// A page list that cannot be read says nothing about whether the window is
// open, so watch must keep polling through failed reads instead of returning
// or counting them as reads that found no page.
func TestOpenWindowWatchKeepsPollingThroughFailedPageListReads(t *testing.T) {
	interval := windowPollInterval
	windowPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { windowPollInterval = interval })
	// Read 1 finds the window, the next windowClosedPolls reads fail, read
	// reopenedRead finds the window again, and every later read finds none.
	const reopenedRead = windowClosedPolls + 2
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/list" {
			http.NotFound(w, r)
			return
		}
		n := reads.Add(1)
		targets := []aviarybrowser.ChromeTab{}
		switch {
		case n > 1 && n < reopenedRead:
			http.Error(w, "page list unavailable", http.StatusInternalServerError)
			return
		case n == 1 || n == reopenedRead:
			targets = append(targets, aviarybrowser.ChromeTab{ID: "window", Type: "page"})
		}
		_ = json.NewEncoder(w).Encode(targets)
	}))
	t.Cleanup(server.Close)
	w, process := startFakeWindow(t, time.Minute)
	w.baseURL = server.URL
	result := make(chan error, 1)
	go func() { result <- w.watch(context.Background()) }()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("watch() error = %v, want nil once the window closed", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("watch() did not return after %d page-list reads", reads.Load())
	}
	if got, want := reads.Load(), int32(reopenedRead+windowClosedPolls); got < want {
		t.Fatalf("watch() returned after %d page-list reads, want at least %d: failed reads ended the watch", got, want)
	}
	if !process.wasKilled() {
		t.Fatal("watch() returned without stopping the browser")
	}
}
