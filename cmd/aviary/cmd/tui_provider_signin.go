package cmd

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	authpkg "github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/llm"
)

// Sign-in steps the configure TUI runs, swapped out in tests so they never
// reach the network or a browser. They are the same flows `aviary auth login`
// and the web UI use.
var (
	startOpenAILogin    = authpkg.StartOpenAILogin
	completeOpenAILogin = authpkg.CompleteOpenAILogin
	startGeminiLogin    = authpkg.StartGeminiLogin
	completeGeminiLogin = authpkg.CompleteGeminiLogin
	copilotDeviceCode   = authpkg.CopilotDeviceCode
	copilotPollDevice   = authpkg.CopilotPollDevice
)

// signInTimeout bounds how long the TUI waits for a sign-in to finish.
const signInTimeout = 10 * time.Minute

// signInState is the provider sign-in in progress in the "signin" mode.
type signInState struct {
	// gen identifies the sign-in; messages from an earlier, cancelled one are
	// ignored.
	gen int
	// url is the page the user opens to sign in: the consent screen, or the
	// device-flow verification page.
	url string
	// userCode is the device-flow code the user enters on url.
	userCode string
	// browserOpened reports whether url was opened automatically.
	browserOpened bool
	// verifier is the Anthropic PKCE verifier awaiting the pasted code.
	verifier string
	// exchanging is set while a pasted Anthropic code is being exchanged.
	exchanging bool
	cancel     context.CancelFunc
}

// signInStartedMsg reports that a sign-in's URL (and device code) is ready.
type signInStartedMsg struct {
	gen           int
	url           string
	userCode      string
	browserOpened bool
	device        *authpkg.CopilotDeviceState
	err           error
}

// signInDoneMsg reports a finished sign-in's token or error.
type signInDoneMsg struct {
	gen   int
	token *authpkg.OAuthToken
	err   error
}

// startSignIn begins the selected provider's OAuth sign-in.
func (m providerMgrModel) startSignIn() (tea.Model, tea.Cmd) {
	p := tuiProviders[m.cursor]
	m.cancelSignIn()
	ctx, cancel := context.WithTimeout(context.Background(), signInTimeout)
	m.signIn = signInState{gen: m.signIn.gen + 1, cancel: cancel}
	m.mode = "signin"
	m.err = ""
	m.message = ""
	gen := m.signIn.gen
	switch p.id {
	case "anthropic":
		pkce, err := generatePKCE()
		if err != nil {
			m.err = "Sign-in failed: " + err.Error()
			m.mode = "method"
			return m, nil
		}
		m.signIn.verifier = pkce.Verifier
		m.signIn.url = authpkg.AnthropicBuildAuthorizeURL(pkce, "max")
		m.signIn.browserOpened = openBrowser(m.signIn.url) == nil
		m.codeInput.SetValue("")
		m.codeInput.Focus()
		return m, textinput.Blink
	case "openai":
		return m, browserSignInCmd(ctx, gen, startOpenAILogin)
	case "gemini":
		return m, browserSignInCmd(ctx, gen, startGeminiLogin)
	case "github-copilot":
		return m, func() tea.Msg {
			state, err := copilotDeviceCode(ctx)
			if err != nil {
				return signInStartedMsg{gen: gen, err: err}
			}
			return signInStartedMsg{gen: gen, url: state.VerificationURI, userCode: state.UserCode, device: state}
		}
	}
	m.mode = "method"
	return m, nil
}

// browserSignInCmd starts a PKCE browser sign-in, which opens the browser
// and serves the local callback.
func browserSignInCmd(ctx context.Context, gen int, start func() (*authpkg.BrowserLoginStart, error)) tea.Cmd {
	return func() tea.Msg {
		if err := ctx.Err(); err != nil {
			return signInStartedMsg{gen: gen, err: err}
		}
		s, err := start()
		if err != nil {
			return signInStartedMsg{gen: gen, err: err}
		}
		return signInStartedMsg{gen: gen, url: s.AuthorizeURL, browserOpened: s.BrowserOpened}
	}
}

// cancelSignIn stops waiting for any sign-in in progress.
func (m *providerMgrModel) cancelSignIn() {
	if m.signIn.cancel != nil {
		m.signIn.cancel()
		m.signIn.cancel = nil
	}
}

// handleSignInStarted shows the sign-in URL and waits for it to complete.
func (m providerMgrModel) handleSignInStarted(msg signInStartedMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.signIn.gen || m.mode != "signin" {
		return m, nil
	}
	if msg.err != nil {
		return m.failSignIn(msg.err)
	}
	m.signIn.url = msg.url
	m.signIn.userCode = msg.userCode
	m.signIn.browserOpened = msg.browserOpened
	ctx := m.waitContext()
	gen := msg.gen
	switch tuiProviders[m.cursor].id {
	case "openai":
		return m, waitSignInCmd(gen, func() (*authpkg.OAuthToken, error) { return completeOpenAILogin(ctx) })
	case "gemini":
		return m, waitSignInCmd(gen, func() (*authpkg.OAuthToken, error) { return completeGeminiLogin(ctx) })
	case "github-copilot":
		device := msg.device
		return m, waitSignInCmd(gen, func() (*authpkg.OAuthToken, error) { return copilotPollDevice(ctx, device) })
	}
	return m, nil
}

// waitContext returns a context cancelled with the current sign-in.
func (m *providerMgrModel) waitContext() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), signInTimeout)
	prev := m.signIn.cancel
	m.signIn.cancel = func() {
		if prev != nil {
			prev()
		}
		cancel()
	}
	return ctx
}

func waitSignInCmd(gen int, wait func() (*authpkg.OAuthToken, error)) tea.Cmd {
	return func() tea.Msg {
		token, err := wait()
		return signInDoneMsg{gen: gen, token: token, err: err}
	}
}

// handleSignInDone stores a finished sign-in's token the way `aviary auth
// login` does.
func (m providerMgrModel) handleSignInDone(msg signInDoneMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.signIn.gen || m.mode != "signin" {
		return m, nil
	}
	if msg.err == nil && msg.token == nil {
		msg.err = errEmptySignIn
	}
	if msg.err != nil {
		return m.failSignIn(msg.err)
	}
	p := tuiProviders[m.cursor]
	tokenJSON, err := marshalOAuthToken(msg.token)
	if err == nil {
		err = m.store.Set(p.oauthKey, tokenJSON)
	}
	if err != nil {
		return m.failSignIn(err)
	}
	m.cancelSignIn()
	m.codeInput.Blur()
	m.signIn = signInState{gen: m.signIn.gen}
	m.err = ""
	m.message = p.name + " signed in."
	m.mode = ""
	return m, nil
}

// failSignIn ends the sign-in with err and returns to the method picker.
func (m providerMgrModel) failSignIn(err error) (tea.Model, tea.Cmd) {
	m.cancelSignIn()
	m.codeInput.Blur()
	m.signIn = signInState{gen: m.signIn.gen}
	m.err = "Sign-in failed: " + err.Error()
	m.mode = "method"
	return m, nil
}

type signInError string

func (e signInError) Error() string { return string(e) }

const errEmptySignIn = signInError("no token returned")

// updateSignIn handles keys while a sign-in is in progress. Only Anthropic
// takes input: the code its consent page shows.
func (m providerMgrModel) updateSignIn(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.cancelSignIn()
		return m, tea.Quit
	case "esc":
		m.cancelSignIn()
		m.codeInput.Blur()
		m.signIn = signInState{gen: m.signIn.gen}
		m.mode = "method"
		return m, nil
	}
	if m.signIn.verifier == "" || m.signIn.exchanging {
		return m, nil
	}
	if msg.String() == "enter" {
		code := strings.TrimSpace(m.codeInput.Value())
		if code == "" {
			m.err = "Authorization code cannot be empty"
			return m, nil
		}
		m.err = ""
		m.signIn.exchanging = true
		ctx := m.waitContext()
		verifier := m.signIn.verifier
		return m, waitSignInCmd(m.signIn.gen, func() (*authpkg.OAuthToken, error) {
			return anthropicExchange(ctx, code, verifier)
		})
	}
	var cmd tea.Cmd
	m.codeInput, cmd = m.codeInput.Update(msg)
	return m, cmd
}

// writeSignIn shows the sign-in URL, device code, or code prompt, as the web
// UI's sign-in panels do.
func (m providerMgrModel) writeSignIn(b *strings.Builder) {
	p := tuiProviders[m.cursor]
	b.WriteString(tuiLabelStyle.Render("Sign in to "+p.name) + "\n\n")
	if p.id == "gemini" {
		b.WriteString(tuiLabelStyle.Render("Note: ") + llm.CodeAssistAccountNote + "\n\n")
	}
	if m.signIn.url == "" {
		b.WriteString(tuiDimStyle.Render("Starting sign-in…"))
		b.WriteString("\n\n" + tuiHelpStyle.Render("Esc cancel"))
		return
	}
	switch {
	case m.signIn.userCode != "":
		b.WriteString("Open this page and enter the code:\n\n  " + m.signIn.url + "\n\n")
		b.WriteString("  Code: " + tuiSelectedStyle.Render(m.signIn.userCode) + "\n\n")
	case m.signIn.browserOpened:
		b.WriteString("Your browser opened the sign-in page. If it opened on another machine, open:\n\n  " + m.signIn.url + "\n\n")
	default:
		b.WriteString("Open this page to sign in:\n\n  " + m.signIn.url + "\n\n")
	}
	if m.signIn.verifier != "" {
		b.WriteString(tuiDimStyle.Render("Paste the authorization code shown after you approve.") + "\n\n")
		b.WriteString(m.codeInput.View() + "\n\n")
		if m.signIn.exchanging {
			b.WriteString(tuiDimStyle.Render("Exchanging code for tokens…") + "\n\n")
			b.WriteString(tuiHelpStyle.Render("Esc cancel"))
			return
		}
		b.WriteString(tuiHelpStyle.Render("Enter sign in · Esc cancel"))
		return
	}
	b.WriteString(tuiDimStyle.Render("Waiting for you to finish signing in…") + "\n\n")
	b.WriteString(tuiHelpStyle.Render("Esc cancel"))
}
