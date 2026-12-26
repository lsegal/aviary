// Package server implements the Aviary HTTPS server.
package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/slack-go/slack"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/browser"
	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/codingskills"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/notify"
	"github.com/lsegal/aviary/internal/projects"
	"github.com/lsegal/aviary/internal/saferestart"
	"github.com/lsegal/aviary/internal/scheduler"
	"github.com/lsegal/aviary/internal/sessiontarget"
	"github.com/lsegal/aviary/internal/startup"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/update"
	"github.com/lsegal/aviary/skills"
)

// ErrRestartRequired is returned by ListenAndServe when an explicit process
// restart was requested (for example via the daemons API).
var ErrRestartRequired = errors.New("server restart required")

// Server wraps an HTTPS server with token auth, MCP routing, and agent management.
type Server struct {
	cfg               *config.Config
	token             *liveToken
	authDisabled      atomic.Bool
	mux               *http.ServeMux
	httpSrv           *http.Server
	runCtx            context.Context
	agents            *agent.Manager
	sched             *scheduler.Scheduler
	channels          *channels.Manager
	daemonChannels    daemonChannelSource   // s.channels; replaced in tests
	workflowChannels  workflowReplySender   // s.channels; replaced in tests
	reactionChannels  reactionChannelSender // s.channels; replaced in tests
	brw               *browser.Manager
	sampler           *ProcSampler
	watcher           *config.Watcher
	projects          *projects.Manager
	jobMessenger      jobMessenger // s.projects for Code Loop deliveries; replaced in tests
	notifier          *notify.Service
	skillsWatcher     *skills.Watcher
	listenerRestartCh chan struct{}
	hardRestartCh     chan struct{}
	reexecCh          chan struct{}
	restart           restartState
	msgFn             func(agentName, channelType, configuredID string, ch channels.Channel, msg channels.IncomingMessage)
	// channelsMu orders the channel connections started at boot with those
	// a config reload makes, and channelsCfg is the config they were last
	// made from, so a reload during boot is never undone by the boot's older
	// config.
	channelsMu  sync.Mutex
	channelsCfg *config.Config
}

// New creates a new Server with the given config and auth token.
func New(cfg *config.Config, token string) *Server {
	s := &Server{
		cfg:               cfg,
		channelsCfg:       cfg,
		token:             newLiveToken(tokenPath(), token),
		mux:               http.NewServeMux(),
		listenerRestartCh: make(chan struct{}, 1),
		hardRestartCh:     make(chan struct{}, 1),
		reexecCh:          make(chan struct{}, 1),
	}
	s.authDisabled.Store(cfg.Server.DisableTokenAuth)
	s.notifier = s.newNotifier()
	trace := startup.Current()
	trace.Time("CLI provider setup", func() { configureCLIProviders(cfg) })
	configureRestartGate(cfg)
	// Create auth store first — needed for both MCP deps and LLM token refresh.
	authPath := filepath.Join(store.SubDir(store.DirAuth), "credentials.json")
	authStore, err := auth.NewFileStore(authPath)
	if err != nil {
		slog.Warn("server: failed to load auth store; credential storage disabled", "path", authPath, "err", err)
	}

	authResolver := makeAuthResolver()
	// s.cfg is read on every lookup: a config reload replaces it.
	factory := llm.NewFactory(authResolver, func(provider string) (llm.ProviderOptions, bool) {
		return s.cfg.ProviderOptions(provider)
	})
	if authStore != nil {
		factory.WithTokenSetter(authStore.Set)
	}
	s.agents = agent.NewManager(factory)

	// Initial reconcile from loaded config.
	trace.Time("agents load", func() { s.agents.Reconcile(cfg) })

	// Create scheduler (non-fatal if it fails). Loading never compiles or
	// analyzes tasks: that happens when a task is saved or run.
	endPhase := trace.Phase("scheduler load")
	if sched, err := scheduler.New(s.agents, cfg.Scheduler.Workers()); err == nil {
		s.sched = sched
		s.sched.Reconcile(cfg)
	} else {
		slog.Warn("server: scheduler initialization failed; scheduled tasks disabled", "err", err)
	}
	endPhase()

	s.channels = channels.NewManager()
	s.daemonChannels = s.channels
	s.workflowChannels = s.channels
	s.reactionChannels = s.channels
	if s.sched != nil {
		s.sched.SetTaskOutputDelivery(s.deliverOutput)
		s.sched.SetWorkflowHooks(s.replyToWorkflowTrigger, workflowMessagesAfter)
		s.sched.SetRunObserver(s.observeRun)
	}
	s.sampler = NewProcSampler()
	cdpPort := cfg.Browser.CDPPort
	if cdpPort == 0 {
		cdpPort = config.DefaultCDPPort
	}
	s.brw = browser.NewManager(
		cfg.Browser.Binary,
		cdpPort,
		cfg.Browser.ProfileDir,
		cfg.Browser.Headless,
		config.EffectiveBrowserReuseTabs(cfg.Browser),
	)

	endPhase = trace.Phase("Code Loop state open")
	manager, err := projects.NewManager(store.SubDir(store.DirProjects))
	endPhase()
	if err == nil {
		s.projects = manager
		manager.SetLogSource(globalHub.since)
		manager.SetReportDelivery(s.deliverTaskOutput)
		manager.SetJobObserver(s.observeCodeLoopJob)
		manager.SetRateLimitObserver(s.observeGitHubRateLimit)
		manager.SetMentionRouter(s.promptProjectsAgent)
		manager.SetAviaryAgentRunner(s.runProjectsJobTurn)
		manager.SetJobToolServer(mcp.ServeJobTools)
		manager.SetProjectObserver(broadcastProjectEvent)
		manager.SetUsageRecorder(recordProjectsUsage)
	} else {
		slog.Warn("server: projects initialization failed; projects disabled", "err", err)
	}
	if s.sched != nil && s.projects != nil {
		s.sched.SetProjectRunner(s.projects.RunProjectTask)
		s.projects.SetScheduleSource(s.sched.ListTasks)
		s.sched.SetTaskCompiler(compileTaskForRun)
		s.sched.SetTaskScriptReporter(s.recordTaskScriptResult)
	}

	// Inject deps into MCP tool handlers.
	mcp.SetDeps(&mcp.Deps{
		Projects:      s.projects,
		Agents:        s.agents,
		Scheduler:     s.sched,
		Channels:      s.channels,
		Browser:       s.brw,
		Auth:          authStore,
		Restart:       s.requestRestart,
		RestartStatus: s.RestartStatus,
		Notifier:      s.notifier,
	})
	agent.SetToolClientFactory(mcp.NewAgentToolClient)
	if restored, err := mcp.MigrateAutoDisabledPrecompile(); err != nil {
		slog.Warn("server: failed to restore precompile on tasks changed after script failures", "err", err)
	} else if len(restored) > 0 {
		slog.Info("server: restored precompile on tasks changed after script failures", "tasks", restored)
	}
	agent.SetReactionObserver(s.mirrorReaction)
	replies := newChatReplies(func(e notify.Event) { s.emit(e) })
	agent.SetSessionMessageObserver(func(agentID, sessionID, role string) {
		wsBroadcast(wsEvent{Type: "session_message", AgentID: agentID, SessionID: sessionID, Role: role})
		replies.message(agentID, sessionID, role)
	})
	agent.SetSessionProcessingObserver(func(agentID, sessionID string, processing bool) {
		v := processing
		wsBroadcast(wsEvent{Type: "session_processing", AgentID: agentID, SessionID: sessionID, IsProcessing: &v})
		replies.turnState(agentID, sessionID, processing)
	})
	agent.SetSessionRemovedObserver(broadcastSessionRemoved)
	agent.SetActiveTurnObserver(func(turn agent.ActiveTurn) {
		wsBroadcast(sessionTurnEvent(turn))
	})

	// Install the log hub as the global slog handler, delegating to the
	// preconfigured default handler (stderr + file, when logging.Init() ran).
	// Only do this once — on restart slog.Default() is already globalHub,
	// so setting it as its own delegate would cause infinite recursion.
	if slog.Default().Handler() != globalHub {
		globalHub.setDelegate(slog.Default().Handler())
		slog.SetDefault(slog.New(globalHub))
		slog.Info("server: logger initialized", "component", "server")
	}

	// Set up config watcher.
	s.watcher = config.NewWatcher("")
	s.watcher.OnChange(s.applyConfigReload)
	s.skillsWatcher = skills.NewWatcher()
	s.skillsWatcher.OnChange(s.syncLiveSkills)

	s.registerRoutes()
	return s
}

// broadcastProjectEvent tells every dashboard about a Code Loop project change.
func broadcastProjectEvent(ev projects.ProjectEvent) {
	wsBroadcast(wsEvent{Type: ev.Type, Target: ev.Target, AgentID: ev.Agent})
}

// recordProjectsUsage appends a Code Loop job's usage to the usage log.
func recordProjectsUsage(rec domain.UsageRecord) {
	if err := store.AppendJSONL(store.UsagePath(), rec); err != nil {
		slog.Warn("server: failed to record projects usage", "err", err)
	}
}

// compileTaskForRun compiles a project task's script before it runs.
func compileTaskForRun(ctx context.Context, agentName, taskName string) (string, error) {
	return mcp.EnsureTaskCompiled(ctx, agentName, taskName, "run")
}

// broadcastSessionRemoved tells every dashboard a session was removed.
func broadcastSessionRemoved(agentID, sessionID string) {
	wsBroadcast(wsEvent{Type: "session_removed", AgentID: agentID, SessionID: sessionID})
}

// syncLiveSkills brings the live MCP server's skill tools in line with the
// skills on disk.
func (s *Server) syncLiveSkills() {
	mcp.SyncLiveServer(s.cfg)
}

// configureCLIProviders installs the models: section's CLI providers in
// core's provider layer, which Code Loop and every other CLI caller resolve
// through.
func configureCLIProviders(cfg *config.Config) {
	if cfg == nil {
		return
	}
	if err := llm.ConfigureCLIProviders(cfg.Models.CLIDefinitions); err != nil {
		slog.Error("server: providers reached through a CLI not applied", "err", err)
	}
}

// startProjects applies the agents' projects.
func (s *Server) startProjects() {
	s.projects.SetBrowser(s.cfg.Browser)
	s.projects.Reconcile(s.cfg)
}

// Projects returns the server's Code Loop manager.
func (s *Server) Projects() *projects.Manager { return s.projects }

func (s *Server) applyConfigReload(newCfg *config.Config) {
	oldCfg := s.cfg
	if err := store.UpdateChannelMetadataState(oldCfg, newCfg, time.Now().UTC()); err != nil {
		slog.Warn("server: failed to update channel metadata state", "err", err)
	}
	configureCLIProviders(newCfg)
	configureRestartGate(newCfg)
	mcp.SyncLiveServer(newCfg)
	s.agents.Reconcile(newCfg)
	if s.sched != nil {
		s.sched.Reconcile(newCfg)
	}
	mcp.SummarizeTasksInBackground(newCfg)
	if s.projects != nil {
		s.projects.SetBrowser(newCfg.Browser)
		go s.projects.Reconcile(newCfg)
	}
	s.channelsMu.Lock()
	s.channelsCfg = newCfg
	if s.runCtx != nil && s.msgFn != nil && s.channels != nil {
		s.channels.Reconcile(s.runCtx, newCfg, s.msgFn)
	}
	if err := sessiontarget.EnsureChannels(newCfg, s.channels); err != nil {
		slog.Warn("server: failed to set up channel sessions", "err", err)
	}
	s.channelsMu.Unlock()
	cdpPort := newCfg.Browser.CDPPort
	if cdpPort == 0 {
		cdpPort = config.DefaultCDPPort
	}
	s.brw = browser.NewManager(
		newCfg.Browser.Binary,
		cdpPort,
		newCfg.Browser.ProfileDir,
		newCfg.Browser.Headless,
		config.EffectiveBrowserReuseTabs(newCfg.Browser),
	)
	deps := mcp.GetDeps()
	deps.Browser = s.brw
	s.cfg = newCfg
	s.authDisabled.Store(newCfg.Server.DisableTokenAuth)
	// Every dashboard re-reads the config, so an agent, channel, task or
	// workflow added in one client shows in the others' sidebars at once.
	wsBroadcast(wsEvent{Type: "config"})
	if serverSettingsChanged(oldCfg, newCfg) {
		slog.Info("server: settings changed, rotating listener")
		select {
		case s.listenerRestartCh <- struct{}{}:
		default:
		}
	}
}

func (s *Server) registerRoutes() {
	trace := startup.Current()
	endPhase := trace.Phase("MCP tool registration")
	mcpSrv := mcp.NewServer()
	endPhase()
	mcp.SetLiveServer(mcpSrv)
	mcpHandler := mcp.HTTPHandler(mcpSrv)
	minimal := MinimalMode()
	if minimal {
		mcpHandler = minimalMCPHandler(mcpHandler)
	}
	// guard refuses what minimal mode does not serve: System's daemons and
	// the composer's speech-to-text. The log stream stays, as Scheduled
	// Tasks' analytics read it.
	guard := func(h http.Handler) http.Handler {
		if minimal {
			return http.HandlerFunc(minimalBlockedHandler)
		}
		return h
	}

	// Login and logout do not require auth.
	s.mux.HandleFunc("/api/login", LoginHandler(s.token.Get, s.authDisabled.Load))
	s.mux.HandleFunc("/api/logout", LogoutHandler())

	// Health check (public) and WebSocket keepalive (auth via session cookie / ?token=).
	s.mux.HandleFunc("/api/health", healthHandler(s.authDisabled.Load, minimal))
	s.mux.HandleFunc("/healthz", healthzHandler)
	s.mux.HandleFunc("/readyz", readyzHandler)
	s.mux.HandleFunc("/api/ws", wsHandler(s.token.Get, s.authDisabled.Load))

	// MCP endpoint: wrapped in bearer middleware.
	s.mux.Handle("/mcp", BearerMiddleware(s.token.Get, s.authDisabled.Load, mcpHandler))
	s.mux.Handle("/mcp/", BearerMiddleware(s.token.Get, s.authDisabled.Load, mcpHandler))

	// Log stream SSE endpoint + history REST endpoint.
	s.mux.Handle("/api/logs", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(logsHandler)))
	s.mux.Handle("/api/logs/history", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(logsHistoryHandler)))

	// Daemons status + log-stream endpoints.
	s.mux.Handle("/api/daemons", guard(BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.daemonsHandler))))
	s.mux.Handle("/api/daemons/logs", guard(BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.daemonLogsHandler))))
	s.mux.Handle("/api/daemons/restart", guard(BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.daemonRestartHandler))))

	// Speech-to-text for the composer mic, its dependency status and
	// install, and playback of saved voice messages.
	s.mux.Handle("/api/transcribe", guard(BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.transcribeHandler))))
	s.mux.Handle("/api/transcription", guard(BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.transcriptionHandler))))
	s.mux.Handle("/api/media", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(mediaHandler)))

	// The web UI's navigation order and visibility, kept per user.
	s.mux.Handle("/api/preferences/navigation", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(navPreferencesHandler)))
	s.mux.Handle("/api/preferences/display", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(displayPreferencesHandler)))
	s.mux.Handle("/api/preferences/sidebar-order", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(sidebarOrderHandler)))
	s.mux.Handle("/api/preferences/notifications", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(notificationPreferencesHandler)))

	// Notifications: the bell's history, the notify endpoint, and the
	// settings page's test.
	s.mux.Handle("/api/notifications", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.notificationsHandler)))
	s.mux.Handle("/api/notifications/read", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.notificationsReadHandler)))
	s.mux.Handle("/api/notifications/test", BearerMiddleware(s.token.Get, s.authDisabled.Load, http.HandlerFunc(s.notificationsTestHandler)))

	// Web UI: SPA served from embedded web/dist.
	defer trace.Phase("web/static handler")()
	if webUIOff.Load() {
		s.mux.HandleFunc("/", webUIOffHandler)
	} else {
		if problem := WebAssetsProblem(); problem != "" {
			slog.Warn(problem)
		}
		s.mux.Handle("/", webFileServer())
	}
}

// codingSkillsSyncInterval is how often the server looks for providers set
// up since the last check, so they get the skills Aviary ships.
const codingSkillsSyncInterval = 15 * time.Minute

// installShippedSkills installs the skills Aviary ships on first launch, and
// syncShippedSkills keeps them installed until ctx ends. Tests replace them,
// as both write to the CLIs' own skill directories.
var (
	installShippedSkills = func(ctx context.Context) {
		codingskills.Default().InstallOnFirstLaunch(ctx, config.BaseDir())
	}
	syncShippedSkills = func(ctx context.Context) {
		codingskills.Default().RunSync(ctx, codingSkillsSyncInterval)
	}
)

// updateCodingSkills moves every signed-in CLI's skills to version, the
// release an upgrade installs.
func updateCodingSkills(ctx context.Context, version string) error {
	result, err := codingskills.Default().UpdateTo(ctx, version)
	if len(result.Installed) > 0 {
		slog.Info("coding skills: updated for the upgrade", "version", version, "skills", strings.Join(result.Installed, ", "))
	}
	return err
}

// ListenAndServe starts the server on the configured port.
// It returns only when the context is cancelled, an error occurs, or an
// explicit process restart is requested.
func (s *Server) ListenAndServe(ctx context.Context) error {
	s.runCtx = ctx
	trace := startup.Current()
	// Summarize task prompts that have no summary yet, or changed while
	// Aviary was stopped; later saves summarize through config reloads.
	mcp.EnableTaskSummaries(true)
	mcp.SummarizeTasksInBackground(s.cfg)

	// Start config watcher in background.
	go func() {
		if err := s.watcher.Start(); err != nil {
			// Non-fatal; hot-reload just won't work.
			slog.Warn("server: config watcher failed; config hot reload disabled", "err", err)
		}
	}()
	go func() {
		if err := s.skillsWatcher.Start(); err != nil {
			// Non-fatal; skill hot-reload just won't work.
			slog.Warn("server: skills watcher failed; skill hot reload disabled", "err", err)
		}
	}()

	exe, _ := executablePath()
	trace.Time("update staging cleanup", func() { update.CleanupStaging(exe) })
	if selfUpdaterApplies() {
		go s.runSelfUpdater(ctx)
	}
	if dir := hotReloadDir(); dir != "" {
		go s.refreshOnHotReload(ctx, dir)
	}
	saferestart.RegisterSkillsUpdater("shipped", updateCodingSkills)
	defer saferestart.UnregisterSkillsUpdater("shipped")

	// The marker is read once, so a later start never mistakes this one for
	// its own safe restart.
	marker, restarted := saferestart.TakeMarker()

	// Start scheduler. It registers for safe restarts before the Code Loop
	// engine, so a restart checkpoints the project tasks it runs there, which
	// then resume, before stopping the engine would cancel them.
	if s.sched != nil {
		trace.Time("scheduler start", func() { s.sched.Start(ctx) })
		saferestart.Register("tasks", s.sched)
		defer saferestart.Unregister("tasks")
	}

	// Start the Code Loop engine.
	if s.projects != nil {
		// Jobs a safe restart stopped resume in their own sessions and are
		// told that Aviary restarted.
		if restarted {
			trace.Time("Code Loop job resume", func() { s.projects.ResumeAfterRestart(marker) })
		}
		saferestart.Register("projects", s.projects)
		defer saferestart.Unregister("projects")
	}

	// Start process sampler — periodically collects CPU/RSS for all daemon PIDs.
	go s.sampleProcesses(ctx, procSampleInterval)

	// Route channel messages to agents.
	s.msgFn = s.channelMessageRouter(ctx)
	if s.channels != nil {
		s.channels.SetReactionHandler(s.channelReactionRouter(ctx))
	}

	// Everything slow starts once /mcp is serving; until then its subsystems
	// report as pending.
	bootCtx, cancelBoot := context.WithCancel(ctx)
	defer cancelBoot()
	var boot sync.WaitGroup
	for _, name := range backgroundSubsystems(s) {
		trace.Pending(name)
	}
	booted := false

	// ln is the listener the next pass serves on. A listener rotation binds
	// the new address before the old listener closes, and hands it over here;
	// nil means bind it at the top of the pass.
	var ln net.Listener
	for {
		if ln == nil {
			var err error
			if ln, err = s.listen(); err != nil {
				return err
			}
		}
		streams, endStreams := context.WithCancel(context.Background())
		s.httpSrv = &http.Server{Handler: endableStreams(streams, s.mux), ErrorLog: newServerErrorLog()}

		errCh := make(chan error, 1)
		go func(httpSrv *http.Server, ln net.Listener) {
			errCh <- serveHTTP(httpSrv, ln)
		}(s.httpSrv, ln)
		if !booted {
			booted = true
			trace.MarkMCPReady()
			s.startBackground(bootCtx, trace, &boot)
		}

		var (
			listenerRestart bool
			hardRestart     bool
			reexec          bool
			serverClosed    bool
			next            net.Listener
		)
		for waiting := true; waiting; {
			waiting = false
			select {
			case <-ctx.Done():
			case <-s.listenerRestartCh:
				// A new address that cannot be bound leaves the server on the
				// listener it has (#2674).
				nl, err := s.prepareListener(ln)
				if err != nil {
					s.reportListenerRotationFailure(err)
					waiting = true
					break
				}
				next, listenerRestart = nl, true
			case <-s.hardRestartCh:
				hardRestart = true
			case <-s.reexecCh:
				reexec = true
			case err := <-errCh:
				if !errors.Is(err, http.ErrServerClosed) {
					endStreams()
					return err
				}
				serverClosed = true
			}
		}
		if serverClosed {
			endStreams()
			ln = nil
			continue
		}
		if reexec || hardRestart {
			// Never stay alive with the listener closed: a shutdown step
			// that hangs ends the process instead of stranding the restart.
			defer startRestartWatchdog()()
		}

		if !listenerRestart && s.sched != nil {
			// Stop scheduling first so nothing is enqueued or started while
			// the rest of the server shuts down.
			s.sched.Halt()
		}
		shutdownHTTP(s.httpSrv, endStreams, httpDrainWait)
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			if next != nil {
				_ = next.Close()
			}
			return err
		}
		if listenerRestart {
			ln = next
			continue
		}

		s.watcher.Stop()
		s.skillsWatcher.Stop()
		cancelBoot()
		waitBackground(&boot, backgroundStopWait)
		if s.projects != nil {
			// Checkpoint running jobs while their agents are still alive.
			s.projects.Shutdown()
		}
		s.channels.Stop()
		if s.sched != nil {
			s.sched.Stop()
		}
		s.agents.Stop()

		if reexec {
			return ErrReexecRequired
		}
		if hardRestart {
			return ErrRestartRequired
		}
		return nil
	}
}

// procSampleInterval is how often the process sampler collects CPU and RSS.
var procSampleInterval = 3 * time.Second

// serveHTTP serves srv on ln until it stops. Tests replace it to make Serve
// end on its own.
var serveHTTP = func(srv *http.Server, ln net.Listener) error {
	return srv.Serve(ln)
}

// sampleProcesses collects CPU and RSS for this process and every channel
// daemon each interval until ctx ends.
func (s *Server) sampleProcesses(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pids := []int{os.Getpid()}
			for _, cs := range s.channels.List() {
				if cs.Daemon != nil && cs.Daemon.PID > 0 {
					pids = append(pids, cs.Daemon.PID)
				}
			}
			s.sampler.Sample(pids)
		}
	}
}

// channelMessageRouter routes channel messages to agents until ctx ends.
func (s *Server) channelMessageRouter(ctx context.Context) func(agentName, channelType, configuredID string, ch channels.Channel, msg channels.IncomingMessage) {
	return func(agentName, channelType, configuredID string, ch channels.Channel, msg channels.IncomingMessage) {
		s.handleIncomingChannelMessage(ctx, agentName, channelType, configuredID, ch, msg)
	}
}

// channelReactionRouter routes channel reactions to agents until ctx ends.
func (s *Server) channelReactionRouter(ctx context.Context) func(agentName, channelType, configuredID string, ch channels.Channel, r channels.IncomingReaction) {
	return func(agentName, channelType, configuredID string, _ channels.Channel, r channels.IncomingReaction) {
		s.handleIncomingReaction(ctx, agentName, channelType, configuredID, r)
	}
}

// httpDrainWait bounds how long stopping the HTTP server waits for requests
// still running once streams have been ended.
const httpDrainWait = 5 * time.Second

// endableStreams ends every event stream h is serving, such as an MCP
// client's standing GET /mcp stream or the log stream, once streams is
// canceled. Those never finish on their own, so without this every restart
// waited for its watchdog.
func endableStreams(streams context.Context, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			h.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(streams, cancel)
		defer stop()
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// shutdownHTTP stops srv: it ends its event streams, waits up to wait for
// other requests to finish, then closes whatever is still open.
func shutdownHTTP(srv *http.Server, endStreams context.CancelFunc, wait time.Duration) {
	endStreams()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Warn("server: requests still running at shutdown; closing them", "waited", wait, "err", err)
		_ = srv.Close()
	}
}

// backgroundStopWait bounds how long shutdown waits for background
// initialization that is still running, such as a channel connecting.
const backgroundStopWait = 5 * time.Second

// backgroundSubsystems names the subsystems startBackground initializes.
func backgroundSubsystems(s *Server) []string {
	names := []string{"channels", "skills"}
	if s.projects != nil {
		names = append(names, "projects")
	}
	return names
}

// startBackground starts the initialization that does not have to finish
// before /mcp serves, each part concurrently: channel connections, the skills
// Aviary ships, and Code Loop discovery. boot tracks every part, so shutdown
// waits for each, including its boot report write.
func (s *Server) startBackground(ctx context.Context, trace *startup.Trace, boot *sync.WaitGroup) {
	boot.Add(1)
	trace.Go("channels", "channels connect", func() error {
		s.channelsMu.Lock()
		defer s.channelsMu.Unlock()
		s.channels.Reconcile(ctx, s.channelsCfg, s.msgFn)
		s.loadSessionDeliveries()
		return sessiontarget.EnsureChannels(s.channelsCfg, s.channels)
	}, boot.Done)

	// Install the skills Aviary ships globally on first launch, keep them
	// installed and matching this release, and move them to the new release
	// when Aviary upgrades.
	install, syncSkills := installShippedSkills, syncShippedSkills
	boot.Add(1)
	trace.Go("skills", "skill sync", func() error {
		install(ctx)
		return nil
	}, func() {
		defer boot.Done()
		syncSkills(ctx)
	})

	if s.projects != nil {
		boot.Add(1)
		trace.Go("projects", "Code Loop discovery", func() error {
			s.startProjects()
			return nil
		}, boot.Done)
	}
}

// waitBackground waits up to limit for background initialization to end.
func waitBackground(boot *sync.WaitGroup, limit time.Duration) {
	done := make(chan struct{})
	go func() {
		boot.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
		slog.Warn("server: background initialization still running at shutdown", "waited", limit)
	}
}

func (s *Server) handleIncomingChannelMessage(ctx context.Context, agentName, channelType, configuredID string, ch channels.Channel, msg channels.IncomingMessage) {
	runner, ok := s.agents.Get(agentName)
	if !ok {
		return
	}
	msgCtx := agent.WithChannelSession(ctx, channelType, configuredID, msg.Channel)
	msgCtx = agent.WithSessionSender(msgCtx, domain.NewMessageSender(msg.From, msg.SenderName, true))

	agentID := agentName
	channelCfg, _ := s.findChannelConfig(agentName, channelType, configuredID)
	sessionName := channelSessionNameForIncoming(agentID, channelCfg, msg)
	sessionID := ""
	if sess, err := agent.NewSessionManager().GetOrCreateNamed(agentID, sessionName); err == nil && sess != nil {
		sessionID = sess.ID
		msgCtx = agent.WithSessionID(msgCtx, sess.ID)
		target := store.SessionChannel{
			Type:         msg.Type,
			ConfiguredID: configuredID,
			ID:           msg.Channel,
			ThreadTS:     strings.TrimSpace(msg.ThreadTS),
		}
		msgCtx = agent.WithChannelMessage(msgCtx, msg.MessageID, msg.ReplyToMessageID)
		sessiontarget.Register(agentID, agentName, sess.ID, target, s.channels)
		if err := store.EnsureSessionChannelTarget(agentID, sess.ID, target); err != nil {
			slog.Warn("server: failed to update session channels config", "session", sess.ID, "err", err)
		}
	}

	// A message an active workflow matches is the workflow's to handle: it
	// replaces the agent's chat reply.
	if s.handleWorkflowMessage(agentName, channelCfg, sessionID, msg) {
		return
	}

	// Let the platform stop this run (e.g. Slack's native Stop control).
	// Cancelling runCtx cancels the run the same way agent.StopSession does,
	// but only for this channel thread, not other threads sharing the session.
	runCtx, cancelRun := context.WithCancel(msgCtx)
	endRun := cancelRun
	if rs, ok := ch.(channels.RunStopRegistrar); ok && strings.TrimSpace(msg.ThreadTS) != "" {
		unregister := rs.RegisterRunStop(msg.Channel, msg.ThreadTS, cancelRun)
		endRun = func() {
			unregister()
			cancelRun()
		}
	}

	var typing *channelTyping
	if ts, ok := ch.(channels.TypingSender); ok && ts.ShowTyping() {
		typing = startChannelTyping(runCtx, ts, msg.Channel)
	}

	var clearAssistantStatus func()
	if as, ok := ch.(channels.AssistantStatusSender); ok && as.ShowAssistantStatus() && strings.TrimSpace(msg.ThreadTS) != "" {
		setProcessing := func(processing bool) {
			if err := as.SetAssistantProcessing(msg.Channel, msg.ThreadTS, msg.From, processing); err != nil {
				slog.Debug("server: failed to update assistant status", "type", channelType, "channel", msg.Channel, "err", err)
			}
		}
		setProcessing(true)
		clearAssistantStatus = func() {
			setProcessing(false)
		}
	}
	finish := func() {
		endRun()
		if typing != nil {
			typing.Stop()
		}
		if clearAssistantStatus != nil {
			clearAssistantStatus()
			clearAssistantStatus = nil
		}
	}

	rOpts := agent.RunOverrides{
		Model:         msg.Model,
		Fallbacks:     msg.Fallbacks,
		RestrictTools: msg.RestrictTools,
		DisabledTools: msg.DisabledTools,
	}

	// If this message quotes another message, include the quoted author/text
	// in the message text so it becomes part of the prompt/session history.
	// A native reply to a stored message carries it as the prompt's reply
	// quote instead.
	repliesToStored := false
	if msg.ReplyToMessageID != "" && sessionID != "" {
		_, repliesToStored = agent.FindSessionMessageByChannelID(agentID, sessionID, msg.ReplyToMessageID)
	}
	if !repliesToStored && strings.TrimSpace(msg.QuoteAuthor) != "" && strings.TrimSpace(msg.QuoteText) != "" {
		// Prefix the incoming user text with the quoted line and author.
		msg.Text = fmt.Sprintf("%s: %s\n\n%s", msg.QuoteAuthor, msg.QuoteText, msg.Text)
	}

	// Verbose mode: send/edit a live status message for each tool call.
	var (
		statusMsgID string
		statusLines []string
	)
	sendOrEditStatus := func(newLine string) {
		statusLines = append(statusLines, newLine)
		text := strings.Join(statusLines, "\n")
		if statusMsgID == "" {
			if sender, ok := ch.(channels.MessageSenderWithID); ok {
				id, err := sender.SendAndGetID(msg.Channel, text)
				if err == nil {
					statusMsgID = id
				}
			} else {
				_ = ch.Send(msg.Channel, newLine)
			}
		} else if editor, ok := ch.(channels.MessageEditor); ok {
			_ = editor.EditMessage(msg.Channel, statusMsgID, text)
		} else {
			_ = ch.Send(msg.Channel, newLine)
		}
	}
	slackStreamer := newSlackThreadStreamer(channelType, ch, msg)
	if slackStreamer != nil {
		rOpts.SuppressDelivery = true
	}

	msg.Attachments = s.transcribeAttachments(runCtx, msg.Attachments)
	promptText, promptMedia := channels.PromptInput(msg.Text, msg.Attachments)
	turnStarted := time.Now()
	runner.PromptMediaWithOverrides(runCtx, promptText, promptMedia, rOpts, func(e agent.StreamEvent) {
		switch e.Type {
		case agent.StreamEventText:
			if slackStreamer != nil {
				slackStreamer.Append(e.Text)
			}
		case agent.StreamEventTool:
			if slackStreamer != nil && e.Tool != nil && runner.IsVerbose() {
				slackStreamer.UpsertToolOutput(e.Tool)
			}
		case agent.StreamEventStatus:
			if slackStreamer == nil {
				sendOrEditStatus(e.Text)
			}
		case agent.StreamEventError:
			if slackStreamer != nil && e.Err != nil {
				slackStreamer.Append("\nError: " + e.Err.Error())
				slackStreamer.Flush()
			}
			finish()
		case agent.StreamEventStop:
			if slackStreamer != nil {
				slackStreamer.Append(slackStopNote(e))
				slackStreamer.Flush()
			}
			finish()
		case agent.StreamEventDone:
			replyID := ""
			if slackStreamer != nil {
				slackStreamer.Flush()
				replyID = slackStreamer.answerID
			} else {
				replyID = s.replyChannelID(agentName, channelType, configuredID, msg.Channel)
			}
			recordReplyChannelID(agentID, sessionID, replyID, turnStarted)
			finish()
		}
	})
}

// slackStopNote is what a Slack thread shows when its run stops. Only a stop
// request is reported as "Stopped."; a run Aviary's restart interrupted says
// so, because it is resumed rather than abandoned.
func slackStopNote(e agent.StreamEvent) string {
	if e.Interrupted {
		return "\nInterrupted by an Aviary restart; resuming when it is back."
	}
	return "\nStopped."
}

func (s *Server) findChannelConfig(agentName, channelType, configuredID string) (config.ChannelConfig, bool) {
	if s.cfg == nil {
		return config.ChannelConfig{}, false
	}
	for _, ac := range s.cfg.Agents {
		if ac.Name != agentName {
			continue
		}
		for _, cc := range ac.Channels {
			if cc.Type == channelType && cc.ID == configuredID {
				return cc, true
			}
		}
	}
	return config.ChannelConfig{}, false
}

func channelSessionName(cc config.ChannelConfig, msg channels.IncomingMessage) string {
	base := msg.Type + ":" + msg.Channel
	if msg.Type != "slack" {
		return base
	}
	threadTS := strings.TrimSpace(msg.ThreadTS)
	if threadTS == "" {
		return base
	}
	if config.BoolOr(cc.SeparateTopLevelSessions, false) {
		return base + ":" + threadTS
	}
	return base
}

func channelSessionNameForIncoming(agentID string, cc config.ChannelConfig, msg channels.IncomingMessage) string {
	sessionName := channelSessionName(cc, msg)
	if msg.Type != "slack" || !msg.IsThreadReply || !config.BoolOr(cc.SeparateTopLevelSessions, false) {
		return sessionName
	}
	baseName := msg.Type + ":" + msg.Channel
	if sessionName == baseName {
		return sessionName
	}
	if store.FindSessionPath(agentID, sessionName) == "" && store.FindSessionPath(agentID, baseName) != "" {
		return baseName
	}
	return sessionName
}

type slackThreadStreamer struct {
	thread    channels.ThreadMessageSender
	editor    channels.MessageEditor
	blocks    slackBlockMessageSender
	channel   string
	threadTS  string
	pending   strings.Builder
	toolMsgID string
	tools     []slackToolDisclosure
	// answerID is the ID of the latest answer message the streamer sent.
	answerID string
}

type slackBlockMessageSender interface {
	SendThreadBlocksAndGetID(channel, threadTS, fallbackText string, blocks ...slack.Block) (msgID string, err error)
	EditMessageBlocks(channel, msgID, fallbackText string, blocks ...slack.Block) error
}

type slackToolDisclosure struct {
	Name   string
	Args   map[string]any
	Result string
	Error  string
}

func newSlackThreadStreamer(channelType string, ch channels.Channel, msg channels.IncomingMessage) *slackThreadStreamer {
	if channelType != "slack" || strings.TrimSpace(msg.ThreadTS) == "" {
		return nil
	}
	thread, ok := ch.(channels.ThreadMessageSender)
	if !ok {
		return nil
	}
	streamer := &slackThreadStreamer{
		thread:   thread,
		channel:  msg.Channel,
		threadTS: strings.TrimSpace(msg.ThreadTS),
	}
	if blocks, ok := ch.(slackBlockMessageSender); ok {
		streamer.blocks = blocks
	}
	if editor, ok := ch.(channels.MessageEditor); ok {
		streamer.editor = editor
	}
	return streamer
}

func (s *slackThreadStreamer) Append(text string) {
	if s == nil || text == "" {
		return
	}
	s.pending.WriteString(text)
}

func (s *slackThreadStreamer) UpsertToolOutput(tool *agent.ToolEvent) {
	if s == nil || tool == nil || strings.TrimSpace(tool.Name) == "" {
		return
	}
	if tool.Name == "agent_file_read" {
		return
	}
	disclosure := slackToolDisclosure{
		Name:   tool.Name,
		Args:   tool.Args,
		Result: tool.Result,
		Error:  tool.Error,
	}
	for i := len(s.tools) - 1; i >= 0; i-- {
		if s.tools[i].Name == tool.Name && sameToolArgs(s.tools[i].Args, tool.Args) {
			s.tools[i] = disclosure
			s.FlushTools()
			return
		}
	}
	s.tools = append(s.tools, disclosure)
	s.FlushTools()
}

func (s *slackThreadStreamer) Flush() {
	if s == nil {
		return
	}
	if answer := strings.TrimSpace(s.pending.String()); answer != "" {
		id, err := s.thread.SendThreadMessageAndGetID(s.channel, s.threadTS, answer)
		if err == nil && id != "" {
			s.answerID = id
		}
		if err != nil {
			slog.Debug("server: failed to send Slack answer", "channel", s.channel, "thread", s.threadTS, "err", err)
		}
	}
	s.pending.Reset()
	s.FlushTools()
}

func (s *slackThreadStreamer) FlushTools() {
	if s == nil || len(s.tools) == 0 {
		return
	}
	blocks := s.toolBlocks()
	fallback := "Tool calls"
	if s.toolMsgID == "" {
		var (
			id  string
			err error
		)
		if s.blocks != nil {
			id, err = s.blocks.SendThreadBlocksAndGetID(s.channel, s.threadTS, fallback, blocks...)
		} else {
			id, err = s.thread.SendThreadMessageAndGetID(s.channel, s.threadTS, formatToolDisclosuresBlock(s.tools, 2900))
		}
		if err == nil {
			s.toolMsgID = id
		} else {
			slog.Debug("server: failed to send Slack tool calls", "channel", s.channel, "thread", s.threadTS, "err", err)
		}
		return
	}
	if s.blocks != nil {
		if err := s.blocks.EditMessageBlocks(s.channel, s.toolMsgID, fallback, blocks...); err != nil {
			slog.Debug("server: failed to edit Slack tool calls", "channel", s.channel, "thread", s.threadTS, "err", err)
		}
	}
}

func (s *slackThreadStreamer) toolBlocks() []slack.Block {
	if s == nil || len(s.tools) == 0 {
		return nil
	}
	toolText := formatToolDisclosuresBlock(s.tools, 2900)
	return []slack.Block{slack.NewSectionBlock(slack.NewTextBlockObject(slack.MarkdownType, toolText, false, false), nil, nil, slack.SectionBlockOptionExpand(false))}
}

func formatToolDisclosuresBlock(tools []slackToolDisclosure, limit int) string {
	var b strings.Builder
	b.WriteString(":hammer_and_wrench: *Tool Calls*")
	for i, tool := range tools {
		part := formatToolDisclosureEntry(tool)
		if b.Len()+len(part) > limit {
			b.WriteString("\n... truncated")
			return b.String()
		}
		b.WriteString(part)
		if i == 7 && len(tools) > 8 {
			fmt.Fprintf(&b, "\n... %d more", len(tools)-8)
			break
		}
	}
	return b.String()
}

func formatToolSummaryLine(tool slackToolDisclosure) string {
	status := slackToolDisclosureStatus(tool)
	input := compactToolInput(tool.Args, 180)
	if input == "" {
		return fmt.Sprintf("%s `%s`", status, tool.Name)
	}
	return fmt.Sprintf("%s `%s` :arrow_right: `%s`", status, tool.Name, escapeSlackInlineCode(input))
}

func formatToolDisclosureEntry(tool slackToolDisclosure) string {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(formatToolSummaryLine(tool))
	output := toolOutputText(tool)
	if output == "" {
		return b.String()
	}
	b.WriteString("\n\n")
	if strings.TrimSpace(tool.Error) != "" {
		b.WriteString("Error:")
	} else {
		b.WriteString("Output:")
	}
	b.WriteString("\n```")
	b.WriteString(truncateSlackCodeBlock(output, 700))
	b.WriteString("```")
	return b.String()
}

func slackToolDisclosureStatus(tool slackToolDisclosure) string {
	if strings.TrimSpace(tool.Error) != "" {
		return ":warning:"
	}
	if strings.TrimSpace(tool.Result) == "" {
		return ":thinking_face:"
	}
	return ":white_check_mark:"
}

func toolOutputText(tool slackToolDisclosure) string {
	if strings.TrimSpace(tool.Error) != "" {
		return strings.TrimSpace(tool.Error)
	}
	if strings.TrimSpace(tool.Result) != "" && tool.Name != "agent_file_read" {
		return strings.TrimSpace(tool.Result)
	}
	return ""
}

func compactToolInput(args map[string]any, limit int) string {
	if len(args) == 0 {
		return ""
	}
	data, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	return singleLineToolText(string(data), limit)
}

func singleLineToolText(text string, limit int) string {
	text = strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if limit > 0 && len(text) > limit {
		if limit <= 3 {
			return strings.Repeat(".", limit)
		}
		return text[:limit-3] + "..."
	}
	return text
}

func truncateSlackCodeBlock(text string, limit int) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "```", "`\u200b``")
	if limit > 0 && len(text) > limit {
		if limit <= 3 {
			return strings.Repeat(".", limit)
		}
		return text[:limit-3] + "..."
	}
	return text
}

func escapeSlackInlineCode(text string) string {
	text = strings.ReplaceAll(text, "&", "&amp;")
	text = strings.ReplaceAll(text, "`", "'")
	text = strings.ReplaceAll(text, "<", "&lt;")
	text = strings.ReplaceAll(text, ">", "&gt;")
	return text
}

func sameToolArgs(a, b map[string]any) bool {
	left, leftErr := json.Marshal(a)
	right, rightErr := json.Marshal(b)
	return leftErr == nil && rightErr == nil && string(left) == string(right)
}

func (s *Server) listen() (net.Listener, error) {
	addr, tlsCfg, err := s.listenSpec()
	if err != nil {
		return nil, err
	}
	return bindListener(addr, tlsCfg)
}

// listenSpec resolves the address the current config listens on and, unless
// TLS is off, the TLS config to serve with.
func (s *Server) listenSpec() (string, *tls.Config, error) {
	port := config.EffectiveServerPort(s.cfg.Server)

	host := "127.0.0.1"
	if config.EffectiveServerExternalAccess(s.cfg.Server) {
		host = "0.0.0.0"
	}
	addr := fmt.Sprintf("%s:%d", host, port)

	if config.EffectiveServerNoTLS(s.cfg.Server) {
		return addr, nil, nil
	}

	for _, issue := range config.ServerTLSIssues(s.cfg.Server) {
		slog.Warn("server: TLS configuration problem", "field", issue.Field, "problem", issue.Message)
	}
	endPhase := startup.Current().Phase("TLS cert load")
	cert, err := LoadOrGenerateTLS(config.EffectiveServerTLS(s.cfg.Server))
	endPhase()
	if err != nil {
		return "", nil, fmt.Errorf("loading TLS: %w", err)
	}
	return addr, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// bindListener listens on addr, serving TLS with tlsCfg unless it is nil.
func bindListener(addr string, tlsCfg *tls.Config) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listening on %s: %w", addr, err)
	}
	if tlsCfg != nil {
		ln = tls.NewListener(ln, tlsCfg)
	}
	return ln, nil
}

// prepareListener readies a listener rotation away from current: it loads
// the new TLS config and, when the address moved, binds the new address
// while current still serves. It returns nil with no error when the address
// is unchanged, as current must close before it can be bound again.
func (s *Server) prepareListener(current net.Listener) (net.Listener, error) {
	addr, tlsCfg, err := s.listenSpec()
	if err != nil {
		return nil, err
	}
	if sameListenAddr(current.Addr(), addr) {
		return nil, nil
	}
	return bindListener(addr, tlsCfg)
}

// sameListenAddr reports whether a listener on have already listens on the
// host:port in want. Port 0 never matches, as it picks a new port.
func sameListenAddr(have net.Addr, want string) bool {
	host, port, err := net.SplitHostPort(want)
	if err != nil || port == "0" {
		return false
	}
	tcp, ok := have.(*net.TCPAddr)
	if !ok {
		return false
	}
	return strconv.Itoa(tcp.Port) == port && tcp.IP.Equal(net.ParseIP(host))
}

// reportListenerRotationFailure logs and notifies that new server settings
// could not take effect, so the server keeps its current listener.
func (s *Server) reportListenerRotationFailure(err error) {
	slog.Error("server: new server settings could not be applied; still serving on the current address", "err", err)
	s.emit(notify.Event{
		Type:     notify.TypeCustom,
		Severity: notify.SeverityError,
		Title:    "Server settings not applied",
		Body:     notify.Clip("Aviary is still serving on its current address: "+err.Error(), notify.MaxBodyBytes),
		Link:     "/system/settings",
	})
}

func tlsConfigChanged(a, b config.TLSConfig) bool {
	return a.Cert != b.Cert || a.Key != b.Key || !slices.Equal(a.SANs, b.SANs)
}

// serverSettingsChanged reports whether a config change affects server-level
// settings that require a restart (port, TLS mode, bind address).
func serverSettingsChanged(oldCfg, newCfg *config.Config) bool {
	listenerChanged := oldCfg.Server.Port != newCfg.Server.Port ||
		config.EffectiveServerExternalAccess(oldCfg.Server) != config.EffectiveServerExternalAccess(newCfg.Server)
	tlsChanged := config.EffectiveServerNoTLS(oldCfg.Server) != config.EffectiveServerNoTLS(newCfg.Server) ||
		tlsConfigChanged(config.EffectiveServerTLS(oldCfg.Server), config.EffectiveServerTLS(newCfg.Server))
	authChanged := oldCfg.Server.DisableTokenAuth != newCfg.Server.DisableTokenAuth
	return listenerChanged || tlsChanged || authChanged
}

// Addr returns the server address string.
func (s *Server) Addr() string {
	return config.ServerURL(s.cfg.Server)
}

// Agents returns the agent manager.
func (s *Server) Agents() *agent.Manager { return s.agents }

// deliverTaskOutput sends output that no task or workflow run produced, such
// as a Code Loop report, to route.
func (s *Server) deliverTaskOutput(agentName, route, text string) error {
	_, err := s.deliverOutput(domain.OutputSource{}, agentName, route, text)
	return err
}

// deliverToChannel appends text to the own session of agentName's channel
// named name, which sends it on to the channel's DeliverTo conversation.
func (s *Server) deliverToChannel(agentName, name, text string) error {
	if s.cfg == nil {
		return fmt.Errorf("no configuration loaded")
	}
	for _, a := range s.cfg.Agents {
		if a.Name != agentName {
			continue
		}
		idx := a.ChannelByName(name)
		if idx < 0 {
			return fmt.Errorf("agent %q has no channel named %q", agentName, name)
		}
		sess, err := sessiontarget.EnsureChannel(agentName, a.Channels[idx], s.channels)
		if err != nil {
			return fmt.Errorf("resolving channel %q session: %w", name, err)
		}
		return agent.AppendReplyToSession(agentName, sess.ID, text)
	}
	return fmt.Errorf("agent %q is not configured", agentName)
}

func stageOutgoingMedia(channelType, sourcePath string) (string, error) {
	return channels.StageOutgoingMedia(channelType, sourcePath)
}

// loadSessionDeliveries reads all persisted session channel configs and
// registers delivery functions so that sessions started from channels continue
// to route responses back to those channels after a server restart.
// Per-message registrations (Reconcile closure) will overwrite these with a
// more direct closure on the next inbound message.
func (s *Server) loadSessionDeliveries() {
	cfgs, err := store.FindAllSessionChannelsConfigs()
	if err != nil {
		slog.Warn("server: failed to load session channel configs", "err", err)
		return
	}
	for _, cfg := range cfgs {
		for _, ch := range cfg.Channels {
			sessiontarget.Register(cfg.AgentID, cfg.AgentID, cfg.SessionID, ch, s.channels)
		}
	}
	if len(cfgs) > 0 {
		slog.Info("server: loaded session channel deliveries", "sessions", len(cfgs))
	}
}
