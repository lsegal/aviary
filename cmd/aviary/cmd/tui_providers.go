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
}

var tuiProviders = []providerOption{
	{name: "Anthropic", id: "anthropic", apiKey: "anthropic:default", oauthKey: "anthropic:oauth", supportsOAuth: true},
	{name: "OpenAI", id: "openai", apiKey: "openai:default", oauthKey: "openai:oauth", supportsOAuth: true},
	{name: "Gemini", id: "gemini", apiKey: "gemini:default", oauthKey: "gemini:oauth", supportsOAuth: true},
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
	// secrets are the extra secret names in the auth store, shown after the
	// providers like the web UI's Extra Secrets table.
	secrets          []string
	secretNameInput  textinput.Model
	secretValueInput textinput.Model
	message          string
	err              string
}

func newProviderMgrModel(cfg *config.Config, cfgPath string, st authpkg.Store) providerMgrModel {
	key := newInput("API key", "")
	key.EchoMode = textinput.EchoPassword
	code := newInput("Authorization code", "")
	base := newInput("Base URI", "")
	secretName := newInput("Name (e.g. brave_api_key)", "")
	secretValue := newInput("Value", "")
	secretValue.EchoMode = textinput.EchoPassword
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
	case tea.KeyMsg:
		switch m.mode {
		case "":
			return m.updateList(msg)
		case "method":
			return m.updateMethod(msg)
		case "apikey":
			return m.updateAPIKey(msg)
		case "oauth":
			return m.updateOAuth(msg)
		case "endpoint":
			return m.updateEndpoint(msg)
		case "secretadd":
			return m.updateSecretAdd(msg)
		case "secretdelete":
			return m.updateSecretDelete(msg)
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
			m.baseInput.Focus()
			return m, textinput.Blink
		}
		m.mode = "method"
		m.method = 0
	}
	return m, nil
}

func (m providerMgrModel) updateMethod(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := tuiProviders[m.cursor]
	maxMethod := 0
	if p.supportsOAuth {
		maxMethod = 1
	}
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
		m.mode = "oauth"
		m.codeInput.SetValue("")
		m.codeInput.Focus()
		return m, textinput.Blink
	}
	return m, nil
}

func (m providerMgrModel) updateAPIKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := tuiProviders[m.cursor]
	return m.updateCredentialInput(msg, func(m *providerMgrModel) *textinput.Model { return &m.keyInput }, credentialInput{
		storeKey:   p.apiKey,
		emptyError: "API key cannot be empty",
		savedMsg:   p.name + " API key saved.",
	})
}

func (m providerMgrModel) updateOAuth(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := tuiProviders[m.cursor]
	return m.updateCredentialInput(msg, func(m *providerMgrModel) *textinput.Model { return &m.codeInput }, credentialInput{
		storeKey:   p.oauthKey,
		emptyError: "OAuth token/code cannot be empty",
		savedMsg:   p.name + " OAuth credential saved.",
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
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.baseInput.Blur()
		m.keyInput.Blur()
		m.mode = ""
	case "tab", "shift+tab":
		if m.baseInput.Focused() {
			m.baseInput.Blur()
			m.keyInput.Focus()
		} else {
			m.keyInput.Blur()
			m.baseInput.Focus()
		}
		return m, nil
	case "enter":
		provider := tuiProviders[m.cursor]
		baseURI := strings.TrimSpace(m.baseInput.Value())
		if err := m.saveProviderBaseURI(provider.id, baseURI); err != nil {
			m.err = err.Error()
			return m, nil
		}
		if apiKey := strings.TrimSpace(m.keyInput.Value()); apiKey != "" {
			if err := m.store.Set(provider.apiKey, apiKey); err != nil {
				m.err = err.Error()
				return m, nil
			}
		}
		m.err = ""
		m.message = provider.name + " endpoint saved."
		m.mode = ""
		return m, nil
	}
	if m.baseInput.Focused() {
		var cmd tea.Cmd
		m.baseInput, cmd = m.baseInput.Update(msg)
		return m, cmd
	}
	var cmd tea.Cmd
	m.keyInput, cmd = m.keyInput.Update(msg)
	return m, cmd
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
		b.WriteString(tuiLabelStyle.Render(tuiProviders[m.cursor].name+" API Key") + "\n\n")
		b.WriteString(m.keyInput.View())
		b.WriteString("\n\n" + tuiHelpStyle.Render("Enter save · Esc back"))
	case "oauth":
		b.WriteString(tuiLabelStyle.Render(tuiProviders[m.cursor].name+" OAuth") + "\n")
		b.WriteString(tuiDimStyle.Render("Paste an OAuth token/code."))
		b.WriteString("\n\n")
		b.WriteString(m.codeInput.View())
		b.WriteString("\n\n" + tuiHelpStyle.Render("Enter save · Esc back"))
	case "endpoint":
		b.WriteString(tuiLabelStyle.Render("Configure "+tuiProviders[m.cursor].name) + "\n")
		b.WriteString(tuiDimStyle.Render("Set an optional OpenAI-compatible base URI. Leave it blank to use the local default. API key is optional."))
		b.WriteString("\n\n")
		b.WriteString(m.baseInput.View())
		b.WriteString("\n\n")
		b.WriteString(m.keyInput.View())
		b.WriteString("\n\n" + tuiHelpStyle.Render("Tab switch field · Enter save · Esc back"))
	case "secretadd":
		m.writeSecretAdd(&b)
	case "secretdelete":
		m.writeSecretDelete(&b)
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
		name := fmtPadRight(p.name, 12)
		if i == m.cursor {
			name = tuiSelectedStyle.Render(name)
		}
		b.WriteString(tuiCursor(i == m.cursor) + " " + name + "  " + m.providerState(p) + "\n")
	}
	m.writeSecretList(b)
	b.WriteString("\n" + tuiHelpStyle.Render("Enter configure/add · d remove secret · ↑/↓ navigate · Esc/q quit"))
}

// providerState describes how a provider is connected: by endpoint for ones
// that need a base URI, else by OAuth or API key.
func (m providerMgrModel) providerState(p providerOption) string {
	if p.requiresBase && strings.TrimSpace(m.currentBaseURI(p.id)) != "" {
		if _, err := m.store.Get(p.apiKey); err == nil {
			return "endpoint + api key"
		}
		return "endpoint"
	}
	if _, err := m.store.Get(p.oauthKey); err == nil {
		return "oauth"
	}
	if _, err := m.store.Get(p.apiKey); err == nil {
		return "api key"
	}
	return "not connected"
}

// writeMethodPicker writes the API key / OAuth choice for the selected
// provider, offering OAuth only where it is supported.
func (m providerMgrModel) writeMethodPicker(b *strings.Builder) {
	opts := []string{"API key", "OAuth"}
	b.WriteString(tuiLabelStyle.Render("Connect "+tuiProviders[m.cursor].name) + "\n\n")
	limit := 1
	if !tuiProviders[m.cursor].supportsOAuth {
		limit = 0
	}
	for i := 0; i <= limit; i++ {
		line := opts[i]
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
	if m.cfg == nil || m.cfg.Models.Providers == nil {
		return ""
	}
	return m.cfg.Models.Providers[provider].BaseURI
}

func (m providerMgrModel) saveProviderBaseURI(provider, baseURI string) error {
	if m.cfg == nil {
		d := config.Default()
		m.cfg = &d
	}
	if m.cfg.Models.Providers == nil {
		m.cfg.Models.Providers = map[string]config.ProviderConfig{}
	}
	pc := m.cfg.Models.Providers[provider]
	pc.BaseURI = strings.TrimSpace(baseURI)
	if strings.TrimSpace(pc.Auth) == "" {
		pc.Auth = "auth:" + provider + ":default"
	}
	m.cfg.Models.Providers[provider] = pc
	return config.Save(m.cfgPath, m.cfg)
}

func fmtPadRight(v string, width int) string {
	if len(v) >= width {
		return v
	}
	return v + strings.Repeat(" ", width-len(v))
}
