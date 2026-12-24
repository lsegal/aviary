package cmd

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func boolPtr(v bool) *bool { return &v }

// fullAllowFromEntries sets every AllowFromEntry field across two entries.
func fullAllowFromEntries() []config.AllowFromEntry {
	return []config.AllowFromEntry{
		{
			Enabled:                boolPtr(false),
			From:                   "+15551234567, +15557654321",
			AllowedGroups:          "*",
			MentionPrefixes:        []string{"@bot", "!help"},
			ExcludePrefixes:        []string{"/"},
			RespondToMentions:      true,
			MentionPrefixGroupOnly: boolPtr(false),
			RestrictTools:          []string{"web_search", "memory_search"},
			Model:                  "p/entry",
			Fallbacks:              []string{"p/f1", "p/f2"},
		},
		{From: "U123", Model: "p/x"},
	}
}

// openAllowFromForChannel navigates a fresh manager into the first agent's
// first channel and opens its AllowFrom list.
func openAllowFromForChannel(t *testing.T, m agentMgrModel) agentMgrModel {
	t.Helper()
	m, _ = pressKeys(t, m, "enter") // edit first agent
	m.editCursor = editItemChannels
	m, _ = pressKeys(t, m, "enter") // channels
	m, _ = pressKeys(t, m, "enter") // first channel
	m.fieldCursor = chItemAllowFrom
	m, _ = pressKeys(t, m, "enter") // AllowFrom
	require.Equal(t, agentModeAllowFrom, m.mode)
	return m
}

func TestAgentMgrAllowFromRoundTripIsByteIdentical(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	require.NoError(t, config.Save(cfgPath, &config.Config{Agents: []config.AgentConfig{{
		Name:     "alpha",
		Model:    config.Models("p/a"),
		Channels: []config.ChannelConfig{{Type: "signal", ID: "+1", AllowFrom: fullAllowFromEntries()}},
	}}}))
	cfg, err := config.Load(cfgPath)
	require.NoError(t, err)
	require.NoError(t, config.Save(cfgPath, cfg))
	before, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	require.Contains(t, string(before), "restrict_tools")

	m := openAllowFromForChannel(t, newAgentMgrModel(cfg, cfgPath))
	view := m.View()
	assert.Contains(t, view, "+15551234567")
	assert.Contains(t, view, "disabled · groups: *")
	assert.Contains(t, view, "U123")

	// Open each entry and save it unchanged, then leave the list.
	for i := range 2 {
		m.allowIdx = i
		m, _ = pressKeys(t, m, "enter")
		require.Equal(t, agentModeAllowFromEdit, m.mode)
		m.fieldCursor = afFieldSave
		m, _ = pressKeys(t, m, "enter")
		require.Equal(t, agentModeAllowFrom, m.mode)
	}
	m, _ = pressKeys(t, m, "esc")
	require.Equal(t, agentModeChannelEdit, m.mode)
	assert.Contains(t, m.View(), "2 entries: +15551234567, +15557654321, U123")
	m.fieldCursor = chItemSave
	m, _ = pressKeys(t, m, "enter") // save channel
	m, _ = pressKeys(t, m, "esc")   // back to agent menu
	m.editCursor = editItemSave
	_, cmd := pressKeys(t, m, "enter") // save agent
	require.NotNil(t, cmd)
	assert.Equal(t, savedMsg{}, cmd())

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func TestAgentMgrAllowFromEditsEveryField(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name:     "alpha",
		Model:    config.Models("p/a"),
		Channels: []config.ChannelConfig{{Type: "slack", AllowFrom: []config.AllowFromEntry{{From: "*"}}}},
	}}}
	m := openAllowFromForChannel(t, newAgentMgrModel(cfg, ""))

	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, agentModeAllowFromEdit, m.mode)
	assert.Contains(t, m.View(), "Allow-from entry")
	texts := []struct {
		cursor  int
		initial string
		input   string
	}{
		{afFieldFrom, "*", "U1, U2"},
		{afFieldAllowedGroups, "", "C1"},
		{afFieldMentionPrefixes, "", "@bot, !a"},
		{afFieldExcludePrefixes, "", "/"},
		{afFieldAllowedTools, "", "tool_a, tool_b"},
		{afFieldModel, "", "p/m"},
		{afFieldFallbacks, "", "p/f"},
	}
	for _, tx := range texts {
		m.fieldCursor = tx.cursor
		m, _ = pressKeys(t, m, "enter")
		require.Equal(t, agentModeTextEdit, m.mode)
		assert.Equal(t, tx.initial, m.textInput.Value())
		m = typeAgentText(t, m, tx.input)
		require.Equal(t, agentModeAllowFromEdit, m.mode)
	}
	for _, cursor := range []int{afFieldEnabled, afFieldRespondToMentions, afFieldMentionGroupOnly} {
		m.fieldCursor = cursor
		m, _ = pressKeys(t, m, " ")
	}
	want := config.AllowFromEntry{
		Enabled:                boolPtr(false),
		From:                   "U1, U2",
		AllowedGroups:          "C1",
		MentionPrefixes:        []string{"@bot", "!a"},
		ExcludePrefixes:        []string{"/"},
		RespondToMentions:      true,
		MentionPrefixGroupOnly: boolPtr(false),
		RestrictTools:          []string{"tool_a", "tool_b"},
		Model:                  "p/m",
		Fallbacks:              []string{"p/f"},
	}
	assert.Equal(t, want, m.allowEntry)

	// Back discards the entry edits.
	m.fieldCursor = afFieldBack
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, []config.AllowFromEntry{{From: "*"}}, m.channel.AllowFrom)

	// Edit again and save.
	m, _ = pressKeys(t, m, "enter")
	m.allowEntry = cloneAllowFromEntry(want)
	m.fieldCursor = afFieldSave
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, []config.AllowFromEntry{want}, m.channel.AllowFrom)
	assert.Equal(t, []config.AllowFromEntry{{From: "*"}}, cfg.Agents[0].Channels[0].AllowFrom, "the stored config is untouched until the channel is saved")

	// Toggling the default-true flags back on removes them from the entry.
	m, _ = pressKeys(t, m, "e")
	assert.Nil(t, m.channel.AllowFrom[0].Enabled)
	m, _ = pressKeys(t, m, "enter")
	m.fieldCursor = afFieldMentionGroupOnly
	m, _ = pressKeys(t, m, "enter")
	assert.Nil(t, m.allowEntry.MentionPrefixGroupOnly)
	assert.Equal(t, boolPtr(false), m.channel.AllowFrom[0].MentionPrefixGroupOnly, "unsaved edits do not alias the channel")
}

func TestAgentMgrAllowFromListAddDeleteNavigate(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m.mode = agentModeChannelEdit
	m.channel = config.ChannelConfig{Type: "signal"}
	m.fieldCursor = chItemAllowFrom
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, agentModeAllowFrom, m.mode)
	assert.Contains(t, m.View(), "No allow-from entries")

	// Edit, delete and toggle do nothing without entries.
	m, _ = pressKeys(t, m, "enter", "d", "e")
	assert.Equal(t, agentModeAllowFrom, m.mode)
	assert.Nil(t, m.channel.AllowFrom)

	// Adding then backing out keeps the list empty.
	m, _ = pressKeys(t, m, "n")
	require.Equal(t, agentModeAllowFromEdit, m.mode)
	m.fieldCursor = afFieldBack
	m, _ = pressKeys(t, m, "enter")
	assert.Nil(t, m.channel.AllowFrom)
	assert.Equal(t, 0, m.allowIdx)

	for _, from := range []string{"A", "B"} {
		m, _ = pressKeys(t, m, "n")
		m.fieldCursor = afFieldFrom
		m, _ = pressKeys(t, m, "enter")
		m = typeAgentText(t, m, from)
		m.fieldCursor = afFieldSave
		m, _ = pressKeys(t, m, "enter")
	}
	require.Equal(t, []config.AllowFromEntry{{From: "A", RespondToMentions: true}, {From: "B", RespondToMentions: true}}, m.channel.AllowFrom)
	assert.Equal(t, 1, m.allowIdx)
	assert.Contains(t, m.View(), "DMs only")

	m, _ = pressKeys(t, m, "down", "j")
	assert.Equal(t, 1, m.allowIdx)
	m, _ = pressKeys(t, m, "up", "k")
	assert.Equal(t, 0, m.allowIdx)

	m, _ = pressKeys(t, m, "down", "delete")
	assert.Equal(t, []config.AllowFromEntry{{From: "A", RespondToMentions: true}}, m.channel.AllowFrom)
	assert.Equal(t, 0, m.allowIdx)
	m, _ = pressKeys(t, m, "d")
	assert.Nil(t, m.channel.AllowFrom)

	m, _ = pressKeys(t, m, "esc")
	assert.Equal(t, agentModeChannelEdit, m.mode)
	assert.Contains(t, m.View(), "none")

	m.mode = agentModeAllowFrom
	_, cmd := pressKeys(t, m, "ctrl+c")
	assert.True(t, isQuitCmd(cmd))
	m.mode = agentModeAllowFromEdit
	m, _ = pressKeys(t, m, "esc")
	assert.Equal(t, agentModeAllowFrom, m.mode)
}

func TestAllowFromSummary(t *testing.T) {
	assert.Equal(t, "DMs only", allowFromSummary(config.AllowFromEntry{From: "*"}))
	assert.Equal(t, "disabled · groups: * · model: p/m · 2 tools", allowFromSummary(config.AllowFromEntry{
		Enabled: boolPtr(false), AllowedGroups: "*", Model: "p/m", RestrictTools: []string{"a", "b"},
	}))
}
