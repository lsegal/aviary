package projects

import (
	"context"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/modelbalance"
)

// balancedRunner is a CommandRunner whose o/r jobs balance claude/opus and
// codex/gpt-5, falling back to gemini/pro (issue #2718).
func balancedRunner(quotas map[string]string, strategy string) CommandRunner {
	pool := config.NewModelChoice(config.Models("claude/opus", "codex/gpt-5"), strategy, []string{"gemini/pro"})
	return CommandRunner{
		Agents:       []string{"claude/opus"},
		TargetAgents: map[string][]string{"o/r": pool.Chain()},
		TargetPools:  map[string]config.ModelChoice{"o/r": pool},
		Quotas:       func() map[string]string { return quotas },
		Balancer:     modelbalance.New(&modelbalance.MemoryCursors{}),
	}
}

// New jobs take the primaries in turn, skip one whose provider is out of
// quota, and reach the fallbacks only once every primary is.
func TestAssignAgentBalancesPrimariesAcrossNewJobs(t *testing.T) {
	quotas := map[string]string{}
	runner := balancedRunner(quotas, "")
	var got []string
	for range 4 {
		spec, reason := runner.AssignAgent("o/r", "")
		got = append(got, assignment(spec, reason))
	}
	want := []string{
		"assigned claude/opus (round_robin 1/2)", "assigned codex/gpt-5 (round_robin 2/2)",
		"assigned claude/opus (round_robin 1/2)", "assigned codex/gpt-5 (round_robin 2/2)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assignments = %q, want %q", got, want)
	}
	if !runner.Balanced("o/r", "") || runner.Balanced("o/other", "") {
		t.Fatal("only o/r balances its jobs")
	}

	quotas["claude"] = "week 0% left"
	for range 3 {
		if spec, _ := runner.AssignAgent("o/r", ""); spec != "codex/gpt-5" {
			t.Fatalf("with claude spent, job agent = %q", spec)
		}
	}
	quotas["codex"] = "5h 0% left"
	if spec, reason := runner.AssignAgent("o/r", ""); spec != "gemini/pro" || reason != "" {
		t.Fatalf("with every primary spent, job agent = %q (%q), want the fallback", spec, reason)
	}
	quotas["gemini"] = "week 0% left"
	if spec, _ := runner.AssignAgent("o/r", ""); spec != "claude/opus" {
		t.Fatalf("with everything spent, job agent = %q, want the first primary anyway", spec)
	}
	if got := runner.AgentNameFor("o/r"); got != "claude/opus" {
		t.Fatalf("AgentNameFor = %q", got)
	}
}

// A project without a pool keeps the first model with quota and gives no
// reason, as before.
func TestAssignAgentWithoutAPoolKeepsFirstWithQuota(t *testing.T) {
	quotas := map[string]string{}
	runner := CommandRunner{TargetAgents: map[string][]string{"o/r": {"claude/opus", "codex/gpt-5"}}, Quotas: func() map[string]string { return quotas }}
	if spec, reason := runner.AssignAgent("o/r", ""); spec != "claude/opus" || reason != "" {
		t.Fatalf("assignment = %q %q", spec, reason)
	}
	quotas["claude"] = "week 0% left"
	if spec, _ := runner.AssignAgent("o/r", ""); spec != "codex/gpt-5" {
		t.Fatalf("assignment with claude spent = %q", spec)
	}
}

// A saved project with several models reports them, their strategy and
// source, and hands the pool to the runner.
func TestManagerReportsBalancedProjectModels(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(&config.Config{
		Agents: []config.AgentConfig{{Name: "Aviary", Model: config.Models("cli/claude/sonnet"), Projects: config.AgentProjectsConfig{
			{Target: "o/own", Model: config.ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5", Weight: 2}}, ModelBalance: "random", Fallbacks: []string{"gemini/pro"}},
		}}},
	})
	m.mu.Lock()
	s, err := m.settingsLocked()
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.TargetAgents["o/own"]; !reflect.DeepEqual(got, []string{"claude/opus", "codex/gpt-5", "gemini/pro"}) {
		t.Fatalf("specs = %v", got)
	}
	pool := s.TargetPools["o/own"]
	if !pool.Balanced() || pool.Balance != config.ModelBalanceRandom || pool.Model[1].Weight != 2 {
		t.Fatalf("pool = %+v", pool)
	}
	model := m.ProjectModels()["o/own"]
	if !reflect.DeepEqual(model.Primaries, []string{"claude/opus", "codex/gpt-5"}) || model.Balance != "random" || !reflect.DeepEqual(model.Fallbacks, []string{"gemini/pro"}) {
		t.Fatalf("project model = %+v", model)
	}
	if got := model.String(); got != "claude/opus, codex/gpt-5 (random, from project)" {
		t.Fatalf("label = %q", got)
	}
	if !model.runsOn("codex", "gpt-5") {
		t.Fatal("a job on the second primary runs on the project's models")
	}
}

// A new Code Loop job asks the balancer for its model, and the job card,
// job log and saved work state say which it got and why; a resume reads the
// saved agent back instead of asking again.
func TestEngineRecordsAndKeepsBalancedAssignment(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	runner := &assigningRunner{fakeSessionRunner: fakeSessionRunner{agent: "codex", sessions: make(chan AgentSession, 2), reported: AgentSession{ID: "session-7"}}}
	logs := &syncBuffer{}
	reporter := &snapshotReporter{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "Balance me"}}}}, Runner: runner, Out: logs, UI: reporter,
	}
	stop := startEngine(t, w)
	var session AgentSession
	select {
	case session = <-runner.sessions:
	case <-time.After(5 * time.Second):
		_ = stop()
		t.Fatalf("the job was never dispatched:\n%s", logs.String())
	}
	if session.Agent != "codex/gpt-5" || session.Resume {
		_ = stop()
		t.Fatalf("first dispatch = %+v", session)
	}
	time.Sleep(50 * time.Millisecond)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	var card string
	reporter.mu.Lock()
	for _, snapshot := range reporter.snapshots {
		for _, job := range snapshot.Jobs {
			if job.Number == 7 && job.Assignment != "" {
				card = job.Assignment
			}
		}
	}
	reporter.mu.Unlock()
	const want = "assigned codex/gpt-5 (round_robin 2/2)"
	if card != want || !strings.Contains(logs.String(), want) {
		t.Fatalf("job card = %q, log:\n%s", card, logs.String())
	}
	state, err := loadWorkState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := state[7]; got.Agent != "codex/gpt-5" || got.Assignment != want {
		t.Fatalf("saved work = %+v", got)
	}
}

// assigningRunner assigns every new job codex/gpt-5 as the second of two
// balanced primaries, and counts the assignments.
type assigningRunner struct {
	fakeSessionRunner
	assigned int
}

func (r *assigningRunner) AssignAgent(string, string) (string, string) {
	r.assigned++
	return "codex/gpt-5", "round_robin 2/2"
}

func (r *assigningRunner) RunSession(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession)) error {
	return r.fakeSessionRunner.RunSession(ctx, issue, session, update)
}

func (r *assigningRunner) RunSessionWithOutput(ctx context.Context, issue Issue, session AgentSession, update func(AgentSession), _ io.Writer) error {
	return r.RunSession(ctx, issue, session, update)
}
