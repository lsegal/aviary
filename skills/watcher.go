package skills

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/lsegal/aviary/internal/fswatch"
)

const (
	watchDebounce = 300 * time.Millisecond
	// missingParentPoll is how often Start looks for skill dirs whose parent
	// does not exist.
	missingParentPoll = 2 * time.Second
)

// Watcher watches installed-skill directories and notifies handlers on change.
type Watcher struct {
	dirs     []string
	handlers []func()
	mu       sync.Mutex
	done     chan struct{}
	// newFS creates the underlying fsnotify watcher. Tests replace it.
	newFS func() (*fsnotify.Watcher, error)
}

// NewWatcher creates a watcher for the provided dirs.
// When no dirs are provided, all installed skill dirs are watched.
func NewWatcher(dirs ...string) *Watcher {
	if len(dirs) == 0 {
		dirs = InstalledDirs()
	}
	return &Watcher{
		dirs:  normalizeWatchDirs(dirs),
		done:  make(chan struct{}),
		newFS: fsnotify.NewWatcher,
	}
}

// OnChange registers a handler invoked after the watched directories change.
func (w *Watcher) OnChange(fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.handlers = append(w.handlers, fn)
}

// Start begins watching skill directories until Stop is called.
func (w *Watcher) Start() error {
	fw, err := w.newFS()
	if err != nil {
		return err
	}
	defer fw.Close() //nolint:errcheck
	events := drainEvents(fw)

	// watched and renamed are shared by the event loop and the debounce timer
	// goroutine. renamed holds the watched directories that were renamed away
	// and not replaced yet.
	var watchedMu sync.Mutex
	watched := make(map[string]struct{})
	renamed := make(map[string]struct{})
	for _, dir := range w.dirs {
		if err := addWatchRoots(fw, watched, dir); err != nil {
			return err
		}
	}

	var debounceTimer *time.Timer
	trigger := func() {
		if debounceTimer != nil {
			debounceTimer.Stop()
		}
		debounceTimer = time.AfterFunc(watchDebounce, func() {
			watchedMu.Lock()
			w.refresh(fw, watched, renamed)
			watchedMu.Unlock()
			w.notify()
		})
	}

	// A dir whose parent is missing has nothing to watch. Poll for the parent
	// instead of watching the nearest existing ancestor: for ~/.agents/skills
	// that is the home directory, and on kqueue a directory watch opens every
	// entry in it.
	poll := time.NewTicker(missingParentPoll)
	defer poll.Stop()

	for {
		select {
		case <-w.done:
			if debounceTimer != nil {
				debounceTimer.Stop()
			}
			return nil

		case <-poll.C:
			watchedMu.Lock()
			found := w.watchAppeared(fw, watched)
			watchedMu.Unlock()
			if found {
				trigger()
			}

		case event, ok := <-events:
			if !ok {
				return nil
			}
			if !w.matches(event.Name) {
				continue
			}
			if event.Has(fsnotify.Remove | fsnotify.Rename) {
				watchedMu.Lock()
				path := filepath.Clean(event.Name)
				if _, ok := watched[path]; ok && event.Has(fsnotify.Rename) {
					renamed[path] = struct{}{}
				}
				forgetWatchTree(fw, watched, event)
				watchedMu.Unlock()
			}
			// A created directory is watched by the refresh after the burst, not
			// here. On kqueue, fsnotify is still setting up its own watch on the
			// directory, and adding or removing one at the same time can hang or
			// fail with a closed descriptor. Nothing is missed: the refresh comes
			// before the notification, so handlers see what was written until then.
			if event.Has(fsnotify.Write | fsnotify.Create | fsnotify.Remove | fsnotify.Rename) {
				trigger()
			}
		}
	}
}

// refresh drops the stale watches of replaced directories and watches whatever
// appeared under the dirs since the last refresh. A dir that cannot be watched
// is logged and skipped so the others still refresh.
func (w *Watcher) refresh(fw *fsnotify.Watcher, watched, renamed map[string]struct{}) {
	dropStaleWatches(fw, renamed)
	for _, dir := range w.dirs {
		if err := addWatchRoots(fw, watched, dir); err != nil {
			slog.Warn("skills watcher: refresh failed", "dir", dir, "err", err)
		}
	}
}

// drainEvents logs fw's errors and queues its events, so that fw is never
// blocked on a channel nobody is reading. On Windows, fsnotify sends events and
// errors from the same thread that carries out Add and Remove: an event loop
// that calls Add while that thread waits to send would deadlock. The returned
// channel closes when fw does.
func drainEvents(fw *fsnotify.Watcher) <-chan fsnotify.Event {
	out := make(chan fsnotify.Event)
	go func() {
		defer close(out)
		errs := fw.Errors
		var queue []fsnotify.Event
		for {
			// A nil channel keeps the send from being chosen on an empty queue.
			var send chan<- fsnotify.Event
			var next fsnotify.Event
			if len(queue) > 0 {
				send, next = out, queue[0]
			}
			select {
			case event, ok := <-fw.Events:
				if !ok {
					return
				}
				queue = append(queue, event)
			case err, ok := <-errs:
				if !ok {
					errs = nil
					continue
				}
				slog.Warn("skills watcher error", "err", err)
			case send <- next:
				queue = queue[1:]
			}
		}
	}()
	return out
}

// watchAppeared starts watching the dirs whose parent was missing until now,
// either since startup or because it was deleted. It reports whether any of
// those dirs already exists, since its creation happened before the watch and
// produced no event.
func (w *Watcher) watchAppeared(fw *fsnotify.Watcher, watched map[string]struct{}) bool {
	found := false
	for _, dir := range w.dirs {
		parent := filepath.Dir(dir)
		if _, ok := watched[parent]; ok {
			continue
		}
		if _, err := os.Stat(parent); err != nil {
			continue
		}
		if err := addWatchRoots(fw, watched, dir); err != nil {
			slog.Warn("skills watcher: could not watch dir", "dir", dir, "err", err)
			continue
		}
		if _, ok := watched[dir]; ok {
			found = true
		}
	}
	return found
}

// dropStaleWatches clears what is left of the watches on the renamed directories
// that have been replaced, so the replacements can be watched, and drops those
// directories from renamed.
//
// On kqueue, a directory that was renamed away leaves its files' watches behind
// under their old paths, and adding its replacement reuses them. Removing a
// directory's watch drops them, so add and remove it once first.
// Not on Windows: if a file is written to the directory in between, fsnotify
// handles that event after Remove closed the directory's handle, and can then
// cancel and close the watch added next, which may reuse the handle.
func dropStaleWatches(fw *fsnotify.Watcher, renamed map[string]struct{}) {
	for path := range renamed {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		delete(renamed, path)
		if info.IsDir() && runtime.GOOS != "windows" && fswatch.AddDir(fw, path) == nil {
			_ = fw.Remove(path)
		}
	}
}

// forgetWatchTree drops the removed or renamed path and everything below it
// from watched, so the directories are watched again if they come back.
func forgetWatchTree(fw *fsnotify.Watcher, watched map[string]struct{}, event fsnotify.Event) {
	root := filepath.Clean(event.Name)
	for dir := range watched {
		if dir != root && !strings.HasPrefix(dir, root+string(os.PathSeparator)) {
			continue
		}
		delete(watched, dir)
		// A deleted directory's watch is already gone, but the directories
		// below a renamed one are still watched under their old paths.
		if event.Has(fsnotify.Rename) {
			_ = fw.Remove(dir)
		}
	}
}

// Stop stops the watcher.
func (w *Watcher) Stop() {
	close(w.done)
}

func (w *Watcher) notify() {
	w.mu.Lock()
	handlers := append([]func(){}, w.handlers...)
	w.mu.Unlock()
	for _, handler := range handlers {
		handler()
	}
}

func (w *Watcher) matches(path string) bool {
	path = filepath.Clean(path)
	for _, dir := range w.dirs {
		if path == dir {
			return true
		}
		if strings.HasPrefix(path, dir+string(os.PathSeparator)) {
			return true
		}
		if filepath.Dir(dir) == path {
			return true
		}
	}
	return false
}

func normalizeWatchDirs(dirs []string) []string {
	out := make([]string, 0, len(dirs))
	seen := make(map[string]struct{}, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		out = append(out, dir)
	}
	return out
}

// addWatchRoots watches dir's parent and the tree below dir. It watches nothing
// when the parent does not exist; watchAppeared picks the dir up later.
func addWatchRoots(fw *fsnotify.Watcher, watched map[string]struct{}, dir string) error {
	// filepath.Dir never returns "", so the parent is always a usable path.
	err := addWatchDir(fw, watched, filepath.Dir(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return addWatchTree(fw, watched, dir)
}

func addWatchTree(fw *fsnotify.Watcher, watched map[string]struct{}, root string) error {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	return walkFollowingSymlinks(root, map[string]struct{}{}, func(path string, isDir bool) error {
		if !isDir {
			return nil
		}
		if err := addWatchDir(fw, watched, path); err != nil {
			slog.Warn("skills watcher: could not watch dir", "dir", path, "err", err)
		}
		return nil
	})
}

func addWatchDir(fw *fsnotify.Watcher, watched map[string]struct{}, dir string) error {
	dir = filepath.Clean(dir)
	if _, ok := watched[dir]; ok {
		return nil
	}
	if err := fswatch.AddDir(fw, dir); err != nil {
		return err
	}
	watched[dir] = struct{}{}
	return nil
}
