package cmd

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/skills"
)

type skillMgrMode int

const (
	skillModeList skillMgrMode = iota
	skillModeEdit
)

type skillMgrModel struct {
	cfg        *config.Config
	cfgPath    string
	mode       skillMgrMode
	cursor     int
	editCursor int
	installed  []skills.Definition
	// fields are the open skill's schema-driven settings, edited between the
	// Enabled and Save rows. They are written to the config only on Save.
	fields  []skillSettingField
	message string
	err     string
}

func newSkillMgrModel(cfg *config.Config, cfgPath string) skillMgrModel {
	return skillMgrModel{
		cfg:     cfg,
		cfgPath: cfgPath,
	}
}

// listInstalledSkills lists the skills shown in the manager; tests replace it.
var listInstalledSkills = skills.ListInstalled

func (m *skillMgrModel) refreshInstalled() {
	list, err := listInstalledSkills(m.cfg)
	if err != nil {
		m.err = err.Error()
		return
	}
	m.installed = list
	if last := m.rowCount() - 1; m.cursor > last {
		m.cursor = last
	}
}

// codingSkillToggles are the rows after the installed skills in the list:
// the upkeep settings for the skills Aviary ships, matching System → Skills →
// Coding skills in the web UI.
var codingSkillToggles = []struct {
	label string
	help  string
}{
	{label: "Keep them current", help: "Update skills whenever Aviary updates"},
	{label: "Install for new CLIs", help: "Install for any CLI provider set up later"},
}

// rowCount is the number of selectable rows in the list: every installed
// skill followed by the coding skill toggles.
func (m skillMgrModel) rowCount() int {
	return len(m.installed) + len(codingSkillToggles)
}

// codingSkillToggleValue reports the effective value of toggle i.
func (m skillMgrModel) codingSkillToggleValue(i int) bool {
	if i == 0 {
		return config.EffectiveCodingSkillsAutoUpdate(m.cfg)
	}
	return config.EffectiveCodingSkillsInstallNewCLIs(m.cfg)
}

// toggleCodingSkill flips coding skill toggle i and saves the config.
func (m skillMgrModel) toggleCodingSkill(i int) (tea.Model, tea.Cmd) {
	v := !m.codingSkillToggleValue(i)
	if m.cfg.CodingSkills == nil {
		m.cfg.CodingSkills = &config.CodingSkillsConfig{}
	}
	if i == 0 {
		m.cfg.CodingSkills.AutoUpdate = &v
	} else {
		m.cfg.CodingSkills.InstallNewCLIs = &v
	}
	if err := config.Save(m.cfgPath, m.cfg); err != nil {
		m.err = err.Error()
		m.message = ""
		return m, nil
	}
	m.err = ""
	m.message = fmt.Sprintf("Saved %s: %s.", codingSkillToggles[i].label, onOff(v))
	return m, nil
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

func (m skillMgrModel) Init() tea.Cmd {
	return nil
}

func (m skillMgrModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch m.mode {
		case skillModeList:
			return m.updateList(msg)
		case skillModeEdit:
			return m.updateEdit(msg)
		}
	}
	return m, nil
}

func (m skillMgrModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit
	case "up", "k", "shift+tab":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j", "tab":
		if m.cursor < m.rowCount()-1 {
			m.cursor++
		}
	case "enter", " ":
		if m.cursor >= len(m.installed) {
			return m.toggleCodingSkill(m.cursor - len(m.installed))
		}
		m.editCursor = 0
		m.loadSettingFields()
		m.mode = skillModeEdit
	}
	return m, nil
}

// saveRow is the edit cursor position of the Save row, after Enabled and
// one row per settings field.
func (m skillMgrModel) saveRow() int {
	return len(m.fields) + 1
}

func (m skillMgrModel) updateEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	field := m.settingFieldIndex()
	key := msg.String()
	// On a settings field, letters and spaces are typed into the input
	// rather than used as navigation or toggle keys.
	if field >= 0 && (key == "k" || key == "j" || key == " ") {
		key = ""
	}
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		// Back discards unsaved settings edits.
		m.fields = nil
		m.mode = skillModeList
		return m, nil
	case "up", "k", "shift+tab":
		if m.editCursor > 0 {
			m.editCursor--
		}
		m.focusSettingField()
		return m, nil
	case "down", "j", "tab":
		if m.editCursor < m.saveRow() {
			m.editCursor++
		}
		m.focusSettingField()
		return m, nil
	case "enter", " ":
		switch {
		case m.editCursor == 0:
			return m.toggleEnabled()
		case field >= 0:
			// Enter on a field moves to the next row, as in a form.
			m.editCursor++
			m.focusSettingField()
			return m, nil
		default:
			m.applySettings()
			return m.saveCurrent()
		}
	}
	if field < 0 {
		return m, nil
	}
	m.fields = slices.Clone(m.fields)
	var cmd tea.Cmd
	m.fields[field].input, cmd = m.fields[field].input.Update(msg)
	return m, cmd
}

func (m skillMgrModel) currentSkillName() string {
	if m.cursor < 0 || m.cursor >= len(m.installed) {
		return ""
	}
	return m.installed[m.cursor].Name
}

func (m skillMgrModel) toggleEnabled() (tea.Model, tea.Cmd) {
	name := m.currentSkillName()
	if name == "" {
		return m, nil
	}
	if m.cfg.Skills == nil {
		m.cfg.Skills = map[string]config.SkillConfig{}
	}
	sk := m.cfg.Skills[name]
	sk.Enabled = !sk.Enabled
	m.cfg.Skills[name] = sk
	return m.saveCurrent()
}

func (m skillMgrModel) saveCurrent() (tea.Model, tea.Cmd) {
	name := m.currentSkillName()
	if name == "" {
		return m, nil
	}
	if m.cfg.Skills == nil {
		m.cfg.Skills = map[string]config.SkillConfig{}
	}
	sk := m.cfg.Skills[name]
	m.cfg.Skills[name] = sk
	if err := config.Save(m.cfgPath, m.cfg); err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.message = fmt.Sprintf("Saved %s.", name)
	m.err = ""
	m.refreshInstalled()
	return m, nil
}

func (m skillMgrModel) View() string {
	var b strings.Builder
	b.WriteString(tuiTitleStyle.Render("Skills"))
	b.WriteString("\n")
	b.WriteString(tuiDimStyle.Render("Enable installed skills and edit their settings."))
	b.WriteString("\n\n")
	switch m.mode {
	case skillModeList:
		b.WriteString(m.viewList())
	case skillModeEdit:
		b.WriteString(m.viewEdit())
	}
	if m.err != "" {
		b.WriteString("\n\n" + tuiErrorStyle.Render(m.err))
	}
	if m.message != "" {
		b.WriteString("\n\n" + tuiSuccessStyle.Render(m.message))
	}
	help := "Enter edit/select · Tab/↑/↓ navigate · Esc/q quit"
	if m.mode == skillModeEdit {
		help = "Enter toggle/save · Tab/↑/↓ navigate · Esc back"
		if len(m.fields) > 0 {
			help = "Enter on Enabled toggles · type to edit settings · Enter on Save saves · Tab/↑/↓ navigate · Esc back (discards unsaved edits)"
		}
	}
	b.WriteString("\n\n" + tuiHelpStyle.Render(help))
	return b.String()
}

func (m skillMgrModel) viewList() string {
	var b strings.Builder
	if len(m.installed) == 0 {
		b.WriteString(tuiDimStyle.Render("No installed skills found.") + "\n")
	}
	for i, sk := range m.installed {
		status := tuiDimStyle.Render("disabled")
		if sk.Enabled {
			status = tuiSuccessStyle.Render("enabled")
		}
		line := fmt.Sprintf("%s %-18s  %s  %s", tuiCursor(i == m.cursor), sk.Name, status, tuiDimStyle.Render(sk.Source))
		if i == m.cursor {
			line = tuiSelectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
		if sk.Description != "" {
			b.WriteString("  " + tuiDimStyle.Render(sk.Description) + "\n")
		}
		if sk.Error != "" {
			b.WriteString("  " + tuiErrorStyle.Render("Error: "+sk.Error) + "\n")
		}
	}
	b.WriteString("\n" + tuiLabelStyle.Render("Coding skills") + "\n")
	for i, t := range codingSkillToggles {
		row := len(m.installed) + i
		line := fmt.Sprintf("%s %-20s  %s", tuiCursor(row == m.cursor), t.label, skillBoolLabel(m.codingSkillToggleValue(i)))
		if row == m.cursor {
			line = tuiSelectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
		b.WriteString("  " + tuiDimStyle.Render(t.help) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m skillMgrModel) viewEdit() string {
	name := m.currentSkillName()
	if name == "" {
		return tuiDimStyle.Render("No installed skills found.")
	}
	sk := m.cfg.Skills[name]
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Edit Skill: " + name))
	b.WriteString("\n\n")
	row := func(i int, text string) {
		line := fmt.Sprintf("%s %s", tuiCursor(i == m.editCursor), text)
		if i == m.editCursor {
			line = tuiSelectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	row(0, fmt.Sprintf("Enabled          %s", skillBoolLabel(sk.Enabled)))
	for i, f := range m.fields {
		row(i+1, f.label)
		b.WriteString("    " + f.input.View() + "\n")
		if f.help != "" {
			b.WriteString("    " + tuiDimStyle.Render(f.help) + "\n")
		}
	}
	row(m.saveRow(), "Save")
	return strings.TrimRight(b.String(), "\n")
}

func skillBoolLabel(v bool) string {
	if v {
		return tuiSuccessStyle.Render("enabled")
	}
	return tuiDimStyle.Render("disabled")
}

// skillMgrProgramOptions returns the Bubble Tea options for the skill manager.
// Tests replace it to run the manager without a terminal.
var skillMgrProgramOptions = func() []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithAltScreen()}
}

func runSkillMgr(cfg *config.Config, cfgPath string) error {
	// Load the list before the program starts: Init has a value receiver, so
	// anything it sets on the model is discarded.
	m := newSkillMgrModel(cfg, cfgPath)
	m.refreshInstalled()
	p := tea.NewProgram(m, skillMgrProgramOptions()...)
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}
