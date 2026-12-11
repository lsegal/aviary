package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/skills"
)

func TestConfigureSkillsSummary(t *testing.T) {
	cfg := config.Default()
	got := configureSkillsSummary(&cfg)
	assert.Equal(t, "No skills enabled", got)

	cfg.Skills = map[string]config.SkillConfig{
		"gogcli": {Enabled: true},
	}
	got = configureSkillsSummary(&cfg)
	assert.Equal(t, "1 skill enabled", got)

}

func TestSkillMgrSaveCurrentPersistsConfig(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AVIARY_CONFIG_BASE_DIR", filepath.Join(tmp, "base"))

	cfg := config.Default()
	cfgPath := filepath.Join(tmp, "aviary.yaml")
	m := newSkillMgrModel(&cfg, cfgPath)
	m.refreshInstalled()
	assert.NotEqual(t, 0, len(m.installed))
	found := false
	for i, sk := range m.installed {
		if sk.Name == "gogcli" {
			m.cursor = i
			found = true
			break
		}
	}
	assert.True(t, found)

	gotModel, _ := m.toggleEnabled()
	m = gotModel.(skillMgrModel)

	sk := m.cfg.Skills["gogcli"]
	assert.True(t, sk.Enabled)
	assert.Nil(t, sk.Settings)

	loaded, err := config.Load(cfgPath)
	assert.NoError(t, err)
	assert.True(t, loaded.Skills["gogcli"].Enabled)

}

// newSkillMgrTestModel returns a skill manager backed by a temp config path and
// temp skill directories holding the given on-disk skills (name to SKILL.md).
func newSkillMgrTestModel(t *testing.T, disk map[string]string) (skillMgrModel, string) {
	t.Helper()
	tmp := t.TempDir()
	base := filepath.Join(tmp, "base")
	home := filepath.Join(tmp, "home")
	t.Setenv("AVIARY_CONFIG_BASE_DIR", base)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for name, body := range disk {
		dir := filepath.Join(base, "skills", name)
		require.NoError(t, os.MkdirAll(dir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600))
	}
	cfg := config.Default()
	cfgPath := filepath.Join(tmp, "aviary.yaml")
	return newSkillMgrModel(&cfg, cfgPath), cfgPath
}

func skillMgrKey(t *testing.T, m skillMgrModel, key tea.KeyMsg) (skillMgrModel, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(key)
	got, ok := next.(skillMgrModel)
	require.True(t, ok)
	return got, cmd
}

func skillMgrRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func skillMgrIndex(t *testing.T, m skillMgrModel, name string) int {
	t.Helper()
	for i, sk := range m.installed {
		if sk.Name == name {
			return i
		}
	}
	t.Fatalf("skill %q not installed", name)
	return -1
}

func assertSkillMgrQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestSkillMgrInitDoesNotQuit(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	assert.Nil(t, m.Init())
}

func TestSkillMgrUpdateIgnoresNonKeyMessages(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	m.refreshInstalled()
	m.cursor = 1
	got, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Nil(t, cmd)
	assert.Equal(t, m, got)
}

func TestSkillMgrListNavigation(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	m.refreshInstalled()
	require.GreaterOrEqual(t, len(m.installed), 2)
	last := len(m.installed) - 1

	// Up at the top stays put.
	for _, key := range []tea.KeyMsg{{Type: tea.KeyUp}, skillMgrRunes("k"), {Type: tea.KeyShiftTab}} {
		var cmd tea.Cmd
		m, cmd = skillMgrKey(t, m, key)
		assert.Nil(t, cmd)
		assert.Equal(t, 0, m.cursor)
	}

	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	assert.Equal(t, 1, m.cursor)
	m, _ = skillMgrKey(t, m, skillMgrRunes("k"))
	assert.Equal(t, 0, m.cursor)
	m, _ = skillMgrKey(t, m, skillMgrRunes("j"))
	assert.Equal(t, 1, m.cursor)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyShiftTab})
	assert.Equal(t, 0, m.cursor)

	// Down moves past the skills onto the coding skill toggles, and stays
	// put at the last toggle.
	for range last + len(codingSkillToggles) + 2 {
		m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	}
	assert.Equal(t, last+len(codingSkillToggles), m.cursor)
	assert.Equal(t, skillModeList, m.mode)
}

func TestSkillMgrListQuitKeys(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	for _, key := range []tea.KeyMsg{{Type: tea.KeyCtrlC}, skillMgrRunes("q"), {Type: tea.KeyEsc}} {
		_, cmd := skillMgrKey(t, m, key)
		assertSkillMgrQuit(t, cmd)
	}
}

func TestSkillMgrListEnterOpensEdit(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)

	// With no skills loaded, the first row is a coding skill toggle, so
	// Enter toggles it instead of opening the editor.
	got, cmd := skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.Equal(t, skillModeList, got.mode)
	assert.False(t, config.EffectiveCodingSkillsAutoUpdate(got.cfg))

	m.refreshInstalled()
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeySpace}} {
		m.mode = skillModeList
		m.editCursor = 1
		got, cmd := skillMgrKey(t, m, key)
		assert.Nil(t, cmd)
		assert.Equal(t, skillModeEdit, got.mode)
		assert.Equal(t, 0, got.editCursor)
	}
}

func TestSkillMgrEditNavigationAndBack(t *testing.T) {
	// A skill without a settings schema keeps the Enabled and Save rows only.
	m, _ := newSkillMgrTestModel(t, map[string]string{"alpha": "Body\n"})
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Empty(t, m.fields)
	require.Equal(t, skillModeEdit, m.mode)

	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyUp})
	assert.Equal(t, 0, m.editCursor)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	assert.Equal(t, 1, m.editCursor)
	m, _ = skillMgrKey(t, m, skillMgrRunes("j"))
	assert.Equal(t, 1, m.editCursor)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	assert.Equal(t, 1, m.editCursor)
	m, _ = skillMgrKey(t, m, skillMgrRunes("k"))
	assert.Equal(t, 0, m.editCursor)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyShiftTab})
	assert.Equal(t, 0, m.editCursor)

	// Unbound keys are ignored.
	got, cmd := skillMgrKey(t, m, skillMgrRunes("x"))
	assert.Nil(t, cmd)
	assert.Equal(t, m, got)

	// Escape returns to the list without quitting.
	m, cmd = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	assert.Nil(t, cmd)
	assert.Equal(t, skillModeList, m.mode)

	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	_, cmd = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	assertSkillMgrQuit(t, cmd)
}

func TestSkillMgrEditToggleAndSavePersist(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, map[string]string{
		"alpha": "---\nname: alpha\ndescription: Alpha skill\n---\nBody\n",
	})
	m.cfg.Skills = nil
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	// Enter on the Enabled row toggles and saves.
	m, cmd := skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.True(t, m.cfg.Skills["alpha"].Enabled)
	assert.Equal(t, "Saved alpha.", m.message)
	assert.Empty(t, m.err)
	assert.True(t, m.installed[m.cursor].Enabled)
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.True(t, loaded.Skills["alpha"].Enabled)

	// Space toggles it back off.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeySpace})
	assert.False(t, m.cfg.Skills["alpha"].Enabled)
	loaded, err = config.Load(cfgPath)
	require.NoError(t, err)
	assert.False(t, loaded.Skills["alpha"].Enabled)

	// Enter on the Save row saves without toggling.
	m.message = ""
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.Equal(t, "Saved alpha.", m.message)
	assert.False(t, m.cfg.Skills["alpha"].Enabled)
	assert.Equal(t, skillModeEdit, m.mode)
}

func TestSkillMgrSaveCurrentCreatesSkillsMap(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, map[string]string{"alpha": "Body\n"})
	m.cfg.Skills = nil
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")

	got, cmd := m.saveCurrent()
	assert.Nil(t, cmd)
	m = got.(skillMgrModel)
	assert.Equal(t, "Saved alpha.", m.message)
	assert.Empty(t, m.err)
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.False(t, loaded.Skills["alpha"].Enabled)
}

func TestSkillMgrSaveCurrentError(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, map[string]string{"alpha": "Body\n"})
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	m.cfgPath = filepath.Join(blocker, "aviary.yaml")
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")
	m.message = "stale"

	got, cmd := m.toggleEnabled()
	assert.Nil(t, cmd)
	m = got.(skillMgrModel)
	assert.Contains(t, m.err, "creating config dir")
	assert.Equal(t, "stale", m.message)
	assert.Contains(t, m.View(), "creating config dir")
}

func TestSkillMgrNoCurrentSkill(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	for _, cursor := range []int{-1, 0} {
		m.cursor = cursor
		assert.Empty(t, m.currentSkillName())

		got, cmd := m.toggleEnabled()
		assert.Nil(t, cmd)
		assert.Empty(t, got.(skillMgrModel).message)

		got, cmd = m.saveCurrent()
		assert.Nil(t, cmd)
		assert.Empty(t, got.(skillMgrModel).message)
	}
	assert.Nil(t, m.cfg.Skills["alpha"].Settings)
	assert.NoFileExists(t, cfgPath)
}

func TestSkillMgrRefreshInstalledClampsCursor(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	m.cursor = 1000
	m.refreshInstalled()
	require.NotEmpty(t, m.installed)
	assert.Equal(t, len(m.installed)+len(codingSkillToggles)-1, m.cursor)
	assert.Empty(t, m.err)
}

func TestSkillMgrRefreshInstalledError(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, map[string]string{"broken": "Body\n"})
	orig := listInstalledSkills
	t.Cleanup(func() { listInstalledSkills = orig })
	listInstalledSkills = func(*config.Config) ([]skills.Definition, error) {
		return nil, errors.New("skills dir unreadable")
	}

	m.refreshInstalled()
	assert.Equal(t, "skills dir unreadable", m.err)
	assert.Empty(t, m.installed)
}

func TestSkillMgrRefreshInstalledKeepsSkillWithBadManifest(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, map[string]string{"broken": "Body\n", "fine": "Body\n"})
	manifest := filepath.Join(os.Getenv("AVIARY_CONFIG_BASE_DIR"), "skills", "broken", "aviary-skill.json")
	require.NoError(t, os.WriteFile(manifest, []byte("{not json"), 0o600))

	m.refreshInstalled()
	assert.Empty(t, m.err)
	broken := m.installed[skillMgrIndex(t, m, "broken")]
	assert.Contains(t, broken.Error, "invalid aviary-skill.json")
	assert.Empty(t, m.installed[skillMgrIndex(t, m, "fine")].Error)
	assert.Contains(t, m.View(), "Error: invalid aviary-skill.json")
}

func TestSkillMgrViewList(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, map[string]string{
		"alpha": "---\nname: alpha\ndescription: Alpha skill\n---\nBody\n",
		"beta":  "Body\n",
	})

	view := m.View()
	assert.Contains(t, view, "Skills")
	assert.Contains(t, view, "Enable installed skills and edit their settings.")
	assert.NotContains(t, view, "web settings page")
	assert.Contains(t, view, "No installed skills found.")
	assert.Contains(t, view, "Enter edit/select · Tab/↑/↓ navigate · Esc/q quit")

	m.cfg.Skills = map[string]config.SkillConfig{"alpha": {Enabled: true}}
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")
	m.message = "Saved alpha."
	view = m.View()
	assert.NotContains(t, view, "No installed skills found.")
	assert.Contains(t, view, "Alpha skill")
	assert.Contains(t, view, "Saved alpha.")
	lines := strings.Split(view, "\n")
	var alphaLine, betaLine string
	for _, line := range lines {
		switch {
		case strings.Contains(line, "alpha "):
			alphaLine = line
		case strings.Contains(line, "beta "):
			betaLine = line
		}
	}
	assert.Contains(t, alphaLine, ">")
	assert.Contains(t, alphaLine, "enabled")
	assert.Contains(t, alphaLine, "disk")
	assert.NotContains(t, betaLine, ">")
	assert.Contains(t, betaLine, "disabled")
	assert.NotContains(t, view, "Error:")
}

func TestSkillMgrViewEdit(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, map[string]string{"alpha": "Body\n"})
	m.mode = skillModeEdit

	// Edit mode without a current skill falls back to the empty message.
	view := m.View()
	assert.Contains(t, view, "No installed skills found.")
	assert.Contains(t, view, "Enter toggle/save · Tab/↑/↓ navigate · Esc back")

	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")
	view = m.View()
	assert.Contains(t, view, "Edit Skill: alpha")
	assert.Contains(t, view, "> Enabled")
	assert.Contains(t, view, "disabled")
	assert.Contains(t, view, "  Save")

	m.cfg.Skills = map[string]config.SkillConfig{"alpha": {Enabled: true}}
	m.editCursor = 1
	view = m.View()
	assert.Contains(t, view, "  Enabled")
	assert.Contains(t, view, "enabled")
	assert.Contains(t, view, "> Save")
}

func TestSkillBoolLabel(t *testing.T) {
	assert.Contains(t, skillBoolLabel(true), "enabled")
	assert.NotContains(t, skillBoolLabel(true), "disabled")
	assert.Contains(t, skillBoolLabel(false), "disabled")
}

func TestSkillMgrProgramOptionsDefault(t *testing.T) {
	assert.Len(t, skillMgrProgramOptions(), 1)
}

func useHeadlessSkillMgr(t *testing.T, input io.Reader) {
	t.Helper()
	prev := skillMgrProgramOptions
	skillMgrProgramOptions = func() []tea.ProgramOption {
		return []tea.ProgramOption{
			tea.WithInput(input),
			tea.WithOutput(&bytes.Buffer{}),
			tea.WithoutRenderer(),
			tea.WithoutSignalHandler(),
		}
	}
	t.Cleanup(func() { skillMgrProgramOptions = prev })
}

func TestRunSkillMgr(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	useHeadlessSkillMgr(t, iotest.OneByteReader(strings.NewReader("jkq")))
	require.NoError(t, runSkillMgr(m.cfg, cfgPath))
	assert.NoFileExists(t, cfgPath)
}

func TestRunSkillMgrListsAndTogglesInstalledSkill(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	installed, err := skills.ListInstalled(m.cfg)
	require.NoError(t, err)
	require.NotEmpty(t, installed)
	first := installed[0]
	useHeadlessSkillMgr(t, iotest.OneByteReader(strings.NewReader("\r\r\x03")))
	require.NoError(t, runSkillMgr(m.cfg, cfgPath))

	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, !first.Enabled, loaded.Skills[first.Name].Enabled)
}

func TestRunSkillMgrProgramError(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	useHeadlessSkillMgr(t, &errReader{})
	assert.Error(t, runSkillMgr(m.cfg, cfgPath))
}

func TestSkillMgrCodingSkillTogglesPersist(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, map[string]string{"alpha": "Body\n"})
	m.refreshInstalled()
	autoRow := len(m.installed)
	installRow := autoRow + 1

	// Both default to on and are listed under Coding skills.
	view := m.View()
	assert.Contains(t, view, "Coding skills")
	assert.Contains(t, view, "Keep them current")
	assert.Contains(t, view, "Install for new CLIs")

	// Enter on the first toggle turns auto-update off and saves it.
	m.cursor = autoRow
	m, cmd := skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.Equal(t, skillModeList, m.mode)
	assert.Equal(t, "Saved Keep them current: off.", m.message)
	assert.Empty(t, m.err)
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	require.NotNil(t, loaded.CodingSkills)
	assert.False(t, config.EffectiveCodingSkillsAutoUpdate(loaded))
	assert.True(t, config.EffectiveCodingSkillsInstallNewCLIs(loaded))

	// Space on the second toggle turns installing for new CLIs off.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	require.Equal(t, installRow, m.cursor)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeySpace})
	loaded, err = config.Load(cfgPath)
	require.NoError(t, err)
	assert.False(t, config.EffectiveCodingSkillsInstallNewCLIs(loaded))

	// Toggling again turns auto-update back on.
	m.cursor = autoRow
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Equal(t, "Saved Keep them current: on.", m.message)
	loaded, err = config.Load(cfgPath)
	require.NoError(t, err)
	assert.True(t, config.EffectiveCodingSkillsAutoUpdate(loaded))
	assert.False(t, config.EffectiveCodingSkillsInstallNewCLIs(loaded))
}

func TestSkillMgrCodingSkillToggleSaveError(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	m.cfgPath = filepath.Join(t.TempDir(), "missing", "\x00", "aviary.yaml")
	m.message = "stale"
	m.cursor = len(m.installed)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.NotEmpty(t, m.err)
	assert.Empty(t, m.message)
}

// openHimalayaSettings opens the editor for the bundled himalaya skill, whose
// schema has allowed_commands (array) and binary (string) properties.
func openHimalayaSettings(t *testing.T, m skillMgrModel) skillMgrModel {
	t.Helper()
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "himalaya")
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	require.Equal(t, skillModeEdit, m.mode)
	return m
}

func TestSkillMgrSettingsEditorOpensForSchemaSkill(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, nil)
	m = openHimalayaSettings(t, m)

	require.Len(t, m.fields, 2)
	assert.Equal(t, "allowed_commands", m.fields[0].key)
	assert.Equal(t, "Allowed commands", m.fields[0].label)
	assert.True(t, m.fields[0].array)
	assert.Equal(t, "account, folder, envelope", m.fields[0].input.Placeholder)
	assert.Equal(t, "binary", m.fields[1].key)
	assert.Equal(t, "Binary override", m.fields[1].label)
	assert.False(t, m.fields[1].array)
	assert.Equal(t, "himalaya", m.fields[1].input.Placeholder)
	assert.Equal(t, 3, m.saveRow())

	view := m.View()
	assert.Contains(t, view, "Edit Skill: himalaya")
	assert.Contains(t, view, "Allowed commands")
	assert.Contains(t, view, "Top-level Himalaya commands that Aviary may invoke.")
	assert.Contains(t, view, "Binary override")
	assert.Contains(t, view, "Optional path or command name for the Himalaya binary.")
	assert.Contains(t, view, "  Save")
	assert.Contains(t, view, "Enter on Enabled toggles · type to edit settings · Enter on Save saves")
	assert.Contains(t, view, "Esc back (discards unsaved edits)")

	// The cursor walks Enabled, both fields, then Save, and stops there.
	for want := 1; want <= 3; want++ {
		m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
		assert.Equal(t, want, m.editCursor)
	}
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	assert.Equal(t, 3, m.editCursor)
	assert.Contains(t, m.View(), "> Save")
}

func TestSkillMgrSettingsStringAndArrayRoundTrip(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	m.cfg.Skills = map[string]config.SkillConfig{"himalaya": {
		Enabled: true,
		Settings: map[string]any{
			"binary":           "/opt/himalaya",
			"allowed_commands": []any{"account"},
			"extra":            "keep",
		},
	}}
	m = openHimalayaSettings(t, m)

	// Saved values are pre-filled.
	assert.Equal(t, "account", m.fields[0].input.Value())
	assert.Equal(t, "/opt/himalaya", m.fields[1].input.Value())

	// Extend the list; j, k, and space are typed, not used as keys.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, skillMgrRunes(", folder,,"))
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	m, _ = skillMgrKey(t, m, skillMgrRunes("j"))
	m, _ = skillMgrKey(t, m, skillMgrRunes("k ,"))
	assert.Equal(t, 1, m.editCursor)
	assert.Equal(t, "account, folder,, jk ,", m.fields[0].input.Value())

	// Enter on a field moves to the next one; replace the binary.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Equal(t, 2, m.editCursor)
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m, _ = skillMgrKey(t, m, skillMgrRunes("  /usr/bin/himalaya "))

	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.Equal(t, "Saved himalaya.", m.message)
	assert.Empty(t, m.err)

	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	got := loaded.Skills["himalaya"]
	assert.True(t, got.Enabled)
	assert.Equal(t, map[string]any{
		"allowed_commands": []any{"account", "folder", "jk"},
		"binary":           "/usr/bin/himalaya",
		"extra":            "keep",
	}, got.Settings)

	// Reopening shows the saved values the way the web tab does.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m.cfg = loaded
	m = openHimalayaSettings(t, m)
	assert.Equal(t, "account, folder, jk", m.fields[0].input.Value())
	assert.Equal(t, "/usr/bin/himalaya", m.fields[1].input.Value())
}

func TestSkillMgrSettingsClearKeys(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	m.cfg.Skills = map[string]config.SkillConfig{"himalaya": {
		Settings: map[string]any{"binary": "/opt/himalaya", "allowed_commands": []any{"account"}, "extra": "keep"},
	}}
	m = openHimalayaSettings(t, m)

	// Clearing the binary removes only that key.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.False(t, loaded.Skills["himalaya"].Enabled)
	assert.Equal(t, map[string]any{"allowed_commands": []any{"account"}, "extra": "keep"}, loaded.Skills["himalaya"].Settings)

	// A list of only separators counts as empty. With the other key gone
	// too, settings is omitted entirely.
	delete(m.cfg.Skills["himalaya"].Settings, "extra")
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyUp})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyUp})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m, _ = skillMgrKey(t, m, skillMgrRunes(" , ,"))
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, m.cfg.Skills["himalaya"].Settings)
	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "settings")
	assert.NotContains(t, string(raw), "allowed_commands")
}

func TestSkillMgrSettingsToggleKeepsSettingsAndPendingEdits(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	m.cfg.Skills = map[string]config.SkillConfig{"himalaya": {Settings: map[string]any{"binary": "/opt/himalaya"}}}
	m = openHimalayaSettings(t, m)

	// Type an edit, then toggle Enabled: only enabled is saved.
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, skillMgrRunes("account"))
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyUp})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeySpace})
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.True(t, loaded.Skills["himalaya"].Enabled)
	assert.Equal(t, map[string]any{"binary": "/opt/himalaya"}, loaded.Skills["himalaya"].Settings)
	assert.Equal(t, "account", m.fields[0].input.Value())
}

func TestSkillMgrSettingsBackDiscardsEdits(t *testing.T) {
	m, cfgPath := newSkillMgrTestModel(t, nil)
	m.cfg.Skills = map[string]config.SkillConfig{"himalaya": {Enabled: true, Settings: map[string]any{"binary": "/opt/himalaya"}}}
	m = openHimalayaSettings(t, m)
	before := m

	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m, _ = skillMgrKey(t, m, skillMgrRunes("other"))
	// Edits copy the fields, so the earlier model is untouched.
	assert.Equal(t, "/opt/himalaya", before.fields[1].input.Value())

	m, cmd := skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	assert.Nil(t, cmd)
	assert.Equal(t, skillModeList, m.mode)
	assert.Nil(t, m.fields)
	assert.Equal(t, map[string]any{"binary": "/opt/himalaya"}, m.cfg.Skills["himalaya"].Settings)
	assert.NoFileExists(t, cfgPath)

	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Equal(t, "/opt/himalaya", m.fields[1].input.Value())
}

func TestSkillMgrSkillWithoutSchemaHasNoEditor(t *testing.T) {
	m, _ := newSkillMgrTestModel(t, map[string]string{"alpha": "Body\n"})
	m.refreshInstalled()
	m.cursor = skillMgrIndex(t, m, "alpha")
	m, _ = skillMgrKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Empty(t, m.fields)
	assert.Equal(t, 1, m.saveRow())
	view := m.View()
	assert.Contains(t, view, "Enter toggle/save · Tab/↑/↓ navigate · Esc back")
	assert.NotContains(t, view, "type to edit settings")

	// applySettings has nothing to write.
	m.applySettings()
	assert.Nil(t, m.cfg.Skills["alpha"].Settings)
}

func TestNewSkillSettingFields(t *testing.T) {
	schema := map[string]any{"properties": map[string]any{
		"z_key":   map[string]any{"type": "string"},
		"a_list":  map[string]any{"type": "array", "title": "List"},
		"ignored": "not a schema",
	}}
	fields := newSkillSettingFields(schema, map[string]any{
		"z_key":  42,
		"a_list": []string{"x", "y"},
	})
	require.Len(t, fields, 2)
	assert.Equal(t, "List", fields[0].label)
	assert.Equal(t, "x, y", fields[0].input.Value())
	// Without a title the key is the label, and values of other types are
	// shown empty.
	assert.Equal(t, "z key", fields[1].label)
	assert.Empty(t, fields[1].input.Value())

	assert.Empty(t, newSkillSettingFields(nil, nil))
	assert.Equal(t, "a", skillSettingText([]any{"a", 1}, true))
	assert.Empty(t, skillSettingText("a", true))
}
