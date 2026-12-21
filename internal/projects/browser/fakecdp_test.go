package browser

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp/remote"

	"github.com/lsegal/aviary/internal/browser/cdptest"
)

// fakeCDP is the shared fake DevTools endpoint plus the glue that connects a
// Browser to it.
type fakeCDP struct {
	*cdptest.Server
	t *testing.T
}

func newFakeCDP(t *testing.T) *fakeCDP {
	t.Helper()
	return &fakeCDP{Server: cdptest.New(t), t: t}
}

// setPages makes /json/list report ids as a headed browser's own windows.
func (f *fakeCDP) setPages(ids ...string) {
	tabs := make([]cdptest.Tab, 0, len(ids))
	for _, id := range ids {
		tabs = append(tabs, cdptest.Tab{ID: id, Type: "page"})
	}
	f.SetTabs(tabs...)
}

// browser returns a Browser connected to the fake endpoint, as Start would
// leave one connected to a launched browser.
func (f *fakeCDP) browser(headed bool) *Browser {
	ctx, cancel := context.WithCancel(context.Background())
	allocCtx, cancelAlloc := remote.NewAllocator(ctx, f.WSURL())
	f.t.Cleanup(func() {
		cancelAlloc()
		cancel()
	})
	return &Browser{
		ctx:         ctx,
		config:      Config{Headed: headed, Profile: f.t.TempDir()},
		cmd:         &process{Port: f.Port()},
		allocCtx:    allocCtx,
		cancelAlloc: cancelAlloc,
		tabs:        map[string]*Tab{},
		// The saved sign-in is not what these tests are about.
		restored: true,
	}
}

// shortTabOpenTimeout makes a tab that never finishes opening fail quickly.
func shortTabOpenTimeout(t *testing.T) {
	t.Helper()
	previous := tabOpenTimeout
	tabOpenTimeout = 200 * time.Millisecond
	t.Cleanup(func() { tabOpenTimeout = previous })
}

func TestNewTabOpensATabAndRecordsItsMainFrame(t *testing.T) {
	f := newFakeCDP(t)
	b := f.browser(false)
	tab, err := b.Tab("owner/repo")
	if err != nil {
		t.Fatalf("Tab: %v", err)
	}
	if tab.mainFrame != cdptest.FrameID {
		t.Fatalf("main frame %q, want the one the frame tree reported", tab.mainFrame)
	}
	if got := f.Attached(); len(got) != 1 || got[0] != cdptest.CreatedTargetID {
		t.Fatalf("attached to %v, want only the created target", got)
	}
}

func TestNewTabReportsAFrameTreeFailure(t *testing.T) {
	f := newFakeCDP(t)
	f.Fail("Page.getFrameTree", "frame tree unavailable")
	_, err := newTab(f.browser(false).allocCtx)
	if err == nil || !strings.Contains(err.Error(), "frame tree unavailable") {
		t.Fatalf("newTab: %v, want the frame-tree failure", err)
	}
}

func TestNewTabGivesUpOnABrowserThatNeverAnswers(t *testing.T) {
	shortTabOpenTimeout(t)
	f := newFakeCDP(t)
	f.Hang("Page.getFrameTree")
	started := time.Now()
	_, err := newTab(f.browser(false).allocCtx)
	if err == nil || !strings.Contains(err.Error(), "did not open a tab within") {
		t.Fatalf("newTab: %v, want the tab-open timeout", err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("newTab took %s, want it to give up at the tab-open timeout", elapsed)
	}
}

// TestHeadedBrowserAdoptsItsOwnWindow is issue #412: the first tab of a
// headed browser is the window Chrome opened, not a second one.
func TestHeadedBrowserAdoptsItsOwnWindow(t *testing.T) {
	f := newFakeCDP(t)
	f.setPages("window")
	b := f.browser(true)
	if _, err := b.Tab("owner/repo"); err != nil {
		t.Fatalf("Tab: %v", err)
	}
	if f.Called("Target.createTarget") {
		t.Fatal("a headed browser created a tab instead of adopting its window")
	}
	if got := f.Attached(); len(got) != 1 || got[0] != "window" {
		t.Fatalf("attached to %v, want the browser's own window", got)
	}
}

func TestHeadedBrowserFallsBackToANewTabWhenItsWindowWillNotAttach(t *testing.T) {
	f := newFakeCDP(t)
	f.setPages("window")
	f.Fail("Page.getFrameTree", "window is gone")
	b := f.browser(true)
	if _, err := b.openTab(); err == nil {
		t.Fatal("openTab succeeded although neither tab could be opened")
	}
	if !f.Called("Target.createTarget") {
		t.Fatal("a window that would not attach did not fall back to a new tab")
	}
}

// TestTabForResumesARetiredPageAndRetiresAStalledTab checks a tab reopened
// under a retired name starts at the old page, and that its stalling drops it
// so the next read opens a fresh one.
func TestTabForResumesARetiredPageAndRetiresAStalledTab(t *testing.T) {
	const page = "https://github.com/owner/repo/issues/7"
	f := newFakeCDP(t)
	b := f.browser(false)
	b.resume = map[string]string{"owner/repo": page}
	tab, err := b.Tab("owner/repo")
	if err != nil {
		t.Fatalf("Tab: %v", err)
	}
	if got := tab.resumeTarget(); got != page {
		t.Fatalf("resume target %q, want %q", got, page)
	}
	if _, ok := b.resume["owner/repo"]; ok {
		t.Fatal("the resumed page was left to be resumed again")
	}

	tab.stall()
	if _, ok := b.tabs["owner/repo"]; ok {
		t.Fatal("a stalled tab was kept")
	}
	if got := b.resume["owner/repo"]; got != page {
		t.Fatalf("stalled tab's page %q was not kept to resume, want %q", got, page)
	}
}

func TestScreenshotCapturesThePage(t *testing.T) {
	f := newFakeCDP(t)
	tab, err := newTab(f.browser(false).allocCtx)
	if err != nil {
		t.Fatalf("newTab: %v", err)
	}
	defer tab.close()
	image, err := tab.Screenshot()
	if err != nil {
		t.Fatalf("Screenshot: %v", err)
	}
	if string(image) != cdptest.Screenshot {
		t.Fatalf("Screenshot = %q, want %q", image, cdptest.Screenshot)
	}
}

// TestRunRetiresATabWhoseCommandNeverReturns is issue #472: a command that
// outlives its deadline while the run is healthy retires the tab.
func TestRunRetiresATabWhoseCommandNeverReturns(t *testing.T) {
	f := newFakeCDP(t)
	f.Hang("Page.captureScreenshot")
	tab, err := newTab(f.browser(false).allocCtx)
	if err != nil {
		t.Fatalf("newTab: %v", err)
	}
	defer tab.close()
	tab.timeout = 100 * time.Millisecond
	stalled := make(chan struct{}, 1)
	tab.watchStalls(func() { stalled <- struct{}{} })
	_, err = tab.Screenshot()
	if err == nil || !strings.Contains(err.Error(), "did not respond within") {
		t.Fatalf("Screenshot: %v, want the command timeout reported", err)
	}
	if errors.Is(err, errTabConnectionLost) {
		t.Fatal("a slow command was reported as a lost connection")
	}
	select {
	case <-stalled:
	default:
		t.Fatal("the tab whose command never returned was not retired")
	}
}
