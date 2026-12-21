package cdptest

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dial(t *testing.T, s *Server) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(s.WSURL(), nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func send(t *testing.T, conn *websocket.Conn, id int64, sessionID, method string, params any) {
	t.Helper()
	msg := map[string]any{"id": id, "method": method, "params": params}
	if sessionID != "" {
		msg["sessionId"] = sessionID
	}
	require.NoError(t, conn.WriteJSON(msg))
}

func read(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	var msg map[string]any
	require.NoError(t, conn.ReadJSON(&msg))
	return msg
}

func get(t *testing.T, s *Server, path string) (int, string) {
	t.Helper()
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + path)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func TestDefaultResultsAndRecordedCalls(t *testing.T) {
	s := New(t)
	conn := dial(t, s)

	send(t, conn, 1, "", "Target.attachToTarget", map[string]any{"targetId": "tab-1", "flatten": true})
	reply := read(t, conn)
	assert.EqualValues(t, 1, reply["id"])
	assert.Equal(t, map[string]any{"sessionId": "S-tab-1"}, reply["result"])
	assert.NotContains(t, reply, "sessionId")

	send(t, conn, 2, "S-tab-1", "Page.getFrameTree", nil)
	reply = read(t, conn)
	assert.Equal(t, "S-tab-1", reply["sessionId"])
	frame := reply["result"].(map[string]any)["frameTree"].(map[string]any)["frame"].(map[string]any)
	assert.Equal(t, FrameID, frame["id"])

	for method, key := range map[string]string{
		"Target.createTarget":        "targetId",
		"Runtime.evaluate":           "result",
		"DOM.getDocument":            "root",
		"Page.captureScreenshot":     "data",
		"Browser.getWindowForTarget": "windowId",
	} {
		send(t, conn, 3, "", method, nil)
		assert.Contains(t, read(t, conn)["result"], key, method)
	}
	send(t, conn, 4, "", "Page.enable", nil)
	assert.Equal(t, map[string]any{}, read(t, conn)["result"])

	assert.True(t, s.Called("Page.enable"))
	assert.False(t, s.Called("Page.navigate"))
	assert.Equal(t, []string{"tab-1"}, s.Attached())
	calls := s.Calls()
	require.NotEmpty(t, calls)
	assert.Equal(t, Call{Method: "Page.getFrameTree", SessionID: "S-tab-1", Params: json.RawMessage("null")}, calls[1])
}

func TestFailHangAndHandle(t *testing.T) {
	s := New(t)
	s.Fail("Page.navigate", "navigation refused")
	s.Hang("Page.reload")
	s.Handle("Runtime.enable", func(r *Request) (any, error) {
		r.Event("Before", map[string]any{"n": 1})
		r.EventAfter("After", map[string]any{"n": 2})
		return map[string]any{"handled": true}, nil
	})
	s.Handle("DOM.focus", func(*Request) (any, error) {
		return nil, &Error{Code: -32602, Message: "bad node"}
	})
	s.Handle("DOM.blur", func(*Request) (any, error) { return nil, errors.New("plain") })
	s.Handle("Page.navigate", func(*Request) (any, error) { return "unused", nil })
	conn := dial(t, s)

	send(t, conn, 1, "", "Page.reload", nil)
	send(t, conn, 2, "S", "Page.navigate", map[string]any{"url": "https://x.test"})
	reply := read(t, conn)
	assert.EqualValues(t, 2, reply["id"], "the hung command was never answered")
	assert.Equal(t, map[string]any{"code": float64(-32000), "message": "navigation refused"}, reply["error"])

	send(t, conn, 3, "S", "Runtime.enable", nil)
	before, answer, after := read(t, conn), read(t, conn), read(t, conn)
	assert.Equal(t, map[string]any{"method": "Before", "params": map[string]any{"n": float64(1)}, "sessionId": "S"}, before)
	assert.Equal(t, map[string]any{"handled": true}, answer["result"])
	assert.Equal(t, "After", after["method"])

	send(t, conn, 4, "", "DOM.focus", nil)
	assert.Equal(t, map[string]any{"code": float64(-32602), "message": "bad node"}, read(t, conn)["error"])
	send(t, conn, 5, "", "DOM.blur", nil)
	assert.Equal(t, map[string]any{"code": float64(-32000), "message": "plain"}, read(t, conn)["error"])

	assert.True(t, s.Called("Page.reload"))
}

func TestRequestDecode(t *testing.T) {
	var v struct{ A int }
	require.NoError(t, (&Request{}).Decode(&v))
	require.NoError(t, (&Request{Params: json.RawMessage(`{"a":3}`)}).Decode(&v))
	assert.Equal(t, 3, v.A)
}

func TestJSONRoutes(t *testing.T) {
	s := New(t)

	_, body := get(t, s, "/json/version")
	assert.Contains(t, body, `"webSocketDebuggerUrl":"ws://127.0.0.1:`+strconv.Itoa(s.Port())+BrowserPath+`"`)
	assert.Equal(t, strings.Replace(s.WSURL(), "ws://", "", 1), "127.0.0.1:"+strconv.Itoa(s.Port())+BrowserPath)

	_, body = get(t, s, "/json/list")
	assert.JSONEq(t, `[]`, body)

	s.SetTabs(Tab{ID: "a", Type: "page"})
	_, body = get(t, s, "/json/new?https%3A%2F%2Fx.test%2F")
	var created Tab
	require.NoError(t, json.Unmarshal([]byte(body), &created))
	assert.Equal(t, Tab{ID: "new-1", Type: "page", URL: "https://x.test/"}, created)
	assert.Equal(t, []Tab{{ID: "a", Type: "page"}, created}, s.Tabs())

	_, body = get(t, s, "/json/close/a")
	assert.Equal(t, "Target is closing", body)
	assert.Equal(t, []string{"a"}, s.Closed())
	assert.Equal(t, []Tab{created}, s.Tabs())

	s.FailNewTab()
	code, _ := get(t, s, "/json/new")
	assert.Equal(t, http.StatusInternalServerError, code)

	code, _ = get(t, s, "/nope")
	assert.Equal(t, http.StatusNotFound, code)
	code, _ = get(t, s, BrowserPath)
	assert.Equal(t, http.StatusBadRequest, code, "a plain GET is not a WebSocket upgrade")
}

func TestDocumentHoldsChildren(t *testing.T) {
	root := Document(map[string]any{"nodeId": 2})["root"].(map[string]any)
	assert.Equal(t, 1, root["childNodeCount"])
	assert.Equal(t, []map[string]any{{"nodeId": 2}}, root["children"])
	assert.NotContains(t, Document()["root"], "children")
}
