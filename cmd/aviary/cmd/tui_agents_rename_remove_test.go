package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

func writeAgentMemory(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(store.AgentDir(name), "MEMORY.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func agentNames(t *testing.T, cfgPath string) []string {
	t.Helper()
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	var names []string
	for _, a := range loaded.Agents {
		names = append(names, a.Name)
	}
	return names
}

func TestAgentMgrRenameMovesAgentData(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/a")}}}
	require.NoError(t, config.Save(cfgPath, cfg))
	oldMemory := writeAgentMemory(t, "bot", "remember this")

	m := newAgentMgrModel(cfg, cfgPath)
	m, _ = pressKeys(t, m, "enter")
	m.editCursor = editItemName
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "bot2")
	// Another field changes in the same edit, so only the explicit rename
	// can pair bot with bot2.
	m.editCursor = editItemModel
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "anthropic/b")

	m.editCursor = editItemSave
	m, cmd := pressKeys(t, m, "enter")
	require.NotNil(t, cmd)
	require.Equal(t, "", m.err)
	assert.Equal(t, savedMsg{}, cmd())

	assert.Equal(t, []string{"bot2"}, agentNames(t, cfgPath))
	got, err := os.ReadFile(filepath.Join(store.AgentDir("bot2"), "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "remember this", string(got))
	_, err = os.Stat(oldMemory)
	assert.True(t, os.IsNotExist(err), "the old agent directory is moved, not copied")
}

func TestAgentMgrRemoveCancelLeavesConfig(t *testing.T) {
	for _, key := range []string{"esc", "n"} {
		t.Run(key, func(t *testing.T) {
			cfgPath, _ := agentMgrTestPaths(t)
			cfg := &config.Config{Agents: []config.AgentConfig{
				{Name: "a", Model: config.Models("p/a")}, {Name: "saved", Model: config.Models("p/b")},
			}}
			require.NoError(t, config.Save(cfgPath, cfg))
			m := newAgentMgrModel(cfg, cfgPath)
			m, _ = pressKeys(t, m, "down", "d")
			require.Equal(t, agentModeRemoveConfirm, m.mode)
			view := m.View()
			assert.Contains(t, view, `Remove agent "saved"?`)
			assert.Contains(t, view, "[ ] Delete session data and files", "delete data defaults off")

			m, cmd := pressKeys(t, m, key)
			assert.Nil(t, cmd)
			assert.Equal(t, agentModeList, m.mode)
			assert.Len(t, m.cfg.Agents, 2)
			assert.Equal(t, []string{"a", "saved"}, agentNames(t, cfgPath))
		})
	}
}

func TestAgentMgrRemoveConfirmKeepsOrDeletesData(t *testing.T) {
	cases := []struct {
		name     string
		keys     []string
		wantKept bool
	}{
		{"keep data by default", []string{"d", "enter"}, true},
		{"toggle on then off keeps data", []string{"d", " ", " ", "y"}, true},
		{"delete data", []string{"d", " ", "enter"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath, _ := agentMgrTestPaths(t)
			cfg := &config.Config{Agents: []config.AgentConfig{
				{Name: "bot", Model: config.Models("p/a")}, {Name: "other", Model: config.Models("p/b")},
			}}
			require.NoError(t, config.Save(cfgPath, cfg))
			memory := writeAgentMemory(t, "bot", "data")
			otherMemory := writeAgentMemory(t, "other", "other data")

			m := newAgentMgrModel(cfg, cfgPath)
			m, _ = pressKeys(t, m, tc.keys[:len(tc.keys)-1]...)
			if !tc.wantKept {
				assert.Contains(t, m.View(), "[x] Delete session data and files")
			}
			m, cmd := pressKeys(t, m, tc.keys[len(tc.keys)-1])
			require.NotNil(t, cmd)
			assert.Equal(t, agentModeList, m.mode)
			assert.False(t, m.removeData, "the choice resets after removing")
			assert.Equal(t, savedMsg{}, cmd())

			assert.Equal(t, []string{"other"}, agentNames(t, cfgPath))
			_, err := os.Stat(memory)
			if tc.wantKept {
				assert.NoError(t, err, "the agent's data stays on disk")
			} else {
				assert.True(t, os.IsNotExist(err), "the agent's data directory is deleted")
				_, err = os.Stat(store.AgentDir("bot"))
				assert.True(t, os.IsNotExist(err))
			}
			_, err = os.Stat(otherMemory)
			assert.NoError(t, err, "other agents' data is untouched")
		})
	}
}

func TestAgentMgrRemoveReportsReleaseError(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	orig := releaseAgentData
	t.Cleanup(func() { releaseAgentData = orig })
	var gotName string
	var gotDelete bool
	releaseAgentData = func(a config.AgentConfig, deleteData bool) error {
		gotName, gotDelete = a.Name, deleteData
		return errors.New("boom")
	}
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/a")}}}
	m := newAgentMgrModel(cfg, cfgPath)
	m, cmd := pressKeys(t, m, "d", "x", "enter")
	require.NotNil(t, cmd)
	msg, ok := cmd().(errMsg)
	require.True(t, ok)
	assert.Contains(t, string(msg), `agent "bot" removed, but its data was not deleted: boom`)
	assert.Equal(t, "bot", gotName)
	assert.True(t, gotDelete)
	assert.Empty(t, m.cfg.Agents)
}

func TestAgentMgrRemoveOnEmptyListIsNoop(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m, cmd := pressKeys(t, m, "d")
	assert.Nil(t, cmd)
	assert.Equal(t, agentModeList, m.mode)
	m.mode = agentModeRemoveConfirm
	assert.Contains(t, m.View(), `Remove agent ""?`)
	m, cmd = pressKeys(t, m, "ctrl+c")
	assert.True(t, isQuitCmd(cmd))
	m, cmd = pressKeys(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, agentModeList, m.mode)
}

func TestAgentMgrRenameReportsMoveError(t *testing.T) {
	cfgPath, _ := agentMgrTestPaths(t)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/a")}}}
	orig := renameAgentDirs
	t.Cleanup(func() { renameAgentDirs = orig })
	var gotRenames []store.AgentRename
	renameAgentDirs = func(_, _ *config.Config, renames []store.AgentRename) error {
		gotRenames = renames
		return errors.New("boom")
	}

	m := newAgentMgrModel(cfg, cfgPath)
	m, _ = pressKeys(t, m, "enter")
	m.editCursor = editItemName
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "bot2")
	m.editCursor = editItemSave
	_, cmd := pressKeys(t, m, "enter")
	require.NotNil(t, cmd)
	msg, ok := cmd().(errMsg)
	require.True(t, ok)
	assert.Contains(t, string(msg), "config saved, but the agent's data was not moved: boom")
	assert.Equal(t, []store.AgentRename{{From: "bot", To: "bot2"}}, gotRenames)
	assert.Equal(t, []string{"bot2"}, agentNames(t, cfgPath))
}
