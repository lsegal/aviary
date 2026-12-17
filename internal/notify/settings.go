package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

// ErrInvalidSettings is returned by PatchSettings for a patch that is not a
// JSON object or holds a value Aviary does not offer.
var ErrInvalidSettings = errors.New("invalid notification preferences")

// PatchSettings merges patch, a JSON object, into the saved notification
// settings and saves the result. Fields and event types patch leaves out
// keep their current values, and nested objects such as sound, quietHours,
// repeats and each event merge the same way (#2910). A patch that is not an
// object, or names an unknown event type, sound, delivery style or
// quiet-hours clock, is rejected with ErrInvalidSettings and nothing is
// saved.
func PatchSettings(patch []byte) (store.NotificationPreferences, error) {
	var (
		saved    store.NotificationPreferences
		patchErr error
	)
	_, err := store.UpdatePreferences(func(p *store.Preferences) {
		next, err := mergeSettings(Normalize(p.Notifications), patch)
		if err != nil {
			patchErr = err
			return
		}
		saved = Normalize(&next)
		p.Notifications = &saved
	})
	if patchErr != nil {
		return store.NotificationPreferences{}, patchErr
	}
	if err == nil {
		settingsSaved()
	}
	return saved, err
}

// settingsChanged is called after the notification settings are saved, so
// a server can tell open pages to reload them (#2908).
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

// mergeSettings decodes patch over current and validates the result. Event
// types are decoded one by one so an event's omitted fields keep their
// values too.
func mergeSettings(current store.NotificationPreferences, patch []byte) (store.NotificationPreferences, error) {
	var changes struct {
		Events map[string]json.RawMessage `json:"events"`
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(patch, &probe); err != nil || probe == nil {
		return current, fmt.Errorf("%w: the body must be a JSON object", ErrInvalidSettings)
	}
	if err := json.Unmarshal(patch, &changes); err != nil {
		return current, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	events := maps.Clone(current.Events)
	for typ, raw := range changes.Events {
		ev, ok := events[typ]
		if !ok {
			return current, fmt.Errorf("%w: unknown event type %q", ErrInvalidSettings, typ)
		}
		if err := json.Unmarshal(raw, &ev); err != nil {
			return current, fmt.Errorf("%w: events.%s: %v", ErrInvalidSettings, typ, err)
		}
		events[typ] = ev
	}
	current.Events = nil
	if err := json.Unmarshal(patch, &current); err != nil {
		return current, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	current.Events = events
	return current, validateSettings(current)
}

// validateSettings rejects values the settings page does not offer, which
// Normalize would otherwise replace silently.
func validateSettings(prefs store.NotificationPreferences) error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidSettings, fmt.Sprintf(format, args...))
	}
	if !slices.Contains(Sounds, prefs.Sound.Type) {
		return invalid("sound.type %q is not one of %s", prefs.Sound.Type, strings.Join(Sounds, ", "))
	}
	if prefs.Sound.Volume < 0 || prefs.Sound.Volume > 100 {
		return invalid("sound.volume %d is not between 0 and 100", prefs.Sound.Volume)
	}
	if _, ok := parseClock(prefs.QuietHours.Start); !ok {
		return invalid("quietHours.start %q is not an HH:MM time", prefs.QuietHours.Start)
	}
	if _, ok := parseClock(prefs.QuietHours.End); !ok {
		return invalid("quietHours.end %q is not an HH:MM time", prefs.QuietHours.End)
	}
	for typ, ev := range prefs.Events {
		if ev.Delivery != DeliveryBig && ev.Delivery != DeliverySmall && ev.Delivery != DeliverySystem {
			return invalid("events.%s.delivery %q is not big, small or system", typ, ev.Delivery)
		}
		if ev.Sound != "" && ev.Sound != SoundNone && !slices.Contains(Sounds, ev.Sound) {
			return invalid("events.%s.sound %q is not none or one of %s", typ, ev.Sound, strings.Join(Sounds, ", "))
		}
	}
	return nil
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
