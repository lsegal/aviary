package projects

import (
	"context"

	"github.com/lsegal/aviary/internal/projects/core"
)

// pausedDecision is what a poll's reads of one paused issue decided.
type pausedDecision struct {
	wake   core.PausedWake
	reason string
	// rejected is the pull request whose rejection restarts the work.
	rejected int
	// own is the state of the issue's own pull requests, when it was read.
	own *OriginatingWorkState
	// stackOn is the blocker's open pull request that work waiting only on
	// its blocker can be stacked on.
	stackOn int
}

// decidePaused reads what one paused issue's wake check needs and decides it.
func (w *Engine) decidePaused(ctx context.Context, checker WorkClosureChecker, paused core.PausedWork, issue Issue) pausedDecision {
	var decision pausedDecision
	decision.wake, decision.reason, decision.rejected, decision.own = w.pausedWake(ctx, checker, paused, issue)
	if decision.wake == core.PausedStay && paused.Kind == core.PausedBlocked {
		decision.stackOn, _ = w.stackableOnDependency(ctx, checker, issue)
	}
	return decision
}

// decidePausedIssues decides the issues whose key is in paused, several at a
// time, and returns the decisions by key. The poll applies them in the order
// it lists the issues (issue #2571).
func (w *Engine) decidePausedIssues(ctx context.Context, checker WorkClosureChecker, paused map[string]core.PausedWork, issues []Issue) map[string]pausedDecision {
	var reads []Issue
	queued := make(map[string]bool, len(paused))
	for _, issue := range issues {
		key := issueKey(issue)
		if _, ok := paused[key]; ok && !queued[key] {
			queued[key] = true
			reads = append(reads, issue)
		}
	}
	decided := make([]pausedDecision, len(reads))
	_ = core.ReadEach(len(reads), func(i int) error {
		decided[i] = w.decidePaused(ctx, checker, paused[issueKey(reads[i])], reads[i])
		return nil
	})
	decisions := make(map[string]pausedDecision, len(reads))
	for i, issue := range reads {
		decisions[issueKey(issue)] = decided[i]
	}
	return decisions
}

// hydrateIssues reads each issue back from GitHub, several at a time, and
// returns each one's error.
func hydrateIssues(ctx context.Context, hydrator IssueHydrator, issues []Issue) []error {
	errs := make([]error, len(issues))
	_ = core.ReadEach(len(issues), func(i int) error {
		// One issue that cannot be read does not stop the others.
		errs[i] = hydrator.HydrateIssue(ctx, issues[i].Repository, &issues[i])
		return nil
	})
	return errs
}

// readWorkStates reads each issue's work state, several at a time. One that
// cannot be read is nil.
func readWorkStates(ctx context.Context, checker WorkClosureChecker, issues []Issue) []*OriginatingWorkState {
	states := make([]*OriginatingWorkState, len(issues))
	_ = core.ReadEach(len(issues), func(i int) error {
		if state, err := checker.OriginatingWorkState(ctx, issues[i].Repository, issues[i].Number); err == nil {
			states[i] = &state
		}
		return nil
	})
	return states
}
