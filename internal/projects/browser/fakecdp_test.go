package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp/remote"
	"github.com/gorilla/websocket"
)

// fakeCDP is a stand-in for a browser's DevTools endpoint that speaks just
// enough of the protocol for chromedp to open, attach to, and drive a tab. A
// method can be made to fail or to never answer, so the error and timeout
// paths of a tab are reachable without a real browser.
type fakeCDP struct {
	t      *testing.T
	server *httptest.Server
	// pages is what /json/list reports, as a headed browser's own window.
	pages []string

	mu       sync.Mutex
	fail     map[string]string
	hang     map[string]bool
	methods  []string
	attached []string
}

func newFakeCDP(t *testing.T) *fakeCDP {
	t.Helper()
	f := &fakeCDP{t: t, fail: map[string]string{}, hang: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, _ *http.Request) {
		targets := []map[string]string{}
		for _, id := range f.pages {
			targets = append(targets, map[string]string{"id": id, "type": "page"})
		}
		_ = json.NewEncoder(w).Encode(targets)
	})
	mux.HandleFunc("/devtools/browser/fake", f.serve)
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

// failMethod makes every call of method answer with a protocol error.
func (f *fakeCDP) failMethod(method, message string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[method] = message
}

// hangMethod makes every call of method go unanswered.
func (f *fakeCDP) hangMethod(method string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hang[method] = true
}

// called reports whether method was sent to the browser.
func (f *fakeCDP) called(method string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.methods {
		if m == method {
			return true
		}
	}
	return false
}

// attachedTargets lists the targets chromedp attached to, in order.
func (f *fakeCDP) attachedTargets() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.attached...)
}

func (f *fakeCDP) port() int {
	return f.server.Listener.Addr().(*net.TCPAddr).Port
}

func (f *fakeCDP) wsURL() string {
	return "ws" + strings.TrimPrefix(f.server.URL, "http") + "/devtools/browser/fake"
}

// browser returns a Browser connected to the fake endpoint, as Start would
// leave one connected to a launched browser.
func (f *fakeCDP) browser(headed bool) *Browser {
	ctx, cancel := context.WithCancel(context.Background())
	allocCtx, cancelAlloc := remote.NewAllocator(ctx, f.wsURL())
	f.t.Cleanup(func() {
		cancelAlloc()
		cancel()
	})
	return &Browser{
		ctx:         ctx,
		config:      Config{Headed: headed, Profile: f.t.TempDir()},
		cmd:         &process{Port: f.port()},
		allocCtx:    allocCtx,
		cancelAlloc: cancelAlloc,
		tabs:        map[string]*Tab{},
		// The saved sign-in is not what these tests are about.
		restored: true,
	}
}

type cdpMessage struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	SessionID string          `json:"sessionId,omitempty"`
}

func (f *fakeCDP) serve(w http.ResponseWriter, r *http.Request) {
	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	var writeMu sync.Mutex
	for {
		var msg cdpMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		reply, ok := f.answer(msg)
		if !ok {
			continue
		}
		writeMu.Lock()
		err := conn.WriteJSON(reply)
		writeMu.Unlock()
		if err != nil {
			return
		}
	}
}

// answer builds the reply to one command, or reports that it goes unanswered.
func (f *fakeCDP) answer(msg cdpMessage) (map[string]any, bool) {
	f.mu.Lock()
	f.methods = append(f.methods, msg.Method)
	failure, failing := f.fail[msg.Method]
	hanging := f.hang[msg.Method]
	if msg.Method == "Target.attachToTarget" {
		var params struct {
			TargetID string `json:"targetId"`
		}
		_ = json.Unmarshal(msg.Params, &params)
		f.attached = append(f.attached, params.TargetID)
	}
	f.mu.Unlock()
	if hanging {
		return nil, false
	}
	reply := map[string]any{"id": msg.ID}
	if msg.SessionID != "" {
		reply["sessionId"] = msg.SessionID
	}
	if failing {
		reply["error"] = map[string]any{"code": -32000, "message": failure}
		return reply, true
	}
	var result any = map[string]any{}
	switch msg.Method {
	case "Target.createTarget":
		result = map[string]any{"targetId": "created"}
	case "Target.attachToTarget":
		result = map[string]any{"sessionId": "session"}
	case "Runtime.evaluate":
		result = map[string]any{"result": map[string]any{"type": "object", "className": "Window"}}
	case "Page.getFrameTree":
		result = map[string]any{"frameTree": map[string]any{"frame": map[string]any{
			"id": "main", "loaderId": "loader", "url": "about:blank",
			"domainAndRegistry": "", "securityOrigin": "", "mimeType": "text/html",
			"secureContextType": "Secure", "crossOriginIsolatedContextType": "NotIsolated",
			"gatedAPIFeatures": []string{},
		}}}
	case "DOM.getDocument":
		result = map[string]any{"root": map[string]any{
			"nodeId": 1, "backendNodeId": 1, "nodeType": 9, "nodeName": "#document",
			"localName": "", "nodeValue": "",
		}}
	case "Page.captureScreenshot":
		result = map[string]any{"data": base64.StdEncoding.EncodeToString(fakeScreenshot)}
	}
	reply["result"] = result
	return reply, true
}

// fakeScreenshot is the image the fake browser captures.
var fakeScreenshot = []byte("\x89PNG fake screenshot")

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
	if tab.mainFrame != "main" {
		t.Fatalf("main frame %q, want the one the frame tree reported", tab.mainFrame)
	}
	if got := f.attachedTargets(); len(got) != 1 || got[0] != "created" {
		t.Fatalf("attached to %v, want only the created target", got)
	}
}

func TestNewTabReportsAFrameTreeFailure(t *testing.T) {
	f := newFakeCDP(t)
	f.failMethod("Page.getFrameTree", "frame tree unavailable")
	_, err := newTab(f.browser(false).allocCtx)
	if err == nil || !strings.Contains(err.Error(), "frame tree unavailable") {
		t.Fatalf("newTab: %v, want the frame-tree failure", err)
	}
}

func TestNewTabGivesUpOnABrowserThatNeverAnswers(t *testing.T) {
	shortTabOpenTimeout(t)
	f := newFakeCDP(t)
	f.hangMethod("Page.getFrameTree")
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
	f.pages = []string{"window"}
	b := f.browser(true)
	if _, err := b.Tab("owner/repo"); err != nil {
		t.Fatalf("Tab: %v", err)
	}
	if f.called("Target.createTarget") {
		t.Fatal("a headed browser created a tab instead of adopting its window")
	}
	if got := f.attachedTargets(); len(got) != 1 || got[0] != "window" {
		t.Fatalf("attached to %v, want the browser's own window", got)
	}
}

func TestHeadedBrowserFallsBackToANewTabWhenItsWindowWillNotAttach(t *testing.T) {
	f := newFakeCDP(t)
	f.pages = []string{"window"}
	f.failMethod("Page.getFrameTree", "window is gone")
	b := f.browser(true)
	if _, err := b.openTab(); err == nil {
		t.Fatal("openTab succeeded although neither tab could be opened")
	}
	if !f.called("Target.createTarget") {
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
	if string(image) != string(fakeScreenshot) {
		t.Fatalf("Screenshot = %q, want %q", image, fakeScreenshot)
	}
}

// TestRunRetiresATabWhoseCommandNeverReturns is issue #472: a command that
// outlives its deadline while the run is healthy retires the tab.
func TestRunRetiresATabWhoseCommandNeverReturns(t *testing.T) {
	f := newFakeCDP(t)
	f.hangMethod("Page.captureScreenshot")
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
