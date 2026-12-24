package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/config"

	"github.com/stretchr/testify/assert"
)

func TestUpdateChannelMetadataStateUsesConfiguredChannelID(t *testing.T) {
	setupStoreDir(t)

	channel := config.ChannelConfig{Type: "slack", ID: "alerts"}
	before := &config.Config{}
	enabled := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{channel}}}}
	enabledAt := time.Date(2026, time.July, 13, 12, 0, 0, 0, time.UTC)

	assert.NoError(t, UpdateChannelMetadataState(before, enabled, enabledAt))
	state, err := ReadAppState()
	assert.NoError(t, err)
	meta, ok := state.Channels["bot/slack/alerts"]
	assert.True(t, ok)
	assert.Equal(t, enabledAt, meta.EnabledAt)
	assert.NotContains(t, state.Channels, "bot/slack/0")

	disabledValue := false
	disabled := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{
		Type:    "slack",
		ID:      "alerts",
		Enabled: &disabledValue,
	}}}}}
	disabledAt := enabledAt.Add(time.Hour)
	assert.NoError(t, UpdateChannelMetadataState(enabled, disabled, disabledAt))
	state, err = ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, disabledAt, state.Channels["bot/slack/alerts"].DisabledAt)
}

func TestUpdateChannelMetadataStateTracksRemovalAndReaddition(t *testing.T) {
	setupStoreDir(t)

	configured := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{
		Type: "signal",
		ID:   "primary",
	}}}}}
	initial := time.Date(2026, time.July, 13, 12, 0, 0, 0, time.UTC)
	assert.NoError(t, UpdateChannelMetadataState(&config.Config{}, configured, initial))

	removedAt := initial.Add(time.Hour)
	assert.NoError(t, UpdateChannelMetadataState(configured, &config.Config{}, removedAt))
	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, removedAt, state.Channels["bot/signal/primary"].DisabledAt)

	readdedAt := removedAt.Add(time.Hour)
	assert.NoError(t, UpdateChannelMetadataState(&config.Config{}, configured, readdedAt))
	state, err = ReadAppState()
	assert.NoError(t, err)
	meta := state.Channels["bot/signal/primary"]
	assert.Equal(t, readdedAt, meta.EnabledAt)
	assert.Equal(t, removedAt, meta.DisabledAt)
	assert.True(t, meta.EnabledAt.After(meta.DisabledAt))
}

func TestUpdateChannelMetadataStateMatchesReorderedChannelsByID(t *testing.T) {
	setupStoreDir(t)

	disabledValue := false
	prev := &config.Config{Agents: []config.AgentConfig{
		{Name: "bot", Channels: []config.ChannelConfig{
			{Type: "slack", ID: "alerts"},
			{Type: "slack", ID: "support", Enabled: &disabledValue},
		}},
	}}
	originalEnabledAt := time.Date(2026, time.July, 13, 10, 0, 0, 0, time.UTC)
	originalDisabledAt := originalEnabledAt.Add(time.Hour)
	assert.NoError(t, WriteAppState(&AppState{Channels: map[string]ChannelMetadata{
		"bot/slack/alerts":  {EnabledAt: originalEnabledAt},
		"bot/slack/support": {DisabledAt: originalDisabledAt},
	}}))

	next := &config.Config{Agents: []config.AgentConfig{
		{Name: "bot", Channels: []config.ChannelConfig{
			{Type: "slack", ID: "support"},
			{Type: "slack", ID: "alerts"},
		}},
	}}
	now := originalDisabledAt.Add(time.Hour)
	assert.NoError(t, UpdateChannelMetadataState(prev, next, now))

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, originalEnabledAt, state.Channels["bot/slack/alerts"].EnabledAt)
	assert.Equal(t, now, state.Channels["bot/slack/support"].EnabledAt)
}

func TestInstanceIDIsGeneratedOnceAndRemembered(t *testing.T) {
	setupStoreDir(t)

	id, err := InstanceID()
	assert.NoError(t, err)
	assert.Regexp(t, `^[0-9A-F]{8}$`, id)

	again, err := InstanceID()
	assert.NoError(t, err)
	assert.Equal(t, id, again)

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, id, state.InstanceID)
}

func TestInstanceIDSurvivesChannelMetadataUpdates(t *testing.T) {
	setupStoreDir(t)

	id, err := InstanceID()
	assert.NoError(t, err)
	enabled := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "alerts"}}}}}
	assert.NoError(t, UpdateChannelMetadataState(&config.Config{}, enabled, time.Now().UTC()))

	again, err := InstanceID()
	assert.NoError(t, err)
	assert.Equal(t, id, again)
}

func TestWriteAppStateNilStateWritesEmptyValidFile(t *testing.T) {
	setupStoreDir(t)

	assert.NoError(t, WriteAppState(nil))
	data, err := os.ReadFile(StatePath())
	assert.NoError(t, err)
	var decoded map[string]any
	assert.NoError(t, json.Unmarshal(data, &decoded))
	assert.Empty(t, decoded)

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.NotNil(t, state.Channels)
	assert.Empty(t, state.Channels)
	assert.Empty(t, state.InstanceID)
}

func TestWriteAppStateNilChannelsKeepsOtherFields(t *testing.T) {
	setupStoreDir(t)

	state := &AppState{InstanceID: "ABCDEF01"}
	assert.NoError(t, WriteAppState(state))
	assert.NotNil(t, state.Channels)

	read, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, "ABCDEF01", read.InstanceID)
	assert.Empty(t, read.Channels)
}

func TestWriteAppStateFailsWhenDataDirIsAFile(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	assert.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	SetDataDir(blocker)
	t.Cleanup(func() { SetDataDir("") })

	err := WriteAppState(&AppState{})
	assert.ErrorContains(t, err, "creating data dir")
	data, readErr := os.ReadFile(blocker)
	assert.NoError(t, readErr)
	assert.Equal(t, "x", string(data))
}

func TestWriteAppStateFailsWhenStatePathIsADirectory(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.Mkdir(StatePath(), 0o700))

	assert.ErrorContains(t, WriteAppState(&AppState{}), "writing app state")
}

func TestReadAppStateFailsWhenStatePathIsUnreadable(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.Mkdir(StatePath(), 0o700))

	state, err := ReadAppState()
	assert.Nil(t, state)
	assert.ErrorContains(t, err, "reading app state")
}

func TestReadAppStateFailsOnInvalidJSON(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.WriteFile(StatePath(), []byte("{not json"), 0o600))

	state, err := ReadAppState()
	assert.Nil(t, state)
	assert.ErrorContains(t, err, "parsing app state")
}

func TestReadAppStateFillsMissingChannelsMap(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.WriteFile(StatePath(), []byte(`{"instance_id":"0011AABB"}`), 0o600))

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, "0011AABB", state.InstanceID)
	assert.NotNil(t, state.Channels)
}

func TestInstanceIDPropagatesReadError(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.WriteFile(StatePath(), []byte("{not json"), 0o600))

	id, err := InstanceID()
	assert.Empty(t, id)
	assert.ErrorContains(t, err, "parsing app state")

	data, readErr := os.ReadFile(StatePath())
	assert.NoError(t, readErr)
	assert.Equal(t, "{not json", string(data))
}

func TestInstanceIDFailsWhenStateCannotBeSaved(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	assert.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	// The data dir sits under a regular file, so the state can be neither read
	// nor written; which of the two fails first depends on the platform.
	SetDataDir(filepath.Join(blocker, "aviary"))
	t.Cleanup(func() { SetDataDir("") })

	id, err := InstanceID()
	assert.Empty(t, id)
	assert.Error(t, err)
}

func TestMarkDisabledLeavesAlreadyDisabledMetadata(t *testing.T) {
	enabledAt := time.Date(2026, time.July, 13, 10, 0, 0, 0, time.UTC)
	disabledAt := enabledAt.Add(time.Hour)
	meta := ChannelMetadata{EnabledAt: enabledAt, DisabledAt: disabledAt}

	assert.False(t, meta.markDisabled(disabledAt.Add(time.Hour)))
	assert.Equal(t, disabledAt, meta.DisabledAt)
	assert.Equal(t, enabledAt, meta.EnabledAt)

	later := disabledAt.Add(2 * time.Hour)
	meta.EnabledAt = disabledAt.Add(time.Hour)
	assert.True(t, meta.markDisabled(later))
	assert.Equal(t, later, meta.DisabledAt)
}

func TestUpdateChannelMetadataStateNilNextConfigIsNoop(t *testing.T) {
	setupStoreDir(t)

	assert.NoError(t, UpdateChannelMetadataState(&config.Config{}, nil, time.Now()))
	_, err := os.Stat(StatePath())
	assert.True(t, os.IsNotExist(err), "state file should not be created")
}

func TestUpdateChannelMetadataStatePropagatesReadError(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.WriteFile(StatePath(), []byte("{not json"), 0o600))

	next := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "alerts"}}}}}
	err := UpdateChannelMetadataState(nil, next, time.Now())
	assert.ErrorContains(t, err, "parsing app state")
}

func TestUpdateChannelMetadataStateRecordsChannelDisabledOnFirstSight(t *testing.T) {
	setupStoreDir(t)

	disabledValue := false
	next := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{
		Type:    "slack",
		ID:      " alerts ",
		Enabled: &disabledValue,
	}}}}}
	now := time.Date(2026, time.July, 13, 12, 0, 0, 0, time.UTC)
	assert.NoError(t, UpdateChannelMetadataState(nil, next, now))

	state, err := ReadAppState()
	assert.NoError(t, err)
	meta, ok := state.Channels["bot/slack/alerts"]
	assert.True(t, ok)
	assert.Equal(t, now, meta.DisabledAt)
	assert.True(t, meta.EnabledAt.IsZero())
}

func TestUpdateChannelMetadataStateKeepsDisabledTimeForRemovedDisabledChannel(t *testing.T) {
	setupStoreDir(t)

	enabledAt := time.Date(2026, time.July, 13, 10, 0, 0, 0, time.UTC)
	disabledAt := enabledAt.Add(time.Hour)
	assert.NoError(t, WriteAppState(&AppState{Channels: map[string]ChannelMetadata{
		"bot/slack/alerts": {EnabledAt: enabledAt, DisabledAt: disabledAt},
	}}))

	// The previous config still lists the channel as enabled, but state already
	// records a later disable, so removing it must not move DisabledAt.
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "alerts"}}}}}
	assert.NoError(t, UpdateChannelMetadataState(prev, &config.Config{}, disabledAt.Add(time.Hour)))

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, disabledAt, state.Channels["bot/slack/alerts"].DisabledAt)
	assert.Equal(t, enabledAt, state.Channels["bot/slack/alerts"].EnabledAt)
}

func TestAdvanceModelCursorStartsAtZeroAndSavesNext(t *testing.T) {
	setupStoreDir(t)

	var seen []uint64
	cursor, err := AdvanceModelCursor("primary", func(c uint64) uint64 {
		seen = append(seen, c)
		return c + 1
	})
	assert.NoError(t, err)
	assert.Equal(t, uint64(0), cursor)
	assert.Equal(t, []uint64{0}, seen)

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, map[string]uint64{"primary": 1}, state.ModelCursors)
}

func TestAdvanceModelCursorAdvancesSavedCursorAndKeepsOtherState(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, WriteAppState(&AppState{
		InstanceID:   "ABCDEF01",
		ModelCursors: map[string]uint64{"primary": 3, "fallback": 7},
	}))

	var seen []uint64
	step := func(c uint64) uint64 {
		seen = append(seen, c)
		return (c + 1) % 5
	}
	cursor, err := AdvanceModelCursor("primary", step)
	assert.NoError(t, err)
	assert.Equal(t, uint64(3), cursor)
	cursor, err = AdvanceModelCursor("primary", step)
	assert.NoError(t, err)
	assert.Equal(t, uint64(4), cursor)
	cursor, err = AdvanceModelCursor("primary", step)
	assert.NoError(t, err)
	assert.Equal(t, uint64(0), cursor)
	assert.Equal(t, []uint64{3, 4, 0}, seen)

	state, err := ReadAppState()
	assert.NoError(t, err)
	assert.Equal(t, map[string]uint64{"primary": 1, "fallback": 7}, state.ModelCursors)
	assert.Equal(t, "ABCDEF01", state.InstanceID)
}

func TestAdvanceModelCursorUnchangedCursorDoesNotWrite(t *testing.T) {
	setupStoreDir(t)
	// Compact JSON, unlike WriteAppState's indented output, so any rewrite
	// would change the file's bytes.
	original := []byte(`{"model_cursors":{"primary":2}}`)
	assert.NoError(t, os.WriteFile(StatePath(), original, 0o600))

	var seen []uint64
	cursor, err := AdvanceModelCursor("primary", func(c uint64) uint64 {
		seen = append(seen, c)
		return c
	})
	assert.NoError(t, err)
	assert.Equal(t, uint64(2), cursor)
	assert.Equal(t, []uint64{2}, seen)

	data, err := os.ReadFile(StatePath())
	assert.NoError(t, err)
	assert.Equal(t, string(original), string(data))
}

func TestAdvanceModelCursorUnreadableStateStartsAtZeroWithoutSaving(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, os.WriteFile(StatePath(), []byte("{not json"), 0o600))

	var seen []uint64
	cursor, err := AdvanceModelCursor("primary", func(c uint64) uint64 {
		seen = append(seen, c)
		return c + 1
	})
	assert.ErrorContains(t, err, "parsing app state")
	assert.Equal(t, uint64(0), cursor)
	assert.Equal(t, []uint64{0}, seen)

	data, err := os.ReadFile(StatePath())
	assert.NoError(t, err)
	assert.Equal(t, "{not json", string(data))
}

func TestInstanceIDFailsWhenRandomBytesFail(t *testing.T) {
	setupStoreDir(t)
	orig := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("entropy unavailable") }
	t.Cleanup(func() { randRead = orig })

	id, err := InstanceID()
	assert.Empty(t, id)
	assert.ErrorContains(t, err, "create instance id: entropy unavailable")
	_, statErr := os.Stat(StatePath())
	assert.True(t, os.IsNotExist(statErr), "state file should not be created")
}

func TestInstanceIDFailsWhenGeneratedIDCannotBeSaved(t *testing.T) {
	setupStoreDir(t)
	orig := marshalAppState
	marshalAppState = func(*AppState) ([]byte, error) { return nil, errors.New("encode failed") }
	t.Cleanup(func() { marshalAppState = orig })

	id, err := InstanceID()
	assert.Empty(t, id)
	assert.ErrorContains(t, err, "marshaling app state: encode failed")
	_, statErr := os.Stat(StatePath())
	assert.True(t, os.IsNotExist(statErr), "state file should not be created")

	marshalAppState = orig
	id, err = InstanceID()
	assert.NoError(t, err)
	assert.Len(t, id, 8)
}

func TestWriteAppStateMarshalFailureKeepsExistingFile(t *testing.T) {
	setupStoreDir(t)
	assert.NoError(t, WriteAppState(&AppState{InstanceID: "AABBCCDD"}))
	orig := marshalAppState
	marshalAppState = func(*AppState) ([]byte, error) { return nil, errors.New("encode failed") }
	t.Cleanup(func() { marshalAppState = orig })

	err := WriteAppState(&AppState{InstanceID: "11223344"})
	assert.ErrorContains(t, err, "marshaling app state: encode failed")

	marshalAppState = orig
	state, readErr := ReadAppState()
	assert.NoError(t, readErr)
	assert.Equal(t, "AABBCCDD", state.InstanceID)
}
