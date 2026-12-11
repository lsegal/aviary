package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/clidoctor"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/process"
	"github.com/lsegal/aviary/internal/projects/browser"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/projects/ngrok"
	"github.com/lsegal/aviary/internal/store"
)

// Watch is a set of targets watched for the life of the server without being
// saved to aviary.yaml, as `aviary watch` starts them. Settings overrides the
// shared projects settings for the whole engine while the watch runs; only
// its non-zero fields apply.
type Watch struct {
	Targets []string `json:"targets"`
	// Agent is the Aviary agent the targets run under for the watch. Empty
	// keeps a target's owning agent, or models.defaults for a target no agent
	// owns.
	Agent    string                `json:"agent,omitempty"`
	Settings config.ProjectsConfig `json:"settings,omitzero"`
	// Filters overrides the issue search filter of single targets of the
	// watch, one entry per term group, as a saved project's filter does.
	Filters map[string][]string `json:"filters,omitempty"`
	// Modes sets the mode of single targets of the watch, "watch" or
	// "manual", as a saved project's mode does.
	Modes map[string]string `json:"modes,omitempty"`
	// FinishedTTLs overrides finished_ttl for single targets of the watch,
	// as a saved project's finished_ttl does.
	FinishedTTLs map[string]string `json:"finished_ttls,omitempty"`
}

// Manager owns the Code Loop engine inside the Aviary server. It builds the
// engine from the projects every agent in aviary.yaml owns plus any runtime
// watches,
// applies changed settings to the running engine, and restarts it when a
// change needs a new one, such as a new target.
type Manager struct {
	stateDir string

	// refreshMu serializes refreshes, so two config changes never start two
	// engines.
	refreshMu sync.Mutex
	mu        sync.Mutex
	// cfg is the shared projects settings, list is every agent's projects,
	// and owners maps each saved target to the agent that owns it.
	cfg     config.ProjectsConfig
	list    []config.ProjectConfig
	owners  map[string]string
	browser config.BrowserConfig
	// agents holds the Aviary agents and models: section; a project's jobs
	// take their specs from its owning agent.
	agents    *config.Config
	watches   []Watch
	running   *engineRun
	lastKey   string
	lastError string
	stopped   bool
	// background counts the work started by goBackground, which Shutdown
	// waits for.
	background sync.WaitGroup
	// engineOff keeps the manager tracking settings without starting an
	// engine; see SetEngineEnabled.
	engineOff bool
	// held is a safe restart's hold: no engine starts, and a running engine
	// dispatches nothing new, while it is set. The engine reads it from its
	// own goroutine, so it is not guarded by mu.
	held atomic.Bool
	// noticeMu guards restartNotices, the notice each job a safe restart
	// stopped is resumed with, keyed by OWNER/REPO#N; see ResumeAfterRestart.
	noticeMu       sync.Mutex
	restartNotices map[string]string

	identity    Identity
	transcripts *transcriptStore

	// logSource pages core's log ring for project_status; see SetLogSource.
	logSource atomic.Pointer[LogSource]

	snapshot atomic.Pointer[core.Snapshot]
	// displayed is the state the read APIs last showed; see display.
	displayed displayCache
	// jobs is the durable store of every job Code Loop has seen, which the
	// read APIs show beside the live snapshot; see jobStore. lastSweep is
	// when its expired jobs were last removed, as Unix nanoseconds.
	jobs      *jobStore
	lastSweep atomic.Int64
	reports   *reporter
	quotas    atomic.Pointer[map[string]string]

	// loginRetry is the pending retry of an engine start whose gh login
	// lookup failed, loginRetryAt when it fires, and loginRetryDelay the wait
	// before the one after it.
	loginRetry      *time.Timer
	loginRetryAt    time.Time
	loginRetryDelay time.Duration
	// startErr is why the engine last failed to start, without the retry
	// wait lastError adds, so the tools that need an engine report it
	// (issue #2051). It is empty while an engine runs or none should.
	startErr string
	// ghRunCommand replaces the engine's gh calls in tests.
	ghRunCommand func(context.Context, ...string) ([]byte, error)
	// sites holds the hosts project_site_fetch may read, and siteClient
	// replaces its HTTP client in tests.
	sites      siteHostCache
	siteClient *http.Client
	// mentionRouter prompts the built-in Code Loop agent; see
	// SetMentionRouter.
	mentionRouter atomic.Pointer[MentionRouter]
	// rateLimitObserver learns when the GitHub REST rate limit runs out and
	// resets (issue #1693).
	rateLimitObserver atomic.Pointer[func(core.GitHubRateLimit)]
	// aviaryRunner runs in-process agent definitions; see
	// SetAviaryAgentRunner.
	aviaryRunner atomic.Pointer[AviaryAgentRunner]
	// jobToolServer serves each job's MCP read and wait tools; see
	// SetJobToolServer.
	jobToolServer atomic.Pointer[JobToolServer]
	// threads caches the GitHub threads jobs read through those tools, so
	// concurrent jobs waiting on the same issue share one read.
	threads threadCache
	// usageRecorder receives each job run's token use; see
	// SetUsageRecorder.
	usageRecorder atomic.Pointer[UsageRecorder]
	// scheduleSource lists core's scheduled tasks; see SetScheduleSource.
	scheduleSource atomic.Pointer[ScheduleSource]
	// projectObserver receives project events, and projectStates is what
	// it last heard of each target; see SetProjectObserver.
	projectObserver atomic.Pointer[ProjectObserver]
	projectStates   projectStates
	listDeltas      listDeltas
}

// ScheduleSource lists core's scheduled tasks with their next fire and run
// history, as the scheduler's ListTasks does.
type ScheduleSource func() []domain.ScheduledTask

// SetScheduleSource makes job lists and summaries report each schedule's
// next run from list.
func (m *Manager) SetScheduleSource(list ScheduleSource) {
	m.scheduleSource.Store(&list)
}

// scheduledTasks lists core's scheduled tasks by ID, or nil without a
// schedule source.
func (m *Manager) scheduledTasks() map[string]domain.ScheduledTask {
	list := m.scheduleSource.Load()
	if list == nil || *list == nil {
		return nil
	}
	tasks := map[string]domain.ScheduledTask{}
	for _, task := range (*list)() {
		tasks[task.ID] = task
	}
	return tasks
}

// MentionRouter sends a prompt to the built-in Code Loop agent.
type MentionRouter func(ctx context.Context, prompt string) error

// SetMentionRouter makes engines started from now on send direct mentions on
// finished or paused jobs to the Code Loop agent through route, which must not
// block on the agent's answer.
func (m *Manager) SetMentionRouter(route MentionRouter) {
	m.mentionRouter.Store(&route)
}

// SetUsageRecorder makes engines started from now on report each agent run's
// token use, each job run's wall time, and each issue's merged or failed
// outcome to record, so Code Loop jobs count toward core usage tracking.
func (m *Manager) SetUsageRecorder(record UsageRecorder) {
	m.usageRecorder.Store(&record)
}

// The backoff between engine starts that failed to resolve the authenticated
// gh login, which a rate limit or network error fails transiently.
var (
	loginRetryInitial = 5 * time.Second
	loginRetryMax     = 5 * time.Minute
)

// errLoginLookup marks an engine start that failed resolving the
// authenticated gh login; the manager retries it with backoff.
var errLoginLookup = errors.New("resolve the authenticated gh user for allowed_commenters")

// engineRun is one running engine and what it needs to shut down.
type engineRun struct {
	engine       *Engine
	settings     engineSettings
	cancel       context.CancelFunc
	done         chan struct{}
	checkpointer *shutdownCheckpointer
	cleanup      []func()
	// signIn and driver are browser delivery's GitHub sign-in and browser,
	// nil in other modes.
	signIn *browser.SignInRecovery
	driver browser.Handover
	// filters are the per-target filters the engine reads, updated live.
	filters *core.FilterOverrides
	// manual is the set of manual-mode targets the engine reads, updated
	// live.
	manual *core.ManualTargets
}

// NewManager returns a manager that keeps its work state and job transcripts
// under stateDir.
func NewManager(stateDir string) (*Manager, error) {
	identity, err := newIdentity()
	if err != nil {
		return nil, err
	}
	m := &Manager{
		stateDir:    stateDir,
		identity:    identity,
		transcripts: newTranscriptStore(filepath.Join(stateDir, "jobs")),
		jobs:        newJobStore(filepath.Join(stateDir, "jobs.json")),
		reports:     newReporter(),
	}
	// A job cleared or expired from the store takes its transcript with it.
	m.jobs.onRemove = func(keys []string) {
		for _, key := range keys {
			m.transcripts.remove(key)
		}
	}
	return m, nil
}

// Identity is this server's instance identity, as signed into its GitHub
// comments.
func (m *Manager) Identity() string { return string(m.identity) }

// statePath is the engine's work state file.
func (m *Manager) statePath() string { return filepath.Join(m.stateDir, "state.json") }

// SetEngineEnabled turns starting the engine on or off. With it off the
// manager still tracks projects and settings, which lets callers exercise the
// API without reaching GitHub. It is on by default.
func (m *Manager) SetEngineEnabled(enabled bool) {
	m.mu.Lock()
	m.engineOff = !enabled
	m.mu.Unlock()
}

// SetBrowser records Aviary's browser settings, which browser delivery reads
// GitHub through. It takes effect on the next Reconcile.
func (m *Manager) SetBrowser(cfg config.BrowserConfig) {
	m.mu.Lock()
	m.browser = cfg
	m.mu.Unlock()
}

// generalApprovalLocked is the general approval mode of the last
// reconciled config, which jobs follow when Code Loop has no override.
func (m *Manager) generalApprovalLocked() clidefs.ApprovalMode {
	if m.agents == nil {
		return ""
	}
	return m.agents.Approval.Mode
}

// Reconcile applies a newly loaded configuration: the agents, the projects
// each one owns, the models: section, and the approval: section. A
// project's jobs run on projects.model and projects.fallbacks when model is
// set, else on its owning agent's model and fallbacks.
func (m *Manager) Reconcile(cfg *config.Config) {
	m.applyConfig(cfg)
	_ = m.refresh()
}

// ReconcileInBackground applies cfg as Reconcile does, but brings the engine
// in line with it in the background: a new project is in the watched targets,
// and shows in project_status as loading, as soon as it returns, while the
// engine restarts onto it and polls it without holding up the caller.
func (m *Manager) ReconcileInBackground(cfg *config.Config) {
	m.applyConfig(cfg)
	m.goBackground(m.refreshInBackground)
}

func (m *Manager) applyConfig(cfg *config.Config) {
	list := cfg.ProjectList()
	m.reports.configure(list)
	m.changeTargets(func() {
		m.agents = &config.Config{Agents: slices.Clone(cfg.Agents), Models: cfg.Models, Approval: cfg.Approval}
		m.cfg = cfg.Projects
		m.list = list
		m.owners = cfg.ProjectOwners()
	})
}

// refreshInBackground is refresh for a goroutine: refresh logs its own
// failures and records them for project_status.
func (m *Manager) refreshInBackground() { _ = m.refresh() }

// AddWatch starts watching targets until RemoveWatch or the server stops.
func (m *Manager) AddWatch(watch Watch) error {
	if err := m.addWatch(watch); err != nil {
		return err
	}
	return m.refresh()
}

// AddWatchInBackground adds watch as AddWatch does, returning once its
// targets are watched; the engine restarts onto them in the background.
func (m *Manager) AddWatchInBackground(watch Watch) error {
	if err := m.addWatch(watch); err != nil {
		return err
	}
	m.goBackground(m.refreshInBackground)
	return nil
}

// addWatch validates watch and records it, without touching the engine. A
// watch whose settings the engine would reject is not recorded.
func (m *Manager) addWatch(watch Watch) error {
	if len(watch.Targets) == 0 {
		return errors.New("a watch needs at least one target")
	}
	for i, target := range watch.Targets {
		target = strings.TrimSpace(target)
		if _, err := parseTarget(target); err != nil {
			return err
		}
		watch.Targets[i] = target
	}
	var err error
	m.changeTargets(func() {
		m.watches = append(m.watches, watch)
		if _, err = m.settingsLocked(); err != nil {
			m.watches = m.watches[:len(m.watches)-1]
		}
	})
	return err
}

// RemoveWatch stops runtime watches of target. It reports whether one was
// removed.
func (m *Manager) RemoveWatch(target string) bool {
	removed := m.removeWatch(target)
	if removed {
		_ = m.refresh()
	}
	return removed
}

// RemoveWatchInBackground removes target's runtime watches as RemoveWatch
// does, stopping its jobs in the background.
func (m *Manager) RemoveWatchInBackground(target string) bool {
	removed := m.removeWatch(target)
	if removed {
		m.goBackground(m.refreshInBackground)
	}
	return removed
}

func (m *Manager) removeWatch(target string) bool {
	removed := false
	m.changeTargets(func() {
		kept := m.watches[:0]
		for _, watch := range m.watches {
			watch.Targets = slices.DeleteFunc(watch.Targets, func(t string) bool {
				if t == target {
					removed = true
					return true
				}
				return false
			})
			if len(watch.Targets) > 0 {
				kept = append(kept, watch)
			}
		}
		m.watches = kept
	})
	return removed
}

// goBackground runs work on its own goroutine, which Shutdown waits for. It
// does nothing once the manager is shut down.
func (m *Manager) goBackground(work func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		m.background.Go(work)
	}
}

// backgroundStopBudget bounds how long Shutdown waits for background work,
// such as a removed project's data being deleted.
const backgroundStopBudget = 5 * time.Second

func (m *Manager) waitBackground() {
	done := make(chan struct{})
	go func() {
		m.background.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(backgroundStopBudget):
		m.logf("projects background work was still running after %s; going ahead", backgroundStopBudget)
	}
}

// Shutdown checkpoints every running job, committing and pushing its work,
// then stops the engine, waits for background work to finish writing to the
// state directory, and stops every subprocess. It is safe to call more than
// once.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.stopped = true
	m.cancelLoginRetryLocked()
	run := m.running
	m.running = nil
	m.mu.Unlock()
	m.stopRun(run, exitFinal)
	m.waitBackground()
	m.jobs.close()
	process.ReapAll()
}

// engineSettings is everything the engine is built from.
type engineSettings struct {
	Targets      []string            `json:"targets"`
	TargetAgents map[string][]string `json:"target_agents"`
	// KindAgents are the targets whose merge or discuss jobs run on their
	// own specs, keyed by job kind (config.ProjectJobKindMerge or
	// config.ProjectJobKindDiscuss) and then target. A target without an
	// entry runs that kind on TargetAgents.
	KindAgents map[string]map[string][]string `json:"kind_agents,omitempty"`
	// TargetPools and KindPools are the targets whose job specs, or whose
	// merge or discuss specs, start with several interchangeable primaries,
	// and how new jobs are balanced across them (issue #2718).
	TargetPools map[string]config.ModelChoice            `json:"target_pools,omitempty"`
	KindPools   map[string]map[string]config.ModelChoice `json:"kind_pools,omitempty"`
	Agents      []string                                 `json:"agents"`
	// Definitions are core's cli_definitions when the settings were built, so
	// a change to them restarts the run on the new CLI providers.
	Definitions map[string]any `json:"definitions"`
	Interval    time.Duration  `json:"interval"`
	Delivery    string         `json:"delivery"`
	ReadyState  string         `json:"ready_state"`
	Filter      string         `json:"filter"`
	// TargetFilters are the targets with their own filter override, which
	// replaces Filter and AllIssues for them.
	TargetFilters map[string]string `json:"-"`
	// ManualTargets are the targets in manual mode, which are never
	// searched for issues.
	ManualTargets []string `json:"-"`
	// DefaultMode is the shared mode of the projects without their own.
	DefaultMode string               `json:"-"`
	AllIssues   bool                 `json:"all_issues"`
	Approval    clidefs.ApprovalMode `json:"approval"`
	Webhook     config.ProjectsWebhookConfig
	Browser     BrowserOptions `json:"browser"`
	Concurrency int            `json:"-"`
	// ProjectConcurrency maps each saved project with a job limit of its own
	// to it (issue #2696).
	ProjectConcurrency map[string]int `json:"-"`
	// ProjectReserve maps each saved project with slots reserved for it to
	// how many (issue #2698).
	ProjectReserve    map[string]int `json:"-"`
	AllowedCommenters []string       `json:"-"`
	// QuotaLowWater is projects.quota_low_water (#2132).
	QuotaLowWater   int           `json:"quota_low_water,omitempty"`
	NoMerge         bool          `json:"-"`
	NoChangelog     bool          `json:"-"`
	UnblockInterval time.Duration `json:"-"`
	UnblockAgent    string        `json:"-"`
	// UnblockModel is projects.unblock_model, models separated by commas
	// when it lists several, balanced by UnblockBalance per call.
	UnblockModel   string `json:"-"`
	UnblockBalance string `json:"-"`
	// UnblockTargets maps each saved project with its own unblock_model to
	// that model's agent specs, which the watchdog's call for its stuck jobs
	// runs on in place of UnblockAgent and UnblockModel.
	UnblockTargets map[string]config.ModelChoice `json:"-"`
	TempDirs       []string          `json:"-"`
}

// restartKey is the part of the settings a running engine cannot change; the
// fields tagged "-" are applied live.
func (s engineSettings) restartKey() string {
	data, _ := json.Marshal(s)
	return string(data)
}

// settingsLocked resolves the engine settings from the config and watches.
func (m *Manager) settingsLocked() (engineSettings, error) {
	cfg := m.effectiveSettingsLocked()
	targets := config.AgentProjectsConfig(m.list).Targets()
	watchAgents := map[string]string{}
	for _, watch := range m.watches {
		for _, target := range watch.Targets {
			if !slices.Contains(targets, target) {
				targets = append(targets, target)
			}
			if agent := strings.TrimSpace(watch.Agent); agent != "" {
				watchAgents[target] = agent
			}
		}
	}
	targetChoices, defaultSpecs, err := m.jobSpecsLocked(cfg, targets, watchAgents)
	if err != nil {
		return engineSettings{}, err
	}
	kindChoices, unblockTargets := m.kindSpecsLocked(cfg, targets)
	targetAgents, targetPools := splitPools(targetChoices)
	var kindAgents map[string]map[string][]string
	var kindPools map[string]map[string]config.ModelChoice
	for kind, choices := range kindChoices {
		chains, pools := splitPools(choices)
		if kindAgents == nil {
			kindAgents = map[string]map[string][]string{}
		}
		kindAgents[kind] = chains
		if len(pools) > 0 {
			if kindPools == nil {
				kindPools = map[string]map[string]config.ModelChoice{}
			}
			kindPools[kind] = pools
		}
	}
	s := engineSettings{
		Targets:            targets,
		TargetAgents:       targetAgents,
		KindAgents:         kindAgents,
		TargetPools:        targetPools,
		KindPools:          kindPools,
		Agents:             defaultSpecs,
		Definitions:        llm.CLIProviderDefinitions(),
		Interval:           cfg.EffectiveInterval(),
		Delivery:           cfg.EffectiveDelivery(),
		ReadyState:         strings.TrimSpace(cfg.ReadyState),
		Filter:             cfg.EffectiveFilter(),
		TargetFilters:      m.targetFiltersLocked(targets),
		ManualTargets:      m.manualTargetsLocked(targets),
		DefaultMode:        cfg.EffectiveMode(),
		AllIssues:          cfg.AllIssues,
		Approval:           cfg.EffectiveApprovalMode(m.generalApprovalLocked()),
		Concurrency:        cfg.EffectiveConcurrency(),
		ProjectConcurrency: config.AgentProjectsConfig(m.list).Concurrencies(),
		ProjectReserve:     config.AgentProjectsConfig(m.list).Reserves(),
		AllowedCommenters:  cfg.AllowedCommenters,
		NoMerge:            cfg.NoMerge,
		NoChangelog:        cfg.NoChangelog,
		QuotaLowWater:      cfg.QuotaLowWater,
		UnblockInterval:    defaultUnblockInterval,
		UnblockAgent:       strings.TrimSpace(cfg.UnblockAgent),
		UnblockModel:       cfg.UnblockModel.String(),
		UnblockBalance:     config.EffectiveModelBalance(cfg.ModelBalance),
		UnblockTargets:     unblockTargets,
		TempDirs:           cfg.TempDirs,
	}
	if cfg.Webhook != nil {
		s.Webhook = *cfg.Webhook
	}
	if s.Delivery == DeliveryBrowser {
		s.Browser = BrowserOptionsFrom(m.browser)
		s.Browser.Vision, s.Browser.Headed = cfg.BrowserVision, cfg.BrowserVisible
		if _, _, err := ResolveDelivery(s.Delivery, s.Interval, true, s.Browser); err != nil {
			return s, fmt.Errorf("projects: %w", err)
		}
	}
	if s.Webhook.Path == "" {
		s.Webhook.Path = config.DefaultProjectsWebhookPath
	}
	if s.Webhook.Listen == "" {
		s.Webhook.Listen = ":0"
	}
	if s.Webhook.NgrokBinary == "" {
		s.Webhook.NgrokBinary = ngrok.DefaultBinary
	}
	if strings.TrimSpace(cfg.UnblockInterval) != "" {
		interval, err := parseUnblockInterval(cfg.UnblockInterval)
		if err != nil {
			return s, fmt.Errorf("projects.unblock_interval: %w", err)
		}
		s.UnblockInterval = interval
	}
	return s, nil
}

// targetFiltersLocked maps each of targets with a filter override to it: a
// runtime watch's override, else the saved project's.
func (m *Manager) targetFiltersLocked(targets []string) map[string]string {
	saved := config.AgentProjectsConfig(m.list).Filters()
	filters := map[string]string{}
	for _, target := range targets {
		if filter := saved[target]; filter != "" {
			filters[target] = filter
		}
		for _, watch := range m.watches {
			if filter := config.JoinFilter(watch.Filters[target]); filter != "" && slices.Contains(watch.Targets, target) {
				filters[target] = filter
			}
		}
	}
	return filters
}

// projectModeLocked returns target's effective mode and its source: a
// runtime watch's override, else the saved project's, else the shared mode.
func (m *Manager) projectModeLocked(target string, saved map[string]string, global config.ProjectsConfig) (mode, source string) {
	override := saved[target]
	for _, watch := range m.watches {
		if mode, ok := watch.Modes[target]; ok && slices.Contains(watch.Targets, target) {
			override = mode
		}
	}
	return global.ModeFor(override)
}

// projectModesLocked maps every one of targets to its effective mode and to
// that mode's source, "project" or "global".
func (m *Manager) projectModesLocked(targets []string) (modes, sources map[string]string) {
	saved := config.AgentProjectsConfig(m.list).Modes()
	global := m.effectiveSettingsLocked()
	modes = make(map[string]string, len(targets))
	sources = make(map[string]string, len(targets))
	for _, target := range targets {
		modes[target], sources[target] = m.projectModeLocked(target, saved, global)
	}
	return modes, sources
}

// manualTargetsLocked lists the targets whose effective mode is manual.
func (m *Manager) manualTargetsLocked(targets []string) []string {
	modes, _ := m.projectModesLocked(targets)
	var manual []string
	for _, target := range targets {
		if modes[target] == config.ProjectModeManual {
			manual = append(manual, target)
		}
	}
	return manual
}

// ProjectMode returns target's effective mode, "watch" or "manual", and its
// source: "project" for the project's own override, else "global".
func (m *Manager) ProjectMode(target string) (mode, source string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	modes, sources := m.projectModesLocked([]string{target})
	return modes[target], sources[target]
}

// ProjectModes maps every one of targets to its effective mode and to that
// mode's source.
func (m *Manager) ProjectModes(targets []string) (modes, sources map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.projectModesLocked(targets)
}

// DefaultMode returns the shared mode, "watch" or "manual", that projects
// without their own override follow.
func (m *Manager) DefaultMode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.effectiveSettingsLocked().EffectiveMode()
}

// SetWatchMode sets or, with an empty mode or "inherit", clears the mode
// override of target's runtime watch. It reports whether target has a
// runtime watch.
func (m *Manager) SetWatchMode(target, mode string) (bool, error) {
	mode, err := config.NormalizeProjectModeOverride(mode)
	if err != nil {
		return false, err
	}
	m.mu.Lock()
	found := setWatchOverrideLocked(m.watches, target, func(w *Watch) *map[string]string { return &w.Modes }, mode, mode == "")
	m.mu.Unlock()
	if !found {
		return false, nil
	}
	return true, m.refresh()
}

// SetWatchFinishedTTL sets or, with an empty value or "inherit", clears the
// finished_ttl override of target's runtime watch. It reports whether target
// has a runtime watch.
func (m *Manager) SetWatchFinishedTTL(target, ttl string) (bool, error) {
	ttl, err := config.NormalizeFinishedTTLOverride(ttl)
	if err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return setWatchOverrideLocked(m.watches, target, func(w *Watch) *map[string]string { return &w.FinishedTTLs }, ttl, ttl == ""), nil
}

// SetWatchFilter sets or, with an empty filter, clears the filter override
// of target's runtime watch. It reports whether target has a runtime watch.
func (m *Manager) SetWatchFilter(target string, filter []string) (bool, error) {
	m.mu.Lock()
	found := setWatchOverrideLocked(m.watches, target, func(w *Watch) *map[string][]string { return &w.Filters }, slices.Clone(filter), config.JoinFilter(filter) == "")
	m.mu.Unlock()
	if !found {
		return false, nil
	}
	return true, m.refresh()
}

// setWatchOverrideLocked sets, or with remove deletes, target's entry in the
// per-target override map field selects on every watch of target, replacing
// each map with a copy. It reports whether any watch covers target.
func setWatchOverrideLocked[V any](watches []Watch, target string, field func(*Watch) *map[string]V, value V, remove bool) bool {
	found := false
	for i := range watches {
		if !slices.Contains(watches[i].Targets, target) {
			continue
		}
		found = true
		overrides := maps.Clone(*field(&watches[i]))
		if overrides == nil {
			overrides = map[string]V{}
		}
		if remove {
			delete(overrides, target)
		} else {
			overrides[target] = value
		}
		*field(&watches[i]) = overrides
	}
	return found
}

// splitPools returns each choice's specs, primaries then fallbacks, and the
// choices with several primaries to balance new jobs across.
func splitPools(choices map[string]config.ModelChoice) (map[string][]string, map[string]config.ModelChoice) {
	chains := make(map[string][]string, len(choices))
	var pools map[string]config.ModelChoice
	for target, choice := range choices {
		chains[target] = choice.Chain()
		if choice.Balanced() {
			if pools == nil {
				pools = map[string]config.ModelChoice{}
			}
			pools[target] = choice
		}
	}
	return chains, pools
}

// jobSpecsLocked resolves each target's job specs, primaries then
// fallbacks, from the saved project's own model override, else the
// settings' model override, else the Aviary agent that owns it, and the
// spec of jobs no target owns: the first target's first.
func (m *Manager) jobSpecsLocked(settings config.ProjectsConfig, targets []string, watchAgents map[string]string) (map[string]config.ModelChoice, []string, error) {
	agents := m.modelConfigLocked(settings)
	saved := config.AgentProjectsConfig(m.list).Models()
	targetAgents := map[string]config.ModelChoice{}
	for _, target := range targets {
		name := watchAgents[target]
		if name == "" {
			name = m.owners[target]
		}
		if name == "" {
			// Like any Aviary agent without a model, a runtime watch no agent
			// owns takes models.defaults; only its CLI models can run a job.
			specs := config.ProjectJobSpecs(agents, "", saved[target])
			if specs.Empty() {
				return nil, nil, fmt.Errorf("projects: %s is owned by no agent and models.defaults names no cli/ model; watch it with an agent", target)
			}
			targetAgents[target] = specs
			continue
		}
		specs := config.ProjectJobSpecs(agents, name, saved[target])
		if specs.Empty() {
			return nil, nil, fmt.Errorf("projects: %s belongs to agent %q, which is not configured or has no model", target, name)
		}
		targetAgents[target] = specs
	}
	var defaultSpecs []string
	if len(targets) > 0 {
		defaultSpecs = targetAgents[targets[0]].Chain()[:1]
	}
	return targetAgents, defaultSpecs, nil
}

// kindSpecsLocked resolves the specs of every saved project's own merge and
// discuss models, keyed by job kind and then target, and the spec of every
// saved project's own unblock_model, keyed by target (issue #1909). A
// project without its own model for a kind has no entry, so that kind
// inherits its job specs.
func (m *Manager) kindSpecsLocked(settings config.ProjectsConfig, targets []string) (map[string]map[string]config.ModelChoice, map[string]config.ModelChoice) {
	cfg := m.modelConfigLocked(settings)
	saved := config.AgentProjectsConfig(m.list)
	var kindAgents map[string]map[string]config.ModelChoice
	for _, kind := range config.ProjectJobKinds {
		models := saved.KindModels(kind)
		for _, target := range targets {
			list, ok := models[target]
			if !ok {
				continue
			}
			specs := config.ModelOverrideSpecs(cfg.Models, list)
			if specs.Empty() {
				continue
			}
			if kindAgents == nil {
				kindAgents = map[string]map[string]config.ModelChoice{}
			}
			if kindAgents[kind] == nil {
				kindAgents[kind] = map[string]config.ModelChoice{}
			}
			kindAgents[kind][target] = specs
		}
	}
	var unblock map[string]config.ModelChoice
	models := saved.UnblockModels()
	for _, target := range targets {
		model, ok := models[target]
		if !ok {
			continue
		}
		if specs := config.ModelOverrideSpecs(cfg.Models, model); !specs.Empty() {
			if unblock == nil {
				unblock = map[string]config.ModelChoice{}
			}
			unblock[target] = specs
		}
	}
	return kindAgents, unblock
}

// modelConfigLocked is the config job models resolve against: the agents,
// models: and approval: sections with settings, the projects settings the
// watches leave in force, so projects.model and projects.fallbacks apply.
func (m *Manager) modelConfigLocked(settings config.ProjectsConfig) *config.Config {
	agents := config.Config{}
	if m.agents != nil {
		agents = *m.agents
	}
	agents.Projects = settings
	return &agents
}

// effectiveSettingsLocked is the projects settings with every runtime
// watch's settings laid over them, as settingsLocked resolves them.
func (m *Manager) effectiveSettingsLocked() config.ProjectsConfig {
	cfg := m.cfg
	for _, watch := range m.watches {
		cfg = cfg.Override(watch.Settings)
	}
	return cfg
}

// ProjectModel is the model a project's jobs run on: the specs in fallback
// order and where they come from, "from project", "project override",
// "from agent <name>", or "from models.defaults".
type ProjectModel struct {
	// Model is the first primary.
	Model string `json:"model"`
	// Primaries are every primary new jobs are balanced across, and Balance
	// how (issue #2718); a single model has one primary and no balance.
	Primaries []string `json:"primaries"`
	Balance   string   `json:"balance,omitempty"`
	Fallbacks []string `json:"fallbacks"`
	Source    string   `json:"source"`
}

// newProjectModel is the project model of chain, whose primaries are
// pool's when it has several, else its first spec alone.
func newProjectModel(chain []string, pool config.ModelChoice, source string) ProjectModel {
	model := ProjectModel{Primaries: []string{}, Fallbacks: []string{}, Source: source}
	if len(chain) == 0 {
		return model
	}
	primaries := 1
	if pool.Balanced() {
		primaries = len(pool.Model.Names())
		model.Balance = config.EffectiveModelBalance(pool.Balance)
	}
	primaries = min(primaries, len(chain))
	model.Model = chain[0]
	model.Primaries = append(model.Primaries, chain[:primaries]...)
	model.Fallbacks = append(model.Fallbacks, chain[primaries:]...)
	return model
}

// String renders the model as project status shows it, such as
// "claude/opus (project override)", or for several primaries
// "claude/opus, codex/gpt-5 (round_robin, project override)".
func (p ProjectModel) String() string {
	if p.Model == "" {
		return ""
	}
	if len(p.Primaries) > 1 {
		return strings.Join(p.Primaries, ", ") + " (" + p.Balance + ", " + p.Source + ")"
	}
	return p.Model + " (" + p.Source + ")"
}

// IsSavedProject reports whether target is a saved project, listed under
// an agent's projects in aviary.yaml, rather than only a runtime watch.
func (m *Manager) IsSavedProject(target string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Contains(config.AgentProjectsConfig(m.list).Targets(), strings.TrimSpace(target))
}

// ResolveTarget returns the spelling under which target is watched, saved
// or as a runtime watch, when it names a watched project spelled another way
// (such as a repository URL for an OWNER/REPO project). Otherwise it returns
// target trimmed.
func (m *Manager) ResolveTarget(target string) string {
	target = strings.TrimSpace(target)
	m.mu.Lock()
	defer m.mu.Unlock()
	watched := config.AgentProjectsConfig(m.list).Targets()
	for _, watch := range m.watches {
		watched = append(watched, watch.Targets...)
	}
	if slices.Contains(watched, target) {
		return target
	}
	for _, existing := range watched {
		if core.SameTarget(existing, target) {
			return existing
		}
	}
	return target
}

// ProjectModels returns the effective job model of every watched target.
func (m *Manager) ProjectModels() map[string]ProjectModel {
	m.mu.Lock()
	defer m.mu.Unlock()
	settings, err := m.settingsLocked()
	if err != nil {
		return map[string]ProjectModel{}
	}
	return m.projectModelsLocked(settings)
}

// projectModelsLocked returns the effective job model of every target of
// settings.
func (m *Manager) projectModelsLocked(settings engineSettings) map[string]ProjectModel {
	cfg := m.modelConfigLocked(m.effectiveSettingsLocked())
	saved := config.AgentProjectsConfig(m.list).Models()
	models := make(map[string]ProjectModel, len(settings.Targets))
	for _, target := range settings.Targets {
		source := config.ProjectModelSource(cfg, m.projectAgentLocked(target), saved[target])
		models[target] = newProjectModel(settings.TargetAgents[target], settings.TargetPools[target], source)
	}
	return models
}

// Model kinds project_status reports beside each project's job model: the
// saved project's own merge, discuss and unblock models.
const unblockModelKind = "unblock"

// projectKindModelsLocked returns, for every target of settings, the model
// its merge and discuss jobs and its watchdog unblock call run on, and
// where each comes from (issue #1909): "from project merge_model" and the
// like for the project's own, else the project's job model and source for
// merge and discuss, and the shared unblock settings for unblock.
func (m *Manager) projectKindModelsLocked(settings engineSettings, models map[string]ProjectModel) map[string]map[string]ProjectModel {
	shared := sharedUnblockModel(settings)
	kinds := make(map[string]map[string]ProjectModel, len(settings.Targets))
	for _, target := range settings.Targets {
		entry := map[string]ProjectModel{}
		for _, kind := range config.ProjectJobKinds {
			specs := settings.KindAgents[kind][target]
			if len(specs) == 0 {
				entry[kind] = models[target]
				continue
			}
			entry[kind] = newProjectModel(specs, settings.KindPools[kind][target], config.ProjectKindModelSource(kind))
		}
		if choice, ok := settings.UnblockTargets[target]; ok {
			entry[unblockModelKind] = newProjectModel(choice.Chain(), choice, config.ProjectKindModelSource(unblockModelKind))
		} else {
			entry[unblockModelKind] = shared
		}
		kinds[target] = entry
	}
	return kinds
}

// Sources of the shared unblock model, as project_status reports it.
const (
	unblockSourceShared = "shared unblock settings"
	unblockSourceCoding = "coding agent"
)

// sharedUnblockModel is the model the watchdog's unblock call runs on for a
// project without its own unblock_model: projects.unblock_agent with
// projects.unblock_model, either falling back to the coding agent's.
func sharedUnblockModel(s engineSettings) ProjectModel {
	model := ProjectModel{Primaries: []string{}, Fallbacks: []string{}, Source: unblockSourceCoding}
	base := s.UnblockAgent
	if base != "" || s.UnblockModel != "" {
		model.Source = unblockSourceShared
	}
	if base == "" && len(s.Agents) > 0 {
		base = s.Agents[0]
	}
	if base == "" {
		return model
	}
	spec, err := parseAgentSpec(base)
	if err != nil {
		model.Model, model.Primaries = base, []string{base}
		return model
	}
	names := []string{spec.Model}
	if list, err := config.ParseModelList(s.UnblockModel); err == nil && !list.Empty() {
		names = list.Names()
	}
	for _, name := range names {
		spec.Model = name
		model.Primaries = append(model.Primaries, spec.String())
	}
	model.Model = model.Primaries[0]
	if len(model.Primaries) > 1 {
		model.Balance = config.EffectiveModelBalance(s.UnblockBalance)
	}
	return model
}

// ProjectKindModels returns the merge, discuss and unblock models of every
// watched target, keyed by target and then kind.
func (m *Manager) ProjectKindModels() map[string]map[string]ProjectModel {
	m.mu.Lock()
	defer m.mu.Unlock()
	settings, err := m.settingsLocked()
	if err != nil {
		return map[string]map[string]ProjectModel{}
	}
	return m.projectKindModelsLocked(settings, m.projectModelsLocked(settings))
}

// runsOn reports whether a job running agent with model runs on one of the
// project model's specs.
func (p ProjectModel) runsOn(agent, model string) bool {
	for _, value := range append([]string{p.Model}, p.Fallbacks...) {
		spec, err := parseAgentSpec(value)
		if err == nil && spec.Name == agent && (model == "" || spec.Model == model) {
			return true
		}
	}
	return false
}

// refresh brings the running engine in line with the settings: nothing when
// they match, a live update when only live settings changed, and a restart
// otherwise.
func (m *Manager) refresh() error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return nil
	}
	settings, err := m.settingsLocked()
	if err != nil {
		m.lastError = err.Error()
		m.startErr = err.Error()
		m.mu.Unlock()
		m.logf("projects settings rejected: %v", err)
		return err
	}
	key := settings.restartKey()
	run := m.running
	if run != nil && key == m.lastKey {
		m.mu.Unlock()
		return m.applyLive(run, settings)
	}
	m.running = nil
	m.lastKey = key
	engineOff := m.engineOff || m.held.Load()
	if len(settings.Targets) == 0 || engineOff {
		m.cancelLoginRetryLocked()
	}
	m.mu.Unlock()
	if run != nil {
		m.logf("projects settings changed; restarting the engine (running jobs are checkpointed and resume)")
		m.stopRun(run, exitFinal)
	}
	if len(settings.Targets) == 0 || engineOff {
		m.setStartError("")
		m.snapshot.Store(nil)
		return nil
	}
	next, err := m.startRun(settings)
	if err != nil {
		if errors.Is(err, errLoginLookup) {
			m.retryLoginLater(err)
			return err
		}
		m.setStartError(err.Error())
		m.logf("projects engine failed to start: %v", err)
		return err
	}
	m.mu.Lock()
	m.cancelLoginRetryLocked()
	if m.stopped || m.running != nil {
		m.mu.Unlock()
		m.stopRun(next, exitFinal)
		return nil
	}
	m.running = next
	m.lastError = ""
	m.startErr = ""
	m.mu.Unlock()
	return nil
}

// retryLoginLater schedules another engine start after the gh login lookup
// failed, doubling the wait each time up to loginRetryMax. A start a settings
// change forced while a retry was already pending keeps that retry and its
// wait, so adding projects in quick succession does not push the next attempt
// further out (issue #2051).
func (m *Manager) retryLoginLater(err error) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.startErr = err.Error()
	if m.loginRetry != nil {
		delay := time.Until(m.loginRetryAt).Round(time.Second)
		m.lastError = fmt.Sprintf("waiting %s to retry starting the engine: %v", delay, err)
		m.mu.Unlock()
		return
	}
	delay := m.loginRetryDelay
	if delay <= 0 {
		delay = loginRetryInitial
	}
	m.loginRetryDelay = min(2*delay, loginRetryMax)
	var timer *time.Timer
	// The callback takes m.mu before reading timer, which is assigned while
	// m.mu is still held here.
	timer = time.AfterFunc(delay, func() {
		m.mu.Lock()
		if m.loginRetry == timer {
			m.loginRetry = nil
		}
		m.mu.Unlock()
		_ = m.refresh()
	})
	m.loginRetry = timer
	m.loginRetryAt = time.Now().Add(delay)
	m.lastError = fmt.Sprintf("waiting %s to retry starting the engine: %v", delay, err)
	m.mu.Unlock()
	m.logf("projects engine waiting %s to retry starting: %v", delay, err)
}

// cancelLoginRetryLocked drops a pending login retry and resets its backoff.
// m.mu must be held.
func (m *Manager) cancelLoginRetryLocked() {
	if m.loginRetry != nil {
		m.loginRetry.Stop()
		m.loginRetry = nil
	}
	m.loginRetryAt = time.Time{}
	m.loginRetryDelay = 0
}

// setStartError records why the engine failed to start, or clears it.
func (m *Manager) setStartError(text string) {
	m.mu.Lock()
	m.lastError = text
	m.startErr = text
	m.mu.Unlock()
}

// ErrEngineNotRunning is returned by calls that need a running engine when
// projects are watched but the engine is not running, wrapped with why.
var ErrEngineNotRunning = errors.New("the Code Loop engine is not running")

// notRunning is the error a call that needs the engine returns without one:
// ErrNotWatching only when no project is saved or watched, and otherwise why
// the engine is not running, such as its startup error and when the next
// start is tried (issue #2051).
func (m *Manager) notRunning() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	settings, err := m.settingsLocked()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrEngineNotRunning, err)
	}
	if len(settings.Targets) == 0 {
		return ErrNotWatching
	}
	switch {
	case m.startErr != "" && m.loginRetry != nil:
		// Rounded up, so a wait under a second never reads as 0s.
		wait := max((time.Until(m.loginRetryAt) + time.Second - 1).Truncate(time.Second), 0)
		return fmt.Errorf("%w: %s; retrying in %s", ErrEngineNotRunning, m.startErr, wait)
	case m.startErr != "":
		return fmt.Errorf("%w: %s", ErrEngineNotRunning, m.startErr)
	case m.engineOff:
		return fmt.Errorf("%w: starting it is turned off", ErrEngineNotRunning)
	case m.held.Load():
		return fmt.Errorf("%w: a safe restart is holding it", ErrEngineNotRunning)
	default:
		return fmt.Errorf("%w: it is still starting; try again", ErrEngineNotRunning)
	}
}

// applyLive pushes the settings a running engine accepts without a restart.
func (m *Manager) applyLive(run *engineRun, s engineSettings) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	interval := unblockIntervalText(s.UnblockInterval)
	update := SettingsUpdate{
		Concurrency:     &s.Concurrency,
		NoMerge:         &s.NoMerge,
		NoChangelog:     &s.NoChangelog,
		TempDirs:        &s.TempDirs,
		UnblockInterval: &interval,
		UnblockAgent:    &s.UnblockAgent,
		UnblockModel:    &s.UnblockModel,
	}
	if len(s.AllowedCommenters) > 0 {
		update.AllowedCommenters = &s.AllowedCommenters
	}
	run.filters.Set(s.TargetFilters)
	run.engine.SetUnblockTargets(s.UnblockTargets)
	run.engine.SetProjectConcurrency(s.ProjectConcurrency)
	run.engine.SetProjectReserves(s.ProjectReserve)
	// A project switched back to watch mode is searched for work at once.
	if left := run.manual.Set(s.ManualTargets); len(left) > 0 {
		m.logf("%s switched to watch mode; checking for issues now", strings.Join(left, ", "))
		run.engine.nudgePoll()
	}
	if _, err := run.engine.ApplySettings(ctx, update); err != nil {
		m.logf("projects settings not applied: %v", err)
		return err
	}
	return nil
}

// startRun builds and starts an engine.
func (m *Manager) startRun(s engineSettings) (*engineRun, error) {
	registry, err := llm.CLIProviderRegistry()
	if err != nil {
		return nil, err
	}
	for _, spec := range allAgentSpecs(s) {
		parsed, err := parseAgentSpecIn(registry, spec)
		if err != nil {
			return nil, fmt.Errorf("agent %q: %w", spec, err)
		}
		if parsed.Name == aviaryAgent && parsed.Model == "" {
			return nil, fmt.Errorf("agent %q: name the Aviary agent to run, as aviary/<agent>", spec)
		}
	}
	unblock := unblockConfig{Agent: s.UnblockAgent, Model: s.UnblockModel, Balance: s.UnblockBalance}
	if err := validateUnblockAgent(registry, unblock); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &engineRun{settings: s, cancel: cancel, done: make(chan struct{}), filters: core.NewFilterOverrides(s.TargetFilters), manual: core.NewManualTargets(s.ManualTargets)}
	fail := func(err error) (*engineRun, error) {
		cancel()
		for _, cleanup := range run.cleanup {
			cleanup()
		}
		return nil, err
	}
	gh := GHCLI{Binary: "gh", ReadyState: s.ReadyState, Filter: s.Filter, AllIssues: s.AllIssues, FilterOverrides: run.filters, publicRepoCache: &sync.Map{}, selfLoginCache: &sync.Map{}, runCommand: m.ghRunCommand}
	if m.ghRunCommand == nil {
		// Tests that stub gh expect its plain arguments, so only real gh
		// goes through conditional requests (issue #1693).
		gh.rest = newGHREST()
	}
	allowed := s.AllowedCommenters
	if len(allowed) == 0 {
		login, err := gh.resolveSelfLogin(ctx)
		if err != nil {
			return fail(fmt.Errorf("%w: %w", errLoginLookup, err))
		}
		allowed = []string{login}
	}
	selfLogin, err := gh.resolveSelfLogin(ctx)
	if err != nil {
		m.logf("resolve authenticated gh user: %v; comments mentioning it will not trigger rechecks", err)
	}
	active := &activeAgents{}
	run.checkpointer = newShutdownCheckpointer(active, m.logf)
	var agentCursor *atomic.Uint64
	if len(s.Agents) > 1 {
		agentCursor = &atomic.Uint64{}
	}
	var engine *Engine
	runner := CommandRunner{
		Agents:            s.Agents,
		Agent:             s.Agents[0],
		TargetAgents:      s.TargetAgents,
		KindAgents:        s.KindAgents,
		TargetPools:       s.TargetPools,
		KindPools:         s.KindPools,
		Repo:              s.Targets[0],
		Identity:          m.identity,
		Approval:          s.Approval,
		NoMerge:           s.NoMerge,
		NoChangelog:       s.NoChangelog,
		Definitions:       registry,
		AllowedCommenters: allowed,
		agentCursor:       agentCursor,
		Active:            active,
		Transcripts:       m.transcripts,
		CloneRoot:         func() (string, error) { return engine.CloneRoot() },
		Quotas:            m.latestQuotas,
		QuotaLowWater:     s.QuotaLowWater,
		Logf:              m.logf,
	}
	if aviary := m.aviaryRunner.Load(); aviary != nil {
		runner.Aviary = *aviary
	}
	if tools := m.jobToolServer.Load(); tools != nil {
		runner.JobTools = *tools
	}
	runner.Delivery = s.Delivery
	if record := m.usageRecorder.Load(); record != nil {
		runner.RecordUsage = *record
	}
	quota := clidoctor.CombinedQuota(clidoctor.QuotaReaders(registry, quotaAgentNames(s), runner.binary))
	events := make(chan WebhookEvent, 1)
	engine = &Engine{
		Repo:              s.Targets[0],
		Targets:           s.Targets,
		Manual:            run.manual,
		Interval:          s.Interval,
		UseWebhooks:       s.Delivery == "webhook",
		Events:            events,
		Concurrency:       s.Concurrency,
		StatePath:         m.statePath(),
		ReadyState:        s.ReadyState,
		Issues:            gh,
		Discussions:       gh,
		Candidates:        gh,
		Status:            gh,
		Comments:          gh,
		Mentions:          gh,
		Projects:          gh,
		Identity:          m.identity,
		AllowedCommenters: allowed,
		SelfLogin:         selfLogin,
		UI:                m,
		Quota: func(ctx context.Context) map[string]string {
			readings := quota(ctx)
			m.quotas.Store(&readings)
			return readings
		},
		Runner:        runner,
		Active:        active,
		Registry:      registry,
		Out:           io.Discard,
		Transcripts:   m.transcripts,
		Held:          m.heldForRestart,
		RestartNotice: m.restartNotice,
		githubAPI:     gh.rest,
		RateLimitNotice: func(status core.GitHubRateLimit) {
			if observe := m.rateLimitObserver.Load(); observe != nil && *observe != nil {
				(*observe)(status)
			}
		},
	}
	if route := m.mentionRouter.Load(); route != nil && *route != nil {
		engine.RouteMention = *route
	}
	engine.RecordUsage = runner.RecordUsage
	engine.noMerge.Store(s.NoMerge)
	engine.noChangelog.Store(s.NoChangelog)
	engine.SetTempDirs(s.TempDirs)
	engine.SetUnblockInterval(s.UnblockInterval)
	engine.SetUnblockAgent(unblock)
	engine.SetUnblockTargets(s.UnblockTargets)
	engine.SetProjectConcurrency(s.ProjectConcurrency)
	engine.SetProjectReserves(s.ProjectReserve)
	run.engine = engine
	// Once a run's work is checkpointed, its issue's ownership is handed back
	// so the next instance can pick it up at once (issue #420).
	run.checkpointer.SetRescind(engine.rescindOwnership)
	if engine.UseWebhooks {
		if err := m.startWebhooks(ctx, run, gh, events); err != nil {
			return fail(err)
		}
	}
	if s.Delivery == DeliveryBrowser {
		if err := m.startBrowser(ctx, run, gh); err != nil {
			return fail(err)
		}
	}
	go func() {
		defer close(run.done)
		if err := engine.Run(ctx); err != nil && ctx.Err() == nil {
			m.setStartError(err.Error())
			m.logf("projects engine stopped: %v", err)
		}
	}()
	return run, nil
}

// startWebhooks starts the webhook listener, its ngrok tunnel, and the
// repository webhooks that point at it.
func (m *Manager) startWebhooks(ctx context.Context, run *engineRun, gh GHCLI, events chan WebhookEvent) error {
	s := run.settings.Webhook
	secret, err := resolveWebhookSecret(s.Secret)
	if err != nil {
		return err
	}
	listener, err := listenForWebhooks(s.Listen)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: WebhookHandler{Events: events, Secret: secret, WebhookPath: s.Path}, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.logf("webhook server: %v", err)
		}
	}()
	run.cleanup = append(run.cleanup, func() { _ = server.Close() })
	output := logWriter{logf: m.logf}
	listenAddr := listener.Addr().String()
	m.logf("webhook server listening on %s%s", listenAddr, s.Path)
	ngrokAddr := ngrokTargetAddr(listenAddr)
	tunnel, err := ngrok.Start(ctx, s.NgrokBinary, ngrokAddr, output)
	if err != nil {
		return err
	}
	supervisor := &tunnelSupervisor{tunnel: tunnel}
	run.cleanup = append(run.cleanup, func() { _ = supervisor.Close() })
	endpoint, err := ngrok.WebhookURL(tunnel.URL(), s.Path)
	if err != nil {
		return err
	}
	m.logf("ngrok tunnel ready at %s", tunnel.URL())
	for _, target := range run.settings.Targets {
		if _, err := gh.ConfigureWebhook(ctx, target, endpoint, secret); err != nil {
			if errors.Is(err, errProjectWebhookUnavailable) || errors.Is(err, errWebhookPartiallyConfigured) {
				m.logf("%v", err)
				continue
			}
			return err
		}
		m.logf("configured GitHub webhook for %s", target)
	}
	supervisor.webhookPath = s.Path
	supervisor.reconciler = newWebhookReconciler(gh, run.settings.Targets, endpoint, secret, m.logf)
	supervisor.start = func(ctx context.Context) (webhookTunnel, error) {
		tunnel, err := ngrok.Start(ctx, s.NgrokBinary, ngrokAddr, output)
		if err != nil {
			return nil, err
		}
		return tunnel, nil
	}
	supervisor.probe, supervisor.logf = probeTunnel, m.logf
	run.engine.Webhooks = supervisor.reconcile
	run.engine.WebhookOnline = supervisor.online
	return nil
}

// startBrowserDriver launches the browser browser delivery reads through. It
// is a variable so tests can run the manager without a browser.
var startBrowserDriver = browser.Start

// openWebhookAuthStore opens the credential store that auth:<key> webhook
// secrets resolve from; tests replace it.
var openWebhookAuthStore = func() (auth.Store, error) {
	return auth.NewFileStore(filepath.Join(store.SubDir(store.DirAuth), "credentials.json"))
}

// resolveWebhookSecret resolves an auth:<key> webhook secret through the
// credential store, the same way core resolves its other secrets. A plain
// value is returned unchanged.
func resolveWebhookSecret(secret string) (string, error) {
	if !strings.HasPrefix(secret, "auth:") {
		return secret, nil
	}
	st, err := openWebhookAuthStore()
	if err != nil {
		return "", fmt.Errorf("projects webhook secret: %w", err)
	}
	resolved, err := auth.Resolve(st, secret)
	if err != nil {
		return "", fmt.Errorf("projects webhook secret: %w", err)
	}
	return resolved, nil
}

// startBrowser starts Aviary's browser for browser delivery and points the
// engine's GitHub reads at it.
func (m *Manager) startBrowser(ctx context.Context, run *engineRun, gh GHCLI) error {
	options := run.settings.Browser
	driver, err := startBrowserDriver(ctx, options.Config())
	if err != nil {
		return fmt.Errorf("start Aviary's browser for browser delivery: %w; set delivery: poll in an agent's projects settings to read GitHub through gh instead", err)
	}
	// The browser closes cleanly with the engine, including when Aviary exits.
	run.cleanup = append(run.cleanup, func() { _ = driver.Close() })
	run.signIn = ApplyBrowserSources(run.engine, driver, options, gh)
	run.driver = driver
	m.logf("browser delivery reading GitHub through Aviary's browser (profile %s)", describeProfile(options.Profile))
	return nil
}

// stopRun checkpoints and stops one engine, waiting a bounded time for it.
// kind says whether the process is exiting for good or restarting.
func (m *Manager) stopRun(run *engineRun, kind exitKind) {
	if run == nil {
		return
	}
	run.checkpointer.Checkpoint(kind)
	run.cancel()
	select {
	case <-run.done:
	case <-time.After(shutdownDrainBudget):
		m.logf("projects engine was still stopping after %s; stopping its processes and going ahead", shutdownDrainBudget)
	}
	for _, cleanup := range run.cleanup {
		cleanup()
	}
}

// aviaryAgent is the built-in definition that runs a job on an Aviary agent
// in-process: aviary/<agent> runs a turn on <agent> through core's agent
// runner.
const aviaryAgent = clidefs.Aviary

// allAgentSpecs lists every agent spec the settings may dispatch to.
func allAgentSpecs(s engineSettings) []string {
	specs := append([]string(nil), s.Agents...)
	for _, target := range s.Targets {
		for _, spec := range s.targetSpecs(target) {
			if !slices.Contains(specs, spec) {
				specs = append(specs, spec)
			}
		}
	}
	return specs
}

// targetSpecs lists every agent spec target's jobs may run on: its job
// specs, then its own merge and discuss specs.
func (s engineSettings) targetSpecs(target string) []string {
	specs := append([]string(nil), s.TargetAgents[target]...)
	for _, kind := range config.ProjectJobKinds {
		for _, spec := range s.KindAgents[kind][target] {
			if !slices.Contains(specs, spec) {
				specs = append(specs, spec)
			}
		}
	}
	return specs
}

// quotaAgentNames lists the agent names whose quota is read.
func quotaAgentNames(s engineSettings) []string {
	var names []string
	for _, spec := range allAgentSpecs(s) {
		if name := agentProvider(spec); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// StatusCLI is one CLI provider in project_status: the models its jobs run
// on, from the provider/model agent specs, and the provider's own quota. A
// provider/model pair is a model of its provider, not a second provider.
type StatusCLI struct {
	Name   string   `json:"name"`
	Models []string `json:"models"`
	Quota  string   `json:"quota"`
	// QuotaState tells the boards why Quota is what it is (#2105).
	QuotaState QuotaState `json:"quota_state"`
}

// QuotaState is whether a provider's quota has been read.
type QuotaState string

const (
	// QuotaKnown is a reading, or a tracked provider's "unavailable" reason.
	QuotaKnown QuotaState = "known"
	// QuotaPending is a provider whose quota has not been read yet, such as
	// before the engine's first quota refresh finishes after a start.
	QuotaPending QuotaState = "pending"
	// QuotaUntracked is a provider aviary has no quota reader for.
	QuotaUntracked QuotaState = "untracked"
)

// quotaState classifies a provider's entry in the quota readings, where a
// missing entry is one not read yet and an empty one a provider with no
// reader (clidoctor.QuotaReading).
func quotaState(quotas map[string]string, name string) QuotaState {
	quota, ok := quotas[name]
	switch {
	case !ok:
		return QuotaPending
	case strings.TrimSpace(quota) == "":
		return QuotaUntracked
	}
	return QuotaKnown
}

// statusCLIs lists each provider once: those the agent specs name, in spec
// order, then any other provider with a quota reading, by name.
func statusCLIs(specs []string, quotas map[string]string) []StatusCLI {
	clis := []StatusCLI{}
	index := map[string]int{}
	add := func(name string) int {
		if i, ok := index[name]; ok {
			return i
		}
		index[name] = len(clis)
		clis = append(clis, StatusCLI{Name: name, Models: []string{}, Quota: quotas[name], QuotaState: quotaState(quotas, name)})
		return len(clis) - 1
	}
	for _, value := range specs {
		spec, err := parseAgentSpec(value)
		if err != nil {
			spec = agentSpec{Name: value}
		}
		name, model := spec.Name, spec.Model
		if name == "" {
			continue
		}
		i := add(name)
		if model != "" && !slices.Contains(clis[i].Models, model) {
			clis[i].Models = append(clis[i].Models, model)
		}
	}
	extra := make([]string, 0, len(quotas))
	for name := range quotas {
		if _, ok := index[name]; !ok && name != "" {
			extra = append(extra, name)
		}
	}
	slices.Sort(extra)
	for _, name := range extra {
		add(name)
	}
	return clis
}

func (m *Manager) latestQuotas() map[string]string {
	if readings := m.quotas.Load(); readings != nil {
		return *readings
	}
	return nil
}

// Snapshot receives the engine's published state.
func (m *Manager) Snapshot(snapshot core.Snapshot) {
	m.snapshot.Store(&snapshot)
	m.reports.observe(snapshot)
	m.jobs.observe(snapshot)
	m.sweepJobsInBackground()
	m.mu.Lock()
	owners := m.owners
	m.mu.Unlock()
	var events []ProjectEvent
	for _, target := range m.projectStates.changed(snapshot) {
		events = append(events, ProjectEvent{Type: ProjectUpdated, Target: target, Agent: owners[target]})
	}
	m.emit(events)
}

// SetReportDelivery sets how projects that opted in to reports send them
// through an agent's channels.
func (m *Manager) SetReportDelivery(deliver ReportDelivery) {
	m.reports.setDelivery(deliver)
}

// SetRateLimitObserver sets what learns when the GitHub REST rate limit runs
// out and when it resets (issue #1693). Notifications use it.
func (m *Manager) SetRateLimitObserver(observe func(core.GitHubRateLimit)) {
	m.rateLimitObserver.Store(&observe)
}

// SetJobObserver sets what learns every job whose status moves to a new
// reportable event: failed, waiting or paused, or complete. Notifications
// use it.
func (m *Manager) SetJobObserver(observe JobObserver) {
	m.reports.setObserver(observe)
}

// logComponent is the slog component Code Loop logs under, which is how
// project_status picks its lines out of core's log ring.
const logComponent = "projects"

// LogSource pages core's log ring: the lines component logged after offset,
// oldest first, and the offset to ask from next time. An offset of zero or
// less asks for the latest limit lines; a limit of zero or less asks for every
// line.
type LogSource func(component string, offset, limit int) ([]string, int)

// SetLogSource sets where project_status reads Code Loop log lines from.
// Without one it reports none.
func (m *Manager) SetLogSource(source LogSource) {
	m.logSource.Store(&source)
}

// Log receives one engine log line.
func (m *Manager) Log(line string) {
	slog.Info(line, "component", logComponent)
}

func (m *Manager) logf(format string, args ...any) {
	m.Log(fmt.Sprintf(format, args...))
}

// logsSince returns the Code Loop log lines after offset, and the offset to ask
// from next time.
func (m *Manager) logsSince(offset, limit int) ([]string, int) {
	source := m.logSource.Load()
	if source == nil {
		return nil, offset
	}
	return (*source)(logComponent, offset, limit)
}

// engine returns the running engine, or nil.
func (m *Manager) engine() *Engine {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running == nil {
		return nil
	}
	return m.running.engine
}

// logWriter turns written output into log lines.
type logWriter struct {
	logf func(string, ...any)
}

func (w logWriter) Write(p []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			w.logf("%s", line)
		}
	}
	return len(p), nil
}

// projectModelKind maps a board job kind to the saved project model kind
// it runs on: config.ProjectJobKindMerge for merge jobs,
// config.ProjectJobKindDiscuss for discuss and Discussion jobs, and "" for
// every other job, which runs on the project's job models.
func projectModelKind(kind string) string {
	switch kind {
	case core.JobKindMerge:
		return config.ProjectJobKindMerge
	case core.JobKindDiscuss, core.JobKindDiscussion:
		return config.ProjectJobKindDiscuss
	}
	return ""
}
