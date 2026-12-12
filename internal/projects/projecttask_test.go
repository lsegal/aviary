package projects

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/scheduler"
	"github.com/lsegal/aviary/internal/store"
)

// scheduledRunner records the issue each run receives, writes a line of
// output, and either returns at once or blocks until its context ends.
type scheduledRunner struct {
	started chan Issue
	block   bool
}

func (r *scheduledRunner) AgentName() string                { return "codex" }
func (r *scheduledRunner) Run(context.Context, Issue) error { return nil }
func (r *scheduledRunner) RunWithOutput(ctx context.Context, issue Issue, output io.Writer) error {
	r.started <- issue
	_, _ = io.WriteString(output, "looked at the repository\nOpened issue #12 for the stale lockfile\n")
	if r.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

// startScheduledEngine runs an engine with no issues to dispatch.
func startScheduledEngine(t *testing.T, runner *scheduledRunner) (*Engine, context.Context) {
	t.Helper()
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1,
		Issues: &fakeSource{batches: [][]Issue{{}}},
		Runner: runner, UI: &snapshotReporter{},
	}
	stop := startEngine(t, w)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	})
	return w, t.Context()
}

func TestEngineRunsProjectTaskAsBoardJob(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1)}
	w, ctx := startScheduledEngine(t, runner)
	fire := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	var recorded []string

	summary, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: "bot/triage", JobID: "job_triage", Name: "triage", Project: "o/r", Prompt: "Triage new issues", Fire: fire, RecordLog: func(log string) { recorded = append(recorded, log) }}, "o/r", AgentSession{})
	if err != nil {
		t.Fatal(err)
	}
	if summary != "Opened issue #12 for the stale lockfile" {
		t.Fatalf("summary = %q", summary)
	}
	issue := <-runner.started
	if issue.Prompt != "Triage new issues" || issue.ScheduleID != "bot/triage" || issue.Repository != "o/r" {
		t.Fatalf("runner got %+v", issue)
	}
	job, ok := scheduledJob(w, int(fire.Unix()))
	if !ok {
		t.Fatal("the project task has no board job numbered by its fire time")
	}
	if job.Kind != core.JobKindSchedule || job.ScheduleID != "bot/triage" || job.RunID != "job_triage" || job.Title != "triage" || job.Status != "complete" {
		t.Fatalf("job = %+v", job)
	}
	if job.Summary != "Opened issue #12 for the stale lockfile" || job.Finished.IsZero() || job.Fallback {
		t.Fatalf("finished job summary = %q, finished %v, fallback %v", job.Summary, job.Finished, job.Fallback)
	}
	if job.IssueURL() != "" {
		t.Fatalf("a scheduled job links an issue: %s", job.IssueURL())
	}
	// The finished run's whole log goes back to the scheduler job (#1694).
	if len(recorded) != 1 || recorded[0] != job.Log {
		t.Fatalf("recorded logs = %q, board log %q", recorded, job.Log)
	}
}

func TestEngineProjectTasksGetDistinctJobs(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 2)}
	w, ctx := startScheduledEngine(t, runner)
	fire := time.Now()
	for _, id := range []string{"bot/a", "bot/b"} {
		if _, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: id, Project: "o/r", Prompt: id, Fire: fire}, "o/r", AgentSession{}); err != nil {
			t.Fatal(err)
		}
	}
	first, okFirst := scheduledJob(w, int(fire.Unix()))
	second, okSecond := scheduledJob(w, int(fire.Unix())+1)
	if !okFirst || !okSecond || first.ScheduleID == second.ScheduleID {
		t.Fatalf("two runs fired in the same second did not get distinct jobs: %+v %+v", first, second)
	}
}

func TestEngineStopsProjectTaskAndRefusesPauseAndRetry(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1), block: true}
	w, ctx := startScheduledEngine(t, runner)
	fire := time.Now()
	errs := make(chan error, 1)
	go func() {
		_, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: "bot/watch", Project: "o/r", Prompt: "watch", Fire: fire}, "o/r", AgentSession{})
		errs <- err
	}()
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the project task did not start")
	}
	number := int(fire.Unix())
	if err := w.handleJobAction(ctx, jobAction{Action: "pause", Target: "o/r", Number: number}); err == nil || !strings.Contains(err.Error(), "cannot be paused") {
		t.Fatalf("pause = %v, want it refused", err)
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "retry", Target: "o/r", Number: number}); !errors.Is(err, errScheduledRetry) {
		t.Fatalf("retry = %v, want it left to core's scheduler", err)
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "stop", Target: "o/r", Number: number}); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := <-errs; !errors.Is(err, context.Canceled) {
		t.Fatalf("run error = %v, want it canceled", err)
	}
	if job, _ := scheduledJob(w, number); job.Status != "failed" || job.Dismissed {
		t.Fatalf("stopped job status = %q, dismissed %v", job.Status, job.Dismissed)
	}
	if err := w.handleJobAction(ctx, jobAction{Action: "dismiss", Target: "o/r", Number: number}); err != nil {
		t.Fatalf("dismiss: %v", err)
	}
	if job, _ := scheduledJob(w, number); !job.Dismissed {
		t.Fatal("dismiss left the failed run on the board's Failed state")
	}
}

func TestEngineProjectTaskStopsWithItsCaller(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1), block: true}
	w, ctx := startScheduledEngine(t, runner)
	callerCtx, cancel := context.WithCancel(ctx)
	errs := make(chan error, 1)
	go func() {
		_, err := w.runProjectTask(callerCtx, scheduler.ProjectRun{TaskID: "bot/x", Project: "o/r", Prompt: "x"}, "o/r", AgentSession{})
		errs <- err
	}()
	<-runner.started
	cancel()
	select {
	case err := <-errs:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("run error = %v, want it canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelling the caller did not stop the run")
	}
}

// #1028: an engine stopping under a project task run, as a settings change
// restarts it, reports the run interrupted so core's scheduler requeues it,
// not stopped.
func TestEngineStoppingInterruptsProjectTask(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1), block: true}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1,
		Issues: &fakeSource{batches: [][]Issue{{}}},
		Runner: runner, UI: &snapshotReporter{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	errs := make(chan error, 1)
	go func() {
		_, err := w.runProjectTask(context.Background(), scheduler.ProjectRun{TaskID: "bot/watch", Project: "o/r", Prompt: "watch"}, "o/r", AgentSession{})
		errs <- err
	}()
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the project task did not start")
	}
	cancel()
	select {
	case err := <-errs:
		if !errors.Is(err, scheduler.ErrProjectRunInterrupted) || errors.Is(err, context.Canceled) {
			t.Fatalf("run error = %v, want it interrupted, not canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stopping the engine did not end the run")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestProjectTaskOutcome(t *testing.T) {
	if got := projectTaskOutcome(nil, nil, "a\n\nlast line\n"); got.err != nil || got.summary != "last line" || projectTaskStatus(got) != "complete" {
		t.Fatalf("complete = %+v", got)
	}
	if got := projectTaskOutcome(errors.New("exit status 1\nmore"), nil, ""); got.err == nil || got.summary != "exit status 1" || projectTaskStatus(got) != "failed" {
		t.Fatalf("failed = %+v", got)
	}
	if got := projectTaskOutcome(context.Canceled, errWorkStoppedFromWebUI, ""); !errors.Is(got.err, context.Canceled) || projectTaskStatus(got) != "stopped" {
		t.Fatalf("stopped = %+v", got)
	}
	if got := (projectTaskResult{err: scheduler.ErrProjectRunInterrupted}); projectTaskStatus(got) != "interrupted" {
		t.Fatalf("interrupted status = %q", projectTaskStatus(got))
	}
	if got := projectTaskOutcome(&scheduledWakeup{Delay: time.Minute}, nil, "done"); got.err != nil {
		t.Fatalf("a pending wakeup = %+v, want complete", got)
	}
}

func TestManagerRunProjectTaskNeedsAWatchedProject(t *testing.T) {
	m := newTestManager(t)
	if _, err := m.RunProjectTask(context.Background(), scheduler.ProjectRun{TaskID: "bot/x", Project: "o/unwatched", Prompt: "x"}); err == nil || !strings.Contains(err.Error(), "not watched") {
		t.Fatalf("err = %v, want the unwatched project refused", err)
	}
}

// #1028: a run requeued by an engine restart waits for the restart to finish
// before it looks for the engine.
func TestManagerRunProjectTaskWaitsForARestart(t *testing.T) {
	m := newTestManager(t)
	m.refreshMu.Lock()
	errs := make(chan error, 1)
	go func() {
		_, err := m.RunProjectTask(context.Background(), scheduler.ProjectRun{TaskID: "bot/x", Project: "o/unwatched", Prompt: "x"})
		errs <- err
	}()
	select {
	case err := <-errs:
		m.refreshMu.Unlock()
		t.Fatalf("the run went ahead during a restart: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	m.refreshMu.Unlock()
	select {
	case err := <-errs:
		if err == nil || !strings.Contains(err.Error(), "not watched") {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the run never went ahead after the restart")
	}
}

// #507: a project task's model override runs on the project's agent with that
// model: a cli/ model as its spec, any other as the agent's in-process turn.
func TestEngineRunsProjectTaskWithModelOverride(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1)}
	w, ctx := startScheduledEngine(t, runner)
	fire := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	if _, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: "bot/triage", Name: "triage", Project: "o/r", Prompt: "Triage", Fire: fire}, "o/r", AgentSession{Agent: "claude/opus"}); err != nil {
		t.Fatal(err)
	}
	<-runner.started
	job, ok := scheduledJob(w, int(fire.Unix()))
	if !ok || job.Agent != "claude" || job.Model != "opus" {
		t.Fatalf("job = %+v, want it run on claude/opus rather than the runner's codex", job)
	}
}

func TestManagerProjectAgentResolvesTheOwningAgent(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(&config.Config{Agents: []config.AgentConfig{
		{Name: "opus", Model: config.Models("cli/claude/opus"), Projects: config.AgentProjectsConfig{{Target: "o/a"}}},
		{Name: "shared", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "o/b"}}},
	}})
	m.mu.Lock()
	defer m.mu.Unlock()
	if got := m.projectAgentLocked("o/a"); got != "opus" {
		t.Fatalf("o/a agent = %q, want its owner", got)
	}
	if got := m.projectAgentLocked("o/b"); got != "shared" {
		t.Fatalf("o/b agent = %q, want its owner", got)
	}
	if got := m.projectAgentLocked("o/c"); got != "" {
		t.Fatalf("unowned o/c agent = %q, want none", got)
	}
}

func TestManagerRunProjectTaskRefusesAProviderModelWithoutAnAgent(t *testing.T) {
	m := newTestManager(t)
	if err := m.AddWatch(Watch{Targets: []string{"o/r"}}); err != nil {
		t.Fatal(err)
	}
	_, err := m.RunProjectTask(context.Background(), scheduler.ProjectRun{TaskID: "bot/x", Project: "o/r", Prompt: "x", Model: config.Models("anthropic/claude-opus-4-5")})
	if err == nil || !strings.Contains(err.Error(), "owned by no agent") {
		t.Fatalf("err = %v, want the unowned project refused", err)
	}
}

func TestManagerScheduledRetry(t *testing.T) {
	m := newTestManager(t)
	if _, err := m.ScheduledRetry("o/r", 1); !errors.Is(err, ErrNotWatching) {
		t.Fatalf("without an engine = %v, want ErrNotWatching", err)
	}
	m.running = &engineRun{engine: &Engine{}}
	m.snapshot.Store(&core.Snapshot{Jobs: []core.JobSnapshot{
		{Number: 1, Target: "o/r", Kind: core.JobKindSchedule, ScheduleID: "bot/digest", Status: "complete"},
		{Number: 2, Target: "o/r", Kind: core.JobKindSchedule, ScheduleID: "bot/digest", Status: "active"},
		{Number: 3, Target: "o/r", Kind: core.JobKindIssue, Status: "failed"},
	}})
	if id, err := m.ScheduledRetry("o/r", 1); err != nil || id != "bot/digest" {
		t.Fatalf("finished scheduled job = %q, %v; want its task", id, err)
	}
	if _, err := m.ScheduledRetry("o/r", 2); err == nil {
		t.Fatal("retry of a running scheduled job was accepted")
	}
	if id, err := m.ScheduledRetry("o/r", 3); err != nil || id != "" {
		t.Fatalf("issue job = %q, %v; want it left to JobAction", id, err)
	}
}

func TestJobActionsForScheduledJobs(t *testing.T) {
	running := core.JobActionsFor(JobSnapshot{Kind: core.JobKindSchedule, Status: "active"})
	if running.Pause || running.Retry || !running.Stop {
		t.Fatalf("running scheduled job actions = %+v", running)
	}
	finished := core.JobActionsFor(JobSnapshot{Kind: core.JobKindSchedule, Status: "failed"})
	if finished.Pause || !finished.Retry || finished.Stop {
		t.Fatalf("finished scheduled job actions = %+v", finished)
	}
	if issue := core.JobActionsFor(JobSnapshot{Kind: core.JobKindIssue, Status: "active"}); !issue.Pause {
		t.Fatal("issue jobs lost Pause")
	}
}

// stubProjectClone makes cloneProjectRepository record the repository instead
// of running gh, and points the engine's clones at a temp directory.
func stubProjectClone(t *testing.T, w *Engine) (root string, cloned *[]string) {
	t.Helper()
	root = t.TempDir()
	w.clones.mu.Lock()
	w.clones.tempDirs = []string{root}
	w.clones.mu.Unlock()
	var repositories []string
	prev := cloneProjectRepository
	cloneProjectRepository = func(_ context.Context, repository, dir string) error {
		repositories = append(repositories, repository)
		return os.WriteFile(filepath.Join(dir, "README.md"), []byte("cloned"), 0o600)
	}
	t.Cleanup(func() { cloneProjectRepository = prev })
	return root, &repositories
}

func TestEngineRunsPrecompiledProjectTaskWithoutTheAgent(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1)}
	w, ctx := startScheduledEngine(t, runner)
	root, cloned := stubProjectClone(t, w)
	fire := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	var checkout string
	run := scheduler.ProjectRun{TaskID: "bot/stale", Name: "stale", Project: "o/r", Prompt: "Label stale issues", Fire: fire,
		RunCompiled: func(ctx context.Context, clone func(context.Context) (string, error), logf func(string, ...any)) (string, error) {
			dir, err := clone(ctx)
			if err != nil {
				return "", err
			}
			checkout = dir
			if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
				t.Errorf("the script does not run in the clone: %v", err)
			}
			logf("labeled #3")
			return "Labeled 1 stale issue", nil
		}}

	summary, err := w.runProjectTask(ctx, run, "o/r", AgentSession{})
	if err != nil {
		t.Fatal(err)
	}
	if summary != "Labeled 1 stale issue" {
		t.Fatalf("summary = %q", summary)
	}
	select {
	case issue := <-runner.started:
		t.Fatalf("the agent ran a precompiled task: %+v", issue)
	default:
	}
	if len(*cloned) != 1 || (*cloned)[0] != "o/r" {
		t.Fatalf("cloned %v", *cloned)
	}
	if filepath.Dir(checkout) != root {
		t.Fatalf("clone %s is not under the clone root %s", checkout, root)
	}
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Fatalf("the clone was left behind: %v", err)
	}
	job, ok := scheduledJob(w, int(fire.Unix()))
	if !ok || job.Status != "complete" || !strings.Contains(job.Log, "labeled #3") {
		t.Fatalf("job = %+v", job)
	}
}

func TestEnginePrecompiledProjectTaskFallsBackToTheAgent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		failure bool
	}{
		{name: "script failure", err: errors.New("lua: exec gh: exit status 1"), failure: true},
		{name: "not deterministic", err: scheduler.ErrProjectTaskNotCompiled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &scheduledRunner{started: make(chan Issue, 1)}
			w, ctx := startScheduledEngine(t, runner)
			stubProjectClone(t, w)
			fire := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
			run := scheduler.ProjectRun{TaskID: "bot/ci", Name: "ci", Project: "o/r", Prompt: "Rerun flaky CI", Fire: fire,
				RunCompiled: func(ctx context.Context, clone func(context.Context) (string, error), _ func(string, ...any)) (string, error) {
					if tc.failure {
						if _, err := clone(ctx); err != nil {
							return "", err
						}
					}
					return "", tc.err
				}}

			summary, err := w.runProjectTask(ctx, run, "o/r", AgentSession{})
			if err != nil {
				t.Fatal(err)
			}
			if summary != "Opened issue #12 for the stale lockfile" {
				t.Fatalf("summary = %q, want the agent's", summary)
			}
			if issue := <-runner.started; issue.Prompt != "Rerun flaky CI" {
				t.Fatalf("agent got %+v", issue)
			}
			job, _ := scheduledJob(w, int(fire.Unix()))
			if got := strings.Contains(job.Log, "precompiled script failed"); got != tc.failure {
				t.Fatalf("log records the failure = %v, want %v:\n%s", got, tc.failure, job.Log)
			}
			if job.Fallback != tc.failure {
				t.Fatalf("job fallback = %v, want %v", job.Fallback, tc.failure)
			}
		})
	}
}

// TestManagerWatchedProjects checks the projects the Code Loop agent's task
// tools may act on: every configured project with its owning agent, every
// runtime watch with its watch's agent (or "" when no agent owns it), and no
// blank or unwatched targets.
func TestManagerWatchedProjects(t *testing.T) {
	m := newTestManager(t)
	if got := m.WatchedProjects(); len(got) != 0 {
		t.Fatalf("with nothing watched = %v, want none", got)
	}
	m.Reconcile(&config.Config{Agents: []config.AgentConfig{
		{Name: "opus", Model: config.Models("cli/claude/opus"), Projects: config.AgentProjectsConfig{{Target: "o/a"}, {Target: "o/manual", Mode: "manual"}, {Target: "  "}}},
		{Name: "shared", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "o/b"}}},
	}})
	m.mu.Lock()
	m.watches = append(m.watches,
		Watch{Targets: []string{"o/runtime", " "}},
		Watch{Targets: []string{"o/b"}, Agent: " opus "},
	)
	m.mu.Unlock()

	want := map[string]string{"o/a": "opus", "o/manual": "opus", "o/b": "opus", "o/runtime": ""}
	if got := m.WatchedProjects(); !reflect.DeepEqual(got, want) {
		t.Fatalf("WatchedProjects = %v, want %v", got, want)
	}
	if _, ok := m.WatchedProjects()["o/unwatched"]; ok {
		t.Fatal("an unwatched project was listed")
	}
}

// TestManagerLogTaskChange checks a prompt chat's task change lands in the
// Code Loop log, naming the project, task, and change.
func TestManagerLogTaskChange(t *testing.T) {
	m := newTestManager(t)
	recorder := recordLogs(t, m)
	for _, change := range []string{"added", "removed", "changed"} {
		m.LogTaskChange("o/r", "bot/digest", change)
	}
	lines, _ := recorder.since(logComponent, 0, 0)
	want := []string{
		"o/r: scheduled task bot/digest added from the prompt chat",
		"o/r: scheduled task bot/digest removed from the prompt chat",
		"o/r: scheduled task bot/digest changed from the prompt chat",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("logged %v, want %v", lines, want)
	}
}

func TestManagerRunProjectTaskFailsOnBadSettings(t *testing.T) {
	m := newTestManager(t)
	m.mu.Lock()
	m.agents = nil
	m.watches = append(m.watches, Watch{Targets: []string{"o/r"}, Agent: "ghost"})
	m.mu.Unlock()
	_, err := m.RunProjectTask(context.Background(), scheduler.ProjectRun{TaskID: "bot/x", Project: "o/r", Prompt: "x"})
	if err == nil || !strings.Contains(err.Error(), `agent "ghost"`) {
		t.Fatalf("err = %v, want the unconfigured agent reported", err)
	}
}

func TestManagerRunProjectTaskWithoutAnEngine(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(&config.Config{
		Models: config.ModelsConfig{Defaults: &config.ModelDefaults{Model: config.Models("cli/codex")}},
		Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "o/r"}}}},
	})
	for _, run := range []scheduler.ProjectRun{
		{TaskID: "bot/x", Project: " o/r ", Prompt: "x"},
		{TaskID: "bot/x", Project: "o/r", Prompt: "x", Model: config.Models("cli/claude/opus")},
	} {
		if _, err := m.RunProjectTask(context.Background(), run); !errors.Is(err, ErrEngineNotRunning) {
			t.Fatalf("run %+v err = %v, want ErrEngineNotRunning", run, err)
		}
	}
}

func TestEngineRunProjectTaskRefusals(t *testing.T) {
	t.Run("not ready", func(t *testing.T) {
		w := &Engine{notReadyWait: 10 * time.Millisecond}
		if _, err := w.runProjectTask(context.Background(), scheduler.ProjectRun{Prompt: "x"}, "o/r", AgentSession{}); !errors.Is(err, core.ErrNotReady) {
			t.Fatalf("err = %v, want ErrNotReady", err)
		}
	})
	t.Run("no prompt", func(t *testing.T) {
		w := &Engine{}
		close(w.readyChan())
		if _, err := w.runProjectTask(context.Background(), scheduler.ProjectRun{Prompt: "  "}, "o/r", AgentSession{}); err == nil || !strings.Contains(err.Error(), "needs a prompt") {
			t.Fatalf("err = %v, want the empty prompt refused", err)
		}
	})
	t.Run("caller gives up before the run starts", func(t *testing.T) {
		// A ready engine whose loop never takes the request.
		w := &Engine{}
		close(w.readyChan())
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		if _, err := w.runProjectTask(ctx, scheduler.ProjectRun{Prompt: "x"}, "o/r", AgentSession{}); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want the caller's deadline", err)
		}
	})
}

// A run without a fire time is stamped with the time it starts.
func TestEngineProjectTaskDefaultsItsFireTime(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1)}
	w, ctx := startScheduledEngine(t, runner)
	before := time.Now()
	if _, err := w.runProjectTask(ctx, scheduler.ProjectRun{TaskID: "bot/now", Name: "now", Project: "o/r", Prompt: "Now"}, "o/r", AgentSession{}); err != nil {
		t.Fatal(err)
	}
	<-runner.started
	snapshot := w.published.Load()
	if snapshot == nil {
		t.Fatal("no snapshot published")
	}
	found := false
	for _, job := range snapshot.Jobs {
		if job.Kind == core.JobKindSchedule && int64(job.Number) >= before.Unix()-1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("jobs = %+v, want a scheduled job numbered by the current time", snapshot.Jobs)
	}
}

func TestLastLine(t *testing.T) {
	if got := lastLine(" \n\n "); got != "" {
		t.Fatalf("blank log = %q, want empty", got)
	}
	if got := lastLine("first\n  second  \n\n"); got != "second" {
		t.Fatalf("lastLine = %q", got)
	}
}

// A precompiled task whose clone fails falls back to the agent, clones the
// run's own project when no repository is given, and leaves no checkout.
func TestEnginePrecompiledProjectTaskCloneFailureFallsBack(t *testing.T) {
	runner := &scheduledRunner{started: make(chan Issue, 1)}
	w, ctx := startScheduledEngine(t, runner)
	root, _ := stubProjectClone(t, w)
	var cloned []string
	cloneProjectRepository = func(_ context.Context, repository, _ string) error {
		cloned = append(cloned, repository)
		return errors.New("gh repo clone: exit status 1: not found")
	}
	fire := time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)
	run := scheduler.ProjectRun{TaskID: "bot/clone", Name: "clone", Project: "o/r", Prompt: "Clone it", Fire: fire,
		RunCompiled: func(ctx context.Context, clone func(context.Context) (string, error), _ func(string, ...any)) (string, error) {
			_, err := clone(ctx)
			return "", err
		}}

	summary, err := w.runProjectTask(ctx, run, "", AgentSession{})
	if err != nil {
		t.Fatal(err)
	}
	if issue := <-runner.started; issue.Prompt != "Clone it" {
		t.Fatalf("agent got %+v", issue)
	}
	if summary != "Opened issue #12 for the stale lockfile" {
		t.Fatalf("summary = %q, want the agent's", summary)
	}
	if len(cloned) != 1 || cloned[0] != "o/r" {
		t.Fatalf("cloned %v, want the run's project", cloned)
	}
	job, _ := scheduledJob(w, int(fire.Unix()))
	if !strings.Contains(job.Log, "not found") || !job.Fallback {
		t.Fatalf("job = %+v, want the clone failure logged as a fallback", job)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("clone root holds %v (%v), want the failed checkout removed", entries, err)
	}
}

// A scheduled run's output is found by the scheduler job it ran as, from the
// live board and, after a restart, from the job store, which keeps the tail
// of a long log and says it was cut (issue #1646).
func TestManagerScheduledRunLog(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("Running: gh issue view 1656\n", 2*jobStoreLogBytes/28) + "Filed #1656, #1657 and #1658.\n"
	run := func(number int, started time.Time, log string) JobSnapshot {
		return JobSnapshot{Target: "o/a", Number: number, Kind: core.JobKindSchedule, ScheduleID: "bot/qa", RunID: "job_qa", Status: "complete", Started: started, Log: log}
	}
	started := time.Now().Add(-25 * time.Minute)
	m := cacheTestManager(t, dir, "o/a")
	m.Snapshot(core.Snapshot{Targets: []string{"o/a"}, LastPoll: time.Now(), Jobs: []JobSnapshot{
		run(1, started, "interrupted run\n"),
		run(2, started.Add(time.Minute), long),
		{Target: "o/a", Number: 3, Kind: core.JobKindSchedule, ScheduleID: "bot/qa", RunID: "job_other", Status: "complete", Started: started, Log: "another run\n"},
	}})
	log, truncated, found := m.ScheduledRunLog("job_qa")
	if !found || truncated || log != long {
		t.Fatalf("live run log: found %v, truncated %v, %d bytes", found, truncated, len(log))
	}
	if _, _, found := m.ScheduledRunLog("job_missing"); found {
		t.Fatal("found a run for a job no run records")
	}
	m.Shutdown()

	restarted := cacheTestManager(t, dir, "o/a")
	log, truncated, found = restarted.ScheduledRunLog("job_qa")
	if !found || !truncated || len(log) > jobStoreLogBytes || !strings.HasSuffix(log, "Filed #1656, #1657 and #1658.\n") || !strings.HasPrefix(log, "Running:") {
		t.Fatalf("stored run log after a restart: found %v, truncated %v, %d bytes, starts %q", found, truncated, len(log), log[:min(len(log), 40)])
	}
}

// A run from before board jobs recorded their scheduler job is found by its
// schedule and start time, and a schedule's finished_ttl is its project's
// (issue #1694).
func TestManagerUnlinkedScheduledRunLog(t *testing.T) {
	m := cacheTestManager(t, t.TempDir(), "o/a")
	started := time.Now().Add(-9 * time.Hour)
	m.Snapshot(core.Snapshot{Targets: []string{"o/a"}, LastPoll: time.Now(), Jobs: []JobSnapshot{
		{Target: "o/a", Number: 1, Kind: core.JobKindSchedule, ScheduleID: "bot/codec", Status: "complete", Started: started, Log: "old run\n"},
		{Target: "o/a", Number: 2, Kind: core.JobKindSchedule, ScheduleID: "bot/codec", RunID: "job_linked", Status: "complete", Started: started.Add(time.Minute), Log: "linked run\n"},
		{Target: "o/a", Number: 3, Kind: core.JobKindSchedule, ScheduleID: "bot/other", Status: "complete", Started: started, Log: "other schedule\n"},
	}})
	log, truncated, found := m.UnlinkedScheduledRunLog("bot/codec", started.Add(-3*time.Minute), started.Add(9*time.Minute))
	if !found || truncated || log != "old run\n" {
		t.Fatalf("unlinked run log: found %v, truncated %v, %q", found, truncated, log)
	}
	if _, _, found := m.UnlinkedScheduledRunLog("bot/codec", started.Add(time.Hour), started.Add(2*time.Hour)); found {
		t.Fatal("found a run that started outside the job's window")
	}
	if ttl, text := m.ScheduleFinishedTTL("bot/codec"); ttl != config.DefaultProjectsFinishedTTL || text != "2w" {
		t.Fatalf("schedule finished_ttl = %v (%q)", ttl, text)
	}
}

// quotaScheduledRunner is a scheduledRunner that reports the providers in
// exhausted as out of quota, as CommandRunner does from its readings.
type quotaScheduledRunner struct {
	scheduledRunner
	exhausted map[string]bool
}

func (r *quotaScheduledRunner) quotaExhausted(spec string) bool {
	return r.exhausted[agentProvider(spec)]
}

// #2718: a run with several models, on a running engine, skips a model whose
// provider is out of quota and runs on the other.
func TestManagerRunProjectTaskSkipsAModelOutOfQuota(t *testing.T) {
	for _, tc := range []struct {
		exhausted         string
		wantAgent, wantID string
	}{
		{exhausted: "codex", wantAgent: "claude", wantID: "opus"},
		{exhausted: "claude", wantAgent: "codex", wantID: "gpt-5"},
	} {
		t.Run(tc.exhausted+" exhausted", func(t *testing.T) {
			// The run's balancer keeps its cursors in the state file.
			store.SetDataDir(t.TempDir())
			t.Cleanup(func() { store.SetDataDir("") })
			runner := &quotaScheduledRunner{scheduledRunner: scheduledRunner{started: make(chan Issue, 1)}, exhausted: map[string]bool{tc.exhausted: true}}
			w := &Engine{
				Repo: "o/r", Interval: time.Hour, Concurrency: 1,
				Issues: &fakeSource{batches: [][]Issue{{}}},
				Runner: runner, UI: &snapshotReporter{},
			}
			stop := startEngine(t, w)
			t.Cleanup(func() {
				if err := stop(); err != nil {
					t.Error(err)
				}
			})
			m := newTestManager(t)
			if err := m.AddWatch(Watch{Targets: []string{"o/r"}}); err != nil {
				t.Fatal(err)
			}
			m.mu.Lock()
			m.running = &engineRun{engine: w}
			m.mu.Unlock()
			t.Cleanup(func() {
				m.mu.Lock()
				m.running = nil
				m.mu.Unlock()
			})
			fire := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
			run := scheduler.ProjectRun{TaskID: "bot/quota-" + tc.exhausted, Name: "quota", Project: "o/r", Prompt: "Check", Fire: fire, Model: config.Models("cli/codex/gpt-5", "cli/claude/opus")}
			if _, err := m.RunProjectTask(t.Context(), run); err != nil {
				t.Fatal(err)
			}
			<-runner.started
			job, ok := scheduledJob(w, int(fire.Unix()))
			if !ok || job.Agent != tc.wantAgent {
				t.Fatalf("job = %+v, want it run on %s with %s out of quota", job, tc.wantAgent, tc.exhausted)
			}
			if job.Model != tc.wantID {
				t.Fatalf("job model = %q, want %q", job.Model, tc.wantID)
			}
		})
	}
}

// Lookups with nothing to look up, or on no manager, find nothing.
func TestManagerScheduledLookupsWithoutInput(t *testing.T) {
	m := newTestManager(t)
	if log, truncated, found := m.ScheduledRunLog("  "); found || truncated || log != "" {
		t.Fatalf("blank job ID: %q %v %v", log, truncated, found)
	}
	now := time.Now()
	for name, lookup := range map[string]func() bool{
		"blank task":       func() bool { _, _, found := m.UnlinkedScheduledRunLog(" ", now.Add(-time.Hour), now); return found },
		"no window start":  func() bool { _, _, found := m.UnlinkedScheduledRunLog("bot/x", time.Time{}, now); return found },
		"window backwards": func() bool { _, _, found := m.UnlinkedScheduledRunLog("bot/x", now, now.Add(-time.Hour)); return found },
	} {
		if lookup() {
			t.Fatalf("%s: found a run", name)
		}
	}
	var none *Manager
	if _, _, found := none.ScheduledRunLog("job_x"); found {
		t.Fatal("a nil manager found a run")
	}
	if ttl, text := none.ScheduleFinishedTTL("bot/x"); ttl != 0 || text != formatFinishedTTL(0) {
		t.Fatalf("nil manager finished_ttl = %v (%q)", ttl, text)
	}
}
