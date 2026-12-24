package cmd

import (
	"reflect"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/config"
)

type savedMsg struct{}
type errMsg string

// simpleFormField holds display state for one form field.
type simpleFormField struct {
	label   string
	desc    string
	input   textinput.Model
	isBool  bool
	value   bool
	choices []config.Choice // non-empty for a choice field
	choice  int             // index of the selected choice
	path    string          // dot-path used for save/load
}

// isInput reports whether the field is edited as text.
func (f simpleFormField) isInput() bool { return !f.isBool && len(f.choices) == 0 }

// cycleChoice moves a choice field's selection by delta, wrapping around.
func (f *simpleFormField) cycleChoice(delta int) {
	n := len(f.choices)
	f.choice = ((f.choice+delta)%n + n) % n
}

// choiceIndex finds value among choices, appending it when a config file
// holds a value the schema does not offer so saving keeps it unchanged.
func choiceIndex(choices []config.Choice, value string) ([]config.Choice, int) {
	for i, c := range choices {
		if c.Value == value {
			return choices, i
		}
	}
	return append(choices, config.Choice{Value: value, Label: value}), len(choices)
}

// sectionFormModel is a generic TUI form driven by config.SectionFields.
// Creating a new form for any config section requires only a section key and
// title — no per-field boilerplate needed.
type sectionFormModel struct {
	title   string
	fields  []simpleFormField
	cursor  int
	cfg     *config.Config
	cfgPath string
	width   int
	saved   bool
	err     string
}

func newSectionFormModel(title, section string, cfg *config.Config, cfgPath string) sectionFormModel {
	metas := config.SectionFields(section)
	fields := make([]simpleFormField, 0, len(metas))
	for _, m := range metas {
		current := config.GetField(cfg, m.Path)
		// A choice field with an empty choice shows the unset value as that
		// choice rather than as the schema default.
		emptyChoice := len(m.Choices) > 0 && m.Choices[0].Value == ""
		if current == "" && m.Default != "" && !emptyChoice {
			current = m.Default
		}
		f := simpleFormField{label: m.Label, desc: m.Description, path: m.Path}
		switch {
		case m.Type == "bool":
			f.isBool = true
			f.value = current == "true"
		case len(m.Choices) > 0:
			f.choices, f.choice = choiceIndex(m.Choices, current)
		default:
			f.input = newInput(m.Placeholder, current)
		}
		fields = append(fields, f)
	}
	if len(fields) > 0 && fields[0].isInput() {
		fields[0].input.Focus()
	}
	return sectionFormModel{
		title:   title,
		fields:  fields,
		cfg:     cfg,
		cfgPath: cfgPath,
	}
}

func newInput(placeholder, value string) textinput.Model {
	in := textinput.New()
	in.Placeholder = placeholder
	in.SetValue(value)
	in.Width = 48
	return in
}

func clampInputWidth(totalWidth int) int {
	if totalWidth <= 0 {
		return 48
	}
	w := totalWidth - 12
	if w < 16 {
		return 16
	}
	if w > 72 {
		return 72
	}
	return w
}

func renderSimpleFields(fields []simpleFormField, cursor int) string {
	var b strings.Builder
	for i, f := range fields {
		prefix := "  "
		label := f.label
		if i == cursor {
			prefix = tuiSelectedStyle.Render("> ")
			label = tuiSelectedStyle.Render(label)
		}
		desc := ""
		if f.desc != "" {
			desc = "  " + tuiDimStyle.Render(f.desc)
		}
		if f.isBool {
			b.WriteString(prefix + label + "  " + simpleBoolValue(f.value) + desc + "\n")
			continue
		}
		if len(f.choices) > 0 {
			b.WriteString(prefix + label + desc + "\n    ‹ " + f.choices[f.choice].Label + " ›\n")
			continue
		}
		b.WriteString(prefix + label + desc + "\n    " + f.input.View() + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// simpleBoolValue renders a boolean field's on/off value.
func simpleBoolValue(on bool) string {
	if on {
		return tuiSuccessStyle.Render("[on] ")
	}
	return tuiDimStyle.Render("[off]")
}

func (m sectionFormModel) Init() tea.Cmd { return textinput.Blink }

func (m sectionFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		for i := range m.fields {
			if m.fields[i].isInput() {
				m.fields[i].input.Width = clampInputWidth(m.width)
			}
		}
		return m, nil
	case savedMsg:
		m.saved = true
		m.err = ""
		return m, nil
	case errMsg:
		m.err = string(msg)
		m.saved = false
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	if m.cursor < len(m.fields) && m.fields[m.cursor].isInput() {
		var cmd tea.Cmd
		m.fields[m.cursor].input, cmd = m.fields[m.cursor].input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m sectionFormModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit
	case "up", "k", "shift+tab":
		if m.cursor > 0 {
			m.moveFieldCursor(-1)
		}
	case "down", "j", "tab":
		if m.cursor < len(m.fields)-1 {
			m.moveFieldCursor(1)
		}
	case " ", "right", "l":
		f := &m.fields[m.cursor]
		switch {
		case f.isBool && msg.String() == " ":
			f.value = !f.value
		case len(f.choices) > 0:
			f.cycleChoice(1)
		}
	case "left", "h":
		if f := &m.fields[m.cursor]; len(f.choices) > 0 {
			f.cycleChoice(-1)
		}
	case "enter":
		if m.fields[m.cursor].isInput() && m.cursor == len(m.fields)-1 {
			return m, m.saveCmd()
		}
	case "ctrl+s":
		return m, m.saveCmd()
	}
	if m.cursor < len(m.fields) && m.fields[m.cursor].isInput() {
		var cmd tea.Cmd
		m.fields[m.cursor].input, cmd = m.fields[m.cursor].input.Update(msg)
		return m, cmd
	}
	return m, nil
}

// moveFieldCursor moves the cursor by delta, moving the input focus with it.
func (m *sectionFormModel) moveFieldCursor(delta int) {
	if m.fields[m.cursor].isInput() {
		m.fields[m.cursor].input.Blur()
	}
	m.cursor += delta
	if m.fields[m.cursor].isInput() {
		m.fields[m.cursor].input.Focus()
	}
}

func (m sectionFormModel) saveCmd() tea.Cmd {
	cfg := m.cfg
	cfgPath := m.cfgPath
	// Snapshot values before entering the goroutine.
	type kv struct{ path, value string }
	vals := make([]kv, len(m.fields))
	for i, f := range m.fields {
		v := f.input.Value()
		switch {
		case f.isBool:
			if f.value {
				v = "true"
			} else {
				v = "false"
			}
		case len(f.choices) > 0:
			v = f.choices[f.choice].Value
		}
		vals[i] = kv{f.path, v}
	}
	return func() tea.Msg {
		// Apply the fields to a copy so a rejected save leaves cfg as it was.
		next := *cfg
		for _, kv := range vals {
			parts := strings.Split(kv.path, ".")
			detachConfigPath(reflect.ValueOf(&next).Elem(), parts[:len(parts)-1])
			if err := config.SetField(&next, kv.path, kv.value); err != nil {
				return errMsg(err.Error())
			}
		}
		if msg := newConfigError(config.Validate(cfg, nil), config.Validate(&next, nil)); msg != "" {
			return errMsg(msg)
		}
		*cfg = next
		if err := config.Save(cfgPath, cfg); err != nil {
			return errMsg(err.Error())
		}
		return savedMsg{}
	}
}

// newConfigError returns the first ERROR finding in after that is not in
// before, as "field: message", or "" when the edit introduced none. Errors
// already present before the edit do not block saving, as in checkConfigSet.
func newConfigError(before, after []config.Issue) string {
	existing := make(map[config.Issue]bool, len(before))
	for _, issue := range before {
		existing[issue] = true
	}
	for _, issue := range after {
		if issue.Level == config.LevelError && !existing[issue] {
			return issue.Field + ": " + issue.Message
		}
	}
	return ""
}

// newConfigWarning returns the first WARN finding in after that is not in
// before, as "Warning: field: message", or "" when there is none.
func newConfigWarning(before, after []config.Issue) string {
	existing := make(map[config.Issue]bool, len(before))
	for _, issue := range before {
		existing[issue] = true
	}
	for _, issue := range after {
		if issue.Level == config.LevelWarning && !existing[issue] {
			return "Warning: " + issue.Field + ": " + issue.Message
		}
	}
	return ""
}

// detachConfigPath replaces each non-nil pointer along the struct path
// (yaml field names) with a copy of what it points to, so setting a field
// below it on a shallow config copy does not write through to the original.
func detachConfigPath(v reflect.Value, parts []string) {
	for _, part := range parts {
		if v.Kind() != reflect.Struct {
			return
		}
		t := v.Type()
		next := reflect.Value{}
		for i := range t.NumField() {
			if strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0] == part {
				next = v.Field(i)
				break
			}
		}
		if !next.IsValid() {
			return
		}
		if next.Kind() == reflect.Pointer {
			if next.IsNil() {
				return
			}
			p := reflect.New(next.Type().Elem())
			p.Elem().Set(next.Elem())
			next.Set(p)
			next = next.Elem()
		}
		v = next
	}
}

func (m sectionFormModel) View() string {
	var b strings.Builder
	b.WriteString(tuiTitleStyle.Render(m.title) + "\n")
	b.WriteString(tuiSectionStyle.Render(strings.Repeat("─", maxInt(24, minInt(72, widthOrDefault(m.width)-2)))))
	b.WriteString("\n")
	if len(m.fields) == 0 {
		b.WriteString(tuiDimStyle.Render("No configurable fields for this section.") + "\n")
	} else {
		b.WriteString(renderSimpleFields(m.fields, m.cursor))
	}
	if m.saved {
		b.WriteString("\n" + tuiSuccessStyle.Render("Saved."))
	}
	if m.err != "" {
		b.WriteString("\n" + tuiErrorStyle.Render(m.err))
	}
	b.WriteString("\n\n" + tuiHelpStyle.Render("Tab/↑/↓ navigate · Space toggle · ←/→ choose · Ctrl+S save · Esc/q quit"))
	return b.String()
}

// runFormProgram runs a form model as a full-screen program. Tests replace it
// to exercise the run*Form wrappers without a terminal.
var runFormProgram = func(m tea.Model) error {
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

func runServerForm(cfg *config.Config, cfgPath string) error {
	return runFormProgram(newSectionFormModel("Server Settings", "server", cfg, cfgPath))
}

func runGeneralForm(cfg *config.Config, cfgPath string) error {
	return runFormProgram(newSectionFormModel("General Settings", "general", cfg, cfgPath))
}

func runBrowserForm(cfg *config.Config, cfgPath string) error {
	return runFormProgram(newSectionFormModel("Browser Settings", "browser", cfg, cfgPath))
}

func runChatForm(cfg *config.Config, cfgPath string) error {
	return runFormProgram(newSectionFormModel("Chat Settings", "chat", cfg, cfgPath))
}

func runSchedulerForm(cfg *config.Config, cfgPath string) error {
	return runFormProgram(newSectionFormModel("Scheduler Settings", "scheduler", cfg, cfgPath))
}
