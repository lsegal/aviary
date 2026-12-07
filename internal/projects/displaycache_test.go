package projects

import (
	"fmt"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/transcript"
)

// seedStore fills the job store, rather than the live snapshot, with the
// seeded board's jobs, as a long-running instance has them, beside running
// live ones.
func seedStore(t testing.TB, m *Manager, running int) {
	t.Helper()
	seedBoard(t, m)
	now := time.Now()
	m.jobs.observe(*m.snapshot.Load())
	live := &core.Snapshot{Targets: []string{"o/r"}, LastPoll: now}
	for n := range running {
		live.Jobs = append(live.Jobs, core.JobSnapshot{
			Number: 90001 + n, Target: "o/r", Kind: core.JobKindIssue, Status: "active", AgentActive: true, Started: now,
		})
	}
	m.Snapshot(*live)
}

func boardPage(m *Manager) map[string]any {
	return m.ListJobsPage(JobListQuery{
		Targets: []string{"o/r"}, States: core.BoardStates, Limit: 12, OutputLines: 12, OutputEvents: 40, Revision: NewRevision, Delta: true,
	})
}

// sharedState reports whether two reads returned the same merged jobs.
func sharedState(a, b displayState) bool { return &a.Jobs[0] == &b.Jobs[0] }

// Issue #2551: one board poll reads the state several times, and each read
// merged and sorted every stored job.
func TestReadsShareTheDisplayedStateUntilItChanges(t *testing.T) {
	m := newTestManager(t)
	seedStore(t, m, 13)
	first := m.display()
	if want := boardSeedJobs + 13; len(first.Jobs) != want {
		t.Fatalf("display has %d jobs, want %d", len(first.Jobs), want)
	}
	m.Status(t.Context(), 0, []string{"o/r"})
	boardPage(m)
	m.ListJobs([]string{"o/r"}, "", nil, []string{core.JobKindSchedule}, "", 0, boardListLimit)
	if !sharedState(first, m.display()) {
		t.Error("an unchanged board was merged again")
	}

	// A live change shows on the next read.
	live := *m.snapshot.Load()
	live.Jobs = append([]core.JobSnapshot{{Number: 99999, Target: "o/r", Kind: core.JobKindIssue, Status: "active", AgentActive: true, Started: time.Now().Add(time.Hour)}}, live.Jobs...)
	m.Snapshot(live)
	page := boardPage(m)["jobs"].([]map[string]any)
	if len(page) != 12 || page[0]["number"] != 99999 {
		t.Errorf("page = %d jobs from #%v, want 12 from the new #99999", len(page), page[0]["number"])
	}

	// So does a change to the store alone.
	before := m.display()
	if _, err := m.ClearJobs(nil, "", "o/r", boardSeedJobs); err != nil {
		t.Fatal(err)
	}
	if after := m.display(); len(after.Jobs) != len(before.Jobs)-1 {
		t.Errorf("after clearing one job display has %d jobs, want %d", len(after.Jobs), len(before.Jobs)-1)
	}
}

func TestSharedDisplayedStateDropsExpiredJobs(t *testing.T) {
	m := newTestManager(t)
	now := time.Now()
	m.jobs.now = func() time.Time { return now }
	// No background sweep: the read itself must drop the job.
	m.lastSweep.Store(now.UnixNano())
	m.Snapshot(core.Snapshot{Targets: []string{"o/r"}, LastPoll: now, Jobs: []core.JobSnapshot{
		{Number: 1, Target: "o/r", Kind: core.JobKindIssue, Status: "complete"},
	}})
	keep := m.finishedTTL()("o/r")
	if keep <= 0 {
		t.Fatalf("finished_ttl = %v, want the default to expire jobs", keep)
	}
	if got := len(m.display().Jobs); got != 1 {
		t.Fatalf("display has %d jobs, want 1", got)
	}
	now = now.Add(keep + time.Second)
	if got := len(m.display().Jobs); got != 0 {
		t.Errorf("display still has %d expired jobs", got)
	}
}

// Were the list to wait for the action, this would never finish.
func TestBoardListsWhileAJobActionIsBlocked(t *testing.T) {
	m := newTestManager(t)
	seedStore(t, m, 13)
	// Nothing serves the engine's job actions, as while its loop is busy.
	engine := &Engine{Targets: []string{"o/r"}}
	close(engine.readyChan())
	m.running = &engineRun{engine: engine}
	ctx := t.Context()
	acted := make(chan error, 1)
	go func() {
		_, err := m.JobAction(ctx, "stop", "o/r", 90001)
		acted <- err
	}()
	request := <-engine.jobActionRequests()

	if page := boardPage(m); len(page["jobs"].([]map[string]any)) != 12 {
		t.Errorf("page has %v jobs, want 12", page["jobs"])
	}
	if states := m.Status(ctx, 0, []string{"o/r"})["states"].(map[string]int); states[core.BoardRunning] != 13 {
		t.Errorf("states = %v, want 13 running", states)
	}
	select {
	case err := <-acted:
		t.Fatalf("the job action returned %v while blocked", err)
	default:
	}
	request.done <- nil
	if err := <-acted; err != nil {
		t.Fatal(err)
	}
}

// Were the list to open a transcript or wait for one being opened, this
// would load every event or never finish.
func TestBoardListNeverOpensTranscripts(t *testing.T) {
	m := newTestManager(t)
	seedStore(t, m, 2)
	writer := newTranscriptStore(m.transcripts.dir)
	for n := 90001; n <= 90002; n++ {
		for i := range 100 {
			writer.For(fmt.Sprintf("o/r#%d", n)).System(fmt.Sprint(i))
		}
	}
	opening := &transcriptEntry{}
	m.transcripts.logs["o/r#90001"] = opening
	release, started := make(chan struct{}), make(chan struct{})
	go opening.open.Do(func() { close(started); <-release })
	<-started
	defer close(release)

	for _, job := range boardPage(m)["jobs"].([]map[string]any)[:2] {
		events := job["events"].([]transcript.Event)
		if len(events) != 40 || events[39].Text != "99" {
			t.Errorf("%v lists %d events, want the latest 40", job["key"], len(events))
		}
	}
	if len(m.transcripts.logs) != 1 {
		t.Errorf("listing opened %d transcripts", len(m.transcripts.logs)-1)
	}
	// Another job's transcript opens while that one is still loading.
	m.transcripts.For("o/r#90002").System("new")
	if got := m.transcripts.Latest("o/r#90002", 1); len(got) != 1 || got[0].Text != "new" {
		t.Errorf("latest = %v, want the event just added", got)
	}
}
