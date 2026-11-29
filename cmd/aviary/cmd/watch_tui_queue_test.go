package cmd

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestParseWatchQueue(t *testing.T) {
	skill, numbers, err := parseWatchQueue("merge 1201, #1207")
	if err != nil || skill != "gh-safe-merge" || !slices.Equal(numbers, []int{1201, 1207}) {
		t.Fatalf("parse = %q %v %v", skill, numbers, err)
	}
	if skill, _, _ := parseWatchQueue("d 4"); skill != "gh-discuss" {
		t.Errorf("d selects %q", skill)
	}
	for _, bad := range []string{"", "merge", "rebase 3", "merge x"} {
		if _, _, err := parseWatchQueue(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// selectWatchJob moves the cursor to the job keyed key in the list.
func selectWatchJob(t *testing.T, m watchModel, key string) watchModel {
	t.Helper()
	for i, it := range m.visibleItems() {
		if it.key == key {
			m.cursor = i
			m.remember()
			return m
		}
	}
	t.Fatalf("no item %s", key)
	return m
}

func TestWatchTUISafeMergesSelectedPullRequest(t *testing.T) {
	tools := newFakeWatchTools()
	tools.responses["project_job_queue"] = map[string]any{"results": []map[string]any{{"number": 9, "queued": true, "position": 1}}}
	m := selectWatchJob(t, loadedWatchModel(t, tools), "o/r#4")
	m, msg := watchKey(t, m, "m")
	calls := tools.callsTo("project_job_queue")
	if len(calls) != 1 || calls[0].args["skill"] != "gh-safe-merge" || calls[0].args["target"] != "o/r" || !slices.Equal(calls[0].args["numbers"].([]int), []int{9}) {
		t.Fatalf("calls = %+v", calls)
	}
	m = watchUpdate(t, m, msg)
	if !strings.Contains(m.message, "#9 queued (priority #1)") {
		t.Fatalf("message = %q", m.message)
	}

	// A job with no pull request has nothing to merge.
	m = selectWatchJob(t, m, "o/r#3")
	m, _ = watchKey(t, m, "m")
	if !strings.Contains(m.errText, "no open pull request") || len(tools.callsTo("project_job_queue")) != 1 {
		t.Fatalf("errText = %q", m.errText)
	}
}

func TestWatchTUISafeMergeRespectsNoMerge(t *testing.T) {
	tools := newFakeWatchTools()
	tools.responses["project_status"].(map[string]any)["no_merge"] = true
	m := selectWatchJob(t, loadedWatchModel(t, tools), "o/r#4")
	m, _ = watchKey(t, m, "m")
	if !strings.Contains(m.errText, "no_merge") || len(tools.callsTo("project_job_queue")) != 0 {
		t.Fatalf("errText = %q, calls %d", m.errText, len(tools.callsTo("project_job_queue")))
	}
}

func TestWatchTUIQueuePrompt(t *testing.T) {
	tools := newFakeWatchTools()
	tools.responses["project_job_queue"] = map[string]any{"results": []map[string]any{{"number": 7, "queued": false, "owned_by": "o/r#3"}}}
	m := loadedWatchModel(t, tools)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Q")})
	m = next.(watchModel)
	if m.queueInput == nil {
		t.Fatal("Q did not open the queue prompt")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("discuss 7")})
	m = next.(watchModel)
	if !strings.Contains(watchStrip(m.footerLine()), "queue: discuss 7") {
		t.Fatalf("footer = %q", watchStrip(m.footerLine()))
	}
	m, msg := watchKey(t, m, "enter")
	if m.queueInput != nil {
		t.Fatal("enter left the prompt open")
	}
	calls := tools.callsTo("project_job_queue")
	if len(calls) != 1 || calls[0].args["skill"] != "gh-discuss" {
		t.Fatalf("calls = %+v", calls)
	}
	m = watchUpdate(t, m, msg)
	if !strings.Contains(m.message, "#7 already owned by o/r#3") {
		t.Fatalf("message = %q", m.message)
	}
}

func TestWatchTUIShowsQueuedJobKinds(t *testing.T) {
	tools := newFakeWatchTools()
	list := tools.responses["project_job_list"].(map[string]any)
	list["jobs"] = append(list["jobs"].([]map[string]any),
		map[string]any{"key": "o/r#1207", "target": "o/r", "number": 1207, "title": "Bump deps", "status": "queued", "state": "starting", "kind": "merge", "queue_position": 2},
		map[string]any{"key": "o/r#1208", "target": "o/r", "number": 1208, "title": "Docs", "status": "failed", "state": "failed", "kind": "merge", "summary": "Skipped: required checks are failing"},
	)
	m := loadedWatchModel(t, tools)
	view := watchStrip(m.View())
	for _, want := range []string{"safe merge queued, priority #2", "Skipped: required checks are failing"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
}

func TestWatchTUIQueueTargetFallsBackToStatus(t *testing.T) {
	m := selectWatchJob(t, loadedWatchModel(t, newFakeWatchTools()), "o/r#4")
	if got := m.queueTarget(); got != "o/r" {
		t.Errorf("selected job target = %q", got)
	}

	// With nothing selected, the only watched project is the target.
	m.cursor = -1
	if got := m.queueTarget(); got != "o/r" {
		t.Errorf("single status target = %q", got)
	}

	// Several watched projects and no selection leave the target to the engine.
	m.status.Targets = []string{"o/r", "x/y"}
	if got := m.queueTarget(); got != "" {
		t.Errorf("ambiguous target = %q", got)
	}
	m.hasStatus = false
	m.status.Targets = []string{"o/r"}
	if got := m.queueTarget(); got != "" {
		t.Errorf("target without status = %q", got)
	}
}

func TestWatchTUIQueuePromptWithoutTargetOmitsIt(t *testing.T) {
	tools := newFakeWatchTools()
	tools.responses["project_job_queue"] = map[string]any{"results": []map[string]any{{"number": 12, "queued": true}}}
	m := loadedWatchModel(t, tools)
	m.cursor = -1
	m.status.Targets = []string{"o/r", "x/y"}
	next, _ := m.openQueue()
	m = next.(watchModel)
	m.queueInput.SetValue("fix 12")
	next, cmd := m.updateQueueInput(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(watchModel)
	if cmd == nil {
		t.Fatal("enter returned no queue command")
	}
	m = watchUpdate(t, m, cmd())
	calls := tools.callsTo("project_job_queue")
	if len(calls) != 1 || calls[0].args["skill"] != "gh-fix" {
		t.Fatalf("calls = %+v", calls)
	}
	if _, ok := calls[0].args["target"]; ok {
		t.Errorf("target sent without one: %+v", calls[0].args)
	}
	if m.message != "gh-fix: #12 queued" {
		t.Errorf("message = %q", m.message)
	}
}

func TestWatchTUIQueuePromptEscCancels(t *testing.T) {
	tools := newFakeWatchTools()
	m := loadedWatchModel(t, tools)
	m, _ = watchKey(t, m, "Q")
	if m.queueInput == nil {
		t.Fatal("Q did not open the queue prompt")
	}
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("merge 9")})
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.queueInput != nil {
		t.Fatal("esc left the prompt open")
	}
	if m.message != "queue cancelled" {
		t.Errorf("message = %q", m.message)
	}
	if n := len(tools.callsTo("project_job_queue")); n != 0 {
		t.Errorf("esc queued %d calls", n)
	}
}

func TestWatchTUIQueuePromptReportsParseError(t *testing.T) {
	tools := newFakeWatchTools()
	m := loadedWatchModel(t, tools)
	m.message = "earlier"
	m, _ = watchKey(t, m, "Q")
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("rebase 3")})
	m, msg := watchKey(t, m, "enter")
	if msg != nil {
		t.Fatalf("a bad prompt ran a command: %#v", msg)
	}
	if m.queueInput != nil {
		t.Fatal("enter left the prompt open")
	}
	if m.errText != `queue: "rebase" is not merge, discuss or fix` || m.message != "" {
		t.Errorf("errText = %q, message = %q", m.errText, m.message)
	}
	if n := len(tools.callsTo("project_job_queue")); n != 0 {
		t.Errorf("bad prompt queued %d calls", n)
	}
}

func TestWatchTUIApplyQueueError(t *testing.T) {
	tools := newFakeWatchTools()
	tools.errs = map[string]error{"project_job_queue": errors.New("engine unavailable")}
	m := selectWatchJob(t, loadedWatchModel(t, tools), "o/r#4")
	m.message = "earlier"
	m, msg := watchKey(t, m, "m")
	m = watchUpdate(t, m, msg)
	if m.errText != "queue: engine unavailable" || m.message != "" {
		t.Errorf("errText = %q, message = %q", m.errText, m.message)
	}
}

func TestWatchTUIApplyQueueReportsEachResult(t *testing.T) {
	tools := newFakeWatchTools()
	m := loadedWatchModel(t, tools)
	m.errText = "stale error"
	before := len(tools.callsTo("project_job_list"))
	next, cmd := m.applyQueue(watchQueueMsg{skill: "gh-fix", results: []watchQueueResult{
		{Number: 1, Queued: true, Position: 3},
		{Number: 2, Queued: true},
		{Number: 3, OwnedBy: "o/r#30"},
		{Number: 4, Reason: "issue is closed"},
	}})
	m = next.(watchModel)
	want := "gh-fix: #1 queued (priority #3); #2 queued; #3 already owned by o/r#30; #4: issue is closed"
	if m.message != want {
		t.Errorf("message = %q, want %q", m.message, want)
	}
	if m.errText != "" {
		t.Errorf("errText = %q", m.errText)
	}
	if cmd == nil {
		t.Fatal("a queue result did not refresh the jobs")
	}
	watchUpdate(t, m, cmd())
	if len(tools.callsTo("project_job_list")) <= before {
		t.Error("the refresh did not reread the job list")
	}
}

func TestWatchTUISafeMergeWithoutSelection(t *testing.T) {
	tools := newFakeWatchTools()
	m := loadedWatchModel(t, tools)
	m.cursor = -1
	next, cmd := m.safeMergeSelected()
	m = next.(watchModel)
	if cmd != nil || m.errText != "no job selected" {
		t.Fatalf("errText = %q, cmd = %v", m.errText, cmd != nil)
	}
	if n := len(tools.callsTo("project_job_queue")); n != 0 {
		t.Errorf("no selection queued %d calls", n)
	}
}

func TestWatchKindLabel(t *testing.T) {
	for _, tc := range []struct {
		job  watchJob
		want string
	}{
		{watchJob{Kind: "merge", Status: "queued", QueuePosition: 2}, "safe merge queued, priority #2"},
		{watchJob{Kind: "merge", Status: "active", QueuePosition: 2}, "safe merge"},
		{watchJob{Kind: "merge", Status: "queued"}, "safe merge"},
		{watchJob{Kind: "discuss", Status: "queued"}, "discuss"},
		{watchJob{Kind: "issue", Status: "queued", QueuePosition: 1}, ""},
	} {
		if got := watchKindLabel(tc.job); got != tc.want {
			t.Errorf("watchKindLabel(%+v) = %q, want %q", tc.job, got, tc.want)
		}
	}
}
