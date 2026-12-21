package cmd

import (
	"path/filepath"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func newSecretsProviderMgr(t *testing.T, names ...string) (providerMgrModel, *providerTestStore) {
	t.Helper()
	st := newProviderTestStore()
	for _, n := range names {
		st.data[n] = n + "-value"
	}
	cfg := config.Default()
	return newProviderMgrModel(&cfg, filepath.Join(t.TempDir(), "aviary.yaml"), st), st
}

func TestProviderMgrRefreshSecretsClampsCursorWhenListShrinks(t *testing.T) {
	m, st := newSecretsProviderMgr(t, "alpha", "beta", "gamma")
	require.Equal(t, []string{"alpha", "beta", "gamma"}, m.secrets)
	m.cursor = m.rowCount() - 1
	require.True(t, m.addSecretSelected())

	// Secrets removed elsewhere (another client) shrink the list under the cursor.
	delete(st.data, "beta")
	delete(st.data, "gamma")
	m.refreshSecrets()

	assert.Equal(t, []string{"alpha"}, m.secrets)
	assert.Equal(t, m.rowCount()-1, m.cursor, "cursor clamps to the last row")
	assert.True(t, m.addSecretSelected())
}

func TestProviderMgrAddSecretTabCyclesFocus(t *testing.T) {
	m, _ := newSecretsProviderMgr(t)
	m.cursor = m.rowCount() - 1
	m, _ = sendProviderKeys(t, m, "enter")
	require.Equal(t, "secretadd", m.mode)
	require.True(t, m.secretNameInput.Focused())

	m, cmd := sendProviderKeys(t, m, "tab")
	assert.Nil(t, cmd)
	assert.False(t, m.secretNameInput.Focused())
	assert.True(t, m.secretValueInput.Focused())

	m, cmd = sendProviderKeys(t, m, "tab")
	assert.Nil(t, cmd)
	assert.True(t, m.secretNameInput.Focused(), "second Tab returns to the name field")
	assert.False(t, m.secretValueInput.Focused())

	m, _ = sendProviderKeys(t, m, "x")
	assert.Equal(t, "x", m.secretNameInput.Value(), "typing goes to the name field again")
	assert.Empty(t, m.secretValueInput.Value())
}

func TestProviderMgrSecretDeleteWithoutSelectedSecret(t *testing.T) {
	m, st := newSecretsProviderMgr(t, "alpha")
	m.cursor = m.rowCount() - 1 // "+ Add secret", not a secret
	m.mode = "secretdelete"

	m, cmd := sendProviderKeys(t, m, "y")
	assert.Nil(t, cmd)
	assert.Equal(t, "", m.mode)
	assert.Empty(t, m.err)
	assert.Empty(t, m.message)
	assert.Contains(t, st.data, "alpha", "nothing is deleted")
	assert.Equal(t, []string{"alpha"}, m.secrets)
}

func TestProviderMgrSecretListHighlightsSelectedRow(t *testing.T) {
	m, _ := newSecretsProviderMgr(t, "alpha", "beta")

	m.cursor = len(tuiProviders) + 1
	view := ansi.Strip(m.View())
	assert.Contains(t, view, "> beta")
	assert.Contains(t, view, "  alpha")
	assert.NotContains(t, view, "> alpha")
	assert.Contains(t, view, "  + Add secret")

	m.cursor = m.rowCount() - 1
	view = ansi.Strip(m.View())
	assert.Contains(t, view, "> + Add secret")
	assert.NotContains(t, view, "> beta")
}
