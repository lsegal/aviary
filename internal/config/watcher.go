package config

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounceDuration = 300 * time.Millisecond

// Watcher watches aviary.yaml and every agent's tasks/ directory for changes
// and calls registered handlers with the reloaded config.
type Watcher struct {
	path     string
	handlers []func(*Config)
	mu       sync.Mutex
	done     chan struct{}

	// add and remove register and drop directory watches. Start sets them to
	// the fsnotify watcher's methods; when nil (loop driven directly by
	// tests) directory watches are only tracked, not registered.
	add    func(string) error
	remove func(string) error

	// taskDirs is the cleaned tasks/ directory of every configured agent.
	taskDirs map[string]bool
	// watched holds the directories watched for task files, besides the
	// config file's own directory.
	watched map[string]bool
}

// NewWatcher creates a Watcher for path.
// If path is empty, DefaultPath() is used.
func NewWatcher(path string) *Watcher {
	if path == "" {
		path = DefaultPath()
	}
	return &Watcher{
		path:     filepath.Clean(path),
		done:     make(chan struct{}),
		taskDirs: map[string]bool{},
		watched:  map[string]bool{},
	}
}

// OnChange registers a handler that is called whenever the config reloads successfully.
func (w *Watcher) OnChange(fn func(*Config)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.handlers = append(w.handlers, fn)
}

// Start begins watching the config file and the agents' task directories.
// It blocks until Stop is called.
func (w *Watcher) Start() error {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer fw.Close() //nolint:errcheck

	// Watch the directory so we catch renames/atomic writes.
	if err := fw.Add(w.configDir()); err != nil {
		return err
	}
	w.add, w.remove = fw.Add, fw.Remove

	if cfg, err := Load(w.path); err == nil {
		w.setTaskDirs(cfg)
	}

	return w.loop(fw.Events, fw.Errors)
}

func (w *Watcher) configDir() string {
	dir := w.path[:max(0, lastSep(w.path))]
	if dir == "" {
		dir = "."
	}
	return filepath.Clean(dir)
}

// loop dispatches file events until Stop is called or either channel closes.
// Changes to the config file or to a task file are debounced into a single
// reload, which runs on this goroutine.
func (w *Watcher) loop(events <-chan fsnotify.Event, errs <-chan error) error {
	var debounce *time.Timer
	var fire <-chan time.Time
	schedule := func() {
		if debounce != nil {
			debounce.Stop()
		}
		debounce = time.NewTimer(debounceDuration)
		fire = debounce.C
	}

	for {
		select {
		case <-w.done:
			if debounce != nil {
				debounce.Stop()
			}
			return nil

		case <-fire:
			fire = nil
			w.reload()

		case event, ok := <-events:
			if !ok {
				return nil
			}
			if w.handleEvent(event) {
				schedule()
			}

		case err, ok := <-errs:
			if !ok {
				return nil
			}
			slog.Error("config watcher error", "err", err)
		}
	}
}

// handleEvent reports whether event should trigger a reload. It also starts
// watching a tasks/ directory (or one of its parents) created while running.
func (w *Watcher) handleEvent(event fsnotify.Event) bool {
	// fsnotify joins the watched directory onto names, so a bare filename
	// arrives as "./name" on some platforms.
	name := filepath.Clean(event.Name)
	changed := event.Has(fsnotify.Write) || event.Has(fsnotify.Create) ||
		event.Has(fsnotify.Rename) || event.Has(fsnotify.Remove)
	if !changed {
		return false
	}

	if name == w.path {
		// kqueue (macOS) can report a replaced config file only as Remove
		// followed by nothing else, so a removal triggers a reload too;
		// reload skips it when the file is really gone.
		return true
	}

	if w.taskDirs[filepath.Dir(name)] && strings.HasSuffix(name, ".md") {
		return true
	}

	if w.isTaskDirOrParent(name) && !event.Has(fsnotify.Write) {
		// A tasks/ directory, or the agent directory holding it, appeared
		// or went away: move the watches and reload its task files.
		w.syncWatches()
		return true
	}
	return false
}

// isTaskDirOrParent reports whether name is a task directory, an agent
// directory, or the agents directory.
func (w *Watcher) isTaskDirOrParent(name string) bool {
	for dir := range w.taskDirs {
		if name == dir || name == filepath.Dir(dir) || name == filepath.Dir(filepath.Dir(dir)) {
			return true
		}
	}
	return false
}

// setTaskDirs records cfg's agents' task directories and updates the watches.
func (w *Watcher) setTaskDirs(cfg *Config) {
	dirs := make(map[string]bool, len(cfg.Agents))
	for _, agent := range cfg.Agents {
		if agent.Name == "" {
			continue
		}
		dirs[filepath.Clean(AgentTasksDir(agent))] = true
	}
	w.taskDirs = dirs
	w.syncWatches()
}

// syncWatches watches each task directory, or its nearest existing parent up
// to the agents directory, so a tasks/ directory created later is noticed.
func (w *Watcher) syncWatches() {
	want := map[string]bool{}
	for dir := range w.taskDirs {
		agentDir := filepath.Dir(dir)
		for _, candidate := range []string{dir, agentDir, filepath.Dir(agentDir)} {
			if isDir(candidate) {
				want[candidate] = true
				break
			}
		}
	}
	configDir := w.configDir()
	for dir := range w.watched {
		if !want[dir] {
			delete(w.watched, dir)
			if dir != configDir && w.remove != nil {
				// The watch is already gone when the directory was removed.
				_ = w.remove(dir)
			}
		}
	}
	for dir := range want {
		if w.watched[dir] {
			continue
		}
		if dir != configDir && w.add != nil {
			if err := w.add(dir); err != nil {
				slog.Warn("config watcher: cannot watch task directory", "dir", dir, "err", err)
				continue
			}
		}
		w.watched[dir] = true
	}
}

// configExists reports whether the config file, or the aviary.yml that Load
// falls back to, exists.
func configExists(path string) bool {
	for _, p := range []string{path, filepath.Join(filepath.Dir(path), "aviary.yml")} {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// Stop signals the watcher to shut down.
func (w *Watcher) Stop() {
	close(w.done)
}

// reload reads the config (including agent task files) and notifies all handlers.
func (w *Watcher) reload() {
	if !configExists(w.path) {
		slog.Warn("config file removed; keeping the current config", "path", w.path)
		return
	}
	cfg, err := Load(w.path)
	if err != nil {
		slog.Error("config reload failed", "path", w.path, "err", err)
		return
	}
	slog.Info("config reloaded", "path", w.path)
	w.setTaskDirs(cfg)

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
