package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/testenv"
)

// ── link previews ────────────────────────────────────────────────────────────

func TestFetchLinkPreviewHTML_InvalidURL(t *testing.T) {
	body, ok := fetchLinkPreviewHTML(context.Background(), "http://bad host/")
	assert.False(t, ok)
	assert.Nil(t, body)
}

func TestParseLinkPreviewHTML_SkipsImgWithoutSrc(t *testing.T) {
	p := parseLinkPreviewHTML("https://example.com", strings.NewReader(
		`<html><head><title>T</title></head><body><img alt="none"><img SRC="/a.png"></body></html>`))
	assert.Equal(t, "T", p.Title)
	assert.Equal(t, "/a.png", p.Image)
}

// closedHTTPURL returns an http URL nothing is listening on.
func closedHTTPURL(t *testing.T) string {
	return "http://" + closedSignalAddr(t)
}

func TestDownloadLinkPreviewImage(t *testing.T) {
	srv := newLinkPreviewServer(t, "text/html", "")

	t.Run("non-http image", func(t *testing.T) {
		path, cleanup := downloadLinkPreviewImage(context.Background(), srv.URL, "data:image/png;base64,AAAA")
		assert.Empty(t, path)
		assert.Nil(t, cleanup)
	})

	t.Run("download error", func(t *testing.T) {
		path, cleanup := downloadLinkPreviewImage(context.Background(), srv.URL, closedHTTPURL(t)+"/img.png")
		assert.Empty(t, path)
		assert.Nil(t, cleanup)
	})

	t.Run("relative image resolved and cleaned up", func(t *testing.T) {
		path, cleanup := downloadLinkPreviewImage(context.Background(), srv.URL+"/page", "/img.png")
		require.NotEmpty(t, path)
		require.NotNil(t, cleanup)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "\x89PNG fake image data", string(data))
		cleanup()
		_, err = os.Stat(path)
		assert.True(t, os.IsNotExist(err), "cleanup removes the temp image")
	})
}

func TestDownloadTempImage_Errors(t *testing.T) {
	t.Run("request fails", func(t *testing.T) {
		_, err := downloadTempImage(context.Background(), closedHTTPURL(t)+"/img.png")
		assert.Error(t, err)
	})

	t.Run("temp file cannot be created", func(t *testing.T) {
		srv := newLinkPreviewServer(t, "text/html", "")
		missing := filepath.Join(t.TempDir(), "missing")
		for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
			t.Setenv(k, missing)
		}
		_, err := downloadTempImage(context.Background(), srv.URL+"/img.png")
		assert.Error(t, err)
	})

	t.Run("body cut short", func(t *testing.T) {
		before, _ := filepath.Glob(filepath.Join(os.TempDir(), "aviary-preview-*.jpg"))
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write([]byte("short"))
		}))
		defer srv.Close()
		_, err := downloadTempImage(context.Background(), srv.URL+"/img.png")
		assert.Error(t, err)
		after, _ := filepath.Glob(filepath.Join(os.TempDir(), "aviary-preview-*.jpg"))
		assert.ElementsMatch(t, before, after, "the partial temp file is removed")
	})
}

func TestSend_LinkPreviewImageIsSentThenRemoved(t *testing.T) {
	srv := newLinkPreviewServer(t, "text/html",
		`<html><head><meta property="og:title" content="Page"><meta property="og:image" content="{img}"></head></html>`)
	fd := newFakeDaemon(t)
	defer fd.Close()
	ch := newSignalRPCChannel(fd.Addr())

	require.NoError(t, ch.Send(signalRPCDirect, "see "+srv.URL+"/page"))

	reqs := fd.SentRequests()
	require.Len(t, reqs, 1)
	params := requestParams(reqs[0])
	assert.Equal(t, "Page", params["previewTitle"])
	image, _ := params["previewImage"].(string)
	require.NotEmpty(t, image)
	_, err := os.Stat(image)
	assert.True(t, os.IsNotExist(err), "the preview image is removed once the send completes")
}

// ── RPC calls ────────────────────────────────────────────────────────────────

func TestCallRPC_MarshalError(t *testing.T) {
	ch := newSignalRPCChannel("127.0.0.1:1")
	_, err := callRPC(context.Background(), ch, ch.getAddr(), "bogus", make(chan int))
	assert.ErrorContains(t, err, "marshal bogus request")
}

func TestCallRPC_ReturnsRPCError(t *testing.T) {
	addr := newSignalErrorTCPServer(t, -1, "boom")
	err := newSignalRPCChannel(addr).SendTyping(signalRPCDirect, false)
	assert.ErrorContains(t, err, "rpc error: -1 boom")
}

func TestSendAndGetID_ReturnsDaemonTimestamp(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	fd.SetResult("send", map[string]any{"timestamp": 1700000000123})

	id, err := newSignalRPCChannel(fd.Addr()).SendAndGetID(signalRPCDirect, "hi")
	require.NoError(t, err)
	assert.Equal(t, "1700000000123", id)
}

func TestFetchUUID_NullResult(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()
	fd.SetResult("listAccounts", json.RawMessage("null"))

	ch := NewSignalChannel("+1", fd.Addr(), nil, true, true, true, true, "m", nil)
	ch.fetchUUID(context.Background())
	assert.Empty(t, ch.uuid)
	fd.waitRequest(t, "listAccounts", time.Second)
}

// ── listen / runLoop ─────────────────────────────────────────────────────────

func TestListen_DialError(t *testing.T) {
	ch := NewSignalChannel("", "", nil, false, false, false, false, "m", nil)
	err := ch.listen(context.Background(), closedSignalAddr(t))
	assert.ErrorContains(t, err, "dial")
}

// newSignalPushServer accepts one connection and writes lines to it in a
// single write, then holds the connection open until the test ends.
func newSignalPushServer(t *testing.T, lines ...string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	release := make(chan struct{})
	t.Cleanup(func() {
		close(release)
		_ = ln.Close()
	})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck
		_, _ = conn.Write([]byte(strings.Join(lines, "\n") + "\n"))
		<-release
	}()
	return ln.Addr().String()
}

func signalReceiveLine(from, text string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":%q,"dataMessage":{"message":%q}}}}`, from, text)
}

// Messages already read from the connection are not dispatched once the
// listener is stopped or its context is cancelled.
func TestListen_StopsDispatchingAfterShutdown(t *testing.T) {
	for _, viaCancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%v", viaCancel), func(t *testing.T) {
			addr := newSignalPushServer(t, signalReceiveLine("+1555", "first"), signalReceiveLine("+1555", "second"))
			ch := NewSignalChannel("", addr, []config.AllowFromEntry{{From: "*"}}, false, false, false, false, "m", nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			var got []string
			ch.OnMessage(func(m IncomingMessage) {
				got = append(got, m.Text)
				if viaCancel {
					cancel()
				} else {
					ch.Stop()
				}
			})

			assert.NoError(t, ch.listen(ctx, addr))
			assert.Equal(t, []string{"first"}, got)
		})
	}
}

func TestRunLoop_DialErrorExits(t *testing.T) {
	prev := reconnectDelay
	reconnectDelay = time.Hour
	t.Cleanup(func() { reconnectDelay = prev })

	for _, viaCancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%v", viaCancel), func(t *testing.T) {
			ch := NewSignalChannel("", "", nil, false, false, false, false, "m", nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				ch.runLoop(ctx, closedSignalAddr(t))
				close(done)
			}()
			if viaCancel {
				cancel()
			} else {
				ch.Stop()
			}
			waitClosed(t, done, "runLoop")
		})
	}
}

func TestRunLoop_ReconnectsAfterCleanClose(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close() //nolint:errcheck
	var accepts atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()

	ch := NewSignalChannel("", "", nil, false, false, false, false, "m", nil)
	done := make(chan struct{})
	go func() {
		ch.runLoop(context.Background(), ln.Addr().String())
		close(done)
	}()
	assert.Eventually(t, func() bool { return accepts.Load() >= 3 }, 2*time.Second, 5*time.Millisecond)
	ch.Stop()
	waitClosed(t, done, "runLoop")
}

// ── dispatch ─────────────────────────────────────────────────────────────────

func TestDispatch_ReceiveWithMalformedParams(t *testing.T) {
	ch := NewSignalChannel("", "", []config.AllowFromEntry{{From: "*"}}, false, false, false, false, "m", nil)
	called := false
	ch.OnMessage(func(IncomingMessage) { called = true })
	ch.dispatch([]byte(`{"jsonrpc":"2.0","method":"receive","params":"not-an-object"}`))
	assert.False(t, called)
}

func TestDispatch_LogsGroupMessagesBeforeAllowFrom(t *testing.T) {
	ch := NewSignalChannel("", "", nil, false, false, false, false, "m", nil)
	var logged []IncomingMessage
	ch.OnGroupChatMessage(func(m IncomingMessage) { logged = append(logged, m) })
	handled := false
	ch.OnMessage(func(IncomingMessage) { handled = true })

	ch.dispatch([]byte(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+1555","sourceName":"Ann","timestamp":1700000000000,"dataMessage":{"message":"hi all","groupInfo":{"groupId":"grp"}}}}}`))

	require.Len(t, logged, 1)
	assert.Equal(t, "grp", logged[0].Channel)
	assert.Equal(t, "Ann", logged[0].SenderName)
	assert.Equal(t, "hi all", logged[0].Text)
	assert.False(t, handled, "a sender outside allowFrom is logged but not handled")
}

func TestDispatch_ReadReceiptFailureIsLoggedAfterHandOff(t *testing.T) {
	logs := testenv.CaptureLogs(t, nil)
	ch := NewSignalChannel("", "", []config.AllowFromEntry{{From: "*"}}, false, false, false, true, "m", nil)
	var got []IncomingMessage
	ch.OnMessage(func(m IncomingMessage) { got = append(got, m) })

	ch.dispatch([]byte(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+1555","timestamp":1700000000000,"dataMessage":{"message":"hello"}}}}`))

	require.Len(t, got, 1)
	assert.Equal(t, "1700000000000", got[0].MessageID)
	assert.Contains(t, logs.String(), "failed to send read receipt")
	assert.Contains(t, logs.String(), "daemon not ready")
}

func reactionLine(source, emoji, targetAuthor string, targetTS int64, group string) []byte {
	groupInfo := ""
	if group != "" {
		groupInfo = fmt.Sprintf(`,"groupInfo":{"groupId":%q}`, group)
	}
	return []byte(fmt.Sprintf(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":%q,"timestamp":1700000000500,"reactionMessage":{"emoji":%q,"targetAuthor":%q,"targetSentTimestamp":%d%s}}}}`,
		source, emoji, targetAuthor, targetTS, groupInfo))
}

func TestDispatchReaction(t *testing.T) {
	const self = "+12130000000"
	allowAll := []config.AllowFromEntry{{From: "*", AllowedGroups: "*"}}

	t.Run("ignores blank emoji and missing target", func(t *testing.T) {
		ch := NewSignalChannel(self, "", allowAll, false, true, false, false, "m", nil)
		var got []IncomingReaction
		ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
		ch.dispatch(reactionLine("+1555", " ", self, 100, ""))
		ch.dispatch(reactionLine("+1555", "👍", self, 0, ""))
		assert.Empty(t, got)
	})

	t.Run("ignores senders outside allowFrom", func(t *testing.T) {
		ch := NewSignalChannel(self, "", []config.AllowFromEntry{{From: "+1999"}}, false, true, false, false, "m", nil)
		var got []IncomingReaction
		ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
		ch.dispatch(reactionLine("+1555", "👍", self, 100, ""))
		assert.Empty(t, got)
	})

	t.Run("no handler registered", func(t *testing.T) {
		ch := NewSignalChannel(self, "", allowAll, false, true, false, false, "m", nil)
		assert.NotPanics(t, func() { ch.dispatch(reactionLine("+1555", "👍", self, 100, "")) })
	})

	t.Run("group reaction on agent message prompts", func(t *testing.T) {
		ch := NewSignalChannel(self, "", allowAll, false, true, false, false, "m", nil)
		var got []IncomingReaction
		ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
		ch.dispatch(reactionLine("+1555", "🎉", self, 1700000000100, "grp"))
		require.Len(t, got, 1)
		r := got[0]
		assert.Equal(t, "signal", r.Type)
		assert.Equal(t, "+1555", r.From)
		assert.Equal(t, "grp", r.Channel)
		assert.Equal(t, "1700000000100", r.TargetMessageID)
		assert.Equal(t, self, r.TargetAuthor)
		assert.Equal(t, "🎉", r.Emoji)
		assert.True(t, r.Prompt)
		assert.Equal(t, time.UnixMilli(1700000000500).UTC(), r.ReceivedAt)
	})

	t.Run("reaction on someone else's message does not prompt", func(t *testing.T) {
		ch := NewSignalChannel(self, "", allowAll, false, true, false, false, "m", nil)
		var got []IncomingReaction
		ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
		ch.dispatch(reactionLine("+1555", "👍", "+1777", 100, ""))
		require.Len(t, got, 1)
		assert.Equal(t, "+1555", got[0].Channel)
		assert.False(t, got[0].Prompt)
	})
}
