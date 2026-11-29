package notify

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/lsegal/aviary/internal/store"
)

// Preferences saved before codeloop.scheduled_done existed keep their
// codeloop.done setting, and the new type starts at its default, off (#1720).
func TestNormalize_SavedPreferencesGainScheduledDoneOff(t *testing.T) {
	saved := DefaultSettings()
	delete(saved.Events, TypeCodeLoopScheduledDone)
	saved.Events[TypeCodeLoopDone] = store.NotificationEvent{Enabled: true, Delivery: DeliveryBig}

	got := Normalize(&saved)
	assert.Equal(t, store.NotificationEvent{Enabled: true, Delivery: DeliveryBig}, got.Events[TypeCodeLoopDone])
	assert.False(t, got.Events[TypeCodeLoopScheduledDone].Enabled)
	assert.True(t, got.Events[TypeCodeLoopFailed].Enabled, "failures, scheduled ones included, stay on")
}

func TestEmit_ForceDeliversATypeThatIsOff(t *testing.T) {
	s := New()
	settings := DefaultSettings()
	s.Settings = func() (store.NotificationPreferences, error) { return settings, nil }
	var published []Notification
	s.Publish = func(n Notification) { published = append(published, n) }
	s.AfterFunc = func(_ time.Duration, _ func()) { // never fire the delayed batch in this test
	}

	_, outcome := s.Emit(Event{Type: TypeCodeLoopScheduledDone, Title: "quiet"})
	assert.Equal(t, Suppressed, outcome)
	s.Emit(Event{Type: TypeCodeLoopScheduledDone, Title: "forced", Force: true})
	assert.Len(t, published, 1)

	settings.Enabled = false
	_, outcome = s.Emit(Event{Type: TypeCodeLoopScheduledDone, Title: "off", Force: true})
	assert.Equal(t, Suppressed, outcome, "notifications turned off altogether win")
	assert.False(t, Sanitize(Event{Force: true}).Force)
}
