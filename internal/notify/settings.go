package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lsegal/aviary/internal/store"
)

// The event types a notification can have. Each has its own settings.
const (
	TypeChatReply       = "chat.reply"
	TypeCodeLoopFailed  = "codeloop.failed"
	TypeCodeLoopBlocked = "codeloop.blocked"
	TypeCodeLoopDone    = "codeloop.done"
	// TypeCodeLoopScheduledDone is a scheduled project task's run finishing,
	// kept apart from TypeCodeLoopDone so frequent schedules do not bury
	// issue jobs and merges (#1720). A failed scheduled run is still
	// TypeCodeLoopFailed.
	TypeCodeLoopScheduledDone = "codeloop.scheduled_done"
	TypeTaskRun               = "task.run"
	TypeWorkflowFailed        = "workflow.failed"
	TypeScriptFailing         = "task.script_failing"
	TypeCustom                = "custom"
	// TypeTest is the settings page's Test notification. It has no settings
	// of its own and reaches every enabled delivery method.
	TypeTest = "test"
)

// The sections of Aviary events come from.
const (
	SectionChats     = "chats"
	SectionCodeLoop  = "codeloop"
	SectionTasks     = "tasks"
	SectionWorkflows = "workflows"
	SectionSystem    = "system"
)

// The delivery styles an event type can have.
const (
	DeliveryBig    = "big"
	DeliverySmall  = "small"
	DeliverySystem = "system"
)

// SoundNone silences one event type.
const SoundNone = "none"

// Sounds are the sound types the web UI bundles.
var Sounds = []string{"chime", "bell", "ping", "pop", "marimba", "alert"}

// EventType describes one configurable event type.
type EventType struct {
	Type    string `json:"type"`
	Section string `json:"section"`
	Label   string `json:"label"`
	// Default is the type's setting for a new user.
	Default store.NotificationEvent `json:"default"`
}

// EventTypes lists every configurable event type, in settings order.
var EventTypes = []EventType{
	{TypeChatReply, SectionChats, "Agent replied in a chat you're not viewing", store.NotificationEvent{Enabled: true, Delivery: DeliverySmall}},
	{TypeCodeLoopFailed, SectionCodeLoop, "Code Loop job failed", store.NotificationEvent{Enabled: true, Delivery: DeliveryBig}},
	{TypeCodeLoopBlocked, SectionCodeLoop, "Code Loop job blocked or waiting on you", store.NotificationEvent{Enabled: true, Delivery: DeliveryBig}},
	{TypeCodeLoopDone, SectionCodeLoop, "Code Loop issue job done or pull request merged", store.NotificationEvent{Enabled: false, Delivery: DeliverySmall}},
	{TypeCodeLoopScheduledDone, SectionCodeLoop, "Scheduled project task run finished", store.NotificationEvent{Enabled: false, Delivery: DeliverySmall}},
	{TypeTaskRun, SectionTasks, "Task or workflow with the Notify target finished", store.NotificationEvent{Enabled: true, Delivery: DeliverySmall}},
	{TypeWorkflowFailed, SectionWorkflows, "Workflow failed", store.NotificationEvent{Enabled: true, Delivery: DeliverySmall}},
	{TypeScriptFailing, SectionTasks, "Precompiled script of a task or workflow started failing", store.NotificationEvent{Enabled: true, Delivery: DeliverySmall}},
	{TypeCustom, SectionSystem, "Sent by an agent or the notify API", store.NotificationEvent{Enabled: true, Delivery: DeliverySmall}},
}

func eventType(typ string) (EventType, bool) {
	for _, t := range EventTypes {
		if t.Type == typ {
			return t, true
		}
	}
	return EventType{}, false
}

// DefaultRepeats are the default handling of repeating failures: repeats
// within six hours merge silently into one entry, and five failures in a row
// notify once.
func DefaultRepeats() store.NotificationRepeats {
	return store.NotificationRepeats{Suppress: true, WindowMinutes: 360, Streak: true, StreakCount: 5}
}

// The bounds of the repeats settings.
const (
	MaxRepeatWindowMinutes = 7 * 24 * 60
	MinStreakCount         = 2
	MaxStreakCount         = 100
)

// DefaultSettings are a new user's notification settings: on, with in-app
// and system delivery, and sound off.
func DefaultSettings() store.NotificationPreferences {
	prefs := store.NotificationPreferences{
		Enabled:    true,
		System:     true,
		InApp:      true,
		Sound:      store.NotificationSound{Enabled: false, Type: Sounds[0], Volume: 60},
		QuietHours: store.NotificationQuietHours{Start: "22:00", End: "07:00"},
		Events:     map[string]store.NotificationEvent{},
	}
	repeats := DefaultRepeats()
	prefs.Repeats = &repeats
	for _, t := range EventTypes {
		prefs.Events[t.Type] = t.Default
	}
	return prefs
}

// Normalize fills what prefs leaves out with the defaults and drops values
// the web UI does not offer. Nil prefs are the defaults.
func Normalize(prefs *store.NotificationPreferences) store.NotificationPreferences {
	defaults := DefaultSettings()
	if prefs == nil {
		return defaults
	}
	out := *prefs
	if !slices.Contains(Sounds, out.Sound.Type) {
		out.Sound.Type = defaults.Sound.Type
	}
	out.Sound.Volume = min(max(out.Sound.Volume, 0), 100)
	if _, ok := parseClock(out.QuietHours.Start); !ok {
		out.QuietHours.Start = defaults.QuietHours.Start
	}
	if _, ok := parseClock(out.QuietHours.End); !ok {
		out.QuietHours.End = defaults.QuietHours.End
	}
	repeats := DefaultRepeats()
	if prefs.Repeats != nil {
		repeats = *prefs.Repeats
		repeats.WindowMinutes = min(max(repeats.WindowMinutes, 1), MaxRepeatWindowMinutes)
		repeats.StreakCount = min(max(repeats.StreakCount, MinStreakCount), MaxStreakCount)
	}
	out.Repeats = &repeats
	out.Events = map[string]store.NotificationEvent{}
	for _, t := range EventTypes {
		ev, ok := prefs.Events[t.Type]
		if !ok {
			ev = t.Default
		}
		if ev.Delivery != DeliveryBig && ev.Delivery != DeliverySmall && ev.Delivery != DeliverySystem {
			ev.Delivery = t.Default.Delivery
		}
		if ev.Sound != "" && ev.Sound != SoundNone && !slices.Contains(Sounds, ev.Sound) {
			ev.Sound = ""
		}
		out.Events[t.Type] = ev
	}
	return out
}

// ReadSettings loads the user's notification settings.
func ReadSettings() (store.NotificationPreferences, error) {
	prefs, err := store.ReadPreferences()
	if err != nil {
		return DefaultSettings(), err
	}
	return Normalize(prefs.Notifications), nil
}

// WriteSettings saves the user's notification settings, normalized; nil
// restores the defaults.
func WriteSettings(next *store.NotificationPreferences) (store.NotificationPreferences, error) {
	var saved store.NotificationPreferences
	_, err := store.UpdatePreferences(func(p *store.Preferences) {
		if next == nil {
			p.Notifications = nil
			saved = DefaultSettings()
			return
		}
		saved = Normalize(next)
		p.Notifications = &saved
	})
	if err == nil {
		settingsSaved()
	}
	return saved, err
}

// ErrInvalidSettings is returned by PatchSettings when the change does not
// fit the notification settings, such as a string where a switch belongs.
var ErrInvalidSettings = errors.New("invalid notification settings")

// PatchSettings changes only the settings named in change, a JSON object
// shaped like store.NotificationPreferences, and keeps the rest as stored
// (#2908). Nested objects merge field by field, so {"sound":{"enabled":true}}
// leaves the sound's type and volume alone; a value that is not an object
// replaces what is stored. It reads and writes under one lock, so changes
// from different pages or devices combine instead of overwriting each other.
func PatchSettings(change map[string]any) (store.NotificationPreferences, error) {
	var (
		saved    store.NotificationPreferences
		mergeErr error
	)
	_, err := store.UpdatePreferences(func(p *store.Preferences) {
		current := Normalize(p.Notifications)
		var merged store.NotificationPreferences
		merged, mergeErr = mergeSettings(current, change)
		if mergeErr != nil {
			saved = current
			return
		}
		saved = Normalize(&merged)
		p.Notifications = &saved
	})
	if err == nil {
		err = mergeErr
	}
	if err == nil {
		settingsSaved()
	}
	return saved, err
}

// mergeSettings applies change to current through their JSON forms.
func mergeSettings(current store.NotificationPreferences, change map[string]any) (store.NotificationPreferences, error) {
	data, err := json.Marshal(current)
	if err != nil {
		return current, err
	}
	var base map[string]any
	if err := json.Unmarshal(data, &base); err != nil {
		return current, err
	}
	data, err = json.Marshal(mergeJSON(base, change))
	if err != nil {
		return current, err
	}
	var merged store.NotificationPreferences
	if err := json.Unmarshal(data, &merged); err != nil {
		return current, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	return merged, nil
}

// mergeJSON sets every key of change on base, merging objects found in
// both, and returns base.
func mergeJSON(base, change map[string]any) map[string]any {
	if base == nil {
		base = map[string]any{}
	}
	for k, v := range change {
		inner, isObject := v.(map[string]any)
		existing, wasObject := base[k].(map[string]any)
		if isObject && wasObject {
			base[k] = mergeJSON(existing, inner)
			continue
		}
		base[k] = v
	}
	return base
}

// settingsChanged is called after the notification settings are saved, so
// a server can tell open pages to reload them.
var settingsChanged atomic.Pointer[func()]

// OnSettingsChanged sets the function called after every save of the
// notification settings through WriteSettings or PatchSettings; nil clears
// it.
func OnSettingsChanged(fn func()) {
	if fn == nil {
		settingsChanged.Store(nil)
		return
	}
	settingsChanged.Store(&fn)
}

func settingsSaved() {
	if fn := settingsChanged.Load(); fn != nil {
		(*fn)()
	}
}

// parseClock reads "HH:MM" as minutes after midnight.
func parseClock(s string) (int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// inQuietHours reports whether now falls in q's window, which may span
// midnight.
func inQuietHours(q store.NotificationQuietHours, now time.Time) bool {
	if !q.Enabled {
		return false
	}
	start, ok1 := parseClock(q.Start)
	end, ok2 := parseClock(q.End)
	if !ok1 || !ok2 || start == end {
		return false
	}
	minute := now.Hour()*60 + now.Minute()
	if start < end {
		return minute >= start && minute < end
	}
	return minute >= start || minute < end
}
