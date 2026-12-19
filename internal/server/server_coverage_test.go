package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/projects"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/testenv"
)

func TestConfigureCLIProviders_NilAndInvalid(t *testing.T) {
	t.Cleanup(func() { configureCLIProviders(&config.Config{}) })
	logs := testenv.CaptureLogs(t, nil)

	configureCLIProviders(nil)
	assert.Empty(t, logs.String(), "a nil config is ignored")

	cfg := &config.Config{}
	cfg.Models.CLIDefinitions = map[string]any{"broken": make(chan int)}
	configureCLIProviders(cfg)
	assert.Contains(t, logs.String(), "providers reached through a CLI not applied")
	assert.Contains(t, logs.String(), "models.cli_definitions")
}

func TestServerProjectsAccessor(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := New(&config.Config{}, "tok")
	require.NotNil(t, srv.Projects())
	assert.Same(t, srv.projects, srv.Projects())
}

func TestNew_ProjectsInitFailureDisablesProjects(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.MkdirAll(filepath.Dir(store.StatePath()), 0o700))
	require.NoError(t, os.WriteFile(store.StatePath(), []byte("{not json"), 0o600))
	logs := testenv.CaptureLogs(t, nil)

	srv := New(&config.Config{}, "tok")
	assert.Nil(t, srv.Projects(), "projects stay off when their state cannot open")
	assert.Contains(t, logs.String(), "projects initialization failed")
	assert.NotContains(t, backgroundSubsystems(srv), "projects")
}

func TestNew_PrecompileMigrationErrorIsLogged(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.MkdirAll(filepath.Dir(config.DefaultPath()), 0o700))
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("agents: [\n  - name: bot\n    tasks: {"), 0o600))
	logs := testenv.CaptureLogs(t, nil)

	srv := New(&config.Config{}, "tok")
	require.NotNil(t, srv)
	assert.Contains(t, logs.String(), "failed to restore precompile")
}

func TestBroadcastHelpers(t *testing.T) {
	resetWSClients(t)
	received := make(chan wsEvent, 2)
	registerTestWSClient(t, received)

	broadcastProjectEvent(projects.ProjectEvent{Type: "project_update", Target: "acme/app", Agent: "bot"})
	broadcastSessionRemoved("bot", "s1")

	got := map[string]wsEvent{}
	for range 2 {
		select {
		case ev := <-received:
			got[ev.Type] = ev
		case <-time.After(5 * time.Second):
			t.Fatal("event was not delivered")
		}
	}
	assert.Equal(t, "acme/app", got["project_update"].Target)
	assert.Equal(t, "bot", got["project_update"].AgentID)
	assert.Equal(t, "bot", got["session_removed"].AgentID)
	assert.Equal(t, "s1", got["session_removed"].SessionID)
}

func TestRecordProjectsUsage(t *testing.T) {
	setupServerDataDir(t)

	recordProjectsUsage(domain.UsageRecord{Model: "test/x", InputTokens: 3})
	data, err := os.ReadFile(store.UsagePath())
	require.NoError(t, err)
	assert.Contains(t, string(data), `"test/x"`)

	// A directory where the log should be makes the append fail.
	require.NoError(t, os.Remove(store.UsagePath()))
	require.NoError(t, os.MkdirAll(store.UsagePath(), 0o700))
	logs := testenv.CaptureLogs(t, nil)
	recordProjectsUsage(domain.UsageRecord{Model: "test/x"})
	assert.Contains(t, logs.String(), "failed to record projects usage")
}

func TestCompileTaskForRun_UnknownTask(t *testing.T) {
	setupServerDataDir(t)
	_, err := compileTaskForRun(context.Background(), "nobody", "nothing")
	assert.Error(t, err)
}

func TestSyncLiveSkills(t *testing.T) {
	srv := &Server{cfg: &config.Config{}}
	assert.NotPanics(t, srv.syncLiveSkills)
}

func TestUpdateCodingSkills_NonReleaseVersion(t *testing.T) {
	assert.NoError(t, updateCodingSkills(context.Background(), "dev"))
}

func TestShutdownHTTP_ClosesRequestsPastTheWait(t *testing.T) {
	logs := testenv.CaptureLogs(t, nil)
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	srv := &http.Server{Handler: http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	reqErr := make(chan error, 1)
	go func() {
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Get("http://" + ln.Addr().String())
		if err == nil {
			_ = resp.Body.Close()
		}
		reqErr <- err
	}()
	<-entered

	var ended atomic.Bool
	shutdownHTTP(srv, func() { ended.Store(true) }, 10*time.Millisecond)
	assert.True(t, ended.Load(), "event streams end first")
	assert.ErrorIs(t, <-served, http.ErrServerClosed)
	assert.Error(t, <-reqErr, "the stuck request is closed")
	assert.Contains(t, logs.String(), "requests still running at shutdown")
}

func TestWaitBackground_GivesUpAfterLimit(t *testing.T) {
	logs := testenv.CaptureLogs(t, nil)
	var boot sync.WaitGroup
	boot.Add(1)
	defer boot.Done()
	start := time.Now()
	waitBackground(&boot, 10*time.Millisecond)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Contains(t, logs.String(), "background initialization still running at shutdown")
}

func TestListenSpecAndPrepareListener_TLSLoadFailure(t *testing.T) {
	dir := t.TempDir()
	srv := &Server{cfg: &config.Config{Server: config.ServerConfig{
		Port: 1,
		TLS:  &config.TLSConfig{Cert: filepath.Join(dir, "missing.crt"), Key: filepath.Join(dir, "missing.key")},
	}}}
	logs := testenv.CaptureLogs(t, nil)

	_, _, err := srv.listenSpec()
	assert.ErrorContains(t, err, "loading TLS")
	assert.Contains(t, logs.String(), "TLS configuration problem")

	current, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer current.Close() //nolint:errcheck
	next, err := srv.prepareListener(current)
	assert.ErrorContains(t, err, "loading TLS")
	assert.Nil(t, next)
}

func TestListenSpec_ExternalAccessBindsAllInterfaces(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS", "")
	srv := &Server{cfg: &config.Config{Server: config.ServerConfig{Port: 16677, NoTLS: true, ExternalAccess: true}}}
	addr, tlsCfg, err := srv.listenSpec()
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0:16677", addr)
	assert.Nil(t, tlsCfg)
}

func TestSameListenAddr_NonTCPAddress(t *testing.T) {
	assert.False(t, sameListenAddr(&net.UnixAddr{Name: "/tmp/aviary.sock", Net: "unix"}, "127.0.0.1:16677"))
	assert.False(t, sameListenAddr(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1}, "not-an-address"))
}

func TestDeliverToChannel_SessionError(t *testing.T) {
	setupServerDataDir(t)
	srv := &Server{
		cfg: &config.Config{Agents: []config.AgentConfig{{
			Name:     "bot",
			Channels: []config.ChannelConfig{{Name: "alerts"}},
		}}},
		channels: channels.NewManager(),
	}
	err := srv.deliverToChannel("bot", "alerts", "hello")
	assert.ErrorContains(t, err, `resolving channel "alerts" session`)
}

func TestLoadSessionDeliveries_ReadError(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows reports reading a file as a directory as not found, which
		// the loader treats as no configs; nothing inside agents/ fails it.
		t.Skip("no portable way to make reading agents/ fail on Windows")
	}
	setupServerDataDir(t)
	agentsDir := filepath.Join(store.DataDir(), store.DirAgents)
	require.NoError(t, os.RemoveAll(agentsDir))
	require.NoError(t, os.WriteFile(agentsDir, []byte("not a dir"), 0o600))
	logs := testenv.CaptureLogs(t, nil)

	srv := &Server{channels: channels.NewManager()}
	srv.loadSessionDeliveries()
	assert.Contains(t, logs.String(), "failed to load session channel configs")
}

func TestSampleProcesses(t *testing.T) {
	srv := &Server{channels: channels.NewManager(), sampler: NewProcSampler()}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		srv.sampleProcesses(ctx, time.Millisecond)
		close(done)
	}()
	require.Eventually(t, func() bool {
		_, ok := srv.sampler.Get(os.Getpid())
		return ok
	}, 10*time.Second, 5*time.Millisecond, "this process was never sampled")
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("sampler did not stop with its context")
	}
}

func TestChannelRouters_IgnoreUnknownAgents(t *testing.T) {
	setupServerDataDir(t)
	resetSlogForTest()
	srv := New(&config.Config{}, "tok")
	ctx := context.Background()

	srv.channelMessageRouter(ctx)("ghost", "slack", "alerts", stubChannel{}, channels.IncomingMessage{Type: "slack", Channel: "C1", Text: "hi"})
	srv.channelReactionRouter(ctx)("ghost", "slack", "alerts", stubChannel{}, channels.IncomingReaction{Channel: "C1", TargetMessageID: "m1", Emoji: "thumbsup"})

	sessions, err := agent.NewSessionManager().List("ghost")
	require.NoError(t, err)
	assert.Empty(t, sessions, "nothing is routed to an agent that is not configured")
}

// failingStatusChannel fails every assistant status update.
type failingStatusChannel struct{ *statusStubChannel }

func (c failingStatusChannel) SetAssistantProcessing(channel, threadTS, initiator string, processing bool) error {
	_ = c.statusStubChannel.SetAssistantProcessing(channel, threadTS, initiator, processing)
	return errors.New("status refused")
}

func TestHandleIncomingChannelMessage_LogsStoreAndStatusFailures(t *testing.T) {
	setupServerDataDir(t)
	resetSlogForTest()

	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("stub")}}}
	srv := New(cfg, "tok")
	srv.agents.Reconcile(cfg)
	t.Cleanup(func() {
		if runner, ok := srv.agents.Get("bot"); ok {
			runner.Wait()
		}
	})
	logs := testenv.CaptureLogs(t, nil)

	msg := channels.IncomingMessage{Type: "slack", Channel: "D123", ThreadTS: "1710000000.123456", From: "U123", Text: "hello"}
	// A corrupt channels file for the session makes recording the target fail.
	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", channelSessionNameForIncoming("bot", config.ChannelConfig{}, msg))
	require.NoError(t, err)
	path := store.SessionChannelsPath("bot", sess.ID)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("{corrupt"), 0o600))

	ch := failingStatusChannel{&statusStubChannel{}}
	srv.handleIncomingChannelMessage(context.Background(), "bot", "slack", "alerts", ch, msg)
	waitForAgentRuns(t, srv, "bot")

	assert.Eventually(t, func() bool {
		statuses := ch.snapshotStatuses()
		return len(statuses) >= 2 && statuses[len(statuses)-1] == "active"
	}, time.Second, 10*time.Millisecond, "the run still sets and clears its status")
	assert.Contains(t, logs.String(), "failed to update session channels config")
}

// stubServeHTTP replaces serveHTTP for the rest of the test.
func stubServeHTTP(t *testing.T, fn func(srv *http.Server, ln net.Listener) error) {
	t.Helper()
	orig := serveHTTP
	serveHTTP = fn
	t.Cleanup(func() { serveHTTP = orig })
}

// TestListenAndServe_ServerClosedOnItsOwnRebinds covers an HTTP server that
// stops without the loop asking it to: the loop binds the address again and
// keeps serving.
func TestListenAndServe_ServerClosedOnItsOwnRebinds(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var calls atomic.Int32
	stubServeHTTP(t, func(srv *http.Server, ln net.Listener) error {
		if calls.Add(1) == 1 {
			_ = ln.Close()
			return http.ErrServerClosed
		}
		return srv.Serve(ln)
	})

	port := freeTCPPort(t)
	srv := New(&config.Config{Server: config.ServerConfig{Port: port, NoTLS: true}}, "tok")
	_, stop := startTestServer(t, srv, port)
	assert.GreaterOrEqual(t, calls.Load(), int32(2), "the loop served again after the server closed")
	assert.NoError(t, stop())
}

func TestListenAndServe_ServeErrorIsReturned(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	boom := errors.New("serve failed")
	stubServeHTTP(t, func(_ *http.Server, ln net.Listener) error {
		_ = ln.Close()
		return boom
	})

	port := freeTCPPort(t)
	srv := New(&config.Config{Server: config.ServerConfig{Port: port, NoTLS: true}}, "tok")
	done, _ := launchTestServer(t, srv)
	select {
	case err := <-done:
		assert.ErrorIs(t, err, boom)
	case <-time.After(15 * time.Second):
		t.Fatal("server did not stop")
	}
}

// TestListenAndServe_ServeErrorDuringRotationClosesNextListener covers a
// server that fails while a listener rotation stops it: the new listener is
// closed and the error returned.
func TestListenAndServe_ServeErrorDuringRotationClosesNextListener(t *testing.T) {
	stubBootSideEffects(t, skipShippedSkills)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	boom := errors.New("serve failed late")
	stubServeHTTP(t, func(srv *http.Server, ln net.Listener) error {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return boom
	})

	port := freeTCPPort(t)
	srv := New(&config.Config{Server: config.ServerConfig{Port: port, NoTLS: true}}, "tok")
	done, _ := startTestServer(t, srv, port)

	next := freeTCPPort(t)
	srv.applyConfigReload(&config.Config{Server: config.ServerConfig{Port: next, NoTLS: true}})
	select {
	case err := <-done:
		assert.ErrorIs(t, err, boom)
	case <-time.After(15 * time.Second):
		t.Fatal("server did not stop")
	}
	require.Eventually(t, func() bool {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", next))
		if err != nil {
			return false
		}
		_ = ln.Close()
		return true
	}, 10*time.Second, 10*time.Millisecond, "the rotation's new listener was left open")
}

// registerTestWSClient registers a dashboard client whose events arrive on
// received.
func registerTestWSClient(t *testing.T, received chan<- wsEvent) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck
		for {
			var ev wsEvent
			if conn.ReadJSON(&ev) != nil {
				return
			}
			received <- ev
		}
	}))
	t.Cleanup(srv.Close)
	conn := mustDialWS(t, srv, "", nil)
	wsRegister(conn)
	t.Cleanup(func() { wsUnregister(conn) })
}
