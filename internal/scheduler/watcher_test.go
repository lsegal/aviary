package scheduler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/testenv"
)

// newTestFileWatcher returns a FileWatcher whose Events and Errors channels
// are replaced by channels the test controls. The real fsnotify backend keeps
// its own channels, so Stop still releases the OS handle cleanly.
func newTestFileWatcher(t *testing.T) (*FileWatcher, chan fsnotify.Event, chan error) {
	t.Helper()
	fw, err := NewFileWatcher()
	require.NoError(t, err)
	t.Cleanup(fw.Stop)

	events := make(chan fsnotify.Event)
	errs := make(chan error)
	fw.watcher.Events = events
	fw.watcher.Errors = errs
	return fw, events, errs
}

// startWatcher runs fw.Start in a goroutine and returns a channel closed when
// Start returns.
func startWatcher(fw *FileWatcher) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fw.Start()
	}()
	return done
}

func requireReturns(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		require.FailNow(t, "Start did not return")
	}
}

func TestNewFileWatcher_ReturnsWatcherError(t *testing.T) {
	want := errors.New("too many open files")
	orig := newFSWatcher
	newFSWatcher = func() (*fsnotify.Watcher, error) { return nil, want }
	t.Cleanup(func() { newFSWatcher = orig })

	fw, err := NewFileWatcher()
	require.ErrorIs(t, err, want)
	assert.Nil(t, fw)
}

func TestFileWatcher_StartReturnsOnStop(t *testing.T) {
	fw, _, _ := newTestFileWatcher(t)
	done := startWatcher(fw)

	fw.Stop()
	requireReturns(t, done)
}

func TestFileWatcher_StartReturnsWhenEventsClose(t *testing.T) {
	fw, events, _ := newTestFileWatcher(t)
	done := startWatcher(fw)

	close(events)
	requireReturns(t, done)
}

func TestFileWatcher_StartReturnsWhenErrorsClose(t *testing.T) {
	fw, _, errs := newTestFileWatcher(t)
	done := startWatcher(fw)

	close(errs)
	requireReturns(t, done)
}

func TestFileWatcher_StartLogsWatcherErrors(t *testing.T) {
	buf := &testenv.LogBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	fw, _, errs := newTestFileWatcher(t)
	done := startWatcher(fw)

	// The send blocks until Start receives it; closing afterwards makes Start
	// return, so the log entry is written before done closes.
	errs <- errors.New("queue overflow")
	close(errs)
	requireReturns(t, done)

	out := buf.String()

	var found bool
	for _, line := range strings.Split(out, "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry["msg"] == "file watcher error" {
			found = true
			assert.Equal(t, "WARN", entry["level"])
			assert.Equal(t, "queue overflow", entry["err"])
		}
	}
	assert.True(t, found, "watcher error was not logged: %s", out)
}

func TestFileWatcher_HandlersFireOnlyForMatchingGlobs(t *testing.T) {
	fw, err := NewFileWatcher()
	require.NoError(t, err)
	t.Cleanup(fw.Stop)

	tmp := t.TempDir()
	var mu sync.Mutex
	fired := map[string][]string{}
	record := func(name string) func(string) {
		return func(path string) {
			mu.Lock()
			defer mu.Unlock()
			fired[name] = append(fired[name], path)
		}
	}
	fw.Add("txt", filepath.Join(tmp, "*.txt"), record("txt"))
	fw.Add("md", filepath.Join(tmp, "*.md"), record("md"))

	go fw.Start()

	txt := filepath.Join(tmp, "notes.txt")
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "ignored.log"), []byte("x"), 0o644))
	require.NoError(t, os.WriteFile(txt, []byte("x"), 0o644))

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(fired["txt"]) > 0
	}, 5*time.Second, 20*time.Millisecond)

	// Give the .log event's debounce time to elapse so a wrong match would
	// have fired by now.
	time.Sleep(2 * watchDebounce)

	mu.Lock()
	defer mu.Unlock()
	for _, p := range fired["txt"] {
		assert.Equal(t, txt, p)
	}
	assert.Empty(t, fired["md"])
}

func TestPathDebouncer_TouchResetsPendingTimer(t *testing.T) {
	var mu sync.Mutex
	var fired []string
	d := newPathDebouncer(func(path string) {
		mu.Lock()
		defer mu.Unlock()
		fired = append(fired, path)
	})

	d.touch("a")
	time.Sleep(watchDebounce / 2)
	d.touch("a")

	d.mu.Lock()
	assert.Len(t, d.pending, 1, "second touch should reuse the pending timer")
	d.mu.Unlock()

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(fired) == 1
	}, 3*time.Second, 10*time.Millisecond)

	// Let any duplicate timer fire before asserting exactly one call.
	time.Sleep(watchDebounce)
	mu.Lock()
	assert.Equal(t, []string{"a"}, fired)
	mu.Unlock()

	d.mu.Lock()
	assert.Empty(t, d.pending)
	d.mu.Unlock()
}
