package projects

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

func TestRecentMergeRecorderCountsPullRequestsMergedInTheLastDay(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	merges := newRecentMerges("", now)
	checker := recordRecentMerges(stateChecker{
		7: {IssueState: "closed", PullRequests: []PullRequestWorkState{
			{Number: 8, State: "closed", Merged: true, MergedAt: now.Add(-time.Hour)},
			{Number: 9, State: "closed"},
			{Number: 10, State: "open"},
		}},
		11: {IssueState: "closed", PullRequests: []PullRequestWorkState{
			{Repository: "me/r", Number: 8, State: "closed", Merged: true, MergedAt: now.Add(-23 * time.Hour)},
			{Number: 12, State: "closed", Merged: true, MergedAt: now.Add(-25 * time.Hour)},
		}},
	}, merges)
	for _, number := range []int{7, 11, 7} {
		if _, err := checker.OriginatingWorkState(context.Background(), "o/r", number); err != nil {
			t.Fatal(err)
		}
	}
	if got := merges.count(now); got != 2 {
		t.Fatalf("merges in the last day = %d, want 2 (o/r#8 and me/r#8)", got)
	}
	if got := merges.count(now.Add(2 * time.Hour)); got != 1 {
		t.Fatalf("merges two hours later = %d, want 1", got)
	}
}

func TestStatusReportsMergedInTheLastDay(t *testing.T) {
	m := newTestManager(t)
	m.snapshot.Store(&core.Snapshot{Completed: 5, Merged24h: 3})
	jobs, ok := m.Status(t.Context(), 0, nil)["jobs"].(map[string]int)
	if !ok {
		t.Fatalf("status jobs = %T", m.Status(t.Context(), 0, nil)["jobs"])
	}
	if jobs["merged_24h"] != 3 || jobs["completed"] != 5 {
		t.Fatalf("status jobs = %v, want merged_24h 3 and completed 5", jobs)
	}
}

func TestRecentMergesSurviveEngineRestart(t *testing.T) {
	now := time.Now()
	statePath := filepath.Join(t.TempDir(), "state.json")
	before := newRecentMerges(mergesPathFor(statePath), now)
	before.record("o/r", 1, OriginatingWorkState{IssueState: "closed", PullRequests: []PullRequestWorkState{
		{Number: 8, State: "closed", Merged: true, MergedAt: now.Add(-3 * time.Hour)},
		{Number: 9, State: "closed", Merged: true, MergedAt: now.Add(-25 * time.Hour)},
	}})

	saved, err := os.ReadFile(mergesPathFor(statePath))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "o/r#9") {
		t.Fatalf("saved merges kept a merge older than a day: %s", saved)
	}

	reporter := &snapshotReporter{}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
		Issues: &fakeSource{batches: [][]Issue{{}}}, Runner: &fakeRunner{}, UI: reporter,
	}
	stop := startEngine(t, w)
	time.Sleep(30 * time.Millisecond)
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	reporter.mu.Lock()
	defer reporter.mu.Unlock()
	if len(reporter.snapshots) == 0 {
		t.Fatal("engine published no snapshots")
	}
	if got := reporter.snapshots[len(reporter.snapshots)-1].Merged24h; got != 1 {
		t.Fatalf("Merged24h after restart = %d, want 1 (o/r#8 only)", got)
	}
}

func TestRecentMergesRestoreOnlyTheLastDay(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "state.merges.json")
	data := `{"o/r#8": "` + now.Add(-time.Hour).Format(time.RFC3339) + `", "o/r#9": "` + now.Add(-25*time.Hour).Format(time.RFC3339) + `"}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	merges := newRecentMerges(path, now)
	if _, ok := merges.at["o/r#9"]; ok {
		t.Fatal("restored a merge older than a day")
	}
	if got := merges.count(now); got != 1 {
		t.Fatalf("restored merges = %d, want 1", got)
	}
}

func TestNilRecentMergesRecordsNothingAndCountsZero(t *testing.T) {
	var merges *recentMerges
	merges.record("o/r", 1, OriginatingWorkState{IssueState: "closed", PullRequests: []PullRequestWorkState{
		{Number: 8, State: "closed", Merged: true, MergedAt: time.Now()},
	}})
	if got := merges.count(time.Now()); got != 0 {
		t.Fatalf("nil merges count = %d, want 0", got)
	}
}

func TestRecentMergesLogsFailedSave(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocker, "state.merges.json")
	logs := captureWarnings(t)
	now := time.Now()
	merges := newRecentMerges(path, now)
	merges.record("o/r", 1, OriginatingWorkState{IssueState: "closed", PullRequests: []PullRequestWorkState{
		{Number: 8, State: "closed", Merged: true, MergedAt: now.Add(-time.Hour)},
	}})
	if got := merges.count(now); got != 1 {
		t.Fatalf("merges after failed save = %d, want 1 kept in memory", got)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("merges file was written inside a regular file")
	}
	records := loggedRecords(t, logs)
	if len(records) != 1 || records[0]["msg"] != "projects: saving recent merges failed" || records[0]["path"] != path || records[0]["err"] == "" {
		t.Fatalf("logged records = %v, want one failed-save warning for %s", records, path)
	}
}
