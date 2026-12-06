// Package fswatch adds directory watches that survive files vanishing while
// the watch is being set up.
package fswatch

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

const (
	addAttempts = 20
	retryDelay  = 10 * time.Millisecond
)

// Watcher is the part of fsnotify.Watcher that AddDir uses.
type Watcher interface {
	Add(name string) error
	Remove(name string) error
}

// AddDir watches dir. On kqueue, fsnotify lists the directory and then stats
// each entry, and fails when an entry (such as the temp file of an atomic
// write) is gone by then. AddDir retries that failure for as long as dir itself
// exists, up to a fixed number of attempts.
func AddDir(w Watcher, dir string) error {
	for attempt := 1; ; attempt++ {
		err := w.Add(dir)
		if err == nil || !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// The failed Add leaves dir registered with only some of its files.
		// Adding it again would succeed without listing the rest, so drop the
		// partial watch first.
		dropPartial(w, dir)
		if _, statErr := os.Stat(dir); statErr != nil || attempt == addAttempts {
			return err
		}
		time.Sleep(retryDelay)
	}
}

// dropPartial removes whatever a failed Add registered for dir. Errors are
// expected: there may be nothing to remove.
func dropPartial(w Watcher, dir string) {
	_ = w.Remove(dir)
	// fsnotify registers a symlinked directory under the link's target.
	target, err := os.Readlink(dir)
	if err != nil {
		return
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(dir), target)
	}
	_ = w.Remove(target)
}
