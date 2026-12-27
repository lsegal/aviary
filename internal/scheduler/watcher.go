package scheduler

import (
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/lsegal/aviary/internal/fswatch"
)

const watchDebounce = 500 * time.Millisecond

// newFSWatcher creates the fsnotify watcher NewFileWatcher uses; tests replace it.
var newFSWatcher = fsnotify.NewWatcher

// FileWatcher watches directories for file changes matching glob patterns.
type FileWatcher struct {
	watcher  *fsnotify.Watcher
	handlers map[string]watchEntry // task name → entry
	mu       sync.Mutex
	stop     chan struct{}
	once     sync.Once
}

type watchEntry struct {
	glob string
	fn   func(path string)
}

// NewFileWatcher creates a FileWatcher.
func NewFileWatcher() (*FileWatcher, error) {
	w, err := newFSWatcher()
	if err != nil {
		return nil, err
	}
	return &FileWatcher{
		watcher:  w,
		handlers: make(map[string]watchEntry),
		stop:     make(chan struct{}),
	}, nil
}

// Add registers a named file-watch trigger.
// glob is a filepath.Match pattern. fn is called with the matched path.
// The directory portion of glob is watched.
func (fw *FileWatcher) Add(name, glob string, fn func(path string)) {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	fw.handlers[name] = watchEntry{glob: glob, fn: fn}

	dir := filepath.Dir(glob)
	if err := fswatch.AddDir(fw.watcher, dir); err != nil {
		slog.Warn("file watcher: could not watch dir", "dir", dir, "err", err)
	}
	slog.Info("file watch added", "name", name, "glob", glob)
}

// Remove unregisters a named file-watch trigger.
func (fw *FileWatcher) Remove(name string) {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	delete(fw.handlers, name)
}

// Start begins dispatching file events. Blocks until Stop is called.
func (fw *FileWatcher) Start() {
	debouncer := newPathDebouncer(fw.dispatch)

	for {
		select {
		case <-fw.stop:
			return

		case event, ok := <-fw.watcher.Events:
			if !ok {
				return
			}
			debouncer.touch(event.Name)

		case err, ok := <-fw.watcher.Errors:
			if !ok {
				return
			}
			slog.Warn("file watcher error", "err", err)
		}
	}
}

// dispatch runs every registered handler whose glob matches path.
func (fw *FileWatcher) dispatch(path string) {
	fw.mu.Lock()
	handlers := make([]watchEntry, 0, len(fw.handlers))
	for _, h := range fw.handlers {
		handlers = append(handlers, h)
	}
	fw.mu.Unlock()

	for _, h := range handlers {
		if matched, _ := filepath.Match(h.glob, path); matched {
			slog.Info("file watch triggered", "path", path)
			h.fn(path)
		}
	}
}

// pathDebouncer calls fire for a path once no event has touched that path for
// watchDebounce.
type pathDebouncer struct {
	// mu guards pending, which is shared with the debounce timers' goroutines.
	mu      sync.Mutex
	pending map[string]*time.Timer // path → debounce timer
	fire    func(path string)
}

func newPathDebouncer(fire func(path string)) *pathDebouncer {
	return &pathDebouncer{pending: make(map[string]*time.Timer), fire: fire}
}

// touch starts path's debounce timer, or resets it if one is already pending.
func (d *pathDebouncer) touch(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.pending[path]; ok {
		t.Reset(watchDebounce)
		return
	}
	d.pending[path] = time.AfterFunc(watchDebounce, func() {
		d.mu.Lock()
		delete(d.pending, path)
		d.mu.Unlock()
		d.fire(path)
	})
}

// Stop halts the file watcher and releases its OS watch handle, whether or
// not Start ran.
func (fw *FileWatcher) Stop() {
	fw.once.Do(func() {
		close(fw.stop)
		fw.watcher.Close() //nolint:errcheck
	})
}
