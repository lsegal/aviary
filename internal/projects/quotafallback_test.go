package projects

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/domain"
)

// quotaHarness runs jobs on two fake agents, "primary" and "backup", whose
// quota readings the test controls. Each renders its own first argument, so
// the record shows which one ran.
type quotaHarness struct {
	t      *testing.T
	runner CommandRunner
	record string
	mu     sync.Mutex
	quotas map[string]string
}

func newQuotaHarness(t *testing.T, behaviour fakeAgentRun, quotas map[string]string, tweaks ...func(*clidefs.Definition)) *quotaHarness {
	t.Helper()
	definition := func(name string) clidefs.Definition {
		d := clidefs.Definition{
			Name: name, Binary: name,
			Session: clidefs.Session{Assign: clidefs.AssignNone},
			Output:  clidefs.Output{Format: "plain"},
			Args: clidefs.Args{
				Run:    []clidefs.Fragment{{Args: []string{name + "-run", "{prompt}"}}},
				Resume: []clidefs.Fragment{{Args: []string{name + "-resume", "{prompt}"}}},
			},
		}
		if name == "primary" {
			for _, tweak := range tweaks {
				tweak(&d)
			}
		}
		return d
	}
	// Each install points the fake at a fresh record file, so the second
	// one's is where both agents record.
	primary, _ := behaviour.install(t, definition("primary"))
	backup, record := behaviour.install(t, definition("backup"))
	registry, err := clidefs.NewRegistry(primary, backup)
	require.NoError(t, err)
	h := &quotaHarness{t: t, record: record, quotas: quotas}
	h.runner = CommandRunner{
		Agent: "primary", Definitions: registry, Repo: "o/r",
		TargetAgents: map[string][]string{"o/r": {"primary", "backup"}},
		Quotas:       h.readQuotas,
		QuotaRecheck: 10 * time.Millisecond,
	}
	return h
}

func (h *quotaHarness) readQuotas() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	readings := make(map[string]string, len(h.quotas))
	for name, reading := range h.quotas {
		readings[name] = reading
	}
	return readings
}

func (h *quotaHarness) setQuota(provider, reading string) {
	h.mu.Lock()
	h.quotas[provider] = reading
	h.mu.Unlock()
}

// ran lists the first argument of every invocation, naming the agent and
// whether it was a fresh run or a resume.
func (h *quotaHarness) ran() []string {
	var ran []string
	for _, invocation := range fakeAgentInvocationRecords(h.t, h.record) {
		ran = append(ran, invocation.Args[0])
	}
	return ran
}

func (h *quotaHarness) run(session AgentSession, onUpdate func(AgentSession)) ([]AgentSession, string, error) {
	var mu sync.Mutex
	var updates []AgentSession
	var output strings.Builder
	err := h.runner.RunSessionWithOutput(context.Background(), Issue{Number: 7, Target: "o/r"}, session, func(update AgentSession) {
		mu.Lock()
		updates = append(updates, update)
		mu.Unlock()
		if onUpdate != nil {
			onUpdate(update)
		}
	}, &output)
	return updates, output.String(), err
}

func quotaSwitches(updates []AgentSession) []string {
	var switches []string
	for _, update := range updates {
		if update.QuotaSwitch != "" {
			switches = append(switches, update.QuotaSwitch)
		}
	}
	return switches
}

// A job resumed on a provider with 0% left in one of its windows starts on
// the first fallback with quota instead, in a fresh session, and says so.
func TestQuotaDispatchOnExhaustedPrimaryRunsOnFallback(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{
		"primary": "5h 0% left, week 84% left",
		"backup":  "week 92% left",
	})
	updates, output, err := h.run(AgentSession{ID: "s1", Agent: "primary", Resume: true}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"backup-run"}, h.ran(), "the job never started on the exhausted primary")
	assert.Equal(t, []string{"switched primary → backup (primary 5h quota 0%)"}, quotaSwitches(updates))
	assert.Contains(t, output, "switched primary → backup (primary 5h quota 0%)", "the job log names the switch")
	for _, update := range updates {
		if update.QuotaSwitch != "" {
			assert.Equal(t, "backup", update.Agent)
		}
	}
}

// A run that dies on a quota error its reading did not show yet continues on
// the fallback instead of failing.
func TestQuotaErrorMidRunContinuesOnFallback(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{FailOn: invocation(0), FailText: "ERROR: You've hit your usage limit. Try again later."}, map[string]string{
		"primary": "5h 40% left",
		"backup":  "week 92% left",
	})
	updates, output, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.NoError(t, err, "the job continued on the fallback rather than failing")
	assert.Equal(t, []string{"primary-run", "backup-run"}, h.ran())
	assert.Equal(t, []string{"switched primary → backup (primary quota error)"}, quotaSwitches(updates))
	assert.Contains(t, output, "ran out of quota mid-run")
}

// A run that fails for any other reason fails as before, with no switch.
func TestOrdinaryFailureDoesNotSwitchModels(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{FailOn: invocation(0)}, map[string]string{
		"primary": "5h 40% left",
		"backup":  "week 92% left",
	})
	updates, _, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.Error(t, err)
	assert.Equal(t, []string{"primary-run"}, h.ran())
	assert.Empty(t, quotaSwitches(updates))
}

// With no model left with quota, the job waits for quota, saying when it
// resets, and resumes by itself once the primary's quota is back, on the
// primary.
func TestNoFallbackWithQuotaWaitsAndResumesOnPrimaryAtReset(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{
		"primary": "5h 0% left (resets 21:45), week 60% left",
		"backup":  "week 0% left",
	})
	updates, output, err := h.run(AgentSession{ID: "s1", Agent: "primary", Resume: true}, func(update AgentSession) {
		if update.QuotaWait != "" {
			h.setQuota("primary", "5h 100% left, week 60% left")
		}
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"primary-resume"}, h.ran(), "the job resumed its own session on the primary after the reset")
	assert.Empty(t, quotaSwitches(updates))
	var waits []string
	over := false
	for _, update := range updates {
		if update.QuotaWait != "" {
			waits = append(waits, update.QuotaWait)
		}
		over = over || update.QuotaWaitOver
	}
	assert.Equal(t, []string{"waiting for quota (resets at 21:45): primary 5h quota 0%"}, waits)
	assert.True(t, over, "the end of the wait was reported")
	assert.Contains(t, output, "waiting for quota (resets at 21:45)")
}

// A job waiting for quota stops waiting when its run is cancelled.
func TestQuotaWaitEndsWithTheRun(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{"primary": "5h 0% left", "backup": "week 0% left"})
	ctx, cancel := context.WithCancel(context.Background())
	err := h.runner.RunSession(ctx, Issue{Number: 7, Target: "o/r"}, AgentSession{Agent: "primary"}, func(update AgentSession) {
		if update.QuotaWait != "" {
			cancel()
		}
	})
	require.ErrorIs(t, err, context.Canceled)
}

// New work goes back to the primary once its quota resets, and the
// low-water mark moves new work before a provider reaches 0% while a job
// already running there keeps going.
func TestNewWorkReturnsToPrimaryAfterResetAndHonoursLowWater(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{"primary": "5h 0% left", "backup": "week 92% left"})
	assert.Equal(t, "backup", h.runner.AgentNameFor("o/r"))
	h.setQuota("primary", "5h 100% left")
	assert.Equal(t, "primary", h.runner.AgentNameFor("o/r"), "new work returns to the primary after its reset")

	h.setQuota("primary", "5h 3% left")
	assert.Equal(t, "primary", h.runner.AgentNameFor("o/r"), "without a low-water mark only 0% moves work")
	h.runner.QuotaLowWater = 5
	assert.Equal(t, "backup", h.runner.AgentNameFor("o/r"), "below the low-water mark new work moves")

	updates, _, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"primary-run"}, h.ran(), "a job already on the primary keeps it until it is out")
	assert.Empty(t, quotaSwitches(updates))
}

// Merge and discuss jobs fall back along their own kind's models.
func TestQuotaCandidatesFollowTheJobKind(t *testing.T) {
	runner := CommandRunner{
		Agents:       []string{"codex"},
		TargetAgents: map[string][]string{"o/r": {"codex/gpt-5", "claude/opus"}},
		KindAgents:   map[string]map[string][]string{"merge": {"o/r": {"claude/haiku", "codex/gpt-5"}}},
	}
	assert.Equal(t, []string{"claude/haiku", "codex/gpt-5"}, runner.quotaCandidates(Issue{Target: "o/r", Skill: SkillSafeMerge}))
	assert.Equal(t, []string{"codex/gpt-5", "claude/opus"}, runner.quotaCandidates(Issue{Target: "o/r", Skill: SkillDiscuss}))
	assert.Equal(t, []string{"codex/gpt-5", "claude/opus"}, runner.quotaCandidates(Issue{Target: "o/r"}))
	assert.Equal(t, []string{"codex"}, runner.quotaCandidates(Issue{Target: "other/repo"}))
}

func TestQuotaWindows(t *testing.T) {
	assert.Equal(t, []quotaWindow{{Label: "5h", Left: 0, Resets: "Mon 21:45"}, {Label: "week", Left: 84}},
		quotaWindows("5h 0% left (resets Mon 21:45), week 84% left"))
	assert.Equal(t, []quotaWindow{{Left: 12}}, quotaWindows("12% left"))
	assert.Empty(t, quotaWindows("unavailable: signed out"))
	window, short := quotaShortfall("session 4% left, week 50% left", 5)
	assert.True(t, short)
	assert.Equal(t, "claude session quota 4%", quotaReason("claude", window))
	_, short = quotaShortfall("session 5% left", 5)
	assert.False(t, short)
}

func TestQuotaErrorFailure(t *testing.T) {
	for _, tail := range []string{
		"ERROR: You've hit your usage limit.",
		"API Error: 429 Too Many Requests",
		"Error: rate limit exceeded, please retry",
		`{"error":{"type":"insufficient_quota"}}`,
	} {
		assert.True(t, quotaErrorFailure(&domain.RunFailure{Err: errors.New("agent failed: exit status 1"), Output: tail}), tail)
	}
	assert.False(t, quotaErrorFailure(&domain.RunFailure{Err: errors.New("agent failed: exit status 1"), Output: "panic: nil pointer"}))
	early := "reading the rate limit code\n" + strings.Repeat("line\n", quotaErrorLines+1) + "panic: nil pointer"
	assert.False(t, quotaErrorFailure(&domain.RunFailure{Err: errors.New("agent failed"), Output: early}),
		"talk about rate limits earlier in the run is not a quota error")
}

func TestApplyQuotaUpdate(t *testing.T) {
	job := JobSnapshot{Status: "active", Agent: "codex", Model: "gpt-6.1-terra", SessionID: "old"}
	assert.True(t, applyQuotaUpdate(&job, AgentSession{Agent: "claude/opus", ID: "new", QuotaSwitch: "switched codex/gpt-6.1-terra → claude/opus (codex 5h quota 0%)"}))
	assert.Equal(t, "claude", job.Agent)
	assert.Equal(t, "opus", job.Model)
	assert.Equal(t, "new", job.SessionID)
	assert.Equal(t, "switched codex/gpt-6.1-terra → claude/opus (codex 5h quota 0%)", job.QuotaSwitch)

	assert.True(t, applyQuotaUpdate(&job, AgentSession{QuotaWait: "waiting for quota (resets at 21:45): claude week quota 0%"}))
	assert.Equal(t, "waiting", job.Status)
	assert.Equal(t, "waiting for quota (resets at 21:45): claude week quota 0%", job.WaitReason)
	assert.True(t, applyQuotaUpdate(&job, AgentSession{QuotaWaitOver: true}))
	assert.Equal(t, "active", job.Status)
	assert.Empty(t, job.WaitReason)
	assert.False(t, applyQuotaUpdate(&job, AgentSession{ID: "other"}))
}

func TestFallbackJobsListsRunningJobsOnFallbacks(t *testing.T) {
	jobs := []JobSnapshot{
		{Target: "o/r", Number: 1, Title: "one", Status: "active", QuotaSwitch: "switched a → b (a 5h quota 0%)"},
		{Target: "o/r", Number: 2, Status: "active"},
		{Target: "o/r", Number: 3, Status: "complete", QuotaSwitch: "switched a → b (a quota error)"},
		{Target: "o/other", Number: 4, Status: "waiting", QuotaSwitch: "switched a → b (a week quota 0%)"},
	}
	assert.Equal(t, []map[string]any{
		{"target": "o/r", "number": 1, "title": "one", "quota_switch": "switched a → b (a 5h quota 0%)"},
	}, fallbackJobs(jobs, []string{"o/r"}))
	assert.Len(t, fallbackJobs(jobs, nil), 2)
}

// dropQuotaOnceRunning sets provider's reading once the first invocation is
// recorded, as a quota reading that reaches 0% while the agent is mid-turn.
func (h *quotaHarness) dropQuotaOnceRunning(provider, reading string) {
	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if recorded, _ := os.ReadFile(h.record); len(recorded) > 0 {
				h.setQuota(provider, reading)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
}

// A job still running when its provider's reading drops to 0% is stopped,
// checkpointed and continued on the first fallback with quota right away,
// rather than running on until the provider refuses it (#2134).
func TestQuotaDropMidRunSwitchesRunningJobToFallback(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{HangOn: invocation(0)}, map[string]string{
		"primary": "5h 40% left",
		"backup":  "week 92% left",
	})
	h.dropQuotaOnceRunning("primary", "5h 0% left (resets 21:45)")
	started := time.Now()
	updates, output, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.NoError(t, err, "the job continued on the fallback")
	assert.Less(t, time.Since(started), 20*time.Second, "the running agent was stopped, not left to finish its turn")
	assert.Equal(t, []string{"primary-run", "backup-run"}, h.ran())
	assert.Equal(t, []string{"switched primary → backup (primary 5h quota 0%)"}, quotaSwitches(updates))
	assert.Contains(t, output, "primary ran out of quota mid-run (primary 5h quota 0%); stopped it")
	assert.Contains(t, output, "switched primary → backup (primary 5h quota 0%)")
}

// A running job whose provider drops to 0% with no fallback left with quota
// keeps running and finishes as it would have.
func TestQuotaDropMidRunWithoutFallbackLeavesJobRunning(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{HangOn: invocation(0), HangFor: 300 * time.Millisecond}, map[string]string{
		"primary": "5h 40% left",
		"backup":  "week 0% left",
	})
	h.dropQuotaOnceRunning("primary", "5h 0% left")
	updates, output, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"primary-run"}, h.ran())
	assert.Empty(t, quotaSwitches(updates))
	assert.NotContains(t, output, "mid-run")
}

// A percentage too large to be a number is not a window, and the rest of the
// reading still parses.
func TestQuotaWindowsSkipsUnparseablePercent(t *testing.T) {
	assert.Equal(t, []quotaWindow{{Label: "week", Left: 5}},
		quotaWindows("5h 99999999999999999999% left, week 5% left"))
}

func TestQuotaRecheckDefaultsToRefreshInterval(t *testing.T) {
	assert.Equal(t, quotaRefreshInterval, CommandRunner{}.quotaRecheck())
	assert.Equal(t, time.Second, CommandRunner{QuotaRecheck: time.Second}.quotaRecheck())
}

// A run that dies on a quota error its reading does not show, with no
// fallback left with quota, fails as it is rather than switching or waiting.
func TestQuotaErrorWithoutFallbackFailsAsIs(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{FailOn: invocation(0), FailText: "ERROR: You've hit your usage limit."}, map[string]string{
		"primary": "5h 40% left",
		"backup":  "week 0% left",
	})
	updates, output, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.Error(t, err)
	assert.True(t, quotaErrorFailure(err), "the quota error is what the job fails with")
	assert.Equal(t, []string{"primary-run"}, h.ran())
	assert.Empty(t, quotaSwitches(updates))
	assert.NotContains(t, output, "mid-run")
}

// A run that reported its checkout and session before a quota error is
// checkpointed in that checkout, and the fallback continues there.
func TestQuotaErrorCheckpointsReportedCheckoutBeforeSwitch(t *testing.T) {
	_, checkout := checkpointRepo(t)
	h := newQuotaHarness(t, fakeAgentRun{
		FailOn: invocation(0), FailText: "ERROR: You've hit your usage limit.",
		Session: "primary-session", Checkout: checkout,
	}, map[string]string{"primary": "5h 40% left", "backup": "week 92% left"}, func(d *clidefs.Definition) {
		d.Session = clidefs.Session{Assign: clidefs.AssignCapture, Capture: `session id: (\S+)`}
	})
	updates, output, err := h.run(AgentSession{Agent: "primary"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"primary-run", "backup-run"}, h.ran())
	reported := map[string]bool{}
	for _, update := range updates {
		reported[update.ID] = true
		reported[update.CheckoutDirectory] = true
	}
	assert.True(t, reported["primary-session"], "the primary reported its session")
	assert.True(t, reported[checkout], "the primary reported its checkout")
	assert.Contains(t, output, "Checkpoint before the switch: "+checkpointNothing+".",
		"the reported checkout was checkpointed before the switch")
}

// A job waiting for quota with every model out moves to the first fallback
// whose quota comes back, ending the wait.
func TestQuotaWaitEndsOnFallbackWhoseQuotaReturns(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{
		"primary": "5h 0% left (resets 21:45)",
		"backup":  "week 0% left",
	})
	updates, _, err := h.run(AgentSession{ID: "s1", Agent: "primary", Resume: true}, func(update AgentSession) {
		if update.QuotaWait != "" {
			h.setQuota("backup", "week 50% left")
		}
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"backup-run"}, h.ran())
	assert.Equal(t, []string{"switched primary → backup (primary 5h quota 0%)"}, quotaSwitches(updates))
	var order []string
	for _, update := range updates {
		switch {
		case update.QuotaWait != "":
			order = append(order, "wait")
		case update.QuotaWaitOver:
			order = append(order, "over")
		case update.QuotaSwitch != "":
			order = append(order, "switch")
		}
	}
	assert.Equal(t, []string{"wait", "over", "switch"}, order)
}

// A provider blocked by a quota error whose reading still shows quota is
// tried again when every fallback is out too, rather than waited on.
func TestAwaitQuotaRetriesBlockedProviderWhenFallbacksAreOut(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{"primary": "5h 40% left", "backup": "week 0% left"})
	blocked := map[string]bool{"primary": true}
	var reports []AgentSession
	session := AgentSession{ID: "s1", Agent: "primary"}
	got, err := h.runner.awaitQuota(context.Background(), Issue{Number: 7, Target: "o/r"}, session, quotaWait{
		blocked: blocked,
		report:  func(update AgentSession) { reports = append(reports, update) },
		out:     io.Discard,
	})
	require.NoError(t, err)
	assert.Equal(t, session, got)
	assert.Empty(t, blocked, "the provider is no longer blocked")
	assert.Empty(t, reports, "no wait or switch was reported")
}

// A watch whose run ends with its parent context reports no switch, even
// when the quota later runs out.
func TestWatchQuotaStopsWithParentContext(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{"primary": "5h 40% left", "backup": "week 92% left"})
	h.runner.QuotaRecheck = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	runCtx, stop := h.runner.watchQuota(ctx, Issue{Number: 7, Target: "o/r"}, "primary", nil)
	cancel()
	<-runCtx.Done()
	// Give the watch a moment to see the ended run before it is stopped.
	time.Sleep(20 * time.Millisecond)
	h.setQuota("primary", "5h 0% left")
	assert.Empty(t, stop())
	assert.ErrorIs(t, context.Cause(runCtx), context.Canceled)
}

// A switch to a provider whose definition is unknown gives the fresh
// session its own ID, keeps the checkout and run directory, and reports it.
func TestSwitchSessionAssignsIDForUnknownDefinition(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{}, map[string]string{})
	var reports []AgentSession
	var out strings.Builder
	switched := h.runner.switchSession(AgentSession{ID: "old", Agent: "primary", CheckoutDirectory: "/c", RunDir: "/r"},
		"primary", "unknown/model", "primary 5h quota 0%", func(update AgentSession) { reports = append(reports, update) }, &out)
	assert.NotEmpty(t, switched.ID)
	assert.NotEqual(t, "old", switched.ID)
	assert.Equal(t, AgentSession{ID: switched.ID, Agent: "unknown/model", CheckoutDirectory: "/c", RunDir: "/r"}, switched)
	require.Len(t, reports, 1)
	assert.Equal(t, AgentSession{ID: switched.ID, Agent: "unknown/model", QuotaSwitch: "switched primary → unknown/model (primary 5h quota 0%)"}, reports[0])
	assert.Equal(t, "switched primary → unknown/model (primary 5h quota 0%); continuing in a fresh session.\n", out.String())
}

func TestCheckpointForSwitchReportsOutcome(t *testing.T) {
	runner := CommandRunner{}
	issue := Issue{Number: 7, Target: "o/r"}
	var out strings.Builder
	runner.checkpointForSwitch(context.Background(), issue, "", &out)
	assert.Empty(t, out.String(), "a run with no checkout has nothing to checkpoint")

	missing := filepath.Join(t.TempDir(), "gone")
	runner.checkpointForSwitch(context.Background(), issue, missing, &out)
	assert.Equal(t, "Checkpoint before the switch: "+checkpointNothing+" (checkout "+missing+" no longer exists).\n", out.String())

	_, checkout := checkpointRepo(t)
	out.Reset()
	runner.checkpointForSwitch(context.Background(), issue, checkout, &out)
	assert.Equal(t, "Checkpoint before the switch: "+checkpointNothing+".\n", out.String())
}

// A resumed session that dies on a quota error continues on the fallback in
// a fresh session, not the one it resumed.
func TestResumedSessionQuotaErrorContinuesOnFallback(t *testing.T) {
	h := newQuotaHarness(t, fakeAgentRun{FailOn: invocation(0), FailText: "Error: rate limit exceeded"}, map[string]string{
		"primary": "5h 40% left",
		"backup":  "week 92% left",
	})
	updates, _, err := h.run(AgentSession{ID: "s1", Agent: "primary", Resume: true}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"primary-resume", "backup-run"}, h.ran())
	assert.Equal(t, []string{"switched primary → backup (primary quota error)"}, quotaSwitches(updates))
}
