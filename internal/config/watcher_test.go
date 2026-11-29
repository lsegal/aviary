package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// quietPeriod is long enough for a debounced reload to have fired if one was scheduled.
const quietPeriod = debounceDuration + 500*time.Millisecond

func writeWatchedConfig(t *testing.T, path string, port string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte("server:\n  port: "+port+"\n"), 0o600))
}

// portRecorder registers a handler on w that records each reloaded server port.
func portRecorder(w *Watcher) <-chan int {
	got := make(chan int, 16)
	w.OnChange(func(cfg *Config) { got <- cfg.Server.Port })
	return got
}

func waitForPort(t *testing.T, got <-chan int) int {
	t.Helper()
	select {
	case port := <-got:
		return port
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timed out waiting for config reload")
		return 0
	}
}

func assertNoReload(t *testing.T, got <-chan int) {
	t.Helper()
	select {
	case port := <-got:
		assert.Failf(t, "unexpected config reload", "reloaded with port %d", port)
	case <-time.After(quietPeriod):
	}
}

// runLoop drives w.loop with test-owned channels and returns its result channel.
func runLoop(w *Watcher) (chan fsnotify.Event, chan error, <-chan error) {
	events := make(chan fsnotify.Event)
	errs := make(chan error)
	done := make(chan error, 1)
	go func() { done <- w.loop(events, errs) }()
	return events, errs, done
}

func waitForReturn(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "watcher did not return")
	}
}

func startWatcher(t *testing.T, w *Watcher) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- w.Start() }()
	// Give fsnotify time to register the directory watch before the test writes.
	time.Sleep(200 * time.Millisecond)
	select {
	case err := <-done:
		require.FailNowf(t, "watcher exited early", "err: %v", err)
	default:
	}
	t.Cleanup(func() {
		w.Stop()
		waitForReturn(t, done)
	})
	return done
}

func TestWatcherStartFailsWhenDirectoryCannotBeWatched(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "aviary.yaml")
	w := NewWatcher(path)

	done := make(chan error, 1)
	go func() { done <- w.Start() }()
	select {
	case err := <-done:
		assert.Error(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Start did not return an error for a missing directory")
	}
}

func TestWatcherStartReloadsOnAtomicReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "aviary.yaml")
	writeWatchedConfig(t, path, "7100")

	w := NewWatcher(path)
	got := portRecorder(w)
	startWatcher(t, w)

	tmp := filepath.Join(dir, "aviary.yaml.tmp")
	writeWatchedConfig(t, tmp, "7101")
	require.NoError(t, os.Rename(tmp, path))

	assert.Equal(t, 7101, waitForPort(t, got))
}

func TestWatcherStartIgnoresOtherFilesInDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "aviary.yaml")
	writeWatchedConfig(t, path, "7200")

	w := NewWatcher(path)
	got := portRecorder(w)
	startWatcher(t, w)

	writeWatchedConfig(t, filepath.Join(dir, "other.yaml"), "7201")

	assertNoReload(t, got)
}

func TestWatcherStartWithBareFilenameWatchesCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeWatchedConfig(t, "aviary.yaml", "7300")

	w := NewWatcher("aviary.yaml")
	got := portRecorder(w)
	startWatcher(t, w)

	writeWatchedConfig(t, "aviary.yaml", "7301")

	assert.Equal(t, 7301, waitForPort(t, got))
}

func TestWatcherLoopDebouncesBurstIntoOneReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	writeWatchedConfig(t, path, "7400")

	w := NewWatcher(path)
	got := portRecorder(w)
	events, _, done := runLoop(w)

	for _, op := range []fsnotify.Op{fsnotify.Write, fsnotify.Create, fsnotify.Rename, fsnotify.Write} {
		events <- fsnotify.Event{Name: path, Op: op}
	}
	writeWatchedConfig(t, path, "7401")

	assert.Equal(t, 7401, waitForPort(t, got))
	assertNoReload(t, got)

	w.Stop()
	waitForReturn(t, done)
}

func TestWatcherLoopIgnoresOtherFilesAndOps(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "aviary.yaml")
	writeWatchedConfig(t, path, "7500")

	w := NewWatcher(path)
	got := portRecorder(w)
	events, _, done := runLoop(w)

	events <- fsnotify.Event{Name: filepath.Join(dir, "other.yaml"), Op: fsnotify.Write}
	events <- fsnotify.Event{Name: path, Op: fsnotify.Chmod}
	events <- fsnotify.Event{Name: path, Op: fsnotify.Remove}

	assertNoReload(t, got)

	w.Stop()
	waitForReturn(t, done)
}

func TestWatcherLoopStopCancelsPendingReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	writeWatchedConfig(t, path, "7600")

	w := NewWatcher(path)
	got := portRecorder(w)
	events, _, done := runLoop(w)

	events <- fsnotify.Event{Name: path, Op: fsnotify.Write}
	w.Stop()
	waitForReturn(t, done)

	assertNoReload(t, got)
}

func TestWatcherLoopKeepsRunningAfterFailedReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte("server: [\n"), 0o600))

	w := NewWatcher(path)
	got := portRecorder(w)
	events, _, done := runLoop(w)

	events <- fsnotify.Event{Name: path, Op: fsnotify.Write}
	assertNoReload(t, got)

	writeWatchedConfig(t, path, "7701")
	events <- fsnotify.Event{Name: path, Op: fsnotify.Write}
	assert.Equal(t, 7701, waitForPort(t, got))

	w.Stop()
	waitForReturn(t, done)
}

func TestWatcherLoopLogsErrorsAndReturnsWhenChannelsClose(t *testing.T) {
	t.Run("errors channel closed", func(t *testing.T) {
		w := NewWatcher(filepath.Join(t.TempDir(), "aviary.yaml"))
		_, errs, done := runLoop(w)

		errs <- errors.New("watch overflow")
		close(errs)
		waitForReturn(t, done)
	})

	t.Run("events channel closed", func(t *testing.T) {
		w := NewWatcher(filepath.Join(t.TempDir(), "aviary.yaml"))
		events, _, done := runLoop(w)

		close(events)
		waitForReturn(t, done)
	})
}

func TestWatcherReloadFailureSkipsHandlers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte("server: [\n"), 0o600))

	w := NewWatcher(path)
	called := false
	w.OnChange(func(*Config) { called = true })

	w.reload()

	assert.False(t, called, "handlers must not run when the config fails to load")
}

func TestWatcherLoopMatchesDotPrefixedEventForBareFilename(t *testing.T) {
	t.Chdir(t.TempDir())
	writeWatchedConfig(t, "aviary.yaml", "7800")

	w := NewWatcher("aviary.yaml")
	got := portRecorder(w)
	events, _, done := runLoop(w)

	// inotify reports events in a watched "." directory as "./aviary.yaml".
	events <- fsnotify.Event{Name: "." + string(filepath.Separator) + "aviary.yaml", Op: fsnotify.Write}
	assert.Equal(t, 7800, waitForPort(t, got))

	w.Stop()
	waitForReturn(t, done)
}
