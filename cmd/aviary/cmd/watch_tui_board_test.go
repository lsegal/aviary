package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var watchBoardTestNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// newWatchBoardTestModel is a loaded model with a fixed clock and size and
// no items, for calling the render helpers directly.
func newWatchBoardTestModel(width, height int) watchModel {
	return watchModel{
		width:  width,
		height: height,
		loaded: true,
		now:    func() time.Time { return watchBoardTestNow },
	}
}

func watchBoardTestAt(d time.Duration) string {
	return watchBoardTestNow.Add(d).Format(time.RFC3339)
}

func TestWatchBoardViewBeforeLoadSaysLoading(t *testing.T) {
	m := newWatchBoardTestModel(80, 10)
	m.loaded = false
	view := watchStrip(m.View())
	if !strings.Contains(view, "Loading...") {
		t.Fatalf("View() before the first load = %q, want Loading...", view)
	}
	if got := len(strings.Split(view, "\n")); got != 10 {
		t.Fatalf("View() has %d lines, want 10", got)
	}
}

func TestWatchBoardListEmptyTextNamesTheFilter(t *testing.T) {
	m := newWatchBoardTestModel(80, 10)
	if got := watchStrip(strings.Join(m.listView(5), "\n")); got != "No jobs or scheduled tasks yet." {
		t.Fatalf("listView() with no items = %q", got)
	}
	m.filter = watchFailed
	if got := watchStrip(strings.Join(m.listView(5), "\n")); got != "Nothing failed." {
		t.Fatalf("listView() under Failed with no items = %q", got)
	}
	m.filter = watchRunning
	if !strings.Contains(watchStrip(m.View()), "Nothing running.") {
		t.Fatalf("View() under Running with no items lacks the empty text:\n%s", watchStrip(m.View()))
	}
}

func TestWatchBoardFilterLineWaitsForStatus(t *testing.T) {
	m := newWatchBoardTestModel(200, 10)
	if got := m.filterRights(); len(got) != 2 || got[0] != "waiting for status..." || got[1] != "" {
		t.Fatalf("filterRights() without status = %q", got)
	}
	if line := watchStrip(m.filterLine()); !strings.HasSuffix(line, "waiting for status...") {
		t.Fatalf("filterLine() without status = %q", line)
	}
}

func TestWatchBoardHeaderTruncatesWithoutURL(t *testing.T) {
	m := newWatchBoardTestModel(20, 10)
	m.title = "lsegal/aviary and several other long targets"
	line := m.headerLine()
	if w := lipgloss.Width(line); w != 20 {
		t.Fatalf("headerLine() width = %d, want 20: %q", w, watchStrip(line))
	}
	if got := watchStrip(line); !strings.HasPrefix(got, "aviary watch · lsega") {
		t.Fatalf("headerLine() = %q, want the title cut at the width", got)
	}
}

func TestWatchBoardDeliveryTextReportsOfflineCheckAndStop(t *testing.T) {
	offline := false
	m := newWatchBoardTestModel(80, 10)
	check := "2026-12-16T11:59:30Z"
	checked, _ := time.Parse(time.RFC3339, check)
	clock := checked.Local().Format("15:04:05")
	m.status = watchStatus{Delivery: "webhook", WebhookOnline: &offline, LastCheck: check, Running: true}
	if got, want := m.deliveryText(), "webhook (offline) · checked "+clock; got != want {
		t.Fatalf("deliveryText() = %q, want %q", got, want)
	}

	m.status = watchStatus{Delivery: "poll", PollInterval: "1m", LastCheck: "not a time"}
	if got, want := m.deliveryText(), "stopped poll every 1m"; got != want {
		t.Fatalf("deliveryText() stopped = %q, want %q", got, want)
	}

	online := true
	m.status = watchStatus{Delivery: "webhook", WebhookOnline: &online, Running: true}
	if got := m.deliveryText(); got != "webhook" {
		t.Fatalf("deliveryText() online = %q, want webhook", got)
	}
}

func TestWatchBoardListRowShowsScheduleRunState(t *testing.T) {
	m := newWatchBoardTestModel(200, 10)
	it := watchItem{
		state:         watchScheduled,
		scheduleState: watchRunning,
		name:          "nightly",
		project:       "aviary",
		nextRun:       watchBoardTestAt(90 * time.Second),
		hasJob:        true,
		job:           watchJob{Title: "Nightly sweep", Summary: "Sweeping stale branches"},
	}
	row := watchStrip(m.listRow(it, false))
	for _, want := range []string{"Running", "aviary/nightly", "Sweeping stale branches", "next in 1m"} {
		if !strings.Contains(row, want) {
			t.Fatalf("listRow() = %q, want %q", row, want)
		}
	}
	if strings.Contains(row, "Scheduled") || strings.Contains(row, "Nightly sweep") {
		t.Fatalf("listRow() = %q, want the run state and summary instead of the schedule state and title", row)
	}

	it.project, it.hasJob = "", false
	row = watchStrip(m.listRow(it, false))
	if !strings.Contains(row, " nightly  Nightly sweep") {
		t.Fatalf("listRow() without a project or run = %q, want the bare name and title", row)
	}
}

func TestWatchBoardScheduledDetailPausedAndDismissed(t *testing.T) {
	m := newWatchBoardTestModel(200, 10)
	it := watchItem{state: watchScheduled, scheduleState: watchScheduled, disabled: true, nextRun: watchBoardTestAt(time.Hour), hasJob: true}
	it.job.LastRun = &struct {
		Result    string `json:"result"`
		Dismissed bool   `json:"dismissed"`
	}{Result: "failed", Dismissed: true}
	if got, want := m.itemDetail(it), "paused · last run failed (dismissed)"; got != want {
		t.Fatalf("itemDetail() = %q, want %q", got, want)
	}
	it.disabled, it.nextRun = false, ""
	if got, want := m.scheduledDetail(it), "last run failed (dismissed)"; got != want {
		t.Fatalf("scheduledDetail() with no next run = %q, want %q", got, want)
	}
}

func TestWatchBoardItemDetailWaitAndStale(t *testing.T) {
	m := newWatchBoardTestModel(200, 10)
	job := watchJob{Target: "o/r", Number: 3, Status: "waiting", WaitReason: "rate limited", WakeAt: watchBoardTestAt(5 * time.Minute), Stale: true}
	it := watchItem{state: watchPaused, job: job, hasJob: true}
	if got, want := m.itemDetail(it), "rate limited · wakes in 5m · stale"; got != want {
		t.Fatalf("itemDetail() = %q, want %q", got, want)
	}
	for name, wake := range map[string]string{
		"past":    watchBoardTestAt(-time.Minute),
		"invalid": "soon",
		"empty":   "",
	} {
		job.WakeAt = wake
		if got := m.waitDetail(job); got != "rate limited" {
			t.Fatalf("waitDetail() with a %s wake time = %q, want the reason alone", name, got)
		}
	}
}

func TestWatchBoardColumnEmptyAndScheduledCardState(t *testing.T) {
	m := newWatchBoardTestModel(80, 10)
	lines := m.boardColumn(watchColumn{state: watchDone}, false, 12, 10)
	if len(lines) != 2 || watchStrip(lines[0]) != "Done" || watchStrip(lines[1]) != "—" {
		t.Fatalf("boardColumn() with no items = %q, want the header and a dash", lines)
	}

	it := watchItem{state: watchScheduled, scheduleState: watchFailed, name: "nightly", hasJob: true, job: watchJob{Title: "Nightly"}}
	card := m.boardCard(it, false, 40)
	if got := watchStrip(card[0]); got != "nightly Nightly" {
		t.Fatalf("boardCard() first line = %q", got)
	}
	if got := watchStrip(card[1]); got != "Failed" {
		t.Fatalf("boardCard() second line = %q, want the schedule's run state", got)
	}
	it.nextRun = watchBoardTestAt(3 * time.Hour)
	if got := watchStrip(m.boardCard(it, false, 40)[1]); got != "Failed · next in 3h" {
		t.Fatalf("boardCard() second line = %q, want the run state then the next run", got)
	}
}

func TestWatchBoardFooterTranscriptStatusErrorAndMessage(t *testing.T) {
	m := newWatchBoardTestModel(200, 10)
	m.chat.open, m.chat.focus = true, watchFocusTranscript
	if got := watchStrip(m.footerLine()); !strings.HasPrefix(got, "↑↓ scroll · G follow") || !strings.HasSuffix(got, "? help · q quit") {
		t.Fatalf("footerLine() in the transcript = %q", got)
	}

	m.chat.open = false
	m.hasStatus, m.status.Error = true, "github unreachable"
	m.message = "retried o/r#1"
	if got := watchStrip(m.footerLine()); !strings.HasPrefix(got, "github unreachable") {
		t.Fatalf("footerLine() with a status error = %q", got)
	}

	m.status.Error = ""
	if got := watchStrip(m.footerLine()); !strings.HasPrefix(got, "retried o/r#1") {
		t.Fatalf("footerLine() with a message = %q", got)
	}
}

func TestWatchTruncateNonPositiveWidth(t *testing.T) {
	for _, width := range []int{0, -3} {
		if got := watchTruncate("aviary", width); got != "" {
			t.Fatalf("watchTruncate(%d) = %q, want empty", width, got)
		}
	}
}

func TestWatchUntil(t *testing.T) {
	for _, tc := range []struct {
		at   string
		want string
	}{
		{"tomorrow", "tomorrow"},
		{watchBoardTestAt(0), "now"},
		{watchBoardTestAt(-time.Hour), "now"},
		{watchBoardTestAt(42 * time.Second), "in 42s"},
		{watchBoardTestAt(14 * time.Minute), "in 14m"},
		{watchBoardTestAt(47 * time.Hour), "in 47h"},
		{watchBoardTestAt(72 * time.Hour), "in 3d"},
	} {
		if got := watchUntil(tc.at, watchBoardTestNow); got != tc.want {
			t.Errorf("watchUntil(%q) = %q, want %q", tc.at, got, tc.want)
		}
	}
}
