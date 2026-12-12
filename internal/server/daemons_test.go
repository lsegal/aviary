package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/saferestart"
	"github.com/lsegal/aviary/internal/update"
)

// fakeDaemonChannels is a daemonChannelSource with canned statuses and logs.
type fakeDaemonChannels struct {
	statuses []channels.ChannelStatus
	history  map[string][]string
	live     chan string

	mu          sync.Mutex
	unsubCalls  int
	restartErr  error
	restartKeys []string
}

func (f *fakeDaemonChannels) List() []channels.ChannelStatus { return f.statuses }

func (f *fakeDaemonChannels) SubscribeLogs(key string) ([]string, <-chan string, func(), bool) {
	history, ok := f.history[key]
	if !ok {
		return nil, nil, nil, false
	}
	return history, f.live, func() {
		f.mu.Lock()
		f.unsubCalls++
		f.mu.Unlock()
	}, true
}

func (f *fakeDaemonChannels) Restart(_ context.Context, key string, _ func(string, string, string, channels.Channel, channels.IncomingMessage)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restartKeys = append(f.restartKeys, key)
	return f.restartErr
}

func (f *fakeDaemonChannels) unsubscribed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.unsubCalls
}

func newDaemonTestServer(t *testing.T, fake *fakeDaemonChannels) *Server {
	t.Helper()
	setupServerDataDir(t)
	resetSlogForTest()
	srv := New(&config.Config{}, "tok")
	if fake != nil {
		srv.daemonChannels = fake
	}
	return srv
}

func getDaemons(t *testing.T, srv *Server) []DaemonStatus {
	t.Helper()
	rr := httptest.NewRecorder()
	srv.daemonsHandler(rr, httptest.NewRequest(http.MethodGet, "/api/daemons", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	var daemons []DaemonStatus
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&daemons))
	return daemons
}

func TestDaemonsHandler_SelfEntry(t *testing.T) {
	srv := newDaemonTestServer(t, &fakeDaemonChannels{})
	srv.cfg.Server.Port = 18080
	srv.sampler.stats[os.Getpid()] = ProcStats{CPUPercent: 12.5, Status: "sleeping"}

	daemons := getDaemons(t, srv)
	require.Len(t, daemons, 1)
	self := daemons[0]
	assert.Equal(t, "aviary", self.Name)
	assert.Equal(t, os.Getpid(), self.PID)
	assert.Equal(t, ":18080", self.Addr)
	assert.Equal(t, 12.5, self.CPUPercent)
	assert.Equal(t, "sleeping", self.Status)
	assert.NotZero(t, self.RSSBytes)
	assert.False(t, self.Managed)
}

func TestDaemonsHandler_ChannelDaemons(t *testing.T) {
	// A listener that accepts gives a reachable external daemon address; a
	// closed listener's address gives an unreachable one.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close() //nolint:errcheck
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close() //nolint:errcheck
		}
	}()
	dead, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	deadAddr := dead.Addr().String()
	require.NoError(t, dead.Close())

	// Build the server first so its startup time does not count toward uptimes.
	fake := &fakeDaemonChannels{}
	srv := newDaemonTestServer(t, fake)
	chStarted := time.Now().Add(-90 * time.Second)
	daemonStarted := time.Now().Add(-2 * time.Hour)
	fake.statuses = []channels.ChannelStatus{
		{Key: "bot/slack/0", Type: "slack", ID: "T1", Started: chStarted},
		{Key: "bot/discord/0", Type: "discord", Started: chStarted, Error: "auth failed"},
		{Key: "bot/signal/0", Type: "signal", ID: "+1", Started: chStarted,
			Daemon: &channels.DaemonInfo{PID: 4242, Addr: "127.0.0.1:7583", Started: daemonStarted}},
		// Second channel sharing the same subprocess is skipped.
		{Key: "bot/signal/1", Type: "signal", ID: "+1", Started: chStarted,
			Daemon: &channels.DaemonInfo{PID: 4242, Addr: "127.0.0.1:7583", Started: daemonStarted}},
		// Running daemon with no sampled stats and no start time.
		{Key: "other/signal/0", Type: "signal", ID: "+2", Started: chStarted,
			Daemon: &channels.DaemonInfo{PID: 5151}},
		// Managed daemons not yet running dedupe by type+id.
		{Key: "a/signal/0", Type: "signal", ID: "+3", Started: chStarted, Daemon: &channels.DaemonInfo{}},
		{Key: "b/signal/0", Type: "signal", ID: "+3", Started: chStarted, Daemon: &channels.DaemonInfo{}},
		// Managed daemon that failed to launch reports its error.
		{Key: "c/signal/0", Type: "signal", ID: "+7", Started: chStarted,
			Daemon: &channels.DaemonInfo{Error: "signal-cli exited (exit status 1): fatal: account not registered"}},
		{Key: "ext/signal/0", Type: "signal", ID: "+4", Started: chStarted,
			Daemon: &channels.DaemonInfo{Addr: ln.Addr().String(), External: true}},
		{Key: "ext/signal/1", Type: "signal", ID: "+5", Started: chStarted,
			Daemon: &channels.DaemonInfo{Addr: deadAddr, External: true}},
		{Key: "ext/signal/2", Type: "signal", ID: "+6", Started: chStarted,
			Daemon: &channels.DaemonInfo{External: true}},
	}
	srv.sampler.stats[4242] = ProcStats{CPUPercent: 3.5, RSSBytes: 2048, Status: "sleeping"}

	daemons := getDaemons(t, srv)
	byName := map[string]DaemonStatus{}
	var names []string
	for _, d := range daemons[1:] {
		byName[d.Name] = d
		names = append(names, d.Name)
	}
	assert.Equal(t, []string{
		"a/signal/0", "bot/discord/0", "bot/signal/0", "bot/slack/0", "c/signal/0",
		"ext/signal/0", "ext/signal/1", "ext/signal/2", "other/signal/0",
	}, names)

	slack := byName["bot/slack/0"]
	assert.Equal(t, "slack", slack.Type)
	assert.Equal(t, "running", slack.Status)
	assert.Equal(t, -1.0, slack.CPUPercent)
	assert.Equal(t, chStarted.UTC().Format(time.RFC3339), slack.Started)
	assert.Equal(t, "1m30s", slack.Uptime)
	assert.False(t, slack.Managed)

	discord := byName["bot/discord/0"]
	assert.Equal(t, "error", discord.Status)
	assert.Equal(t, "auth failed", discord.Error)

	sig := byName["bot/signal/0"]
	assert.Equal(t, 4242, sig.PID)
	assert.Equal(t, "127.0.0.1:7583", sig.Addr)
	assert.True(t, sig.Managed)
	assert.Equal(t, daemonStarted.UTC().Format(time.RFC3339), sig.Started)
	assert.Equal(t, "2h0m", sig.Uptime)
	assert.Equal(t, 3.5, sig.CPUPercent)
	assert.Equal(t, uint64(2048), sig.RSSBytes)
	assert.Equal(t, "sleeping", sig.Status)

	other := byName["other/signal/0"]
	assert.Equal(t, 5151, other.PID)
	assert.Equal(t, chStarted.UTC().Format(time.RFC3339), other.Started)
	assert.Equal(t, -1.0, other.CPUPercent)
	assert.Equal(t, "running", other.Status)

	assert.Equal(t, "starting", byName["a/signal/0"].Status)
	assert.True(t, byName["a/signal/0"].Managed)
	assert.Empty(t, byName["a/signal/0"].Error)

	failed := byName["c/signal/0"]
	assert.Equal(t, "error", failed.Status)
	assert.Equal(t, "signal-cli exited (exit status 1): fatal: account not registered", failed.Error)
	assert.True(t, failed.Managed)

	assert.Equal(t, "connected", byName["ext/signal/0"].Status)
	assert.False(t, byName["ext/signal/0"].Managed)
	assert.Equal(t, "unreachable", byName["ext/signal/1"].Status)
	assert.Equal(t, "running", byName["ext/signal/2"].Status)
}

func TestDaemonsHandler_StableOrderAndSharedDaemonAgents(t *testing.T) {
	started := time.Now()
	shared := &channels.DaemonInfo{PID: 4242, Addr: "127.0.0.1:7583", Started: started}
	statuses := []channels.ChannelStatus{
		{Key: "bot/signal/+15550000001", Agent: "bot", Type: "signal", ID: "+15550000001", Started: started, Daemon: shared},
		{Key: "bot/signal/+15550000002", Agent: "bot", Type: "signal", ID: "+15550000002", Started: started,
			Daemon: &channels.DaemonInfo{PID: 5151, Started: started}},
		{Key: "bot2/signal/+15550000001", Agent: "bot2", Type: "signal", ID: "+15550000001", Started: started, Daemon: shared},
		{Key: "bot2/signal/+15550000003", Agent: "bot2", Type: "signal", ID: "+15550000003", Started: started,
			Daemon: &channels.DaemonInfo{}},
		{Key: "bot3/signal/+15550000003", Agent: "bot3", Type: "signal", ID: "+15550000003", Started: started,
			Daemon: &channels.DaemonInfo{}},
	}
	type entry struct {
		Name   string
		Agents []string
	}
	want := []entry{
		{"aviary", nil},
		{"bot/signal/+15550000001", []string{"bot", "bot2"}},
		{"bot/signal/+15550000002", []string{"bot"}},
		{"bot2/signal/+15550000003", []string{"bot2", "bot3"}},
	}

	// Every ordering of the source list produces the same response, so the
	// shared daemon keeps one name and lists both agents.
	for _, order := range [][]int{{0, 1, 2, 3, 4}, {4, 3, 2, 1, 0}, {2, 4, 0, 3, 1}} {
		fake := &fakeDaemonChannels{}
		for _, i := range order {
			fake.statuses = append(fake.statuses, statuses[i])
		}
		var got []entry
		for _, d := range getDaemons(t, newDaemonTestServer(t, fake)) {
			got = append(got, entry{d.Name, d.Agents})
		}
		assert.Equal(t, want, got, "order %v", order)
	}
}

// nonFlushingWriter is an http.ResponseWriter without http.Flusher.
type nonFlushingWriter struct {
	header http.Header
	code   int
	body   strings.Builder
}

func (w *nonFlushingWriter) Header() http.Header         { return w.header }
func (w *nonFlushingWriter) Write(b []byte) (int, error) { return w.body.Write(b) }
func (w *nonFlushingWriter) WriteHeader(code int)        { w.code = code }

func TestDaemonLogsHandler_StreamingNotSupported(t *testing.T) {
	fake := &fakeDaemonChannels{history: map[string][]string{"bot/signal/0": {"old"}}}
	srv := newDaemonTestServer(t, fake)

	w := &nonFlushingWriter{header: http.Header{}}
	srv.daemonLogsHandler(w, httptest.NewRequest(http.MethodGet, "/api/daemons/logs?key=bot/signal/0", nil))
	assert.Equal(t, http.StatusInternalServerError, w.code)
	assert.Contains(t, w.body.String(), "streaming not supported")
	assert.Equal(t, 1, fake.unsubscribed())
}

func TestDaemonLogsHandler_StreamsUntilCancelled(t *testing.T) {
	fake := &fakeDaemonChannels{
		history: map[string][]string{"bot/signal/0": {"first line", `say "hi"`}},
		live:    make(chan string),
	}
	srv := newDaemonTestServer(t, fake)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/daemons/logs?key=bot/signal/0", nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		srv.daemonLogsHandler(rr, req)
		close(done)
	}()

	fake.live <- "live line" // blocks until the handler is reading live lines
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return after context cancel")
	}

	assert.Equal(t, "text/event-stream", rr.Header().Get("Content-Type"))
	assert.Equal(t, "no-cache", rr.Header().Get("Cache-Control"))
	assert.Equal(t, "data: \"first line\"\n\ndata: \"say \\\"hi\\\"\"\n\ndata: \"live line\"\n\n", rr.Body.String())
	assert.Equal(t, 1, fake.unsubscribed())
}

func TestDaemonLogsHandler_LiveChannelClosed(t *testing.T) {
	live := make(chan string, 1)
	live <- "last"
	close(live)
	fake := &fakeDaemonChannels{history: map[string][]string{"k": nil}, live: live}
	srv := newDaemonTestServer(t, fake)

	rr := httptest.NewRecorder()
	srv.daemonLogsHandler(rr, httptest.NewRequest(http.MethodGet, "/api/daemons/logs?key=k", nil))
	assert.Equal(t, "data: \"last\"\n\n", rr.Body.String())
	assert.Equal(t, 1, fake.unsubscribed())
}

func postRestart(srv *Server, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	srv.daemonRestartHandler(rr, httptest.NewRequest(http.MethodPost, "/api/daemons/restart", strings.NewReader(body)))
	return rr
}

func withRuntime(srv *Server) {
	srv.runCtx = context.Background()
	srv.msgFn = ignoreChannelMessage
}

func TestDaemonRestartHandler_InvalidJSON(t *testing.T) {
	srv := newDaemonTestServer(t, nil)
	rr := postRestart(srv, "{not json")
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "invalid JSON body")
}

// #2751: restarting the Aviary Server card takes the gear menu's safe
// restart, which holds new jobs, checkpoints running ones, and can be canceled
// while it waits, instead of an immediate hard restart.
func TestDaemonRestartHandler_SelfRestartIsSafe(t *testing.T) {
	srv, p, _ := setupSafeRestart(t, "1.2.3", update.CheckResult{})
	p.setJobs([]saferestart.Job{{Source: "projects", ID: "o/r#1"}})
	release, err := saferestart.MCPCalls.Acquire(context.Background())
	require.NoError(t, err)

	rr := postRestart(srv, `{"key":"aviary"}`)
	assert.Equal(t, http.StatusAccepted, rr.Code)
	var st saferestart.Status
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &st))
	assert.Equal(t, saferestart.PhaseWaiting, st.Phase)
	assert.Equal(t, saferestart.WhenNow, st.When)
	assert.True(t, st.Held)
	assert.Empty(t, srv.hardRestartCh)

	// A second click while the restart waits replaces it, still answering 202.
	rr = postRestart(srv, `{"key":"aviary"}`)
	assert.Equal(t, http.StatusAccepted, rr.Code)

	release()
	waitReexec(t, srv)
	_, markers := p.snapshot()
	require.Len(t, markers, 1, "running jobs are checkpointed before the restart")
	assert.Empty(t, srv.hardRestartCh)
}

func TestDaemonRestartHandler_SelfRestartCanBeCanceled(t *testing.T) {
	srv, p, _ := setupSafeRestart(t, "1.2.3", update.CheckResult{})
	release, err := saferestart.MCPCalls.Acquire(context.Background())
	require.NoError(t, err)

	rr := postRestart(srv, `{"key":"aviary"}`)
	require.Equal(t, http.StatusAccepted, rr.Code)
	st, err := srv.requestRestart(context.Background(), saferestart.Request{Cancel: true})
	require.NoError(t, err)
	assert.Equal(t, saferestart.PhaseIdle, st.Phase)

	release()
	select {
	case <-srv.reexecCh:
		t.Fatal("a canceled restart still ran")
	case <-time.After(50 * time.Millisecond):
	}
	held, markers := p.snapshot()
	assert.Equal(t, []bool{true, false}, held)
	assert.Empty(t, markers)
	assert.Empty(t, srv.hardRestartCh)
}

func TestDaemonRestartHandler_SelfRestartInProgress(t *testing.T) {
	srv, _, _ := setupSafeRestart(t, "1.2.3", update.CheckResult{})
	srv.restart.mu.Lock()
	srv.restart.status.Phase = saferestart.PhaseUpdating
	srv.restart.mu.Unlock()

	rr := postRestart(srv, `{"key":"aviary"}`)
	assert.Equal(t, http.StatusConflict, rr.Code)
	assert.Contains(t, rr.Body.String(), "already in progress")
	assert.Empty(t, srv.hardRestartCh)
}

func TestDaemonRestartHandler_RuntimeNotInitialized(t *testing.T) {
	fake := &fakeDaemonChannels{statuses: []channels.ChannelStatus{
		{Key: "bot/signal/0", Daemon: &channels.DaemonInfo{PID: 1}},
	}}
	srv := newDaemonTestServer(t, fake)
	rr := postRestart(srv, `{"key":"bot/signal/0"}`)
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Empty(t, fake.restartKeys)
}

func TestDaemonRestartHandler_NotRestartable(t *testing.T) {
	fake := &fakeDaemonChannels{statuses: []channels.ChannelStatus{
		{Key: "bot/slack/0"},
		{Key: "bot/signal/ext", Daemon: &channels.DaemonInfo{External: true}},
		{Key: "bot/signal/0", Daemon: &channels.DaemonInfo{PID: 1}},
	}}
	srv := newDaemonTestServer(t, fake)
	withRuntime(srv)
	for _, key := range []string{"bot/slack/0", "bot/signal/ext", "missing"} {
		rr := postRestart(srv, `{"key":"`+key+`"}`)
		assert.Equal(t, http.StatusBadRequest, rr.Code, key)
		assert.Contains(t, rr.Body.String(), "daemon not restartable", key)
	}
	assert.Empty(t, fake.restartKeys)
}

func TestDaemonRestartHandler_RestartError(t *testing.T) {
	fake := &fakeDaemonChannels{
		statuses:   []channels.ChannelStatus{{Key: "bot/signal/0", Daemon: &channels.DaemonInfo{}}},
		restartErr: errors.New("channel bot/signal/0 not found"),
	}
	srv := newDaemonTestServer(t, fake)
	withRuntime(srv)
	rr := postRestart(srv, `{"key":"bot/signal/0"}`)
	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Contains(t, rr.Body.String(), "channel bot/signal/0 not found")
	assert.Equal(t, []string{"bot/signal/0"}, fake.restartKeys)
}

func TestDaemonRestartHandler_Success(t *testing.T) {
	fake := &fakeDaemonChannels{statuses: []channels.ChannelStatus{
		{Key: "bot/slack/0"},
		{Key: "bot/signal/0", Daemon: &channels.DaemonInfo{PID: 99}},
	}}
	srv := newDaemonTestServer(t, fake)
	withRuntime(srv)
	rr := postRestart(srv, `{"key":"bot/signal/0"}`)
	assert.Equal(t, http.StatusAccepted, rr.Code)
	assert.JSONEq(t, `{"status":"restarting"}`, rr.Body.String())
	assert.Equal(t, []string{"bot/signal/0"}, fake.restartKeys)
	assert.Empty(t, srv.hardRestartCh)
}
