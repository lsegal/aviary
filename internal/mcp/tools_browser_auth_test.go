package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/browser"
	"github.com/lsegal/aviary/internal/browser/cdptest"
	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/store"
)

// ── Fake Chrome DevTools endpoint ────────────────────────────────────────────

// baCDP is the shared fake DevTools endpoint with the page behavior the
// browser tools need: an execution context on Runtime.enable, a document
// holding one input, element geometry, navigation events and scripted
// evaluation results.
type baCDP struct {
	*cdptest.Server

	mu         sync.Mutex
	evalFn     func(expr string) (any, error)
	failAttach map[string]bool // tab IDs whose attach fails
}

func baNewCDP(t *testing.T) *baCDP {
	t.Helper()
	f := &baCDP{Server: cdptest.New(t), failAttach: map[string]bool{}}
	f.Handle("Target.attachToTarget", func(r *cdptest.Request) (any, error) {
		var p struct {
			TargetID string `json:"targetId"`
		}
		_ = r.Decode(&p)
		f.mu.Lock()
		bad := f.failAttach[p.TargetID]
		f.mu.Unlock()
		if bad {
			return nil, &cdptest.Error{Code: -32602, Message: "No target with given id found"}
		}
		return r.Default(), nil
	})
	f.Handle("Runtime.enable", func(r *cdptest.Request) (any, error) {
		r.EventAfter("Runtime.executionContextCreated", map[string]any{
			"context": map[string]any{
				"id": 1, "origin": "", "name": "", "uniqueId": "u1",
				"auxData": map[string]any{"frameId": cdptest.FrameID, "isDefault": true, "type": "default"},
			},
		})
		return map[string]any{}, nil
	})
	f.Handle("Runtime.evaluate", f.evaluate)
	f.Handle("DOM.getDocument", func(*cdptest.Request) (any, error) {
		return cdptest.Document(map[string]any{
			"nodeId": 2, "parentId": 1, "backendNodeId": 2, "nodeType": 1, "nodeName": "INPUT",
			"localName": "input", "nodeValue": "", "attributes": []string{"id", "q"},
		}), nil
	})
	f.Handle("DOM.querySelector", func(*cdptest.Request) (any, error) {
		return map[string]any{"nodeId": 2}, nil
	})
	f.Handle("DOM.getBoxModel", func(*cdptest.Request) (any, error) {
		quad := []float64{0, 0, 10, 0, 10, 10, 0, 10}
		return map[string]any{"model": map[string]any{
			"content": quad, "padding": quad, "border": quad, "margin": quad, "width": 10, "height": 10,
		}}, nil
	})
	f.Handle("DOM.resolveNode", func(*cdptest.Request) (any, error) {
		return map[string]any{"object": map[string]any{"type": "object", "objectId": "node-2"}}, nil
	})
	f.Handle("Runtime.callFunctionOn", func(r *cdptest.Request) (any, error) {
		var p struct {
			FunctionDeclaration string `json:"functionDeclaration"`
			Arguments           []struct {
				Value json.RawMessage `json:"value"`
			} `json:"arguments"`
		}
		_ = r.Decode(&p)
		if len(p.Arguments) > 0 {
			return map[string]any{"result": map[string]any{"type": "string", "value": p.Arguments[len(p.Arguments)-1].Value}}, nil
		}
		// chromedp's Clear runs its clear.js, which returns the emptied value.
		if strings.HasPrefix(p.FunctionDeclaration, "function clear(") {
			return map[string]any{"result": map[string]any{"type": "string", "value": ""}}, nil
		}
		return map[string]any{"result": map[string]any{"type": "boolean", "value": true}}, nil
	})
	f.Handle("Page.navigate", func(r *cdptest.Request) (any, error) {
		var p struct {
			URL string `json:"url"`
		}
		_ = r.Decode(&p)
		if strings.Contains(p.URL, "unreachable") {
			return map[string]any{"frameId": cdptest.FrameID, "loaderId": "L2", "errorText": "net::ERR_NAME_NOT_RESOLVED"}, nil
		}
		r.Event("Page.lifecycleEvent", map[string]any{"frameId": cdptest.FrameID, "loaderId": "L2", "name": "init", "timestamp": 1})
		r.EventAfter("Page.loadEventFired", map[string]any{"timestamp": 2})
		return map[string]any{"frameId": cdptest.FrameID, "loaderId": "L2"}, nil
	})
	return f
}

// evaluate answers Runtime.evaluate: chromedp's own "self" probe gets the
// window, and anything else evalFn's value, or "ok" without one.
func (f *baCDP) evaluate(r *cdptest.Request) (any, error) {
	var p struct {
		Expression string `json:"expression"`
	}
	_ = r.Decode(&p)
	if p.Expression == "self" {
		return r.Default(), nil
	}
	f.mu.Lock()
	fn := f.evalFn
	f.mu.Unlock()
	var val any = "ok"
	if fn != nil {
		var err error
		if val, err = fn(p.Expression); err != nil {
			return nil, err
		}
	}
	raw, _ := json.Marshal(val)
	typ := "object"
	if _, isStr := val.(string); isStr {
		typ = "string"
	}
	return map[string]any{"result": map[string]any{"type": typ, "value": json.RawMessage(raw)}}, nil
}

// setEval makes Runtime.evaluate answer with fn's value for an expression.
func (f *baCDP) setEval(fn func(expr string) (any, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.evalFn = fn
}

// failAttachTo makes attaching to tab id fail.
func (f *baCDP) failAttachTo(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAttach[id] = true
}

// baParams decodes the params of every call of method into a T.
func baParams[T any](f *baCDP, method string) []T {
	var out []T
	for _, raw := range f.ParamsOf(method) {
		var v T
		_ = json.Unmarshal(raw, &v)
		out = append(out, v)
	}
	return out
}

// exprs lists the page expressions evaluated, excluding chromedp's own probe.
func (f *baCDP) exprs() []string {
	var out []string
	for _, p := range baParams[struct{ Expression string }](f, "Runtime.evaluate") {
		if p.Expression != "self" {
			out = append(out, p.Expression)
		}
	}
	return out
}

// navigated lists the URLs Page.navigate was sent.
func (f *baCDP) navigated() []string {
	var out []string
	for _, p := range baParams[struct{ URL string }](f, "Page.navigate") {
		out = append(out, p.URL)
	}
	return out
}

// bounds lists the window sizes Browser.setWindowBounds was sent.
func (f *baCDP) bounds() [][2]int64 {
	var out [][2]int64
	type size struct{ Width, Height int64 }
	for _, p := range baParams[struct{ Bounds size }](f, "Browser.setWindowBounds") {
		out = append(out, [2]int64{p.Bounds.Width, p.Bounds.Height})
	}
	return out
}

// keys lists the text of each key event dispatched.
func (f *baCDP) keys() []string {
	var out []string
	for _, p := range baParams[struct{ Text string }](f, "Input.dispatchKeyEvent") {
		if p.Text != "" {
			out = append(out, p.Text)
		}
	}
	return out
}

// setValues lists the last argument of each Runtime.callFunctionOn, the value
// chromedp sets on an element.
func (f *baCDP) setValues() []string {
	var out []string
	type arg struct{ Value any }
	for _, p := range baParams[struct{ Arguments []arg }](f, "Runtime.callFunctionOn") {
		if len(p.Arguments) > 0 {
			out = append(out, fmt.Sprint(p.Arguments[len(p.Arguments)-1].Value))
		}
	}
	return out
}

// baSetupBrowser wires a browser manager pointed at a fresh fake DevTools
// endpoint into the global deps and returns an in-process dispatcher.
func baSetupBrowser(t *testing.T) (*Dispatcher, *baCDP) {
	t.Helper()
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	f := baNewCDP(t)
	useInProcessDispatch(t, &Deps{Browser: browser.NewManager("", f.Port(), t.TempDir(), true)})
	return NewDispatcher("https://localhost:16677", ""), f
}

// baDeadPort returns a loopback port nothing listens on.
func baDeadPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	p := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return p
}

func baCallErr(t *testing.T, d *Dispatcher, tool string, args map[string]any) string {
	t.Helper()
	out, err := d.CallTool(context.Background(), tool, args)
	if err != nil {
		return err.Error()
	}
	return out
}

// ── Browser tool tests ───────────────────────────────────────────────────────

func TestBrowserAuthOpenReusesTabAndCloseRemovesIt(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.SetTabs(cdptest.Tab{ID: "existing", Type: "page", URL: "https://example.com/"})

	out, err := d.CallTool(context.Background(), "browser_tabs", nil)
	require.NoError(t, err)
	assert.Contains(t, out, `"id": "existing"`)

	// An exact URL match reuses the existing tab instead of creating one.
	out, err = d.CallTool(context.Background(), "browser_open", map[string]any{"url": "https://example.com"})
	require.NoError(t, err)
	assert.Contains(t, out, `"tab_id": "existing"`)

	// A new URL creates a tab through /json/new.
	out, err = d.CallTool(context.Background(), "browser_open", map[string]any{"url": "https://other.test/page"})
	require.NoError(t, err)
	var opened map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &opened))
	assert.Equal(t, "new-1", opened["tab_id"])
	assert.Equal(t, "https://other.test/page", opened["url"])

	out, err = d.CallTool(context.Background(), "browser_close", map[string]any{"tab_id": "new-1"})
	require.NoError(t, err)
	assert.Contains(t, out, `"closed": true`)
	assert.Equal(t, []string{"new-1"}, f.Closed())
	assert.Len(t, f.Tabs(), 1)
}

func TestBrowserAuthOpenFailsWhenTabCreationFails(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.FailNewTab()
	got := baCallErr(t, d, "browser_open", map[string]any{"url": "https://new.test"})
	assert.Contains(t, got, "creating tab")
}

func TestBrowserAuthTabsAndCloseFailWithoutChrome(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	d := useInProcessDispatch(t, &Deps{Browser: browser.NewManager("", baDeadPort(t), t.TempDir(), true)})

	assert.Contains(t, baCallErr(t, d, "browser_tabs", nil), "chrome not running")
	got := baCallErr(t, d, "browser_close", map[string]any{"tab_id": "abc"})
	assert.Contains(t, got, "connect")
}

func TestBrowserAuthEmptyTabIDRejected(t *testing.T) {
	d, f := baSetupBrowser(t)
	cases := []struct {
		tool string
		args map[string]any
	}{
		{"browser_navigate", map[string]any{"tab_id": "", "url": "https://x.test"}},
		{"browser_wait", map[string]any{"tab_id": "", "selector": "#a"}},
		{"browser_click", map[string]any{"tab_id": "", "selector": "#a"}},
		{"browser_keystroke", map[string]any{"tab_id": "", "selector": "#a", "text": "x"}},
		{"browser_fill", map[string]any{"tab_id": "", "selector": "#a", "text": "x"}},
		{"browser_text", map[string]any{"tab_id": ""}},
		{"browser_query", map[string]any{"tab_id": "", "selector": "a"}},
		{"browser_screenshot", map[string]any{"tab_id": ""}},
		{"browser_resize", map[string]any{"tab_id": "", "width": 10, "height": 10}},
		{"browser_eval", map[string]any{"tab_id": "", "javascript": "1"}},
		{"browser_close", map[string]any{"tab_id": ""}},
	}
	for _, tc := range cases {
		assert.Contains(t, baCallErr(t, d, tc.tool, tc.args), "tab_id is required", tc.tool)
	}
	assert.Contains(t, baCallErr(t, d, "browser_navigate", map[string]any{"tab_id": "t", "url": ""}), "url is required")
	assert.Contains(t, baCallErr(t, d, "browser_wait", map[string]any{"tab_id": "t", "selector": ""}), "selector is required")
	assert.Contains(t, baCallErr(t, d, "browser_query", map[string]any{"tab_id": "t", "selector": ""}), "selector is required")
	assert.Contains(t, baCallErr(t, d, "browser_resize", map[string]any{"tab_id": "t", "width": 0, "height": 10}), "must be positive")
	// None of the rejected calls reached the browser.
	assert.Empty(t, f.exprs())
	assert.Empty(t, f.Closed())
}

func TestBrowserAuthTabOperationsFailWhenAttachFails(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.failAttachTo("gone")
	cases := []struct {
		tool string
		args map[string]any
	}{
		{"browser_navigate", map[string]any{"tab_id": "gone", "url": "https://x.test"}},
		{"browser_wait", map[string]any{"tab_id": "gone", "selector": "#a"}},
		{"browser_click", map[string]any{"tab_id": "gone", "selector": "#a"}},
		{"browser_keystroke", map[string]any{"tab_id": "gone", "selector": "#a", "text": "x"}},
		{"browser_fill", map[string]any{"tab_id": "gone", "selector": "#a", "text": "x"}},
		{"browser_text", map[string]any{"tab_id": "gone"}},
		{"browser_query", map[string]any{"tab_id": "gone", "selector": "a"}},
		{"browser_screenshot", map[string]any{"tab_id": "gone"}},
		{"browser_resize", map[string]any{"tab_id": "gone", "width": 10, "height": 10}},
		{"browser_eval", map[string]any{"tab_id": "gone", "javascript": "1"}},
	}
	for _, tc := range cases {
		assert.Contains(t, baCallErr(t, d, tc.tool, tc.args), "attaching to tab gone", tc.tool)
	}
}

func TestBrowserAuthNavigateWaitsForLoadAndReportsLoadErrors(t *testing.T) {
	d, f := baSetupBrowser(t)
	out, err := d.CallTool(context.Background(), "browser_navigate", map[string]any{"tab_id": "t1", "url": "https://ok.test/"})
	require.NoError(t, err)
	assert.Contains(t, out, `"url": "https://ok.test/"`)
	assert.Contains(t, out, `"tab_id": "t1"`)

	got := baCallErr(t, d, "browser_navigate", map[string]any{"tab_id": "t1", "url": "https://unreachable.test/"})
	assert.Contains(t, got, "ERR_NAME_NOT_RESOLVED")
	assert.Equal(t, []string{"https://ok.test/", "https://unreachable.test/"}, f.navigated())
}

func TestBrowserAuthWaitClampsTimeout(t *testing.T) {
	d, _ := baSetupBrowser(t)
	out, err := d.CallTool(context.Background(), "browser_wait", map[string]any{"tab_id": "t1", "selector": "#q"})
	require.NoError(t, err)
	assert.Contains(t, out, `"status": "visible"`)
	assert.Contains(t, out, `"timeout_ms": 10000`)

	out, err = d.CallTool(context.Background(), "browser_wait", map[string]any{"tab_id": "t1", "selector": "#q", "timeout_ms": 999999})
	require.NoError(t, err)
	assert.Contains(t, out, `"timeout_ms": 60000`)
}

func TestBrowserAuthClickReportsMissingElement(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.setEval(func(expr string) (any, error) {
		if strings.Contains(expr, `"#missing"`) {
			return "not_found", nil
		}
		return "clicked", nil
	})
	out, err := d.CallTool(context.Background(), "browser_click", map[string]any{"tab_id": "t1", "selector": "#go"})
	require.NoError(t, err)
	assert.Equal(t, `clicked "#go" in tab t1`, out)

	got := baCallErr(t, d, "browser_click", map[string]any{"tab_id": "t1", "selector": "#missing"})
	assert.Contains(t, got, `no visible element matched selector "#missing"`)
}

func TestBrowserAuthKeystrokeAndFillReachThePage(t *testing.T) {
	d, f := baSetupBrowser(t)
	out, err := d.CallTool(context.Background(), "browser_keystroke", map[string]any{"tab_id": "t1", "selector": "#q", "text": "hi"})
	require.NoError(t, err)
	assert.Equal(t, `keystrokes sent to "#q" in tab t1`, out)
	assert.Equal(t, []string{"h", "i"}, f.keys())

	out, err = d.CallTool(context.Background(), "browser_fill", map[string]any{"tab_id": "t1", "selector": "#q", "text": "filled value"})
	require.NoError(t, err)
	assert.Equal(t, `filled "#q" in tab t1`, out)
	assert.Contains(t, f.setValues(), "filled value")
}

func TestBrowserAuthTextBuildsExpressionAndParsesPayload(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.setEval(func(string) (any, error) {
		return `{"tab_id":"t1","title":"Home","match_count":2,"text":"hello world"}`, nil
	})
	out, err := d.CallTool(context.Background(), "browser_text", map[string]any{"tab_id": "t1", "selector": ".msg"})
	require.NoError(t, err)
	assert.Contains(t, out, `"text": "hello world"`)
	assert.Contains(t, out, `"match_count": 2`)
	require.NotEmpty(t, f.exprs())
	last := f.exprs()[len(f.exprs())-1]
	assert.Contains(t, last, `const selector = ".msg";`)
	assert.Contains(t, last, ".slice(0, 4000)")

	_, err = d.CallTool(context.Background(), "browser_text", map[string]any{"tab_id": "t1", "max_length": 50000})
	require.NoError(t, err)
	assert.Contains(t, f.exprs()[len(f.exprs())-1], ".slice(0, 20000)")

	f.setEval(func(string) (any, error) { return "not json", nil })
	assert.Contains(t, baCallErr(t, d, "browser_text", map[string]any{"tab_id": "t1"}), "parsing browser_text result")

	f.Fail("Runtime.evaluate", "page crashed")
	assert.Contains(t, baCallErr(t, d, "browser_text", map[string]any{"tab_id": "t1"}), "page crashed")
}

func TestBrowserAuthQueryClampsLimitsAndParsesPayload(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.setEval(func(string) (any, error) {
		return `{"tab_id":"t1","count":1,"items":[{"index":0,"tag_name":"a","href":"https://x.test"}]}`, nil
	})
	out, err := d.CallTool(context.Background(), "browser_query", map[string]any{"tab_id": "t1", "selector": "a"})
	require.NoError(t, err)
	assert.Contains(t, out, `"href": "https://x.test"`)
	last := f.exprs()[len(f.exprs())-1]
	assert.Contains(t, last, ".slice(0, 20)")
	assert.Contains(t, last, ".slice(0, 500)")
	assert.Contains(t, last, "html: false ?")

	_, err = d.CallTool(context.Background(), "browser_query", map[string]any{
		"tab_id": "t1", "selector": "a", "count": 1000, "max_text_length": 99999, "include_html": true,
	})
	require.NoError(t, err)
	last = f.exprs()[len(f.exprs())-1]
	assert.Contains(t, last, ".slice(0, 100)")
	assert.Contains(t, last, ".slice(0, 5000)")
	assert.Contains(t, last, "html: true ?")

	f.setEval(func(string) (any, error) { return "{broken", nil })
	assert.Contains(t, baCallErr(t, d, "browser_query", map[string]any{"tab_id": "t1", "selector": "a"}), "parsing browser_query result")

	f.Fail("Runtime.evaluate", "query exploded")
	assert.Contains(t, baCallErr(t, d, "browser_query", map[string]any{"tab_id": "t1", "selector": "a"}), "query exploded")
}

func TestBrowserAuthScreenshotSavesFile(t *testing.T) {
	d, f := baSetupBrowser(t)
	out, err := d.CallTool(context.Background(), "browser_screenshot", map[string]any{"tab_id": "t1"})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(out, "screenshot saved: "), out)
	path := strings.TrimPrefix(out, "screenshot saved: ")
	assert.Equal(t, store.BrowserMediaDir(), filepath.Dir(path))
	assert.True(t, strings.HasPrefix(filepath.Base(path), "screenshot_t1_"))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "fake-image-bytes", string(data))

	f.Fail("Page.captureScreenshot", "capture refused")
	assert.Contains(t, baCallErr(t, d, "browser_screenshot", map[string]any{"tab_id": "t1"}), "capture refused")
}

func TestBrowserAuthScreenshotFailsWhenMediaDirBlocked(t *testing.T) {
	d, _ := baSetupBrowser(t)
	// A regular file where the browser media directory should be.
	require.NoError(t, os.MkdirAll(filepath.Dir(store.BrowserMediaDir()), 0o700))
	require.NoError(t, os.WriteFile(store.BrowserMediaDir(), []byte("x"), 0o600))
	got := baCallErr(t, d, "browser_screenshot", map[string]any{"tab_id": "t1"})
	assert.Contains(t, got, "creating screenshot directory")
}

func TestBrowserAuthResizeSetsWindowBounds(t *testing.T) {
	d, f := baSetupBrowser(t)
	out, err := d.CallTool(context.Background(), "browser_resize", map[string]any{"tab_id": "t1", "width": 1280, "height": 720})
	require.NoError(t, err)
	assert.Equal(t, "resized tab t1 to 1280x720", out)
	assert.Equal(t, [][2]int64{{1280, 720}}, f.bounds())

	f.Fail("Browser.setWindowBounds", "bounds rejected")
	assert.Contains(t, baCallErr(t, d, "browser_resize", map[string]any{"tab_id": "t1", "width": 10, "height": 10}), "bounds rejected")
}

func TestBrowserAuthEvalReturnsResult(t *testing.T) {
	d, f := baSetupBrowser(t)
	f.setEval(func(expr string) (any, error) {
		if expr == "document.title" {
			return "My Page", nil
		}
		return map[string]any{"n": 3}, nil
	})
	out, err := d.CallTool(context.Background(), "browser_eval", map[string]any{"tab_id": "t1", "javascript": "document.title"})
	require.NoError(t, err)
	assert.Equal(t, "My Page", out)

	out, err = d.CallTool(context.Background(), "browser_eval", map[string]any{"tab_id": "t1", "javascript": "({n: 3})"})
	require.NoError(t, err)
	assert.Equal(t, `{"n":3}`, out)

	f.Fail("Runtime.evaluate", "ReferenceError")
	assert.Contains(t, baCallErr(t, d, "browser_eval", map[string]any{"tab_id": "t1", "javascript": "nope"}), "ReferenceError")
}

func TestBrowserAuthChannelSendFileUsesRegisteredMediaDelivery(t *testing.T) {
	d, _ := baSetupBrowser(t)
	agentID, sessionID := "ba-agent", "ba-session"
	var gotCaption, gotPath string
	agent.RegisterSessionMediaDelivery(agentID, sessionID, "slack", "C1", func(caption, path string) {
		gotCaption, gotPath = caption, path
	})
	t.Cleanup(func() { agent.ClearSessionDelivery(agentID, sessionID) })

	ctx := agent.WithSessionAgentID(agent.WithSessionID(context.Background(), sessionID), agentID)
	out, err := d.CallTool(ctx, "channel_send_file", map[string]any{"file_path": "/some/shot.png", "caption": "look"})
	require.NoError(t, err)
	assert.Equal(t, "file sent: /some/shot.png", out)
	assert.Equal(t, "look", gotCaption)
	assert.Equal(t, "/some/shot.png", gotPath)
}

func TestBrowserAuthChannelSendFileErrors(t *testing.T) {
	d, _ := baSetupBrowser(t)
	// Session without an agent.
	ctx := agent.WithSessionID(context.Background(), "s1")
	out, err := d.CallTool(ctx, "channel_send_file", map[string]any{"file_path": "/x.png"})
	if err == nil {
		assert.Contains(t, out, "no active session agent")
	} else {
		assert.Contains(t, err.Error(), "no active session agent")
	}

	// No media delivery registered and the file does not exist.
	ctx = agent.WithSessionAgentID(agent.WithSessionID(context.Background(), "s2"), "ba-nobody")
	missing := filepath.Join(t.TempDir(), "missing.png")
	out, err = d.CallTool(ctx, "channel_send_file", map[string]any{"file_path": missing})
	if err == nil {
		assert.Contains(t, out, "missing.png")
	} else {
		assert.Contains(t, err.Error(), "missing.png")
	}
}

// ── Auth tool tests ──────────────────────────────────────────────────────────

// baRoundTrip routes HTTP requests made through http.DefaultClient to an
// in-test handler keyed by host, so OAuth flows never touch the network.
type baRoundTrip func(*http.Request) (*http.Response, error)

func (f baRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func baJSONResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func baFakeHTTP(t *testing.T, fn func(*http.Request) *http.Response) {
	t.Helper()
	orig := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = orig })
	http.DefaultClient = &http.Client{Transport: baRoundTrip(func(r *http.Request) (*http.Response, error) {
		if resp := fn(r); resp != nil {
			return resp, nil
		}
		return nil, fmt.Errorf("unexpected request to %s", r.URL)
	})}
}

// baSetupAuth wires a temp-dir FileStore into the deps and makes sure no real
// browser can be opened by the login tools (an empty PATH).
func baSetupAuth(t *testing.T) (*Dispatcher, *auth.FileStore) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("PATH", t.TempDir())
	store.SetDataDir(filepath.Join(base, "aviary"))
	t.Cleanup(func() { store.SetDataDir("") })
	st, err := auth.NewFileStore(filepath.Join(base, "aviary", "auth", "credentials.json"))
	require.NoError(t, err)
	useInProcessDispatch(t, &Deps{Agents: agent.NewManager(nil), Auth: st})
	return NewDispatcher("https://localhost:16677", ""), st
}

// baBreakStore makes every write to st fail by replacing its directory with a
// regular file.
func baBreakStore(t *testing.T, st *auth.FileStore) {
	t.Helper()
	dir := filepath.Join(store.DataDir(), "auth")
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, []byte("not a dir"), 0o600))
	assert.Error(t, st.Set("probe", "x"))
}

// baAssertStoreBlocked checks that msg reports the failure to create the auth
// directory that baBreakStore replaced with a file. The OS wording differs
// ("not a directory" on Unix, "cannot find the path" on Windows), so it matches
// the failing operation and path instead.
func baAssertStoreBlocked(t *testing.T, msg string) {
	t.Helper()
	assert.Contains(t, msg, "mkdir ")
	assert.Contains(t, msg, filepath.Join(filepath.Base(store.DataDir()), "auth")+":")
}

func TestBrowserAuthFallbackStoreUsesDataDir(t *testing.T) {
	d, _ := baSetupAuth(t)
	SetDeps(&Deps{}) // no injected store: tools open the one under the data dir

	out, err := d.CallTool(context.Background(), "auth_set", map[string]any{"name": "ba:key", "value": "secret-value"})
	require.NoError(t, err)
	assert.Contains(t, out, `credential "ba:key" stored`)

	data, err := os.ReadFile(filepath.Join(store.SubDir(store.DirAuth), "credentials.json"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "secret-value")

	out, err = d.CallTool(context.Background(), "auth_get", map[string]any{"name": "ba:key"})
	require.NoError(t, err)
	assert.Contains(t, out, `"preview": "secr********"`)
}

func TestBrowserAuthCorruptFallbackStoreFailsEveryTool(t *testing.T) {
	d, _ := baSetupAuth(t)
	SetDeps(&Deps{})
	authDir := store.SubDir(store.DirAuth)
	require.NoError(t, os.MkdirAll(authDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(authDir, "credentials.json"), []byte("{not json"), 0o600))

	cases := []struct {
		tool string
		args map[string]any
	}{
		{"auth_set", map[string]any{"name": "a", "value": "b"}},
		{"auth_get", map[string]any{"name": "a"}},
		{"auth_list", map[string]any{}},
		{"auth_delete", map[string]any{"name": "a"}},
		{"slack_channels_list", map[string]any{"bot_token": "auth:slack"}},
	}
	for _, tc := range cases {
		assert.Contains(t, baCallErr(t, d, tc.tool, tc.args), "invalid character", tc.tool)
	}
}

func TestBrowserAuthStoreWriteAndLookupErrors(t *testing.T) {
	d, st := baSetupAuth(t)
	assert.Contains(t, baCallErr(t, d, "auth_delete", map[string]any{"name": "ba:absent"}), "ba:absent")
	assert.Contains(t, baCallErr(t, d, "auth_get", map[string]any{"name": "ba:absent"}), "ba:absent")

	require.NoError(t, st.Set("ba:present", "v"))
	baBreakStore(t, st)
	baAssertStoreBlocked(t, baCallErr(t, d, "auth_set", map[string]any{"name": "ba:new", "value": "v"}))
	got := baCallErr(t, d, "auth_delete", map[string]any{"name": "ba:present"})
	baAssertStoreBlocked(t, got)
}

func TestBrowserAuthSlackChannelsListErrors(t *testing.T) {
	d, _ := baSetupAuth(t)
	prev := listSlackWorkspaceChannels
	t.Cleanup(func() { listSlackWorkspaceChannels = prev })
	called := false
	listSlackWorkspaceChannels = func(context.Context, string) (*channels.SlackWorkspaceInfo, error) {
		called = true
		return nil, fmt.Errorf("invalid_auth")
	}
	// An auth: reference to a missing credential fails before Slack is called.
	assert.Contains(t, baCallErr(t, d, "slack_channels_list", map[string]any{"bot_token": "auth:ba:missing"}), "auth:ba:missing")
	assert.False(t, called)

	assert.Contains(t, baCallErr(t, d, "slack_channels_list", map[string]any{"bot_token": "xoxb-bad"}), "invalid_auth")
	assert.True(t, called)
}

func TestBrowserAuthAnthropicLoginRoundTrip(t *testing.T) {
	d, st := baSetupAuth(t)
	var tokenBody map[string]any
	baFakeHTTP(t, func(r *http.Request) *http.Response {
		if r.URL.Host != "platform.claude.com" {
			return nil
		}
		_ = json.NewDecoder(r.Body).Decode(&tokenBody)
		return baJSONResponse(http.StatusOK, `{"access_token":"ant-access","refresh_token":"ant-refresh","expires_in":3600}`)
	})

	out, err := d.CallTool(context.Background(), "auth_login_anthropic", map[string]any{})
	require.NoError(t, err)
	var start map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &start))
	authURL, _ := start["url"].(string)
	assert.True(t, strings.HasPrefix(authURL, auth.AnthropicAuthorizeURL), authURL)
	assert.Contains(t, authURL, "code_challenge=")
	assert.Contains(t, start["instructions"], "auth_login_anthropic_complete")

	out, err = d.CallTool(context.Background(), "auth_login_anthropic_complete", map[string]any{"code": "the-code#the-state"})
	require.NoError(t, err)
	assert.Contains(t, out, "Anthropic OAuth login successful")
	assert.Equal(t, "the-code", tokenBody["code"])
	assert.Equal(t, "the-state", tokenBody["state"])
	assert.NotEmpty(t, tokenBody["code_verifier"])

	stored, err := st.Get("anthropic:oauth")
	require.NoError(t, err)
	assert.Contains(t, stored, "ant-access")
	assert.Contains(t, stored, "ant-refresh")
}

func TestBrowserAuthAnthropicCompleteFailures(t *testing.T) {
	d, st := baSetupAuth(t)
	status := http.StatusBadRequest
	baFakeHTTP(t, func(r *http.Request) *http.Response {
		if r.URL.Host != "platform.claude.com" {
			return nil
		}
		return baJSONResponse(status, `{"access_token":"x","expires_in":60}`)
	})

	_, err := d.CallTool(context.Background(), "auth_login_anthropic", map[string]any{})
	require.NoError(t, err)
	got := baCallErr(t, d, "auth_login_anthropic_complete", map[string]any{"code": "bad"})
	assert.Contains(t, got, "completing Anthropic login")
	assert.Contains(t, got, "400")

	// A successful exchange whose token cannot be persisted reports the store error.
	status = http.StatusOK
	_, err = d.CallTool(context.Background(), "auth_login_anthropic", map[string]any{})
	require.NoError(t, err)
	baBreakStore(t, st)
	got = baCallErr(t, d, "auth_login_anthropic_complete", map[string]any{"code": "good"})
	baAssertStoreBlocked(t, got)
}

// baRequirePortFree skips the test when a fixed OAuth callback port is taken
// by something outside the test.
func baRequirePortFree(t *testing.T, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Skipf("callback port %d unavailable: %v", port, err)
	}
	require.NoError(t, ln.Close())
}

// baHitCallback delivers an OAuth redirect to the local callback listener the
// way the user's browser would.
func baHitCallback(t *testing.T, callbackURL, authorizeURL string, extra url.Values) {
	t.Helper()
	au, err := url.Parse(authorizeURL)
	require.NoError(t, err)
	cb, err := url.Parse(callbackURL)
	require.NoError(t, err)
	cb.Host = strings.Replace(cb.Host, "localhost", "127.0.0.1", 1)
	q := url.Values{"state": {au.Query().Get("state")}}
	for k, v := range extra {
		q[k] = v
	}
	cb.RawQuery = q.Encode()
	client := &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}
	resp, err := client.Get(cb.String())
	require.NoError(t, err)
	_ = resp.Body.Close()
}

func baStartBrowserLogin(t *testing.T, d *Dispatcher, tool string) map[string]any {
	t.Helper()
	out, err := d.CallTool(context.Background(), tool, map[string]any{})
	require.NoError(t, err)
	var start map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &start), out)
	assert.Equal(t, false, start["browser_opened"])
	assert.NotEmpty(t, start["browser_open_error"])
	assert.EqualValues(t, int(auth.BrowserLoginTimeout/time.Second), start["timeout_seconds"])
	_, err = time.Parse(time.RFC3339, fmt.Sprint(start["expires_at"]))
	assert.NoError(t, err)
	return start
}

// baBrowserLoginProviders lists the providers whose login runs through a
// local OAuth callback listener on a fixed port.
var baBrowserLoginProviders = []struct {
	name         string
	tool         string
	port         int
	host         string // token endpoint host
	callbackURL  string // callback_url reported when the login starts
	callbackPath string // path the browser is redirected to, appended to callbackURL
	storeKey     string
	successMsg   string
	errPrefix    string
	noPendingMsg string
}{
	{
		name:         "Gemini",
		tool:         "auth_login_gemini",
		port:         auth.GeminiCallbackPort,
		host:         "oauth2.googleapis.com",
		callbackURL:  fmt.Sprintf("http://localhost:%d", auth.GeminiCallbackPort),
		callbackPath: "/",
		storeKey:     "gemini:oauth",
		successMsg:   "Gemini OAuth login successful",
		errPrefix:    "gemini login",
		noPendingMsg: "no pending Gemini login",
	},
	{
		name:         "OpenAI",
		tool:         "auth_login_openai",
		port:         auth.OpenAICallbackPort,
		host:         "auth.openai.com",
		callbackURL:  fmt.Sprintf("http://localhost:%d/auth/callback", auth.OpenAICallbackPort),
		storeKey:     "openai:oauth",
		successMsg:   "OpenAI OAuth login successful",
		errPrefix:    "OpenAI login",
		noPendingMsg: "no pending OpenAI login",
	},
}

// Subtests run sequentially because each provider binds a fixed callback port.
func TestBrowserAuthLoginRoundTrip(t *testing.T) {
	for _, p := range baBrowserLoginProviders {
		t.Run(p.name, func(t *testing.T) {
			baRequirePortFree(t, p.port)
			d, st := baSetupAuth(t)
			var exchanged url.Values
			baFakeHTTP(t, func(r *http.Request) *http.Response {
				if r.URL.Host != p.host {
					return nil
				}
				body, _ := io.ReadAll(r.Body)
				exchanged, _ = url.ParseQuery(string(body))
				return baJSONResponse(http.StatusOK, `{"access_token":"test-access","refresh_token":"test-refresh","expires_in":3600}`)
			})

			start := baStartBrowserLogin(t, d, p.tool)
			assert.Equal(t, p.callbackURL, start["callback_url"])
			baHitCallback(t, start["callback_url"].(string)+p.callbackPath, start["url"].(string), url.Values{"code": {"test-code"}})

			out, err := d.CallTool(context.Background(), p.tool+"_complete", map[string]any{})
			require.NoError(t, err)
			assert.Contains(t, out, p.successMsg)
			assert.Equal(t, "test-code", exchanged.Get("code"))
			stored, err := st.Get(p.storeKey)
			require.NoError(t, err)
			assert.Contains(t, stored, "test-access")

			// The flow is consumed: completing again has nothing pending.
			assert.Contains(t, baCallErr(t, d, p.tool+"_complete", map[string]any{}), p.noPendingMsg)
		})
	}
}

func TestBrowserAuthLoginFailures(t *testing.T) {
	for _, p := range baBrowserLoginProviders {
		t.Run(p.name, func(t *testing.T) {
			baRequirePortFree(t, p.port)
			d, st := baSetupAuth(t)
			baFakeHTTP(t, func(r *http.Request) *http.Response {
				if r.URL.Host != p.host {
					return nil
				}
				return baJSONResponse(http.StatusOK, `{"access_token":"test-access","expires_in":60}`)
			})

			// The provider redirects back with an error.
			start := baStartBrowserLogin(t, d, p.tool)
			baHitCallback(t, start["callback_url"].(string)+p.callbackPath, start["url"].(string), url.Values{"error": {"access_denied"}})
			got := baCallErr(t, d, p.tool+"_complete", map[string]any{})
			assert.Contains(t, got, p.errPrefix)
			assert.Contains(t, got, "access_denied")

			// The exchange succeeds but the token cannot be stored.
			start = baStartBrowserLogin(t, d, p.tool)
			baBreakStore(t, st)
			baHitCallback(t, start["callback_url"].(string)+p.callbackPath, start["url"].(string), url.Values{"code": {"c"}})
			baAssertStoreBlocked(t, baCallErr(t, d, p.tool+"_complete", map[string]any{}))

			// The callback port is already taken, so the login cannot start.
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
			require.NoError(t, err)
			defer ln.Close() //nolint:errcheck
			got = baCallErr(t, d, p.tool, map[string]any{})
			assert.Contains(t, got, p.errPrefix)
			assert.Contains(t, got, strconv.Itoa(p.port))
		})
	}
}

// baCopilotServer fakes GitHub's device-code and token endpoints.
func baCopilotServer(t *testing.T, deviceBody string, pollBodies ...string) *int {
	t.Helper()
	polls := 0
	var mu sync.Mutex
	baFakeHTTP(t, func(r *http.Request) *http.Response {
		if r.URL.Host != "github.com" {
			return nil
		}
		switch r.URL.Path {
		case "/login/device/code":
			return baJSONResponse(http.StatusOK, deviceBody)
		case "/login/oauth/access_token":
			mu.Lock()
			defer mu.Unlock()
			body := pollBodies[min(polls, len(pollBodies)-1)]
			polls++
			return baJSONResponse(http.StatusOK, body)
		}
		return nil
	})
	return &polls
}

func TestBrowserAuthCopilotDeviceLoginRoundTrip(t *testing.T) {
	d, st := baSetupAuth(t)
	polls := baCopilotServer(t,
		`{"device_code":"dev-1","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":60,"interval":1}`,
		`{"error":"authorization_pending"}`, `{"access_token":"gho_token"}`)

	out, err := d.CallTool(context.Background(), "auth_login_github_copilot", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, out, `"user_code": "ABCD-1234"`)
	assert.Contains(t, out, `"verification_uri": "https://github.com/login/device"`)

	out, err = d.CallTool(context.Background(), "auth_login_github_copilot_complete", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, out, "GitHub Copilot login successful")
	assert.Equal(t, 2, *polls)
	stored, err := st.Get("github-copilot:oauth")
	require.NoError(t, err)
	assert.Contains(t, stored, "gho_token")

	// The device state was consumed.
	assert.Contains(t, baCallErr(t, d, "auth_login_github_copilot_complete", map[string]any{}), "no pending Copilot login")
}

func TestBrowserAuthCopilotDeviceLoginFailures(t *testing.T) {
	d, st := baSetupAuth(t)
	baCopilotServer(t, `{"user_code":"X"}`, `{}`)
	got := baCallErr(t, d, "auth_login_github_copilot", map[string]any{})
	assert.Contains(t, got, "copilot device code")
	assert.Contains(t, got, "empty device_code")

	device := `{"device_code":"dev","user_code":"U","verification_uri":"https://github.com/login/device","expires_in":60,"interval":1}`
	baCopilotServer(t, device, `{"error":"expired_token"}`)
	_, err := d.CallTool(context.Background(), "auth_login_github_copilot", map[string]any{})
	require.NoError(t, err)
	got = baCallErr(t, d, "auth_login_github_copilot_complete", map[string]any{})
	assert.Contains(t, got, "copilot device poll")
	assert.Contains(t, got, "expired")

	baCopilotServer(t, device, `{"access_token":"gho_ok"}`)
	_, err = d.CallTool(context.Background(), "auth_login_github_copilot", map[string]any{})
	require.NoError(t, err)
	baBreakStore(t, st)
	baAssertStoreBlocked(t, baCallErr(t, d, "auth_login_github_copilot_complete", map[string]any{}))
}
