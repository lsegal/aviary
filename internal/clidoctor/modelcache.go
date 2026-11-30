package clidoctor

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/clidefs"
)

// DefaultModelCacheTTL is how long a CLI's discovered model list is served
// before the doctor asks the CLI again. Model catalogs change on the order of
// days, and asking costs a subprocess and, for codex, a network round trip.
const DefaultModelCacheTTL = 12 * time.Hour

// ModelCache keeps each CLI's discovered model list between reports so a
// provider listing does not rerun every CLI's catalog command (issue #1914).
//
// An entry is keyed by what would change the answer: the CLI's reported
// version and its sign-in state and method. A different version or sign-in is
// a miss, and the CLI is asked again at once. An entry past its TTL is still
// served, and refreshed in the background, so a request never waits on a
// catalog it already has an answer for (#1710). Only lists the CLI itself
// answered are kept: a fallback is retried on the next report.
type ModelCache struct {
	ttl time.Duration
	now func() time.Time

	mu         sync.Mutex
	entries    map[string]modelCacheEntry
	refreshing map[string]bool
	// background tracks refreshes in flight, for tests that wait on them.
	background sync.WaitGroup
}

type modelCacheEntry struct {
	key     string
	listing modelListing
	fetched time.Time
}

// NewModelCache returns an empty cache whose entries go stale after ttl, or
// after DefaultModelCacheTTL when ttl is not positive.
func NewModelCache(ttl time.Duration) *ModelCache {
	if ttl <= 0 {
		ttl = DefaultModelCacheTTL
	}
	return &ModelCache{
		ttl:        ttl,
		now:        time.Now,
		entries:    map[string]modelCacheEntry{},
		refreshing: map[string]bool{},
	}
}

// Invalidate drops the cached lists for the named CLIs, or for every CLI when
// none is named, so the next report asks them again. It is what Settings →
// CLI providers' Refresh models does.
func (c *ModelCache) Invalidate(names ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(names) == 0 {
		c.entries = map[string]modelCacheEntry{}
		return
	}
	for _, name := range names {
		delete(c.entries, name)
	}
}

// cacheState is what a lookup found.
type cacheState int

const (
	cacheMiss cacheState = iota
	cacheFresh
	cacheStale
)

func (c *ModelCache) lookup(name, key string) (modelListing, cacheState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[name]
	if !ok || entry.key != key {
		return modelListing{}, cacheMiss
	}
	if c.now().Sub(entry.fetched) >= c.ttl {
		return entry.listing, cacheStale
	}
	return entry.listing, cacheFresh
}

func (c *ModelCache) store(name, key string, listing modelListing) {
	if !listing.Discovered {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[name] = modelCacheEntry{key: key, listing: listing, fetched: c.now()}
}

// refreshInBackground reruns probe once per CLI at a time and stores what it
// finds, without making the caller wait.
func (c *ModelCache) refreshInBackground(name, key string, probe func() modelListing) {
	c.mu.Lock()
	if c.refreshing[name] {
		c.mu.Unlock()
		return
	}
	c.refreshing[name] = true
	c.background.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.background.Done()
		defer func() {
			c.mu.Lock()
			delete(c.refreshing, name)
			c.mu.Unlock()
		}()
		c.store(name, key, probe())
	}()
}

// modelCacheKey is what a cached list is only valid for: the CLI's version and
// how it is signed in.
func modelCacheKey(report Report) string {
	return strings.Join([]string{report.Version, report.Auth, report.AuthDetail}, "\x00")
}

// listModels answers from the doctor's cache when it has one, and probes the
// CLI otherwise. The default is settled on every read rather than cached, so
// a change to the CLI's configured model shows at once.
func (d *Doctor) listModels(ctx context.Context, definition clidefs.Definition, binary string, report Report) modelListing {
	return withDefault(definition, d.cachedModels(ctx, definition, binary, report))
}

func (d *Doctor) cachedModels(ctx context.Context, definition clidefs.Definition, binary string, report Report) modelListing {
	cache := d.ModelCache
	if cache == nil || len(definition.Doctor.ModelsArgv(binary)) == 0 {
		return d.probeModels(ctx, definition, binary)
	}
	key := modelCacheKey(report)
	listing, state := cache.lookup(definition.Name, key)
	switch state {
	case cacheFresh:
		return listing
	case cacheStale:
		// The background probe outlives this request, so it does not inherit
		// its cancellation; RunProbe's own timeout still bounds it.
		background := context.WithoutCancel(ctx)
		cache.refreshInBackground(definition.Name, key, func() modelListing {
			return d.probeModels(background, definition, binary)
		})
		return listing
	}
	listing = d.probeModels(ctx, definition, binary)
	cache.store(definition.Name, key, listing)
	return listing
}
