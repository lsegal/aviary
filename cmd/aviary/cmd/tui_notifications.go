package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/notify"
	"github.com/lsegal/aviary/internal/store"
)

// notificationFieldKind is how a Notifications form field is edited.
type notificationFieldKind int

const (
	notificationFieldBool notificationFieldKind = iota
	notificationFieldChoice
	notificationFieldText
)

// notificationChoice is one option of a choice field.
type notificationChoice struct {
	value string
	label string
}

// notificationField is one row of the Notifications form. Its apply func
// writes the edited value into the preferences being saved.
type notificationField struct {
	heading string // section heading shown above the field, if any
	label   string
	kind    notificationFieldKind
	value   bool
	choices []notificationChoice
	choice  int
	input   textinput.Model
	apply   func(p *store.NotificationPreferences, f notificationField) error
}

// notificationsFormModel edits the server-stored notification preferences,
// the same ones as the web UI's System → Notifications page (#1732).
type notificationsFormModel struct {
	fields []notificationField
	cursor int
	width  int
	height int
	saved  bool
	err    string
}

// notificationDeliveries are the event delivery styles, labeled as on the
// web Notifications page.
var notificationDeliveries = []notificationChoice{
	{notify.DeliveryBig, "Banner"},
	{notify.DeliverySmall, "Toast"},
	{notify.DeliverySystem, "System"},
}

func notificationSoundChoices() []notificationChoice {
	out := make([]notificationChoice, 0, len(notify.Sounds))
	for _, s := range notify.Sounds {
		out = append(out, notificationChoice{s, capitalizeFirst(s)})
	}
	return out
}

func notificationEventSoundChoices() []notificationChoice {
	return append([]notificationChoice{{"", "Default sound"}, {notify.SoundNone, "No sound"}}, notificationSoundChoices()...)
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func notificationChoiceIndex(choices []notificationChoice, value string) int {
	for i, c := range choices {
		if c.value == value {
			return i
		}
	}
	return 0
}

func boolField(heading, label string, value bool, set func(*store.NotificationPreferences, bool)) notificationField {
	return notificationField{heading: heading, label: label, kind: notificationFieldBool, value: value,
		apply: func(p *store.NotificationPreferences, f notificationField) error {
			set(p, f.value)
			return nil
		}}
}

func choiceField(label string, choices []notificationChoice, value string, set func(*store.NotificationPreferences, string)) notificationField {
	return notificationField{label: label, kind: notificationFieldChoice, choices: choices, choice: notificationChoiceIndex(choices, value),
		apply: func(p *store.NotificationPreferences, f notificationField) error {
			set(p, f.choices[f.choice].value)
			return nil
		}}
}

func intField(label string, value, lo, hi int, set func(*store.NotificationPreferences, int)) notificationField {
	return notificationField{label: label, kind: notificationFieldText, input: newInput(strconv.Itoa(value), strconv.Itoa(value)),
		apply: func(p *store.NotificationPreferences, f notificationField) error {
			n, err := strconv.Atoi(strings.TrimSpace(f.input.Value()))
			if err != nil || n < lo || n > hi {
				return fmt.Errorf("%s must be a number from %d to %d", strings.TrimSpace(f.label), lo, hi)
			}
			set(p, n)
			return nil
		}}
}

func clockField(label, value string, set func(*store.NotificationPreferences, string)) notificationField {
	return notificationField{label: label, kind: notificationFieldText, input: newInput("HH:MM", value),
		apply: func(p *store.NotificationPreferences, f notificationField) error {
			v := strings.TrimSpace(f.input.Value())
			if _, err := time.Parse("15:04", v); err != nil {
				return fmt.Errorf("%s must be a time like 22:00", strings.TrimSpace(f.label))
			}
			set(p, v)
			return nil
		}}
}

func newNotificationsFormModel(prefs store.NotificationPreferences) notificationsFormModel {
	prefs = notify.Normalize(&prefs)
	repeats := *prefs.Repeats
	fields := []notificationField{
		boolField("", "Notifications", prefs.Enabled, func(p *store.NotificationPreferences, v bool) { p.Enabled = v }),
		boolField("Delivery", "In-app banners and toasts", prefs.InApp, func(p *store.NotificationPreferences, v bool) { p.InApp = v }),
		boolField("", "System notifications", prefs.System, func(p *store.NotificationPreferences, v bool) { p.System = v }),
		boolField("", "macOS Notification Center when no browser is open", prefs.Server, func(p *store.NotificationPreferences, v bool) { p.Server = v }),
	}
	section := ""
	for _, t := range notify.EventTypes {
		heading := ""
		if t.Section != section {
			section = t.Section
			heading = "Events: " + notificationSectionTitle(t.Section)
		}
		typ := t.Type
		ev := prefs.Events[typ]
		fields = append(fields,
			boolField(heading, t.Label, ev.Enabled, func(p *store.NotificationPreferences, v bool) {
				setEvent(p, typ, func(e *store.NotificationEvent) { e.Enabled = v })
			}),
			choiceField("  Style", notificationDeliveries, ev.Delivery, func(p *store.NotificationPreferences, v string) {
				setEvent(p, typ, func(e *store.NotificationEvent) { e.Delivery = v })
			}),
			choiceField("  Sound", notificationEventSoundChoices(), ev.Sound, func(p *store.NotificationPreferences, v string) {
				setEvent(p, typ, func(e *store.NotificationEvent) { e.Sound = v })
			}),
		)
	}
	fields = append(fields,
		boolField("Repeated failures", "Suppress repeats", repeats.Suppress, func(p *store.NotificationPreferences, v bool) { p.Repeats.Suppress = v }),
		intField("  Suppress repeats for (minutes)", repeats.WindowMinutes, 1, notify.MaxRepeatWindowMinutes, func(p *store.NotificationPreferences, v int) { p.Repeats.WindowMinutes = v }),
		boolField("", "Notify on failures in a row", repeats.Streak, func(p *store.NotificationPreferences, v bool) { p.Repeats.Streak = v }),
		intField("  Failures in a row", repeats.StreakCount, notify.MinStreakCount, notify.MaxStreakCount, func(p *store.NotificationPreferences, v int) { p.Repeats.StreakCount = v }),
		boolField("Sound", "Sound", prefs.Sound.Enabled, func(p *store.NotificationPreferences, v bool) { p.Sound.Enabled = v }),
		choiceField("  Sound type", notificationSoundChoices(), prefs.Sound.Type, func(p *store.NotificationPreferences, v string) { p.Sound.Type = v }),
		intField("  Volume (0-100)", prefs.Sound.Volume, 0, 100, func(p *store.NotificationPreferences, v int) { p.Sound.Volume = v }),
		boolField("Quiet hours", "Quiet hours", prefs.QuietHours.Enabled, func(p *store.NotificationPreferences, v bool) { p.QuietHours.Enabled = v }),
		clockField("  From", prefs.QuietHours.Start, func(p *store.NotificationPreferences, v string) { p.QuietHours.Start = v }),
		clockField("  To", prefs.QuietHours.End, func(p *store.NotificationPreferences, v string) { p.QuietHours.End = v }),
	)
	return notificationsFormModel{fields: fields}
}

func setEvent(p *store.NotificationPreferences, typ string, fn func(*store.NotificationEvent)) {
	ev := p.Events[typ]
	fn(&ev)
	p.Events[typ] = ev
}

func notificationSectionTitle(section string) string {
	switch section {
	case notify.SectionCodeLoop:
		return "Code Loop"
	default:
		return capitalizeFirst(section)
	}
}

// preferences builds the preferences the form's fields describe.
func (m notificationsFormModel) preferences() (store.NotificationPreferences, error) {
	p := notify.DefaultSettings()
	for _, f := range m.fields {
		if err := f.apply(&p, f); err != nil {
			return p, err
		}
	}
	return p, nil
}

func (m notificationsFormModel) Init() tea.Cmd { return textinput.Blink }

func (m notificationsFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		for i := range m.fields {
			if m.fields[i].kind == notificationFieldText {
				m.fields[i].input.Width = minInt(16, clampInputWidth(m.width))
			}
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

func (m notificationsFormModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.fields[m.cursor]
	switch msg.String() {
	case "ctrl+c", "esc":
		return m, tea.Quit
	case "q":
		if f.kind != notificationFieldText {
			return m, tea.Quit
		}
	case "up", "shift+tab":
		m.moveCursor(-1)
		return m, nil
	case "down", "tab":
		m.moveCursor(1)
		return m, nil
	case "k":
		if f.kind != notificationFieldText {
			m.moveCursor(-1)
			return m, nil
		}
	case "j":
		if f.kind != notificationFieldText {
			m.moveCursor(1)
			return m, nil
		}
	case " ", "right", "l", "left", "h":
		switch f.kind {
		case notificationFieldBool:
			f.value = !f.value
			return m, nil
		case notificationFieldChoice:
			step := 1
			if key := msg.String(); key == "left" || key == "h" {
				step = len(f.choices) - 1
			}
			f.choice = (f.choice + step) % len(f.choices)
			return m, nil
		}
	case "enter", "ctrl+s":
		return m, m.saveCmd()
	}
	return m.updateInput(msg)
}

func (m notificationsFormModel) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.fields[m.cursor].kind != notificationFieldText {
		return m, nil
	}
	var cmd tea.Cmd
	m.fields[m.cursor].input, cmd = m.fields[m.cursor].input.Update(msg)
	return m, cmd
}

// moveCursor moves the cursor by delta, moving the input focus with it.
func (m *notificationsFormModel) moveCursor(delta int) {
	next := m.cursor + delta
	if next < 0 || next >= len(m.fields) {
		return
	}
	if m.fields[m.cursor].kind == notificationFieldText {
		m.fields[m.cursor].input.Blur()
	}
	m.cursor = next
	if m.fields[m.cursor].kind == notificationFieldText {
		m.fields[m.cursor].input.Focus()
	}
}

// notificationSettingsWriter saves notification preferences. Tests replace
// it to report a write failure.
var notificationSettingsWriter = notify.WriteSettings

func (m notificationsFormModel) saveCmd() tea.Cmd {
	prefs, err := m.preferences()
	return func() tea.Msg {
		if err != nil {
			return errMsg(err.Error())
		}
		if _, err := notificationSettingsWriter(&prefs); err != nil {
			return errMsg(err.Error())
		}
		return savedMsg{}
	}
}

func (f notificationField) render(selected bool) string {
	prefix, label := "  ", f.label
	if selected {
		prefix, label = tuiSelectedStyle.Render("> "), tuiSelectedStyle.Render(label)
	}
	switch f.kind {
	case notificationFieldBool:
		return prefix + simpleBoolValue(f.value) + " " + label
	case notificationFieldChoice:
		return prefix + label + "  " + tuiLabelStyle.Render("‹ "+f.choices[f.choice].label+" ›")
	default:
		return prefix + label + "  " + f.input.View()
	}
}

// lines renders the fields with their headings, and the line of the cursor.
func (m notificationsFormModel) lines() ([]string, int) {
	var out []string
	cursorLine := 0
	for i, f := range m.fields {
		if f.heading != "" {
			if len(out) > 0 {
				out = append(out, "")
			}
			out = append(out, tuiSectionStyle.Render(f.heading))
		}
		if i == m.cursor {
			cursorLine = len(out)
		}
		out = append(out, f.render(i == m.cursor))
	}
	return out, cursorLine
}

func (m notificationsFormModel) View() string {
	var b strings.Builder
	b.WriteString(tuiTitleStyle.Render("Notification Settings") + "\n")
	b.WriteString(tuiDimStyle.Render("Shared with the web UI's System → Notifications page.") + "\n")
	b.WriteString(tuiSectionStyle.Render(strings.Repeat("─", maxInt(24, minInt(72, widthOrDefault(m.width)-2)))))
	b.WriteString("\n")
	lines, cursorLine := m.lines()
	// Keep the cursor visible when the fields don't fit the terminal: the
	// title, rule, status, and help take 7 lines.
	if visible := m.height - 7; m.height > 0 && visible > 0 && len(lines) > visible {
		start := min(max(cursorLine-visible/2, 0), len(lines)-visible)
		lines = lines[start : start+visible]
	}
	b.WriteString(strings.Join(lines, "\n"))
	b.WriteString("\n")
	switch {
	case m.err != "":
		b.WriteString("\n" + tuiErrorStyle.Render(m.err))
	case m.saved:
		b.WriteString("\n" + tuiSuccessStyle.Render("Saved."))
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Tab/↑/↓ navigate · Space toggle · ←/→ change · Enter/Ctrl+S save · Esc quit"))
	return b.String()
}

// notificationSettingsReader loads notification preferences. Tests replace
// it to report a read failure.
var notificationSettingsReader = notify.ReadSettings

func runNotificationsForm() error {
	prefs, err := notificationSettingsReader()
	if err != nil {
		return err
	}
	return runFormProgram(newNotificationsFormModel(prefs))
}

// configureNotificationsSummary summarizes the notification preferences for
// the configure menu.
func configureNotificationsSummary() string {
	prefs, err := notificationSettingsReader()
	if err != nil {
		return "Unavailable"
	}
	if !prefs.Enabled {
		return "Off"
	}
	var methods []string
	if prefs.InApp {
		methods = append(methods, "in-app")
	}
	if prefs.System {
		methods = append(methods, "system")
	}
	if prefs.Server {
		methods = append(methods, "Notification Center")
	}
	if len(methods) == 0 {
		methods = append(methods, "no delivery")
	}
	enabled := 0
	for _, t := range notify.EventTypes {
		if prefs.Events[t.Type].Enabled {
			enabled++
		}
	}
	summary := fmt.Sprintf("On, %s · %d/%d events", strings.Join(methods, ", "), enabled, len(notify.EventTypes))
	if prefs.QuietHours.Enabled {
		summary += " · quiet " + prefs.QuietHours.Start + "–" + prefs.QuietHours.End
	}
	return summary
}
