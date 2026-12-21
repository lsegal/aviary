// Package cdptest provides a fake Chrome DevTools Protocol endpoint for
// tests: a browser WebSocket that answers enough of the protocol for chromedp
// to attach to and drive a tab, plus the /json HTTP routes backed by a tab
// list. Any method can be made to fail, to never answer, or to answer with a
// result of the test's choosing, and every command is recorded.
package cdptest

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

// BrowserPath is the path of the browser-level DevTools WebSocket.
const BrowserPath = "/devtools/browser/fake"

// FrameID is the main frame Page.getFrameTree reports by default.
const FrameID = "F1"

// Screenshot is the image Page.captureScreenshot returns by default.
const Screenshot = "fake-image-bytes"

// CreatedTargetID is the target Target.createTarget reports by default.
const CreatedTargetID = "created"

// WindowID is the window Browser.getWindowForTarget reports by default.
const WindowID = 7

// Tab is one entry of /json/list.
type Tab struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Call is one command the fake received.
type Call struct {
	Method    string
	SessionID string
	Params    json.RawMessage
}

// Error is a protocol error a Handler can return to answer with a specific
// code; any other error answers with code -32000.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Request is one command being answered by a Handler.
type Request struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	SessionID string          `json:"sessionId"`
	Params    json.RawMessage `json:"params"`

	before []map[string]any
	after  []map[string]any
}

// Decode unmarshals the command's params into v.
func (r *Request) Decode(v any) error {
	if len(r.Params) == 0 {
		return nil
	}
	return json.Unmarshal(r.Params, v)
}

// Event sends a protocol event on the command's session before its reply.
func (r *Request) Event(method string, params any) {
	r.before = append(r.before, r.event(method, params))
}

// EventAfter sends a protocol event on the command's session after its reply.
func (r *Request) EventAfter(method string, params any) {
	r.after = append(r.after, r.event(method, params))
}

func (r *Request) event(method string, params any) map[string]any {
	msg := map[string]any{"method": method, "params": params}
	if r.SessionID != "" {
		msg["sessionId"] = r.SessionID
	}
	return msg
}

// Default returns the result the fake answers the command with when no
// Handler overrides it.
func (r *Request) Default() any {
	switch r.Method {
	case "Target.createTarget":
		return map[string]any{"targetId": CreatedTargetID}
	case "Target.attachToTarget":
		var p struct {
			TargetID string `json:"targetId"`
		}
		_ = r.Decode(&p)
		return map[string]any{"sessionId": "S-" + p.TargetID}
	case "Runtime.evaluate":
		return map[string]any{"result": WindowObject()}
	case "Page.getFrameTree":
		return map[string]any{"frameTree": map[string]any{"frame": map[string]any{
			"id": FrameID, "loaderId": "L1", "url": "about:blank",
			"domainAndRegistry": "", "securityOrigin": "null", "mimeType": "text/html",
			"secureContextType": "Secure", "crossOriginIsolatedContextType": "NotIsolated",
			"gatedAPIFeatures": []string{},
		}}}
	case "DOM.getDocument":
		return Document()
	case "Page.captureScreenshot":
		return map[string]any{"data": base64.StdEncoding.EncodeToString([]byte(Screenshot))}
	case "Browser.getWindowForTarget":
		return map[string]any{"windowId": WindowID, "bounds": map[string]any{"width": 800, "height": 600}}
	default:
		return map[string]any{}
	}
}

// WindowObject is the remote object for the page's window, which
// Runtime.evaluate answers with by default.
func WindowObject() map[string]any {
	return map[string]any{"type": "object", "className": "Window", "objectId": "win"}
}

// Document is the DOM.getDocument result: a #document root holding children.
func Document(children ...map[string]any) map[string]any {
	root := map[string]any{
		"nodeId": 1, "backendNodeId": 1, "nodeType": 9, "nodeName": "#document",
		"localName": "", "nodeValue": "",
	}
	if len(children) > 0 {
		root["childNodeCount"] = len(children)
		root["children"] = children
	}
	return map[string]any{"root": root}
}

// Handler answers one command with its result or an error.
type Handler func(r *Request) (any, error)

// Server is a fake DevTools endpoint. It is an http.Handler; New serves it on
// a test server.
type Server struct {
	http *httptest.Server

	mu       sync.Mutex
	fail     map[string]string
	hang     map[string]bool
	handlers map[string]Handler
	calls    []Call
	tabs     []Tab
	nextTab  int
	failNew  bool
	closed   []string
}

// New starts a fake DevTools endpoint that is shut down when the test ends.
func New(tb testing.TB) *Server {
	tb.Helper()
	s := NewUnstarted()
	s.http = httptest.NewServer(s)
	tb.Cleanup(s.http.Close)
	return s
}

// NewUnstarted returns a fake DevTools endpoint for the caller to serve, such
// as on a port a browser was told to listen on. WSURL and Port need New.
func NewUnstarted() *Server {
	return &Server{fail: map[string]string{}, hang: map[string]bool{}, handlers: map[string]Handler{}}
}

// WSURL is the browser-level DevTools WebSocket URL.
func (s *Server) WSURL() string {
	return "ws" + strings.TrimPrefix(s.http.URL, "http") + BrowserPath
}

// Port is the TCP port the endpoint listens on.
func (s *Server) Port() int {
	return s.http.Listener.Addr().(*net.TCPAddr).Port
}

// Fail makes every call of method answer with a protocol error.
func (s *Server) Fail(method, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail[method] = message
}

// Hang makes every call of method go unanswered.
func (s *Server) Hang(method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hang[method] = true
}

// Handle answers every call of method with h instead of the default result.
// Fail and Hang take precedence over it.
func (s *Server) Handle(method string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[method] = h
}

// SetTabs replaces the tabs /json/list reports.
func (s *Server) SetTabs(tabs ...Tab) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tabs = slices.Clone(tabs)
}

// Tabs returns the tabs /json/list reports.
func (s *Server) Tabs() []Tab {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tabs)
}

// FailNewTab makes /json/new answer with a server error.
func (s *Server) FailNewTab() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNew = true
}

// Closed returns the tab IDs passed to /json/close/, in order.
func (s *Server) Closed() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.closed)
}

// Calls returns every command received, in order.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// Called reports whether method was received.
func (s *Server) Called(method string) bool {
	return len(s.ParamsOf(method)) > 0
}

// ParamsOf returns the params of every call of method, in order.
func (s *Server) ParamsOf(method string) []json.RawMessage {
	var out []json.RawMessage
	for _, c := range s.Calls() {
		if c.Method == method {
			out = append(out, c.Params)
		}
	}
	return out
}

// Attached lists the targets Target.attachToTarget was asked for, in order.
func (s *Server) Attached() []string {
	var out []string
	for _, raw := range s.ParamsOf("Target.attachToTarget") {
		var p struct {
			TargetID string `json:"targetId"`
		}
		_ = json.Unmarshal(raw, &p)
		out = append(out, p.TargetID)
	}
	return out
}

// ServeHTTP answers the /json routes and the browser WebSocket.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == BrowserPath:
		s.serveWS(w, r)
	case r.URL.Path == "/json/version":
		writeJSON(w, map[string]string{"webSocketDebuggerUrl": "ws://" + r.Host + BrowserPath})
	case r.URL.Path == "/json/list":
		tabs := s.Tabs()
		if tabs == nil {
			tabs = []Tab{}
		}
		writeJSON(w, tabs)
	case r.URL.Path == "/json/new":
		s.newTab(w, r)
	case strings.HasPrefix(r.URL.Path, "/json/close/"):
		s.closeTab(strings.TrimPrefix(r.URL.Path, "/json/close/"))
		_, _ = io.WriteString(w, "Target is closing")
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) newTab(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.failNew {
		s.mu.Unlock()
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	pageURL, _ := url.QueryUnescape(r.URL.RawQuery)
	s.nextTab++
	tab := Tab{ID: "new-" + strconv.Itoa(s.nextTab), Type: "page", URL: pageURL}
	s.tabs = append(s.tabs, tab)
	s.mu.Unlock()
	writeJSON(w, tab)
}

func (s *Server) closeTab(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = append(s.closed, id)
	s.tabs = slices.DeleteFunc(s.tabs, func(t Tab) bool { return t.ID == id })
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	for {
		var req Request
		if err := conn.ReadJSON(&req); err != nil {
			return
		}
		messages, ok := s.answer(&req)
		if !ok {
			continue
		}
		for _, msg := range messages {
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}
}

// answer records one command and builds the messages that answer it: events
// before the reply, the reply, and events after it. It reports false for a
// command that goes unanswered.
func (s *Server) answer(req *Request) ([]map[string]any, bool) {
	s.mu.Lock()
	s.calls = append(s.calls, Call{Method: req.Method, SessionID: req.SessionID, Params: req.Params})
	failure, failing := s.fail[req.Method]
	hanging := s.hang[req.Method]
	handler := s.handlers[req.Method]
	s.mu.Unlock()
	if hanging {
		return nil, false
	}
	reply := map[string]any{"id": req.ID}
	if req.SessionID != "" {
		reply["sessionId"] = req.SessionID
	}
	var result any
	var err error
	switch {
	case failing:
		err = errors.New(failure)
	case handler != nil:
		result, err = handler(req)
	default:
		result = req.Default()
	}
	if err != nil {
		code := -32000
		var protocolErr *Error
		if errors.As(err, &protocolErr) {
			code = protocolErr.Code
		}
		reply["error"] = map[string]any{"code": code, "message": err.Error()}
	} else {
		reply["result"] = result
	}
	messages := append(req.before, reply)
	return append(messages, req.after...), true
}
