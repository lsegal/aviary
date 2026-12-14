package cmd

import (
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// providerAuthIDs are the auth key prefixes of the built-in providers, the
// same set the web UI's System → Providers page keeps out of Extra Secrets.
var providerAuthIDs = []string{"anthropic", "openai", "gemini", "meta", "vllm", "ollama", "github-copilot"}

// isProviderCredential reports whether key is a built-in provider's own
// credential (`<authId>:default` or `<authId>:oauth`) rather than an extra
// secret. Like the web UI's check, it ignores case and surrounding space.
func isProviderCredential(key string) bool {
	id, kind, ok := strings.Cut(strings.ToLower(strings.TrimSpace(key)), ":")
	if !ok || (kind != "default" && kind != "oauth") {
		return false
	}
	return slices.Contains(providerAuthIDs, id)
}

// refreshSecrets reloads the extra secret names from the auth store.
func (m *providerMgrModel) refreshSecrets() {
	keys, err := m.store.List()
	if err != nil {
		m.err = err.Error()
		return
	}
	secrets := make([]string, 0, len(keys))
	for _, k := range keys {
		if !isProviderCredential(k) {
			secrets = append(secrets, k)
		}
	}
	slices.Sort(secrets)
	m.secrets = secrets
	if last := m.rowCount() - 1; m.cursor > last {
		m.cursor = last
	}
}

// rowCount is the number of selectable rows in the list: the providers, each
// extra secret, and the row that adds a secret.
func (m providerMgrModel) rowCount() int {
	return len(tuiProviders) + len(m.secrets) + 1
}

// selectedSecret returns the extra secret under the cursor, if any.
func (m providerMgrModel) selectedSecret() (string, bool) {
	i := m.cursor - len(tuiProviders)
	if i < 0 || i >= len(m.secrets) {
		return "", false
	}
	return m.secrets[i], true
}

// addSecretSelected reports whether the cursor is on the add-secret row.
func (m providerMgrModel) addSecretSelected() bool {
	return m.cursor == m.rowCount()-1
}

// startAddSecret opens the add-secret form.
func (m providerMgrModel) startAddSecret() (tea.Model, tea.Cmd) {
	m.mode = "secretadd"
	m.secretNameInput.SetValue("")
	m.secretValueInput.SetValue("")
	m.secretValueInput.Blur()
	m.secretNameInput.Focus()
	return m, textinput.Blink
}

func (m providerMgrModel) updateSecretAdd(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.secretNameInput.Blur()
		m.secretValueInput.Blur()
		m.mode = ""
		return m, nil
	case "tab", "shift+tab":
		if m.secretNameInput.Focused() {
			m.secretNameInput.Blur()
			m.secretValueInput.Focus()
		} else {
			m.secretValueInput.Blur()
			m.secretNameInput.Focus()
		}
		return m, nil
	case "enter":
		return m.saveSecret()
	}
	var cmd tea.Cmd
	if m.secretNameInput.Focused() {
		m.secretNameInput, cmd = m.secretNameInput.Update(msg)
	} else {
		m.secretValueInput, cmd = m.secretValueInput.Update(msg)
	}
	return m, cmd
}

// saveSecret stores the add-secret form's value under its name, the way the
// web UI's Extra Secrets table does (auth_set with any `auth:` prefix removed).
func (m providerMgrModel) saveSecret() (tea.Model, tea.Cmd) {
	name := m.secretFormName()
	value := strings.TrimSpace(m.secretValueInput.Value())
	switch {
	case name == "":
		m.err = "Secret name cannot be empty"
		return m, nil
	case value == "":
		m.err = "Secret value cannot be empty"
		return m, nil
	case isProviderCredential(name):
		m.err = name + " is a provider credential; configure it from the provider list"
		return m, nil
	}
	if m.hasCredential(name) {
		m.err = ""
		m.mode = "secretoverwrite"
		return m, nil
	}
	return m.storeSecret(name, value)
}

// storeSecret writes the add-secret form's value under name and selects the
// stored secret in the list.
func (m providerMgrModel) storeSecret(name, value string) (tea.Model, tea.Cmd) {
	if err := m.store.Set(name, value); err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.secretNameInput.Blur()
	m.secretValueInput.Blur()
	m.err = ""
	m.message = "Secret stored: " + name
	m.mode = ""
	m.refreshSecrets()
	if i := slices.Index(m.secrets, name); i >= 0 {
		m.cursor = len(tuiProviders) + i
	}
	return m, nil
}

// updateSecretOverwrite confirms replacing an existing secret, as the web
// UI's "Overwrite secret?" dialog does; cancelling returns to the form.
func (m providerMgrModel) updateSecretOverwrite(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n":
		m.mode = "secretadd"
	case "enter", "y":
		m.mode = "secretadd"
		return m.storeSecret(m.secretFormName(), strings.TrimSpace(m.secretValueInput.Value()))
	}
	return m, nil
}

// secretFormName is the add-secret form's name with any `auth:` prefix
// removed.
func (m providerMgrModel) secretFormName() string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.secretNameInput.Value()), "auth:"))
}

func (m providerMgrModel) writeSecretOverwrite(b *strings.Builder) {
	name := m.secretFormName()
	b.WriteString(tuiLabelStyle.Render("Overwrite secret "+name+"?") + "\n")
	b.WriteString(tuiDimStyle.Render("A secret named " + name + " already exists. Its value will be replaced."))
	b.WriteString("\n\n" + tuiHelpStyle.Render("Enter/y overwrite · Esc/n back"))
}

func (m providerMgrModel) updateSecretDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n":
		m.mode = ""
	case "enter", "y":
		name, ok := m.selectedSecret()
		m.mode = ""
		if !ok {
			return m, nil
		}
		if err := m.store.Delete(name); err != nil {
			m.err = err.Error()
			return m, nil
		}
		m.err = ""
		m.message = "Secret removed: " + name
		m.refreshSecrets()
	}
	return m, nil
}

// writeSecretList writes the Extra Secrets section of the list by name only;
// values are never read or shown.
func (m providerMgrModel) writeSecretList(b *strings.Builder) {
	b.WriteString("\n" + tuiLabelStyle.Render("Extra Secrets") + "\n")
	b.WriteString(tuiDimStyle.Render("Secrets for tools and agents, such as a Brave Search API key. Refer to one as auth:<name>.") + "\n")
	for i, name := range m.secrets {
		row := len(tuiProviders) + i
		label := name
		if row == m.cursor {
			label = tuiSelectedStyle.Render(label)
		}
		b.WriteString(tuiCursor(row == m.cursor) + " " + label + "  " + tuiDimStyle.Render("••••••••") + "\n")
	}
	add := "+ Add secret"
	if m.addSecretSelected() {
		add = tuiSelectedStyle.Render(add)
	}
	b.WriteString(tuiCursor(m.addSecretSelected()) + " " + add + "\n")
}

func (m providerMgrModel) writeSecretAdd(b *strings.Builder) {
	b.WriteString(tuiLabelStyle.Render("Add Secret") + "\n")
	b.WriteString(tuiDimStyle.Render("The value is stored in the auth store and never shown again."))
	b.WriteString("\n\n")
	b.WriteString(m.secretNameInput.View())
	b.WriteString("\n\n")
	b.WriteString(m.secretValueInput.View())
	b.WriteString("\n\n" + tuiHelpStyle.Render("Tab switch field · Enter save · Esc back"))
}

func (m providerMgrModel) writeSecretDelete(b *strings.Builder) {
	name, _ := m.selectedSecret()
	b.WriteString(tuiLabelStyle.Render("Remove secret "+name+"?") + "\n")
	b.WriteString(tuiDimStyle.Render("Anything that refers to auth:" + name + " stops working."))
	b.WriteString("\n\n" + tuiHelpStyle.Render("Enter/y remove · Esc/n cancel"))
}
