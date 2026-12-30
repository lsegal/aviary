package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func cliBuiltinToolsRow(m agentMgrModel) [2]string {
	return m.editMenuItems()[editItemCLIBuiltinTools]
}

func TestAgentMgrCLIBuiltinToolsToggleUnderFull(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m.mode = agentModeEditMenu
	m.draft = config.AgentConfig{Name: "a", Permissions: &config.PermissionsConfig{Preset: config.PermissionsPresetFull}}
	m.editCursor = editItemCLIBuiltinTools
	assert.Equal(t, [2]string{"CLI built-in tools", "off"}, cliBuiltinToolsRow(m))
	assert.Contains(t, m.View(), "outside Aviary's exec and filesystem policies")
	assert.Contains(t, m.View(), "Slack, Discord or Signal")

	m, cmd := pressKeys(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, agentModeEditMenu, m.mode)
	assert.Empty(t, m.err)
	assert.Equal(t, &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true}, m.draft.Permissions)
	assert.Equal(t, [2]string{"CLI built-in tools", "on"}, cliBuiltinToolsRow(m))

	m, _ = pressKeys(t, m, " ")
	assert.Equal(t, &config.PermissionsConfig{Preset: config.PermissionsPresetFull}, m.draft.Permissions)
	assert.Equal(t, [2]string{"CLI built-in tools", "off"}, cliBuiltinToolsRow(m))
}

func TestAgentMgrCLIBuiltinToolsRequiresFull(t *testing.T) {
	cases := []struct {
		name  string
		start *config.PermissionsConfig
	}{
		{"no permissions", nil},
		{"standard", &config.PermissionsConfig{Tools: []string{"t"}}},
		{"minimal", &config.PermissionsConfig{Preset: config.PermissionsPresetMinimal}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newAgentMgrModel(&config.Config{}, "")
			m.mode = agentModeEditMenu
			m.draft = config.AgentConfig{Name: "a", Permissions: tc.start}
			m.editCursor = editItemCLIBuiltinTools
			assert.Equal(t, [2]string{"CLI built-in tools", "off (requires Full preset)"}, cliBuiltinToolsRow(m))

			m, _ = pressKeys(t, m, "enter")
			assert.Equal(t, agentModeEditMenu, m.mode)
			assert.Equal(t, cliBuiltinToolsRequiresFull, m.err)
			assert.Equal(t, tc.start, m.draft.Permissions, "the toggle refuses to turn on")
			assert.Contains(t, m.View(), cliBuiltinToolsRequiresFull)
		})
	}
}

func TestAgentMgrCLIBuiltinToolsTurnsOffOutsideFull(t *testing.T) {
	// A hand-edited config can hold the flag under another preset; the
	// toggle still turns it off.
	m := newAgentMgrModel(&config.Config{}, "")
	m.mode = agentModeEditMenu
	m.draft = config.AgentConfig{Name: "a", Permissions: &config.PermissionsConfig{CLIBuiltinTools: true}}
	m.editCursor = editItemCLIBuiltinTools
	m, _ = pressKeys(t, m, "enter")
	assert.Empty(t, m.err)
	assert.Nil(t, m.draft.Permissions)
}

func TestAgentMgrPresetChangeClearsCLIBuiltinTools(t *testing.T) {
	cases := []struct {
		name  string
		start *config.PermissionsConfig
		input string
		want  *config.PermissionsConfig
	}{
		{"standard keeps other fields", &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true, Tools: []string{"t"}}, "standard", &config.PermissionsConfig{Tools: []string{"t"}}},
		{"blank keeps other fields", &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true, Tools: []string{"t"}}, "", &config.PermissionsConfig{Tools: []string{"t"}}},
		{"minimal", &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true}, "minimal", &config.PermissionsConfig{Preset: config.PermissionsPresetMinimal}},
		{"standard only flag", &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true}, "standard", nil},
		{"full keeps flag", &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true}, "full", &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath, _ := agentMgrTestPaths(t)
			cfg := &config.Config{Agents: []config.AgentConfig{{Name: "a", Model: config.Models("p/a"), Permissions: tc.start}}}
			m := newAgentMgrModel(cfg, cfgPath)
			m, _ = pressKeys(t, m, "enter")
			m.editCursor = editItemPermissionsPreset
			m, _ = pressKeys(t, m, "enter")
			m = typeAgentText(t, m, tc.input)
			assert.Equal(t, tc.want, m.draft.Permissions)

			m.editCursor = editItemSave
			m, cmd := pressKeys(t, m, "enter")
			require.NotNil(t, cmd)
			assert.Empty(t, m.err, "the save passes config.Validate")
			assert.Equal(t, savedMsg{}, cmd())
			loaded, err := config.Load(cfgPath)
			require.NoError(t, err)
			assert.Equal(t, tc.want, loaded.Agents[0].Permissions)
		})
	}
}

func TestAgentMgrCLIBuiltinToolsSaveRoundTrip(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	full := &config.PermissionsConfig{Preset: config.PermissionsPresetFull}
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "a", Model: config.Models("cli/claude"), Permissions: full}}}
	m := newAgentMgrModel(cfg, cfgPath)

	save := func(m agentMgrModel) (agentMgrModel, *config.PermissionsConfig) {
		t.Helper()
		m, _ = pressKeys(t, m, "enter")
		m.editCursor = editItemCLIBuiltinTools
		m, _ = pressKeys(t, m, "enter")
		m.editCursor = editItemSave
		m, cmd := pressKeys(t, m, "enter")
		require.NotNil(t, cmd)
		require.Empty(t, m.err)
		require.Equal(t, savedMsg{}, cmd())
		loaded, err := config.Load(cfgPath)
		require.NoError(t, err)
		return m, loaded.Agents[0].Permissions
	}

	m, perms := save(m)
	assert.Equal(t, &config.PermissionsConfig{Preset: config.PermissionsPresetFull, CLIBuiltinTools: true}, perms)
	_, perms = save(m)
	assert.Equal(t, &config.PermissionsConfig{Preset: config.PermissionsPresetFull}, perms)
}

func TestPermissionsEmptyCountsCLIBuiltinTools(t *testing.T) {
	assert.True(t, permissionsEmpty(&config.PermissionsConfig{}))
	assert.False(t, permissionsEmpty(&config.PermissionsConfig{CLIBuiltinTools: true}))
}
