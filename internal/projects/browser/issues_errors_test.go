package browser

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// errorPage is a tab whose navigation fails, so the source's load error path
// can be exercised without a browser.
type errorPage struct {
	fakePage
	navigateErr error
}

func (p *errorPage) Navigate(string) error { return p.navigateErr }

// TestNewIssueSourceReportsTabErrors checks the page reader NewIssueSource
// wires to the browser hands back the browser's own error when no tab can be
// opened, rather than a nil page the reader would then drive.
func TestNewIssueSourceReportsTabErrors(t *testing.T) {
	source := NewIssueSource(&Browser{closed: true}, IssueSourceOptions{})
	page, err := source.pageFor("owner/repo")
	if err == nil || !strings.Contains(err.Error(), "browser is closed") {
		t.Fatalf("pageFor error %v, want the closed browser's error", err)
	}
	if page != nil {
		t.Fatalf("pageFor returned page %v alongside an error", page)
	}
	if _, err := source.ListIssues(context.Background(), "owner/repo"); err == nil || !strings.Contains(err.Error(), "browser is closed") {
		t.Fatalf("ListIssues error %v, want the closed browser's error", err)
	}
}

// TestIssueSourceRejectsUnparseableTargets checks a target that is not a
// target at all fails before any tab is opened.
func TestIssueSourceRejectsUnparseableTargets(t *testing.T) {
	opened := false
	source := newTestIssueSource(&fakePage{}, "", false, nil)
	source.pageFor = func(string) (Page, error) { opened = true; return &fakePage{}, nil }
	if _, err := source.ListIssues(context.Background(), "not a target"); err == nil {
		t.Fatal("ListIssues accepted an unparseable target")
	}
	if opened {
		t.Fatal("ListIssues opened a tab for an unparseable target")
	}
}

// TestIssueSourceStopsWhenCancelledBeforeReading checks a poll whose run is
// already shutting down reads no page at all.
func TestIssueSourceStopsWhenCancelledBeforeReading(t *testing.T) {
	page := &fakePage{results: []issueList{{Recognized: true}}}
	source := newTestIssueSource(page, "", false, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := source.ListIssues(ctx, "owner/repo"); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
	if len(page.navigated) != 0 || page.evals != 0 {
		t.Fatalf("navigated %v and evaluated %d time(s) after cancellation, want neither", page.navigated, page.evals)
	}
}

// TestIssueSourceReportsLoadErrors checks a navigation that fails is
// reported as a load error naming the page, not as an extraction failure the
// vision fallback would spend a screenshot on.
func TestIssueSourceReportsLoadErrors(t *testing.T) {
	cause := errors.New("net::ERR_INTERNET_DISCONNECTED")
	page := &errorPage{fakePage: fakePage{status: 200}, navigateErr: cause}
	source := newTestIssueSource(&fakePage{}, "", false, nil)
	source.pageFor = func(string) (Page, error) { return page, nil }
	_, err := source.ListIssues(context.Background(), "owner/repo")
	if !errors.Is(err, cause) {
		t.Fatalf("error %v, want it to wrap the navigation error", err)
	}
	if errors.Is(err, ErrExtraction) || !strings.Contains(err.Error(), "load issue list at https://github.com/owner/repo/issues") {
		t.Fatalf("error %q, want a load error naming the page", err)
	}
}

// TestIssueSourceReportsEvalErrors checks a page whose extractor cannot run
// is reported as a read error rather than an empty list.
func TestIssueSourceReportsEvalErrors(t *testing.T) {
	cause := errors.New("execution context was destroyed")
	page := &fakePage{evalErr: cause}
	source := newTestIssueSource(page, "", false, nil)
	issues, err := source.ListIssues(context.Background(), "owner/repo")
	if !errors.Is(err, cause) || errors.Is(err, ErrExtraction) {
		t.Fatalf("error %v, want the evaluation error and not an extraction failure", err)
	}
	if !strings.Contains(err.Error(), "read issue list at") || issues != nil {
		t.Fatalf("got issues %v and error %q, want no issues and a read error", issues, err)
	}
}

// TestIssueSourceVisionDeduplicatesRecoveredIssues checks an issue number the
// screenshot fallback reports twice is listed once.
func TestIssueSourceVisionDeduplicatesRecoveredIssues(t *testing.T) {
	clock := &visionClock{step: DefaultWatchInterval}
	vision, asks, _ := testVision(t, visionRunLimit, visionCooldown, clock, []int{7, 9, 7})
	page := &visionPage{result: issueList{}}
	source := newTestIssueSource(&fakePage{}, "", false, nil)
	source.pageFor = func(string) (Page, error) { return page, nil }
	source.vision = vision
	issues, err := source.ListIssues(context.Background(), "owner/repo")
	if err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	if *asks != 1 {
		t.Fatalf("vision asked %d time(s), want 1", *asks)
	}
	if len(issues) != 2 || issues[0].Number != 7 || issues[1].Number != 9 {
		t.Fatalf("got %+v, want issues 7 and 9 once each", issues)
	}
	for _, issue := range issues {
		if issue.Repository != "owner/repo" || issue.State != "open" {
			t.Fatalf("recovered issue %+v, want it in owner/repo and open", issue)
		}
	}
}

// TestIssueSourceVisionNeedsScreenshots checks a page that cannot take a
// screenshot is reported as the extraction failure it was, without asking the
// fallback.
func TestIssueSourceVisionNeedsScreenshots(t *testing.T) {
	clock := &visionClock{step: DefaultWatchInterval}
	vision, asks, _ := testVision(t, visionRunLimit, visionCooldown, clock, []int{7})
	page := &fakePage{results: []issueList{{}}}
	source := newTestIssueSource(page, "", false, nil)
	source.vision = vision
	if _, err := source.ListIssues(context.Background(), "owner/repo"); !errors.Is(err, ErrExtraction) {
		t.Fatalf("error %v, want an extraction failure", err)
	}
	if *asks != 0 {
		t.Fatalf("vision asked %d time(s) for a page with no screenshot, want 0", *asks)
	}
}

// TestHydrationStopsWhenCancelled checks hydration makes no request once the
// run is shutting down.
func TestHydrationStopsWhenCancelled(t *testing.T) {
	hydrator := &fakeIssueHydrator{body: "body"}
	hydration := NewHydration(hydrator, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	issues := []core.Issue{{Number: 1, Repository: "owner/repo"}}
	if err := hydration.hydrateIssues(ctx, "owner/repo", issues); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
	if len(hydrator.calls) != 0 {
		t.Fatalf("hydrated %v after cancellation, want nothing", hydrator.calls)
	}
	if _, ok := hydration.cachedHydration("owner/repo", "owner/repo#1"); ok {
		t.Fatal("a cancelled hydration was memoized")
	}
}

// TestZeroHydrationMemoizes checks a Hydration built without NewHydration
// still memoizes what it stores instead of panicking on its nil map.
func TestZeroHydrationMemoizes(t *testing.T) {
	var hydration Hydration
	stored := hydratedIssue{Title: "title", Body: "body", State: "open"}
	hydration.storeHydration("owner/repo", "owner/repo#1", stored)
	cached, ok := hydration.cachedHydration("owner/repo", "owner/repo#1")
	if !ok || cached.Title != stored.Title || cached.Body != stored.Body || cached.State != stored.State {
		t.Fatalf("cached %+v (found %v), want %+v", cached, ok, stored)
	}
}

// TestIssueSourceSettleDefaults checks a source with no settle budget of its
// own waits the default one.
func TestIssueSourceSettleDefaults(t *testing.T) {
	var source IssueSource
	if got := source.attempts(); got != defaultIssuesSettleAttempts {
		t.Errorf("attempts() = %d, want %d", got, defaultIssuesSettleAttempts)
	}
	if got := source.delay(); got != defaultIssuesSettleDelay {
		t.Errorf("delay() = %s, want %s", got, defaultIssuesSettleDelay)
	}
	source.settleAttempts, source.settleDelay = 2, time.Second
	if source.attempts() != 2 || source.delay() != time.Second {
		t.Errorf("attempts() = %d and delay() = %s, want the configured 2 and 1s", source.attempts(), source.delay())
	}
}

// TestIssueSourcePauseWaitsOnTheClock checks the real settle wait, without
// the sleep seam: it finishes once the delay has passed, and gives up at once
// when the run is cancelled.
func TestIssueSourcePauseWaitsOnTheClock(t *testing.T) {
	source := IssueSource{settleDelay: time.Millisecond}
	if !source.pause(context.Background()) {
		t.Fatal("pause reported a cancellation for a live run")
	}
	source.settleDelay = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if source.pause(ctx) {
		t.Fatal("pause reported a finished wait for a cancelled run")
	}
	if waited := time.Since(started); waited > time.Minute {
		t.Fatalf("pause waited %s for a cancelled run", waited)
	}
}
