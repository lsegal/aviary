package projects

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/store"
)

// boardJobKinds are the kinds a project's board lists as jobs, apart from
// its scheduled cards, as web/src/lib/projects.ts's BOARD_JOB_KINDS.
var boardJobKinds = []string{core.JobKindIssue, core.JobKindDiscussion, core.JobKindMerge, core.JobKindDiscuss}

func TestInferJobKind(t *testing.T) {
	for _, tc := range []struct {
		job  core.JobSnapshot
		want string
	}{
		{core.JobSnapshot{Kind: core.JobKindMerge}, core.JobKindMerge},
		{core.JobSnapshot{ScheduleID: "nightly"}, core.JobKindSchedule},
		{core.JobSnapshot{Number: 701}, core.JobKindIssue},
	} {
		if got := core.InferJobKind(tc.job); got != tc.want {
			t.Errorf("InferJobKind(%+v) = %q, want %q", tc.job, got, tc.want)
		}
	}
}

// A paused job with no kind, agent or model is listed under Paused by the
// board's kind filter, on a project's board and on a board of every
// project, and each state's list holds as many jobs as its count (#1722).
func TestBoardListsJobsWithAnEmptyKindUnderTheirCountedState(t *testing.T) {
	m := newTestManager(t)
	m.snapshot.Store(&core.Snapshot{Jobs: []core.JobSnapshot{
		{Number: 701, Target: "o/r", Title: "H.264 encoding", Status: "paused", WaitReason: core.StalledPauseReason},
		{Number: 704, Target: "o/r", Title: "AAC encoder", Status: "paused", WaitReason: core.StalledPauseReason},
		{Number: 9, Target: "x/y", Title: "Elsewhere", Status: "paused", WaitReason: core.StalledPauseReason},
		{Number: 2, Target: "o/r", Status: "active", Kind: core.JobKindIssue, CheckoutDirectory: "/tmp/r-2"},
		{Number: 3, Target: "o/r", Status: "complete", Kind: core.JobKindIssue},
		{Number: 4, Target: "o/r", Status: "failed"},
	}})
	for _, targets := range [][]string{{"o/r"}, {"o/r", "x/y"}} {
		states := m.Status(t.Context(), 0, targets)["states"].(map[string]int)
		for _, state := range core.BoardStates {
			list := m.ListJobs(targets, "", []string{state}, boardJobKinds, "", 0, 0)
			if list["total"] != states[state] || len(list["jobs"].([]map[string]any)) != states[state] {
				t.Errorf("targets %v state %s lists %v of %d counted: %v", targets, state, list["total"], states[state], list["jobs"])
			}
		}
		if want := len(targets) + 1; states[core.BoardPaused] != want {
			t.Errorf("targets %v count %d paused, want %d", targets, states[core.BoardPaused], want)
		}
	}
	for _, job := range m.ListJobs(nil, "", []string{core.BoardPaused}, boardJobKinds, "", 0, 0)["jobs"].([]map[string]any) {
		if job["kind"] != core.JobKindIssue || job["wait_reason"] != core.StalledPauseReason {
			t.Errorf("paused job = %v, want kind issue with its wait reason", job)
		}
		actions := job["actions"].(map[string]any)
		if actions["retry"] != true || actions["resume"] != true {
			t.Errorf("paused job actions = %v, want Retry and Resume", actions)
		}
	}
}

// A job store saved with jobs that have no kind backfills it on load (#1722).
func TestJobStoreBackfillsAnEmptyKind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	saved := jobStoreFile{Version: jobStoreVersion, Jobs: map[string]storedJob{
		"o/r#701": {Job: JobSnapshot{Target: "o/r", Number: 701, Status: "paused"}},
		"o/r#900": {Job: JobSnapshot{Target: "o/r", Number: 900, ScheduleID: "nightly", Status: "complete"}},
	}}
	if err := store.WriteJSON(path, saved); err != nil {
		t.Fatal(err)
	}
	s := newJobStore(path)
	if got := s.jobs["o/r#701"].Job.Kind; got != core.JobKindIssue {
		t.Errorf("issue job kind = %q, want issue", got)
	}
	if got := s.jobs["o/r#900"].Job.Kind; got != core.JobKindSchedule {
		t.Errorf("schedule run kind = %q, want schedule", got)
	}
}

// A live job recovered only from the engine's work state keeps the kind,
// agent and model its stored copy recorded (#1722).
func TestMergeStoredJobKeepsKindAgentAndModel(t *testing.T) {
	stored := storedJob{Job: JobSnapshot{Target: "o/r", Number: 701, Kind: core.JobKindIssue, Agent: "claude", Model: "opus", Effort: "high", Status: "active"}}
	merged := mergeStoredJob(stored, JobSnapshot{Target: "o/r", Number: 701, Status: "paused"}, time.Now())
	if merged.Job.Kind != core.JobKindIssue || merged.Job.Agent != "claude" || merged.Job.Model != "opus" || merged.Job.Effort != "high" {
		t.Fatalf("merged job = %+v, want the stored kind, agent and model", merged.Job)
	}
	fresh := mergeStoredJob(storedJob{}, JobSnapshot{Target: "o/r", Number: 702, Status: "paused"}, time.Now())
	if fresh.Job.Kind != core.JobKindIssue {
		t.Fatalf("new job kind = %q, want issue", fresh.Job.Kind)
	}
}

// Work the engine shows as paused from its work state alone keeps its kind
// and the agent and model its session ran with (#1722).
func TestEnginePausedJobKeepsKindAgentAndModel(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	saved := `{"o/r#7": {"status": "paused", "sessionId": "session-7", "agent": "claude/opus:high", "paused": {"kind": "manual", "reason": "` + core.StalledPauseReason + `"}}}`
	if err := os.WriteFile(statePath, []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}
	src := pausingSource([]Issue{{Number: 7, Repository: "o/r", Title: "Paused", State: "open"}})
	src.states[7] = OriginatingWorkState{IssueState: "open"}
	logs := &syncBuffer{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: src, Runner: &finishingSessionRunner{agent: "claude", sessions: make(chan AgentSession, 4)}, Out: logs, UI: &snapshotReporter{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	defer func() {
		cancel()
		<-done
	}()
	job := waitForJob(t, w, "o/r", 7, func(j JobSnapshot) bool { return j.Status == "paused" })
	if job.Kind != core.JobKindIssue || job.Agent != "claude" || job.Model != "opus" || job.Effort != "high" {
		t.Fatalf("paused job = %+v, want kind issue, agent claude, model opus, effort high", job)
	}
	if job.WaitReason != core.StalledPauseReason {
		t.Fatalf("paused job wait reason = %q", job.WaitReason)
	}
}
