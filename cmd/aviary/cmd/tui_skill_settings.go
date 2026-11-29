package cmd

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"

	"github.com/lsegal/aviary/internal/config"
)

// skillSettingField is one editable property from a skill's settings schema,
// matching a field in the web UI's System → Skills tab.
type skillSettingField struct {
	key   string
	label string
	help  string
	array bool
	input textinput.Model
}

// skillSettingProperties returns the schema's properties sorted by key, the
// order the web UI shows them in (the server encodes the schema map with
// sorted keys).
func skillSettingProperties(schema map[string]any) []string {
	props, _ := schema["properties"].(map[string]any)
	keys := make([]string, 0, len(props))
	for key, prop := range props {
		if _, ok := prop.(map[string]any); ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// newSkillSettingFields builds one input per schema property, pre-filled from
// the skill's saved settings.
func newSkillSettingFields(schema map[string]any, saved map[string]any) []skillSettingField {
	props, _ := schema["properties"].(map[string]any)
	keys := skillSettingProperties(schema)
	fields := make([]skillSettingField, 0, len(keys))
	for _, key := range keys {
		prop := props[key].(map[string]any)
		label, _ := prop["title"].(string)
		if label == "" {
			label = strings.ReplaceAll(key, "_", " ")
		}
		help, _ := prop["description"].(string)
		placeholder, _ := prop["placeholder"].(string)
		array := prop["type"] == "array"
		fields = append(fields, skillSettingField{
			key:   key,
			label: label,
			help:  help,
			array: array,
			input: newInput(placeholder, skillSettingText(saved[key], array)),
		})
	}
	return fields
}

// skillSettingText formats a saved value for editing: strings as-is and
// arrays as a comma-separated list. Values of other types show as empty, as
// they do in the web UI.
func skillSettingText(v any, array bool) string {
	if !array {
		s, _ := v.(string)
		return s
	}
	var items []string
	switch list := v.(type) {
	case []any:
		for _, item := range list {
			if s, ok := item.(string); ok {
				items = append(items, s)
			}
		}
	case []string:
		items = list
	}
	return strings.Join(items, ", ")
}

// applySkillSettingFields returns settings with every field's value written
// in: trimmed strings, and arrays split on commas with entries trimmed and
// empty entries dropped. An empty field removes its key, keys without a field
// are kept, and nil is returned when no keys remain.
func applySkillSettingFields(settings map[string]any, fields []skillSettingField) map[string]any {
	out := maps.Clone(settings)
	if out == nil {
		out = map[string]any{}
	}
	for _, f := range fields {
		value := strings.TrimSpace(f.input.Value())
		var v any
		if f.array {
			var items []string
			for item := range strings.SplitSeq(value, ",") {
				if item = strings.TrimSpace(item); item != "" {
					items = append(items, item)
				}
			}
			if len(items) > 0 {
				v = items
			}
		} else if value != "" {
			v = value
		}
		if v == nil {
			delete(out, f.key)
		} else {
			out[f.key] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// loadSettingFields fills the editor's fields from the current skill's schema
// and saved settings, discarding any unsaved edits.
func (m *skillMgrModel) loadSettingFields() {
	m.fields = nil
	if m.cursor < 0 || m.cursor >= len(m.installed) {
		return
	}
	sk := m.installed[m.cursor]
	m.fields = newSkillSettingFields(sk.SettingsSchema, m.cfg.Skills[sk.Name].Settings)
}

// focusSettingField focuses the field under the edit cursor, if any. The
// fields are copied first: models are passed by value, so editing the shared
// slice in place would also change the previous model.
func (m *skillMgrModel) focusSettingField() {
	m.fields = slices.Clone(m.fields)
	for i := range m.fields {
		if i == m.editCursor-1 {
			m.fields[i].input.Focus()
		} else {
			m.fields[i].input.Blur()
		}
	}
}

// settingFieldIndex returns the index of the field under the edit cursor, or
// -1 when the cursor is on the Enabled or Save row.
func (m skillMgrModel) settingFieldIndex() int {
	i := m.editCursor - 1
	if i < 0 || i >= len(m.fields) {
		return -1
	}
	return i
}

// applySettings writes the edited fields into the current skill's settings,
// keeping its other keys and enabled value. The caller saves the config.
func (m skillMgrModel) applySettings() {
	name := m.currentSkillName()
	if name == "" || len(m.fields) == 0 {
		return
	}
	if m.cfg.Skills == nil {
		m.cfg.Skills = map[string]config.SkillConfig{}
	}
	sk := m.cfg.Skills[name]
	sk.Settings = applySkillSettingFields(sk.Settings, m.fields)
	m.cfg.Skills[name] = sk
}
