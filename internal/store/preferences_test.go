package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/testenv"
)

func TestPreferences_RoundTrip(t *testing.T) {
	SetDataDir(t.TempDir())
	t.Cleanup(func() { SetDataDir("") })

	prefs, err := ReadPreferences()
	require.NoError(t, err)
	assert.Empty(t, prefs.Navigation.Order)
	assert.Empty(t, prefs.Navigation.Hidden)

	_, err = UpdatePreferences(func(p *Preferences) {
		p.Navigation.Order["agentPages"] = []string{"tasks", "chat"}
		p.Navigation.Hidden["systemPages"] = []string{"logs"}
	})
	require.NoError(t, err)

	prefs, err = ReadPreferences()
	require.NoError(t, err)
	assert.Equal(t, []string{"tasks", "chat"}, prefs.Navigation.Order["agentPages"])
	assert.Equal(t, []string{"logs"}, prefs.Navigation.Hidden["systemPages"])
}

// usePreferencesDataDir points the store at dir for the test.
func usePreferencesDataDir(t *testing.T, dir string) {
	t.Helper()
	SetDataDir(dir)
	t.Cleanup(func() { SetDataDir("") })
}

func TestReadPreferences_UnreadablePath(t *testing.T) {
	usePreferencesDataDir(t, t.TempDir())
	require.NoError(t, os.Mkdir(PreferencesPath(), 0o700))

	prefs, err := ReadPreferences()
	require.Error(t, err)
	assert.Nil(t, prefs)
	assert.Contains(t, err.Error(), "reading preferences")
}

func TestReadPreferences_InvalidJSON(t *testing.T) {
	usePreferencesDataDir(t, t.TempDir())
	require.NoError(t, os.WriteFile(PreferencesPath(), []byte("{not json"), 0o600))

	prefs, err := ReadPreferences()
	require.Error(t, err)
	assert.Nil(t, prefs)
	assert.Contains(t, err.Error(), "parsing preferences")
}

func TestReadPreferences_FillsMissingNavigationMaps(t *testing.T) {
	usePreferencesDataDir(t, t.TempDir())
	require.NoError(t, os.WriteFile(PreferencesPath(), []byte(`{"display":{"theme":"dark"}}`), 0o600))

	prefs, err := ReadPreferences()
	require.NoError(t, err)
	assert.Equal(t, "dark", prefs.Display.Theme)
	assert.NotNil(t, prefs.Navigation.Order)
	assert.NotNil(t, prefs.Navigation.Hidden)
	assert.Nil(t, prefs.Notifications)
}

func TestUpdatePreferences_PropagatesReadErrors(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T){
		"unreadable": func(t *testing.T) { require.NoError(t, os.Mkdir(PreferencesPath(), 0o700)) },
		"invalid json": func(t *testing.T) {
			require.NoError(t, os.WriteFile(PreferencesPath(), []byte("[]"), 0o600))
		},
	} {
		t.Run(name, func(t *testing.T) {
			usePreferencesDataDir(t, t.TempDir())
			setup(t)

			called := false
			prefs, err := UpdatePreferences(func(*Preferences) { called = true })
			require.Error(t, err)
			assert.Nil(t, prefs)
			assert.False(t, called, "fn must not run when the stored preferences cannot be read")
		})
	}
}

func TestUpdatePreferences_DataDirIsFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	usePreferencesDataDir(t, file)

	// Depending on the platform, reading preferences.json under a file fails
	// either as an error or as not-exist, in which case creating the data
	// dir fails instead. Either way nothing is saved.
	prefs, err := UpdatePreferences(func(p *Preferences) { p.Display.Theme = "dark" })
	require.Error(t, err)
	assert.Nil(t, prefs)
	data, readErr := os.ReadFile(file)
	require.NoError(t, readErr)
	assert.Equal(t, "x", string(data))
}

func TestUpdatePreferences_CreatesDataDirAndPersists(t *testing.T) {
	usePreferencesDataDir(t, filepath.Join(t.TempDir(), "nested", "aviary"))

	updated, err := UpdatePreferences(func(p *Preferences) {
		p.Display = DisplayPreferences{Theme: "light", TextSize: "large"}
		p.Notifications = &NotificationPreferences{Enabled: true, InApp: true}
	})
	require.NoError(t, err)
	assert.Equal(t, "light", updated.Display.Theme)

	info, err := os.Stat(DataDir())
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	prefs, err := ReadPreferences()
	require.NoError(t, err)
	assert.Equal(t, DisplayPreferences{Theme: "light", TextSize: "large"}, prefs.Display)
	require.NotNil(t, prefs.Notifications)
	assert.True(t, prefs.Notifications.Enabled)
	assert.True(t, prefs.Notifications.InApp)

	// A later update starts from the saved preferences.
	_, err = UpdatePreferences(func(p *Preferences) { p.Display.TextSize = "small" })
	require.NoError(t, err)
	prefs, err = ReadPreferences()
	require.NoError(t, err)
	assert.Equal(t, DisplayPreferences{Theme: "light", TextSize: "small"}, prefs.Display)
	assert.True(t, prefs.Notifications.Enabled)
}

func TestUpdatePreferences_WriteFailure(t *testing.T) {
	testenv.SkipUnlessPermissionsEnforced(t)
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	usePreferencesDataDir(t, dir)

	prefs, err := UpdatePreferences(func(p *Preferences) { p.Display.Theme = "dark" })
	require.Error(t, err)
	assert.Nil(t, prefs)
	assert.Contains(t, err.Error(), "writing preferences")
	_, statErr := os.Stat(PreferencesPath())
	assert.True(t, os.IsNotExist(statErr))
}

func TestUpdatePreferences_DataDirCreationFailure(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "aviary")
	usePreferencesDataDir(t, dataDir)

	// Reading finds no preferences yet; fn then takes the data dir's place
	// with a regular file, so creating the data dir fails before anything is
	// written.
	prefs, err := UpdatePreferences(func(p *Preferences) {
		p.Display.Theme = "dark"
		require.NoError(t, os.WriteFile(dataDir, []byte("x"), 0o600))
	})
	require.Error(t, err)
	assert.Nil(t, prefs)
	assert.Contains(t, err.Error(), "creating data dir")
	data, readErr := os.ReadFile(dataDir)
	require.NoError(t, readErr)
	assert.Equal(t, "x", string(data))
}

func TestUpdatePreferences_SavesIndentedJSON(t *testing.T) {
	usePreferencesDataDir(t, t.TempDir())

	_, err := UpdatePreferences(func(p *Preferences) {
		p.SidebarOrder = map[string][]string{"chats": {"b", "a"}}
	})
	require.NoError(t, err)

	data, err := os.ReadFile(PreferencesPath())
	require.NoError(t, err)
	assert.Contains(t, string(data), "\n  \"navigation\": {")
	assert.Contains(t, string(data), `"sidebarOrder"`)
}
