package mcp

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/notify"
	"github.com/lsegal/aviary/internal/store"
)

func TestNotifyToolsSendThroughTheServiceAndEditSettings(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	var published []notify.Notification
	n := notify.New()
	n.Publish = func(note notify.Notification) { published = append(published, note) }
	n.AfterFunc = func(time.Duration, func()) {
		// Never fire delayed callbacks: the test drives notifications directly.
	}
	GetDeps().Notifier = n
	ctx := context.Background()

	out, err := d.CallTool(ctx, "notify", map[string]any{"title": "Build is green", "severity": "success", "link": "/agents/bot/chat/main"})
	require.NoError(t, err)
	assert.Contains(t, out, `"delivered"`)
	require.Len(t, published, 1)
	assert.Equal(t, notify.TypeCustom, published[0].Type)
	assert.Equal(t, "/agents/bot/chat/main", published[0].Link)

	out, err = d.CallTool(ctx, "notification_list", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, out, "Build is green")

	out, err = d.CallTool(ctx, "notification_settings_get", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, out, `"eventTypes"`)

	settings := notify.DefaultSettings()
	settings.Enabled = false
	_, err = d.CallTool(ctx, "notification_settings_set", map[string]any{"settings": settings})
	require.NoError(t, err)
	got, err := notify.ReadSettings()
	require.NoError(t, err)
	assert.False(t, got.Enabled)

	out, err = d.CallTool(ctx, "notify", map[string]any{"title": "muted"})
	require.NoError(t, err)
	assert.Contains(t, out, `"suppressed"`, "the master switch applies to the tool too")
	assert.Len(t, published, 1)

	_, err = d.CallTool(ctx, "notification_settings_set", map[string]any{"reset": true})
	require.NoError(t, err)
	got, err = notify.ReadSettings()
	require.NoError(t, err)
	assert.Equal(t, notify.DefaultSettings(), got)
}

func TestNotifyToolNeedsTheServer(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	_, err := d.CallTool(context.Background(), "notify", map[string]any{"title": "x"})
	out := requireToolErrorText(t, err)
	assert.Contains(t, out, "running Aviary server")
}

func TestNotifyToolRejectsAnEmptyTitle(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	var published []notify.Notification
	n := notify.New()
	n.Publish = func(note notify.Notification) { published = append(published, note) }
	n.AfterFunc = func(time.Duration, func()) { /* the rejected notification never schedules a dismissal */ }
	GetDeps().Notifier = n

	_, err := d.CallTool(context.Background(), "notify", map[string]any{"title": "", "body": "no headline"})
	out := requireToolErrorText(t, err)
	assert.Contains(t, out, "title is required")
	assert.Empty(t, published, "a rejected call must not emit anything")
	list, unread := n.History()
	assert.Empty(t, list)
	assert.Zero(t, unread)
}

func TestNotificationListNeedsTheServer(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	_, err := d.CallTool(context.Background(), "notification_list", map[string]any{})
	out := requireToolErrorText(t, err)
	assert.Contains(t, out, errNoNotifier.Error())
}

func TestNotificationSettingsSetNeedsSettingsOrReset(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	_, err := d.CallTool(context.Background(), "notification_settings_set", map[string]any{})
	out := requireToolErrorText(t, err)
	assert.Contains(t, out, "settings or reset is required")
	_, statErr := os.Stat(store.PreferencesPath())
	assert.True(t, os.IsNotExist(statErr), "a rejected call must not write preferences")
}

func TestNotificationSettingsToolsReportUnreadablePreferences(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	// A directory where the preferences file belongs makes every read fail.
	require.NoError(t, os.MkdirAll(store.PreferencesPath(), 0o700))
	ctx := context.Background()

	_, err := d.CallTool(ctx, "notification_settings_get", map[string]any{})
	assert.Contains(t, requireToolErrorText(t, err), "reading preferences")

	_, err = d.CallTool(ctx, "notification_settings_set", map[string]any{"reset": true})
	assert.Contains(t, requireToolErrorText(t, err), "reading preferences")

	settings := notify.DefaultSettings()
	settings.Enabled = false
	_, err = d.CallTool(ctx, "notification_settings_set", map[string]any{"settings": settings})
	assert.Contains(t, requireToolErrorText(t, err), "reading preferences")

	info, statErr := os.Stat(store.PreferencesPath())
	require.NoError(t, statErr)
	assert.True(t, info.IsDir(), "failed writes leave the path untouched")
}

func TestNotificationSettingsSetReturnsTheNormalizedSettings(t *testing.T) {
	d, _ := setupScriptedAgent(t)
	ctx := context.Background()

	settings := notify.DefaultSettings()
	settings.Enabled = false
	out, err := d.CallTool(ctx, "notification_settings_set", map[string]any{"settings": settings})
	require.NoError(t, err)
	var saved store.NotificationPreferences
	require.NoError(t, json.Unmarshal([]byte(out), &saved))
	assert.Equal(t, notify.Normalize(&settings), saved)

	out, err = d.CallTool(ctx, "notification_settings_set", map[string]any{"reset": true})
	require.NoError(t, err)
	saved = store.NotificationPreferences{}
	require.NoError(t, json.Unmarshal([]byte(out), &saved))
	assert.Equal(t, notify.DefaultSettings(), saved)
	prefs, err := store.ReadPreferences()
	require.NoError(t, err)
	assert.Nil(t, prefs.Notifications, "reset clears the stored settings")
}
