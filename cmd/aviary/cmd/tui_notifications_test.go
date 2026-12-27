package cmd

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/notify"
	"github.com/lsegal/aviary/internal/store"
)

// useNotificationsDataDir points the preferences store at a fresh directory.
func useNotificationsDataDir(t *testing.T) {
	t.Helper()
	prev := store.DataDir()
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir(prev) })
}

// notificationFieldAt moves the cursor to the field labeled label, after the
// heading when one is given.
func notificationFieldAt(t *testing.T, m notificationsFormModel, heading, label string) notificationsFormModel {
	t.Helper()
	inHeading := heading == ""
	for i, f := range m.fields {
		if f.heading != "" {
			inHeading = heading == "" || f.heading == heading
		}
		if inHeading && f.label == label {
			for m.cursor < i {
				m, _ = pressKeys(t, m, "down")
			}
			for m.cursor > i {
				m, _ = pressKeys(t, m, "up")
			}
			return m
		}
	}
	t.Fatalf("field %q under %q not found", label, heading)
	return m
}

func typeNotificationText(t *testing.T, m notificationsFormModel, text string) notificationsFormModel {
	t.Helper()
	m, _ = pressKeys(t, m, "ctrl+u")
	for _, r := range text {
		m, _ = sendMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func saveNotifications(t *testing.T, m notificationsFormModel) (notificationsFormModel, tea.Msg) {
	t.Helper()
	m, cmd := pressKeys(t, m, "ctrl+s")
	require.NotNil(t, cmd)
	msg := cmd()
	m, _ = sendMsg(t, m, msg)
	return m, msg
}

func TestNotificationsFormLoadsStoredPreferences(t *testing.T) {
	useNotificationsDataDir(t)
	prefs := notify.DefaultSettings()
	prefs.Server = true
	prefs.InApp = false
	prefs.Sound = store.NotificationSound{Enabled: true, Type: "marimba", Volume: 35}
	prefs.QuietHours = store.NotificationQuietHours{Enabled: true, Start: "21:30", End: "06:15"}
	prefs.Repeats = &store.NotificationRepeats{Suppress: false, WindowMinutes: 90, Streak: true, StreakCount: 7}
	prefs.Events[notify.TypeCodeLoopDone] = store.NotificationEvent{Enabled: true, Delivery: notify.DeliverySystem, Sound: notify.SoundNone}
	_, err := notify.WriteSettings(&prefs)
	require.NoError(t, err)

	var got notificationsFormModel
	stubConfigureVar(t, &runFormProgram, func(m tea.Model) error {
		got = m.(notificationsFormModel)
		return nil
	})
	require.NoError(t, runNotificationsForm())

	loaded, err := got.preferences()
	require.NoError(t, err)
	assert.Equal(t, notify.Normalize(&prefs), loaded)

	view := got.View()
	for _, want := range []string{"Notification Settings", "Quiet hours", "21:30", "Marimba", "Repeated failures", "Events: Code Loop"} {
		assert.Contains(t, view, want)
	}
}

func TestNotificationsFormSavesEditsForTheWebUI(t *testing.T) {
	useNotificationsDataDir(t)
	m := newNotificationsFormModel(notify.DefaultSettings())
	assert.NotNil(t, m.Init())

	m = notificationFieldAt(t, m, "", "macOS Notification Center when no browser is open")
	m, _ = pressKeys(t, m, " ")
	m = notificationFieldAt(t, m, "Events: Code Loop", "Code Loop job failed")
	m, _ = pressKeys(t, m, " ")
	m, _ = pressKeys(t, m, "down") // Style: Banner
	m, _ = pressKeys(t, m, "right")
	m, _ = pressKeys(t, m, "down") // Sound: Default sound
	m, _ = pressKeys(t, m, "left")
	m = notificationFieldAt(t, m, "Repeated failures", "  Suppress repeats for (minutes)")
	m = typeNotificationText(t, m, "45")
	m = notificationFieldAt(t, m, "Sound", "Sound")
	m, _ = pressKeys(t, m, " ")
	m, _ = pressKeys(t, m, "down")
	m, _ = pressKeys(t, m, "l")
	m = notificationFieldAt(t, m, "Quiet hours", "Quiet hours")
	m, _ = pressKeys(t, m, " ")
	m, _ = pressKeys(t, m, "down")
	m = typeNotificationText(t, m, "23:15")

	m, msg := saveNotifications(t, m)
	require.IsType(t, savedMsg{}, msg)
	assert.Contains(t, m.View(), "Saved.")

	// The web UI's GET /api/preferences/notifications reads the same file.
	saved, err := notify.ReadSettings()
	require.NoError(t, err)
	assert.True(t, saved.Server)
	assert.False(t, saved.Events[notify.TypeCodeLoopFailed].Enabled)
	assert.Equal(t, notify.DeliverySmall, saved.Events[notify.TypeCodeLoopFailed].Delivery)
	assert.Equal(t, "alert", saved.Events[notify.TypeCodeLoopFailed].Sound)
	assert.Equal(t, 45, saved.Repeats.WindowMinutes)
	assert.True(t, saved.Sound.Enabled)
	assert.Equal(t, "bell", saved.Sound.Type)
	assert.True(t, saved.QuietHours.Enabled)
	assert.Equal(t, "23:15", saved.QuietHours.Start)

	raw, err := os.ReadFile(store.PreferencesPath())
	require.NoError(t, err)
	var onDisk store.Preferences
	require.NoError(t, json.Unmarshal(raw, &onDisk))
	require.NotNil(t, onDisk.Notifications)
	assert.Equal(t, saved, *onDisk.Notifications)
}

func TestNotificationsFormKeepsOtherPreferences(t *testing.T) {
	useNotificationsDataDir(t)
	_, err := store.UpdatePreferences(func(p *store.Preferences) { p.Display.Theme = "dark" })
	require.NoError(t, err)

	m := newNotificationsFormModel(notify.DefaultSettings())
	m, _ = pressKeys(t, m, " ") // master switch off
	_, msg := saveNotifications(t, m)
	require.IsType(t, savedMsg{}, msg)

	prefs, err := store.ReadPreferences()
	require.NoError(t, err)
	assert.Equal(t, "dark", prefs.Display.Theme)
	require.NotNil(t, prefs.Notifications)
	assert.False(t, prefs.Notifications.Enabled)
	assert.Equal(t, "Off", configureNotificationsSummary())
}

func TestNotificationsFormRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		heading, label, text, want string
	}{
		{"Repeated failures", "  Failures in a row", "1", "Failures in a row must be a number from 2 to 100"},
		{"Sound", "  Volume (0-100)", "loud", "Volume (0-100) must be a number from 0 to 100"},
		{"Quiet hours", "  To", "25:00", "To must be a time like 22:00"},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			useNotificationsDataDir(t)
			m := newNotificationsFormModel(notify.DefaultSettings())
			m = notificationFieldAt(t, m, tt.heading, tt.label)
			m = typeNotificationText(t, m, tt.text)
			m, msg := saveNotifications(t, m)
			assert.Equal(t, errMsg(tt.want), msg)
			assert.Contains(t, m.View(), tt.want)
			_, err := os.Stat(store.PreferencesPath())
			assert.True(t, os.IsNotExist(err), "nothing saved")
		})
	}
}

func TestNotificationsFormWriteAndReadErrors(t *testing.T) {
	boom := errors.New("boom")
	stubConfigureVar(t, &notificationSettingsWriter, func(*store.NotificationPreferences) (store.NotificationPreferences, error) {
		return store.NotificationPreferences{}, boom
	})
	_, msg := saveNotifications(t, newNotificationsFormModel(notify.DefaultSettings()))
	assert.Equal(t, errMsg("boom"), msg)

	stubConfigureVar(t, &notificationSettingsReader, func() (store.NotificationPreferences, error) {
		return notify.DefaultSettings(), boom
	})
	assert.ErrorIs(t, runNotificationsForm(), boom)
	assert.Equal(t, "Unavailable", configureNotificationsSummary())
}

func TestNotificationsFormNavigationAndKeys(t *testing.T) {
	m := newNotificationsFormModel(notify.DefaultSettings())
	m, _ = pressKeys(t, m, "up")
	assert.Equal(t, 0, m.cursor, "stays at the top")
	m, _ = pressKeys(t, m, "j")
	assert.Equal(t, 1, m.cursor)
	m, _ = pressKeys(t, m, "k")
	assert.Equal(t, 0, m.cursor)
	for range len(m.fields) + 2 {
		m, _ = pressKeys(t, m, "tab")
	}
	assert.Equal(t, len(m.fields)-1, m.cursor, "stays at the bottom")

	// On a text field, j, k, and q are typed rather than handled.
	m = typeNotificationText(t, m, "")
	for _, r := range "jkq" {
		m, _ = sendMsg(t, m, teaKey(string(r)))
	}
	assert.Equal(t, "jkq", m.fields[m.cursor].input.Value())
	assert.Equal(t, len(m.fields)-1, m.cursor)

	for _, key := range []string{"esc", "ctrl+c"} {
		_, cmd := pressKeys(t, m, key)
		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	}
	m.cursor = 0
	_, cmd := pressKeys(t, m, "q")
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestNotificationsFormScrollsToCursor(t *testing.T) {
	m := newNotificationsFormModel(notify.DefaultSettings())
	m, _ = sendMsg(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	assert.Contains(t, m.View(), "Notifications")
	assert.NotContains(t, m.View(), "Quiet hours")
	assert.LessOrEqual(t, strings.Count(m.View(), "\n")+1, 20)

	m = notificationFieldAt(t, m, "Quiet hours", "  To")
	assert.Contains(t, m.View(), "Quiet hours")
	assert.LessOrEqual(t, strings.Count(m.View(), "\n")+1, 20)
}

func TestConfigureNotificationsSummary(t *testing.T) {
	useNotificationsDataDir(t)
	assert.Equal(t, "On, in-app, system · 7/9 events", configureNotificationsSummary())

	prefs := notify.DefaultSettings()
	prefs.InApp, prefs.System = false, false
	prefs.QuietHours.Enabled = true
	_, err := notify.WriteSettings(&prefs)
	require.NoError(t, err)
	assert.Equal(t, "On, no delivery · 7/9 events · quiet 22:00–07:00", configureNotificationsSummary())

	prefs.Server = true
	_, err = notify.WriteSettings(&prefs)
	require.NoError(t, err)
	assert.Equal(t, "On, Notification Center · 7/9 events · quiet 22:00–07:00", configureNotificationsSummary())
}

func TestRunConfigureNotifications(t *testing.T) {
	called := false
	stubConfigureVar(t, &configureNotificationsForm, func() error {
		called = true
		return nil
	})
	require.NoError(t, runConfigureNotifications(nil, nil))
	assert.True(t, called)
}

func TestNotificationChoiceHelpers(t *testing.T) {
	assert.Equal(t, "", capitalizeFirst(""))
	assert.Equal(t, "Chime", capitalizeFirst("chime"))

	choices := []notificationChoice{{"a", "A"}, {"b", "B"}}
	assert.Equal(t, 1, notificationChoiceIndex(choices, "b"))
	assert.Equal(t, 0, notificationChoiceIndex(choices, "unknown"), "falls back to the first choice")
	assert.Equal(t, 0, choiceField("Sound", choices, "unknown", nil).choice)
}

func TestNotificationsFormPassesOtherMessagesToTextInput(t *testing.T) {
	type otherMsg struct{}
	m := newNotificationsFormModel(notify.DefaultSettings())
	require.NotEqual(t, notificationFieldText, m.fields[0].kind)
	before := m.fields[0]
	next, cmd := m.Update(otherMsg{})
	assert.Nil(t, cmd, "non-text fields ignore other messages")
	assert.Equal(t, before.value, next.(notificationsFormModel).fields[0].value)
	assert.Equal(t, 0, next.(notificationsFormModel).cursor)

	for m.cursor < len(m.fields)-1 {
		m, _ = pressKeys(t, m, "tab")
	}
	require.Equal(t, notificationFieldText, m.fields[m.cursor].kind)
	m = typeNotificationText(t, m, "07:30")
	next, _ = m.Update(otherMsg{})
	assert.Equal(t, "07:30", next.(notificationsFormModel).fields[m.cursor].input.Value(), "text input keeps its value")
}
