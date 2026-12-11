package projects

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/projects/core"
)

// maxConcurrencyPermits bounds how high --concurrency can be raised at
// runtime. It is far above any concurrency a real instance would use.
const maxConcurrencyPermits = 256

// concurrencySemaphore counts the agent slots in use, across every project
// and per project. Its global limit can change while acquire and release
// calls are in flight, so live settings changes grow or shrink the number of
// concurrently dispatched agents without restarting aviary. Each project may
// also have its own limit under the global one (issue #2696). Waiters take
// freed slots in the order they started waiting, except that a waiter whose
// project is at its own limit is passed over, so it never holds up another
// project's jobs while global slots are free. A project may also reserve
// slots (issue #2698): while it runs fewer jobs than it reserves, the
// difference stays free for it alone, and other projects' waiters are
// passed over rather than take it.
type concurrencySemaphore struct {
	mu    sync.Mutex
	limit int
	used  int
	// running counts the slots each project holds, keyed by target.
	running map[string]int
	// projectLimits are the projects with a limit of their own.
	projectLimits map[string]int
	// reserves are the projects with slots reserved for them.
	reserves map[string]int
	// waiters are the acquires still waiting, oldest first.
	waiters []*slotWaiter
	// freed is signalled whenever a slot returns to the pool, so a poll that
	// left new work unclaimed for lack of a slot can run again as soon as one
	// is free (issue #652).
	freed chan struct{}
}

// slotWaiter is one acquire waiting for a slot. ready is closed once it holds
// one.
type slotWaiter struct {
	project string
	ready   chan struct{}
	granted bool
}

func newConcurrencySemaphore(limit int) *concurrencySemaphore {
	return &concurrencySemaphore{limit: limit, running: map[string]int{}, freed: make(chan struct{}, 1)}
}

// projectLimitLocked returns project's effective limit and whether it is the
// project's own: its own limit, capped at the global one, else the global
// limit. s.mu must be held.
func (s *concurrencySemaphore) projectLimitLocked(project string) (int, bool) {
	if own, ok := s.projectLimits[project]; ok && project != "" && own > 0 {
		return min(own, s.limit), true
	}
	return s.limit, false
}

// reserveLocked returns how many slots are reserved for project: its
// reserve, capped at its effective limit. s.mu must be held.
func (s *concurrencySemaphore) reserveLocked(project string) int {
	reserve, ok := s.reserves[project]
	if !ok || project == "" || reserve <= 0 {
		return 0
	}
	limit, _ := s.projectLimitLocked(project)
	return min(reserve, limit)
}

// heldLocked returns how many free slots are held back for projects other
// than project, by their reservations, and the project holding the most.
// s.mu must be held.
func (s *concurrencySemaphore) heldLocked(project string) (int, string) {
	held, most, mostHeld := 0, "", 0
	for other := range s.reserves {
		if other == project {
			continue
		}
		unused := max(s.reserveLocked(other)-s.running[other], 0)
		held += unused
		if unused > mostHeld || (unused == mostHeld && unused > 0 && other < most) {
			most, mostHeld = other, unused
		}
	}
	return held, most
}

// roomLocked reports whether project may take a slot now. s.mu must be held.
func (s *concurrencySemaphore) roomLocked(project string) bool {
	if s.used >= s.limit {
		return false
	}
	limit, own := s.projectLimitLocked(project)
	if own && s.running[project] >= limit {
		return false
	}
	if s.running[project] < s.reserveLocked(project) {
		// One of its own reserved slots.
		return true
	}
	held, _ := s.heldLocked(project)
	return s.used+held < s.limit
}

// takeLocked counts a slot as project's. s.mu must be held.
func (s *concurrencySemaphore) takeLocked(project string) {
	s.used++
	if project != "" {
		s.running[project]++
	}
}

// grantLocked hands free slots to the waiters, oldest first, passing over
// those whose project is at its own limit. s.mu must be held.
func (s *concurrencySemaphore) grantLocked() {
	kept := s.waiters[:0]
	for _, waiter := range s.waiters {
		if s.roomLocked(waiter.project) {
			s.takeLocked(waiter.project)
			waiter.granted = true
			close(waiter.ready)
			continue
		}
		kept = append(kept, waiter)
	}
	clear(s.waiters[len(kept):])
	s.waiters = kept
}

// tryAcquire takes a free slot for project without waiting, and reports
// whether it did. Waiters that can use a free slot get it first.
func (s *concurrencySemaphore) tryAcquire(project string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grantLocked()
	if !s.roomLocked(project) {
		return false
	}
	s.takeLocked(project)
	return true
}

// wait queues an acquire for project. Its ready channel is closed once it
// holds a slot, which may be at once; a waiter that is given up on must be
// passed to cancel.
func (s *concurrencySemaphore) wait(project string) *slotWaiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	waiter := &slotWaiter{project: project, ready: make(chan struct{})}
	s.waiters = append(s.waiters, waiter)
	s.grantLocked()
	return waiter
}

// cancel gives up waiter: it leaves the queue, or, when it was granted a
// slot after all, returns the slot.
func (s *concurrencySemaphore) cancel(waiter *slotWaiter) {
	s.mu.Lock()
	if !waiter.granted {
		s.waiters = slices.DeleteFunc(s.waiters, func(w *slotWaiter) bool { return w == waiter })
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.release(waiter.project)
}

// signalFreed notes that a slot became free.
func (s *concurrencySemaphore) signalFreed() {
	select {
	case s.freed <- struct{}{}:
	default:
	}
}

// acquire blocks until a slot for project is available or ctx is done.
func (s *concurrencySemaphore) acquire(ctx context.Context, project string) error {
	return s.await(ctx, s.wait(project))
}

// await blocks until waiter holds its slot or ctx is done, when it gives
// waiter up.
func (s *concurrencySemaphore) await(ctx context.Context, waiter *slotWaiter) error {
	select {
	case <-waiter.ready:
		return nil
	case <-ctx.Done():
		s.cancel(waiter)
		return ctx.Err()
	}
}

// release returns a slot project held.
func (s *concurrencySemaphore) release(project string) {
	s.mu.Lock()
	s.used--
	if project != "" {
		if s.running[project]--; s.running[project] <= 0 {
			delete(s.running, project)
		}
	}
	s.grantLocked()
	s.mu.Unlock()
	s.signalFreed()
}

// resize changes the global limit. Slots already in use are never revoked
// out from under a running task; a shrink only holds back new ones until
// enough have been released.
func (s *concurrencySemaphore) resize(newLimit int) {
	s.mu.Lock()
	grew := newLimit > s.limit
	s.limit = newLimit
	s.grantLocked()
	s.mu.Unlock()
	if grew {
		s.signalFreed()
	}
}

// setProjectLimits replaces the projects' own limits, keyed by target.
func (s *concurrencySemaphore) setProjectLimits(limits map[string]int) {
	s.mu.Lock()
	s.projectLimits = maps.Clone(limits)
	s.grantLocked()
	s.mu.Unlock()
	s.signalFreed()
}

// setProjectReserves replaces the projects' reserved slots, keyed by
// target.
func (s *concurrencySemaphore) setProjectReserves(reserves map[string]int) {
	s.mu.Lock()
	s.reserves = maps.Clone(reserves)
	s.grantLocked()
	s.mu.Unlock()
	s.signalFreed()
}

// globalLimit returns the global limit.
func (s *concurrencySemaphore) globalLimit() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limit
}

// free returns how many global slots are free.
func (s *concurrencySemaphore) free() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return max(s.limit-s.used, 0)
}

// projectRoom returns how many more jobs project may start before reaching
// its own limit, ignoring the global one, and whether it has a limit of its
// own at all.
func (s *concurrencySemaphore) projectRoom(project string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	limit, own := s.projectLimitLocked(project)
	if !own {
		return 0, false
	}
	return max(limit-s.running[project], 0), true
}

// projectUsage is one project's slot use: how many it holds, its effective
// limit, and whether that limit is its own or the global fallback.
type projectUsage = core.ProjectSlots

// usage returns every project's slot use for projects, and the global use.
func (s *concurrencySemaphore) usage(projects []string) map[string]projectUsage {
	s.mu.Lock()
	defer s.mu.Unlock()
	usage := make(map[string]projectUsage, len(projects))
	for _, project := range projects {
		limit, own := s.projectLimitLocked(project)
		usage[project] = projectUsage{Running: s.running[project], Limit: limit, Own: own, Reserved: s.reserveLocked(project)}
	}
	return usage
}

// projectFull reports whether project holds as many slots as its own limit,
// with the wait reason a job of it shows while it waits (issue #2696). A
// project without a limit of its own is never full on its own account.
func (s *concurrencySemaphore) projectFull(project string) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	limit, own := s.projectLimitLocked(project)
	running := s.running[project]
	if !own || running < limit {
		return false, ""
	}
	return true, projectSlotWaitReason(project, running, limit)
}

// heldForOthers reports whether project cannot take a free global slot only
// because the free slots are reserved for other projects, with the wait
// reason a job of it shows while it waits (issue #2698).
func (s *concurrencySemaphore) heldForOthers(project string) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.used >= s.limit || s.roomLocked(project) {
		return false, ""
	}
	if limit, own := s.projectLimitLocked(project); own && s.running[project] >= limit {
		return false, ""
	}
	_, most := s.heldLocked(project)
	return true, reservedSlotWaitReason(s.limit-s.used, most)
}

// reservedSlotWaitReason is the wait reason of a job whose project could
// run more, but whose free global slots are reserved for other projects.
func reservedSlotWaitReason(free int, project string) string {
	return fmt.Sprintf("%sthe %d free slot(s) are reserved for other projects, such as %s", reservedSlotWaitPrefix, free, project)
}

// reservedSlotWaitPrefix starts every reservedSlotWaitReason.
const reservedSlotWaitPrefix = "waits for a free slot: "

// projectSlotWaitReason is the wait reason of a job waiting on its project's
// own limit.
func projectSlotWaitReason(project string, running, limit int) string {
	return fmt.Sprintf("waits for a free slot in %s (%d/%d running)", project, running, limit)
}

// SettingsUpdate and SettingsSnapshot live in package core so the browser
// dashboard's settings modal can speak them without importing the
// root package.
type SettingsUpdate = core.SettingsUpdate

// SettingsSnapshot is the engine's live settings.
type SettingsSnapshot = core.SettingsSnapshot

type settingsRequest struct {
	update SettingsUpdate
	done   chan settingsResult
}

type settingsResult struct {
	snapshot SettingsSnapshot
	err      error
}

func (w *Engine) settingsRequestsChan() chan settingsRequest {
	w.settingsOnce.Do(func() { w.settingsRequests = make(chan settingsRequest) })
	return w.settingsRequests
}

// ApplySettings validates and applies update, returning the resulting
// settings snapshot. It hands the update to the running Run loop, which
// owns the mutated fields, so it only takes effect once Run is looping. An
// update that changes nothing is a read, answered from CurrentSettings
// without waiting on the loop at all.
func (w *Engine) ApplySettings(ctx context.Context, update SettingsUpdate) (SettingsSnapshot, error) {
	if update == (SettingsUpdate{}) {
		return w.CurrentSettings(ctx)
	}
	if err := w.checkReady(ctx); err != nil {
		return SettingsSnapshot{}, err
	}
	request := settingsRequest{update: update, done: make(chan settingsResult, 1)}
	select {
	case w.settingsRequestsChan() <- request:
	case <-ctx.Done():
		return SettingsSnapshot{}, ctx.Err()
	}
	select {
	case result := <-request.done:
		return result.snapshot, result.err
	case <-ctx.Done():
		return SettingsSnapshot{}, ctx.Err()
	}
}

// CurrentSettings reports the live settings snapshot without changing
// anything. It reads the snapshot the Run loop last published rather than
// asking the loop, which may be in the middle of a poll, so the settings
// modal renders immediately. Before Run has published one,
// nothing has changed the settings yet, so they are read as configured.
func (w *Engine) CurrentSettings(ctx context.Context) (SettingsSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return SettingsSnapshot{}, err
	}
	if snapshot := w.settingsView.Load(); snapshot != nil {
		return *snapshot, nil
	}
	return w.settingsSnapshot(), nil
}

// publishSettings records the current settings for CurrentSettings and
// returns them. Like settingsSnapshot, it must only be called from the Run
// loop's goroutine.
func (w *Engine) publishSettings() SettingsSnapshot {
	snapshot := w.settingsSnapshot()
	w.settingsView.Store(&snapshot)
	return snapshot
}

// validateSettingsUpdate checks update in isolation, before it reaches the
// Run loop, so malformed requests fail fast with a useful message instead of
// silently corrupting state owned by that loop.
func validateSettingsUpdate(update SettingsUpdate) error {
	if update.Concurrency != nil && (*update.Concurrency < 1 || *update.Concurrency > maxConcurrencyPermits) {
		return fmt.Errorf("concurrency must be between 1 and %d", maxConcurrencyPermits)
	}
	if update.TempDirs != nil {
		if _, err := normalizeTempDirs(*update.TempDirs); err != nil {
			return err
		}
	}
	if update.UnblockInterval != nil {
		if _, err := parseUnblockInterval(*update.UnblockInterval); err != nil {
			return err
		}
	}
	return nil
}

// applySettingsRequest mutates the fields owned by the Run loop and returns
// the resulting snapshot. It must only be called from the Run loop's
// goroutine, the same rule handleJobAction's callers already follow.
func (w *Engine) applySettingsRequest(update SettingsUpdate, sem *concurrencySemaphore) settingsResult {
	if err := validateSettingsUpdate(update); err != nil {
		return settingsResult{err: err}
	}
	if update.UnblockAgent != nil || update.UnblockModel != nil {
		config := w.unblockSettings()
		if update.UnblockAgent != nil {
			config.Agent = strings.TrimSpace(*update.UnblockAgent)
		}
		if update.UnblockModel != nil {
			config.Model = strings.TrimSpace(*update.UnblockModel)
		}
		if err := validateUnblockAgent(w.registry(), config); err != nil {
			return settingsResult{err: err}
		}
		w.SetUnblockAgent(config)
	}
	if update.UnblockInterval != nil {
		interval, _ := parseUnblockInterval(*update.UnblockInterval)
		if interval != w.UnblockInterval() {
			w.SetUnblockInterval(interval)
			if interval > 0 {
				w.logf("checking for stuck jobs every %s", formatInterval(interval))
			} else {
				w.logf("stuck-job watchdog turned off")
			}
		}
	}
	if update.Concurrency != nil {
		w.Concurrency = *update.Concurrency
		sem.resize(w.Concurrency)
	}
	if update.ReadyState != nil {
		w.ReadyState = strings.TrimSpace(*update.ReadyState)
	}
	if update.AllowedCommenters != nil {
		w.AllowedCommenters = splitAllowedCommenters(strings.Join(*update.AllowedCommenters, ","))
		allowed := append([]string(nil), w.AllowedCommenters...)
		w.allowedCommenters.Store(&allowed)
	}
	if update.NoMerge != nil {
		w.noMerge.Store(*update.NoMerge)
	}
	if update.NoChangelog != nil {
		w.noChangelog.Store(*update.NoChangelog)
	}
	if update.AutoUpdate != nil {
		w.autoUpdate.Store(*update.AutoUpdate)
	}
	if update.TempDirs != nil {
		dirs, _ := normalizeTempDirs(*update.TempDirs)
		w.SetTempDirs(dirs)
	}
	return settingsResult{snapshot: w.publishSettings()}
}

// registry returns the agent registry this run was configured with, falling
// back to the run's own when the instance carries none. Every settings
// surface reads the agent list from here rather than from the two names aviary
// used to ship, so a .aviary.config.json agent is selectable without a code
// change.
func (w *Engine) registry() *clidefs.Registry {
	if w.Registry != nil {
		return w.Registry
	}
	return llm.CLIProviders()
}

// agentOptions lists the registered CLI providers with the models and levels
// each accepts, for the dashboard's agent selector.
func (w *Engine) agentOptions() []core.AgentOption {
	registry := w.registry()
	names := registry.Providers()
	options := make([]core.AgentOption, 0, len(names))
	for _, name := range names {
		definition, ok := registry.Lookup(name)
		if !ok {
			continue
		}
		options = append(options, core.AgentOption{
			Name:   name,
			Models: definition.Models.Values(),
			Levels: definition.Levels.Values(),
		})
	}
	return options
}

// settingsSnapshot reads the fields applySettingsRequest owns. Like that
// function, it must only be called from the Run loop's goroutine.
func (w *Engine) settingsSnapshot() SettingsSnapshot {
	return SettingsSnapshot{
		Concurrency: w.Concurrency,
		ReadyState:  w.ReadyState,
		// ReadyStateDefault surfaces the value projectReadyState falls back to
		// when ReadyState is unset, so the settings UI can show
		// what's actually in effect instead of leaving the field blank.
		ReadyStateDefault: projectReadyState(w.ReadyState, ""),
		AllowedCommenters: append([]string(nil), w.AllowedCommenters...),
		NoMerge:           w.noMerge.Load(),
		NoChangelog:       w.noChangelog.Load(),
		AutoUpdate:        w.autoUpdate.Load(),
		TempDirs:          w.TempDirs(),
		TempDirDefault:    filepath.Clean(os.TempDir()),
		Agents:            w.registry().Providers(),
		AgentOptions:      w.agentOptions(),
		ConfiguredAgents:  w.configuredAgents(),
		UnblockInterval:   unblockIntervalText(w.UnblockInterval()),
		UnblockAgent:      w.unblockSettings().Agent,
		UnblockModel:      w.unblockSettings().Model,
		UnblockDefault:    w.unblockDefault(),
	}
}

// unblockIntervalText renders the watchdog interval the way the dashboard and
// the config file take it back.
func unblockIntervalText(interval time.Duration) string {
	if interval <= 0 {
		return "0"
	}
	return formatInterval(interval)
}

// unblockDefault is the coding agent spec the unblock call falls back to.
func (w *Engine) unblockDefault() string {
	runner, ok := w.runner().(CommandRunner)
	if !ok {
		return ""
	}
	return runner.specForSession(AgentSession{}).String()
}

// runner returns the AgentRunner new dispatches should use, applying the
// live settings on top of the configured CommandRunner. Unlike the fields
// applySettingsRequest owns, this is read from goroutines spawned by the Run
// loop as well as the loop itself, so those settings are stored atomically
// rather than left to single-goroutine ownership.
func (w *Engine) runner() AgentRunner {
	if runner, ok := w.Runner.(CommandRunner); ok {
		runner.NoMerge = w.noMerge.Load()
		runner.NoChangelog = w.noChangelog.Load()
		if allowed := w.allowedCommenters.Load(); allowed != nil {
			runner.AllowedCommenters = *allowed
		}
		return runner
	}
	return w.Runner
}

// configuredAgents returns the agent specs new dispatches may use: the
// CommandRunner's default and every target's, as the Aviary agents projects
// are attached to resolve them. It reports nothing for runners that carry no
// agent configuration at all.
func (w *Engine) configuredAgents() []string {
	runner, ok := w.Runner.(CommandRunner)
	if !ok {
		return nil
	}
	var specs []string
	if len(runner.Agents) > 0 {
		specs = append(specs, runner.Agents...)
	} else if runner.Agent != "" {
		specs = append(specs, runner.Agent)
	}
	targets := make([]string, 0, len(runner.TargetAgents))
	for target := range runner.TargetAgents {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	for _, target := range targets {
		for _, spec := range runner.TargetAgents[target] {
			if !slices.Contains(specs, spec) {
				specs = append(specs, spec)
			}
		}
	}
	// A project's own merge and discuss models (issue #1909).
	for _, kind := range config.ProjectJobKinds {
		kindTargets := make([]string, 0, len(runner.KindAgents[kind]))
		for target := range runner.KindAgents[kind] {
			kindTargets = append(kindTargets, target)
		}
		sort.Strings(kindTargets)
		for _, target := range kindTargets {
			for _, spec := range runner.KindAgents[kind][target] {
				if !slices.Contains(specs, spec) {
					specs = append(specs, spec)
				}
			}
		}
	}
	return specs
}

// agentStillConfigured reports whether a persisted session's agent is one the
// current configuration would still dispatch to. Work state
// written by an earlier run must not pin an issue to an agent the -agent flag
// no longer includes. Runners that expose no agent configuration can't
// contradict the persisted value, so their sessions resume unchanged.
func (w *Engine) agentStillConfigured(agent string) bool {
	agent = strings.TrimSpace(agent)
	if agent == "" {
		return false
	}
	configured := w.configuredAgents()
	if len(configured) == 0 {
		return true
	}
	for _, candidate := range configured {
		if strings.TrimSpace(candidate) == agent {
			return true
		}
	}
	return false
}
