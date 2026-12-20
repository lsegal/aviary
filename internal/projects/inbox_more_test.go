package projects

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/transcript"
)

// unwritableInboxPath returns an inbox path that is a non-empty directory, so
// writing the inbox there and removing it both fail.
func unwritableInboxPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "inbox.json")
	if err := os.MkdirAll(filepath.Join(path, "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// useInbox makes inbox the engine's inbox.
func useInbox(engine *Engine, inbox *jobInbox) {
	engine.inboxOnce.Do(func() {
		// Intentionally empty: running the no-op marks the lazy inbox
		// initialization as done, so the injected test inbox is not replaced.
	})
	engine.inbox = inbox
}

func TestJobInboxWithoutPathStaysInMemory(t *testing.T) {
	inbox := &jobInbox{}
	if err := inbox.add("o/r#1", InboxMessage{Text: "hello"}); err != nil {
		t.Fatalf("add = %v, want nil without a path", err)
	}
	if got := inbox.pending("o/r#1"); got != 1 {
		t.Fatalf("pending = %d, want 1", got)
	}
	if got := inbox.take("o/r#1"); len(got) != 1 || got[0].Text != "hello" {
		t.Fatalf("take = %+v, want the queued message", got)
	}
	if got := inbox.pending("o/r#1"); got != 0 {
		t.Fatalf("pending after take = %d, want 0", got)
	}
}

func TestJobInboxSaveErrors(t *testing.T) {
	path := unwritableInboxPath(t)
	inbox := &jobInbox{path: path}
	if err := inbox.add("o/r#1", InboxMessage{Text: "hello"}); err == nil {
		t.Fatal("add to an unwritable path succeeded")
	}
	// Emptying the inbox removes its file; a failure other than a missing
	// file is reported.
	inbox.messages = map[string][]InboxMessage{}
	if err := inbox.saveLocked(); err == nil {
		t.Fatal("removing an inbox file that cannot be removed succeeded")
	}
	// A file that is already gone is not an error.
	missing := &jobInbox{path: filepath.Join(t.TempDir(), "inbox.json"), loaded: true, messages: map[string][]InboxMessage{}}
	if err := missing.saveLocked(); err != nil {
		t.Fatalf("removing a missing inbox file = %v, want nil", err)
	}
}

func TestJobInboxDiscardKeepsEarlierMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inbox.json")
	inbox := &jobInbox{path: path}
	first := InboxMessage{Source: "a", Text: "first"}
	second := InboxMessage{Source: "b", Text: "second"}
	for _, m := range []InboxMessage{first, second} {
		if err := inbox.add("o/r#1", m); err != nil {
			t.Fatal(err)
		}
	}
	// Only the last message is discarded, and only when it matches.
	inbox.discard("o/r#1", first)
	if got := inbox.pending("o/r#1"); got != 2 {
		t.Fatalf("pending after discarding a non-last message = %d, want 2", got)
	}
	inbox.discard("o/r#1", second)
	got := (&jobInbox{path: path}).take("o/r#1")
	if len(got) != 1 || got[0] != first {
		t.Fatalf("saved inbox after discard = %+v, want only the first message", got)
	}
}

func TestTakeInboxOrdersMessagesOldestFirst(t *testing.T) {
	_, engine := inboxTestManager(t)
	early := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	if err := engine.jobInbox().add("o/r#1", InboxMessage{Source: "late", Text: "second", At: late}); err != nil {
		t.Fatal(err)
	}
	if err := engine.jobInbox().add(scheduleInboxKey("o/r", "bot/digest"), InboxMessage{Source: "early", Text: "first", At: early}); err != nil {
		t.Fatal(err)
	}
	got := engine.takeInbox("o/r#1", scheduleInboxKey("o/r", "bot/digest"))
	if len(got) != 2 || got[0].Source != "early" || got[1].Source != "late" {
		t.Fatalf("takeInbox = %+v, want early then late", got)
	}
	events := engine.Transcripts.For("o/r#1").Events(0)
	if len(events) != 2 || events[0].Kind != transcript.KindCommentRelay || events[0].Source != "early" || events[1].Source != "late" {
		t.Fatalf("transcript = %+v, want both messages oldest first", events)
	}
	if engine.jobInbox().pending("o/r#1")+engine.jobInbox().pending(scheduleInboxKey("o/r", "bot/digest")) != 0 {
		t.Fatal("taken messages are still pending")
	}
}

func TestCarryInboxLogsAddFailure(t *testing.T) {
	var out bytes.Buffer
	engine := &Engine{Out: &out}
	inbox := &jobInbox{path: unwritableInboxPath(t), loaded: true, messages: map[string][]InboxMessage{
		"o/r#1": {{Source: "workflow bot/triage", Text: "build is red"}},
	}}
	useInbox(engine, inbox)
	engine.carryInbox("o/r#1", "o/r#2")
	if !strings.Contains(out.String(), "failed to carry output from workflow bot/triage over to o/r#2") {
		t.Fatalf("log = %q, want the carry failure", out.String())
	}
	if got := inbox.pending("o/r#1"); got != 0 {
		t.Fatalf("source still has %d pending messages, want 0", got)
	}
}

func TestSendJobMessageQueuedAndUnknownStates(t *testing.T) {
	m, engine := inboxTestManager(t)
	snapshot := m.currentSnapshot()
	snapshot.Jobs = append(snapshot.Jobs,
		core.JobSnapshot{Number: 10, Target: "o/r", Kind: core.JobKindIssue, Status: "queued"},
		core.JobSnapshot{Number: 11, Target: "o/r", Kind: core.JobKindIssue, Status: "failed"},
		core.JobSnapshot{Number: 12, Target: "o/r", Kind: core.JobKindIssue, Status: "blocked"},
	)
	m.snapshot.Store(&snapshot)
	msg := InboxMessage{Source: "task bot/digest", Text: "hello"}

	// A queued or failed job keeps its state and holds the message.
	for _, number := range []int{10, 11} {
		outcome, _, err := m.SendJobMessage(context.Background(), "o/r", number, msg, JobDeliveryOptions{})
		if err != nil || outcome != InboxQueued {
			t.Fatalf("job %d = %q, %v; want queued", number, outcome, err)
		}
	}
	if engine.jobInbox().pending("o/r#10") != 1 || engine.jobInbox().pending("o/r#11") != 1 {
		t.Fatal("queued and failed jobs did not hold the message")
	}

	// Any other state rejects the output.
	if _, _, err := m.SendJobMessage(context.Background(), "o/r", 12, msg, JobDeliveryOptions{}); err == nil || !strings.Contains(err.Error(), "is blocked and cannot accept output") {
		t.Fatalf("blocked job err = %v, want it rejected", err)
	}
	if got := engine.jobInbox().pending("o/r#12"); got != 0 {
		t.Fatalf("blocked job has %d pending messages, want 0", got)
	}
}

func TestSendJobMessageReportsQueueFailure(t *testing.T) {
	m, engine := inboxTestManager(t)
	useInbox(engine, &jobInbox{path: unwritableInboxPath(t)})
	_, job, err := m.SendJobMessage(context.Background(), "o/r", 3, InboxMessage{Text: "x"}, JobDeliveryOptions{})
	if err == nil || !strings.Contains(err.Error(), "queuing output for Code Loop job o/r#3") || job.Number != 3 {
		t.Fatalf("SendJobMessage = %+v, %v; want a queuing error for job 3", job, err)
	}
}

func TestScheduleInboxTargetPrefersQueuedRun(t *testing.T) {
	run := core.JobSnapshot{Number: 5, Target: "o/r", Kind: core.JobKindSchedule, ScheduleID: "bot/digest", Status: "complete"}
	jobs := []core.JobSnapshot{
		run,
		{Number: 6, Target: "o/r", Kind: core.JobKindIssue, ScheduleID: "bot/digest", Status: "queued"},
		{Number: 7, Target: "o/r", Kind: core.JobKindSchedule, ScheduleID: "bot/other", Status: "queued"},
		{Number: 8, Target: "O/R", Kind: core.JobKindSchedule, ScheduleID: "bot/digest", Status: "queued"},
	}
	job, key, outcome := scheduleInboxTarget(jobs, run)
	if job.Number != 8 || key != "O/R#8" || outcome != InboxQueued {
		t.Fatalf("scheduleInboxTarget = run %d, %q, %q; want queued run 8", job.Number, key, outcome)
	}
}

func TestScheduleRunFromHistorySkipsOtherProjects(t *testing.T) {
	m := newTestManager(t)
	fire := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	m.SetScheduleSource(func() []domain.ScheduledTask {
		return []domain.ScheduledTask{
			{ID: "bot/other", Name: "other", Project: "x/y", History: []domain.TaskRun{{FireTime: fire}}},
			{ID: "bot/nightly", Name: "nightly", Project: "o/r", History: []domain.TaskRun{{FireTime: fire.Add(-time.Hour)}, {FireTime: fire}}},
		}
	})
	job, ok := m.scheduleRunFromHistory("O/R", int(fire.Unix()))
	if !ok || job.ScheduleID != "bot/nightly" || job.Target != "o/r" || job.Kind != core.JobKindSchedule || job.Status != "complete" {
		t.Fatalf("scheduleRunFromHistory = %+v, %v; want bot/nightly", job, ok)
	}
	if _, ok := m.scheduleRunFromHistory("z/z", int(fire.Unix())); ok {
		t.Fatal("found a run for a project with no schedules")
	}
}
