package cmd

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authpkg "github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
)

// providerConfigIssues runs config_validate's checks against the saved
// config and the store, returning only models.providers issues.
func providerConfigIssues(t *testing.T, cfgPath string, st *providerTestStore) []config.Issue {
	t.Helper()
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	var issues []config.Issue
	for _, is := range config.Validate(loaded, st.Get) {
		if strings.HasPrefix(is.Field, "models.providers") {
			issues = append(issues, is)
		}
	}
	return issues
}

func TestProviderMgrEndpointRejectsInvalidBaseURI(t *testing.T) {
	for _, bad := range []string{"not a url", "ftp://host:99999", "http://host:99999"} {
		m, st, cfgPath := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "ollama")
		m, _ = pressKeys(t, m, "enter")
		m = typeProviderText(t, m, bad)
		m, _ = pressKeys(t, m, "enter")

		assert.Equal(t, "endpoint", m.mode, bad)
		assert.Equal(t, config.ValidateBaseURI(bad).Error(), m.err, bad)
		_, err := os.Stat(cfgPath)
		assert.True(t, os.IsNotExist(err), "aviary.yaml is not written for %q", bad)
		assert.Empty(t, st.data)
		_, ok := m.providerConfig("ollama")
		assert.False(t, ok)
	}
}

func TestProviderMgrEndpointBlankURIWithTokenIsDefaultEndpoint(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "vllm")
	m, _ = pressKeys(t, m, "enter", "tab")
	m = typeProviderText(t, m, "tok")
	m, _ = pressKeys(t, m, "enter")

	assert.Equal(t, "vLLM endpoint saved.", m.message)
	assert.Equal(t, "tok", st.data["vllm:default"])
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, config.ProviderConfig{Auth: "auth:vllm:default"}, loaded.Models.Providers["vllm"])
	assert.Regexp(t, `vLLM\s+endpoint · Default endpoint · bearer token\n`, m.View())
	assert.Empty(t, providerConfigIssues(t, cfgPath, st))
}

func TestProviderMgrEndpointKeepsStoredTokenReference(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	st.data["ollama:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"ollama": {Auth: "auth:ollama:default", BaseURI: "http://old:11434"},
	}
	m.cursor = providerIndex(t, "ollama")
	m, _ = pressKeys(t, m, "enter")
	assert.Contains(t, m.View(), "[ ] Remove token")
	m.baseInput.SetValue("http://new:11434")
	m, _ = pressKeys(t, m, "enter")

	assert.Equal(t, "Ollama endpoint saved.", m.message)
	assert.Equal(t, "tok", st.data["ollama:default"])
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, config.ProviderConfig{Auth: "auth:ollama:default", BaseURI: "http://new:11434"}, loaded.Models.Providers["ollama"])
	assert.Empty(t, providerConfigIssues(t, cfgPath, st))
}

func TestProviderMgrEndpointRemoveTokenCheckbox(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	st.data["vllm:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"vllm": {Auth: "auth:vllm:default", BaseURI: "http://gpu:8000"},
	}
	m.cursor = providerIndex(t, "vllm")
	m, _ = pressKeys(t, m, "enter", "tab", "tab")
	assert.Equal(t, 2, m.endpointFocus)
	assert.False(t, m.baseInput.Focused())
	assert.False(t, m.keyInput.Focused())
	m, _ = pressKeys(t, m, " ")
	assert.True(t, m.removeToken)
	assert.Contains(t, m.View(), "[x] Remove token")
	m, _ = pressKeys(t, m, "tab")
	assert.Equal(t, 0, m.endpointFocus, "tab wraps to the Base URI")
	m, _ = pressKeys(t, m, "enter")

	assert.Equal(t, "vLLM endpoint saved.", m.message)
	assert.NotContains(t, st.data, "vllm:default")
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, config.ProviderConfig{BaseURI: "http://gpu:8000"}, loaded.Models.Providers["vllm"])
	assert.Regexp(t, `vLLM\s+endpoint · http://gpu:8000 · no bearer token\n`, m.View())
	assert.Empty(t, providerConfigIssues(t, cfgPath, st))
}

func TestProviderMgrEndpointNothingSetRemovesBlock(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	m.cfg.Models.Providers = map[string]config.ProviderConfig{"ollama": {BaseURI: "http://o:11434"}}
	m.cursor = providerIndex(t, "ollama")
	m, _ = pressKeys(t, m, "enter")
	m.baseInput.SetValue("")
	m, _ = pressKeys(t, m, "enter")

	assert.Equal(t, "Ollama endpoint removed.", m.message)
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, loaded.Models.Providers, "ollama")
	assert.Regexp(t, `Ollama\s+not connected`, m.View())
	assert.Empty(t, providerConfigIssues(t, cfgPath, st))
}

func TestProviderMgrTokenOnlyEndpointListedAsDefaultEndpoint(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	st.data["ollama:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{"ollama": {Auth: "auth:ollama:default"}}
	assert.Regexp(t, `Ollama\s+endpoint · Default endpoint · bearer token\n`, m.View())

	m.cfg.Models.Providers = map[string]config.ProviderConfig{"vllm": {}}
	assert.Regexp(t, `vLLM\s+endpoint · Default endpoint · no bearer token\n`, m.View())
}

func TestProviderMgrOAuthStatusLabels(t *testing.T) {
	raw, err := json.Marshal(authpkg.OAuthToken{AccessToken: "a", ExpiresAt: time.Now().Add(-time.Hour).UnixMilli()})
	require.NoError(t, err)
	expired := string(raw)
	for raw, want := range map[string]string{
		"plain-token": "oauth: Authorized",
		expired:       "oauth: Expired: re-authorize",
		"{}":          "oauth: Invalid token: re-authorize",
	} {
		m, st, _ := newTestProviderMgr(t)
		st.data["anthropic:oauth"] = raw
		assert.Equal(t, want, m.providerState(tuiProviders[providerIndex(t, "anthropic")]), raw)
		assert.Equal(t, want, "oauth: "+oauthStatusLabel(authpkg.OAuthTokenStatus(raw)))
	}

	m, st, _ := newTestProviderMgr(t)
	st.data["openai:oauth"] = "tok"
	st.data["openai:default"] = "sk"
	assert.Regexp(t, `OpenAI\s+oauth: Authorized \+ api key`, m.View())
}

func TestProviderMgrRemoveAPIKeyClearsAuthReferences(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	st.data["openai:default"] = "sk"
	st.data["openai:oauth"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"openai":    {Auth: "auth:openai:default"},
		"anthropic": {Auth: "auth:openai:default", BaseURI: "http://proxy:9000"},
		"gemini":    {Auth: "auth:gemini:default"},
	}
	st.data["gemini:default"] = "g"
	m.cursor = providerIndex(t, "openai")

	m, _ = pressKeys(t, m, "d")
	require.Equal(t, "providerremove", m.mode)
	assert.Equal(t, []providerRemoval{
		{label: "OAuth token", credential: "openai:oauth"},
		{label: "API key", credential: "openai:default"},
	}, m.removeOptions)
	view := m.View()
	assert.Contains(t, view, "Remove from OpenAI")
	m, _ = pressKeys(t, m, "down", "enter")

	assert.Equal(t, "", m.mode)
	assert.Equal(t, "OpenAI api key removed.", m.message)
	assert.NotContains(t, st.data, "openai:default")
	assert.Equal(t, "tok", st.data["openai:oauth"])
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, loaded.Models.Providers, "openai", "block with nothing else is dropped")
	assert.Equal(t, config.ProviderConfig{BaseURI: "http://proxy:9000"}, loaded.Models.Providers["anthropic"], "block with a base URI is kept")
	assert.Equal(t, config.ProviderConfig{Auth: "auth:gemini:default"}, loaded.Models.Providers["gemini"])
	assert.Empty(t, providerConfigIssues(t, cfgPath, st))
	assert.Regexp(t, `OpenAI\s+oauth: Authorized\n`, m.View())
}

func TestProviderMgrRemoveOAuthToken(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	st.data["anthropic:oauth"] = "tok"
	m.cursor = providerIndex(t, "anthropic")
	m, _ = pressKeys(t, m, "d", "y")
	assert.Equal(t, "Anthropic oauth token removed.", m.message)
	assert.Empty(t, st.data)
	assert.Regexp(t, `Anthropic\s+not connected`, m.View())
}

func TestProviderMgrRemoveEndpointConnectionAndToken(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	st.data["vllm:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"vllm": {Auth: "auth:vllm:default", BaseURI: "http://gpu:8000"},
	}
	m.cursor = providerIndex(t, "vllm")

	// The bearer token alone.
	m, _ = pressKeys(t, m, "d")
	assert.Equal(t, []providerRemoval{
		{label: "Endpoint connection"},
		{label: "Bearer token only", credential: "vllm:default"},
	}, m.removeOptions)
	m, _ = pressKeys(t, m, "down", "enter")
	assert.Equal(t, "vLLM bearer token only removed.", m.message)
	assert.Empty(t, st.data)
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, config.ProviderConfig{BaseURI: "http://gpu:8000"}, loaded.Models.Providers["vllm"])
	assert.Empty(t, providerConfigIssues(t, cfgPath, st))

	// Then the connection.
	st.data["vllm:default"] = "tok2"
	m, _ = pressKeys(t, m, "d", "enter")
	assert.Equal(t, "vLLM endpoint connection removed.", m.message)
	assert.Empty(t, st.data)
	loaded, err = config.Load(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, loaded.Models.Providers, "vllm")
	assert.Regexp(t, `vLLM\s+not connected`, m.View())
}

func TestProviderMgrRemoveNothingCancelAndErrors(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "meta")
	m, _ = pressKeys(t, m, "d")
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "Meta (Muse) has nothing to remove.", m.err)

	st.data["meta:default"] = "k"
	m, _ = pressKeys(t, m, "d", "esc")
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "k", st.data["meta:default"])

	m, _ = pressKeys(t, m, "d")
	_, cmd := pressKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))

	st.deleteErr = errors.New("delete failed")
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, "delete failed", m.err)

	// A failed config save leaves the in-memory config untouched.
	st.deleteErr = nil
	m.cfg.Models.Providers = map[string]config.ProviderConfig{"meta": {Auth: "auth:meta:default"}}
	blockConfigPath(t, &m)
	m, _ = pressKeys(t, m, "d", "enter")
	assert.Contains(t, m.err, "creating config dir")
	assert.Contains(t, m.cfg.Models.Providers, "meta")
	assert.Equal(t, "k", st.data["meta:default"])
}

func TestProviderMgrAddSecretOverwriteConfirm(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	st.data["brave"] = "old"
	m.refreshSecrets()
	m.cursor = m.rowCount() - 1
	m, _ = pressKeys(t, m, "enter")
	m.secretNameInput.SetValue("auth:brave")
	m.secretValueInput.SetValue("new")
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, "secretoverwrite", m.mode)
	assert.Contains(t, m.View(), "Overwrite secret brave?")
	assert.Equal(t, "old", st.data["brave"])

	m, _ = pressKeys(t, m, "n")
	assert.Equal(t, "secretadd", m.mode)
	assert.Equal(t, "old", st.data["brave"])

	m, _ = pressKeys(t, m, "enter", "y")
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "new", st.data["brave"])
	assert.Equal(t, "Secret stored: brave", m.message)

	m.cursor = m.rowCount() - 1
	m, _ = pressKeys(t, m, "enter")
	m.secretNameInput.SetValue("brave")
	m.secretValueInput.SetValue("x")
	m, _ = pressKeys(t, m, "enter")
	_, cmd := pressKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))
}

func TestProviderMgrAddSecretRejectsProviderKeysAnyCase(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	m.cursor = m.rowCount() - 1
	m, _ = pressKeys(t, m, "enter")
	m.secretNameInput.SetValue("Anthropic:OAuth")
	m.secretValueInput.SetValue("v")
	m, _ = pressKeys(t, m, "enter")
	assert.Contains(t, m.err, "provider credential")
	assert.Empty(t, st.data)
}

// blockConfigPath points m at a config path whose parent is a file, so every
// config save fails.
func blockConfigPath(t *testing.T, m *providerMgrModel) {
	t.Helper()
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	m.cfgPath = filepath.Join(blocker, "aviary.yaml")
}

func TestProviderMgrEndpointRemoveTokenDeleteFails(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	st.data["vllm:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"vllm": {Auth: "auth:vllm:default", BaseURI: "http://gpu:8000"},
	}
	st.deleteErr = errors.New("delete failed")

	removed, err := m.saveEndpoint(tuiProviders[providerIndex(t, "vllm")], "http://gpu:8000", "", true)
	require.EqualError(t, err, "delete failed")
	assert.False(t, removed)
	assert.Equal(t, "tok", st.data["vllm:default"])
	// The config was saved without the auth reference before the delete.
	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, config.ProviderConfig{BaseURI: "http://gpu:8000"}, loaded.Models.Providers["vllm"])
}

func TestProviderMgrRemoveEndpointConnectionSaveFails(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	st.data["vllm:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"vllm": {Auth: "auth:vllm:default", BaseURI: "http://gpu:8000"},
	}
	m.cursor = providerIndex(t, "vllm")
	blockConfigPath(t, &m)

	m, _ = pressKeys(t, m, "d", "enter")
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "", m.message)
	assert.Contains(t, m.err, "creating config dir")
	assert.Contains(t, m.cfg.Models.Providers, "vllm")
	assert.Equal(t, "tok", st.data["vllm:default"])
}

func TestProviderMgrDeleteCredentialMissing(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	// With nothing stored, Delete is never called, so its error is unseen.
	st.deleteErr = errors.New("delete failed")
	require.NoError(t, m.deleteCredential("vllm:default"))
	require.NoError(t, m.deleteCredential(""))

	// A credential that vanishes before Delete reports not found.
	st.data["vllm:default"] = "tok"
	st.deleteErr = &authpkg.ErrNotFound{Key: "vllm:default"}
	require.NoError(t, m.deleteCredential("vllm:default"))

	st.deleteErr = errors.New("delete failed")
	require.EqualError(t, m.deleteCredential("vllm:default"), "delete failed")
}

func TestProviderMgrRemovePickerMovesUp(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	st.data["vllm:default"] = "tok"
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"vllm": {Auth: "auth:vllm:default", BaseURI: "http://gpu:8000"},
	}
	m.cursor = providerIndex(t, "vllm")

	m, _ = pressKeys(t, m, "d", "up")
	assert.Equal(t, 0, m.removeIndex, "up stops at the first option")
	m, _ = pressKeys(t, m, "j", "j")
	assert.Equal(t, 1, m.removeIndex, "down stops at the last option")
	m, _ = pressKeys(t, m, "k")
	assert.Equal(t, 0, m.removeIndex)
	m, _ = pressKeys(t, m, "down", "up")
	assert.Equal(t, 0, m.removeIndex)
	assert.Equal(t, "providerremove", m.mode)

	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, "vLLM endpoint connection removed.", m.message)
	assert.Empty(t, st.data)
}
