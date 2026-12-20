package channels

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// scriptedChannel is a fake Channel that implements none of the optional
// channel interfaces. When release is set, Start ignores its context and
// returns only once release is closed, like a channel slow to shut down.
type scriptedChannel struct {
	mu      sync.Mutex
	stops   int
	msgFn   func(IncomingMessage)
	release chan struct{}
}

func (c *scriptedChannel) Start(ctx context.Context) error {
	if c.release != nil {
		<-c.release
		return nil
	}
	<-ctx.Done()
	return nil
}

func (c *scriptedChannel) Stop() {
	c.mu.Lock()
	c.stops++
	c.mu.Unlock()
}

func (c *scriptedChannel) stopCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stops
}

func (c *scriptedChannel) Send(string, string) error { return nil }

func (c *scriptedChannel) OnMessage(fn func(IncomingMessage)) {
	c.mu.Lock()
	c.msgFn = fn
	c.mu.Unlock()
}

// reactiveChannel is a scriptedChannel that also reports native reactions.
type reactiveChannel struct {
	scriptedChannel
	reactionFn func(IncomingReaction)
}

func (c *reactiveChannel) OnReaction(fn func(IncomingReaction)) {
	c.mu.Lock()
	c.reactionFn = fn
	c.mu.Unlock()
}

func (c *reactiveChannel) reactionHandler() func(IncomingReaction) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reactionFn
}

// stubNewChannel makes the Manager create channels with fn for the test.
func stubNewChannel(t *testing.T, fn func(cc config.ChannelConfig) Channel) {
	t.Helper()
	orig := newChannel
	newChannel = func(cc config.ChannelConfig, _ string, _ []string) Channel { return fn(cc) }
	t.Cleanup(func() { newChannel = orig })
}

// syncBuffer is a bytes.Buffer safe for concurrent log writes.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureWarnings routes slog output to a buffer for the test.
func captureWarnings(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	orig := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(orig) })
	return buf
}

func TestManager_ReactionHandlerWiredToReceivers(t *testing.T) {
	useTempDataDir(t)
	created := map[string]Channel{}
	stubNewChannel(t, func(cc config.ChannelConfig) Channel {
		var ch Channel = &scriptedChannel{}
		if cc.Type == "reactive" {
			ch = &reactiveChannel{}
		}
		created[cc.Type] = ch
		return ch
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type reported struct {
		agent, typ, id string
		ch             Channel
		r              IncomingReaction
	}
	var got []reported
	mgr := NewManager()
	defer mgr.Stop()
	mgr.SetReactionHandler(func(agentName, channelType, configuredID string, ch Channel, r IncomingReaction) {
		got = append(got, reported{agentName, channelType, configuredID, ch, r})
	})
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{{
		Name:     "bot",
		Channels: []config.ChannelConfig{{Type: "reactive", ID: "r"}, {Type: "plain", ID: "p"}},
	}}}, noopMsgFn)

	reactive := created["reactive"].(*reactiveChannel)
	fire := reactive.reactionHandler()
	require.NotNil(t, fire, "a reaction-reporting channel gets the manager's handler")
	fire(IncomingReaction{Channel: "C1", From: "U1", Emoji: "👍"})

	require.Len(t, got, 1)
	assert.Equal(t, "bot", got[0].agent)
	assert.Equal(t, "reactive", got[0].typ)
	assert.Equal(t, "r", got[0].id)
	assert.Same(t, reactive, got[0].ch)
	assert.Equal(t, "👍", got[0].r.Emoji)

	err := mgr.SendReactionOnConfiguredChannel("bot", "plain", "p", "C1", ReactionTarget{MessageID: "m1"}, "👍", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support reactions")
}

func TestManager_NoReactionHandlerLeavesReceiversUnwired(t *testing.T) {
	useTempDataDir(t)
	reactive := &reactiveChannel{}
	stubNewChannel(t, func(config.ChannelConfig) Channel { return reactive })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr := NewManager()
	defer mgr.Stop()
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Channels: []config.ChannelConfig{{Type: "reactive", ID: "r"}},
	}}}, noopMsgFn)

	assert.Nil(t, reactive.reactionHandler())
}

func TestManager_SharedSlackReactionHandler(t *testing.T) {
	useTempDataDir(t)
	ctx := cancelledContext()
	var agents []string
	mgr := NewManager()
	defer mgr.Stop()
	mgr.SetReactionHandler(func(agentName, channelType, _ string, _ Channel, r IncomingReaction) {
		agents = append(agents, agentName+":"+channelType+":"+r.Channel)
	})
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{
		slackAgent("Ony", "C1"),
		slackAgent("Coder", "C2"),
	}}, noopMsgFn)
	key := channelKey("Ony", "slack", "UBOT")
	waitSlackStopped(t, mgr, key)

	mgr.mu.Lock()
	ch := mgr.channels[key].(*SlackChannel)
	mgr.mu.Unlock()
	ch.handlerMu.Lock()
	fire := ch.reactionHandler
	ch.handlerMu.Unlock()
	require.NotNil(t, fire)

	fire(IncomingReaction{From: "U9", Channel: "C1", Emoji: "👍"})
	fire(IncomingReaction{From: "U9", Channel: "C2", Emoji: "👍"})

	assert.Equal(t, []string{"Ony:slack:C1", "Coder:slack:C2"}, agents,
		"each reaction goes only to the agent whose allowFrom covers that conversation")
}

func TestManager_StartSharedSlackWithoutSpecs(t *testing.T) {
	mgr := NewManager()
	mgr.mu.Lock()
	defer mgr.mu.Unlock()

	require.NoError(t, mgr.startSharedSlackLocked(context.Background(), "slack/xapp/xoxb", nil, noopMsgFn))
	assert.Empty(t, mgr.slack)
	assert.Empty(t, mgr.channels)
}

func TestManager_StopStopsSharedChannelOnce(t *testing.T) {
	mgr := NewManager()
	shared := &scriptedChannel{}
	cancels := 0
	mgr.mu.Lock()
	for _, key := range []string{"a/slack/UBOT", "b/slack/UBOT"} {
		mgr.channels[key] = shared
		mgr.cancels[key] = func() { cancels++ }
	}
	mgr.mu.Unlock()

	mgr.Stop()

	assert.Equal(t, 1, shared.stopCount(), "a channel behind several keys is stopped once")
	assert.Equal(t, 1, cancels)
	assert.Empty(t, mgr.channels)
	assert.Empty(t, mgr.cancels)
}

func TestManager_ReconcileForgetsStaleSlackAlias(t *testing.T) {
	useTempDataDir(t)
	ctx := cancelledContext()
	mgr := NewManager()
	defer mgr.Stop()

	cfg := &config.Config{Agents: []config.AgentConfig{slackAgent("Ony", "C1")}}
	key := channelKey("Ony", "slack", "UBOT")
	connKey := slackConnectionKey(config.ChannelConfig{Token: "xoxb-token", URL: "xapp-token"})
	mgr.Reconcile(ctx, cfg, noopMsgFn)
	waitSlackStopped(t, mgr, key)

	// A key left aliasing the connection without being configured anymore.
	stale := channelKey("Gone", "slack", "UBOT")
	mgr.mu.Lock()
	shared := mgr.slack[connKey]
	require.NotNil(t, shared)
	mgr.channels[stale] = shared.ch
	mgr.sinks[stale] = shared.sink
	mgr.startTimes[stale] = shared.started
	mgr.errors[stale] = "old failure"
	mgr.slackAlias[stale] = connKey
	mgr.mu.Unlock()

	mgr.Reconcile(ctx, cfg, noopMsgFn)

	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	assert.NotContains(t, mgr.channels, stale)
	assert.NotContains(t, mgr.sinks, stale)
	assert.NotContains(t, mgr.startTimes, stale)
	assert.NotContains(t, mgr.errors, stale)
	assert.NotContains(t, mgr.slackAlias, stale)
	assert.Same(t, shared, mgr.slack[connKey], "the connection still in use keeps running")
	assert.Same(t, shared.ch, mgr.channels[key])
}

func TestManager_StopChannelOnSlackAliasStopsConnection(t *testing.T) {
	useTempDataDir(t)
	ctx := cancelledContext()
	mgr := NewManager()
	defer mgr.Stop()

	onyKey := channelKey("Ony", "slack", "UBOT")
	coderKey := channelKey("Coder", "slack", "UBOT")
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{
		slackAgent("Ony", "C1"),
		slackAgent("Coder", "C2"),
	}}, noopMsgFn)
	waitSlackStopped(t, mgr, onyKey)

	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	require.Len(t, mgr.slack, 1)

	mgr.stopSharedSlackLocked("slack/unknown/connection")
	assert.Len(t, mgr.slack, 1, "an unknown connection key changes nothing")
	assert.Contains(t, mgr.channels, onyKey)

	mgr.stopChannelLocked(onyKey)
	assert.Empty(t, mgr.slack)
	assert.Empty(t, mgr.slackAlias)
	assert.NotContains(t, mgr.channels, onyKey)
	assert.NotContains(t, mgr.channels, coderKey, "stopping one alias stops the whole shared connection")
}

func TestManager_RestartTimesOutWaitingForOldChannel(t *testing.T) {
	useTempDataDir(t)
	origTimeout := restartStopTimeout
	restartStopTimeout = 20 * time.Millisecond
	t.Cleanup(func() { restartStopTimeout = origTimeout })

	stuck := &scriptedChannel{release: make(chan struct{})}
	t.Cleanup(func() { close(stuck.release) })
	var created []*scriptedChannel
	stubNewChannel(t, func(config.ChannelConfig) Channel {
		if len(created) == 0 {
			created = append(created, stuck)
			return stuck
		}
		ch := &scriptedChannel{}
		created = append(created, ch)
		return ch
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr := NewManager()
	defer mgr.Stop()
	key := channelKey("bot", "fake", "f")
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Channels: []config.ChannelConfig{{Type: "fake", ID: "f"}},
	}}}, noopMsgFn)
	logs := captureWarnings(t)

	require.NoError(t, mgr.Restart(ctx, key, noopMsgFn))

	require.Len(t, created, 2)
	assert.Equal(t, 1, stuck.stopCount())
	mgr.mu.Lock()
	assert.Same(t, created[1], mgr.channels[key], "the replacement starts even though the old channel never stopped")
	mgr.mu.Unlock()
	assert.Contains(t, logs.String(), "channel did not stop before restart")
}

func TestManager_RestartFailsWhenSpecRemovedWhileWaiting(t *testing.T) {
	useTempDataDir(t)
	stuck := &scriptedChannel{release: make(chan struct{})}
	starts := 0
	stubNewChannel(t, func(config.ChannelConfig) Channel {
		starts++
		return stuck
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr := NewManager()
	defer mgr.Stop()
	key := channelKey("bot", "fake", "f")
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Channels: []config.ChannelConfig{{Type: "fake", ID: "f"}},
	}}}, noopMsgFn)

	result := make(chan error, 1)
	go func() { result <- mgr.Restart(ctx, key, noopMsgFn) }()

	// Restart has stopped the old channel and is waiting for its Start to return.
	require.Eventually(t, func() bool {
		mgr.mu.Lock()
		defer mgr.mu.Unlock()
		_, running := mgr.channels[key]
		return !running
	}, 5*time.Second, 5*time.Millisecond)
	mgr.mu.Lock()
	delete(mgr.specs, key)
	mgr.mu.Unlock()
	close(stuck.release)

	err := <-result
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.Equal(t, 1, starts, "no replacement is started for a removed channel")
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	assert.NotContains(t, mgr.channels, key)
}

func TestManager_RestartReportsUnresolvableAuthRef(t *testing.T) {
	useTempDataDir(t)
	stubNewChannel(t, func(config.ChannelConfig) Channel {
		t.Fatal("no channel is created when its auth ref cannot be resolved")
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr := NewManager()
	defer mgr.Stop()
	key := channelKey("bot", "discord", "d")
	mgr.Reconcile(ctx, &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Channels: []config.ChannelConfig{{Type: "discord", ID: "d", Token: "auth:missing_discord_token"}},
	}}}, noopMsgFn)
	assert.Empty(t, mgr.List())

	err := mgr.Restart(ctx, key, noopMsgFn)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolve channel auth refs")
	assert.Contains(t, err.Error(), "auth:missing_discord_token")
	assert.Empty(t, mgr.List())
}

func TestResolveChannelAuthRefs_CorruptCredentialStore(t *testing.T) {
	useTempDataDir(t)
	dir := store.SubDir(store.DirAuth)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "credentials.json"), []byte("{not json"), 0o600))

	cc := config.ChannelConfig{Type: "slack", Token: "auth:slack_bot_token", URL: "xapp-token"}
	resolved, err := resolveChannelAuthRefs(cc)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "corrupt")
	assert.Equal(t, cc, resolved, "the config is returned unresolved")
}

func TestLogGroupChatToSession_SessionUnavailable(t *testing.T) {
	useTempDataDir(t)
	// A file where the agent's sessions directory belongs makes the session
	// impossible to create.
	agentDir := store.AgentDir("bot")
	require.NoError(t, os.MkdirAll(agentDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(agentDir, "sessions"), nil, 0o600))
	appended := false
	orig := appendGroupChatMessage
	appendGroupChatMessage = func(string, string, domain.MessageRole, string, *domain.MessageSender) error {
		appended = true
		return nil
	}
	t.Cleanup(func() { appendGroupChatMessage = orig })
	logs := captureWarnings(t)

	logGroupChatToSession("bot", "signal:group", IncomingMessage{From: "+1", Text: "hi"})

	assert.False(t, appended, "nothing is appended without a session")
	assert.Contains(t, logs.String(), "failed to get session for chat history")
}

func TestLogGroupChatToSession_AppendFailure(t *testing.T) {
	useTempDataDir(t)
	type call struct {
		agent, session, text string
		role                 domain.MessageRole
		sender               *domain.MessageSender
	}
	var calls []call
	orig := appendGroupChatMessage
	appendGroupChatMessage = func(agentID, sessionID string, role domain.MessageRole, content string, sender *domain.MessageSender) error {
		calls = append(calls, call{agentID, sessionID, content, role, sender})
		return errors.New("disk full")
	}
	t.Cleanup(func() { appendGroupChatMessage = orig })
	logs := captureWarnings(t)

	logGroupChatToSession("bot", "signal:group", IncomingMessage{From: "+1", SenderName: "Ann", Text: "  hi there  "})

	require.Len(t, calls, 1)
	assert.Equal(t, "bot", calls[0].agent)
	assert.Equal(t, "signal:group", calls[0].session)
	assert.Equal(t, "hi there", calls[0].text)
	assert.Equal(t, domain.MessageRoleUser, calls[0].role)
	assert.Equal(t, domain.NewMessageSender("+1", "Ann", false), calls[0].sender)
	assert.Contains(t, logs.String(), "failed to log group chat message")
	assert.Contains(t, logs.String(), "disk full")
}
