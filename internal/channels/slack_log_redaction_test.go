package channels

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/slack-go/slack"
	"github.com/slack-go/slack/socketmode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/testenv"
)

const (
	redactionAppToken = "xapp-FAKE-APPTOKEN-5678"
	redactionBotToken = "xoxb-FAKE-SECRET-1234"
)

func assertNoSlackTokens(t *testing.T, logs string) {
	t.Helper()
	assert.NotContains(t, logs, redactionAppToken)
	assert.NotContains(t, logs, redactionBotToken)
	assert.NotContains(t, logs, "FAKE")
}

func redactionSlackConfig(token string) *config.Config {
	return &config.Config{Agents: []config.AgentConfig{{
		Name: "bot",
		Channels: []config.ChannelConfig{{
			Type:  "slack",
			ID:    "dup1",
			URL:   redactionAppToken,
			Token: token,
		}},
	}}}
}

func TestSharedSlackStartFailureDoesNotLogTokens(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	logs := testenv.CaptureLogs(t, slog.LevelDebug)

	mgr := NewManager()
	// An unresolvable auth reference makes the shared connection fail to
	// start while the raw app token is still part of its connection key.
	mgr.Reconcile(context.Background(), redactionSlackConfig("auth:missing_slack_bot"), noopMsgFn)

	out := logs.String()
	assert.Contains(t, out, "channel start failed")
	assert.Contains(t, out, "key=bot/slack/dup1")
	assertNoSlackTokens(t, out)
}

func TestSharedSlackStopDoesNotLogTokens(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	logs := testenv.CaptureLogs(t, slog.LevelDebug)

	cfg := redactionSlackConfig(redactionBotToken)
	connKey := slackConnectionKey(cfg.Agents[0].Channels[0])
	mgr := NewManager()
	mgr.mu.Lock()
	mgr.slack[connKey] = &sharedSlackChannel{
		connKey: connKey,
		keys:    []string{"bot/slack/dup1"},
		ch:      NewSlackChannel(redactionAppToken, redactionBotToken, nil, "", nil),
	}
	mgr.mu.Unlock()

	mgr.Reconcile(context.Background(), &config.Config{Agents: []config.AgentConfig{{Name: "bot"}}}, noopMsgFn)

	out := logs.String()
	assert.Contains(t, out, "channel stopped")
	assert.Contains(t, out, "key=bot/slack/dup1")
	assertNoSlackTokens(t, out)
}

func TestSharedSlackRunErrorDoesNotLogTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
	}))
	t.Cleanup(server.Close)
	logs := testenv.CaptureLogs(t, slog.LevelDebug)

	ch := NewSlackChannel(redactionAppToken, redactionBotToken, nil, "", nil)
	api := slack.New(redactionBotToken, slack.OptionAppLevelToken(redactionAppToken), slack.OptionAPIURL(server.URL+"/"))
	ch.client = api
	ch.sm = socketmode.New(api)

	connKey := slackConnectionKey(config.ChannelConfig{URL: redactionAppToken, Token: redactionBotToken})
	shared := &sharedSlackChannel{
		connKey: connKey,
		keys:    []string{"bot/slack/dup1", "other/slack/dup1"},
		ch:      ch,
	}
	mgr := NewManager()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mgr.runSharedSlack(ctx, shared)
	require.NoError(t, ctx.Err(), "socket mode should fail fast on invalid_auth")

	out := logs.String()
	assert.Contains(t, out, "channel error")
	assert.Contains(t, out, "key=bot/slack/dup1,other/slack/dup1")
	assertNoSlackTokens(t, out)
	mgr.mu.Lock()
	assert.Contains(t, mgr.errors["bot/slack/dup1"], "invalid_auth")
	mgr.mu.Unlock()
}
