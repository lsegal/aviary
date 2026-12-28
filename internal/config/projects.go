package config

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lsegal/aviary/internal/clidefs"
)

// ProjectsConfig is the top-level projects: section in aviary.yaml: the one
// set of Code Loop settings, shared by every project of every agent. Every
// field is optional and holds only a value that differs from its default, so
// a watch started with defaults writes nothing here. The projects themselves
// are listed under the agents that own them; see AgentProjectsConfig.
type ProjectsConfig struct {
	// Concurrency is how many jobs run at once across every project. 0 means
	// DefaultProjectsConcurrency.
	Concurrency int `yaml:"concurrency,omitempty" json:"concurrency,omitempty"`
	// Interval is the time between GitHub polls, as a Go duration. Unset
	// means DefaultProjectsBrowserInterval for browser delivery and
	// DefaultProjectsInterval otherwise.
	Interval string `yaml:"interval,omitempty" json:"interval,omitempty"`
	// Delivery is how GitHub changes arrive: "browser" (the default) reads
	// the rendered pages in Aviary's browser, signed in as the user; "poll"
	// polls through gh; "webhook" takes webhook deliveries.
	Delivery string `yaml:"delivery,omitempty" json:"delivery,omitempty"`
	// BrowserVision turns on browser delivery's capped screenshot fallback
	// for pages it can no longer read.
	BrowserVision bool `yaml:"browser_vision,omitempty" json:"browser_vision,omitempty"`
	// BrowserVisible shows the browser browser delivery reads with, for
	// debugging. It needs a display.
	BrowserVisible bool `yaml:"browser_visible,omitempty" json:"browser_visible,omitempty"`
	// ReadyState is the board status that marks an item ready. Empty
	// auto-detects Todo or Ready.
	ReadyState string `yaml:"ready_state,omitempty" json:"ready_state,omitempty"`
	// Filter is the issue search filter, one entry per term group. Empty
	// means DefaultProjectsFilter.
	Filter []string `yaml:"filter,omitempty" json:"filter,omitempty"`
	// AllIssues drops the issue filter.
	AllIssues bool `yaml:"all_issues,omitempty" json:"all_issues,omitempty"`
	// AllowedCommenters are the GitHub logins whose comments steer jobs.
	// Empty means the authenticated gh user.
	AllowedCommenters []string `yaml:"allowed_commenters,omitempty" json:"allowed_commenters,omitempty"`
	// Mode is the default mode of every project without its own: "watch"
	// (the default) or "manual". See ProjectConfig.Mode.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// ApprovalMode is the Code Loop surface's approval-mode override for the
	// CLI runs it launches. Empty follows approval.mode.
	ApprovalMode clidefs.ApprovalMode `yaml:"approval_mode,omitempty" json:"approval_mode,omitempty"`
	// Yolo is the full approval mode, honoured when ApprovalMode is unset.
	Yolo bool `yaml:"yolo,omitempty" json:"yolo,omitempty"`
	// NoMerge asks gh-fix to leave finished pull requests for a human.
	NoMerge bool `yaml:"no_merge,omitempty" json:"no_merge,omitempty"`
	// NoChangelog asks gh-fix to skip changelog entries.
	NoChangelog bool `yaml:"no_changelog,omitempty" json:"no_changelog,omitempty"`
	// Model and Fallbacks override the owning agent's model and fallbacks
	// for every project's jobs: CLI provider models such as claude/opus,
	// tried in order. Empty Model keeps the agent's.
	// Model may list several interchangeable primaries, which new jobs are
	// balanced across by ModelBalance (issue #2718); Fallbacks are tried
	// only once every primary is out of quota.
	Model        ModelList `yaml:"model,omitempty" json:"model,omitempty"`
	ModelBalance string    `yaml:"model_balance,omitempty" json:"model_balance,omitempty"`
	Fallbacks    []string  `yaml:"fallbacks,omitempty" json:"fallbacks,omitempty"`
	// QuotaLowWater is the percent of quota left below which new jobs start
	// on the next model with quota rather than one about to run out. Zero,
	// the default, moves new work only once a provider has 0% left.
	QuotaLowWater int `yaml:"quota_low_water,omitempty" json:"quota_low_water,omitempty"`
	// UnblockInterval is how often the stuck-job watchdog runs, as a Go
	// duration; "0" turns it off.
	UnblockInterval string `yaml:"unblock_interval,omitempty" json:"unblock_interval,omitempty"`
	// UnblockAgent and UnblockModel pick the watchdog's agent call. Empty
	// means the coding agent.
	UnblockAgent string    `yaml:"unblock_agent,omitempty" json:"unblock_agent,omitempty"`
	UnblockModel ModelList `yaml:"unblock_model,omitempty" json:"unblock_model,omitempty"`
	// ChatModel and ChatFallbacks pick the model of the built-in Code Loop
	// agent behind the board's prompt chat. Empty uses models.defaults, as
	// for any Aviary agent.
	ChatModel     ModelList `yaml:"chat_model,omitempty" json:"chat_model,omitempty"`
	ChatFallbacks []string  `yaml:"chat_fallbacks,omitempty" json:"chat_fallbacks,omitempty"`
	// TempDirs are where job clones go, tried in order. Empty means the
	// system temp directory.
	TempDirs []string `yaml:"temp_dirs,omitempty" json:"temp_dirs,omitempty"`
	// Webhook configures webhook delivery.
	Webhook *ProjectsWebhookConfig `yaml:"webhook,omitempty" json:"webhook,omitempty"`
	// FinishedTTL is how long Code Loop keeps done and failed jobs before
	// removing them from its job store and board, as a duration such as
	// "336h", "14d" or "2w"; "0" keeps them until they are cleared. Unset
	// means DefaultProjectsFinishedTTL. See ProjectConfig.FinishedTTL.
	FinishedTTL string `yaml:"finished_ttl,omitempty" json:"finished_ttl,omitempty"`
}

// AgentProjectsConfig is an agent's projects: list in aviary.yaml: the
// projects the agent owns, which are repositories, project boards and
// Discussions boards. Their settings are the shared top-level projects:
// section.
type AgentProjectsConfig []ProjectConfig

// ProjectConfig is one watched project. The agent whose projects: list
// holds it owns it: that agent's model and fallbacks, in order, are the
// provider and model defaults of the project's jobs, a job running on the
// first one whose quota is not used up.
type ProjectConfig struct {
	// Target is owner/repo, a repository URL, a project board, or a
	// Discussions board.
	Target string `yaml:"target" json:"target"`
	// Filter overrides the shared issue search filter for this project only,
	// one entry per term group. Empty uses the shared filter.
	Filter []string `yaml:"filter,omitempty" json:"filter,omitempty"`
	// Mode overrides the shared mode for this project only: "watch"
	// discovers issues matching the filter; "manual" never discovers or
	// claims issues, so only queued jobs, scheduled project tasks and agent
	// tools start work. Empty uses the shared mode.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// FinishedTTL overrides the shared finished_ttl for this project only.
	// Empty uses the shared value.
	FinishedTTL string `yaml:"finished_ttl,omitempty" json:"finished_ttl,omitempty"`
	// Concurrency is the most jobs of this project that run at once, under
	// the shared projects.concurrency, which stays the ceiling across every
	// project: a value above it acts as it. Fix, merge, discuss and
	// scheduled-task runs all count toward it. Unset uses the shared limit
	// alone; zero and negative values are invalid.
	Concurrency *int `yaml:"concurrency,omitempty" json:"concurrency,omitempty"`
	// Reserve is how many of the shared projects.concurrency slots are kept
	// for this project alone (issue #2698): other projects never take them,
	// so the project starts work as soon as it has some, even while busier
	// projects fill every other slot. It is at most Concurrency when that is
	// set, and every project's Reserve together is at most the shared
	// limit. Unset reserves nothing; zero and negative values are invalid.
	Reserve *int `yaml:"reserve,omitempty" json:"reserve,omitempty"`
	// Model and Fallbacks override the job models for this project only:
	// CLI provider models such as claude/opus, tried in order. They take
	// precedence over the shared projects.model and the owning agent's
	// model. Empty Model inherits them.
	// Each model setting may list several interchangeable primaries, which
	// new jobs are balanced across by ModelBalance (issue #2718).
	Model        ModelList `yaml:"model,omitempty" json:"model,omitempty"`
	ModelBalance string    `yaml:"model_balance,omitempty" json:"model_balance,omitempty"`
	Fallbacks    []string  `yaml:"fallbacks,omitempty" json:"fallbacks,omitempty"`
	// MergeModel and MergeFallbacks override Model and Fallbacks for this
	// project's merge (gh-safe-merge) jobs only, and DiscussModel and
	// DiscussFallbacks for its discuss (gh-discuss) jobs only. An empty
	// model inherits the project's job models.
	MergeModel       ModelList `yaml:"merge_model,omitempty" json:"merge_model,omitempty"`
	MergeFallbacks   []string  `yaml:"merge_fallbacks,omitempty" json:"merge_fallbacks,omitempty"`
	DiscussModel     ModelList `yaml:"discuss_model,omitempty" json:"discuss_model,omitempty"`
	DiscussFallbacks []string  `yaml:"discuss_fallbacks,omitempty" json:"discuss_fallbacks,omitempty"`
	// UnblockModel is the CLI provider model, such as claude/opus, of the
	// stuck-job watchdog's call for this project's jobs. Empty inherits the
	// shared projects.unblock_agent and projects.unblock_model.
	UnblockModel ModelList `yaml:"unblock_model,omitempty" json:"unblock_model,omitempty"`
	// Reports sends this project's job lifecycle events through an Aviary
	// agent's channels. Unset means no reports.
	Reports *ProjectReportsConfig `yaml:"reports,omitempty" json:"reports,omitempty"`
}

// ProjectReportsConfig is a project's opt-in to job reports.
type ProjectReportsConfig struct {
	// Agent is the Aviary agent whose channels deliver the reports.
	Agent string `yaml:"agent" json:"agent"`
	// Targets are where reports go, in the same form as a scheduled task's
	// target: "channel:<channel name>" or "session:<name>".
	Targets []string `yaml:"targets" json:"targets"`
	// Events limits reports to these job events. Empty means every event in
	// ProjectReportEvents.
	Events []string `yaml:"events,omitempty" json:"events,omitempty"`
}

// Project report events.
const (
	ProjectReportMerged  = "merged"
	ProjectReportFailed  = "failed"
	ProjectReportWaiting = "waiting"
)

// ProjectReportEvents are the job events a project can report.
var ProjectReportEvents = []string{ProjectReportMerged, ProjectReportFailed, ProjectReportWaiting}

// Enabled reports whether reports are on: an agent and at least one target
// are set.
func (r *ProjectReportsConfig) Enabled() bool {
	if r == nil || strings.TrimSpace(r.Agent) == "" {
		return false
	}
	for _, target := range r.Targets {
		if strings.TrimSpace(target) != "" {
			return true
		}
	}
	return false
}

// Reports reports whether event is reported.
func (r *ProjectReportsConfig) Reports(event string) bool {
	if !r.Enabled() {
		return false
	}
	if len(r.Events) == 0 {
		return true
	}
	for _, e := range r.Events {
		if strings.EqualFold(strings.TrimSpace(e), event) {
			return true
		}
	}
	return false
}

// ValidateProjectReports checks report settings against this config: the
// agent must exist, at least one target is needed, and every event must be
// one of ProjectReportEvents. Nil settings, meaning no reports, are valid.
func (c *Config) ValidateProjectReports(r *ProjectReportsConfig) error {
	if r == nil {
		return nil
	}
	agent := strings.TrimSpace(r.Agent)
	if agent == "" {
		return fmt.Errorf("reports need an agent")
	}
	if !slices.ContainsFunc(c.Agents, func(a AgentConfig) bool { return a.Name == agent }) {
		return fmt.Errorf("reports agent %q is not configured", agent)
	}
	if !r.Enabled() {
		return fmt.Errorf("reports need at least one target")
	}
	owner := c.Agents[slices.IndexFunc(c.Agents, func(a AgentConfig) bool { return a.Name == agent })]
	for _, target := range r.Targets {
		if strings.TrimSpace(target) == "" {
			continue
		}
		if parsed, err := ParseTaskTarget(target); err != nil || (parsed.Kind != TargetSession && parsed.Kind != TargetChannel) {
			return fmt.Errorf("invalid report target %q; use channel:<channel name> or session:<name>", target)
		}
		if name, ok := ChannelTargetName(target); ok && owner.ChannelByName(name) < 0 {
			return fmt.Errorf("agent %q has no channel named %q", agent, name)
		}
	}
	for _, event := range r.Events {
		if !slices.Contains(ProjectReportEvents, strings.ToLower(strings.TrimSpace(event))) {
			return fmt.Errorf("unknown report event %q; use one of %s", event, strings.Join(ProjectReportEvents, ", "))
		}
	}
	return nil
}

// ProjectsWebhookConfig configures the webhook listener and its tunnel.
type ProjectsWebhookConfig struct {
	Listen      string `yaml:"listen,omitempty"       json:"listen,omitempty"`
	Path        string `yaml:"path,omitempty"         json:"path,omitempty"`
	Secret      string `yaml:"secret,omitempty"       json:"secret,omitempty"`
	NgrokBinary string `yaml:"ngrok_binary,omitempty" json:"ngrok_binary,omitempty"`
}

// Code Loop defaults, applied by the consuming code so they never reach the
// YAML file.
const (
	DefaultProjectsConcurrency = 3
	DefaultProjectsInterval    = 30 * time.Second
	// DefaultProjectsBrowserInterval is browser delivery's poll interval.
	DefaultProjectsBrowserInterval = 20 * time.Second
	DefaultProjectsDelivery        = "browser"
	DefaultProjectsFilter          = "assignee:@me"
	DefaultProjectsWebhookPath     = "/webhook"
	// DefaultProjectsFinishedTTL is how long done and failed jobs are kept.
	DefaultProjectsFinishedTTL = 14 * 24 * time.Hour
)

// ParseFinishedTTL parses a finished_ttl value: a Go duration, or a whole
// number of days ("14d") or weeks ("2w"). Zero keeps finished jobs until
// they are cleared; a negative value is an error.
func ParseFinishedTTL(value string) (time.Duration, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	units := map[string]time.Duration{"d": 24 * time.Hour, "w": 7 * 24 * time.Hour}
	var ttl time.Duration
	var err error
	if n := len(value); n > 1 && units[value[n-1:]] > 0 {
		unit := units[value[n-1:]]
		var count int64
		count, err = strconv.ParseInt(value[:n-1], 10, 64)
		// A count too large for a Duration would wrap around, to a short
		// or negative TTL, or a large negative one to a positive TTL, so
		// check the count before multiplying. ParseInt clamps an out-of-range
		// count to the int64 limits, so these checks cover it too.
		if count > int64(math.MaxInt64/unit) {
			return 0, fmt.Errorf("finished_ttl %s is too long; use 0 to keep finished jobs until cleared", value)
		}
		if count < 0 {
			return 0, fmt.Errorf("invalid finished_ttl %q; it cannot be negative", value)
		}
		ttl = time.Duration(count) * unit
	} else {
		ttl, err = time.ParseDuration(value)
	}
	if err != nil {
		return 0, fmt.Errorf("invalid finished_ttl %q; use a duration such as 336h, 14d or 2w", value)
	}
	if ttl < 0 {
		return 0, fmt.Errorf("invalid finished_ttl %q; it cannot be negative", value)
	}
	return ttl, nil
}

// ProjectFinishedTTLInherit clears a project's finished_ttl override, so the
// project follows the shared value.
const ProjectFinishedTTLInherit = "inherit"

// NormalizeFinishedTTLOverride checks a project's finished_ttl override,
// returning it trimmed, or empty for no override when it is empty or
// ProjectFinishedTTLInherit.
func NormalizeFinishedTTLOverride(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, ProjectFinishedTTLInherit) {
		return "", nil
	}
	if _, err := ParseFinishedTTL(value); err != nil {
		return "", err
	}
	return value, nil
}

// EffectiveFinishedTTL returns the shared finished_ttl, or
// DefaultProjectsFinishedTTL when it is unset or invalid.
func (p ProjectsConfig) EffectiveFinishedTTL() time.Duration {
	if strings.TrimSpace(p.FinishedTTL) != "" {
		if ttl, err := ParseFinishedTTL(p.FinishedTTL); err == nil {
			return ttl
		}
	}
	return DefaultProjectsFinishedTTL
}

// FinishedTTLFor returns the finished_ttl a project with override uses and
// where it comes from: ProjectModeSourceProject for the override, else
// ProjectModeSourceGlobal for the shared value.
func (p ProjectsConfig) FinishedTTLFor(override string) (time.Duration, string) {
	if override, err := NormalizeFinishedTTLOverride(override); err == nil && override != "" {
		if ttl, err := ParseFinishedTTL(override); err == nil {
			return ttl, ProjectModeSourceProject
		}
	}
	return p.EffectiveFinishedTTL(), ProjectModeSourceGlobal
}

// FinishedTTLs maps every project with its own finished_ttl override to it.
func (p AgentProjectsConfig) FinishedTTLs() map[string]string {
	ttls := map[string]string{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		ttl, err := NormalizeFinishedTTLOverride(project.FinishedTTL)
		if target == "" || err != nil || ttl == "" {
			continue
		}
		if _, ok := ttls[target]; !ok {
			ttls[target] = ttl
		}
	}
	return ttls
}

// ValidateProjectConcurrency checks a project's own concurrency: unset, or
// a whole number of at least 1.
func ValidateProjectConcurrency(limit *int) error {
	if limit != nil && *limit < 1 {
		return fmt.Errorf("concurrency must be at least 1, got %d; leave it out to use the shared projects.concurrency", *limit)
	}
	return nil
}

// Concurrencies maps every project with a valid concurrency of its own to
// it.
func (p AgentProjectsConfig) Concurrencies() map[string]int {
	limits := map[string]int{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		if target == "" || project.Concurrency == nil || ValidateProjectConcurrency(project.Concurrency) != nil {
			continue
		}
		if _, ok := limits[target]; !ok {
			limits[target] = *project.Concurrency
		}
	}
	return limits
}

// ValidateProjectReserve checks a project's reserved slots: unset, or a
// whole number of at least 1 and at most the project's own concurrency when
// it has one.
func ValidateProjectReserve(reserve, concurrency *int) error {
	if reserve == nil {
		return nil
	}
	if *reserve < 1 {
		return fmt.Errorf("reserve must be at least 1, got %d; leave it out to reserve no slots", *reserve)
	}
	if concurrency != nil && *concurrency >= 1 && *reserve > *concurrency {
		return fmt.Errorf("reserve %d is above the project's own concurrency %d; a project cannot hold more slots than it may run", *reserve, *concurrency)
	}
	return nil
}

// Reserves maps every project with valid reserved slots to how many.
func (p AgentProjectsConfig) Reserves() map[string]int {
	reserves := map[string]int{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		if target == "" || project.Reserve == nil || ValidateProjectReserve(project.Reserve, project.Concurrency) != nil {
			continue
		}
		if _, ok := reserves[target]; !ok {
			reserves[target] = *project.Reserve
		}
	}
	return reserves
}

// ValidateReservedTotal checks that the projects' reserved slots together
// fit under the shared limit, so every reservation can be held at once.
func ValidateReservedTotal(reserves map[string]int, global int) error {
	total := 0
	for _, reserve := range reserves {
		total += reserve
	}
	if total > global {
		return fmt.Errorf("projects reserve %d slots in total, above the shared projects.concurrency of %d; lower a project's reserve or raise projects.concurrency", total, global)
	}
	return nil
}

// ReservedTotalError is ValidateReservedTotal for every agent's projects in
// cfg against its shared projects.concurrency.
func (c *Config) ReservedTotalError() error {
	reserves := map[string]int{}
	for _, agent := range c.Agents {
		for target, reserve := range agent.Projects.Reserves() {
			if _, ok := reserves[target]; !ok {
				reserves[target] = reserve
			}
		}
	}
	return ValidateReservedTotal(reserves, c.Projects.EffectiveConcurrency())
}

// EffectiveConcurrency returns the job limit.
func (p ProjectsConfig) EffectiveConcurrency() int {
	if p.Concurrency > 0 {
		return p.Concurrency
	}
	return DefaultProjectsConcurrency
}

// EffectiveInterval returns the poll interval.
func (p ProjectsConfig) EffectiveInterval() time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(p.Interval)); err == nil && d > 0 {
		return d
	}
	if p.EffectiveDelivery() == "browser" {
		return DefaultProjectsBrowserInterval
	}
	return DefaultProjectsInterval
}

// EffectiveDelivery returns "browser", "poll" or "webhook".
func (p ProjectsConfig) EffectiveDelivery() string {
	switch mode := strings.ToLower(strings.TrimSpace(p.Delivery)); mode {
	case "poll", "webhook":
		return mode
	}
	return DefaultProjectsDelivery
}

// EffectiveFilter returns the issue search filter.
func (p ProjectsConfig) EffectiveFilter() string {
	if filter := strings.TrimSpace(strings.Join(p.Filter, " ")); filter != "" {
		return filter
	}
	return DefaultProjectsFilter
}

// FilterFor returns the issue search filter a project with override uses:
// the override, else the shared filter, else DefaultProjectsFilter.
func (p ProjectsConfig) FilterFor(override []string) string {
	if filter := JoinFilter(override); filter != "" {
		return filter
	}
	return p.EffectiveFilter()
}

// JoinFilter joins a filter's term groups into one search, empty when it
// has no terms.
func JoinFilter(filter []string) string {
	return strings.Join(strings.Fields(strings.Join(filter, " ")), " ")
}

// Project modes.
const (
	ProjectModeWatch  = "watch"
	ProjectModeManual = "manual"
	// ProjectModeInherit clears a project's mode override, so the project
	// follows the shared mode.
	ProjectModeInherit = "inherit"
)

// Where a project's effective mode comes from.
const (
	ProjectModeSourceProject = "project"
	ProjectModeSourceGlobal  = "global"
)

// NormalizeProjectMode returns mode as ProjectModeWatch or ProjectModeManual,
// empty meaning watch, or an error naming the modes for anything else.
func NormalizeProjectMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ProjectModeWatch:
		return ProjectModeWatch, nil
	case ProjectModeManual:
		return ProjectModeManual, nil
	}
	return "", fmt.Errorf("unknown project mode %q; use %s or %s", mode, ProjectModeWatch, ProjectModeManual)
}

// NormalizeProjectModeOverride returns a project's mode override as
// ProjectModeWatch or ProjectModeManual, or empty for no override when mode
// is empty or ProjectModeInherit.
func NormalizeProjectModeOverride(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ProjectModeInherit:
		return "", nil
	case ProjectModeWatch:
		return ProjectModeWatch, nil
	case ProjectModeManual:
		return ProjectModeManual, nil
	}
	return "", fmt.Errorf("unknown project mode %q; use %s, %s or %s", mode, ProjectModeWatch, ProjectModeManual, ProjectModeInherit)
}

// EffectiveMode returns the shared mode, ProjectModeWatch or
// ProjectModeManual.
func (p ProjectsConfig) EffectiveMode() string {
	if mode, err := NormalizeProjectMode(p.Mode); err == nil {
		return mode
	}
	return ProjectModeWatch
}

// ModeFor returns the mode a project with override uses and where it comes
// from: the override, else the shared mode.
func (p ProjectsConfig) ModeFor(override string) (mode, source string) {
	if mode, err := NormalizeProjectModeOverride(override); err == nil && mode != "" {
		return mode, ProjectModeSourceProject
	}
	return p.EffectiveMode(), ProjectModeSourceGlobal
}

// Modes maps every project with its own mode override to that override.
func (p AgentProjectsConfig) Modes() map[string]string {
	modes := map[string]string{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		mode, err := NormalizeProjectModeOverride(project.Mode)
		if target == "" || err != nil || mode == "" {
			continue
		}
		if _, ok := modes[target]; !ok {
			modes[target] = mode
		}
	}
	return modes
}

// Filters maps every project with its own filter override to that override,
// joined into one search.
func (p AgentProjectsConfig) Filters() map[string]string {
	filters := map[string]string{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		if filter := JoinFilter(project.Filter); target != "" && filter != "" {
			if _, ok := filters[target]; !ok {
				filters[target] = filter
			}
		}
	}
	return filters
}

// Models maps every project with its own model override to its primaries,
// balance and fallbacks, as written.
func (p AgentProjectsConfig) Models() map[string]ModelChoice {
	models := map[string]ModelChoice{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		if target == "" || project.Model.Empty() {
			continue
		}
		if _, ok := models[target]; !ok {
			models[target] = NewModelChoice(project.Model, project.ModelBalance, project.Fallbacks)
		}
	}
	return models
}

// Job kinds a saved project can give models of their own, as
// ProjectConfig.KindModels and AgentProjectsConfig.KindModels take them.
const (
	ProjectJobKindMerge   = "merge"
	ProjectJobKindDiscuss = "discuss"
)

// ProjectJobKinds lists the job kinds with per-kind model overrides.
var ProjectJobKinds = []string{ProjectJobKindMerge, ProjectJobKindDiscuss}

// KindModels returns the project's own primaries, balance and fallbacks for
// jobs of kind, as written, or an empty choice when that kind's model is
// empty, so its jobs inherit the project's job models.
func (p ProjectConfig) KindModels(kind string) ModelChoice {
	var model ModelList
	var fallbacks []string
	switch kind {
	case ProjectJobKindMerge:
		model, fallbacks = p.MergeModel, p.MergeFallbacks
	case ProjectJobKindDiscuss:
		model, fallbacks = p.DiscussModel, p.DiscussFallbacks
	}
	if model.Empty() {
		return ModelChoice{}
	}
	return NewModelChoice(model, p.ModelBalance, fallbacks)
}

// KindModels maps every project with its own model for jobs of kind to its
// primaries, balance and fallbacks, as written.
func (p AgentProjectsConfig) KindModels(kind string) map[string]ModelChoice {
	models := map[string]ModelChoice{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		list := project.KindModels(kind)
		if target == "" || list.Empty() {
			continue
		}
		if _, ok := models[target]; !ok {
			models[target] = list
		}
	}
	return models
}

// UnblockModels maps every project with its own unblock_model to it and the
// project's balance, as written.
func (p AgentProjectsConfig) UnblockModels() map[string]ModelChoice {
	models := map[string]ModelChoice{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		if target == "" || project.UnblockModel.Empty() {
			continue
		}
		if _, ok := models[target]; !ok {
			models[target] = NewModelChoice(project.UnblockModel, project.ModelBalance, nil)
		}
	}
	return models
}

// Targets returns every watched target, in order, without duplicates.
func (p AgentProjectsConfig) Targets() []string {
	var targets []string
	seen := map[string]bool{}
	for _, project := range p {
		target := strings.TrimSpace(project.Target)
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		targets = append(targets, target)
	}
	return targets
}

// IsZero reports whether the section holds nothing, so Save leaves it out.
func (p AgentProjectsConfig) IsZero() bool {
	return len(p) == 0
}

// IsZero reports whether the section holds nothing, so Save leaves it out.
func (p ProjectsConfig) IsZero() bool {
	return p.Concurrency == 0 && p.Interval == "" && p.Delivery == "" &&
		p.ReadyState == "" && len(p.Filter) == 0 && !p.AllIssues &&
		len(p.AllowedCommenters) == 0 && p.Mode == "" &&
		p.ApprovalMode == "" && !p.Yolo && !p.NoMerge && !p.NoChangelog &&
		p.Model.Empty() && p.ModelBalance == "" && len(p.Fallbacks) == 0 && p.QuotaLowWater == 0 &&
		p.UnblockInterval == "" && p.UnblockAgent == "" && p.UnblockModel.Empty() &&
		p.ChatModel.Empty() && len(p.ChatFallbacks) == 0 && len(p.TempDirs) == 0 && p.Webhook == nil
}

// Override returns p with a runtime watch's non-zero settings laid over it.
func (p ProjectsConfig) Override(overlay ProjectsConfig) ProjectsConfig {
	merged := p
	if overlay.Concurrency > 0 {
		merged.Concurrency = overlay.Concurrency
	}
	if overlay.Interval != "" {
		merged.Interval = overlay.Interval
	}
	if overlay.Delivery != "" {
		merged.Delivery = overlay.Delivery
	}
	if overlay.ReadyState != "" {
		merged.ReadyState = overlay.ReadyState
	}
	if len(overlay.Filter) > 0 {
		merged.Filter = overlay.Filter
	}
	merged.AllIssues = merged.AllIssues || overlay.AllIssues
	if len(overlay.AllowedCommenters) > 0 {
		merged.AllowedCommenters = overlay.AllowedCommenters
	}
	if overlay.Mode != "" {
		merged.Mode = overlay.Mode
	}
	if overlay.FinishedTTL != "" {
		merged.FinishedTTL = overlay.FinishedTTL
	}
	if overlay.ApprovalMode != "" {
		merged.ApprovalMode = overlay.ApprovalMode
	}
	merged.Yolo = merged.Yolo || overlay.Yolo
	merged.BrowserVision = merged.BrowserVision || overlay.BrowserVision
	merged.BrowserVisible = merged.BrowserVisible || overlay.BrowserVisible
	merged.NoMerge = merged.NoMerge || overlay.NoMerge
	merged.NoChangelog = merged.NoChangelog || overlay.NoChangelog
	if !overlay.Model.Empty() {
		merged.Model = overlay.Model
	}
	if overlay.ModelBalance != "" {
		merged.ModelBalance = overlay.ModelBalance
	}
	if len(overlay.Fallbacks) > 0 {
		merged.Fallbacks = overlay.Fallbacks
	}
	if overlay.QuotaLowWater > 0 {
		merged.QuotaLowWater = overlay.QuotaLowWater
	}
	if overlay.UnblockInterval != "" {
		merged.UnblockInterval = overlay.UnblockInterval
	}
	if overlay.UnblockAgent != "" {
		merged.UnblockAgent = overlay.UnblockAgent
	}
	if !overlay.UnblockModel.Empty() {
		merged.UnblockModel = overlay.UnblockModel
	}
	if !overlay.ChatModel.Empty() {
		merged.ChatModel = overlay.ChatModel
	}
	if len(overlay.ChatFallbacks) > 0 {
		merged.ChatFallbacks = overlay.ChatFallbacks
	}
	if len(overlay.TempDirs) > 0 {
		merged.TempDirs = overlay.TempDirs
	}
	if overlay.Webhook != nil {
		merged.Webhook = overlay.Webhook
	}
	return merged
}

// ProjectList returns every agent's projects, in agent order.
func (c *Config) ProjectList() []ProjectConfig {
	var list []ProjectConfig
	for _, agent := range c.Agents {
		list = append(list, agent.Projects...)
	}
	return list
}

// ProjectOwners maps every watched target to the name of the agent that owns
// it. A target listed under several agents belongs to the first.
func (c *Config) ProjectOwners() map[string]string {
	owners := map[string]string{}
	for _, agent := range c.Agents {
		for _, target := range agent.Projects.Targets() {
			if _, ok := owners[target]; !ok {
				owners[target] = agent.Name
			}
		}
	}
	return owners
}

// ProjectOwner returns the name of the agent that owns target, or "" when no
// agent does.
func (c *Config) ProjectOwner(target string) string {
	return c.ProjectOwners()[strings.TrimSpace(target)]
}
