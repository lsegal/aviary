package cmd

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authpkg "github.com/lsegal/aviary/internal/auth"
)

func TestProviderMgrStartSignInWithoutFlowReturnsToMethod(t *testing.T) {
	stubSignIn(t)
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "meta")
	m.err = "old error"
	m.message = "old message"

	next, cmd := m.startSignIn()
	got := next.(providerMgrModel)
	assert.Nil(t, cmd)
	assert.Equal(t, "method", got.mode)
	assert.Equal(t, "", got.err)
	assert.Equal(t, "", got.message)
	assert.Equal(t, m.signIn.gen+1, got.signIn.gen)
	got.cancelSignIn()
}

func TestBrowserSignInCmdCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := false
	msg := browserSignInCmd(ctx, 7, func() (*authpkg.BrowserLoginStart, error) {
		started = true
		return &authpkg.BrowserLoginStart{AuthorizeURL: "https://example.test"}, nil
	})()
	got, ok := msg.(signInStartedMsg)
	require.True(t, ok)
	assert.False(t, started, "does not start a sign-in after cancellation")
	assert.Equal(t, 7, got.gen)
	assert.ErrorIs(t, got.err, context.Canceled)
	assert.Empty(t, got.url)
}

func TestProviderMgrHandleSignInStartedIgnoresStaleMessages(t *testing.T) {
	stubSignIn(t)
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "openai")
	m, _ = sendProviderKeys(t, m, "enter", "down", "enter")
	require.Equal(t, "signin", m.mode)
	defer m.cancelSignIn()

	next, cmd := m.Update(signInStartedMsg{gen: m.signIn.gen - 1, url: "https://stale.test"})
	assert.Nil(t, cmd)
	assert.Empty(t, next.(providerMgrModel).signIn.url, "wrong generation is dropped")

	left := m
	left.mode = "method"
	next, cmd = left.Update(signInStartedMsg{gen: m.signIn.gen, url: "https://late.test"})
	assert.Nil(t, cmd)
	got := next.(providerMgrModel)
	assert.Equal(t, "method", got.mode)
	assert.Empty(t, got.signIn.url, "message after leaving sign-in is dropped")
}

func TestProviderMgrHandleSignInStartedWithoutWaitStep(t *testing.T) {
	stubSignIn(t)
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "anthropic")
	m, _ = sendProviderKeys(t, m, "enter", "down", "enter")
	require.Equal(t, "signin", m.mode)
	defer m.cancelSignIn()

	next, cmd := m.Update(signInStartedMsg{gen: m.signIn.gen, url: "https://claude.test/authorize", browserOpened: false})
	assert.Nil(t, cmd, "Anthropic waits for a pasted code, not a background step")
	got := next.(providerMgrModel)
	assert.Equal(t, "signin", got.mode)
	assert.Equal(t, "https://claude.test/authorize", got.signIn.url)
	assert.False(t, got.signIn.browserOpened)
}

func TestProviderMgrSignInIgnoresKeysWithoutCodePrompt(t *testing.T) {
	stubSignIn(t)
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "openai")
	m, _ = sendProviderKeys(t, m, "enter", "down", "enter")
	require.Equal(t, "signin", m.mode)
	defer m.cancelSignIn()

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	assert.Nil(t, cmd)
	assert.Equal(t, "", next.(providerMgrModel).codeInput.Value(), "browser sign-in takes no input")
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.Equal(t, "signin", next.(providerMgrModel).mode)

	ant, _, _ := newTestProviderMgr(t)
	ant.cursor = providerIndex(t, "anthropic")
	ant, _ = sendProviderKeys(t, ant, "enter", "down", "enter")
	defer ant.cancelSignIn()
	ant = typeProviderText(t, ant, "code")
	ant, cmd = sendProviderKeys(t, ant, "enter")
	require.NotNil(t, cmd)
	require.True(t, ant.signIn.exchanging)
	next, cmd = ant.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	assert.Nil(t, cmd)
	assert.Equal(t, "code", next.(providerMgrModel).codeInput.Value(), "input is ignored while exchanging")
	next, cmd = ant.Update(tea.KeyMsg{Type: tea.KeyEnter})
	assert.Nil(t, cmd, "Enter does not start a second exchange")
	assert.True(t, next.(providerMgrModel).signIn.exchanging)
}

func TestProviderMgrSignInViewWhenBrowserDidNotOpen(t *testing.T) {
	stubSignIn(t)
	startOpenAILogin = func() (*authpkg.BrowserLoginStart, error) {
		return &authpkg.BrowserLoginStart{AuthorizeURL: "https://auth.openai.test/authorize", BrowserOpened: false}, nil
	}
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "openai")
	m, cmd := sendProviderKeys(t, m, "enter", "down", "enter")
	m, _ = runProviderCmd(t, m, cmd)
	defer m.cancelSignIn()

	view := m.View()
	assert.Contains(t, view, "Open this page to sign in:")
	assert.Contains(t, view, "https://auth.openai.test/authorize")
	assert.NotContains(t, view, "Your browser opened")
	assert.Contains(t, view, "Waiting for you to finish signing in")
}
