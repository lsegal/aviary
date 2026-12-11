package projects

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeFixHydrator answers HydrateIssue from a table keyed by issue number.
// hydrateIssues reads issues concurrently, so repos is guarded by mu.
type fakeFixHydrator struct {
	mu     sync.Mutex
	issues map[int]Issue
	errs   map[int]error
	repos  []string
}

func (h *fakeFixHydrator) HydrateIssue(_ context.Context, repo string, issue *Issue) error {
	h.mu.Lock()
	h.repos = append(h.repos, repo)
	h.mu.Unlock()
	if err := h.errs[issue.Number]; err != nil {
		return err
	}
	if found, ok := h.issues[issue.Number]; ok {
		issue.State = found.State
		issue.ProjectStatus = found.ProjectStatus
	}
	return nil
}

// fileBlockedPath returns a path whose parent is a regular file, so nothing
// can be written there on any platform.
func fileBlockedPath(t *testing.T, name string) string {
	t.Helper()
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(blocker, name)
}

func TestFixRequestsWithoutPathStayInMemory(t *testing.T) {
	requests := &fixRequests{}
	if err := requests.add(fixRequest{Target: "o/r", Number: 1}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if got := requests.forTarget("o/r"); len(got) != 1 {
		t.Fatalf("forTarget = %+v, want one request", got)
	}
	if err := requests.remove("o/r#1"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got := requests.forTarget("o/r"); len(got) != 0 {
		t.Fatalf("forTarget after remove = %+v, want none", got)
	}
}

func TestFixRequestsRemoveUnknownKeyLeavesFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fix-requests.json")
	requests := &fixRequests{path: path}
	if err := requests.add(fixRequest{Target: "o/r", Repository: "o/r", Number: 3}); err != nil {
		t.Fatalf("add: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved requests: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := requests.remove("o/r#4"); err != nil {
		t.Fatalf("remove unknown: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removing an unknown key rewrote the file (stat err %v)", err)
	}
	if got := requests.forTarget("o/r"); len(got) != 1 || got[0].Number != 3 {
		t.Fatalf("forTarget = %+v, want #3 still tracked", got)
	}
	if len(before) == 0 {
		t.Fatal("saved requests file was empty")
	}
}

func TestFixRequestsRemoveLastDeletesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fix-requests.json")
	requests := &fixRequests{path: path}
	if err := requests.add(fixRequest{Target: "o/r", Number: 3}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := requests.remove("o/r#3"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still present after the last request was removed (stat err %v)", err)
	}
	reloaded := &fixRequests{path: path}
	if got := reloaded.forTarget("o/r"); len(got) != 0 {
		t.Fatalf("reloaded requests = %+v, want none", got)
	}
}

func TestFixRequestsRemoveReportsDeleteFailure(t *testing.T) {
	// The state path is a non-empty directory, which os.Remove refuses on
	// every platform.
	path := filepath.Join(t.TempDir(), "fix-requests.json")
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	requests := &fixRequests{path: path, loaded: true, items: []fixRequest{{Target: "o/r", Number: 5}}}
	if err := requests.remove("o/r#5"); err == nil {
		t.Fatal("remove succeeded, want the delete failure reported")
	}
	if got := requests.forTarget("o/r"); len(got) != 0 {
		t.Fatalf("forTarget = %+v, want the request dropped in memory", got)
	}
}

func TestFixRequestsAddReportsWriteFailure(t *testing.T) {
	requests := &fixRequests{path: fileBlockedPath(t, "fix-requests.json")}
	if err := requests.add(fixRequest{Target: "o/r", Number: 6}); err == nil {
		t.Fatal("add succeeded, want the write failure reported")
	}
}

func TestRequestFixReportsSaveFailureWithoutNudging(t *testing.T) {
	w := &Engine{StatePath: fileBlockedPath(t, "state.json")}
	if err := w.RequestFix("o/r", "", 7); err == nil {
		t.Fatal("RequestFix succeeded, want the save failure reported")
	}
	select {
	case <-w.negotiatedNudges():
		t.Fatal("a failed request nudged the poll")
	default:
	}
}

func TestRequestFixDefaultsRepositoryAndNudges(t *testing.T) {
	w := &Engine{StatePath: filepath.Join(t.TempDir(), "state.json")}
	if err := w.RequestFix("o/r", "", 7); err != nil {
		t.Fatalf("RequestFix: %v", err)
	}
	if err := w.RequestFix("users/me/projects/1", "o/board", 8); err != nil {
		t.Fatalf("RequestFix project: %v", err)
	}
	if got := w.fixRequests().forTarget("o/r"); len(got) != 1 || got[0].Repository != "o/r" || got[0].RequestedAt.IsZero() {
		t.Fatalf("repository requests = %+v, want #7 in o/r", got)
	}
	if got := w.fixRequests().forTarget("users/me/projects/1"); len(got) != 1 || got[0].Repository != "o/board" {
		t.Fatalf("project requests = %+v, want #8 in o/board", got)
	}
	select {
	case <-w.negotiatedNudges():
	default:
		t.Fatal("RequestFix did not nudge the poll")
	}
	saved := filepath.Join(filepath.Dir(w.StatePath), "fix-requests.json")
	if _, err := os.Stat(saved); err != nil {
		t.Fatalf("requests not saved beside the state: %v", err)
	}
}

func TestRequestedFixIssuesFiltersAndDropsClosed(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{StatePath: filepath.Join(t.TempDir(), "state.json"), Out: &out}
	for _, request := range []fixRequest{
		{Target: "o/r", Repository: "o/r", Number: 1},
		{Target: "o/r", Repository: "o/r", Number: 2},
		{Target: "o/r", Repository: "o/r", Number: 3},
		{Target: "other/r", Repository: "other/r", Number: 4},
		{Target: "o/r", Repository: "o/r", Number: 1},
	} {
		if err := w.fixRequests().add(request); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	hydrator := &fakeFixHydrator{
		issues: map[int]Issue{1: {State: "open"}, 2: {State: "closed"}},
		errs:   map[int]error{3: errors.New("boom")},
	}
	issues := w.requestedFixIssues(context.Background(), hydrator, "o/r")
	if len(issues) != 1 || issues[0].Number != 1 || issues[0].Target != "o/r" || issues[0].Repository != "o/r" {
		t.Fatalf("issues = %+v, want only open #1", issues)
	}
	if issues[0].ProjectStatus != "" {
		t.Fatalf("repository issue got project status %q", issues[0].ProjectStatus)
	}
	if len(hydrator.repos) != 3 {
		t.Fatalf("hydrated %d issues, want 3 (duplicates and other targets skipped)", len(hydrator.repos))
	}
	tracked := w.fixRequests().forTarget("o/r")
	if len(tracked) != 2 || tracked[0].Number != 1 || tracked[1].Number != 3 {
		t.Fatalf("tracked = %+v, want #1 and the unreadable #3", tracked)
	}
	if got := w.fixRequests().forTarget("other/r"); len(got) != 1 {
		t.Fatalf("other target requests = %+v, want untouched", got)
	}
	logged := out.String()
	if !strings.Contains(logged, "issue #2 is closed; no longer tracking it") {
		t.Fatalf("log = %q, want the closed issue reported", logged)
	}
	if !strings.Contains(logged, "issue #3 tracked issue could not be read: boom") {
		t.Fatalf("log = %q, want the read failure reported", logged)
	}

	// A repeated failure is not logged again.
	out.Reset()
	w.requestedFixIssues(context.Background(), hydrator, "o/r")
	if strings.Contains(out.String(), "could not be read") {
		t.Fatalf("repeated failure logged again: %q", out.String())
	}
}

func TestRequestedFixIssuesQuietWhenCanceled(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{Out: &out}
	if err := w.fixRequests().add(fixRequest{Target: "o/r", Repository: "o/r", Number: 9}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	hydrator := &fakeFixHydrator{errs: map[int]error{9: context.Canceled}}
	if issues := w.requestedFixIssues(ctx, hydrator, "o/r"); len(issues) != 0 {
		t.Fatalf("issues = %+v, want none", issues)
	}
	if out.Len() != 0 {
		t.Fatalf("canceled read logged %q", out.String())
	}
	if got := w.fixRequests().forTarget("o/r"); len(got) != 1 {
		t.Fatalf("tracked = %+v, want #9 still tracked", got)
	}
}

func TestRequestedFixIssuesMarksBoardIssuesReady(t *testing.T) {
	const target = "https://github.com/users/me/projects/1"
	for _, tc := range []struct {
		name, readyState, current, want string
	}{
		{"default ready state", "", "", "Todo"},
		{"configured ready state", "Ready", "", "Ready"},
		{"existing status kept", "Ready", "In Progress", "In Progress"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &Engine{ReadyState: tc.readyState}
			if err := w.fixRequests().add(fixRequest{Target: target, Repository: "o/r", Number: 2}); err != nil {
				t.Fatal(err)
			}
			hydrator := &fakeFixHydrator{issues: map[int]Issue{2: {State: "open", ProjectStatus: tc.current}}}
			issues := w.requestedFixIssues(context.Background(), hydrator, target)
			if len(issues) != 1 || issues[0].ProjectStatus != tc.want {
				t.Fatalf("issues = %+v, want status %q", issues, tc.want)
			}
			if len(hydrator.repos) != 1 || hydrator.repos[0] != "o/r" {
				t.Fatalf("hydrated repos = %v, want o/r", hydrator.repos)
			}
		})
	}
}

func TestAdoptTrackedWorkLogsSaveFailure(t *testing.T) {
	var out bytes.Buffer
	w := &Engine{StatePath: fileBlockedPath(t, "state.json"), Out: &out}
	w.adoptTrackedWork("o/r", []string{"o/r#7", "other/r#8", "not-a-key"})
	logged := out.String()
	if !strings.Contains(logged, "issue #7 could not be tracked") {
		t.Fatalf("log = %q, want the save failure for #7 reported", logged)
	}
	if strings.Contains(logged, "#8") {
		t.Fatalf("log = %q, another target's key was adopted", logged)
	}
}

func TestAdoptTrackedWorkSkipsTrackedAndForeignKeys(t *testing.T) {
	w := &Engine{StatePath: filepath.Join(t.TempDir(), "state.json")}
	if err := w.RequestFix("o/r", "", 7); err != nil {
		t.Fatal(err)
	}
	w.adoptTrackedWork("o/r", []string{"o/r#7", "o/r#9", "o/r#0", "other/r#8"})
	got := w.fixRequests().forTarget("o/r")
	if len(got) != 2 || got[0].Number != 7 || got[1].Number != 9 || got[1].Repository != "o/r" {
		t.Fatalf("tracked = %+v, want #7 then adopted #9", got)
	}
	if other := w.fixRequests().forTarget("other/r"); len(other) != 0 {
		t.Fatalf("other target requests = %+v, want none", other)
	}
}
