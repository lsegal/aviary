package sessiontarget

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// blockSessionsDir puts a file where agentName's sessions directory goes, so
// creating or listing its sessions fails.
func blockSessionsDir(t *testing.T, agentName string) {
	t.Helper()
	dir := filepath.Join(store.AgentDir(agentName), "sessions")
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, []byte("not a directory"), 0o600))
}

// failListing makes listing sessions fail with errList for the rest of the
// test.
func failListing(t *testing.T) {
	t.Helper()
	orig := listSessions
	listSessions = func(string) ([]*domain.Session, error) { return nil, errList }
	t.Cleanup(func() { listSessions = orig })
}

var errList = errors.New("listing sessions: disk gone")

// removeOnRelease removes the session file of victim as soon as the first
// session is removed, as a concurrent delete would, and restores the observer
// afterwards.
func removeOnRelease(t *testing.T, victim string) {
	t.Helper()
	path := store.FindSessionPath("bot", victim)
	require.NotEmpty(t, path)
	agent.SetSessionRemovedObserver(func(_, sessionID string) {
		if sessionID != victim {
			_ = os.Remove(path)
		}
	})
	t.Cleanup(func() { agent.SetSessionRemovedObserver(nil) })
}

func TestEnsureChannelSessionCreateError(t *testing.T) {
	setupStore(t)
	blockSessionsDir(t, "bot")

	sess, err := EnsureChannel("bot", config.ChannelConfig{Type: "slack", ID: "ws"}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating session")
	assert.Nil(t, sess)
}

func TestEnsureChannelTargetWriteError(t *testing.T) {
	setupStore(t)
	cc := config.ChannelConfig{Type: "slack", ID: "ws", DeliverTo: "C1"}
	// A directory where the delivery sidecar goes makes its write fail.
	require.NoError(t, os.MkdirAll(store.SessionChannelsPath("bot", cc.SessionName()), 0o700))

	sess, err := EnsureChannel("bot", cc, nil)

	require.Error(t, err)
	assert.Nil(t, sess)
	assert.NotEmpty(t, store.FindSessionPath("bot", cc.SessionName()), "the session itself was created")
	assert.False(t, agent.HasSessionMediaDelivery("bot", cc.SessionName()), "a failed write registers nothing")
}

func TestChannelSessionsListError(t *testing.T) {
	setupStore(t)
	failListing(t)
	a := config.AgentConfig{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "ws"}}}

	sessions, err := ChannelSessions(a, 0)

	require.ErrorIs(t, err, errList)
	assert.Nil(t, sessions)
}

func TestReleaseChannelDeleteError(t *testing.T) {
	setupStore(t)
	a := config.AgentConfig{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "ws"}}}
	own, err := EnsureChannel("bot", a.Channels[0], nil)
	require.NoError(t, err)
	conv := conversation(t, "bot", "slack:C9", store.SessionChannel{Type: "slack", ConfiguredID: "ws", ID: "C9"})
	removeOnRelease(t, conv.ID)

	err = ReleaseChannel(a, 0, true)

	require.Error(t, err, "a conversation that vanished mid-release stops it")
	assert.Contains(t, err.Error(), conv.ID)
	assert.Empty(t, store.FindSessionPath("bot", own.ID), "the own session was deleted first")
}

func TestReleaseChannelArchiveError(t *testing.T) {
	setupStore(t)
	a := config.AgentConfig{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "ws", Name: "Team"}}}
	own, err := EnsureChannel("bot", a.Channels[0], nil)
	require.NoError(t, err)
	conv := conversation(t, "bot", "slack:C9", store.SessionChannel{Type: "slack", ConfiguredID: "ws", ID: "C9"})
	removeOnRelease(t, conv.ID)

	err = ReleaseChannel(a, 0, false)

	require.Error(t, err, "a conversation that vanished mid-release stops it")
	assert.Contains(t, err.Error(), conv.ID)
	all, listErr := agent.NewSessionManager().List("bot")
	require.NoError(t, listErr)
	require.Len(t, all, 1, "only the archived own session remains")
	assert.Equal(t, "Team (archived)", all[0].Title)
	assert.Empty(t, store.FindSessionPath("bot", own.ID))
}

func TestRekeyChannelsListError(t *testing.T) {
	setupStore(t)
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{Type: "signal", ID: "phone"}}}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{{Type: "signal", ID: "+1555"}}}}}
	own, err := EnsureChannel("bot", prev.Agents[0].Channels[0], nil)
	require.NoError(t, err)
	failListing(t)

	err = RekeyChannels(prev, next)

	require.ErrorIs(t, err, errList)
	assert.NotEmpty(t, store.FindSessionPath("bot", own.ID), "nothing moved")
}

func TestRekeyChannelsMoveError(t *testing.T) {
	setupStore(t)
	pc := config.ChannelConfig{Type: "signal", ID: "phone"}
	nc := config.ChannelConfig{Type: "signal", ID: "+1555"}
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{pc}}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Channels: []config.ChannelConfig{nc}}}}
	own, err := EnsureChannel("bot", pc, nil)
	require.NoError(t, err)
	// A directory where the moved session's delivery sidecar goes makes the
	// move fail.
	require.NoError(t, os.MkdirAll(store.SessionChannelsPath("bot", nc.SessionName()), 0o700))

	err = RekeyChannels(prev, next)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "moving session")
	assert.NotEmpty(t, store.FindSessionPath("bot", own.ID), "the old session stays in place")
}
