package channels

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/slack-go/slack"
	"github.com/slack-go/slack/slackevents"
	"github.com/slack-go/slack/socketmode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func TestRunSlackEventWork_RunsQueuedWorkInOrderUntilCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	work := make(chan func())
	done := make(chan struct{})
	go func() {
		runSlackEventWork(ctx, work)
		close(done)
	}()

	ran := make(chan int, 2)
	work <- func() { ran <- 1 }
	work <- func() { ran <- 2 }
	assert.Equal(t, 1, <-ran)
	assert.Equal(t, 2, <-ran)

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runSlackEventWork did not return after the context ended")
	}
}

func TestEnqueueSlackWork(t *testing.T) {
	t.Run("nil work is skipped", func(t *testing.T) {
		work := make(chan func())
		assert.True(t, enqueueSlackWork(context.Background(), work, nil))
	})

	t.Run("work is queued", func(t *testing.T) {
		work := make(chan func(), 1)
		ran := false
		assert.True(t, enqueueSlackWork(context.Background(), work, func() { ran = true }))
		require.Len(t, work, 1)
		(<-work)()
		assert.True(t, ran)
	})

	t.Run("canceled context reports false", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		work := make(chan func())
		assert.False(t, enqueueSlackWork(ctx, work, func() { /* never runs: ctx is already canceled */ }))
	})
}

// pumpTestSlackChannel returns a channel whose socket-mode client reads from
// events, so pumpSocketEvents can run without a websocket.
func pumpTestSlackChannel(events chan socketmode.Event) (*SlackChannel, *LogSink) {
	ch := NewSlackChannel("xapp-token", "xoxb-token", nil, "m", nil)
	ch.sm = &socketmode.Client{Events: events}
	sink := newLogSink()
	ch.SetLogSink(sink)
	return ch, sink
}

func runPump(ctx context.Context, ch *SlackChannel, work chan func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		ch.pumpSocketEvents(ctx, work)
		close(done)
	}()
	return done
}

func waitDone(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return", what)
	}
}

func TestSlackChannel_PumpSocketEvents_ReturnsWhenStreamCloses(t *testing.T) {
	events := make(chan socketmode.Event, 1)
	ch, sink := pumpTestSlackChannel(events)
	work := make(chan func(), 1)

	events <- socketmode.Event{Type: socketmode.EventTypeConnected}
	close(events)
	waitDone(t, runPump(context.Background(), ch, work), "pumpSocketEvents")

	assert.Empty(t, work, "connection events queue no work")
	history := sinkHistory(sink)
	assert.Contains(t, history, "slack: connected")
	assert.Contains(t, history, "slack: event stream closed")
}

func TestSlackChannel_PumpSocketEvents_StopsWhenContextEndsWhileQueuing(t *testing.T) {
	events := make(chan socketmode.Event)
	ch, sink := pumpTestSlackChannel(events)
	work := make(chan func()) // nobody reads, so queuing blocks
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := runPump(ctx, ch, work)

	events <- socketmode.Event{
		Type: socketmode.EventTypeEventsAPI,
		Data: parseSlackEvent(t, slackThreadMessageEvent),
	}
	cancel()
	waitDone(t, done, "pumpSocketEvents")
	assert.NotContains(t, sinkHistory(sink), "event stream closed")
}

func TestSlackChannel_DispatchLogsAckFailure(t *testing.T) {
	ch := newStartTestSlackChannel("http://127.0.0.1:0", nil)
	sink := newLogSink()
	ch.SetLogSink(sink)

	// Slack drops responses of 20KB or more, so the client refuses to send them.
	fn := ch.dispatch(socketmode.Event{
		Type:    socketmode.EventTypeEventsAPI,
		Request: &socketmode.Request{EnvelopeID: strings.Repeat("e", 21*1024)},
		Data:    parseSlackEvent(t, slackThreadMessageEvent),
	})

	assert.NotNil(t, fn, "the event is still handled after a failed ack")
	assert.Contains(t, sinkHistory(sink), "slack: failed to ack event")
}

func TestSlackChannel_HandleReaction_NoHandlerIsNoop(t *testing.T) {
	ch := NewSlackChannel("xapp-token", "xoxb-token", []config.AllowFromEntry{{From: "*", AllowedGroups: "*"}}, "m", nil)
	item := slackevents.Item{Type: "message", Channel: "C1", Timestamp: "1710000000.000100"}

	assert.NotPanics(t, func() { ch.handleReaction("U1", "eyes", "UBOT", item, false) })

	var got []IncomingReaction
	ch.OnReaction(func(r IncomingReaction) { got = append(got, r) })
	ch.handleReaction("U1", "eyes", "UBOT", item, false)
	require.Len(t, got, 1, "the same reaction is delivered once a handler is set")
	assert.Equal(t, "1710000000.000100", got[0].TargetMessageID)
}

func TestSlackChannel_SendReaction(t *testing.T) {
	server, calls := newFakeSlackAPI(t, map[string]string{
		"/reactions.add":    `{"ok":true}`,
		"/reactions.remove": `{"ok":true}`,
	})
	ch := newTestSlackChannel(server.URL)
	ch.channelAliases = map[string]string{"general": "C1"}
	target := ReactionTarget{MessageID: "1710000000.000100"}

	t.Run("unknown emoji", func(t *testing.T) {
		err := ch.SendReaction("C1", target, "not-an-emoji", false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `no reaction name for "not-an-emoji"`)
	})

	t.Run("unresolvable channel", func(t *testing.T) {
		err := ch.SendReaction("  ", target, ":eyes:", false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "slack delivery target is required")
	})

	t.Run("add resolves the channel alias", func(t *testing.T) {
		require.NoError(t, ch.SendReaction("#general", target, ":eyes:", false))
		adds := callsTo(calls(), "/reactions.add")
		require.Len(t, adds, 1)
		assert.Equal(t, "eyes", adds[0].Form.Get("name"))
		assert.Equal(t, "C1", adds[0].Form.Get("channel"))
		assert.Equal(t, "1710000000.000100", adds[0].Form.Get("timestamp"))
	})

	t.Run("remove", func(t *testing.T) {
		require.NoError(t, ch.SendReaction("C1", target, ":eyes:", true))
		removes := callsTo(calls(), "/reactions.remove")
		require.Len(t, removes, 1)
		assert.Equal(t, "eyes", removes[0].Form.Get("name"))
		assert.Equal(t, "C1", removes[0].Form.Get("channel"))
	})

	t.Run("API error is returned", func(t *testing.T) {
		failing, _ := newFakeSlackAPI(t, map[string]string{"/reactions.add": `{"ok":false,"error":"already_reacted"}`})
		ch := newTestSlackChannel(failing.URL)
		err := ch.SendReaction("C1", target, ":eyes:", false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already_reacted")
	})
}

func TestSlackChannel_HandleMessageEvent_ThreadReplyContinuesWithoutMention(t *testing.T) {
	ch, messages := newDedupeTestSlackChannel(t)

	// A top-level group message without a mention is ignored...
	ch.handleMessageEvent(&slackevents.MessageEvent{User: "U1", Channel: "C1", Text: "plain", TimeStamp: "1710000000.000100"})
	assert.Empty(t, messages())

	// ...but a thread reply continues the conversation without one.
	ch.handleMessageEvent(&slackevents.MessageEvent{
		User: "U1", Channel: "C1", Text: "follow up",
		TimeStamp: "1710000001.000100", ThreadTimeStamp: "1710000000.000100",
	})
	got := messages()
	require.Len(t, got, 1)
	assert.Equal(t, "follow up", got[0].Text)
	assert.Equal(t, "1710000000.000100", got[0].ThreadTS)
}

func TestSlackChannel_IgnoreSlackMessage(t *testing.T) {
	ch := NewSlackChannel("xapp-token", "xoxb-token", nil, "m", nil)
	ch.botUserID = "UBOT"
	tests := []struct {
		name string
		msg  slackMessage
		want bool
	}{
		{"from a bot", slackMessage{botID: "B1", from: "U1", channelID: "C1", text: "hi"}, true},
		{"from this bot", slackMessage{from: "UBOT", channelID: "C1", text: "hi"}, true},
		{"no content", slackMessage{from: "U1", channelID: "C1", text: "  "}, true},
		{"no sender", slackMessage{channelID: "C1", text: "hi"}, true},
		{"no channel", slackMessage{from: "U1", text: "hi"}, true},
		{"file only", slackMessage{from: "U1", channelID: "C1", files: []slack.File{{ID: "F1"}}}, false},
		{"attachment only", slackMessage{from: "U1", channelID: "C1", attachments: []slack.Attachment{{Text: "x"}}}, false},
		{"text", slackMessage{from: "U1", channelID: "C1", text: "hi"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ch.ignoreSlackMessage(tt.msg))
		})
	}
}

func TestSlackChannel_EnrichSkipsIncompleteReferences(t *testing.T) {
	server, calls := newFakeSlackAPI(t, nil)
	ch := newTestSlackChannel(server.URL)

	// A thread reply with no channel yields a "current thread" reference that
	// cannot be fetched.
	text := ch.enrichSlackMessageText(context.Background(), "reply", "", "1710000001.000100", "1710000000.000100", nil)

	assert.Equal(t, "reply", text)
	assert.Empty(t, calls(), "an incomplete reference is not fetched")
}

func TestSlackChannel_ExpandSlackAliasEmpty(t *testing.T) {
	ch := NewSlackChannel("xapp-token", "xoxb-token", nil, "m", nil)
	assert.Nil(t, ch.expandSlackAlias("   ", true))
	assert.Equal(t, []string{"*"}, ch.expandSlackAlias(" * ", true))
}
