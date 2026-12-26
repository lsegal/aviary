package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newManagerOnFakeTab returns a Manager whose DevTools endpoint is a fake
// HTTP server reporting f's WebSocket URL, so tab actions attach to f.
func newManagerOnFakeTab(t *testing.T, f *fakeCDP) *Manager {
	t.Helper()
	srv := newFakeCDPServer(t, fakeCDPOptions{WebSocketURL: f.WSURL()})
	m := NewManager("", srv.port(t), t.TempDir(), false)
	t.Cleanup(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, s := range m.sessions {
			s.Detach()
		}
	})
	return m
}

func managerTestCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// freeTCPPort returns a local port nothing listens on.
func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

func TestManagerEvalJSAttachesOnceAndReturnsTheResult(t *testing.T) {
	f := newFakeCDP(t, nil)
	f.onEvaluate(func(string) map[string]any {
		return map[string]any{"type": "string", "value": "42"}
	})
	m := newManagerOnFakeTab(t, f)
	ctx := managerTestCtx(t)

	got, err := m.EvalJS(ctx, "tab-1", "6*7")
	require.NoError(t, err)
	assert.Equal(t, "42", got)

	got, err = m.EvalJS(ctx, "tab-1", "6*7")
	require.NoError(t, err)
	assert.Equal(t, "42", got)

	assert.Len(t, f.ParamsOf("Target.attachToTarget"), 1, "the tab's session is cached between calls")
	assert.Contains(t, evaluatedExpressions(t, f), "6*7")
	m.mu.Lock()
	_, cached := m.sessions["tab-1"]
	m.mu.Unlock()
	assert.True(t, cached)
}

func TestManagerEvalJSReportsAScriptError(t *testing.T) {
	f := newFakeCDP(t, map[string]string{"Runtime.evaluate": "boom"})
	m := newManagerOnFakeTab(t, f)

	got, err := m.EvalJS(managerTestCtx(t), "tab-1", "throw 1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
	assert.Empty(t, got)
}

func TestManagerClickRunsInTheTab(t *testing.T) {
	result := "clicked"
	f := newFakeCDP(t, nil)
	f.onEvaluate(func(string) map[string]any {
		return map[string]any{"type": "string", "value": result}
	})
	m := newManagerOnFakeTab(t, f)
	ctx := managerTestCtx(t)

	require.NoError(t, m.Click(ctx, "tab-1", "#go"))

	result = "not_found"
	err := m.Click(ctx, "tab-1", "#missing")
	assert.EqualError(t, err, `no visible element matched selector "#missing"`)
}

func TestManagerResizeSetsTheWindowBounds(t *testing.T) {
	f := newFakeCDP(t, nil)
	m := newManagerOnFakeTab(t, f)

	require.NoError(t, m.Resize(managerTestCtx(t), "tab-1", 1024, 768))

	calls := f.ParamsOf("Browser.setWindowBounds")
	require.Len(t, calls, 1)
	var p struct {
		WindowID int `json:"windowId"`
		Bounds   struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"bounds"`
	}
	require.NoError(t, json.Unmarshal(calls[0], &p))
	assert.Equal(t, 7, p.WindowID)
	assert.Equal(t, 1024, p.Bounds.Width)
	assert.Equal(t, 768, p.Bounds.Height)
}

func TestManagerScreenshotReportsACaptureFailure(t *testing.T) {
	f := newFakeCDP(t, map[string]string{
		"Page.getLayoutMetrics":  "no layout",
		"Page.captureScreenshot": "no capture",
	})
	m := newManagerOnFakeTab(t, f)

	buf, err := m.Screenshot(managerTestCtx(t), "tab-1")
	require.Error(t, err)
	assert.Nil(t, buf)
}

func TestManagerTabActionReportsAnAttachFailure(t *testing.T) {
	f := newFakeCDP(t, map[string]string{"Target.attachToTarget": "No target with given id found"})
	m := newManagerOnFakeTab(t, f)

	err := m.Click(managerTestCtx(t), "tab-missing", "#go")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attaching to tab tab-missing")
	m.mu.Lock()
	_, cached := m.sessions["tab-missing"]
	m.mu.Unlock()
	assert.False(t, cached, "a failed attach is not cached")
}

// TestManagerTabActionsUseTheCachedSession runs each action on a session
// whose contexts are already cancelled: the action must reach that session
// (and fail on it) instead of attaching to the tab again.
func TestManagerTabActionsUseTheCachedSession(t *testing.T) {
	actions := map[string]func(*Manager, context.Context) error{
		"Type": func(m *Manager, ctx context.Context) error { return m.Type(ctx, "tab-1", "#q", "hi") },
		"Fill": func(m *Manager, ctx context.Context) error { return m.Fill(ctx, "tab-1", "#q", "hi") },
		"WaitVisible": func(m *Manager, ctx context.Context) error {
			return m.WaitVisible(ctx, "tab-1", "#q", time.Second)
		},
		"Screenshot": func(m *Manager, ctx context.Context) error {
			_, err := m.Screenshot(ctx, "tab-1")
			return err
		},
	}
	for name, action := range actions {
		t.Run(name, func(t *testing.T) {
			f := newFakeCDP(t, nil)
			m := newManagerOnFakeTab(t, f)
			s := makeTestSession()
			m.sessions["tab-1"] = s

			err := action(m, managerTestCtx(t))
			require.Error(t, err)
			assert.Empty(t, f.ParamsOf("Target.attachToTarget"))
			assert.Same(t, s, m.sessions["tab-1"])
		})
	}
}

func TestManagerTabActionsWrapChromeNotRunning(t *testing.T) {
	m := NewManager("", freeTCPPort(t), t.TempDir(), false)
	ctx := cancelledCtx()
	errs := map[string]error{
		"Click":  m.Click(ctx, "tab-1", "#go"),
		"Resize": m.Resize(ctx, "tab-1", 10, 10),
	}
	_, errs["EvalJS"] = m.EvalJS(ctx, "tab-1", "1")
	for name, err := range errs {
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "chrome not running", name)
		assert.ErrorIs(t, err, context.Canceled, name)
	}
}

func TestManagerOpenReportsATabCreationFailure(t *testing.T) {
	// An empty /json/new response has no tab ID, which createTab rejects.
	srv := newFakeCDPServer(t, fakeCDPOptions{})
	m := NewManager("", srv.port(t), t.TempDir(), false, false)

	id, err := m.Open(managerTestCtx(t), "https://example.com/")
	require.Error(t, err)
	assert.Empty(t, id)
	assert.Equal(t, 1, srv.NewTabCalls())
}

func TestManagerOpenReusesATabTheNewTabRedirectedTo(t *testing.T) {
	srv := newFakeCDPServer(t, fakeCDPOptions{
		Tabs: []ChromeTab{
			{ID: "new", Type: "page", URL: "https://example.com/landing"},
			{ID: "old", Type: "page", URL: "https://example.com/landing"},
		},
		NewTab: ChromeTab{ID: "new", Type: "page", URL: "https://example.com/start"},
	})
	m := NewManager("", srv.port(t), t.TempDir(), false)

	id, err := m.Open(managerTestCtx(t), "https://example.com/start")
	require.NoError(t, err)
	assert.Equal(t, "old", id)
	assert.Equal(t, 1, srv.NewTabCalls())
	assert.Equal(t, []string{"new"}, srv.ClosedTabs(), "the duplicate tab is closed")
}

func TestNormalizeBrowserURL(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", "   ", ""},
		{"lowercases scheme and host", " HTTP://Example.COM/Path ", "http://example.com/Path"},
		{"drops default http port", "http://example.com:80", "http://example.com/"},
		{"drops default https port", "https://example.com:443/a?b=1", "https://example.com/a?b=1"},
		{"keeps other ports", "http://example.com:8080", "http://example.com:8080/"},
		{"no scheme", "example.com/path", "example.com/path"},
		{"invalid URL is returned trimmed", " http://[::1 ", "http://[::1"},
		{"invalid escape is returned trimmed", "%zz", "%zz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, normalizeBrowserURL(tt.in))
		})
	}
	assert.True(t, urlsEquivalent("HTTPS://Example.com:443", "https://example.com/"))
	assert.False(t, urlsEquivalent("https://example.com/a", "https://example.com/b"))
}

// stubLaunch replaces Chrome launching for one test, recording the headless
// mode of each launch.
func stubLaunch(t *testing.T, headless bool, wait func(context.Context, string) (string, error)) *[]bool {
	t.Helper()
	oldLaunch, oldHeadless, oldWait := launchChromeWithModeFn, shouldLaunchHeadlessFn, waitForChromeFn
	t.Cleanup(func() {
		launchChromeWithModeFn, shouldLaunchHeadlessFn, waitForChromeFn = oldLaunch, oldHeadless, oldWait
	})
	var modes []bool
	launchChromeWithModeFn = func(_ *Manager, h bool) error {
		modes = append(modes, h)
		return nil
	}
	shouldLaunchHeadlessFn = func(*Manager) bool { return headless }
	waitForChromeFn = wait
	return &modes
}

func TestEnsureChromeReturnsAHeadlessLaunchFailureWithoutRetrying(t *testing.T) {
	launchErr := errors.New("never became ready")
	modes := stubLaunch(t, true, func(context.Context, string) (string, error) { return "", launchErr })
	m := NewManager("", freeTCPPort(t), t.TempDir(), true)

	_, err := m.ensureChrome(managerTestCtx(t))
	assert.ErrorIs(t, err, launchErr)
	assert.Equal(t, []bool{true}, *modes)
}

func TestEnsureChromeUsesABrowserThatCameUpAfterAHeadedLaunchTimedOut(t *testing.T) {
	var versionCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The two readiness checks before launching find nothing; the browser
		// is up by the time the launch wait gives up.
		if r.URL.Path != "/json/version" || versionCalls.Add(1) <= 2 {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(versionInfo{WebSocketDebuggerURL: fakeCDPWebSocketURL}) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	modes := stubLaunch(t, false, func(context.Context, string) (string, error) {
		return "", context.DeadlineExceeded
	})
	m := NewManager("", parseCDPPort(t, srv.URL), t.TempDir(), false)

	wsURL, err := m.ensureChrome(managerTestCtx(t))
	require.NoError(t, err)
	assert.Equal(t, fakeCDPWebSocketURL, wsURL)
	assert.Equal(t, []bool{false}, *modes, "no headless retry once the browser answers")
}

// newScriptedCDPServer starts a fake DevTools endpoint whose /json/version
// answers come from version, called with the 1-based call number, and whose
// other paths go to rest.
func newScriptedCDPServer(t *testing.T, version func(call int32) bool, rest http.HandlerFunc) int {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/version" {
			rest(w, r)
			return
		}
		if !version(calls.Add(1)) {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(versionInfo{WebSocketDebuggerURL: fakeCDPWebSocketURL}) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return parseCDPPort(t, srv.URL)
}

func TestManagerOpenCreatesATabWhenTheTabListFails(t *testing.T) {
	var newTabs atomic.Int32
	port := newScriptedCDPServer(t, func(int32) bool { return true }, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/json/list":
			http.Error(w, "boom", http.StatusInternalServerError)
		case r.Method == http.MethodPut && r.URL.Path == "/json/new":
			newTabs.Add(1)
			json.NewEncoder(w).Encode(ChromeTab{ID: "fresh", Type: "page", URL: "https://example.com/"}) //nolint:errcheck
		default:
			http.NotFound(w, r)
		}
	})
	m := NewManager("", port, t.TempDir(), false)

	_, err := m.Tabs()
	require.Error(t, err, "the tab list is unavailable")

	id, err := m.Open(managerTestCtx(t), "https://example.com/")
	require.NoError(t, err)
	assert.Equal(t, "fresh", id, "with no tab list to reuse from, Open keeps the new tab")
	assert.Equal(t, int32(1), newTabs.Load())
}

func TestManagerOpenReusesTheRedirectTargetWhenClosingTheDuplicateFails(t *testing.T) {
	var closeCalls atomic.Int32
	tabs := []ChromeTab{
		{ID: "new", Type: "page", URL: "https://example.com/landing"},
		{ID: "old", Type: "page", URL: "https://example.com/landing"},
	}
	var listCalls atomic.Int32
	port := newScriptedCDPServer(t, func(int32) bool { return true }, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/json/list":
			if listCalls.Add(1) == 1 {
				// Before the new tab exists nothing matches the requested URL.
				json.NewEncoder(w).Encode([]ChromeTab{}) //nolint:errcheck
				return
			}
			json.NewEncoder(w).Encode(tabs) //nolint:errcheck
		case r.Method == http.MethodPut && r.URL.Path == "/json/new":
			json.NewEncoder(w).Encode(ChromeTab{ID: "new", Type: "page", URL: "https://example.com/start"}) //nolint:errcheck
		case r.URL.Path == "/json/close/new":
			closeCalls.Add(1)
			// Drop the connection so the close request itself fails.
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close() //nolint:errcheck
			}
		default:
			http.NotFound(w, r)
		}
	})
	m := NewManager("", port, t.TempDir(), false)
	m.sessions["new"] = nil

	require.Error(t, m.CloseTab("new"), "closing the duplicate tab fails")
	_, cached := m.sessions["new"]
	assert.True(t, cached, "a failed close keeps the cached session")
	closesBefore := closeCalls.Load()

	id, err := m.Open(managerTestCtx(t), "https://example.com/start")
	require.NoError(t, err, "a failed duplicate close does not fail Open")
	assert.Equal(t, "old", id)
	assert.Greater(t, closeCalls.Load(), closesBefore, "Open tried to close the duplicate tab")
}

func TestEnsureChromeUsesABrowserThatCameUpWhileWaitingForTheLaunchLock(t *testing.T) {
	modes := stubLaunch(t, false, func(context.Context, string) (string, error) {
		return "", errors.New("must not launch")
	})
	port := newScriptedCDPServer(t, func(call int32) bool { return call > 1 }, http.NotFound)
	m := NewManager("", port, t.TempDir(), false)
	m.setBorrowed("http://127.0.0.1:1")

	wsURL, err := m.ensureChrome(managerTestCtx(t))
	require.NoError(t, err)
	assert.Equal(t, fakeCDPWebSocketURL, wsURL)
	assert.Empty(t, *modes, "no launch once the browser answers")
	assert.Equal(t, DebugURL(port), m.debugURL(), "the port's browser replaces a stale borrowed one")
}

func TestEnsureChromeStopsBeforeLaunchingWhenTheContextEnds(t *testing.T) {
	modes := stubLaunch(t, false, func(context.Context, string) (string, error) {
		return "", errors.New("must not launch")
	})
	ctx, cancel := context.WithCancel(managerTestCtx(t))
	defer cancel()
	port := newScriptedCDPServer(t, func(call int32) bool {
		if call == 2 {
			// The context ends during the locked recheck, before any launch.
			cancel()
		}
		return false
	}, http.NotFound)
	m := NewManager("", port, t.TempDir(), false)

	_, err := m.ensureChrome(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, *modes, "a canceled context never launches Chrome")
}
