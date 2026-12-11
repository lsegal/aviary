package agent

import (
	"bytes"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/store"
)

// A reconcile resolving a provider (which reads the credential store and can
// refresh an OAuth token over the network) must not hold up List or Get, which
// agent_list and every agent lookup call (issue #1710).
func TestManager_ListDoesNotWaitOnReconcile(t *testing.T) {
	var block atomic.Bool
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	factory := llm.NewFactory(func(string) (string, error) {
		if block.Load() {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		}
		return "key", nil
	}, nil)
	mgr := NewManager(factory)
	t.Cleanup(mgr.WaitRecovery)
	// Cleanups run last-registered first: release a blocked reconcile
	// before waiting on recoveries that may queue behind it.
	var releaseOnce sync.Once
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseAll)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("openai/gpt-5")}}})

	block.Store(true)
	reconciled := make(chan struct{})
	go func() {
		defer close(reconciled)
		mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("openai/gpt-5.5")}}})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("reconcile never resolved the provider")
	}

	listed := make(chan []*domain.Agent, 1)
	go func() {
		if _, ok := mgr.Get("bot"); !ok {
			listed <- nil
			return
		}
		listed <- mgr.List()
	}()
	select {
	case agents := <-listed:
		require.NotEmpty(t, agents)
		assert.Equal(t, "openai/gpt-5", agents[0].Model, "List serves the running agents while the reconcile is under way")
	case <-time.After(2 * time.Second):
		t.Fatal("List waited on a reconcile resolving a provider")
	}

	block.Store(false)
	releaseAll()
	select {
	case <-reconciled:
	case <-time.After(5 * time.Second):
		t.Fatal("reconcile did not finish")
	}
	runner, ok := mgr.Get("bot")
	require.True(t, ok)
	assert.Equal(t, "openai/gpt-5.5", runner.Agent().Model)
}

func TestSessionManager_ListReusesUnchangedSessionFiles(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	sess, err := sm.GetOrCreateNamed("cached", "alpha")
	require.NoError(t, err)
	require.NoError(t, AppendMessageToSession("cached", sess.ID, domain.MessageRoleUser, "hello"))

	list, err := sm.List("cached")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "alpha", list[0].Name)

	// Rewrite the file to the same size and modification time: List serves
	// the session it already parsed instead of reading the file again.
	path := store.SessionPath("cached", sess.ID)
	info, err := os.Stat(path)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), `"name":"alpha"`)
	require.NoError(t, os.WriteFile(path, bytes.Replace(data, []byte(`"name":"alpha"`), []byte(`"name":"omega"`), 1), 0o600))
	require.NoError(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
	list, err = sm.List("cached")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "alpha", list[0].Name, "an unchanged file is not parsed again")

	// An append changes the file, so List parses it again.
	require.NoError(t, AppendMessageToSession("cached", sess.ID, domain.MessageRoleAssistant, "hi"))
	list, err = sm.List("cached")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "omega", list[0].Name)
	require.NotNil(t, list[0].LastMessageAt)

	// The title comes from the session's metadata file on every call.
	require.NoError(t, store.UpdateSessionMeta(store.SessionMetaPath("cached", sess.ID), func(m *store.SessionMeta) { m.Title = "Renamed" }))
	list, err = sm.List("cached")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "Renamed", list[0].Title)

	// A deleted session is no longer listed.
	require.NoError(t, os.Remove(path))
	list, err = sm.List("cached")
	require.NoError(t, err)
	assert.Empty(t, list)
}

// BenchmarkSessionManagerList lists an agent with many long sessions, as
// session_list and channel_sessions do on every web UI load (issue #1710).
func BenchmarkSessionManagerList(b *testing.B) {
	dir := b.TempDir()
	store.SetDataDir(dir)
	b.Cleanup(func() { store.SetDataDir(testDataDir) })
	sm := NewSessionManager()
	for i := range 100 {
		sess, err := sm.GetOrCreateNamed("bench", fmt.Sprintf("chat-%d", i))
		require.NoError(b, err)
		for j := range 100 {
			require.NoError(b, AppendMessageToSession("bench", sess.ID, domain.MessageRoleUser, fmt.Sprintf("message %d with some text to parse", j)))
		}
	}
	b.ResetTimer()
	for b.Loop() {
		list, err := sm.List("bench")
		require.NoError(b, err)
		require.Len(b, list, 100)
	}
}
