package notify

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
)

func TestNew_DefaultAfterFuncRunsTheCallback(t *testing.T) {
	s := New()
	fired := make(chan struct{})
	s.AfterFunc(time.Millisecond, func() { close(fired) })
	select {
	case <-fired:
	case <-time.After(5 * time.Second):
		t.Fatal("the default AfterFunc never ran its callback")
	}
}

func TestEmit_SettingsErrorSuppresses(t *testing.T) {
	ts := newTestService()
	ts.Settings = func() (store.NotificationPreferences, error) {
		return store.NotificationPreferences{}, errors.New("disk on fire")
	}
	n, outcome := ts.Emit(Event{Type: TypeChatReply, Title: "hello"})
	assert.Equal(t, Suppressed, outcome, "unreadable settings send nothing")
	assert.Empty(t, n.ID)
	assert.Empty(t, ts.published)
}

func TestEmit_EmptyTypeIsCustom(t *testing.T) {
	ts := newTestService()
	n, outcome := ts.Emit(Event{Title: "  from an agent  "})
	require.Equal(t, Delivered, outcome)
	assert.Equal(t, TypeCustom, n.Type)
	assert.Equal(t, "from an agent", n.Title)
	assert.Equal(t, SectionSystem, n.Section)
}

func TestFlush_NothingGroupedDeliversNothing(t *testing.T) {
	ts := newTestService()
	ts.flush(TypeCodeLoopFailed)
	assert.Empty(t, ts.published)
	history, _ := ts.History()
	assert.Empty(t, history)
}

func TestFlush_NotificationsTurnedOffDropsTheGroup(t *testing.T) {
	ts := newTestService()
	for i := range RateLimit + 2 {
		ts.Emit(Event{Type: TypeCodeLoopFailed, Title: "job " + string(rune('A'+i)) + " failed"})
	}
	require.Len(t, ts.timers, 1)
	published := len(ts.published)

	ts.settings.Enabled = false
	ts.timers[0]()
	assert.Len(t, ts.published, published, "a group flushed while notifications are off is dropped")
	assert.Empty(t, ts.groups[TypeCodeLoopFailed], "the group is cleared either way")
}

func TestFlush_UnknownTypeUsesGenericTitleAndDefaults(t *testing.T) {
	ts := newTestService()
	ts.groups["made.up"] = []Event{
		{Title: "one", Link: "/a"},
		{Title: "two", Link: "/b"},
	}
	ts.flush("made.up")
	require.Len(t, ts.published, 1)
	n := ts.published[0]
	assert.Equal(t, "2 more notifications", n.Title)
	assert.Equal(t, SeverityInfo, n.Severity)
	assert.Equal(t, SectionSystem, n.Section)
	assert.Empty(t, n.Link, "events with different links open nothing")
	assert.Equal(t, "one\ntwo", n.Body)
	assert.Equal(t, 2, n.Count)
}

func TestFlush_KnownTypeKeepsSharedLinkAndTypeSection(t *testing.T) {
	ts := newTestService()
	ts.groups[TypeCustom] = []Event{
		{Title: "one", Link: "/same", Severity: SeverityWarning},
		{Title: "two", Link: "/same"},
	}
	ts.flush(TypeCustom)
	require.Len(t, ts.published, 1)
	n := ts.published[0]
	et, ok := eventType(TypeCustom)
	require.True(t, ok)
	assert.Equal(t, "2 more: "+et.Label, n.Title)
	assert.Equal(t, et.Section, n.Section)
	assert.Equal(t, SeverityWarning, n.Severity)
	assert.Equal(t, "/same", n.Link)
}

func TestClip(t *testing.T) {
	assert.Equal(t, "short", Clip("  short  ", 10))
	assert.Equal(t, "abc…", Clip("abc def", 3))
	// "é" is two bytes; cutting at 2 lands on its continuation byte and
	// backs off to before it.
	assert.Equal(t, "a…", Clip("aébc", 2))
	assert.Equal(t, "…", Clip("日本", 2), "a cut inside the first rune keeps nothing")
	assert.Equal(t, "a…", Clip("a   bcdef", 3), "trailing space before the cut is trimmed")
}

func TestSanitize(t *testing.T) {
	got := Sanitize(Event{
		Type: TypeChatReply, Severity: "loud", Title: " hi ", Body: " body ",
		Link: " //evil.example ", Section: "x", Source: "s", PauseTask: "a/b", Force: true,
	})
	assert.Equal(t, Event{Type: TypeCustom, Severity: SeverityInfo, Title: "hi", Body: "body"}, got)

	got = Sanitize(Event{Type: TypeTest, Severity: SeverityError, Link: " /chat/1 "})
	assert.Equal(t, TypeTest, got.Type, "the test type is kept")
	assert.Equal(t, SeverityError, got.Severity)
	assert.Equal(t, "/chat/1", got.Link)

	assert.Empty(t, Sanitize(Event{Link: "https://example.com"}).Link)
}
