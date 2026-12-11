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
	w.slotsMu.Lock()
	defer w.slotsMu.Unlock()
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
	w.slotsMu.Lock()
	defer w.slotsMu.Unlock()
	w.slots.Store(sem)
	sem.setProjectLimits(w.projectConcurrency())
}

// markProjectSlotWaits gives every queued job in list whose project is at
// its own limit that wait reason, so the board and project_job_explain tell
// a wait on the project's limit from one on the global limit (issue #2696).
func markProjectSlotWaits(list []JobSnapshot, sem *concurrencySemaphore) {
	for i := range list {
		if list[i].Status != "queued" || list[i].WaitReason != "" {
			continue
		}
		if full, reason := sem.projectFull(list[i].Target); full {
			list[i].WaitReason = reason
		}
	}
}
