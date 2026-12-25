package projects

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// unitJobStore is a job store saved in a temp dir whose clock is *now.
func unitJobStore(t *testing.T, now *time.Time) *jobStore {
	t.Helper()
	s := newJobStore(filepath.Join(t.TempDir(), "jobs.json"))
	s.now = func() time.Time { return *now }
	t.Cleanup(s.close)
	return s
}

func TestTailBytesKeepsShortTextAndTailsWithoutNewline(t *testing.T) {
	if got := tailBytes("short", 10); got != "short" {
		t.Fatalf("text within the limit changed: %q", got)
	}
	if got := tailBytes("abcdefgh", 5); got != "defgh" {
		t.Fatalf("a tail without a newline should keep the last bytes: %q", got)
	}
	if got := tailBytes("one\ntwo\nthree", 7); got != "three" {
		t.Fatalf("a tail should start at a line: %q", got)
	}
}

func TestJobStoreSweepDropsOldTombstones(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := unitJobStore(t, &now)
	s.cleared["o/a#1"] = clearedJob{ClearedAt: now.Add(-clearedJobRetention - time.Hour)}
	s.cleared["o/a#2"] = clearedJob{ClearedAt: now.Add(-time.Hour)}
	if removed := s.sweep(nil); len(removed) != 0 {
		t.Fatalf("sweep removed jobs with no ttl: %v", removed)
	}
	if _, ok := s.cleared["o/a#1"]; ok {
		t.Fatal("a tombstone past its retention was kept")
	}
	if _, ok := s.cleared["o/a#2"]; !ok {
		t.Fatal("a recent tombstone was dropped")
	}
	if !s.dirty || s.timer == nil {
		t.Fatal("dropping a tombstone did not schedule a write")
	}
}

func TestJobStoreClearSkipsUnfinishedAndTombstonesUnstored(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := unitJobStore(t, &now)
	var notified []string
	s.onRemove = func(keys []string) { notified = append(notified, keys...) }
	started := now.Add(-time.Hour)
	removed := s.clear([]JobSnapshot{
		{Target: "o/a", Number: 1, Status: "active"},
		{Target: "o/a", Number: 2, Status: "complete", Started: started},
	})
	if !slices.Equal(removed, []string{"o/a#2"}) || !slices.Equal(notified, removed) {
		t.Fatalf("clear removed %v, notified %v; want only the finished job", removed, notified)
	}
	if _, ok := s.cleared["o/a#1"]; ok {
		t.Fatal("an unfinished job was tombstoned")
	}
	tomb, ok := s.cleared["o/a#2"]
	if !ok || !tomb.Started.Equal(started) || !tomb.ClearedAt.Equal(now) {
		t.Fatalf("finished job never stored got tombstone %+v, %v", tomb, ok)
	}
	if removed := s.clear([]JobSnapshot{{Target: "o/a", Number: 3, Status: "queued"}}); removed != nil {
		t.Fatalf("clearing only unfinished jobs removed %v", removed)
	}
}

func TestJobStoreFlushSurvivesWriteFailure(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := newJobStore(filepath.Join(file, "jobs.json"))
	s.mu.Lock()
	s.jobs["o/a#1"] = storedJob{Job: JobSnapshot{Target: "o/a", Number: 1}}
	s.dirty = true
	s.mu.Unlock()
	s.flush()
	if s.dirty {
		t.Fatal("a failed write left the store dirty")
	}
	if _, err := os.Stat(filepath.Join(file, "jobs.json")); err == nil {
		t.Fatal("store written under a regular file")
	}
	s.close()
}

func TestJobStorePurgeTargetForgetsOnlyThatTarget(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := unitJobStore(t, &now)
	s.jobs["o/a#1"] = storedJob{Job: JobSnapshot{Target: "o/a", Number: 1}}
	s.jobs["o/b#2"] = storedJob{Job: JobSnapshot{Target: "o/b", Number: 2}}
	s.cleared["o/a#3"] = clearedJob{ClearedAt: now}
	s.cleared["o/ab#4"] = clearedJob{ClearedAt: now}
	before := s.revision.Load()
	s.purgeTarget("o/a")
	if _, ok := s.jobs["o/a#1"]; ok {
		t.Fatal("purged target's job kept")
	}
	if _, ok := s.jobs["o/b#2"]; !ok {
		t.Fatal("another target's job purged")
	}
	if _, ok := s.cleared["o/a#3"]; ok {
		t.Fatal("purged target's tombstone kept")
	}
	if _, ok := s.cleared["o/ab#4"]; !ok {
		t.Fatal("a target sharing the prefix lost its tombstone")
	}
	if s.revision.Load() == before || !s.dirty {
		t.Fatal("purge did not change the revision or schedule a write")
	}
}

func TestMergeStoredDropsUnfinishedStoredJobsOnLiveTarget(t *testing.T) {
	live := &core.Snapshot{
		Targets:     []string{"o/a"},
		IssueCounts: map[string]int{"o/a": 2},
		LastPoll:    time.Now(),
	}
	stored := storeView{jobs: []JobSnapshot{
		{Target: "o/a", Number: 1, Status: "active", Kind: core.JobKindIssue},
		{Target: "o/a", Number: 2, Status: "complete", Kind: core.JobKindIssue},
	}}
	display := mergeStored(live, stored, []string{"o/a"})
	var numbers []int
	for _, job := range display.Jobs {
		numbers = append(numbers, job.Number)
	}
	if !slices.Equal(numbers, []int{2}) {
		t.Fatalf("a live target should show only stored finished jobs, got %v", numbers)
	}
	if len(display.staleJobs) != 0 {
		t.Fatalf("stored jobs on a live target marked stale: %v", display.staleJobs)
	}
}
