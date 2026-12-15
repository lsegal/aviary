package cmd

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	authpkg "github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
)

type providerOption struct {
	name          string
	id            string
	apiKey        string
	oauthKey      string
	supportsOAuth bool
	requiresBase  bool
	// keyLabel names the apiKey credential; "API key" when empty.
	keyLabel string
	// oauthLabel names the sign-in method; "OAuth sign-in" when empty.
	oauthLabel string
}

// keyName is what the provider calls its apiKey credential.
func (p providerOption) keyName() string {
	if p.keyLabel != "" {
		return p.keyLabel
	}
	return "API key"
}

// methodLabels are the connection methods the provider offers, in picker
// order: its key, then sign-in when it supports OAuth.
func (p providerOption) methodLabels() []string {
	if !p.supportsOAuth {
		return []string{p.keyName()}
	}
	oauth := p.oauthLabel
	if oauth == "" {
		oauth = "OAuth sign-in"
	}
	return []string{p.keyName(), oauth}
}

var tuiProviders = []providerOption{
	{name: "Anthropic", id: "anthropic", apiKey: "anthropic:default", oauthKey: "anthropic:oauth", supportsOAuth: true},
	{name: "OpenAI", id: "openai", apiKey: "openai:default", oauthKey: "openai:oauth", supportsOAuth: true},
	{name: "Gemini", id: "gemini", apiKey: "gemini:default", oauthKey: "gemini:oauth", supportsOAuth: true},
	{name: "GitHub Copilot", id: "github-copilot", apiKey: "github-copilot:default", oauthKey: "github-copilot:oauth", supportsOAuth: true, keyLabel: "Personal access token", oauthLabel: "GitHub sign-in (device flow)"},
	{name: "Meta (Muse)", id: "meta", apiKey: "meta:default"},
	{name: "vLLM", id: "vllm", apiKey: "vllm:default", requiresBase: true},
	{name: "Ollama", id: "ollama", apiKey: "ollama:default", requiresBase: true},
}

type providerMgrModel struct {
	store     authpkg.Store
	cfg       *config.Config
	cfgPath   string
	cursor    int
	mode      string
	method    int
	keyInput  textinput.Model
	codeInput textinput.Model
	baseInput textinput.Model
	// endpointFocus is the focused endpoint form field: 0 Base URI, 1 bearer
	// token, 2 the Remove token checkbox (shown only when a token is stored).
	endpointFocus int
	removeToken   bool
	// removeOptions are what the selected provider row can remove, offered
	// by the remove picker; removeIndex is the highlighted one.
	removeOptions []providerRemoval
	removeIndex   int
	// secrets are the extra secret names in the auth store, shown after the
	// providers like the web UI's Extra Secrets table.
	secrets          []string
	secretNameInput  textinput.Model
	secretValueInput textinput.Model
	// signIn is the OAuth sign-in in progress in the "signin" mode.
	signIn  signInState
	message string
	err     string
}

func newProviderMgrModel(cfg *config.Config, cfgPath string, st authpkg.Store) providerMgrModel {
	key := newInput("API key", "")
	key.EchoMode = textinput.EchoPassword
	code := newInput("Authorization code", "")
	base := newInput("Base URI", "")
	secretName := newInput("Name (e.g. brave_api_key)", "")
	secretValue := newInput("Value", "")
	secretValue.EchoMode = textinput.EchoPassword
	if cfg == nil {
		d := config.Default()
		cfg = &d
	}
	m := providerMgrModel{
		store: st, cfg: cfg, cfgPath: cfgPath,
		keyInput: key, codeInput: code, baseInput: base,
		secretNameInput: secretName, secretValueInput: secretValue,
	}
	m.refreshSecrets()
	return m
}

func (m providerMgrModel) Init() tea.Cmd { return nil }
func (m providerMgrModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case signInStartedMsg:
		return m.handleSignInStarted(msg)
	case signInDoneMsg:
		return m.handleSignInDone(msg)
	case tea.KeyMsg:
		switch m.mode {
		case "":
			return m.updateList(msg)
		case "method":
			return m.updateMethod(msg)
		case "apikey":
			return m.updateAPIKey(msg)
		case "signin":
			return m.updateSignIn(msg)
		case "endpoint":
			return m.updateEndpoint(msg)
		case "providerremove":
			return m.updateProviderRemove(msg)
		case "secretadd":
			return m.updateSecretAdd(msg)
		case "secretdelete":
			return m.updateSecretDelete(msg)
		case "secretoverwrite":
			return m.updateSecretOverwrite(msg)
		}
	}
	return m, nil
}

func (m providerMgrModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < m.rowCount()-1 {
			m.cursor++
		}
	case "d", "delete", "backspace":
		if _, ok := m.selectedSecret(); ok {
			m.mode = "secretdelete"
			return m, nil
		}
		if m.cursor < len(tuiProviders) {
			return m.startProviderRemove()
		}
	case "enter", " ":
		if _, ok := m.selectedSecret(); ok {
			m.mode = "secretdelete"
			return m, nil
		}
		if m.addSecretSelected() {
			return m.startAddSecret()
		}
		if tuiProviders[m.cursor].requiresBase {
			m.mode = "endpoint"
			m.baseInput.SetValue(strings.TrimSpace(m.currentBaseURI(tuiProviders[m.cursor].id)))
			m.keyInput.SetValue("")
			m.removeToken = false
			m.setEndpointFocus(0)
			return m, textinput.Blink
		}
		m.mode = "method"
		m.method = 0
	}
	return m, nil
}

func (m providerMgrModel) updateMethod(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxMethod := len(tuiProviders[m.cursor].methodLabels()) - 1
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = ""
	case "up", "k":
		if m.method > 0 {
			m.method--
		}
	case "down", "j":
		if m.method < maxMethod {
			m.method++
		}
	case "enter", " ":
		if m.method == 0 {
			m.mode = "apikey"
			m.keyInput.SetValue("")
			m.keyInput.Focus()
			return m, textinput.Blink
		}
		return m.startSignIn()
	}
	return m, nil
}

func (m providerMgrModel) updateAPIKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := tuiProviders[m.cursor]
	return m.updateCredentialInput(msg, func(m *providerMgrModel) *textinput.Model { return &m.keyInput }, credentialInput{
		storeKey:   p.apiKey,
		emptyError: p.keyName() + " cannot be empty",
		savedMsg:   p.name + " " + strings.ToLower(p.keyName()) + " saved.",
	})
}

// credentialInput describes where a single-field credential prompt stores its
// value and which messages it reports.
type credentialInput struct {
	storeKey   string
	emptyError string
	savedMsg   string
}

// updateCredentialInput handles key input for a single-field credential
// prompt. field selects the prompt's text input within the model.
func (m providerMgrModel) updateCredentialInput(msg tea.KeyMsg, field func(*providerMgrModel) *textinput.Model, ci credentialInput) (tea.Model, tea.Cmd) {
	input := field(&m)
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		input.Blur()
		m.mode = "method"
	case "enter":
		v := strings.TrimSpace(input.Value())
		if v == "" {
			m.err = ci.emptyError
			return m, nil
		}
		if err := m.store.Set(ci.storeKey, v); err != nil {
			m.err = err.Error()
			return m, nil
		}
		m.err = ""
		m.message = ci.savedMsg
		m.mode = ""
	default:
		var cmd tea.Cmd
		*input, cmd = input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m providerMgrModel) updateEndpoint(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := 2
	if m.hasCredential(tuiProviders[m.cursor].apiKey) {
		fields = 3
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.baseInput.Blur()
		m.keyInput.Blur()
		m.mode = ""
		return m, nil
	case "tab":
		m.setEndpointFocus((m.endpointFocus + 1) % fields)
		return m, nil
	case "shift+tab":
		m.setEndpointFocus((m.endpointFocus + fields - 1) % fields)
		return m, nil
	case "enter":
		provider := tuiProviders[m.cursor]
		removed, err := m.saveEndpoint(provider, m.baseInput.Value(), m.keyInput.Value(), m.removeToken)
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		m.err = ""
		m.message = provider.name + " endpoint saved."
		if removed {
			m.message = provider.name + " endpoint removed."
		}
		m.baseInput.Blur()
		m.keyInput.Blur()
		m.mode = ""
		return m, nil
	}
	var cmd tea.Cmd
	switch m.endpointFocus {
	case 0:
		m.baseInput, cmd = m.baseInput.Update(msg)
	case 1:
		m.keyInput, cmd = m.keyInput.Update(msg)
	default:
		if msg.String() == " " {
			m.removeToken = !m.removeToken
		}
	}
	return m, cmd
}

// setEndpointFocus focuses endpoint form field i (see endpointFocus).
func (m *providerMgrModel) setEndpointFocus(i int) {
	m.endpointFocus = i
	m.baseInput.Blur()
	m.keyInput.Blur()
	switch i {
	case 0:
		m.baseInput.Focus()
	case 1:
		m.keyInput.Focus()
	}
}

func (m providerMgrModel) View() string {
	var b strings.Builder
	b.WriteString(tuiTitleStyle.Render("Provider Authentication"))
	b.WriteString("\n")
	b.WriteString(tuiSectionStyle.Render(strings.Repeat("─", 60)))
	b.WriteString("\n")
	switch m.mode {
	case "":
		m.writeProviderList(&b)
	case "method":
		m.writeMethodPicker(&b)
	case "apikey":
		p := tuiProviders[m.cursor]
		b.WriteString(tuiLabelStyle.Render(p.name+" "+p.keyName()) + "\n\n")
		b.WriteString(m.keyInput.View())
		b.WriteString("\n\n" + tuiHelpStyle.Render("Enter save · Esc back"))
	case "signin":
		m.writeSignIn(&b)
	case "endpoint":
		m.writeEndpointForm(&b)
	case "providerremove":
		m.writeProviderRemove(&b)
	case "secretadd":
		m.writeSecretAdd(&b)
	case "secretdelete":
		m.writeSecretDelete(&b)
	case "secretoverwrite":
		m.writeSecretOverwrite(&b)
	}
	if m.message != "" {
		b.WriteString("\n" + tuiSuccessStyle.Render(m.message))
	}
	if m.err != "" {
		b.WriteString("\n" + tuiErrorStyle.Render(m.err))
	}
	return b.String()
}

// writeProviderList writes each provider with its connection state.
func (m providerMgrModel) writeProviderList(b *strings.Builder) {
	for i, p := range tuiProviders {
		name := fmtPadRight(p.name, 15)
		if i == m.cursor {
			name = tuiSelectedStyle.Render(name)
		}
		b.WriteString(tuiCursor(i == m.cursor) + " " + name + "  " + m.providerState(p) + "\n")
	}
	m.writeSecretList(b)
	b.WriteString("\n" + tuiHelpStyle.Render("Enter configure/add · d remove · ↑/↓ navigate · Esc/q quit"))
}

// providerState describes how a provider is connected, the way the web UI's
// Providers table lists it: any models.providers block of an endpoint
// provider is an endpoint (on the default endpoint when it has no base URI);
// otherwise its OAuth token, with the token's status, and its API key.
func (m providerMgrModel) providerState(p providerOption) string {
	if pc, ok := m.providerConfig(p.id); ok && p.requiresBase {
		where := strings.TrimSpace(pc.BaseURI)
		if where == "" {
			where = "Default endpoint"
		}
		token := "no bearer token"
		if m.hasCredential(p.apiKey) {
			token = "bearer token"
		}
		return "endpoint · " + where + " · " + token
	}
	var parts []string
	if raw, err := m.store.Get(p.oauthKey); p.oauthKey != "" && err == nil {
		parts = append(parts, "oauth: "+oauthStatusLabel(authpkg.OAuthTokenStatus(raw)))
	}
	if m.hasCredential(p.apiKey) {
		parts = append(parts, strings.ToLower(p.keyName()))
	}
	if len(parts) == 0 {
		return "not connected"
	}
	return strings.Join(parts, " + ")
}

// providerConnected reports whether p counts as connected in the configure
// menu's Providers summary: an endpoint provider with a base URI, or any
// other provider with an OAuth token or key stored.
func providerConnected(p providerOption, st authpkg.Store, cfg *config.Config) bool {
	if p.requiresBase {
		return cfg != nil && strings.TrimSpace(cfg.Models.Providers[p.id].BaseURI) != ""
	}
	for _, key := range []string{p.oauthKey, p.apiKey} {
		if key == "" {
			continue
		}
		if _, err := st.Get(key); err == nil {
			return true
		}
	}
	return false
}

// oauthStatusLabel is the web UI's wording for an auth.OAuthTokenStatus.
func oauthStatusLabel(status string) string {
	switch status {
	case authpkg.OAuthStatusValid:
		return "Authorized"
	case authpkg.OAuthStatusExpired:
		return "Expired: re-authorize"
	default:
		return "Invalid token: re-authorize"
	}
}

// writeMethodPicker writes the API key / OAuth choice for the selected
// provider, offering OAuth only where it is supported.
func (m providerMgrModel) writeMethodPicker(b *strings.Builder) {
	p := tuiProviders[m.cursor]
	b.WriteString(tuiLabelStyle.Render("Connect "+p.name) + "\n\n")
	for i, line := range p.methodLabels() {
		if i == m.method {
			line = tuiSelectedStyle.Render(line)
		}
		b.WriteString(tuiCursor(i == m.method) + " " + line + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter select · Esc back"))
}

func runProviderMgr(st authpkg.Store) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		d := config.Default()
		cfg = &d
	}
	_, err = tea.NewProgram(newProviderMgrModel(cfg, cfgFile, st), tea.WithAltScreen()).Run()
	return err
}

func (m providerMgrModel) currentBaseURI(provider string) string {
	pc, _ := m.providerConfig(provider)
	return pc.BaseURI
}

// providerConfig returns provider's models.providers block and whether it
// has one.
func (m providerMgrModel) providerConfig(provider string) (config.ProviderConfig, bool) {
	if m.cfg == nil || m.cfg.Models.Providers == nil {
		return config.ProviderConfig{}, false
	}
	pc, ok := m.cfg.Models.Providers[provider]
	return pc, ok
}

// hasCredential reports whether the auth store holds key.
func (m providerMgrModel) hasCredential(key string) bool {
	if key == "" {
		return false
	}
	_, err := m.store.Get(key)
	return err == nil
}

func fmtPadRight(v string, width int) string {
	if len(v) >= width {
		return v
	}
	return v + strings.Repeat(" ", width-len(v))
}
