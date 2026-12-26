package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func TestAgentMgrModelBalanceEditRoundTrip(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m, _ = pressKeys(t, m, "n")
	m.draft.ModelBalance = "round_robin"
	m.editCursor = editItemModelBalance
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, agentModeTextEdit, m.mode)
	assert.Equal(t, agentFieldModelBalance, m.textTarget)
	assert.Equal(t, "round_robin", m.textInput.Value())

	m = typeAgentText(t, m, "RANDOM")
	assert.Equal(t, agentModeEditMenu, m.mode)
	assert.Equal(t, "random", m.draft.ModelBalance, "balance is stored lowercased")
}

func TestAgentMgrOpenProjectsClampsNegativeIndex(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m, _ = pressKeys(t, m, "n")
	m.projectIdx = -1
	m.editCursor = editItemProjects
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, agentModeProjects, m.mode)
	assert.Equal(t, 0, m.projectIdx)
}

func TestAgentMgrActivatePermissionsItemIgnoresNonPermissionItem(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, "")
	m, _ = pressKeys(t, m, "n")
	m.editCursor = editItemName
	next, cmd := m.activatePermissionsItem()
	assert.Nil(t, cmd)
	got := next.(agentMgrModel)
	assert.Equal(t, agentModeEditMenu, got.mode)
	assert.Nil(t, got.draft.Permissions, "no permissions are created for a non-permission item")
}

func TestAgentMgrCompactDraftPermissions(t *testing.T) {
	t.Run("nil permissions stay nil", func(t *testing.T) {
		m := newAgentMgrModel(&config.Config{}, "")
		m.compactDraftPermissions()
		assert.Nil(t, m.draft.Permissions)
	})
	t.Run("empty filesystem allow list is dropped", func(t *testing.T) {
		m := newAgentMgrModel(&config.Config{}, "")
		m.draft.Permissions = &config.PermissionsConfig{
			Tools:      []string{"read"},
			Filesystem: &config.FilesystemPermissionsConfig{AllowedPaths: []string{}},
		}
		m.compactDraftPermissions()
		require.NotNil(t, m.draft.Permissions)
		assert.Nil(t, m.draft.Permissions.Filesystem)
		assert.Equal(t, []string{"read"}, m.draft.Permissions.Tools)
	})
}
