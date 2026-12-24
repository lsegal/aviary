package cmd

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/config"
)

// Allow-from entry editor field indexes, in display order.
const (
	afFieldEnabled = iota
	afFieldFrom
	afFieldAllowedGroups
	afFieldMentionPrefixes
	afFieldExcludePrefixes
	afFieldRespondToMentions
	afFieldMentionGroupOnly
	afFieldRestrictTools
	afFieldAllowedTools
	afFieldModel
	afFieldFallbacks
	afFieldSave
	afFieldBack
)

func allowFromFieldLabels() []string {
	return []string{
		"Enabled", "From", "Allowed groups", "Mention prefixes", "Exclude prefixes",
		"Respond mentions", "Group chats only", "Restrict tools", "Allowed tools", "Model", "Fallbacks",
		"Save", "Back",
	}
}

// isAllowFromTextTarget reports whether target edits an allow-from entry field.
func isAllowFromTextTarget(target agentTextTarget) bool {
	switch target {
	case afTextFrom, afTextAllowedGroups, afTextMentionPrefixes, afTextExcludePrefixes,
		afTextRestrictTools, afTextModel, afTextFallbacks:
		return true
	}
	return false
}

// openAllowFromList shows the channel's allow-from entries as a list.
func (m agentMgrModel) openAllowFromList() (tea.Model, tea.Cmd) {
	m.allowIdx = 0
	m.mode = agentModeAllowFrom
	return m, nil
}

func (m agentMgrModel) updateAllowFrom(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	entries := m.channel.AllowFrom
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = agentModeChannelEdit
	case "up", "k":
		if m.allowIdx > 0 {
			m.allowIdx--
		}
	case "down", "j":
		if m.allowIdx < len(entries)-1 {
			m.allowIdx++
		}
	case "n":
		// New entries respond to @mentions, like the web UI's Add button.
		m.allowEntry = config.AllowFromEntry{RespondToMentions: true}
		m.allowIdx = len(entries)
		m.fieldCursor = 0
		m.mode = agentModeAllowFromEdit
	case "d", "delete":
		if len(entries) == 0 {
			return m, nil
		}
		next := make([]config.AllowFromEntry, 0, len(entries)-1)
		next = append(next, entries[:m.allowIdx]...)
		next = append(next, entries[m.allowIdx+1:]...)
		if len(next) == 0 {
			next = nil
		}
		m.channel.AllowFrom = next
		if m.allowIdx > 0 && m.allowIdx >= len(next) {
			m.allowIdx--
		}
	case "e":
		if len(entries) == 0 {
			return m, nil
		}
		next := append([]config.AllowFromEntry(nil), entries...)
		next[m.allowIdx].Enabled = toggleDefaultTrue(next[m.allowIdx].Enabled)
		m.channel.AllowFrom = next
	case "enter", " ":
		if len(entries) == 0 {
			return m, nil
		}
		m.allowEntry = cloneAllowFromEntry(entries[m.allowIdx])
		m.fieldCursor = 0
		m.mode = agentModeAllowFromEdit
	}
	return m, nil
}

func (m agentMgrModel) updateAllowFromEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.updateFieldEditor(msg, agentModeAllowFrom, len(allowFromFieldLabels()), agentMgrModel.activateAllowFromField)
}

func (m agentMgrModel) activateAllowFromField() (tea.Model, tea.Cmd) {
	e := m.allowEntry
	switch m.fieldCursor {
	case afFieldEnabled:
		m.allowEntry.Enabled = toggleDefaultTrue(e.Enabled)
	case afFieldFrom:
		return m.openTextEditor(afTextFrom, e.From, "*, U123, +15551234567")
	case afFieldAllowedGroups:
		return m.openTextEditor(afTextAllowedGroups, e.AllowedGroups, "empty for DMs only, * for any group")
	case afFieldMentionPrefixes:
		return m.openTextEditor(afTextMentionPrefixes, strings.Join(e.MentionPrefixes, ", "), "@bot, !help")
	case afFieldExcludePrefixes:
		return m.openTextEditor(afTextExcludePrefixes, strings.Join(e.ExcludePrefixes, ", "), "!, /")
	case afFieldRespondToMentions:
		m.allowEntry.RespondToMentions = !e.RespondToMentions
	case afFieldMentionGroupOnly:
		m.allowEntry.MentionPrefixGroupOnly = toggleDefaultTrue(e.MentionPrefixGroupOnly)
	case afFieldRestrictTools:
		if e.RestrictTools == nil {
			m.allowEntry.RestrictTools = config.ToolRestriction{}
		} else {
			m.allowEntry.RestrictTools = nil
		}
	case afFieldAllowedTools:
		return m.openTextEditor(afTextRestrictTools, strings.Join(e.RestrictTools, ", "), "tool_a, tool_b (empty for no tools)")
	case afFieldModel:
		return m.openTextEditor(afTextModel, e.Model, "provider/model")
	case afFieldFallbacks:
		return m.openTextEditor(afTextFallbacks, strings.Join(e.Fallbacks, ", "), "model-a, model-b")
	case afFieldSave:
		next := append([]config.AllowFromEntry(nil), m.channel.AllowFrom...)
		if m.allowIdx >= 0 && m.allowIdx < len(next) {
			next[m.allowIdx] = m.allowEntry
		} else {
			next = append(next, m.allowEntry)
			m.allowIdx = len(next) - 1
		}
		m.channel.AllowFrom = next
		m.mode = agentModeAllowFrom
	case afFieldBack:
		if m.allowIdx >= len(m.channel.AllowFrom) {
			m.allowIdx = maxInt(0, len(m.channel.AllowFrom)-1)
		}
		m.mode = agentModeAllowFrom
	}
	return m, nil
}

// applyAllowFromTextEdit stores value into the allow-from entry field targeted
// by the text editor. It reports whether the target was an allow-from field.
func (m *agentMgrModel) applyAllowFromTextEdit(value string) bool {
	switch m.textTarget {
	case afTextFrom:
		m.allowEntry.From = value
	case afTextAllowedGroups:
		m.allowEntry.AllowedGroups = value
	case afTextMentionPrefixes:
		m.allowEntry.MentionPrefixes = splitCSV(value)
	case afTextExcludePrefixes:
		m.allowEntry.ExcludePrefixes = splitCSV(value)
	case afTextRestrictTools:
		m.allowEntry.RestrictTools = restrictToolsFromText(m.allowEntry.RestrictTools, value)
	case afTextModel:
		m.allowEntry.Model = value
	case afTextFallbacks:
		m.allowEntry.Fallbacks = splitCSV(value)
	default:
		return false
	}
	return true
}

func (m agentMgrModel) viewAllowFrom() string {
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Allow from") + "\n\n")
	if len(m.channel.AllowFrom) == 0 {
		b.WriteString(tuiDimStyle.Render("No allow-from entries. Nobody can message this channel.") + "\n")
	}
	for i, entry := range m.channel.AllowFrom {
		label := fmtPadRight(fallback(entry.From, "(empty)"), 18)
		desc := allowFromSummary(entry)
		if i == m.allowIdx {
			label = tuiSelectedStyle.Render(label)
			desc = tuiSelectedStyle.Render(desc)
		}
		b.WriteString(tuiCursor(i == m.allowIdx) + " " + label + "  " + desc + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit · n new · d delete · e enable/disable · Esc back"))
	return b.String()
}

func (m agentMgrModel) viewAllowFromEditor() string {
	e := m.allowEntry
	values := []string{
		boolLabel(config.BoolOr(e.Enabled, true)),
		e.From,
		e.AllowedGroups,
		strings.Join(e.MentionPrefixes, ", "),
		strings.Join(e.ExcludePrefixes, ", "),
		boolLabel(e.RespondToMentions),
		boolLabel(config.BoolOr(e.MentionPrefixGroupOnly, true)),
		boolLabel(e.RestrictTools != nil),
		restrictToolsLabel(e.RestrictTools),
		e.Model,
		strings.Join(e.Fallbacks, ", "),
		"save",
		"back",
	}
	labels := allowFromFieldLabels()
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Allow-from entry") + "\n\n")
	for i := range labels {
		label := fmtPadRight(labels[i], 18)
		value := values[i]
		if i == m.fieldCursor {
			label = tuiSelectedStyle.Render(label)
			value = tuiSelectedStyle.Render(value)
		}
		b.WriteString(tuiCursor(i == m.fieldCursor) + " " + label + "  " + value + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit/toggle · ↑/↓ navigate · Esc back"))
	return b.String()
}

// allowFromSummary describes an entry's state and scope in one line.
func allowFromSummary(entry config.AllowFromEntry) string {
	parts := []string{}
	if !config.BoolOr(entry.Enabled, true) {
		parts = append(parts, "disabled")
	}
	if strings.TrimSpace(entry.AllowedGroups) == "" {
		parts = append(parts, "DMs only")
	} else {
		parts = append(parts, "groups: "+entry.AllowedGroups)
	}
	if entry.Model != "" {
		parts = append(parts, "model: "+entry.Model)
	}
	switch {
	case entry.RestrictTools == nil:
	case len(entry.RestrictTools) == 0:
		parts = append(parts, "No tools")
	default:
		parts = append(parts, fmt.Sprintf("%d tools", len(entry.RestrictTools)))
	}
	return strings.Join(parts, " · ")
}

// restrictToolsFromText parses the allowed tools text for an entry whose
// current restriction is current. An empty list keeps a restricted entry
// restricted to no tools and an unrestricted entry unrestricted, so opening
// and confirming the field never changes the restriction; naming tools
// restricts the entry to them.
func restrictToolsFromText(current config.ToolRestriction, value string) config.ToolRestriction {
	tools := splitCSV(value)
	if tools == nil {
		if current == nil {
			return nil
		}
		return config.ToolRestriction{}
	}
	return config.ToolRestriction(tools)
}

// restrictToolsLabel describes an allow-from entry's tool restriction. An
// empty restriction reads "No tools", matching the web UI's warning.
func restrictToolsLabel(r config.ToolRestriction) string {
	switch {
	case r == nil:
		return "all tools"
	case len(r) == 0:
		return "No tools"
	}
	return strings.Join(r, ", ")
}

// allowFromChannelSummary describes a channel's allow-from list for the
// channel editor.
func allowFromChannelSummary(entries []config.AllowFromEntry) string {
	if len(entries) == 0 {
		return "none"
	}
	return fmt.Sprintf("%d %s: %s", len(entries), pluralize(len(entries), "entry", "entries"), joinAllowFrom(entries))
}

func pluralize(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// toggleDefaultTrue flips a default-true flag, storing nil for true so the
// field stays out of the config file, matching the web UI.
func toggleDefaultTrue(v *bool) *bool {
	if config.BoolOr(v, true) {
		off := false
		return &off
	}
	return nil
}

// cloneAllowFromEntry deep-copies entry so edits to the draft never alias the
// channel's slices until the entry is saved.
func cloneAllowFromEntry(entry config.AllowFromEntry) config.AllowFromEntry {
	out := entry
	if entry.Enabled != nil {
		v := *entry.Enabled
		out.Enabled = &v
	}
	if entry.MentionPrefixGroupOnly != nil {
		v := *entry.MentionPrefixGroupOnly
		out.MentionPrefixGroupOnly = &v
	}
	out.MentionPrefixes = cloneStrings(entry.MentionPrefixes)
	out.ExcludePrefixes = cloneStrings(entry.ExcludePrefixes)
	out.RestrictTools = cloneStrings(entry.RestrictTools)
	out.Fallbacks = cloneStrings(entry.Fallbacks)
	return out
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string{}, values...)
}
