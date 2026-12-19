package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

func callList(t *testing.T, d *Dispatcher, tool string, args map[string]any) []map[string]any {
	t.Helper()
	out, err := d.CallTool(context.Background(), tool, args)
	require.NoError(t, err)
	var result []map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	return result
}

func listedNames(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		name, _ := r["name"].(string)
		out = append(out, name)
	}
	return out
}

func TestChannelToolsLifecycle(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)

	created := callJSON(t, d, "channel_create", map[string]any{"agent": "bot", "name": "Team Slack", "type": "slack"})
	sessionID, _ := created["session_id"].(string)
	require.NotEmpty(t, sessionID)
	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Channels, 1)
	ch := cfg.Agents[0].Channels[0]
	assert.Equal(t, "Team Slack", ch.Name)
	assert.Equal(t, "team-slack", ch.ID)
	assert.False(t, config.BoolOr(ch.Enabled, true), "a new channel starts disabled")
	toolCallContains(t, d, "channel_create", map[string]any{"agent": "bot", "name": "team slack", "type": "slack"}, "already has a channel")
	toolCallContains(t, d, "channel_create", map[string]any{"agent": "bot", "name": "X", "type": "irc"}, "does not equal any of")

	// Its session lives under the channel, not Chats.
	own := callList(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "Team Slack"})
	require.Len(t, own, 1)
	assert.Equal(t, sessionID, own[0]["id"])
	assert.Equal(t, true, own[0]["own"])
	assert.NotContains(t, listedNames(callList(t, d, "session_list", map[string]any{"agent": "bot"})), "channel:slack:team-slack")

	// A task delivering to the channel follows a rename; the session stays.
	cfg.Agents[0].Tasks = []config.TaskConfig{{Name: "report", Schedule: "0 * * * *", Prompt: "x", Target: "channel:Team Slack"}}
	require.NoError(t, config.Save("", cfg))
	callText(t, d, "channel_rename", map[string]any{"agent": "bot", "channel": "Team Slack", "new_name": "Ops"})
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "Ops", cfg.Agents[0].Channels[0].Name)
	assert.Equal(t, "channel:Ops", cfg.Agents[0].Tasks[0].Target)
	renamed := callList(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "Ops"})
	require.Len(t, renamed, 1)
	assert.Equal(t, sessionID, renamed[0]["id"])

	// It enables and disables in place.
	toolCallContains(t, d, "channel_update", map[string]any{"agent": "bot", "channel": "Ops"}, `missing properties: ["enabled"]`)
	toolCallContains(t, d, "channel_update", map[string]any{"agent": "bot", "channel": "Nope", "enabled": true}, "no channel named")
	callText(t, d, "channel_update", map[string]any{"agent": "bot", "channel": "Ops", "enabled": true})
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.True(t, config.BoolOr(cfg.Agents[0].Channels[0].Enabled, true))
	callText(t, d, "channel_update", map[string]any{"agent": "bot", "channel": "ops", "enabled": false})
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.False(t, config.BoolOr(cfg.Agents[0].Channels[0].Enabled, true))

	// Removing it without delete_data keeps the session as a regular chat.
	callText(t, d, "channel_remove", map[string]any{"agent": "bot", "channel": "Ops"})
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Channels)
	assert.Empty(t, cfg.Agents[0].Tasks[0].Target, "its delivery target is cleared")
	var titles []string
	for _, s := range callList(t, d, "session_list", map[string]any{"agent": "bot"}) {
		title, _ := s["title"].(string)
		titles = append(titles, title)
	}
	assert.Contains(t, titles, "Ops (archived)")
}

// A channel added with a name whose derived ID differs from an existing
// channel's ID only in case gets its own session, and the existing channel
// keeps its own (#3053). On case-insensitive filesystems, the macOS and
// Windows defaults, IDs that differ only in case map to the same session
// files, so this runs in the Go matrix on those platforms too.
func TestChannelCreateCaseOnlyIDKeepsOriginalSession(t *testing.T) {
	off := false
	cfg := botConfig()
	cfg.Agents[0].Channels = []config.ChannelConfig{{Type: "slack", ID: "Alerts", Enabled: &off}}
	setupSchedulerDeps(t, cfg)
	d := NewDispatcher("https://localhost:16677", "")

	original := callList(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "Alerts"})
	require.Len(t, original, 1)
	originalID, _ := original[0]["id"].(string)

	created := callJSON(t, d, "channel_create", map[string]any{"agent": "bot", "name": "alerts!", "type": "slack"})
	ch, _ := created["channel"].(map[string]any)
	id, _ := ch["id"].(string)
	require.NotEmpty(t, id)
	assert.False(t, strings.EqualFold(id, "Alerts"), "derived ID %q collides with Alerts ignoring case", id)
	createdID, _ := created["session_id"].(string)
	assert.NotEqual(t, originalID, createdID, "the new channel gets its own session")

	added := callList(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "alerts!"})
	require.Len(t, added, 1)
	assert.Equal(t, createdID, added[0]["id"])
	assert.Equal(t, true, added[0]["own"])
	kept := callList(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "Alerts"})
	require.Len(t, kept, 1)
	assert.Equal(t, originalID, kept[0]["id"])
	assert.Equal(t, true, kept[0]["own"])

	// The original session still delivers through the original channel.
	target, err := store.ReadSessionChannels("bot", originalID)
	require.NoError(t, err)
	require.NotEmpty(t, target.Channels)
	assert.Equal(t, "Alerts", target.Channels[0].ConfiguredID)
}

func TestChannelCreateAvoidsCaseOnlyIDCollision(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	cfg, err := config.Load("")
	require.NoError(t, err)
	disabled := false
	cfg.Agents[0].Channels = []config.ChannelConfig{{Type: "slack", ID: "Alerts", Enabled: &disabled}}
	require.NoError(t, config.Save("", cfg))

	created := callJSON(t, d, "channel_create", map[string]any{"agent": "bot", "name": "alerts!", "type": "slack"})
	assert.Equal(t, "channel:slack:alerts-2", created["session_id"], "a case-only ID match is a collision")
	cfg, err = config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Channels, 2)
	assert.Equal(t, "alerts-2", cfg.Agents[0].Channels[1].ID)
	own := callList(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "alerts!"})
	require.Len(t, own, 1)
	assert.Equal(t, created["session_id"], own[0]["id"])
}

// callText returns a tool's text, including the message of a result the
// tool marked as an error.
func callText(t *testing.T, d *Dispatcher, tool string, args map[string]any) string {
	t.Helper()
	return toolText(context.Background(), t, d, tool, args)
}

// Overlapping channel tool calls each load, edit and save the whole config,
// so none of them may drop another's change (#3054).
func TestChannelToolsConcurrentChangesAreKept(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	ctx := context.Background()

	const n = 8
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := d.CallTool(ctx, "channel_create", map[string]any{"agent": "bot", "name": fmt.Sprintf("par%d", i+1), "type": "discord"})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	cfg, err := config.Load("")
	require.NoError(t, err)
	require.Len(t, cfg.Agents[0].Channels, n, "every created channel is saved")

	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := d.CallTool(ctx, "channel_update", map[string]any{"agent": "bot", "channel": "par1", "enabled": true})
		assert.NoError(t, err)
	}()
	go func() {
		defer wg.Done()
		_, err := d.CallTool(ctx, "channel_rename", map[string]any{"agent": "bot", "channel": "par2", "new_name": "par2b"})
		assert.NoError(t, err)
	}()
	wg.Wait()
	cfg, err = config.Load("")
	require.NoError(t, err)
	a := cfg.Agents[0]
	require.GreaterOrEqual(t, a.ChannelByName("par1"), 0)
	assert.True(t, config.BoolOr(a.Channels[a.ChannelByName("par1")].Enabled, false), "par1 is enabled")
	assert.Equal(t, -1, a.ChannelByName("par2"))
	assert.GreaterOrEqual(t, a.ChannelByName("par2b"), 0, "par2 is renamed")
}
