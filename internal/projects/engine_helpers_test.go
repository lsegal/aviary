package projects

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

func TestWorkUpdateErrorNamesSummary(t *testing.T) {
	update := &workUpdate{summary: "new comment on #12"}
	if got, want := update.Error(), errWorkUpdated.Error()+": new comment on #12"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(update, errWorkUpdated) {
		t.Fatal("workUpdate does not unwrap to errWorkUpdated")
	}
}

func TestDecodeProjectFieldsFailureWithoutDetail(t *testing.T) {
	_, err := decodeProjectFields([]byte("  \n"), errors.New("exit status 1"))
	if err == nil || err.Error() != "list project fields: exit status 1" {
		t.Fatalf("decodeProjectFields() error = %v", err)
	}
}

func TestDecodeProjectFieldsAcceptsBareArray(t *testing.T) {
	fields, err := decodeProjectFields([]byte(`[{"id":"PVTF_status","name":"Status"}]`), nil)
	if err != nil || len(fields) != 1 || fields[0].Name != "Status" {
		t.Fatalf("decodeProjectFields() = %#v, %v", fields, err)
	}
}

func TestDecodeProjectFieldsRejectsMalformedOutput(t *testing.T) {
	_, err := decodeProjectFields([]byte(`not json`), nil)
	if err == nil || !strings.HasPrefix(err.Error(), "decode project fields:") {
		t.Fatalf("decodeProjectFields() error = %v", err)
	}
}

func TestDecodeProjectItemsFailureWithoutDetail(t *testing.T) {
	_, err := decodeProjectItems(nil, errors.New("exit status 1"))
	if err == nil || err.Error() != "list project items: exit status 1" {
		t.Fatalf("decodeProjectItems() error = %v", err)
	}
}

func TestLoadStateEmptyPathAndMissingFile(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing.json")} {
		state, err := loadState(path)
		if err != nil || state == nil || len(state) != 0 {
			t.Fatalf("loadState(%q) = %#v, %v", path, state, err)
		}
	}
}

func TestLoadStateReadsBooleanAndWorkStateRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"1":true,"2":false,"3":{"status":"completed"},"4":{"status":""}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := loadState(path)
	if err != nil {
		t.Fatalf("loadState() error = %v", err)
	}
	want := map[int]bool{1: true, 2: false, 3: true, 4: false}
	if len(state) != len(want) {
		t.Fatalf("loadState() = %#v, want %#v", state, want)
	}
	for number, present := range want {
		if got, ok := state[number]; !ok || got != present {
			t.Fatalf("loadState()[%d] = %v, %v; want %v", number, got, ok, present)
		}
	}
}

func TestLoadStateRejectsCorruptFiles(t *testing.T) {
	cases := map[string]string{
		"not json":       `{`,
		"non-number key": `{"abc":true}`,
		"bad record":     `{"5":"yes"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if state, err := loadState(path); err == nil {
				t.Fatalf("loadState() = %#v, want an error", state)
			}
		})
	}
}

func TestSaveStateRoundTripsAndSkipsEmptyPath(t *testing.T) {
	if err := saveState("", map[int]bool{1: true}); err != nil {
		t.Fatalf("saveState(\"\") error = %v", err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := saveState(path, map[int]bool{7: true}); err != nil {
		t.Fatalf("saveState() error = %v", err)
	}
	state, err := loadState(path)
	if err != nil || !state[7] || len(state) != 1 {
		t.Fatalf("loadState() after save = %#v, %v", state, err)
	}
}

func TestLoadScopedWorkStateRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work.json")
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadScopedWorkState(path, nil); err == nil {
		t.Fatal("loadScopedWorkState() error = nil, want a decode error")
	}
}

func TestRestartTimerDrainsAFiredTick(t *testing.T) {
	timer := time.NewTimer(time.Nanosecond)
	defer timer.Stop()
	time.Sleep(10 * time.Millisecond)
	restartTimer(timer, time.Hour)
	select {
	case <-timer.C:
		t.Fatal("restarted timer still delivered the stale tick")
	default:
	}
}

func TestTrySignalLeavesAFullChannelAlone(t *testing.T) {
	ch := make(chan struct{}, 1)
	if !trySignal(ch) {
		t.Fatal("trySignal() on an empty channel = false")
	}
	if trySignal(ch) {
		t.Fatal("trySignal() on a full channel = true")
	}
	if len(ch) != 1 {
		t.Fatalf("channel holds %d signals, want 1", len(ch))
	}
}

func TestCommentsSeenWithoutCommentClient(t *testing.T) {
	w := &Engine{}
	if seen := w.commentsSeen(context.Background(), "owner/repo", 1); seen == nil || len(seen) != 0 {
		t.Fatalf("commentsSeen() = %#v, want an empty set", seen)
	}
}

func TestCommentsSeenLogsAListFailure(t *testing.T) {
	var out bytes.Buffer
	client := newFakeCommentClient()
	client.listErr = errors.New("boom")
	w := &Engine{Comments: client, Out: &out}
	if seen := w.commentsSeen(context.Background(), "owner/repo", 4); len(seen) != 0 {
		t.Fatalf("commentsSeen() = %#v, want an empty set", seen)
	}
	if !strings.Contains(out.String(), "issue #4 initial comment check failed: boom") {
		t.Fatalf("log = %q, want the failure logged", out.String())
	}
}

func TestCommentsSeenStaysQuietWhenCanceled(t *testing.T) {
	var out bytes.Buffer
	client := newFakeCommentClient()
	client.listErr = context.Canceled
	w := &Engine{Comments: client, Out: &out}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.commentsSeen(ctx, "owner/repo", 4)
	if out.Len() != 0 {
		t.Fatalf("log = %q, want nothing for a canceled check", out.String())
	}
}

func TestCompletedWorkRejectedReportsNothingWhenCheckFails(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{Out: &out}
	checker := &fakeClosureSource{fakeSource: &fakeSource{}, err: errors.New("offline")}
	number, reason := w.completedWorkRejected(context.Background(), checker, Issue{Number: 9, Target: "owner/repo"})
	if number != 0 || reason != "" {
		t.Fatalf("completedWorkRejected() = %d, %q; want nothing", number, reason)
	}
	if !strings.Contains(out.String(), "issue #9 completed-work check failed: offline") {
		t.Fatalf("log = %q, want the failed check logged", out.String())
	}
}

func TestManuallyPausedIssuesForRepo(t *testing.T) {
	manual := &core.PausedWork{Kind: core.PausedManual}
	work := map[string]workState{
		"owner/repo#3":  {Status: "paused", Paused: manual},
		"Owner/Repo#1":  {Status: "paused", Paused: manual},
		"owner/repo#2":  {Status: "paused"},
		"owner/repo#4":  {Status: "running", Paused: manual},
		"owner/other#5": {Status: "paused", Paused: manual},
		"no-separator":  {Status: "paused", Paused: manual},
	}
	got := manuallyPausedIssuesForRepo(work, "owner/repo")
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("manuallyPausedIssuesForRepo() = %v, want [1 3]", got)
	}
}

type failingHydrator struct{ err error }

func (f failingHydrator) HydrateIssue(context.Context, string, *Issue) error { return f.err }

func TestUnlistedPausedIssuesSkipsUnreadableIssues(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{Out: &out}
	issues := w.unlistedPausedIssues(context.Background(), failingHydrator{err: errors.New("not found")}, []string{"owner/repo#6", "other/repo#7"}, []string{"owner/repo"})
	if len(issues) != 0 {
		t.Fatalf("unlistedPausedIssues() = %#v, want none", issues)
	}
	if !strings.Contains(out.String(), "issue #6 paused watch could not read the issue: not found") {
		t.Fatalf("log = %q, want the read failure logged", out.String())
	}
	if strings.Contains(out.String(), "#7") {
		t.Fatalf("log = %q, want the untargeted issue skipped", out.String())
	}
}
