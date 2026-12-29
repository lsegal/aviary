package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/config"
)

// Keys of the Code Loop form's fields, in display order.
const (
	projKeyConcurrency    = "concurrency"
	projKeyDelivery       = "delivery"
	projKeyMode           = "mode"
	projKeyFinishedTTL    = "finished_ttl"
	projKeyCommenters     = "allowed_commenters"
	projKeyBrowserVision  = "browser_vision"
	projKeyBrowserVisible = "browser_visible"
	projKeyMerge          = "merge"
	projKeyChangelog      = "changelog"
	projKeyApprovalMode   = "approval_mode"
	projKeyModel          = "model"
	projKeyModelBalance   = "model_balance"
	projKeyFallbacks      = "fallbacks"
	projKeyFilter         = "filter"
	projKeyAllIssues      = "all_issues"
	projKeyInterval       = "interval"
	projKeyReadyState     = "ready_state"
	projKeyUnblock        = "unblock_interval"
	projKeyTempDirs       = "temp_dirs"
)

var (
	projectsDeliveryChoices = []config.Choice{
		{Value: config.DefaultProjectsDelivery, Label: "browser (Aviary's browser, signed in as you)"},
		{Value: "poll", Label: "poll (gh)"},
		{Value: "webhook", Label: "webhook (ngrok tunnel)"},
	}
	projectsModeChoices = []config.Choice{
		{Value: config.ProjectModeWatch, Label: "watch"},
		{Value: config.ProjectModeManual, Label: "manual"},
	}
	projectsModelBalanceChoices = []config.Choice{
		{Value: config.ModelBalanceRoundRobin, Label: config.ModelBalanceRoundRobin},
		{Value: config.ModelBalanceRandom, Label: config.ModelBalanceRandom},
	}
	projectsApprovalChoices = []config.Choice{
		{Value: "", Label: "same as the general approval mode"},
		{Value: string(clidefs.ApprovalReadOnly), Label: string(clidefs.ApprovalReadOnly)},
		{Value: string(clidefs.ApprovalAuto), Label: string(clidefs.ApprovalAuto)},
		{Value: string(clidefs.ApprovalFull), Label: string(clidefs.ApprovalFull)},
	}
)

// projectsFormModel edits the shared top-level projects: section, the Code
// Loop settings of every project of every agent. Like the web UI's System →
// Projects page it writes only values that differ from the defaults.
type projectsFormModel struct {
	fields  []simpleFormField
	cursor  int
	cfg     *config.Config
	cfgPath string
	width   int
	saved   bool
	err     string
}

func newProjectsFormModel(cfg *config.Config, cfgPath string) projectsFormModel {
	p := cfg.Projects
	approval := string(p.ApprovalMode)
	if approval == "" && p.Yolo {
		approval = string(clidefs.ApprovalFull)
	}
	text := func(key, label, desc, placeholder, value string) simpleFormField {
		return simpleFormField{path: key, label: label, desc: desc, input: newInput(placeholder, value)}
	}
	toggle := func(key, label, desc string, on bool) simpleFormField {
		return simpleFormField{path: key, label: label, desc: desc, isBool: true, value: on}
	}
	choice := func(key, label, desc string, choices []config.Choice, value string) simpleFormField {
		index := max(0, slices.IndexFunc(choices, func(c config.Choice) bool { return c.Value == value }))
		return simpleFormField{path: key, label: label, desc: desc, choices: choices, choice: index}
	}
	fields := []simpleFormField{
		text(projKeyConcurrency, "Concurrency", "Jobs that run at once across every project", strconv.Itoa(config.DefaultProjectsConcurrency), intString(p.Concurrency)),
		choice(projKeyDelivery, "Delivery", "How GitHub changes arrive", projectsDeliveryChoices, p.EffectiveDelivery()),
		choice(projKeyMode, "Default mode", "Mode of every project without its own", projectsModeChoices, strings.ToLower(strings.TrimSpace(p.Mode))),
		text(projKeyFinishedTTL, "Keep finished jobs", "Duration such as 14d or 2w; 0 keeps them until cleared", "2w", p.FinishedTTL),
		text(projKeyCommenters, "Allowed commenters", "GitHub logins whose comments steer jobs", "Only you (the signed-in gh user)", strings.Join(p.AllowedCommenters, ", ")),
		toggle(projKeyBrowserVision, "Browser vision", "Browser delivery only: read unrecognized pages from capped screenshots", p.BrowserVision),
		toggle(projKeyBrowserVisible, "Browser visible", "Browser delivery only: show the browser, for debugging", p.BrowserVisible),
		toggle(projKeyMerge, "Merge PRs", "Merge pull requests when CI passes", !p.NoMerge),
		toggle(projKeyChangelog, "Changelog", "Add a changelog entry to each pull request", !p.NoChangelog),
		choice(projKeyApprovalMode, "Approval mode", "Approval-mode override for the CLI runs Code Loop launches", projectsApprovalChoices, approval),
		text(projKeyModel, "Job model", "CLI provider model jobs run on in place of the owning agent's; several separated by commas are balanced across new jobs", "Each project's agent's model", p.Model.String()),
		choice(projKeyModelBalance, "Model balance", "How a job model list is balanced across new jobs", projectsModelBalanceChoices, config.EffectiveModelBalance(p.ModelBalance)),
		text(projKeyFallbacks, "Job fallbacks", "Comma-separated; applies only with a job model", "model-a, model-b", strings.Join(p.Fallbacks, ", ")),
		text(projKeyFilter, "Issue filter", "GitHub issue search filter", config.DefaultProjectsFilter, config.JoinFilter(p.Filter)),
		toggle(projKeyAllIssues, "All issues", "Every ready issue, not just filtered ones", p.AllIssues),
		text(projKeyInterval, "Poll interval", "Time between GitHub polls", "20s with browser delivery, else 30s", p.Interval),
		text(projKeyReadyState, "Ready state", "Board status that marks an item ready", "Auto-detect Todo or Ready", p.ReadyState),
		text(projKeyUnblock, "Unblock interval", "How often the stuck-job watchdog runs; 0 turns it off", "15m", p.UnblockInterval),
		text(projKeyTempDirs, "Clone directories", "Comma-separated absolute directories new clones go in", "System temp directory", strings.Join(p.TempDirs, ", ")),
	}
	fields[0].input.Focus()
	return projectsFormModel{fields: fields, cfg: cfg, cfgPath: cfgPath}
}

func (m projectsFormModel) Init() tea.Cmd { return textinput.Blink }

func (m projectsFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		for i := range m.fields {
			m.fields[i].input.Width = clampInputWidth(m.width)
		}
		return m, nil
	case savedMsg:
		m.saved, m.err = true, ""
		return m, nil
	case errMsg:
		m.saved, m.err = false, string(msg)
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	return m.updateInput(msg)
}

func (m projectsFormModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	field := &m.fields[m.cursor]
	key := msg.String()
	// Letters navigate and quit only outside text fields, where they type.
	if !field.isInput() {
		switch key {
		case "q":
			key = "esc"
		case "k":
			key = "up"
		case "j":
			key = "down"
		}
	}
	switch key {
	case "ctrl+c", "esc":
		return m, tea.Quit
	case "up", "shift+tab":
		m.moveCursor(-1)
		return m, nil
	case "down", "tab":
		m.moveCursor(1)
		return m, nil
	case "ctrl+s":
		return m, m.saveCmd()
	case "enter":
		if m.cursor == len(m.fields)-1 {
			return m, m.saveCmd()
		}
		m.moveCursor(1)
		return m, nil
	}
	switch {
	case field.isBool && key == " ":
		field.value = !field.value
		return m, nil
	case len(field.choices) > 0 && (key == " " || key == "right" || key == "l"):
		field.cycleChoice(1)
		return m, nil
	case len(field.choices) > 0 && (key == "left" || key == "h"):
		field.cycleChoice(-1)
		return m, nil
	}
	return m.updateInput(msg)
}

func (m projectsFormModel) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.fields[m.cursor].isInput() {
		return m, nil
	}
	var cmd tea.Cmd
	m.fields[m.cursor].input, cmd = m.fields[m.cursor].input.Update(msg)
	return m, cmd
}

// moveCursor moves the cursor by delta within the fields, moving the input
// focus with it.
func (m *projectsFormModel) moveCursor(delta int) {
	next := m.cursor + delta
	if next < 0 || next >= len(m.fields) {
		return
	}
	m.fields[m.cursor].input.Blur()
	m.cursor = next
	if m.fields[m.cursor].isInput() {
		m.fields[m.cursor].input.Focus()
	}
}

// values returns every field's value by key: text as typed, toggles as
// "true" or "false", and choices as the selected value.
func (m projectsFormModel) values() map[string]string {
	out := make(map[string]string, len(m.fields))
	for _, f := range m.fields {
		switch {
		case f.isBool:
			out[f.path] = strconv.FormatBool(f.value)
		case len(f.choices) > 0:
			out[f.path] = f.choices[f.choice].Value
		default:
			out[f.path] = strings.TrimSpace(f.input.Value())
		}
	}
	return out
}

func (m projectsFormModel) saveCmd() tea.Cmd {
	cfg, cfgPath, values := m.cfg, m.cfgPath, m.values()
	return func() tea.Msg {
		next, err := applyProjectsForm(cfg.Projects, values)
		if err != nil {
			return errMsg(err.Error())
		}
		// Check a copy so a refused save leaves cfg as it was. Problems the
		// config already had before the edit do not block it, as in the
		// schema forms.
		updated := *cfg
		updated.Projects = next
		if msg := concurrencyReserveError(cfg, &updated); msg != "" {
			return errMsg(msg)
		}
		if msg := newConfigError(config.Validate(cfg, nil), config.Validate(&updated, nil)); msg != "" {
			return errMsg(msg)
		}
		*cfg = updated
		if err := config.Save(cfgPath, cfg); err != nil {
			return errMsg(err.Error())
		}
		return savedMsg{}
	}
}

// concurrencyReserveError refuses a shared concurrency in next that is below
// the projects' total reserved slots, in the web UI's words. A concurrency
// left as it was is not refused, so a conflict the config already had does
// not block an unrelated save.
func concurrencyReserveError(prev, next *config.Config) string {
	limit := next.Projects.EffectiveConcurrency()
	if limit == prev.Projects.EffectiveConcurrency() {
		return ""
	}
	if reserved := reservedSlots(next.Agents, nil); reserved > limit {
		return fmt.Sprintf("Jobs at once can't be %d: projects reserve %d slots in total. Lower their Reserved slots first.", limit, reserved)
	}
	return ""
}

// applyProjectsForm returns p with the Code Loop form's values applied,
// keeping only values that differ from the defaults, as the web UI's
// withSettings does. Settings the form does not edit, such as webhook and
// chat_model, are kept as they are.
func applyProjectsForm(p config.ProjectsConfig, v map[string]string) (config.ProjectsConfig, error) {
	concurrency := 0
	if s := v[projKeyConcurrency]; s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return p, fmt.Errorf("concurrency must be a whole number of at least 1, got %q", s)
		}
		if n != config.DefaultProjectsConcurrency {
			concurrency = n
		}
	}
	p.Concurrency = concurrency

	p.Delivery = nonDefault(v[projKeyDelivery], config.DefaultProjectsDelivery)
	browser := p.EffectiveDelivery() == config.DefaultProjectsDelivery
	// The browser-only switches mean nothing for the API-backed modes.
	p.BrowserVision = browser && v[projKeyBrowserVision] == "true"
	p.BrowserVisible = browser && v[projKeyBrowserVisible] == "true"
	p.Mode = nonDefault(v[projKeyMode], config.ProjectModeWatch)

	p.FinishedTTL = v[projKeyFinishedTTL]
	if p.FinishedTTL != "" {
		if _, err := config.ParseFinishedTTL(p.FinishedTTL); err != nil {
			return p, err
		}
	}
	p.AllowedCommenters = parseLogins(v[projKeyCommenters])
	p.NoMerge = v[projKeyMerge] != "true"
	p.NoChangelog = v[projKeyChangelog] != "true"
	// The approval mode replaces yolo, as the web UI folds it in on save.
	p.ApprovalMode, p.Yolo = clidefs.ApprovalMode(v[projKeyApprovalMode]), false

	// Fallbacks apply only with a model, as projects.fallbacks does.
	model, err := config.ParseModelList(v[projKeyModel])
	if err != nil {
		return p, fmt.Errorf("job model: %w", err)
	}
	p.Model = model
	p.ModelBalance = nonDefault(v[projKeyModelBalance], config.ModelBalanceRoundRobin)
	p.Fallbacks = nil
	if !p.Model.Empty() {
		p.Fallbacks = splitCSV(v[projKeyFallbacks])
	}

	p.Filter = nil
	if filter := config.JoinFilter([]string{v[projKeyFilter]}); filter != "" && filter != config.DefaultProjectsFilter {
		p.Filter = []string{filter}
	}
	p.AllIssues = v[projKeyAllIssues] == "true"

	interval, err := projectsInterval(v[projKeyInterval], p.EffectiveDelivery())
	if err != nil {
		return p, err
	}
	p.Interval = interval
	p.ReadyState = v[projKeyReadyState]
	p.UnblockInterval = v[projKeyUnblock]
	if p.UnblockInterval != "" {
		if d, err := time.ParseDuration(p.UnblockInterval); err != nil || d < 0 {
			return p, fmt.Errorf("invalid unblock interval %q; use a duration such as 15m, or 0 to turn it off", p.UnblockInterval)
		}
	}
	p.TempDirs = splitCSV(v[projKeyTempDirs])
	return p, nil
}

// projectsInterval checks a poll interval, returning it empty when it is
// unset or the delivery mode's default.
func projectsInterval(value, delivery string) (string, error) {
	if value == "" {
		return "", nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return "", fmt.Errorf("invalid poll interval %q; use a duration such as 30s", value)
	}
	def := config.DefaultProjectsInterval
	if delivery == config.DefaultProjectsDelivery {
		def = config.DefaultProjectsBrowserInterval
	}
	if d == def {
		return "", nil
	}
	return value, nil
}

// nonDefault returns value, or empty when it is the default.
func nonDefault(value, def string) string {
	if strings.EqualFold(value, def) {
		return ""
	}
	return value
}

// parseLogins splits a comma- or space-separated list of GitHub logins,
// dropping leading @ signs.
func parseLogins(value string) []string {
	var out []string
	for _, login := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		if login = strings.TrimPrefix(strings.TrimSpace(login), "@"); login != "" {
			out = append(out, login)
		}
	}
	return out
}

func (m projectsFormModel) View() string {
	var b strings.Builder
	b.WriteString(tuiTitleStyle.Render("Code Loop Settings") + "\n")
	b.WriteString(tuiDimStyle.Render("One set for every project of every agent. Only values that differ from defaults are saved.") + "\n")
	b.WriteString(tuiSectionStyle.Render(strings.Repeat("─", maxInt(24, minInt(72, widthOrDefault(m.width)-2)))))
	b.WriteString("\n")
	b.WriteString(renderSimpleFields(m.fields, m.cursor))
	if m.saved {
		b.WriteString("\n" + tuiSuccessStyle.Render("Saved."))
	}
	if m.err != "" {
		b.WriteString("\n" + tuiErrorStyle.Render(m.err))
	}
	b.WriteString("\n\n" + tuiHelpStyle.Render("Tab/↑/↓ navigate · Space toggle · ←/→ choose · Ctrl+S save · Esc quit"))
	return b.String()
}

func runProjectsForm(cfg *config.Config, cfgPath string) error {
	return runFormProgram(newProjectsFormModel(cfg, cfgPath))
}

// configureProjectsSummary describes the Code Loop settings for the
// configure menu.
func configureProjectsSummary(cfg *config.Config) string {
	count := 0
	for _, agent := range cfg.Agents {
		count += len(agent.Projects)
	}
	projects := fmt.Sprintf("%d projects", count)
	if count == 1 {
		projects = "1 project"
	}
	return fmt.Sprintf("%s · %s delivery · concurrency %d", projects, cfg.Projects.EffectiveDelivery(), cfg.Projects.EffectiveConcurrency())
}
