package projects

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
)

// quotaWindowPattern matches one window of a quota reading, as every quota
// reader renders one: an optional label, the percent left, and an optional
// reset time, such as "5h 0% left (resets 21:45)".
var quotaWindowPattern = regexp.MustCompile(`(?:([A-Za-z0-9]+) )?(\d+)% left(?: \(resets ([^)]+)\))?`)

// quotaWindow is one window of a quota reading.
type quotaWindow struct {
	Label  string
	Left   int
	Resets string
}

// quotaWindows parses every window of a quota reading. A reading that is not
// one, such as "unavailable: signed out", has none.
func quotaWindows(reading string) []quotaWindow {
	var windows []quotaWindow
	for _, match := range quotaWindowPattern.FindAllStringSubmatch(reading, -1) {
		left, err := strconv.Atoi(match[2])
		if err != nil {
			continue
		}
		windows = append(windows, quotaWindow{Label: match[1], Left: left, Resets: match[3]})
	}
	return windows
}

// quotaShortfall returns the first window of reading with nothing left, or,
// when lowWater is above zero, with less than lowWater percent left.
func quotaShortfall(reading string, lowWater int) (quotaWindow, bool) {
	for _, window := range quotaWindows(reading) {
		if window.Left == 0 || window.Left < lowWater {
			return window, true
		}
	}
	return quotaWindow{}, false
}

func quotaReadingExhausted(reading string) bool {
	_, short := quotaShortfall(reading, 0)
	return short
}

// providerShortfall reports the window that leaves provider short of quota,
// by the latest reading, against lowWater as quotaShortfall reads it.
func (r CommandRunner) providerShortfall(provider string, lowWater int) (quotaWindow, bool) {
	if r.Quotas == nil {
		return quotaWindow{}, false
	}
	return quotaShortfall(r.Quotas()[provider], lowWater)
}

// quotaReason says why provider is out of quota for a switch or a wait, such
// as "codex 5h quota 0%".
func quotaReason(provider string, window quotaWindow) string {
	label := "quota"
	if window.Label != "" {
		label = window.Label + " quota"
	}
	return fmt.Sprintf("%s %s %d%%", provider, label, window.Left)
}

// quotaCandidates are the specs, in fallback order, a job on issue may run
// on: its project's own models for the job's kind, else the project's job
// models, else the shared agents.
func (r CommandRunner) quotaCandidates(issue Issue) []string {
	kind := ""
	switch {
	case issue.Skill == SkillSafeMerge:
		kind = config.ProjectJobKindMerge
	case issue.Skill == SkillDiscuss || isDiscussionTarget(issue.Target):
		kind = config.ProjectJobKindDiscuss
	}
	if specs := r.KindAgents[kind][issue.Target]; kind != "" && len(specs) > 0 {
		return specs
	}
	if specs := r.TargetAgents[issue.Target]; len(specs) > 0 {
		return specs
	}
	return r.Agents
}

// sessionSpec is the agent spec session runs on.
func (r CommandRunner) sessionSpec(session AgentSession) string {
	if session.Agent != "" {
		return session.Agent
	}
	return r.Agent
}

// fallbackWithQuota returns the first of issue's candidate specs, other than
// current's provider, whose provider has quota left and has not hit a quota
// error in this run, or "" when there is none.
func (r CommandRunner) fallbackWithQuota(issue Issue, current string, blocked map[string]bool) string {
	provider := agentProvider(current)
	for _, spec := range r.quotaCandidates(issue) {
		candidate := agentProvider(spec)
		if candidate == provider || blocked[candidate] {
			continue
		}
		if _, short := r.providerShortfall(candidate, 0); short {
			continue
		}
		return spec
	}
	return ""
}

// quotaRecheck is how often a job waiting for quota rereads it.
func (r CommandRunner) quotaRecheck() time.Duration {
	if r.QuotaRecheck > 0 {
		return r.QuotaRecheck
	}
	return quotaRefreshInterval
}

// run runs a coding agent on issue in session on a model with quota left
// (#2132). Before every launch, a session whose provider has nothing left
// moves to the first fallback that has some, or waits for the quota to reset
// when none does. A run that dies on a quota or rate-limit error has its
// checkout checkpointed and continues on a fallback in a fresh session, which
// the re-entrant job prompt resumes from the branch and pull request. So does
// a run still going when its provider reads 0%, once a fallback has quota
// (#2134).
func (r CommandRunner) run(ctx context.Context, issue Issue, session AgentSession, updateSession func(AgentSession), jobOutput io.Writer) error {
	out := jobOutput
	if out == nil {
		out = io.Discard
	}
	// The run's checkout, as the agent last reported it, is what a mid-run
	// switch checkpoints.
	// The session ID an agent reports after launch is what a retry on the
	// same provider resumes.
	var checkoutMu sync.Mutex
	checkout, reportedID := session.CheckoutDirectory, ""
	report := func(update AgentSession) {
		checkoutMu.Lock()
		if update.CheckoutDirectory != "" {
			checkout = update.CheckoutDirectory
		}
		if update.ID != "" && update.QuotaSwitch == "" {
			reportedID = update.ID
		}
		checkoutMu.Unlock()
		if updateSession != nil {
			updateSession(update)
		}
	}
	// resumePoint is session as a retry on the same provider resumes it: in
	// the checkout and session the agent last reported.
	resumePoint := func(session AgentSession) AgentSession {
		checkoutMu.Lock()
		defer checkoutMu.Unlock()
		session.CheckoutDirectory = checkout
		if reportedID != "" {
			session.ID, session.Resume = reportedID, true
		} else if session.ID != "" {
			session.Resume = true
		}
		return session
	}
	// blocked holds the providers that failed this run with a quota error
	// their reading did not show.
	blocked := map[string]bool{}
	wait := quotaWait{blocked: blocked, report: report, out: out}
	for {
		next, err := r.awaitQuota(ctx, issue, session, wait)
		if err != nil {
			return err
		}
		session = next
		current := r.sessionSpec(session)
		provider := agentProvider(current)
		runCtx, stopWatch := r.watchQuota(ctx, issue, current, maps.Clone(blocked))
		runErr := r.runResumable(runCtx, issue, session, report, jobOutput)
		midRun := stopWatch()
		if runErr == nil || ctx.Err() != nil {
			return runErr
		}
		if midRun != "" {
			// The quota ran out while the agent was still working and a
			// fallback has some: the run was stopped for the switch, which
			// the next pass through awaitQuota makes.
			session = resumePoint(session)
			_, _ = fmt.Fprintf(out, "\n%s ran out of quota mid-run (%s); stopped it and checkpointing its work to continue on a fallback.\n", current, midRun)
			r.checkpointForSwitch(ctx, issue, session.CheckoutDirectory, out)
			continue
		}
		_, exhausted := r.providerShortfall(provider, 0)
		if blocked[provider] || (!exhausted && !quotaErrorFailure(runErr)) {
			return runErr
		}
		if !exhausted && r.fallbackWithQuota(issue, current, map[string]bool{provider: true}) == "" {
			// Only the error says the quota ran out and there is nowhere to
			// go, so the failure stands as it is.
			return runErr
		}
		blocked[provider] = true
		session = resumePoint(session)
		_, _ = fmt.Fprintf(out, "\n%s ran out of quota mid-run (%s); checkpointing its work to continue on a fallback.\n", current, clipFirstLine(runErr))
		r.checkpointForSwitch(ctx, issue, session.CheckoutDirectory, out)
	}
}

// errQuotaSwitch is the cause a run is cancelled with when its provider's
// quota runs out mid-run and a fallback has some.
var errQuotaSwitch = errors.New("provider quota ran out mid-run; switching to a fallback")

// watchQuota returns the context a run on current launches with, and a stop
// function that ends the watch and returns why the run was stopped, or ""
// when it was not. While the run lasts, the quota readings are reread every
// quotaRecheck; once current's provider reads 0% in any window and one of
// issue's other models still has quota, the context is cancelled so the job
// moves to that fallback right away instead of running on until the provider
// refuses it (#2134). With no fallback that has quota, the run is left alone.
func (r CommandRunner) watchQuota(ctx context.Context, issue Issue, current string, blocked map[string]bool) (context.Context, func() string) {
	if r.Quotas == nil || len(r.quotaCandidates(issue)) < 2 {
		return ctx, func() string { return "" }
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	provider := agentProvider(current)
	done := make(chan struct{})
	stopped := make(chan string, 1)
	go func() {
		ticker := time.NewTicker(r.quotaRecheck())
		defer ticker.Stop()
		for {
			select {
			case <-done:
				stopped <- ""
				return
			case <-runCtx.Done():
				stopped <- ""
				return
			case <-ticker.C:
			}
			window, short := r.providerShortfall(provider, 0)
			if !short || r.fallbackWithQuota(issue, current, blocked) == "" {
				continue
			}
			cancel(errQuotaSwitch)
			stopped <- quotaReason(provider, window)
			return
		}
	}()
	return runCtx, func() string {
		close(done)
		reason := <-stopped
		cancel(nil)
		return reason
	}
}

// quotaWait carries what awaitQuota needs from its run: the providers that
// failed this run with a quota error their reading did not show, the session
// update callback, and where to write progress.
type quotaWait struct {
	blocked map[string]bool
	report  func(AgentSession)
	out     io.Writer
}

// awaitQuota returns the session to launch: session itself while its
// provider has quota left, else a fresh session on the first fallback with
// some. With no model left with quota, it reports the job as waiting for
// quota and rereads the quotas until one has some, returning only when the
// job can run or ctx ends.
func (r CommandRunner) awaitQuota(ctx context.Context, issue Issue, session AgentSession, wait quotaWait) (AgentSession, error) {
	blocked, report, out := wait.blocked, wait.report, wait.out
	waiting := ""
	for {
		current := r.sessionSpec(session)
		provider := agentProvider(current)
		window, short := r.providerShortfall(provider, 0)
		if !short && !blocked[provider] {
			if waiting != "" {
				report(AgentSession{QuotaWaitOver: true})
			}
			return session, nil
		}
		reason := provider + " quota error"
		if short {
			reason = quotaReason(provider, window)
		}
		if next := r.fallbackWithQuota(issue, current, blocked); next != "" {
			if waiting != "" {
				report(AgentSession{QuotaWaitOver: true})
			}
			return r.switchSession(session, current, next, reason, report, out), nil
		}
		if !short {
			// Every fallback is out too, but this provider's reading says it
			// has quota: try it again rather than wait on nothing.
			delete(blocked, provider)
			continue
		}
		message := "waiting for quota"
		if window.Resets != "" {
			message += " (resets at " + window.Resets + ")"
		}
		message += ": " + reason
		if message != waiting {
			waiting = message
			_, _ = fmt.Fprintf(out, "Every model this job can run on is out of quota; %s.\n", message)
			report(AgentSession{QuotaWait: message})
		}
		timer := time.NewTimer(r.quotaRecheck())
		select {
		case <-ctx.Done():
			timer.Stop()
			return session, context.Cause(ctx)
		case <-timer.C:
		}
		// Time has passed, so a quota error seen before the wait no longer
		// says anything about the provider.
		clear(blocked)
	}
}

// switchSession moves a job from the current spec to next in a fresh session
// in the same checkout, reporting the switch and its reason.
func (r CommandRunner) switchSession(session AgentSession, current, next, reason string, report func(AgentSession), out io.Writer) AgentSession {
	switched := AgentSession{Agent: next, CheckoutDirectory: session.CheckoutDirectory, RunDir: session.RunDir}
	if definition, ok := r.definition(agentProvider(next)); !ok || definition.AssignsSessionID() {
		if id, err := newSessionID(); err == nil {
			switched.ID = id
		}
	}
	message := fmt.Sprintf("switched %s → %s (%s)", current, next, reason)
	_, _ = fmt.Fprintln(out, message+"; continuing in a fresh session.")
	report(AgentSession{ID: switched.ID, Agent: next, QuotaSwitch: message})
	return switched
}

// checkpointForSwitch commits and pushes what the run left in its checkout,
// so the fallback continues from it.
func (r CommandRunner) checkpointForSwitch(ctx context.Context, issue Issue, checkout string, out io.Writer) {
	if checkout == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	result := checkpointCheckout(ctx, runCheckpointGit, checkpointRun{Target: issue.Target, Number: issue.Number, Checkout: checkout, Issue: issue})
	if result.Detail != "" {
		_, _ = fmt.Fprintf(out, "Checkpoint before the switch: %s (%s).\n", result.Outcome, result.Detail)
	} else {
		_, _ = fmt.Fprintf(out, "Checkpoint before the switch: %s.\n", result.Outcome)
	}
}

// quotaErrorPattern matches what CLIs print when a provider refuses a turn
// for quota or rate limits.
var quotaErrorPattern = regexp.MustCompile(`(?i)\b(rate[ _-]?limit(ed)?|usage limit|quota (exceeded|exhausted)|insufficient[ _]quota|too many requests|hit your (usage )?limit|out of (credits|quota)|resource[ _]exhausted|status(code)?[ :=]*429)\b`)

// quotaErrorLines is how many of a failed run's last output lines are read
// for a quota error, so the agent's own talk about rate limits earlier in the
// run does not count.
const quotaErrorLines = 5

// quotaErrorFailure reports whether a failed run ended on a quota or
// rate-limit error.
func quotaErrorFailure(err error) bool {
	text := err.Error()
	var failure *domain.RunFailure
	if errors.As(err, &failure) {
		text += "\n" + lastLines(failure.Output, quotaErrorLines)
	}
	return quotaErrorPattern.MatchString(text)
}

func clipFirstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return truncate(line, 200)
}

// applyQuotaUpdate records a session update's quota switch or wait on job,
// reporting whether it changed anything: a switch moves the card to the new
// model and session, and a wait shows the job waiting for quota until it ends.
func applyQuotaUpdate(job *JobSnapshot, update AgentSession) bool {
	changed := false
	if update.QuotaSwitch != "" {
		spec, _ := parseAgentSpec(update.Agent)
		job.Agent, job.Model, job.Effort = spec.Name, spec.Model, spec.Level
		job.SessionID, job.QuotaSwitch = update.ID, update.QuotaSwitch
		changed = true
	}
	if update.QuotaWait != "" {
		if job.Status == "active" {
			job.Status = "waiting"
		}
		job.WaitReason, job.WakeAt = update.QuotaWait, time.Time{}
		changed = true
	}
	if update.QuotaWaitOver && job.Status == "waiting" {
		job.Status, job.WaitReason = "active", ""
		changed = true
	}
	return changed
}
