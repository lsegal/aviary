package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
)

// The agent editor's Projects list edits the agent's projects: entries, the
// projects it owns, as the web UI's Agent → Projects page does.

// Project editor fields, in display order.
const (
	projFieldIdxTarget = iota
	projFieldIdxFilter
	projFieldIdxMode
	projFieldIdxFinishedTTL
	projFieldIdxConcurrency
	projFieldIdxReserve
	projFieldIdxReportsAgent
	projFieldIdxReportsTargets
	projFieldIdxReportsEvents
	projFieldIdxModels // first of the job model rows, projectModelRows
)

// projFieldIdxModelBalance, projFieldIdxSave and projFieldIdxBack follow the
// job model rows.
var (
	projFieldIdxModelBalance = projFieldIdxModels + len(projectModelRows())
	projFieldIdxSave         = projFieldIdxModelBalance + 1
	projFieldIdxBack         = projFieldIdxSave + 1
)

// projectModeChoices are the values the Mode field cycles through; empty
// follows the shared mode.
var projectModeChoices = []string{"", config.ProjectModeWatch, config.ProjectModeManual}

func (m agentMgrModel) projectFieldLabels() []string {
	labels := []string{"Target", "Issue filter", "Mode", "Keep finished", "Max running jobs", "Reserved slots", "Reports agent", "Reports targets", "Reports events"}
	for _, row := range projectModelRows() {
		labels = append(labels, row.label())
	}
	return append(labels, "Model balance", "Save", "Back")
}

func (m agentMgrModel) projectFieldValues() []string {
	reports := m.project.Reports
	if reports == nil {
		reports = &config.ProjectReportsConfig{}
	}
	events := strings.Join(reports.Events, ", ")
	if events == "" && reports.Enabled() {
		events = "all"
	}
	values := []string{
		m.project.Target,
		fallback(strings.Join(m.project.Filter, " "), "shared filter"),
		fallback(m.project.Mode, "shared mode"),
		fallback(m.project.FinishedTTL, "shared value"),
		fallback(projectConcurrencyText(m.project.Concurrency), "shared limit"),
		fallback(projectConcurrencyText(m.project.Reserve), "none"),
		reports.Agent,
		strings.Join(reports.Targets, ", "),
		events,
	}
	for _, row := range projectModelRows() {
		values = append(values, m.displayModelRow(row))
	}
	return append(values, fallback(m.project.ModelBalance, config.ModelBalanceRoundRobin), "save", "back")
}

func (m agentMgrModel) updateProjects(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = agentModeEditMenu
	case "up", "k":
		if m.projectIdx > 0 {
			m.projectIdx--
		}
	case "down", "j":
		if m.projectIdx < len(m.draft.Projects)-1 {
			m.projectIdx++
		}
	case "n":
		m.project = config.ProjectConfig{}
		m.fieldCursor = 0
		m.projectIdx = len(m.draft.Projects)
		m.err = ""
		m.mode = agentModeProjectEdit
	case "d", "delete":
		if len(m.draft.Projects) == 0 {
			return m, nil
		}
		m.draft.Projects = slices.Delete(slices.Clone(m.draft.Projects), m.projectIdx, m.projectIdx+1)
		if m.projectIdx > 0 && m.projectIdx >= len(m.draft.Projects) {
			m.projectIdx--
		}
	case "enter", " ":
		if len(m.draft.Projects) == 0 {
			return m, nil
		}
		// Copy the reports so edits never reach the saved config before Save.
		m.project = m.draft.Projects[m.projectIdx]
		if r := m.project.Reports; r != nil {
			m.project.Reports = &config.ProjectReportsConfig{Agent: r.Agent, Targets: slices.Clone(r.Targets), Events: slices.Clone(r.Events)}
		}
		m.project.Filter = slices.Clone(m.project.Filter)
		cloneProjectModels(&m.project)
		m.fieldCursor = 0
		m.err = ""
		m.mode = agentModeProjectEdit
	}
	return m, nil
}

func (m agentMgrModel) updateProjectEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.updateFieldEditor(msg, agentModeProjects, len(m.projectFieldLabels()), agentMgrModel.activateProjectField)
}

func (m agentMgrModel) activateProjectField() (tea.Model, tea.Cmd) {
	reports := m.project.Reports
	if reports == nil {
		reports = &config.ProjectReportsConfig{}
	}
	if i := m.fieldCursor - projFieldIdxModels; i >= 0 && i < len(projectModelRows()) {
		row := projectModelRows()[i]
		return m.openTextEditor(row.target(), row.value(m.project), m.modelRowHint(row))
	}
	switch m.fieldCursor {
	case projFieldIdxTarget:
		return m.openTextEditor(projFieldTarget, m.project.Target, "owner/repo or project board URL")
	case projFieldIdxFilter:
		return m.openTextEditor(projFieldFilter, strings.Join(m.project.Filter, " "), "empty uses the shared filter")
	case projFieldIdxMode:
		next := (slices.Index(projectModeChoices, m.project.Mode) + 1) % len(projectModeChoices)
		m.project.Mode = projectModeChoices[next]
	case projFieldIdxFinishedTTL:
		return m.openTextEditor(projFieldFinishedTTL, m.project.FinishedTTL, "empty uses the shared value; 14d, 2w, 0")
	case projFieldIdxConcurrency:
		return m.openTextEditor(projFieldConcurrency, projectConcurrencyText(m.project.Concurrency), "most of its jobs (fix, merge, discuss, scheduled) running at once, under the shared concurrency; empty uses the shared limit")
	case projFieldIdxReserve:
		return m.openTextEditor(projFieldReserve, projectConcurrencyText(m.project.Reserve), "shared slots kept for this project alone, so it starts work while other projects fill the rest; empty reserves none")
	case projFieldIdxReportsAgent:
		return m.openTextEditor(projFieldReportsAgent, reports.Agent, "agent whose channels send reports")
	case projFieldIdxReportsTargets:
		return m.openTextEditor(projFieldReportsTargets, strings.Join(reports.Targets, ", "), "channel:<name>, session:<name>")
	case projFieldIdxReportsEvents:
		return m.openTextEditor(projFieldReportsEvents, strings.Join(reports.Events, ", "), "empty reports "+strings.Join(config.ProjectReportEvents, ", "))
	case projFieldIdxModelBalance:
		return m.openTextEditor(projFieldModelBalance, m.project.ModelBalance, "round_robin (default) or random; how a job model list is balanced across new jobs")
	case projFieldIdxSave:
		return m.saveEditedProject()
	case projFieldIdxBack:
		m.err = ""
		m.mode = agentModeProjects
	}
	return m, nil
}

// applyProjectTextEdit stores value into the project draft field targeted by
// the text editor. It reports whether the target was a project field.
func (m *agentMgrModel) applyProjectTextEdit(value string) bool {
	reports := func() *config.ProjectReportsConfig {
		if m.project.Reports == nil {
			m.project.Reports = &config.ProjectReportsConfig{}
		}
		return m.project.Reports
	}
	switch m.textTarget {
	case projFieldTarget:
		m.project.Target = value
	case projFieldFilter:
		m.project.Filter = nil
		if filter := config.JoinFilter([]string{value}); filter != "" {
			m.project.Filter = []string{filter}
		}
	case projFieldFinishedTTL:
		m.project.FinishedTTL = value
	case projFieldConcurrency:
		limit, err := parseProjectConcurrency(value, m.project.Reserve)
		if err != nil {
			m.err = err.Error()
			return true
		}
		m.project.Concurrency = limit
	case projFieldReserve:
		reserve, err := parseProjectReserve(value, m.project.Concurrency, m.otherReservedSlots(), m.cfg.Projects.EffectiveConcurrency())
		if err != nil {
			m.err = err.Error()
			return true
		}
		m.project.Reserve = reserve
	case projFieldModelBalance:
		m.project.ModelBalance = value
	case projFieldReportsAgent:
		reports().Agent = value
	case projFieldReportsTargets:
		reports().Targets = splitCSV(value)
	case projFieldReportsEvents:
		events := splitCSV(strings.ToLower(value))
		reports().Events = events
	default:
		return m.applyProjectModelEdit(value)
	}
	return true
}

// saveEditedProject checks the project draft and stores it in the agent
// draft. Reports are dropped when nothing is set, and an event list naming
// every event is stored as no list, as the web UI does.
func (m agentMgrModel) saveEditedProject() (tea.Model, tea.Cmd) {
	project := m.project
	project.Target = strings.TrimSpace(project.Target)
	if project.Target == "" {
		m.err = "A project needs a target"
		return m, nil
	}
	key, err := core.TargetKey(project.Target)
	if err != nil {
		m.err = fmt.Sprintf("%q: %v", project.Target, err)
		return m, nil
	}
	for i, other := range m.draft.Projects {
		if i != m.projectIdx && sameTargetKey(other.Target, key) {
			m.err = fmt.Sprintf("%s is already one of this agent's projects", project.Target)
			return m, nil
		}
	}
	for i, agent := range m.cfg.Agents {
		if !m.isNew && i == m.editIdx {
			continue
		}
		for _, other := range agent.Projects {
			if sameTargetKey(other.Target, key) {
				m.err = fmt.Sprintf("%s is already owned by agent %q; a project belongs to exactly one agent", project.Target, agent.Name)
				return m, nil
			}
		}
	}
	if project.Mode, err = config.NormalizeProjectModeOverride(project.Mode); err != nil {
		m.err = err.Error()
		return m, nil
	}
	if project.FinishedTTL, err = config.NormalizeFinishedTTLOverride(project.FinishedTTL); err != nil {
		m.err = err.Error()
		return m, nil
	}
	if project.ModelBalance, err = config.NormalizeModelBalance(project.ModelBalance); err != nil {
		m.err = err.Error()
		return m, nil
	}
	// round_robin is the default, so it is stored as no key.
	project.ModelBalance = nonDefault(project.ModelBalance, config.ModelBalanceRoundRobin)
	project.Fallbacks, project.MergeFallbacks, project.DiscussFallbacks = slices.Clone(project.Fallbacks), slices.Clone(project.MergeFallbacks), slices.Clone(project.DiscussFallbacks)
	if err = m.checkedProjectModels(&project); err != nil {
		m.err = err.Error()
		return m, nil
	}
	if project.Reports, err = m.checkedReports(project.Reports); err != nil {
		m.err = err.Error()
		return m, nil
	}
	projects := slices.Clone(m.draft.Projects)
	if m.projectIdx >= 0 && m.projectIdx < len(projects) {
		projects[m.projectIdx] = project
	} else {
		projects = append(projects, project)
		m.projectIdx = len(projects) - 1
	}
	m.draft.Projects = projects
	m.project = project
	m.err = ""
	m.mode = agentModeProjects
	return m, nil
}

// sameTargetKey reports whether target names the project with key, however
// it is spelled. A target that cannot be parsed matches nothing.
func sameTargetKey(target, key string) bool {
	other, err := core.TargetKey(target)
	return err == nil && other == key
}

// otherReservedSlots totals the reserved slots of every project except the
// one being edited, with the agent draft in place of the saved agent.
func (m agentMgrModel) otherReservedSlots() int {
	agents := slices.Clone(m.cfg.Agents)
	draft := m.draft
	if m.projectIdx >= 0 && m.projectIdx < len(draft.Projects) {
		draft.Projects = slices.Delete(slices.Clone(draft.Projects), m.projectIdx, m.projectIdx+1)
	}
	if !m.isNew && m.editIdx >= 0 && m.editIdx < len(agents) {
		agents[m.editIdx] = draft
	} else {
		agents = append(agents, draft)
	}
	skip := map[string]bool{}
	if key, err := core.TargetKey(m.project.Target); err == nil {
		skip[key] = true
	}
	return reservedSlots(agents, skip)
}

// reservedSlots totals the valid reserved slots of the agents' projects,
// counting each project once however its target is spelled, and leaving out
// the projects whose keys are in skip.
func reservedSlots(agents []config.AgentConfig, skip map[string]bool) int {
	seen := map[string]bool{}
	total := 0
	for _, agent := range agents {
		for _, project := range agent.Projects {
			if project.Reserve == nil || config.ValidateProjectReserve(project.Reserve, project.Concurrency) != nil {
				continue
			}
			key, err := core.TargetKey(project.Target)
			if err != nil {
				key = strings.TrimSpace(project.Target)
			}
			if key == "" || seen[key] || skip[key] {
				continue
			}
			seen[key] = true
			total += *project.Reserve
		}
	}
	return total
}

// checkedReports validates report settings against the config with the agent
// draft in place, so reports can go through the agent being edited. It
// returns nil when nothing is set.
func (m agentMgrModel) checkedReports(r *config.ProjectReportsConfig) (*config.ProjectReportsConfig, error) {
	if r == nil {
		return nil, nil
	}
	out := config.ProjectReportsConfig{Agent: strings.TrimSpace(r.Agent), Targets: splitCSV(strings.Join(r.Targets, ","))}
	for _, event := range r.Events {
		if event = strings.ToLower(strings.TrimSpace(event)); event != "" && !slices.Contains(out.Events, event) {
			out.Events = append(out.Events, event)
		}
	}
	if out.Agent == "" && len(out.Targets) == 0 && len(out.Events) == 0 {
		return nil, nil
	}
	cfg := *m.cfg
	cfg.Agents = slices.Clone(m.cfg.Agents)
	if !m.isNew && m.editIdx >= 0 && m.editIdx < len(cfg.Agents) {
		cfg.Agents[m.editIdx] = m.draft
	} else {
		cfg.Agents = append(cfg.Agents, m.draft)
	}
	if err := cfg.ValidateProjectReports(&out); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(config.ProjectReportEvents, func(e string) bool { return !slices.Contains(out.Events, e) }) {
		out.Events = nil
	}
	return &out, nil
}

func (m agentMgrModel) viewProjects() string {
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Projects") + "\n\n")
	if len(m.draft.Projects) == 0 {
		b.WriteString(tuiDimStyle.Render("No projects configured.") + "\n")
	} else {
		for i, project := range m.draft.Projects {
			label := fmtPadRight(project.Target, 32)
			desc := fallback(project.Mode, "shared mode")
			if project.Reports.Enabled() {
				desc += " · reports via " + project.Reports.Agent
			}
			if i == m.projectIdx {
				label = tuiSelectedStyle.Render(label)
				desc = tuiSelectedStyle.Render(desc)
			}
			b.WriteString(tuiCursor(i == m.projectIdx) + " " + label + "  " + desc + "\n")
		}
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit · n new · d delete · Esc back"))
	return b.String()
}

func (m agentMgrModel) viewProjectEditor() string {
	labels := m.projectFieldLabels()
	values := m.projectFieldValues()
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Project") + "\n\n")
	for i := range labels {
		label := fmtPadRight(labels[i], 18)
		value := values[i]
		if i == m.fieldCursor {
			label = tuiSelectedStyle.Render(label)
			value = tuiSelectedStyle.Render(value)
		}
		b.WriteString(tuiCursor(i == m.fieldCursor) + " " + label + "  " + value + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit/cycle · ↑/↓ navigate · Esc back"))
	return b.String()
}

// projectConcurrencyText renders a project's own concurrency, empty when it
// has none.
func projectConcurrencyText(limit *int) string {
	if limit == nil {
		return ""
	}
	return strconv.Itoa(*limit)
}

// parseProjectConcurrency reads a project's own concurrency: empty for none,
// else a whole number of at least 1 and at least the project's reserve.
func parseProjectConcurrency(value string, reserve *int) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("max running jobs must be a whole number of at least 1, got %q", value)
	}
	if err := config.ValidateProjectConcurrency(&limit); err != nil {
		return nil, err
	}
	if reserve != nil && limit < *reserve {
		return nil, fmt.Errorf("Max running jobs must be at least this project's Reserved slots (%d).", *reserve) //nolint:revive,staticcheck // matches the web UI's message
	}
	return &limit, nil
}

// parseProjectReserve reads a project's reserved slots: empty for none, else
// a whole number of at least 1, at most its own concurrency, and small
// enough that others, the other projects' reserved slots, plus it fit under
// the shared concurrency global.
func parseProjectReserve(value string, concurrency *int, others, global int) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	reserve, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("reserved slots must be a whole number of at least 1, got %q", value)
	}
	if err := config.ValidateProjectReserve(&reserve, concurrency); err != nil {
		return nil, err
	}
	if others+reserve > global {
		return nil, fmt.Errorf("Projects would reserve %d slots in total, above the shared Concurrency of %d.", others+reserve, global) //nolint:revive,staticcheck // matches the web UI's message
	}
	return &reserve, nil
}
