package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authpkg "github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
)

type providerTestStore struct {
	data      map[string]string
	setErr    error
	listErr   error
	deleteErr error
}

func newProviderTestStore() *providerTestStore {
	return &providerTestStore{data: map[string]string{}}
}

func (s *providerTestStore) Set(key, value string) error {
	if s.setErr != nil {
		return s.setErr
	}
	s.data[key] = value
	return nil
}

func (s *providerTestStore) Get(key string) (string, error) {
	v, ok := s.data[key]
	if !ok {
		return "", &authpkg.ErrNotFound{Key: key}
	}
	return v, nil
}

func (s *providerTestStore) Delete(key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.data, key)
	return nil
}

func (s *providerTestStore) List() ([]string, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	return keys, nil
}

func providerKey(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func sendProviderKeys(t *testing.T, m providerMgrModel, keys ...string) (providerMgrModel, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var next tea.Model
		next, cmd = m.Update(providerKey(k))
		m = next.(providerMgrModel)
	}
	return m, cmd
}

func typeProviderText(t *testing.T, m providerMgrModel, text string) providerMgrModel {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
	return next.(providerMgrModel)
}

func providerIndex(t *testing.T, id string) int {
	t.Helper()
	for i, p := range tuiProviders {
		if p.id == id {
			return i
		}
	}
	t.Fatalf("provider %q not found", id)
	return -1
}

func newTestProviderMgr(t *testing.T) (providerMgrModel, *providerTestStore, string) {
	t.Helper()
	cfg := config.Default()
	cfgPath := filepath.Join(t.TempDir(), "aviary.yaml")
	st := newProviderTestStore()
	return newProviderMgrModel(&cfg, cfgPath, st), st, cfgPath
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestProviderMgrInitAndNonKeyMsg(t *testing.T) {
	m, _, _ := newTestProviderMgr(t)
	assert.Nil(t, m.Init())
	next, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Nil(t, cmd)
	assert.Equal(t, m.mode, next.(providerMgrModel).mode)
}

func TestProviderMgrListNavigationAndQuit(t *testing.T) {
	m, _, _ := newTestProviderMgr(t)

	m, _ = sendProviderKeys(t, m, "up")
	assert.Equal(t, 0, m.cursor, "cursor clamps at top")

	m, _ = sendProviderKeys(t, m, "down", "j")
	assert.Equal(t, 2, m.cursor)
	m, _ = sendProviderKeys(t, m, "k")
	assert.Equal(t, 1, m.cursor)

	for range tuiProviders {
		m, _ = sendProviderKeys(t, m, "down")
	}
	assert.Equal(t, len(tuiProviders), m.cursor, "cursor clamps at the add-secret row")
	assert.True(t, m.addSecretSelected())

	for _, k := range []string{"q", "esc", "ctrl+c"} {
		_, cmd := sendProviderKeys(t, m, k)
		assert.True(t, isQuit(cmd), "key %q should quit", k)
	}
}

func TestProviderMgrAPIKeyFlow(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)

	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "method", m.mode)
	assert.Equal(t, 0, m.method)
	assert.Contains(t, m.View(), "Connect Anthropic")
	assert.Contains(t, m.View(), "OAuth")

	m, cmd := sendProviderKeys(t, m, "enter")
	assert.Equal(t, "apikey", m.mode)
	assert.NotNil(t, cmd)
	assert.True(t, m.keyInput.Focused())
	assert.Contains(t, m.View(), "Anthropic API key")

	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "apikey", m.mode)
	assert.Equal(t, "API key cannot be empty", m.err)
	assert.Contains(t, m.View(), "API key cannot be empty")

	m = typeProviderText(t, m, "  sk-test  ")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "", m.err)
	assert.Equal(t, "Anthropic API key saved.", m.message)
	assert.Equal(t, "sk-test", st.data["anthropic:default"])

	view := m.View()
	assert.Contains(t, view, "Anthropic API key saved.")
	assert.Regexp(t, `Anthropic\s+api key`, view)
	assert.Regexp(t, `OpenAI\s+not connected`, view)
}

func TestProviderMgrAPIKeyStoreErrorAndEsc(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	st.setErr = errors.New("keychain locked")

	m, _ = sendProviderKeys(t, m, "enter", "enter")
	m = typeProviderText(t, m, "sk-test")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "apikey", m.mode)
	assert.Equal(t, "keychain locked", m.err)
	assert.Empty(t, st.data)

	m, _ = sendProviderKeys(t, m, "esc")
	assert.Equal(t, "method", m.mode)
	assert.False(t, m.keyInput.Focused())

	m, _ = sendProviderKeys(t, m, "enter")
	_, cmd := sendProviderKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))
}

// stubSignIn replaces every sign-in step with fakes that never reach the
// network or a browser.
func stubSignIn(t *testing.T) {
	t.Helper()
	prevPKCE, prevOpen, prevExchange := generatePKCE, openBrowser, anthropicExchange
	prevStartOpenAI, prevCompleteOpenAI := startOpenAILogin, completeOpenAILogin
	prevStartGemini, prevCompleteGemini := startGeminiLogin, completeGeminiLogin
	prevDevice, prevPoll := copilotDeviceCode, copilotPollDevice
	t.Cleanup(func() {
		generatePKCE, openBrowser, anthropicExchange = prevPKCE, prevOpen, prevExchange
		startOpenAILogin, completeOpenAILogin = prevStartOpenAI, prevCompleteOpenAI
		startGeminiLogin, completeGeminiLogin = prevStartGemini, prevCompleteGemini
		copilotDeviceCode, copilotPollDevice = prevDevice, prevPoll
	})
	generatePKCE = func() (authpkg.PKCEParams, error) {
		return authpkg.PKCEParams{Verifier: "verifier", Challenge: "challenge"}, nil
	}
	openBrowser = func(string) error { return nil }
	anthropicExchange = func(_ context.Context, code, verifier string) (*authpkg.OAuthToken, error) {
		return &authpkg.OAuthToken{AccessToken: "ant-" + code + "-" + verifier, RefreshToken: "ant-refresh", ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}, nil
	}
	browserStart := func(u string) func() (*authpkg.BrowserLoginStart, error) {
		return func() (*authpkg.BrowserLoginStart, error) {
			return &authpkg.BrowserLoginStart{AuthorizeURL: u, BrowserOpened: true}, nil
		}
	}
	complete := func(access string) func(context.Context) (*authpkg.OAuthToken, error) {
		return func(context.Context) (*authpkg.OAuthToken, error) {
			return &authpkg.OAuthToken{AccessToken: access, RefreshToken: access + "-refresh", ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}, nil
		}
	}
	startOpenAILogin, completeOpenAILogin = browserStart("https://auth.openai.test/authorize"), complete("openai-access")
	startGeminiLogin, completeGeminiLogin = browserStart("https://accounts.google.test/auth"), complete("gemini-access")
	copilotDeviceCode = func(context.Context) (*authpkg.CopilotDeviceState, error) {
		return &authpkg.CopilotDeviceState{DeviceCode: "device", UserCode: "ABCD-1234", VerificationURI: "https://github.test/login/device"}, nil
	}
	copilotPollDevice = func(_ context.Context, s *authpkg.CopilotDeviceState) (*authpkg.OAuthToken, error) {
		return &authpkg.OAuthToken{AccessToken: "gho-" + s.DeviceCode, ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}, nil
	}
}

// runProviderCmd runs cmd and feeds its message back to the model.
func runProviderCmd(t *testing.T, m providerMgrModel, cmd tea.Cmd) (providerMgrModel, tea.Cmd) {
	t.Helper()
	require.NotNil(t, cmd)
	next, out := m.Update(cmd())
	return next.(providerMgrModel), out
}

func TestProviderMgrBrowserSignIn(t *testing.T) {
	stubSignIn(t)
	for _, tc := range []struct {
		id, name, url, access string
		note                  bool
	}{
		{id: "openai", name: "OpenAI", url: "https://auth.openai.test/authorize", access: "openai-access"},
		{id: "gemini", name: "Gemini", url: "https://accounts.google.test/auth", access: "gemini-access", note: true},
	} {
		t.Run(tc.id, func(t *testing.T) {
			m, st, _ := newTestProviderMgr(t)
			m.cursor = providerIndex(t, tc.id)

			m, _ = sendProviderKeys(t, m, " ")
			assert.Equal(t, "method", m.mode)
			assert.Contains(t, m.View(), "OAuth sign-in")
			m, _ = sendProviderKeys(t, m, "down", "j")
			assert.Equal(t, 1, m.method, "method clamps at OAuth")
			m, _ = sendProviderKeys(t, m, "up", "k")
			assert.Equal(t, 0, m.method, "method clamps at API key")

			m, cmd := sendProviderKeys(t, m, "down", "enter")
			assert.Equal(t, "signin", m.mode)
			view := m.View()
			assert.Contains(t, view, "Sign in to "+tc.name)
			assert.Contains(t, view, "Starting sign-in")
			assert.NotContains(t, view, "Paste")
			if tc.note {
				assert.Contains(t, view, llm.CodeAssistAccountNote)
			} else {
				assert.NotContains(t, view, "Code Assist")
			}

			m, cmd = runProviderCmd(t, m, cmd)
			assert.Equal(t, "signin", m.mode)
			view = m.View()
			assert.Contains(t, view, tc.url)
			assert.Contains(t, view, "Waiting for you to finish signing in")

			m, _ = runProviderCmd(t, m, cmd)
			assert.Equal(t, "", m.mode)
			assert.Equal(t, tc.name+" signed in.", m.message)
			tok := storedToken(t, st, tc.id+":oauth")
			assert.Equal(t, tc.access, tok.AccessToken)
			assert.Equal(t, tc.access+"-refresh", tok.RefreshToken, "stores a refreshable token")
			assert.Regexp(t, tc.name+`\s+oauth: Authorized`, m.View())
		})
	}
}

func TestProviderMgrAnthropicSignIn(t *testing.T) {
	stubSignIn(t)
	var opened string
	openBrowser = func(u string) error { opened = u; return nil }
	m, st, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "anthropic")

	m, _ = sendProviderKeys(t, m, "enter", "down", "enter")
	assert.Equal(t, "signin", m.mode)
	assert.True(t, m.codeInput.Focused())
	assert.Contains(t, opened, "code_challenge=challenge")
	view := m.View()
	assert.Contains(t, view, opened)
	assert.Contains(t, view, "Paste the authorization code")

	m, cmd := sendProviderKeys(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, "Authorization code cannot be empty", m.err)

	m = typeProviderText(t, m, "the-code")
	m, cmd = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "", m.err)
	assert.Contains(t, m.View(), "Exchanging code for tokens")
	m, _ = runProviderCmd(t, m, cmd)
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "Anthropic signed in.", m.message)
	tok := storedToken(t, st, "anthropic:oauth")
	assert.Equal(t, "ant-the-code-verifier", tok.AccessToken)
	assert.Equal(t, "ant-refresh", tok.RefreshToken)
}

func TestProviderMgrCopilotConnections(t *testing.T) {
	stubSignIn(t)
	m, st, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "github-copilot")
	assert.Regexp(t, `GitHub Copilot\s+not connected`, m.View())

	// Personal Access Token.
	m, _ = sendProviderKeys(t, m, "enter")
	view := m.View()
	assert.Contains(t, view, "Personal Access Token")
	assert.Contains(t, view, "GitHub sign-in (device flow)")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "apikey", m.mode)
	assert.Contains(t, m.View(), "GitHub Copilot Personal Access Token")
	m = typeProviderText(t, m, "ghp_token")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "GitHub Copilot Personal Access Token saved.", m.message)
	assert.Equal(t, "ghp_token", st.data["github-copilot:default"])
	assert.Regexp(t, `GitHub Copilot\s+personal access token`, m.View())

	// Device flow.
	m, cmd := sendProviderKeys(t, m, "enter", "down", "enter")
	assert.Equal(t, "signin", m.mode)
	m, cmd = runProviderCmd(t, m, cmd)
	view = m.View()
	assert.Contains(t, view, "https://github.test/login/device")
	assert.Contains(t, view, "ABCD-1234")
	m, _ = runProviderCmd(t, m, cmd)
	assert.Equal(t, "GitHub Copilot signed in.", m.message)
	assert.Equal(t, "gho-device", storedToken(t, st, "github-copilot:oauth").AccessToken)
	assert.Regexp(t, `GitHub Copilot\s+oauth: Authorized \+ personal access token`, m.View())
	assert.Empty(t, m.secrets, "Copilot credentials are not extra secrets")
}

func TestProviderMgrSignInErrors(t *testing.T) {
	stubSignIn(t)

	t.Run("start fails", func(t *testing.T) {
		startOpenAILogin = func() (*authpkg.BrowserLoginStart, error) { return nil, errors.New("port in use") }
		m, _, _ := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "openai")
		m, cmd := sendProviderKeys(t, m, "enter", "down", "enter")
		m, _ = runProviderCmd(t, m, cmd)
		assert.Equal(t, "method", m.mode)
		assert.Equal(t, "Sign-in failed: port in use", m.err)
	})

	t.Run("device code fails", func(t *testing.T) {
		copilotDeviceCode = func(context.Context) (*authpkg.CopilotDeviceState, error) { return nil, errors.New("offline") }
		m, _, _ := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "github-copilot")
		m, cmd := sendProviderKeys(t, m, "enter", "down", "enter")
		m, _ = runProviderCmd(t, m, cmd)
		assert.Equal(t, "Sign-in failed: offline", m.err)
	})

	t.Run("pkce fails", func(t *testing.T) {
		generatePKCE = func() (authpkg.PKCEParams, error) { return authpkg.PKCEParams{}, errors.New("no entropy") }
		m, _, _ := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "anthropic")
		m, _ = sendProviderKeys(t, m, "enter", "down", "enter")
		assert.Equal(t, "method", m.mode)
		assert.Equal(t, "Sign-in failed: no entropy", m.err)
	})

	t.Run("completion and store fail", func(t *testing.T) {
		stubSignIn(t)
		m, st, _ := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "gemini")
		m, cmd := sendProviderKeys(t, m, "enter", "down", "enter")
		m, _ = runProviderCmd(t, m, cmd)
		next, _ := m.Update(signInDoneMsg{gen: m.signIn.gen, err: errors.New("denied")})
		assert.Equal(t, "Sign-in failed: denied", next.(providerMgrModel).err)
		next, _ = m.Update(signInDoneMsg{gen: m.signIn.gen})
		assert.Equal(t, "Sign-in failed: no token returned", next.(providerMgrModel).err)
		st.setErr = errors.New("write failed")
		next, _ = m.Update(signInDoneMsg{gen: m.signIn.gen, token: &authpkg.OAuthToken{AccessToken: "x"}})
		assert.Equal(t, "Sign-in failed: write failed", next.(providerMgrModel).err)
		assert.Empty(t, st.data)
	})

	t.Run("esc cancels and ignores late results", func(t *testing.T) {
		stubSignIn(t)
		var waitCtx context.Context
		completeGeminiLogin = func(ctx context.Context) (*authpkg.OAuthToken, error) {
			waitCtx = ctx
			<-ctx.Done()
			return nil, ctx.Err()
		}
		m, st, _ := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "gemini")
		m, cmd := sendProviderKeys(t, m, "enter", "down", "enter")
		m, wait := runProviderCmd(t, m, cmd)
		done := make(chan tea.Msg, 1)
		go func() { done <- wait() }()
		gen := m.signIn.gen
		m, _ = sendProviderKeys(t, m, "esc")
		assert.Equal(t, "method", m.mode)
		late := <-done
		require.Error(t, waitCtx.Err(), "esc cancels the wait")

		next, _ := m.Update(late)
		assert.Equal(t, "", next.(providerMgrModel).err, "a cancelled sign-in reports nothing")
		next, _ = m.Update(signInDoneMsg{gen: gen, token: &authpkg.OAuthToken{AccessToken: "late"}})
		assert.Empty(t, st.data, "a late token is not stored")
		_ = next
	})

	t.Run("ctrl+c quits", func(t *testing.T) {
		stubSignIn(t)
		m, _, _ := newTestProviderMgr(t)
		m.cursor = providerIndex(t, "anthropic")
		m, _ = sendProviderKeys(t, m, "enter", "down", "enter")
		_, cmd := sendProviderKeys(t, m, "ctrl+c")
		assert.True(t, isQuit(cmd))
	})
}

func TestProviderMgrMethodWithoutOAuth(t *testing.T) {
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "meta")

	m, _ = sendProviderKeys(t, m, "enter", "down")
	assert.Equal(t, 0, m.method, "providers without OAuth only offer API key")
	view := m.View()
	assert.Contains(t, view, "Connect Meta (Muse)")
	assert.NotContains(t, view, "OAuth")

	_, cmd := sendProviderKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))
}

func TestProviderMgrEndpointFlow(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	m.cfg.Models.Providers = map[string]config.ProviderConfig{
		"vllm": {BaseURI: " http://old:8000/v1 "},
	}
	m.cursor = providerIndex(t, "vllm")
	m.keyInput.SetValue("stale")

	m, cmd := sendProviderKeys(t, m, "enter")
	assert.Equal(t, "endpoint", m.mode)
	assert.NotNil(t, cmd)
	assert.Equal(t, "http://old:8000/v1", m.baseInput.Value())
	assert.Equal(t, "", m.keyInput.Value())
	assert.True(t, m.baseInput.Focused())
	view := m.View()
	assert.Contains(t, view, "Configure vLLM")
	assert.Contains(t, view, "Tab switch field")

	m.baseInput.SetValue("")
	m = typeProviderText(t, m, "http://gpu:8000/v1")
	assert.Equal(t, "http://gpu:8000/v1", m.baseInput.Value())

	m, _ = sendProviderKeys(t, m, "tab")
	assert.False(t, m.baseInput.Focused())
	assert.True(t, m.keyInput.Focused())
	m = typeProviderText(t, m, "vllm-key")
	assert.Equal(t, "vllm-key", m.keyInput.Value())
	assert.Equal(t, "http://gpu:8000/v1", m.baseInput.Value())

	m, _ = sendProviderKeys(t, m, "tab")
	assert.True(t, m.baseInput.Focused())
	assert.False(t, m.keyInput.Focused())

	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "", m.mode)
	assert.Equal(t, "", m.err)
	assert.Equal(t, "vLLM endpoint saved.", m.message)
	assert.Equal(t, "vllm-key", st.data["vllm:default"])

	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, "http://gpu:8000/v1", loaded.Models.Providers["vllm"].BaseURI)
	assert.Equal(t, "auth:vllm:default", loaded.Models.Providers["vllm"].Auth)

	assert.Regexp(t, `vLLM\s+endpoint · http://gpu:8000/v1 · bearer token\n`, m.View())
}

func TestProviderMgrEndpointWithoutKeyEscAndQuit(t *testing.T) {
	m, st, cfgPath := newTestProviderMgr(t)
	m.cfg.Models.Providers = nil
	m.cursor = providerIndex(t, "ollama")

	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "", m.baseInput.Value())

	_, cmd := sendProviderKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))

	m, _ = sendProviderKeys(t, m, "esc")
	assert.Equal(t, "", m.mode)
	assert.False(t, m.baseInput.Focused())
	assert.False(t, m.keyInput.Focused())

	m, _ = sendProviderKeys(t, m, "enter")
	m = typeProviderText(t, m, "http://localhost:11434")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "Ollama endpoint saved.", m.message)
	assert.Empty(t, st.data, "blank API key is not stored")

	loaded, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:11434", loaded.Models.Providers["ollama"].BaseURI)
	assert.Empty(t, loaded.Models.Providers["ollama"].Auth, "no token, no auth reference")
	assert.Regexp(t, `Ollama\s+endpoint · http://localhost:11434 · no bearer token\n`, m.View())
}

func TestProviderMgrEndpointErrors(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "vllm")

	m, _ = sendProviderKeys(t, m, "enter", "tab")
	m = typeProviderText(t, m, "key")
	st.setErr = errors.New("store failed")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "endpoint", m.mode)
	assert.Equal(t, "store failed", m.err)

	st.setErr = nil
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	m.cfgPath = filepath.Join(blocker, "aviary.yaml")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "endpoint", m.mode)
	assert.Contains(t, m.err, "creating config dir")
}

func TestProviderMgrCurrentBaseURI(t *testing.T) {
	m, _, _ := newTestProviderMgr(t)
	m.cfg.Models.Providers = map[string]config.ProviderConfig{"vllm": {BaseURI: "http://x"}}
	assert.Equal(t, "http://x", m.currentBaseURI("vllm"))
	assert.Equal(t, "", m.currentBaseURI("ollama"))

	m.cfg.Models.Providers = nil
	assert.Equal(t, "", m.currentBaseURI("vllm"))

	m.cfg = nil
	assert.Equal(t, "", m.currentBaseURI("vllm"))
	assert.Contains(t, m.View(), "not connected")
}

func TestFmtPadRight(t *testing.T) {
	assert.Equal(t, "ab   ", fmtPadRight("ab", 5))
	assert.Equal(t, "abcde", fmtPadRight("abcde", 5))
	assert.Equal(t, "abcdef", fmtPadRight("abcdef", 3))
}

func TestProviderMgrListsExtraSecretsWithoutValues(t *testing.T) {
	st := newProviderTestStore()
	st.data["anthropic:default"] = "sk-ant-secret"
	st.data["github-copilot:oauth"] = "gho-secret"
	st.data["twilio_auth_token"] = "tw-value"
	st.data["brave_api_key"] = "BSA-value"
	cfg := config.Default()
	m := newProviderMgrModel(&cfg, filepath.Join(t.TempDir(), "aviary.yaml"), st)

	assert.Equal(t, []string{"brave_api_key", "twilio_auth_token"}, m.secrets)
	view := m.View()
	assert.Contains(t, view, "Extra Secrets")
	assert.Contains(t, view, "brave_api_key")
	assert.Contains(t, view, "twilio_auth_token")
	assert.Contains(t, view, "+ Add secret")
	assert.NotContains(t, view, "github-copilot:oauth")
	for _, v := range st.data {
		assert.NotContains(t, view, v)
	}
}

func TestProviderMgrAddSecretFlow(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	m.cursor = m.rowCount() - 1

	m, cmd := sendProviderKeys(t, m, "enter")
	require.NotNil(t, cmd)
	require.Equal(t, "secretadd", m.mode)
	assert.Contains(t, m.View(), "Add Secret")

	// Both fields are required.
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "Secret name cannot be empty", m.err)
	m, _ = sendProviderKeys(t, m, "a", "u", "t", "h", ":", "b", "r", "a", "v", "e", "enter")
	assert.Equal(t, "Secret value cannot be empty", m.err)

	m, _ = sendProviderKeys(t, m, "tab", "B", "S", "A", "1")
	assert.Equal(t, "BSA1", m.secretValueInput.Value())
	assert.NotContains(t, m.View(), "BSA1", "value is masked while typing")
	m, _ = sendProviderKeys(t, m, "enter")

	assert.Equal(t, "", m.mode)
	assert.Empty(t, m.err)
	assert.Equal(t, "Secret stored: brave", m.message)
	assert.Equal(t, "BSA1", st.data["brave"], "auth: prefix is stripped like the web UI")
	assert.Equal(t, []string{"brave"}, m.secrets)
	assert.Equal(t, len(tuiProviders), m.cursor, "cursor moves to the new secret")
}

func TestProviderMgrAddSecretRejectsProviderKeysAndStoreErrors(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	m.cursor = m.rowCount() - 1
	m, _ = sendProviderKeys(t, m, "enter")
	m.secretNameInput.SetValue("openai:default")
	m.secretValueInput.SetValue("sk-1")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Contains(t, m.err, "provider credential")
	assert.Equal(t, "secretadd", m.mode)
	assert.Empty(t, st.data)

	st.setErr = errors.New("store failed")
	m.secretNameInput.SetValue("brave")
	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "store failed", m.err)
	assert.Equal(t, "secretadd", m.mode)

	m, cmd := sendProviderKeys(t, m, "esc")
	assert.Nil(t, cmd)
	assert.Equal(t, "", m.mode)

	m, _ = sendProviderKeys(t, m, "enter")
	_, cmd = sendProviderKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))
}

func TestProviderMgrRemoveSecretFlow(t *testing.T) {
	st := newProviderTestStore()
	st.data["alpha"] = "a"
	st.data["beta"] = "b"
	cfg := config.Default()
	m := newProviderMgrModel(&cfg, filepath.Join(t.TempDir(), "aviary.yaml"), st)
	m.cursor = len(tuiProviders)

	// Escape and n cancel the confirmation.
	for _, k := range []string{"esc", "n"} {
		m, _ = sendProviderKeys(t, m, "enter")
		require.Equal(t, "secretdelete", m.mode)
		assert.Contains(t, m.View(), "Remove secret alpha?")
		m, _ = sendProviderKeys(t, m, k)
		assert.Equal(t, "", m.mode)
	}
	assert.Contains(t, st.data, "alpha")

	m, _ = sendProviderKeys(t, m, "enter", "enter")
	assert.NotContains(t, st.data, "alpha")
	assert.Equal(t, "Secret removed: alpha", m.message)
	assert.Equal(t, []string{"beta"}, m.secrets)

	// d opens the confirmation on a secret row, and y confirms.
	m, _ = sendProviderKeys(t, m, "d", "y")
	assert.Empty(t, st.data)
	assert.Empty(t, m.secrets)
	assert.True(t, m.addSecretSelected(), "cursor clamps after the last secret is removed")

	// d does nothing off a secret row.
	m.cursor = 0
	m, _ = sendProviderKeys(t, m, "d")
	assert.Equal(t, "", m.mode)
}

func TestProviderMgrRemoveSecretErrors(t *testing.T) {
	st := newProviderTestStore()
	st.data["alpha"] = "a"
	cfg := config.Default()
	m := newProviderMgrModel(&cfg, filepath.Join(t.TempDir(), "aviary.yaml"), st)
	m.cursor = len(tuiProviders)

	st.deleteErr = errors.New("delete failed")
	m, _ = sendProviderKeys(t, m, "enter", "enter")
	assert.Equal(t, "delete failed", m.err)
	assert.Contains(t, st.data, "alpha")

	m, _ = sendProviderKeys(t, m, "enter")
	_, cmd := sendProviderKeys(t, m, "ctrl+c")
	assert.True(t, isQuit(cmd))

	st.listErr = errors.New("list failed")
	m = newProviderMgrModel(&cfg, filepath.Join(t.TempDir(), "aviary.yaml"), st)
	assert.Equal(t, "list failed", m.err)
	assert.Empty(t, m.secrets)
}

func TestIsProviderCredential(t *testing.T) {
	for key, want := range map[string]bool{
		"anthropic:default":      true,
		"openai:oauth":           true,
		"github-copilot:default": true,
		"Anthropic:OAuth":        true,
		" OPENAI:Default ":       true,
		"anthropic:other":        false,
		"brave_api_key":          false,
		"custom:default":         false,
	} {
		assert.Equal(t, want, isProviderCredential(key), key)
	}
}

func TestNewProviderMgrModelNilConfigUsesDefault(t *testing.T) {
	m := newProviderMgrModel(nil, "aviary.yaml", newProviderTestStore())
	require.NotNil(t, m.cfg)
	assert.Equal(t, config.Default(), *m.cfg)
	assert.Equal(t, "aviary.yaml", m.cfgPath)
}

func TestProviderMgrMethodEscReturnsToList(t *testing.T) {
	m, _, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "meta")

	m, _ = sendProviderKeys(t, m, "enter")
	assert.Equal(t, "method", m.mode)

	m, cmd := sendProviderKeys(t, m, "esc")
	assert.Equal(t, "", m.mode)
	assert.False(t, isQuit(cmd))
	assert.NotContains(t, m.View(), "Connect Meta (Muse)")
}

func TestProviderMgrEndpointShiftTabCyclesBackward(t *testing.T) {
	m, st, _ := newTestProviderMgr(t)
	m.cursor = providerIndex(t, "vllm")

	m, _ = sendProviderKeys(t, m, "enter")
	require.True(t, m.baseInput.Focused())

	m, _ = sendProviderKeys(t, m, "shift+tab")
	assert.False(t, m.baseInput.Focused())
	assert.True(t, m.keyInput.Focused(), "shift+tab wraps from the first field to the last")

	m, _ = sendProviderKeys(t, m, "shift+tab")
	assert.True(t, m.baseInput.Focused())
	assert.False(t, m.keyInput.Focused())

	// With a stored token the form gains a third field, so shift+tab from
	// the first field wraps to it instead of the key field.
	st.data["vllm:default"] = "tok"
	m, _ = sendProviderKeys(t, m, "shift+tab")
	assert.Equal(t, 2, m.endpointFocus)
	assert.False(t, m.baseInput.Focused())
	assert.False(t, m.keyInput.Focused())
}

func TestRunProviderMgr(t *testing.T) {
	orig := runFormProgram
	t.Cleanup(func() { runFormProgram = orig })

	t.Run("loads config", func(t *testing.T) {
		path := useConfigureCfgFile(t, "models:\n  providers:\n    vllm:\n      base_uri: http://gpu:8000/v1\n")
		st := newProviderTestStore()
		var got tea.Model
		runFormProgram = func(m tea.Model) error { got = m; return nil }

		require.NoError(t, runProviderMgr(st))
		pm, ok := got.(providerMgrModel)
		require.True(t, ok)
		assert.Equal(t, path, pm.cfgPath)
		assert.Same(t, st, pm.store)
		assert.Equal(t, "http://gpu:8000/v1", pm.currentBaseURI("vllm"))
	})

	t.Run("falls back to default on load error", func(t *testing.T) {
		path := useConfigureCfgFile(t, "models: [not, a, map\n")
		boom := errors.New("tty unavailable")
		var got tea.Model
		runFormProgram = func(m tea.Model) error { got = m; return boom }

		assert.ErrorIs(t, runProviderMgr(newProviderTestStore()), boom)
		pm, ok := got.(providerMgrModel)
		require.True(t, ok)
		assert.Equal(t, path, pm.cfgPath)
		assert.Equal(t, config.Default(), *pm.cfg)
	})
}
