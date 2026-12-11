package cmd

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/schedule"
)

// taskField is one row of the task editor. A text field opens the text
// editor on the task setting named by key, which is the setting's YAML key;
// a toggle field flips a boolean in place; an action field saves or leaves
// the editor.
type taskField struct {
	label       string
	value       string
	key         string
	placeholder string
	toggle      func(*config.TaskConfig)
	action      func(agentMgrModel) (tea.Model, tea.Cmd)
}

// taskFields lists the task editor's rows: every task setting the web UI's
// task editor can change, then Save and Back.
func (m agentMgrModel) taskFields() []taskField {
	t := m.task
	contentLabel, contentPlaceholder := "Prompt", "task prompt"
	if taskTypeValue(t) == "script" {
		contentLabel, contentPlaceholder = "Script", "print('hello from lua')"
	}
	text := func(label, key, value, placeholder string) taskField {
		return taskField{label: label, key: key, value: value, placeholder: placeholder}
	}
	return []taskField{
		{label: "Enabled", value: boolLabel(config.BoolOr(t.Enabled, true)), toggle: toggleTaskEnabled},
		text("Name", "name", t.Name, "daily-report"),
		text("Type", "type", taskTypeValue(t), "prompt, script or project"),
		text("Trigger", "trigger", t.Trigger, "once, interval, daily, weekly, cron or message"),
		text("Schedule", "schedule", t.Schedule, "0 9 * * *"),
		text("Every", "every", t.Every, "30m"),
		text("At", "at", t.At, "09:00, 17:30"),
		text("Days", "days", t.Days, "mon,wed,fri"),
		text("Start at", "start_at", t.StartAt, "RFC3339 or YYYY-MM-DD HH:MM"),
		{label: "Run once", value: boolLabel(t.RunOnce), toggle: func(t *config.TaskConfig) { t.RunOnce = !t.RunOnce }},
		text("Timezone", "timezone", t.Timezone, "local, or an IANA zone such as America/New_York"),
		text("Overlap", "overlap", fallback(t.Overlap, schedule.OverlapQueue), "queue or skip"),
		text("Missed", "missed", fallback(t.Missed, schedule.MissedSkip), "skip or run_once"),
		text("Watch", "watch", t.Watch, "*.md"),
		text("Channel", "channel", t.Channel, "workflow channel name"),
		text("Entry", "entry", t.Entry, "conversation ID (empty watches all)"),
		text("Match", "match", t.Match, "*deploy* (empty matches all)"),
		text(contentLabel, "prompt", t.Prompt, contentPlaceholder),
		text("Model", "model", t.Model.String(), "provider/model, or several separated by commas to balance per run"),
		text("Model balance", "model_balance", t.ModelBalance, "round_robin or random"),
		text("Project", "project", t.Project, "watched Code Loop project"),
		{label: "Precompile", value: boolLabel(config.BoolOr(t.Precompile, false)), toggle: toggleTaskPrecompile},
		text("Notify on finish", "notify_on_finish", taskNotifyValue(t.NotifyOnFinish), "inherit, always or never"),
		text("Target", "target", t.Target, "notify, channel:<name> or session:<name>"),
		{label: "Save", value: "save", action: agentMgrModel.saveTaskDraft},
		{label: "Back", value: "back", action: func(m agentMgrModel) (tea.Model, tea.Cmd) {
			m.err = ""
			m.mode = agentModeTasks
			return m, nil
		}},
	}
}

func toggleTaskEnabled(t *config.TaskConfig) {
	if config.BoolOr(t.Enabled, true) {
		off := false
		t.Enabled = &off
	} else {
		t.Enabled = nil
	}
}

func toggleTaskPrecompile(t *config.TaskConfig) {
	if config.BoolOr(t.Precompile, false) {
		t.Precompile = nil
	} else {
		on := true
		t.Precompile = &on
	}
}

// taskNotifyValue shows a notify_on_finish setting, naming the empty
// default "inherit".
func taskNotifyValue(v string) string {
	if v == config.TaskNotifyInherit {
		return "inherit"
	}
	return v
}

func (m agentMgrModel) taskFieldLabels() []string {
	fields := m.taskFields()
	labels := make([]string, len(fields))
	for i, f := range fields {
		labels[i] = f.label
	}
	return labels
}

func (m agentMgrModel) updateTasks(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = agentModeEditMenu
	case "up", "k":
		if m.taskIdx > 0 {
			m.taskIdx--
		}
	case "down", "j":
		if m.taskIdx < len(m.draft.Tasks)-1 {
			m.taskIdx++
		}
	case "n":
		m.task = config.TaskConfig{Type: "prompt"}
		m.fieldCursor = 0
		m.taskIdx = len(m.draft.Tasks)
		m.mode = agentModeTaskEdit
	case "d", "delete":
		if len(m.draft.Tasks) == 0 {
			return m, nil
		}
		m.draft.Tasks = append(m.draft.Tasks[:m.taskIdx], m.draft.Tasks[m.taskIdx+1:]...)
		if m.taskIdx > 0 && m.taskIdx >= len(m.draft.Tasks) {
			m.taskIdx--
		}
	case "enter", " ":
		if len(m.draft.Tasks) == 0 {
			return m, nil
		}
		m.task = m.draft.Tasks[m.taskIdx]
		m.fieldCursor = 0
		m.mode = agentModeTaskEdit
	}
	return m, nil
}

func (m agentMgrModel) updateTaskEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.updateFieldEditor(msg, agentModeTasks, len(m.taskFields()), agentMgrModel.activateTaskField)
}

func (m agentMgrModel) activateTaskField() (tea.Model, tea.Cmd) {
	fields := m.taskFields()
	if m.fieldCursor < 0 || m.fieldCursor >= len(fields) {
		return m, nil
	}
	f := fields[m.fieldCursor]
	switch {
	case f.action != nil:
		return f.action(m)
	case f.toggle != nil:
		f.toggle(&m.task)
		return m, nil
	}
	m.taskKey = f.key
	return m.openTextEditor(taskFieldText, f.value, f.placeholder)
}

// applyTaskTextEdit stores value into the task draft setting the text editor
// was opened on, named by its YAML key.
func (m *agentMgrModel) applyTaskTextEdit(value string) {
	t := &m.task
	switch m.taskKey {
	case "name":
		t.Name = value
	case "type":
		switch strings.ToLower(value) {
		case "script", "project":
			t.Type = strings.ToLower(value)
		default:
			t.Type = "prompt"
		}
	case "trigger":
		t.Trigger = strings.ToLower(value)
	case "schedule":
		t.Schedule = value
	case "every":
		t.Every = value
	case "at":
		t.At = value
	case "days":
		t.Days = strings.ToLower(value)
	case "start_at":
		t.StartAt = value
	case "timezone":
		t.Timezone = value
	case "overlap":
		t.Overlap = defaultToEmpty(strings.ToLower(value), schedule.OverlapQueue)
	case "missed":
		t.Missed = defaultToEmpty(strings.ToLower(value), schedule.MissedSkip)
	case "watch":
		t.Watch = value
	case "channel":
		t.Channel = value
	case "entry":
		t.Entry = value
	case "match":
		t.Match = value
	case "prompt":
		t.Prompt = value
	case "model":
		t.Model = modelListValue(value)
	case "model_balance":
		t.ModelBalance = strings.ToLower(value)
	case "project":
		t.Project = value
	case "notify_on_finish":
		t.NotifyOnFinish = defaultToEmpty(strings.ToLower(value), "inherit")
	case "target":
		t.Target = value
	}
}

// defaultToEmpty returns "" for a value equal to def, so a setting left at
// its default is omitted from the config as the web UI omits it.
func defaultToEmpty(value, def string) string {
	if value == def {
		return ""
	}
	return value
}

// saveTaskDraft stores the edited task into the agent draft once it passes
// the same task checks config.Validate applies when the config loads.
func (m agentMgrModel) saveTaskDraft() (tea.Model, tea.Cmd) {
	if msg := m.taskDraftError(); msg != "" {
		m.err = msg
		return m, nil
	}
	m.err = ""
	if m.taskIdx >= 0 && m.taskIdx < len(m.draft.Tasks) {
		m.draft.Tasks[m.taskIdx] = m.task
	} else {
		m.draft.Tasks = append(m.draft.Tasks, m.task)
		m.taskIdx = len(m.draft.Tasks) - 1
	}
	m.mode = agentModeTasks
	return m, nil
}

// taskDraftError runs config.Validate on the config as it would be with the
// edited task saved, and returns the first error it reports for that task,
// or "" when there is none.
func (m agentMgrModel) taskDraftError() string {
	agent := m.draft
	agent.Tasks = slices.Clone(m.draft.Tasks)
	ti := m.taskIdx
	if ti >= 0 && ti < len(agent.Tasks) {
		agent.Tasks[ti] = m.task
	} else {
		agent.Tasks = append(agent.Tasks, m.task)
		ti = len(agent.Tasks) - 1
	}
	cfg := config.Config{}
	if m.cfg != nil {
		cfg = config.Config{Agents: slices.Clone(m.cfg.Agents), Models: m.cfg.Models, Projects: m.cfg.Projects}
	}
	ai := m.editIdx
	if m.isNew || ai < 0 || ai >= len(cfg.Agents) {
		cfg.Agents = append(cfg.Agents, agent)
		ai = len(cfg.Agents) - 1
	} else {
		cfg.Agents[ai] = agent
	}
	prefix := fmt.Sprintf("agents[%d].tasks[%d]", ai, ti)
	for _, issue := range config.Validate(&cfg, nil) {
		if issue.Level != config.LevelError {
			continue
		}
		if issue.Field == prefix || strings.HasPrefix(issue.Field, prefix+".") {
			if field := strings.TrimPrefix(issue.Field, prefix+"."); field != issue.Field {
				return field + ": " + issue.Message
			}
			return issue.Message
		}
	}
	return ""
}

// taskSummary describes a task in the task list: its trigger for every
// trigger kind, its watch pattern, or its content when it has neither.
func taskSummary(t config.TaskConfig) string {
	desc := taskTriggerSummary(t)
	if desc == "" {
		desc = firstNonEmpty(t.Prompt, "(empty)")
	}
	if !config.BoolOr(t.Enabled, true) {
		desc += " (disabled)"
	}
	return desc
}

func taskTriggerSummary(t config.TaskConfig) string {
	if t.IsWorkflow() {
		desc := "on message in " + fallback(t.Channel, "(no channel)")
		if t.Match != "" {
			desc += " matching " + t.Match
		}
		return desc
	}
	fields := schedule.Fields{
		Trigger: t.Trigger, Schedule: t.Schedule, StartAt: t.StartAt, RunOnce: t.RunOnce,
		Every: t.Every, At: t.At, Days: t.Days, Timezone: t.Timezone,
		Overlap: t.Overlap, Missed: t.Missed,
	}
	if fields.HasTrigger() {
		spec, err := schedule.Parse(fields)
		if err != nil {
			return "invalid trigger: " + err.Error()
		}
		return spec.Describe()
	}
	if t.Watch != "" {
		return "watch " + t.Watch
	}
	return ""
}

func (m agentMgrModel) viewTasks() string {
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Tasks") + "\n\n")
	if len(m.draft.Tasks) == 0 {
		b.WriteString(tuiDimStyle.Render("No tasks configured.") + "\n")
	} else {
		for i, task := range m.draft.Tasks {
			label := fmtPadRight(task.Name, 18)
			desc := taskSummary(task)
			if i == m.taskIdx {
				label = tuiSelectedStyle.Render(label)
				desc = tuiSelectedStyle.Render(desc)
			}
			b.WriteString(tuiCursor(i == m.taskIdx) + " " + label + "  " + desc + "\n")
		}
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit · n new · d delete · Esc back"))
	return b.String()
}

func (m agentMgrModel) viewTaskEditor() string {
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Task") + "\n\n")
	for i, f := range m.taskFields() {
		label := fmtPadRight(f.label, 18)
		value := f.value
		if i == m.fieldCursor {
			label = tuiSelectedStyle.Render(label)
			value = tuiSelectedStyle.Render(value)
		}
		b.WriteString(tuiCursor(i == m.fieldCursor) + " " + label + "  " + value + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit/toggle · ↑/↓ navigate · Esc back"))
	return b.String()
}

func taskTypeValue(task config.TaskConfig) string {
	switch t := strings.ToLower(strings.TrimSpace(task.Type)); t {
	case "script", "project":
		return t
	}
	return "prompt"
}
