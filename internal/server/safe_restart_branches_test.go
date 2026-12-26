package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/saferestart"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/testenv"
	"github.com/lsegal/aviary/internal/update"
)

// hotReloadCall is one call of a fake waitHotReload.
type hotReloadCall struct {
	since    int
	canceled bool
}

// fakeHotReloadWait replaces waitHotReload. With block set, each wait lasts
// until its ctx ends; otherwise it returns result at once. Every finished
// wait is sent on the returned channel.
func fakeHotReloadWait(t *testing.T, block bool, result update.HotReloadResult) <-chan hotReloadCall {
	t.Helper()
	calls := make(chan hotReloadCall, 4)
	waitHotReload = func(ctx context.Context, _ string, since int, _ update.HotReloadWait) update.HotReloadResult {
		if block {
			<-ctx.Done()
		}
		calls <- hotReloadCall{since: since, canceled: ctx.Err() != nil}
		return result
	}
	return calls
}

func nextHotReloadCall(t *testing.T, calls <-chan hotReloadCall) hotReloadCall {
	t.Helper()
	select {
	case c := <-calls:
		return c
	case <-time.After(2 * time.Second):
		t.Fatal("waitHotReload never returned")
		return hotReloadCall{}
	}
}

func assertNoReexec(t *testing.T, srv *Server) {
	t.Helper()
	select {
	case <-srv.reexecCh:
		t.Fatal("a re-exec was requested")
	case <-time.After(50 * time.Millisecond):
	}
}

// A newer pull replaces the wait for an earlier one, and the earlier wait's
// end restarts nothing; a server shutting down ends the newer wait too.
func TestAwaitHotReload_NewerPullAndShutdownEndTheWait(t *testing.T) {
	srv, _, log := setupSafeRestart(t, "dev", update.CheckResult{})
	logs := testenv.CaptureLogs(t, nil)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	srv.runCtx = ctx
	calls := fakeHotReloadWait(t, true, update.HotReloadResult{Reason: "refused"})
	res := update.GitPullResult{To: "bbb2222", Supervised: true}

	srv.awaitHotReload("/hot", 3, saferestart.WhenNow, res)
	srv.awaitHotReload("/hot", 4, saferestart.WhenNow, res)
	first := nextHotReloadCall(t, calls)
	assert.Equal(t, 3, first.since, "the earlier wait ends first")
	assert.True(t, first.canceled)

	stop()
	second := nextHotReloadCall(t, calls)
	assert.Equal(t, 4, second.since)
	assert.True(t, second.canceled, "shutting down ends the wait")

	assertNoReexec(t, srv)
	assert.NotContains(t, logs.String(), "needs a full restart", "an abandoned wait has no verdict")
	assert.Empty(t, *log)
	assert.Equal(t, saferestart.PhaseIdle, srv.RestartStatus().Phase)
}

// Without the dev supervisor a restart would run the old binary again, so a
// failed hot reload only logs that a restart is needed.
func TestAwaitHotReload_FailedReloadUnsupervisedDoesNotRestart(t *testing.T) {
	srv, _, log := setupSafeRestart(t, "dev", update.CheckResult{})
	logs := testenv.CaptureLogs(t, nil)
	calls := fakeHotReloadWait(t, false, update.HotReloadResult{Reason: "forgo refused the reload"})

	srv.awaitHotReload("/hot", 1, saferestart.WhenNow, update.GitPullResult{To: "bbb2222"})
	assert.False(t, nextHotReloadCall(t, calls).canceled)
	waitForLog(t, logs, "dev update needs a full restart")
	assert.Contains(t, logs.String(), "forgo refused the reload")

	assertNoReexec(t, srv)
	assert.Empty(t, *log, "nothing is checkpointed")
	assert.False(t, saferestart.Held())
	assert.Equal(t, saferestart.PhaseIdle, srv.RestartStatus().Phase)
}

// A failed hot reload whose restart cannot start, because another restart is
// already updating, logs why and leaves that restart alone.
func TestAwaitHotReload_RestartRefusedAfterFailedReload(t *testing.T) {
	srv, _, log := setupSafeRestart(t, "dev", update.CheckResult{})
	logs := testenv.CaptureLogs(t, nil)
	srv.restart.mu.Lock()
	srv.restart.status = saferestart.Status{Phase: saferestart.PhaseUpdating, Version: "v9"}
	srv.restart.mu.Unlock()
	calls := fakeHotReloadWait(t, false, update.HotReloadResult{Reason: "build failed"})

	srv.awaitHotReload("/hot", 1, saferestart.WhenNow, update.GitPullResult{To: "bbb2222", Supervised: true})
	nextHotReloadCall(t, calls)
	waitForLog(t, logs, "restarting after a failed hot reload")
	assert.Contains(t, logs.String(), "a restart is already in progress")

	assertNoReexec(t, srv)
	assert.Empty(t, *log)
	st := srv.RestartStatus()
	assert.Equal(t, saferestart.PhaseUpdating, st.Phase)
	assert.Equal(t, "v9", st.Version, "the restart in progress is not replaced")
}

// A server whose run ends while a restart waits on in-flight MCP calls stops
// waiting without taking the restart lock.
func TestDrainMCPCalls_ServerStopsDuringDrain(t *testing.T) {
	srv, _, _ := setupSafeRestart(t, "1.2.3", update.CheckResult{})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	srv.runCtx = ctx
	gate := saferestart.NewGate()
	gate.SetTimings(time.Hour, time.Hour, 0)
	release, err := gate.Acquire(context.Background())
	require.NoError(t, err)
	defer release()

	unlocked := make(chan func(), 1)
	go func() { unlocked <- srv.drainMCPCalls(make(chan struct{}), gate) }()
	require.Eventually(t, func() bool { return srv.RestartStatus().Phase == saferestart.PhaseDraining }, 2*time.Second, 5*time.Millisecond)
	stop()
	select {
	case unlock := <-unlocked:
		assert.Nil(t, unlock, "a stopped server takes no restart lock")
	case <-time.After(2 * time.Second):
		t.Fatal("drainMCPCalls kept waiting after the server stopped")
	}
	assert.Equal(t, 1, gate.Active(), "the in-flight call is untouched")
}

// failingParticipant fails every checkpoint.
type failingParticipant struct{ fakeParticipant }

func (*failingParticipant) Checkpoint(context.Context, saferestart.Marker) error {
	return errors.New("disk full")
}

// A failed checkpoint or restart marker is logged, but the restart still
// re-execs: the jobs resume from their own state either way.
func TestPerformRestart_CheckpointAndMarkerFailuresStillRestart(t *testing.T) {
	srv, _, log := setupSafeRestart(t, "1.2.3", update.CheckResult{})
	logs := testenv.CaptureLogs(t, nil)
	saferestart.Register("failing", &failingParticipant{})
	t.Cleanup(func() { saferestart.Unregister("failing") })
	notDir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notDir, nil, 0o600))
	store.SetDataDir(filepath.Join(notDir, "data"))

	require.NoError(t, srv.performRestart(context.Background(), saferestart.Status{}))
	waitReexec(t, srv)
	assert.Contains(t, logs.String(), "shutdown checkpoint")
	assert.Contains(t, logs.String(), "disk full")
	assert.Contains(t, logs.String(), "writing restart marker")
	assert.Equal(t, []string{"checkpoint"}, *log, "the other participants still checkpoint")
	assert.Equal(t, "/opt/aviary/bin/aviary", srv.ReexecPath())
}

// A restart that stays in progress past autoUpdateWait ends the round, so the
// next round checks again for a newer update.
func TestAutoApply_GivesUpWaitingForRestartInProgress(t *testing.T) {
	srv, _, log := setupSafeRestart(t, "1.2.3", update.CheckResult{})
	orig := autoUpdateWait
	autoUpdateWait = 30 * time.Millisecond
	t.Cleanup(func() { autoUpdateWait = orig })
	srv.restart.mu.Lock()
	srv.restart.status = saferestart.Status{Phase: saferestart.PhaseUpdating}
	srv.restart.mu.Unlock()

	applied := srv.autoApply(context.Background(), update.CheckResult{LatestVersion: "v1.3.0", UpgradeAvailable: true})
	assert.False(t, applied)
	auto := srv.RestartStatus().AutoUpdate
	require.NotNil(t, auto)
	assert.Equal(t, "v1.3.0", auto.Version)
	assert.Equal(t, saferestart.AutoWaitingRestart, auto.State)
	assert.Empty(t, *log, "nothing is installed")
	assert.Equal(t, saferestart.PhaseUpdating, srv.RestartStatus().Phase)
}
