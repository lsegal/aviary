package cmd

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// parityAgent is a valid agent with one valid Signal channel.
func parityAgent(entries ...config.AllowFromEntry) config.AgentConfig {
	if len(entries) == 0 {
		entries = []config.AllowFromEntry{{From: "*"}}
	}
	return config.AgentConfig{
		Name:  "alpha",
		Model: config.Models("anthropic/claude"),
		Channels: []config.ChannelConfig{{
			Type: "signal", ID: "+15551234567", URL: "127.0.0.1:7583", AllowFrom: entries,
		}},
	}
}

// saveChannelAndAgent saves the open channel draft, then the agent.
func saveChannelAndAgent(t *testing.T, m agentMgrModel) (agentMgrModel, func() any) {
	t.Helper()
	require.Equal(t, agentModeChannelEdit, m.mode)
	m.fieldCursor = chItemSave
	m, _ = pressKeys(t, m, "enter")
	m, _ = pressKeys(t, m, "esc")
	m.editCursor = editItemSave
	m, cmd := pressKeys(t, m, "enter")
	if cmd == nil {
		return m, nil
	}
	return m, func() any { return cmd() }
}

func TestAgentMgrRestrictToolsNoTools(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	cfg := &config.Config{Agents: []config.AgentConfig{parityAgent()}}
	m := openAllowFromForChannel(t, newAgentMgrModel(cfg, cfgPath))

	// A new entry restricted to no tools.
	m, _ = pressKeys(t, m, "n")
	m.fieldCursor = afFieldFrom
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "+15550000000")
	assert.Contains(t, m.View(), "all tools")
	m.fieldCursor = afFieldRestrictTools
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, config.ToolRestriction{}, m.allowEntry.RestrictTools)
	assert.Contains(t, m.View(), "No tools")
	// Confirming the empty tool list keeps the restriction.
	m.fieldCursor = afFieldAllowedTools
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "")
	assert.Equal(t, config.ToolRestriction{}, m.allowEntry.RestrictTools)
	m.fieldCursor = afFieldSave
	m, _ = pressKeys(t, m, "enter")
	assert.Contains(t, m.View(), "No tools")
	m, _ = pressKeys(t, m, "esc")
	_, save := saveChannelAndAgent(t, m)
	require.NotNil(t, save)
	require.Equal(t, savedMsg{}, save())

	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "restrict_tools: []")
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	got := loaded.Agents[0].Channels[0].AllowFrom[1].RestrictTools
	require.NotNil(t, got)
	assert.Empty(t, got)
}

func TestAgentMgrRestrictToolsEditsKeepRestriction(t *testing.T) {
	cases := []struct {
		name     string
		restrict config.ToolRestriction
	}{
		{"unrestricted", nil},
		{"no tools", config.ToolRestriction{}},
		{"some tools", config.ToolRestriction{"web_search"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Agents: []config.AgentConfig{parityAgent(config.AllowFromEntry{From: "*", RestrictTools: tc.restrict})}}
			m := openAllowFromForChannel(t, newAgentMgrModel(cfg, ""))
			m, _ = pressKeys(t, m, "enter")
			// Open and confirm every text field unchanged.
			for _, cursor := range []int{afFieldFrom, afFieldAllowedGroups, afFieldMentionPrefixes, afFieldExcludePrefixes, afFieldAllowedTools, afFieldModel, afFieldFallbacks} {
				m.fieldCursor = cursor
				m, _ = pressKeys(t, m, "enter", "enter")
				require.Equal(t, agentModeAllowFromEdit, m.mode)
			}
			m.fieldCursor = afFieldRespondToMentions
			m, _ = pressKeys(t, m, "enter")
			assert.Equal(t, tc.restrict, m.allowEntry.RestrictTools)
			if tc.restrict == nil {
				assert.Nil(t, m.allowEntry.RestrictTools)
			} else {
				assert.NotNil(t, m.allowEntry.RestrictTools)
			}
		})
	}
}

func TestAgentMgrRestrictToolsToggleAndList(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m.mode = agentModeAllowFromEdit
	m.allowEntry = config.AllowFromEntry{From: "*"}

	// Naming tools while unrestricted restricts the entry to them.
	m.fieldCursor = afFieldAllowedTools
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "a, b")
	assert.Equal(t, config.ToolRestriction{"a", "b"}, m.allowEntry.RestrictTools)
	assert.Contains(t, m.View(), "a, b")
	assert.Equal(t, "DMs only · 2 tools", allowFromSummary(m.allowEntry))

	// The toggle lifts the restriction, then restores an empty one.
	m.fieldCursor = afFieldRestrictTools
	m, _ = pressKeys(t, m, "enter")
	assert.Nil(t, m.allowEntry.RestrictTools)
	assert.Equal(t, "DMs only", allowFromSummary(m.allowEntry))
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, config.ToolRestriction{}, m.allowEntry.RestrictTools)
	assert.Equal(t, "DMs only · No tools", allowFromSummary(m.allowEntry))

	assert.Equal(t, "all tools", restrictToolsLabel(nil))
	assert.Equal(t, "No tools", restrictToolsLabel(config.ToolRestriction{}))
	assert.Equal(t, "x, y", restrictToolsLabel(config.ToolRestriction{"x", "y"}))
}

func TestAgentMgrNewAllowFromRespondsToMentions(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{parityAgent()}}
	m := openAllowFromForChannel(t, newAgentMgrModel(cfg, ""))
	m, _ = pressKeys(t, m, "n")
	assert.True(t, m.allowEntry.RespondToMentions)
	assert.Contains(t, m.View(), "Respond mentions    on")
}

func TestAgentMgrChannelTypeSwitchClearsConnectionFields(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name:  "alpha",
		Model: config.Models("anthropic/claude"),
		Channels: []config.ChannelConfig{{
			Type: "slack", ID: "workspace-bot", URL: "xapp-1-abc", Token: "xoxb-1", AllowFrom: []config.AllowFromEntry{{From: "*"}},
		}},
	}}}
	m := newAgentMgrModel(cfg, "")
	m, _ = pressKeys(t, m, "enter")
	m.editCursor = editItemChannels
	m, _ = pressKeys(t, m, "enter", "enter")
	require.Equal(t, agentModeChannelEdit, m.mode)

	setType := func(value string) {
		m.fieldCursor = chItemType
		m, _ = pressKeys(t, m, "enter")
		m = typeAgentText(t, m, value)
	}
	setType("signal")
	assert.Equal(t, "signal", m.channel.Type)
	assert.Empty(t, m.channel.ID)
	assert.Empty(t, m.channel.URL)
	assert.Empty(t, m.channel.Token)

	m.fieldCursor = chItemURL
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "127.0.0.1:7583")

	// Switching back restores the Slack fields; switching again restores Signal's.
	setType("slack")
	assert.Equal(t, config.ChannelConfig{Type: "slack", ID: "workspace-bot", URL: "xapp-1-abc", Token: "xoxb-1", AllowFrom: []config.AllowFromEntry{{From: "*"}}}, m.channel)
	setType("signal")
	assert.Equal(t, "127.0.0.1:7583", m.channel.URL)
	assert.Empty(t, m.channel.Token)

	// Confirming the same type changes nothing.
	setType("signal")
	assert.Equal(t, "127.0.0.1:7583", m.channel.URL)

	// Reopening the channel starts a fresh edit with no stash.
	m.fieldCursor = chItemBack
	m, _ = pressKeys(t, m, "enter", "enter")
	assert.Nil(t, m.typeStash)
	assert.Equal(t, "xoxb-1", m.channel.Token)
}

func TestAgentMgrSaveRunsValidation(t *testing.T) {
	cases := []struct {
		name    string
		edit    func(*config.ChannelConfig)
		wantErr string
	}{
		{"blank from", func(ch *config.ChannelConfig) { ch.AllowFrom = append(ch.AllowFrom, config.AllowFromEntry{From: " "}) }, `allowFrom[1].from: allowFrom entry must have a non-empty "from" field`},
		{"empty id", func(ch *config.ChannelConfig) { ch.ID = "" }, "channels[0].id: channel id is required"},
		{"empty id on a disabled channel", func(ch *config.ChannelConfig) { off := false; ch.Enabled = &off; ch.ID = "" }, "channels[0].id: channel id is required"},
		{"slack token as signal address", func(ch *config.ChannelConfig) { ch.URL = "xapp-1-abc" }, "channels[0].url: signal daemon address looks like a Slack token"},
		{"group chat history below -1", func(ch *config.ChannelConfig) { ch.GroupChatHistory = -7 }, "channels[0].group_chat_history: group_chat_history must be a whole number of at least -1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath, _ := agentMgrTestPaths(t)
			cfg := &config.Config{Agents: []config.AgentConfig{parityAgent()}}
			m := newAgentMgrModel(cfg, cfgPath)
			m, _ = pressKeys(t, m, "enter")
			tc.edit(&m.draft.Channels[0])
			m.editCursor = editItemSave
			m, cmd := pressKeys(t, m, "enter")
			assert.Nil(t, cmd, "nothing is saved")
			assert.Equal(t, agentModeEditMenu, m.mode)
			assert.Contains(t, m.err, "Not saved: agents[0].")
			assert.Contains(t, m.err, tc.wantErr)
			assert.Contains(t, m.View(), tc.wantErr)
			assert.Equal(t, parityAgent(), cfg.Agents[0], "the stored config is untouched")
			_, err := os.Stat(cfgPath)
			assert.True(t, os.IsNotExist(err))
		})
	}
}

func TestAgentMgrSaveShowsWarningsWithoutBlocking(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	cfg := &config.Config{Agents: []config.AgentConfig{parityAgent()}}
	m := newAgentMgrModel(cfg, cfgPath)
	m, _ = pressKeys(t, m, "enter")
	m.draft.Channels[0].ID = "not-a-phone"
	m.editCursor = editItemSave
	m, cmd := pressKeys(t, m, "enter")
	require.NotNil(t, cmd)
	assert.Equal(t, savedMsg{}, cmd())
	assert.Empty(t, m.err)
	assert.Contains(t, m.message, "Warning: agents[0].channels[0].id: signal id")
	assert.Contains(t, m.View(), "Warning:")
	assert.Equal(t, "not-a-phone", cfg.Agents[0].Channels[0].ID)
}

func TestAgentMgrSaveKeepsExistingErrors(t *testing.T) {
	// An error already in the config does not block unrelated edits.
	cfgPath, _ := agentMgrTestPaths(t)
	broken := parityAgent()
	broken.Channels[0].ID = ""
	cfg := &config.Config{Agents: []config.AgentConfig{broken}}
	m := newAgentMgrModel(cfg, cfgPath)
	m, _ = pressKeys(t, m, "enter")
	m.draft.Channels[0].Model = "anthropic/other"
	m.editCursor = editItemSave
	m, cmd := pressKeys(t, m, "enter")
	require.NotNil(t, cmd)
	assert.Empty(t, m.err)
}

func TestAgentMgrShowsSaveErrors(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	next, cmd := m.Update(errMsg("disk full"))
	assert.Nil(t, cmd)
	assert.Equal(t, "disk full", next.(agentMgrModel).err)
	assert.Contains(t, next.View(), "disk full")
}

func TestAgentMgrGroupChatHistoryValidation(t *testing.T) {
	open := func(t *testing.T) agentMgrModel {
		t.Helper()
		m := newAgentMgrModel(&config.Config{}, "")
		m.mode = agentModeChannelEdit
		m.channel = config.ChannelConfig{Type: "signal", GroupChatHistory: 12}
		m.fieldCursor = chItemGroupChatHistory
		m, _ = pressKeys(t, m, "enter")
		return m
	}
	for _, bad := range []string{"2.5", "abc", "-7"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			m := typeAgentText(t, open(t), bad)
			assert.Equal(t, agentModeTextEdit, m.mode, "the editor stays open")
			assert.Equal(t, 12, m.channel.GroupChatHistory)
			assert.Equal(t, "group chat history must be a whole number of at least -1, not "+bad, m.err)
			assert.Contains(t, m.View(), "at least -1")
			// Esc leaves the old value.
			m, _ = pressKeys(t, m, "esc")
			assert.Equal(t, 12, m.channel.GroupChatHistory)
		})
	}
	for in, want := range map[string]int{"-1": -1, "0": 0, "100": 100, "": 0} {
		t.Run("accepts "+in, func(t *testing.T) {
			m := open(t)
			m.err = "group chat history must be a whole number of at least -1, not x"
			m = typeAgentText(t, m, in)
			assert.Equal(t, agentModeChannelEdit, m.mode)
			assert.Equal(t, want, m.channel.GroupChatHistory)
			assert.Empty(t, m.err)
		})
	}
}
