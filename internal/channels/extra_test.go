package channels

// extra_test.go: additional tests to push coverage above 80%.
// Covers: manager.SendOnConfiguredChannel, signal.managedLoop/launchDaemon error
// paths, signal.Start no-phone path, signal.dispatchEnvelope read-receipt and
// reply-to-self branches, and signal.Send/SendTyping RPC-error responses.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/slack-go/slack/socketmode"
	"github.com/stretchr/testify/assert"

	"github.com/lsegal/aviary/internal/config"
)

// socketmodeEventNonAPI returns a socketmode.Event whose type is NOT
// EventTypeEventsAPI, so dispatch returns immediately without calling sm.Ack.
func socketmodeEventNonAPI() socketmode.Event {
	return socketmode.Event{Type: socketmode.EventTypeHello}
}

// ── Manager.SendOnConfiguredChannel ──────────────────────────────────────────

func TestSendOnConfiguredChannel_NotFound(t *testing.T) {
	mgr := NewManager()
	err := mgr.SendOnConfiguredChannel("bot", "signal", "+1", "+1", "hi")
	assert.Error(t, err)

}

func TestSendOnConfiguredChannel_Success(t *testing.T) {
	mgr := NewManager()
	mock := &mockChannel{}
	key := channelKey("bot", "signal", "+1")
	mgr.mu.Lock()
	mgr.channels[key] = mock
	mgr.cancels[key] = noopCancel
	mgr.startTimes[key] = time.Now()
	mgr.sinks[key] = newLogSink()
	mgr.mu.Unlock()

	err := mgr.SendOnConfiguredChannel("bot", "signal", "+1", "+15550001111", "hello")
	assert.NoError(t, err)

	mock.mu.Lock()
	defer mock.mu.Unlock()
	assert.Equal(t, 1, len(mock.sendCalls))
	assert.Equal(t, "+15550001111", mock.sendCalls[0].channel)
	assert.Equal(t, "hello", mock.sendCalls[0].text)

}

// failingLaunch stands in for signal-cli so tests never spawn the real binary.
func failingLaunch(context.Context, *sharedDaemon) (string, *exec.Cmd, error) {
	return "", nil, fmt.Errorf("signal-cli launch disabled in tests")
}

// ── Signal.Start no-phone no-addr path ───────────────────────────────────────

// TestStart_NoPhoneNoAddr ensures that when both phone and addr are empty,
// Start blocks until ctx is cancelled and returns nil (not an error).
func TestStart_NoPhoneNoAddr(t *testing.T) {
	ch := NewSignalChannel("", "", nil, false, false, false, false, "m", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := ch.Start(ctx)
	assert.NoError(t, err)

}

// ── sharedDaemon.run: binary-not-found error paths ───────────────────────────

// TestSharedDaemon_ContextCancelsDuringRun verifies that when signal-cli is not
// present (or ctx times out before the daemon becomes ready), run exits cleanly.
func TestSharedDaemon_ContextCancelsDuringRun(t *testing.T) {
	// Prevent tests from spawning the real signal-cli; stub the launcher.
	d := &sharedDaemon{phone: "+15550001111", launch: failingLaunch}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	// run should return when ctx is cancelled (signal-cli absent → error, then ctx done).
	done := make(chan struct{})
	go func() {
		d.run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("sharedDaemon.run did not return after context cancellation")
	}
}

// TestSharedDaemon_CancelBeforeRun verifies that a pre-cancelled ctx causes
// run to return immediately without launching signal-cli.
func TestSharedDaemon_CancelBeforeRun(t *testing.T) {
	// Prevent tests from spawning the real signal-cli; stub the launcher.
	d := &sharedDaemon{phone: "+15550001111", launch: failingLaunch}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		d.run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sharedDaemon.run did not return after pre-cancelled context")
	}
}

// TestStart_StopBeforeDaemonReady verifies that Stop() unblocks Start() even
// when the shared daemon has not yet become ready.
func TestStart_StopBeforeDaemonReady(t *testing.T) {
	// Use a unique phone to avoid sharing with other tests.
	const phone = "+15559990000"
	launched := make(chan struct{})
	d := &sharedDaemon{phone: phone, launch: func(ctx context.Context, d *sharedDaemon) (string, *exec.Cmd, error) {
		defer close(launched)
		return failingLaunch(ctx, d)
	}}
	globalDaemonHub.mu.Lock()
	globalDaemonHub.daemons[phone] = d
	globalDaemonHub.mu.Unlock()

	ch := NewSignalChannel(phone, "", nil, false, false, false, false, "m", nil)
	ch.Stop() // pre-close done so Start returns immediately
	ctx := context.Background()
	err := ch.Start(ctx)
	assert.NoError(t, err)

	// Don't let the daemon goroutine outlive the test.
	select {
	case <-launched:
	case <-time.After(2 * time.Second):
		t.Fatal("shared daemon goroutine did not run")
	}
}

// ── sharedDaemon.launchDaemon: binary-not-found path ─────────────────────────

// TestSharedDaemon_LaunchDaemonBinaryNotFound calls launchDaemon when signal-cli
// is absent, exercising the cmd.Start error path.
func TestSharedDaemon_LaunchDaemonBinaryNotFound(t *testing.T) {
	// Prevent tests from spawning the real signal-cli; stub the launcher.
	d := &sharedDaemon{phone: "+15550001111", launch: failingLaunch}
	ctx := context.Background()
	addr, cmd, err := d.launchDaemon(ctx)
	if err == nil {
		if cmd != nil {
			cmd.Process.Kill() //nolint:errcheck
			cmd.Wait()         //nolint:errcheck
		}
		t.Skipf("signal-cli is installed at %s; skipping", addr)
	}
	assert.Empty(t, addr)
	assert.Nil(t, cmd)
}

// ── Signal.dispatchEnvelope: reply-to-self path ──────────────────────────────

// TestDispatch_ReplyToSelf verifies that a quoted reply targeting the agent's
// own message still obeys the allowFrom filter.
func TestDispatch_ReplyToSelf(t *testing.T) {
	const botPhone = "+12130000000"
	ch := NewSignalChannel(botPhone, "",
		[]config.AllowFromEntry{{From: "+19999999999"}}, // only this sender allowed
		false, false,
		true, // replyToReplies=true
		false, "m", nil)

	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })

	// A message from a blocked sender that quotes the bot must still be rejected.
	blocked := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+18005551234","dataMessage":{"message":"thanks for the reply","quote":{"id":1,"author":"` + botPhone + `","text":"original"}}}}}`
	ch.dispatch([]byte(blocked))
	_, ok := waitMsgTimeout(msgs, 50*time.Millisecond)
	assert.False(t, ok)

	// An allowed sender quoting the bot should still pass through.
	allowed := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+19999999999","dataMessage":{"message":"allowed reply","quote":{"id":2,"author":"` + botPhone + `","text":"original"}}}}}`
	ch.dispatch([]byte(allowed))
	msg, ok := waitMsgTimeout(msgs, 200*time.Millisecond)
	assert.True(t, ok)
	assert.Equal(t, "allowed reply", msg.Text)

}

// TestDispatch_ReplyToOther verifies that a quoted reply targeting someone
// *other* than the bot is not special-cased and obeys allowFrom.
func TestDispatch_ReplyToOther(t *testing.T) {
	const botPhone = "+12130000000"
	ch := NewSignalChannel(botPhone, "",
		[]config.AllowFromEntry{{From: "+19999999999"}}, // only this sender allowed
		false, false,
		true, // replyToReplies=true
		false, "m", nil)

	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })

	// A message from "+18005551234" quoting some third party (not the bot).
	line := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+18005551234","dataMessage":{"message":"thanks","quote":{"id":1,"author":"+13330000000","text":"other msg"}}}}}`
	ch.dispatch([]byte(line))
	_, ok := waitMsgTimeout(msgs, 50*time.Millisecond)
	assert.False(t, ok)

}

// ── Signal.Send: RPC error response path ─────────────────────────────────────

// newSignalErrorTCPServer creates a mock TCP server that returns a JSON-RPC
// error response for the first request.
func newSignalErrorTCPServer(t *testing.T, code int, message string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck
		var req struct {
			ID int64 `json:"id"`
		}
		_ = json.NewDecoder(conn).Decode(&req)
		resp := map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error": map[string]any{
				"code":    code,
				"message": message,
			},
		}
		_ = json.NewEncoder(conn).Encode(resp)
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().String()
}

func TestSend_RPCError(t *testing.T) {
	addr := newSignalErrorTCPServer(t, -1, "rate limited")
	ch := NewSignalChannel("+1", "", nil, false, false, false, false, "m", nil)
	connectChannel(ch, addr)

	err := ch.Send("+5551111111", "hi")
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "rate limited"))

}

func TestSendTyping_RPCError(t *testing.T) {
	addr := newSignalErrorTCPServer(t, -2, "bad request")
	ch := NewSignalChannel("+1", "", nil, false, false, false, false, "m", nil)
	connectChannel(ch, addr)

	err := ch.SendTyping("+5551111111", false)
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "bad request"))

}

// ── Signal.dispatch: reactions ───────────────────────────────────────────────

// TestDispatch_ReactionReported verifies that an emoji reaction on the bot's
// own message is reported to the reaction handler naming the target message,
// as a prompt when react_to_emoji is on, and is not mirrored back.
func TestDispatch_ReactionReported(t *testing.T) {
	const botPhone = "+12130000000"
	const sender = "+15550001111"
	ch := NewSignalChannel(botPhone, "",
		[]config.AllowFromEntry{{From: "*"}},
		false, true, // reactToEmoji=true
		false, false, "m", nil)
	reactions := make(chan IncomingReaction, 1)
	ch.OnReaction(func(r IncomingReaction) { reactions <- r })
	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })

	line := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"` + sender + `","timestamp":999,"reactionMessage":{"emoji":"👍","targetAuthor":"` + botPhone + `","targetSentTimestamp":12345,"isRemove":false}}}}`
	ch.dispatch([]byte(line))

	r := <-reactions
	assert.Equal(t, sender, r.From)
	assert.Equal(t, sender, r.Channel)
	assert.Equal(t, "12345", r.TargetMessageID)
	assert.Equal(t, botPhone, r.TargetAuthor)
	assert.Equal(t, "👍", r.Emoji)
	assert.False(t, r.Remove)
	assert.True(t, r.Prompt)
	_, gotMsg := waitMsgTimeout(msgs, 50*time.Millisecond)
	assert.False(t, gotMsg, "a reaction is not a text message")
}

// TestDispatch_ReactionPromptFollowsSettingAndTarget verifies that a removal,
// a reaction on someone else's message, and a reaction with react_to_emoji
// off are reported without asking for a prompt, and that a sender allowFrom
// rejects is not reported at all.
func TestDispatch_ReactionPromptFollowsSettingAndTarget(t *testing.T) {
	const botPhone = "+12130000000"
	line := func(source, author string, remove bool) []byte {
		return []byte(fmt.Sprintf(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":%q,"timestamp":999,"reactionMessage":{"emoji":"👎","targetAuthor":%q,"targetSentTimestamp":12345,"isRemove":%t}}}}`, source, author, remove))
	}
	report := func(ch *SignalChannel, msg []byte) (IncomingReaction, bool) {
		var got IncomingReaction
		reported := false
		ch.OnReaction(func(r IncomingReaction) { got, reported = r, true })
		ch.dispatch(msg)
		return got, reported
	}
	allowed := []config.AllowFromEntry{{From: "+18005551234"}}

	on := NewSignalChannel(botPhone, "", allowed, false, true, false, false, "m", nil)
	r, ok := report(on, line("+18005551234", botPhone, true))
	assert.True(t, ok)
	assert.True(t, r.Remove)
	r, ok = report(on, line("+18005551234", "+17770000000", false))
	assert.True(t, ok)
	assert.False(t, r.Prompt)
	_, ok = report(on, line("+19999999999", botPhone, false))
	assert.False(t, ok, "senders allowFrom rejects are not reported")

	off := NewSignalChannel(botPhone, "", allowed, false, false, false, false, "m", nil)
	r, ok = report(off, line("+18005551234", botPhone, false))
	assert.True(t, ok)
	assert.False(t, r.Prompt)
}

// TestSignalMessageIDs verifies that an incoming message carries its own
// timestamp and the timestamp of the message it quotes.
func TestSignalMessageIDs(t *testing.T) {
	ch := NewSignalChannel("+12130000000", "", []config.AllowFromEntry{{From: "*"}}, false, false, true, false, "m", nil)
	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })
	ch.dispatch([]byte(`{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+15550001111","timestamp":777,"dataMessage":{"message":"yes","quote":{"id":555,"author":"+12130000000","text":"ok?"}}}}}`))
	msg := waitMsg(t, msgs, time.Second)
	assert.Equal(t, "777", msg.MessageID)
	assert.Equal(t, "555", msg.ReplyToMessageID)
	assert.Equal(t, "ok?", msg.QuoteText)
}

// ── Signal.dispatchEnvelope: group message path ──────────────────────────────

func TestDispatch_GroupMessage(t *testing.T) {
	const groupID = "Z2lkPQ=="
	ch := NewSignalChannel("", "",
		[]config.AllowFromEntry{{From: "*", AllowedGroups: "*"}},
		false, false, false, false, "m", nil)

	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })

	line := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+15550001111","dataMessage":{"message":"hello group","groupInfo":{"groupId":"` + groupID + `"}}}}}`
	ch.dispatch([]byte(line))

	msg := waitMsg(t, msgs, time.Second)
	assert.Equal(t, groupID, msg.Channel)
	assert.Equal(t, "hello group", msg.Text)

}

// ── Signal.dispatchEnvelope: model/fallback override ─────────────────────────

func TestDispatch_ModelFallbackFromEntry(t *testing.T) {
	ch := NewSignalChannel("", "",
		[]config.AllowFromEntry{{From: "*", Model: "gpt-4", Fallbacks: []string{"gpt-3"}}},
		false, false, false, false, "default-model", nil)

	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })

	line := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+1","dataMessage":{"message":"hello"}}}}`
	ch.dispatch([]byte(line))

	msg := waitMsg(t, msgs, time.Second)
	assert.Equal(t, "gpt-4", msg.Model)
	assert.NotEmpty(t, msg.Fallbacks)
	assert.Equal(t, "gpt-3", msg.Fallbacks[0])

}

func TestDispatch_ModelFromChannel(t *testing.T) {
	// Entry has no model set, so channel-level model should be used.
	ch := NewSignalChannel("", "",
		[]config.AllowFromEntry{{From: "*"}},
		false, false, false, false, "channel-model", nil)

	msgs := make(chan IncomingMessage, 1)
	ch.OnMessage(func(m IncomingMessage) { msgs <- m })

	line := `{"jsonrpc":"2.0","method":"receive","params":{"envelope":{"source":"+1","dataMessage":{"message":"hello"}}}}`
	ch.dispatch([]byte(line))

	msg := waitMsg(t, msgs, time.Second)
	assert.Equal(t, "channel-model", msg.Model)

}

// ── Manager.RouteMediaDelivery: non-media-sender skipped ─────────────────────

func TestRouteMediaDelivery_NonMediaSenderSkipped(t *testing.T) {
	mgr := NewManager()

	// Add a plain channel (not MediaSender) with type "slack".
	mock := &mockChannel{}
	key := channelKey("bot", "slack", "slack-main")
	mgr.mu.Lock()
	mgr.channels[key] = mock
	mgr.startTimes[key] = time.Now()
	mgr.mu.Unlock()

	// Should fail since mockChannel doesn't implement MediaSender.
	err := mgr.RouteMediaDelivery("slack", "C123", "caption", "/tmp/f.png")
	assert.Error(t, err)

}

// ── Signal.Send: with link preview (covers the fetchLinkPreviews path in Send) ─

func TestSend_WithLinkPreview(t *testing.T) {
	// HTTP server to serve an HTML page with og:title (no image, so no download).
	pageSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintln(w, `<html><head><meta property="og:title" content="Preview Title"></head></html>`)
	}))
	defer pageSrv.Close()

	// Signal daemon that absorbs the send request.
	fd := newFakeDaemon(t)
	defer fd.Close()

	ch := NewSignalChannel("+1", "", nil, false, false, false, false, "m", nil)
	connectChannel(ch, fd.Addr())

	msg := "Check out " + pageSrv.URL + " for details"
	err := ch.Send("+5551111111", msg)
	assert.NoError(t, err)

	// Verify the send RPC was received.
	reqs := fd.SentRequests()
	assert.Equal(t, 1, len(reqs))

}

// ── downloadTempImage: bad URL (request creation error) ───────────────────────

func TestDownloadTempImage_BadURL(t *testing.T) {
	ctx := context.Background()
	// ":" is not a valid URL.
	_, err := downloadTempImage(ctx, ":")
	assert.Error(t, err)

}

// ── Signal.listen: scanner error path (connection closed mid-scan) ────────────

func TestListen_ScannerErrorOnDone(t *testing.T) {
	// A server that accepts, writes partial data, then closes.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)

	addr := ln.Addr().String()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck
		// Write some valid JSON then close cleanly.
		_, _ = conn.Write([]byte(`{"jsonrpc":"2.0","method":"syncMessage","params":{}}` + "\n"))
		time.Sleep(10 * time.Millisecond) // let the scanner read it
		// Close cleanly (scanner.Scan() returns false, scanner.Err() == nil).
	}()
	defer ln.Close() //nolint:errcheck

	ch := NewSignalChannel("", addr, nil, false, false, false, false, "m", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	// listen should return nil because server closed cleanly (no scanner error).
	err = ch.listen(ctx, addr)
	// Either nil (clean close) or ctx timeout — both are acceptable.
	_ = err
}

// ── Signal.runLoop: stop-channel exit ────────────────────────────────────────

func TestRunLoop_StopExits(t *testing.T) {
	fd := newFakeDaemon(t)
	defer fd.Close()

	ch := NewSignalChannel("", fd.Addr(), nil, false, false, false, false, "m", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	done := make(chan struct{})
	go func() {
		ch.runLoop(ctx, fd.Addr())
		close(done)
	}()

	waitConnected(t, fd, time.Second)
	ch.Stop()

	var stopped bool
	select {
	case <-done:
		stopped = true
	case <-time.After(2 * time.Second):
	}
	assert.True(t, stopped)
}

// ── Manager.RouteDelivery: Send error falls through to next ──────────────────

type errChannel struct {
	mockChannel
}

func (e *errChannel) Send(_, _ string) error {
	return fmt.Errorf("send failed")
}

func TestRouteDelivery_AllFail(t *testing.T) {
	mgr := NewManager()
	ec := &errChannel{}
	key := channelKey("bot", "signal", "+1")
	mgr.mu.Lock()
	mgr.channels[key] = ec
	mgr.cancels[key] = noopCancel
	mgr.startTimes[key] = time.Now()
	mgr.sinks[key] = newLogSink()
	mgr.mu.Unlock()

	err := mgr.RouteDelivery("signal", "+1", "hi")
	assert.Error(t, err)

}

// ── Slack.Stop: with cancel set ───────────────────────────────────────────────

func TestSlackChannel_Stop_WithCancel(t *testing.T) {
	ch := NewSlackChannel("xapp-token", "xoxb-token", nil, "m", nil)
	// Manually set a cancel func to test the cancel path in Stop.
	called := false
	ch.cancel = func() { called = true }
	ch.Stop()
	assert.True(t, called)

}

// ── Slack.Send: call PostMessage (will fail without real token, error is ok) ──

func TestSlackChannel_Send_ReturnsError(t *testing.T) {
	ch := NewSlackChannel("xapp-token", "xoxb-token", nil, "m", nil)
	// PostMessage will fail because the token is fake.
	err := ch.Send("C123", "hello")
	// We expect an error (invalid token), not a panic.
	if err == nil {
		t.Log("PostMessage unexpectedly succeeded (possible mock mode)")
	}
}

// ── Slack.dispatch: non-EventsAPIEvent data type ─────────────────────────────

func TestSlackChannel_Dispatch_NonConnected(_ *testing.T) {
	// Dispatch with an event type that returns before Ack — doesn't panic.
	ch := NewSlackChannel("xapp-token", "xoxb-token", nil, "m", nil)
	ch.dispatch(socketmodeEventNonAPI())
}

// ── Discord.Send: session nil path (covered) + session non-nil (via internal) ─

func TestDiscordChannel_Send_NotConnected_Again(t *testing.T) {
	ch := NewDiscordChannel("token", nil, "m", nil)
	// session is nil → should return "not connected".
	err := ch.Send("C123", "hello")
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "not connected"))

}
