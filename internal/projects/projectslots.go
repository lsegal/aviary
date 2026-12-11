package projects

import "maps"

// SetProjectConcurrency sets the projects with a job limit of their own under
// the global concurrency, keyed by target (issue #2696). A running engine
// applies it at once: a raised limit lets the project's waiting jobs start,
// and a lowered one holds back new jobs until enough have finished.
func (w *Engine) SetProjectConcurrency(limits map[string]int) {
	copied := make(map[string]int, len(limits))
	for target, limit := range limits {
		if limit > 0 {
			copied[target] = limit
		}
	}
	w.projectLimits.Store(&copied)
	if sem := w.slots.Load(); sem != nil {
		sem.setProjectLimits(copied)
	}
}

// projectConcurrency returns the projects' own limits.
func (w *Engine) projectConcurrency() map[string]int {
	if limits := w.projectLimits.Load(); limits != nil {
		return maps.Clone(*limits)
	}
	return nil
}

// useSlots makes sem the engine's slot semaphore, with the projects' own
// limits applied.
func (w *Engine) useSlots(sem *concurrencySemaphore) {
	w.slots.Store(sem)
	sem.setProjectLimits(w.projectConcurrency())
}

// projectSlotWait returns the wait reason of a queued job of project while
// the project is at its own limit, or "" while it is not (issue #2696).
func (w *Engine) projectSlotWait(project string) string {
	sem := w.slots.Load()
	if sem == nil {
		return ""
	}
	_, reason := sem.projectFull(project)
	return reason
}

// projectSlots returns each of projects' slot use, or nil before the engine
// runs.
func (w *Engine) projectSlots(projects []string) map[string]projectUsage {
	sem := w.slots.Load()
	if sem == nil {
		return nil
	}
	return sem.usage(projects)
}
