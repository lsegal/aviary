package config

import (
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounceDuration = 300 * time.Millisecond

// Watcher watches aviary.yaml for changes and calls registered handlers.
type Watcher struct {
	path     string
	handlers []func(*Config)
	mu       sync.Mutex
	done     chan struct{}
}

// NewWatcher creates a Watcher for path.
// If path is empty, DefaultPath() is used.
func NewWatcher(path string) *Watcher {
	if path == "" {
		path = DefaultPath()
	}
	return &Watcher{
		path: filepath.Clean(path),
		done: make(chan struct{}),
	}
}

// OnChange registers a handler that is called whenever the config reloads successfully.
func (w *Watcher) OnChange(fn func(*Config)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.handlers = append(w.handlers, fn)
}

// Start begins watching the config file. It blocks until Stop is called.
func (w *Watcher) Start() error {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer fw.Close() //nolint:errcheck

	// Watch the directory so we catch renames/atomic writes.
	dir := w.path[:max(0, lastSep(w.path))]
	if dir == "" {
		dir = "."
	}
	if err := fw.Add(dir); err != nil {
		return err
	}

	return w.loop(fw.Events, fw.Errors)
}

// loop dispatches file events until Stop is called or either channel closes.
// Writes, creates, and renames of the config file are debounced into a single reload.
func (w *Watcher) loop(events <-chan fsnotify.Event, errs <-chan error) error {
	var debounceTimer *time.Timer

	for {
		select {
		case <-w.done:
			if debounceTimer != nil {
				debounceTimer.Stop()
			}
			return nil

		case event, ok := <-events:
			if !ok {
				return nil
			}
			// fsnotify joins the watched directory onto names, so a bare filename
			// arrives as "./name" on some platforms.
			if filepath.Clean(event.Name) != w.path {
				continue
			}
			if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Rename) {
				if debounceTimer != nil {
					debounceTimer.Stop()
				}
				debounceTimer = time.AfterFunc(debounceDuration, func() {
					w.reload()
				})
			}

		case err, ok := <-errs:
			if !ok {
				return nil
			}
			slog.Error("config watcher error", "err", err)
		}
	}
}

// Stop signals the watcher to shut down.
func (w *Watcher) Stop() {
	close(w.done)
}

// reload reads the config (including agent task files) and notifies all handlers.
func (w *Watcher) reload() {
	cfg, err := Load(w.path)
	if err != nil {
		slog.Error("config reload failed", "path", w.path, "err", err)
		return
	}
	slog.Info("config reloaded", "path", w.path)

	w.mu.Lock()
	handlers := make([]func(*Config), len(w.handlers))
	copy(handlers, w.handlers)
	w.mu.Unlock()

	for _, h := range handlers {
		h(cfg)
	}
}

func lastSep(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '/' || s[i] == '\\' {
			return i
		}
	}
	return -1
}
