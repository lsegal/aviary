package notify

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
)

// A patch keeps every setting it leaves out, including the fields of a
// nested object or event it names only partly (#2910).
func TestPatchSettings_KeepsOmittedFields(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	defaults := DefaultSettings()

	got, err := PatchSettings([]byte(`{}`))
	require.NoError(t, err)
	assert.Equal(t, defaults, got)

	got, err = PatchSettings([]byte(`{"sound":{"enabled":true}}`))
	require.NoError(t, err)
	assert.True(t, got.Enabled)
	assert.True(t, got.System)
	assert.True(t, got.InApp)
	assert.Equal(t, store.NotificationSound{Enabled: true, Type: defaults.Sound.Type, Volume: defaults.Sound.Volume}, got.Sound)

	got, err = PatchSettings([]byte(`{"enabled":null,"repeats":{"windowMinutes":30,"streakCount":3},"events":{"chat.reply":{"enabled":false,"sound":"none"}}}`))
	require.NoError(t, err)
	assert.True(t, got.Enabled)
	assert.True(t, got.Sound.Enabled, "the earlier patch is kept")
	assert.Equal(t, store.NotificationRepeats{Suppress: true, WindowMinutes: 30, Streak: true, StreakCount: 3}, *got.Repeats)
	assert.Equal(t, store.NotificationEvent{Enabled: false, Delivery: DeliverySmall, Sound: SoundNone}, got.Events[TypeChatReply])
	assert.Equal(t, defaults.Events[TypeCodeLoopFailed], got.Events[TypeCodeLoopFailed])

	saved, err := ReadSettings()
	require.NoError(t, err)
	assert.Equal(t, got, saved)
}

// A patch that is not an object or holds a value the settings page does not
// offer is rejected and saves nothing.
func TestPatchSettings_RejectsInvalidPatches(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	before, err := PatchSettings([]byte(`{"sound":{"enabled":true}}`))
	require.NoError(t, err)

	for _, patch := range []string{
		``,
		`null`,
		`[1]`,
		`"on"`,
		`{"enabled":"yes"}`,
		`{"events":"none"}`,
		`{"events":{"no.such.type":{"enabled":true}}}`,
		`{"events":{"chat.reply":{"enabled":"no"}}}`,
		`{"events":{"chat.reply":{"delivery":"BIG"}}}`,
		`{"events":{"chat.reply":{"sound":"honk"}}}`,
		`{"sound":{"type":"CHIME"}}`,
		`{"sound":{"volume":-1}}`,
		`{"sound":{"volume":101}}`,
		`{"quietHours":{"start":"7:5"}}`,
		`{"quietHours":{"end":"25:00"}}`,
	} {
		_, err := PatchSettings([]byte(patch))
		assert.ErrorIs(t, err, ErrInvalidSettings, patch)
	}
	after, err := ReadSettings()
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestPatchSettings_ReportsStoreErrors(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	require.NoError(t, os.WriteFile(store.PreferencesPath(), []byte("{not json"), 0o600))

	_, err := PatchSettings([]byte(`{"enabled":false}`))
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalidSettings)
}
