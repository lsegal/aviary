package cmd

import (
	"errors"
	"maps"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	authpkg "github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
)

// providerRemoval is one thing a provider row can remove: a stored
// credential, or an endpoint provider's whole connection.
type providerRemoval struct {
	label string
	// credential is the auth store key to remove; empty removes the
	// endpoint connection instead.
	credential string
}

// saveEndpoint saves an endpoint provider's form the way the web UI's
// addProviderEndpoint does. A non-blank baseURI must pass
// config.ValidateBaseURI. A blank token keeps a stored one unless
// removeToken is set, and the block's auth reference is only written when a
// token is stored, so it never points at a missing credential. With no base
// URI and no token the block is dropped, which removed reports.
func (m providerMgrModel) saveEndpoint(p providerOption, baseURI, token string, removeToken bool) (removed bool, err error) {
	baseURI = strings.TrimSpace(baseURI)
	token = strings.TrimSpace(token)
	if baseURI != "" {
		if err := config.ValidateBaseURI(baseURI); err != nil {
			return false, err
		}
	}
	stored := m.hasCredential(p.apiKey)
	keep := token == "" && !removeToken && stored
	current, _ := m.providerConfig(p.id)
	next := m.providersCopy()
	if baseURI == "" && token == "" && !keep {
		delete(next, p.id)
		removed = true
	} else {
		auth := ""
		switch {
		case keep && strings.TrimSpace(current.Auth) != "":
			auth = strings.TrimSpace(current.Auth)
		case keep || token != "":
			auth = "auth:" + p.apiKey
		}
		next[p.id] = config.ProviderConfig{Auth: auth, BaseURI: baseURI}
	}
	if token != "" {
		if err := m.store.Set(p.apiKey, token); err != nil {
			return false, err
		}
	}
	if err := m.saveProviders(next); err != nil {
		return false, err
	}
	if token == "" && !keep && stored {
		if err := m.deleteCredential(p.apiKey); err != nil {
			return false, err
		}
	}
	return removed, nil
}

// removeProviderCredential deletes a provider credential the way the web
// UI's deleteProviderCredential does: every models.providers block whose auth
// refers to it loses that reference first, kept with its base URI or dropped
// when it has nothing else.
func (m providerMgrModel) removeProviderCredential(key string) error {
	ref := "auth:" + key
	next := m.providersCopy()
	changed := false
	for id, pc := range next {
		if strings.TrimSpace(pc.Auth) != ref {
			continue
		}
		changed = true
		if strings.TrimSpace(pc.BaseURI) != "" {
			pc.Auth = ""
			next[id] = pc
		} else {
			delete(next, id)
		}
	}
	if changed {
		if err := m.saveProviders(next); err != nil {
			return err
		}
	}
	return m.deleteCredential(key)
}

// removeEndpointConnection drops an endpoint provider's models.providers
// block and its stored bearer token, like the web UI's
// deleteProviderConnection.
func (m providerMgrModel) removeEndpointConnection(p providerOption) error {
	next := m.providersCopy()
	delete(next, p.id)
	if err := m.saveProviders(next); err != nil {
		return err
	}
	return m.deleteCredential(p.apiKey)
}

// providersCopy returns a copy of models.providers to edit before saving.
func (m providerMgrModel) providersCopy() map[string]config.ProviderConfig {
	next := map[string]config.ProviderConfig{}
	if m.cfg != nil {
		maps.Copy(next, m.cfg.Models.Providers)
	}
	return next
}

// saveProviders writes the config with models.providers set to next, and
// only then updates the in-memory config, so a failed save changes nothing.
func (m providerMgrModel) saveProviders(next map[string]config.ProviderConfig) error {
	cfg := *m.cfg
	cfg.Models.Providers = next
	if err := config.Save(m.cfgPath, &cfg); err != nil {
		return err
	}
	m.cfg.Models.Providers = next
	return nil
}

// deleteCredential removes key from the auth store; a key that is already
// gone is not an error.
func (m providerMgrModel) deleteCredential(key string) error {
	if !m.hasCredential(key) {
		return nil
	}
	err := m.store.Delete(key)
	var nf *authpkg.ErrNotFound
	if errors.As(err, &nf) {
		return nil
	}
	return err
}

// providerRemovals lists what provider p's row can remove.
func (m providerMgrModel) providerRemovals(p providerOption) []providerRemoval {
	var opts []providerRemoval
	if _, ok := m.providerConfig(p.id); ok && p.requiresBase {
		opts = append(opts, providerRemoval{label: "Endpoint connection"})
		if m.hasCredential(p.apiKey) {
			opts = append(opts, providerRemoval{label: "Bearer token only", credential: p.apiKey})
		}
		return opts
	}
	if m.hasCredential(p.oauthKey) {
		opts = append(opts, providerRemoval{label: "OAuth token", credential: p.oauthKey})
	}
	if m.hasCredential(p.apiKey) {
		opts = append(opts, providerRemoval{label: "API key", credential: p.apiKey})
	}
	return opts
}

// startProviderRemove opens the remove picker for the provider row under the
// cursor.
func (m providerMgrModel) startProviderRemove() (tea.Model, tea.Cmd) {
	p := tuiProviders[m.cursor]
	m.removeOptions = m.providerRemovals(p)
	if len(m.removeOptions) == 0 {
		m.message = ""
		m.err = p.name + " has nothing to remove."
		return m, nil
	}
	m.removeIndex = 0
	m.mode = "providerremove"
	return m, nil
}

func (m providerMgrModel) updateProviderRemove(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n":
		m.mode = ""
	case "up", "k":
		if m.removeIndex > 0 {
			m.removeIndex--
		}
	case "down", "j":
		if m.removeIndex < len(m.removeOptions)-1 {
			m.removeIndex++
		}
	case "enter", "y":
		p := tuiProviders[m.cursor]
		opt := m.removeOptions[m.removeIndex]
		var err error
		if opt.credential == "" {
			err = m.removeEndpointConnection(p)
		} else {
			err = m.removeProviderCredential(opt.credential)
		}
		m.mode = ""
		if err != nil {
			m.message = ""
			m.err = err.Error()
			return m, nil
		}
		m.err = ""
		m.message = p.name + " " + strings.ToLower(opt.label) + " removed."
	}
	return m, nil
}

func (m providerMgrModel) writeProviderRemove(b *strings.Builder) {
	b.WriteString(tuiLabelStyle.Render("Remove from "+tuiProviders[m.cursor].name) + "\n")
	b.WriteString(tuiDimStyle.Render("Provider settings that refer to a removed credential are cleared."))
	b.WriteString("\n\n")
	for i, opt := range m.removeOptions {
		line := opt.label
		if i == m.removeIndex {
			line = tuiSelectedStyle.Render(line)
		}
		b.WriteString(tuiCursor(i == m.removeIndex) + " " + line + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter/y remove · ↑/↓ choose · Esc/n cancel"))
}

func (m providerMgrModel) writeEndpointForm(b *strings.Builder) {
	p := tuiProviders[m.cursor]
	b.WriteString(tuiLabelStyle.Render("Configure "+p.name) + "\n")
	b.WriteString(tuiDimStyle.Render("Set an optional OpenAI-compatible base URI. Leave it blank to use the local default. Bearer token is optional."))
	b.WriteString("\n\n")
	b.WriteString(m.baseInput.View())
	b.WriteString("\n\n")
	b.WriteString(m.keyInput.View())
	if m.hasCredential(p.apiKey) {
		b.WriteString("\n" + tuiDimStyle.Render("A bearer token is stored; leave the field blank to keep it."))
		box := "[ ] Remove token"
		if m.removeToken {
			box = "[x] Remove token"
		}
		if m.endpointFocus == 2 {
			box = tuiSelectedStyle.Render(box)
		}
		b.WriteString("\n\n" + tuiCursor(m.endpointFocus == 2) + " " + box)
	}
	b.WriteString("\n\n" + tuiHelpStyle.Render("Tab switch field · Space toggle · Enter save · Esc back"))
}
