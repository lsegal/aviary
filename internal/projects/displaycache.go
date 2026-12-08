package projects

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// finishedTTLs is how long each watched target's finished jobs are kept, and
// the shared value for every other target.
type finishedTTLs struct {
	targets map[string]time.Duration
	shared  time.Duration
}

func (t finishedTTLs) lookup(target string) time.Duration {
	if ttl, ok := t.targets[target]; ok {
		return ttl
	}
	return t.shared
}

func (t finishedTTLs) equal(other finishedTTLs) bool {
	return t.shared == other.shared && maps.Equal(t.targets, other.targets)
}

// displayCache keeps the last displayed state with what it was built from.
// Merging and sorting every stored job costs the same for a page of twelve as
// for all of them, and one board poll reads the state three times, so reads
// share it until its inputs change (issue #2551). Its zero value is ready to
// use.
type displayCache struct {
	mu    sync.Mutex
	built bool
	state displayState

	live     *core.Snapshot
	revision uint64
	// expires is when the next finished job in state outlives its
	// finished_ttl, zero when none will.
	expires time.Time
	targets []string
	ttls    finishedTTLs
}

// current reports whether the kept state was built from live, the store and
// the settings as they are now. The caller holds c.mu.
func (c *displayCache) current(live *core.Snapshot, store *jobStore, targets []string, ttls finishedTTLs) bool {
	if !c.built || c.live != live || c.revision != store.revision.Load() {
		return false
	}
	if !c.expires.IsZero() && store.now().After(c.expires) {
		return false
	}
	return slices.Equal(c.targets, targets) && c.ttls.equal(ttls)
}

// read returns the state for live, the store and the settings, rebuilding it
// only when one of them changed. Callers share the result and must not
// modify it.
func (c *displayCache) read(live *core.Snapshot, store *jobStore, targets []string, ttls finishedTTLs) displayState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current(live, store, targets, ttls) {
		return c.state
	}
	var liveJobs []JobSnapshot
	if live != nil {
		liveJobs = live.Jobs
	}
	view := store.view(liveJobs, ttls.lookup)
	c.state = mergeStored(live, view, targets)
	c.state.entries = boardEntries(c.state.Jobs)
	c.built, c.live, c.revision, c.expires, c.targets, c.ttls = true, live, view.revision, view.expires, targets, ttls
	return c.state
}
