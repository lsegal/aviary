package config

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/llm"
	projectscore "github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/schedule"
)

// IssueLevel indicates the severity of a validation finding.
type IssueLevel string

// IssueLevel values.
const (
	LevelError   IssueLevel = "ERROR"
	LevelWarning IssueLevel = "WARN"
)

// Issue is a single config validation finding.
type Issue struct {
	Level   IssueLevel
	Field   string
	Message string
}

// Validate checks cfg for errors and warnings and returns all findings.
// authGet, if non-nil, is called to look up credentials from the auth store
// (key is the part after "auth:", e.g. "anthropic:default" or "slack_bot_token").
func Validate(cfg *Config, authGet func(key string) (string, error)) []Issue {
	return ValidateWith(cfg, authGet, ValidateOptions{})
}

// ValidateOptions adjusts which checks ValidateWith runs.
type ValidateOptions struct {
	// SkipModelCredentials leaves out the check that each model's provider
	// credential is in the auth store, for callers such as the doctor that
	// verify model credentials on their own and must not report the same
	// missing credential twice.
	SkipModelCredentials bool
}

// ValidateWith is Validate with opts applied.
func ValidateWith(cfg *Config, authGet func(key string) (string, error), opts ValidateOptions) []Issue {
	v := &validator{
		authGet:              authGet,
		checkedAuth:          map[string]bool{},
		models:               cfg.Models,
		skipModelCredentials: opts.SkipModelCredentials,
	}
	v.issues = append(v.issues, cfg.unknownFields...)
	v.checkServer(cfg.Server)
	v.checkAgents(cfg.Agents, cfg.Models)
	v.checkModels(cfg.Models)
	v.checkBrowser(cfg.Browser)
	v.checkScheduler(cfg.Scheduler)
	v.checkTranscription(cfg.Transcription)
	v.checkChat(cfg.Chat)
	v.checkProjects(cfg.Agents)
	if err := cfg.ReservedTotalError(); err != nil {
		v.errorf("agents[].projects[].reserve", "%v", err)
	}
	v.checkProjectModels(cfg.Projects)
	v.checkApproval(cfg.Approval, cfg.Projects.ApprovalMode)
	return v.issues
}

type validator struct {
	issues      []Issue
	authGet     func(string) (string, error)
	checkedAuth map[string]bool // tracks auth keys already reported to avoid duplicate errors
	models      ModelsConfig
	// skipModelCredentials leaves model provider credentials unchecked.
	skipModelCredentials bool
}

func (v *validator) errorf(field, format string, args ...any) {
	v.issues = append(v.issues, Issue{LevelError, field, fmt.Sprintf(format, args...)})
}

func (v *validator) warnf(field, format string, args ...any) {
	v.issues = append(v.issues, Issue{LevelWarning, field, fmt.Sprintf(format, args...)})
}

// checkApproval validates the approval modes.
func (v *validator) checkApproval(a ApprovalConfig, projects clidefs.ApprovalMode) {
	modes := map[string]clidefs.ApprovalMode{"approval.mode": a.Mode, "approval.chat": a.Chat, "projects.approval_mode": projects}
	for field, mode := range modes {
		if err := clidefs.ValidateApprovalMode(mode); err != nil {
			v.errorf(field, "%v", err)
		}
	}
}

// checkTranscription validates TranscriptionConfig.
func (v *validator) checkTranscription(t TranscriptionConfig) {
	if engine := strings.TrimSpace(t.Engine); engine != "" && engine != "local" {
		v.errorf("transcription.engine", "unknown engine %q; only \"local\" is supported", engine)
	}
	if lang := strings.TrimSpace(t.Language); lang != "" && lang != "auto" && !isLanguageCode(lang) {
		v.errorf("transcription.language", "language %q must be \"auto\" or an ISO 639-1 code such as \"en\"", lang)
	}
}

// checkChat validates ChatConfig: agents react with chat.ack_emoji, so it
// must be a single emoji (#2977).
func (v *validator) checkChat(c ChatConfig) {
	if e := strings.TrimSpace(c.AckEmoji); e != "" && !IsSingleEmoji(e) {
		v.errorf("chat.ack_emoji", "ack_emoji %q must be a single emoji, such as %q", e, DefaultAckEmoji)
	}
}

// IsSingleEmoji reports whether s is exactly one user-perceived character
// (grapheme cluster) that is an emoji, including ZWJ sequences, flags,
// keycaps, and skin-tone or presentation variants.
func IsSingleEmoji(s string) bool {
	if uniseg.GraphemeClusterCount(s) != 1 {
		return false
	}
	for _, r := range s {
		if isEmojiRune(r) {
			return true
		}
	}
	return false
}

// isEmojiRune reports whether r is a pictographic emoji code point, a
// regional indicator (flags), or the keycap combining mark.
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F1E6 && r <= 0x1F1FF, r == 0x20E3:
		return true
	case r == 0x203C, r == 0x2049, r == 0x3030, r == 0x303D:
		return true
	}
	return unicode.Is(unicode.So, r)
}

func isLanguageCode(s string) bool {
	if len(s) < 2 || len(s) > 3 {
		return false
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// checkServer validates ServerConfig.
func (v *validator) checkServer(s ServerConfig) {
	if s.Port != 0 && (s.Port < 1 || s.Port > 65535) {
		v.errorf("server.port", "port %d is out of range; must be 1–65535", s.Port)
	}

	v.issues = append(v.issues, ServerTLSIssues(s)...)
	for _, f := range []struct{ field, value string }{
		{"restart_call_grace", s.RestartCallGrace},
		{"restart_call_max_wait", s.RestartCallMaxWait},
	} {
		field, value := f.field, f.value
		if value == "" {
			continue
		}
		if d, err := time.ParseDuration(value); err != nil {
			v.errorf("server."+field, "invalid duration %q: %v", value, err)
		} else if d <= 0 {
			v.errorf("server."+field, "%s must be a positive duration", field)
		}
	}
	if s.FailedTaskTimeout != "" {
		d, err := time.ParseDuration(s.FailedTaskTimeout)
		if err != nil {
			v.errorf("server.failed_task_timeout", "invalid duration %q: %v", s.FailedTaskTimeout, err)
		} else if d <= 0 {
			v.errorf("server.failed_task_timeout", "failed_task_timeout must be a positive duration")
		}
	}
}

// checkAgents validates each AgentConfig, including channels and tasks.
func (v *validator) checkAgents(agents []AgentConfig, models ModelsConfig) {
	names := map[string]int{}

	for i, a := range agents {
		f := fmt.Sprintf("agents[%d]", i)

		if a.Name == "" {
			v.errorf(f+".name", "agent name is required")
		} else {
			if prev, seen := names[a.Name]; seen {
				v.errorf(f+".name", "duplicate agent name %q (also defined at agents[%d])", a.Name, prev)
			} else {
				names[a.Name] = i
			}
			if strings.Contains(a.Name, "/") {
				v.errorf(f+".name", "agent name %q must not contain '/' (it is used as part of the scheduler task key)", a.Name)
			}
		}

		effectiveModel := a.Model
		if effectiveModel.Empty() && models.Defaults != nil {
			effectiveModel = models.Defaults.Model
		}
		if effectiveModel.Empty() {
			v.warnf(f+".model", "no model configured; agent will not respond to prompts")
		} else {
			v.checkModelList(f+".model", effectiveModel, v.checkModel)
		}
		for j, fb := range a.Fallbacks {
			v.checkModel(fmt.Sprintf("%s.fallbacks[%d]", f, j), fb)
		}
		v.checkModelBalance(f+".model_balance", a.ModelBalance)
		if a.Permissions != nil && !IsValidPermissionsPreset(a.Permissions.Preset) {
			v.errorf(f+".permissions.preset", "invalid permissions preset %q; must be full, standard, or minimal", a.Permissions.Preset)
		}
		if a.Permissions != nil && a.Permissions.CLIBuiltinTools && EffectivePermissionsPreset(a.Permissions) != PermissionsPresetFull {
			v.errorf(f+".permissions.cli_builtin_tools", "cli_builtin_tools requires the full permissions preset")
		}
		if a.Permissions != nil && a.Permissions.Exec != nil && len(a.Permissions.Exec.AllowedCommands) == 0 {
			exec := a.Permissions.Exec
			if exec.ShellInterpolate || strings.TrimSpace(exec.Shell) != "" {
				// Shell settings without allow rules are kept so they survive
				// clearing the command list; exec simply stays unavailable.
				v.warnf(f+".permissions.exec.allowedCommands", "permissions.exec has no allowedCommands entries; exec stays unavailable until one is added")
			} else {
				v.errorf(f+".permissions.exec.allowedCommands", "permissions.exec requires at least one allowedCommands entry")
			}
		}

		for j, ch := range a.Channels {
			v.checkChannel(fmt.Sprintf("%s.channels[%d]", f, j), ch)
		}
		channelKeys := map[string]int{}
		for j, ch := range a.Channels {
			id := strings.TrimSpace(ch.ID)
			if id == "" || strings.TrimSpace(ch.Type) == "" {
				continue
			}
			// IDs differing only in case name the same session files on a
			// case-insensitive filesystem, so they collide too.
			key := strings.ToLower(ch.Type + ":" + id)
			if prev, seen := channelKeys[key]; seen {
				v.errorf(fmt.Sprintf("%s.channels[%d].id", f, j), "duplicate channel id %q for type %q within agent %q (also at channels[%d])", id, ch.Type, a.Name, prev)
			} else {
				channelKeys[key] = j
			}
		}
		channelNames := map[string]int{}
		for j, ch := range a.Channels {
			name := strings.ToLower(ch.EffectiveName())
			if name == "" {
				continue
			}
			if prev, seen := channelNames[name]; seen {
				v.errorf(fmt.Sprintf("%s.channels[%d].name", f, j), "duplicate channel name %q within agent %q (also at channels[%d])", ch.EffectiveName(), a.Name, prev)
			} else {
				channelNames[name] = j
			}
		}

		taskNames := map[string]int{}
		for j, t := range a.Tasks {
			tf := fmt.Sprintf("%s.tasks[%d]", f, j)

			if t.Name == "" {
				v.errorf(tf+".name", "task name is required")
			} else {
				if err := ValidateTaskName(t.Name); err != nil {
					v.errorf(tf+".name", "%s", err)
				}
				if prev, seen := taskNames[t.Name]; seen {
					v.errorf(tf+".name", "duplicate task name %q within agent %q (also at tasks[%d])", t.Name, a.Name, prev)
				} else {
					taskNames[t.Name] = j
				}
			}

			fields := schedule.Fields{
				Trigger: t.Trigger, Schedule: t.Schedule, StartAt: t.StartAt, RunOnce: t.RunOnce,
				Every: t.Every, At: t.At, Days: t.Days, Timezone: t.Timezone,
				Overlap: t.Overlap, Missed: t.Missed,
			}
			workflow := t.IsWorkflow()
			if workflow {
				// A workflow's trigger is a message, not a schedule.
				fields = schedule.Fields{}
				if strings.TrimSpace(t.Channel) == "" {
					v.errorf(tf+".channel", "workflows require the channel whose messages trigger them")
				} else if a.ChannelByName(t.Channel) < 0 {
					v.errorf(tf+".channel", "agent %q has no channel named %q", a.Name, t.Channel)
				}
				if t.Watch != "" || t.Schedule != "" || t.Every != "" || t.At != "" || t.Days != "" || t.StartAt != "" || t.RunOnce || t.Missed != "" {
					v.errorf(tf, "workflows are triggered by messages and cannot also have a schedule or watch")
				}
				switch strings.ToLower(strings.TrimSpace(t.Overlap)) {
				case "", schedule.OverlapQueue, schedule.OverlapSkip:
				default:
					v.errorf(tf+".overlap", "invalid overlap %q; must be %q or %q", t.Overlap, schedule.OverlapQueue, schedule.OverlapSkip)
				}
			} else if t.Channel != "" || t.Entry != "" || t.Match != "" {
				v.errorf(tf, "channel, entry and match are only supported for workflows (trigger: message)")
			}
			if !workflow && !fields.HasTrigger() && t.Watch == "" {
				v.warnf(tf, "neither a schedule trigger nor 'watch' is set; task will never be triggered")
			}

			taskType := strings.ToLower(strings.TrimSpace(t.Type))
			if taskType == "" {
				taskType = "prompt"
			}
			switch taskType {
			case "prompt", "script", "project":
			default:
				v.errorf(tf+".type", "invalid task type %q; must be \"prompt\", \"script\" or \"project\"", t.Type)
			}

			if fields.HasTrigger() {
				if t.Watch != "" {
					v.errorf(tf+".watch", "watch tasks cannot also have a schedule trigger")
				}
				if _, err := schedule.Parse(fields); err != nil {
					v.errorf(tf+".trigger", "%v (cron accepts standard 5-field cron or 6-field cron with leading seconds, e.g. \"* * * * *\")", err)
				}
			} else if !workflow && (t.RunOnce || t.StartAt != "" || t.Timezone != "" || t.Overlap != "" || t.Missed != "") {
				v.errorf(tf, "run_once, timezone, overlap and missed are only supported for scheduled tasks")
			}

			switch taskType {
			case "prompt":
				if strings.TrimSpace(t.Prompt) == "" {
					v.warnf(tf+".prompt", "prompt is empty; a blank message will be sent to the agent")
				}
			case "script":
				if strings.TrimSpace(t.Prompt) == "" {
					v.errorf(tf+".prompt", "script tasks require non-empty prompt content")
				}
			case "project":
				if strings.TrimSpace(t.Project) == "" {
					v.errorf(tf+".project", "project tasks require the watched project to run against")
				}
				if strings.TrimSpace(t.Prompt) == "" {
					v.errorf(tf+".prompt", "project tasks require non-empty prompt content")
				}
			}
			switch t.NotifyOnFinish {
			case TaskNotifyInherit, TaskNotifyAlways, TaskNotifyNever:
				if t.NotifyOnFinish != TaskNotifyInherit && taskType != "project" {
					v.errorf(tf+".notify_on_finish", "notify_on_finish only applies to project tasks")
				}
			default:
				v.errorf(tf+".notify_on_finish", "invalid notify_on_finish %q; must be empty, %q or %q", t.NotifyOnFinish, TaskNotifyAlways, TaskNotifyNever)
			}
			if taskType == "project" && workflow {
				v.errorf(tf+".type", "workflows run prompt or script content, not project tasks")
			}
			if taskType != "project" && (t.Project != "" || (!t.Model.Empty() && !workflow)) {
				v.errorf(tf, "project and model are only supported for project tasks and workflows")
			}
			if !t.PrecompilesBesidePrompt() && (t.Precompile != nil || t.Compiled != "" || t.CompiledKey != "") {
				v.errorf(tf, "precompile, compiled and compiled_key only apply to prompt and project tasks, which compile their prompt into a script; %s tasks have no prompt to compile", taskType)
			}
			if !t.Model.Empty() && workflow {
				v.checkModelList(tf+".model", t.Model, v.checkModel)
			}
			if !t.Model.Empty() && taskType == "project" {
				v.checkModelList(tf+".model", t.Model, v.checkProjectTaskModel)
			}
			v.checkModelBalance(tf+".model_balance", t.ModelBalance)

			if it := strings.TrimSpace(t.IdleTimeout); it != "" && it != "0" {
				if d, err := time.ParseDuration(it); err != nil {
					v.errorf(tf+".idle_timeout", "invalid duration %q: %v", t.IdleTimeout, err)
				} else if d < 0 {
					v.errorf(tf+".idle_timeout", "idle_timeout must not be negative")
				}
			}

			if IsReplyTarget(t.Target) {
				if !workflow {
					v.errorf(tf+".target", "only workflows can reply to the conversation that triggered them")
				}
			} else if target, err := ParseTaskTarget(t.Target); err != nil {
				v.errorf(tf+".target", "%v", err)
			} else if target.Kind == TargetChannel && a.ChannelByName(target.Channel) < 0 {
				v.errorf(tf+".target", "agent %q has no channel named %q", a.Name, target.Channel)
			} else if target.Kind == TargetCodeLoop && !HasProject(agents, target.Project) {
				v.errorf(tf+".target", "no agent has a Code Loop project %q; add it before sending output to its jobs", target.Project)
			}
		}
	}
}

// ReplyTarget is a workflow's delivery target that answers in the
// conversation whose message triggered the run.
const ReplyTarget = "reply"

// IsReplyTarget reports whether target is ReplyTarget.
func IsReplyTarget(target string) bool {
	return strings.EqualFold(strings.TrimSpace(target), ReplyTarget)
}

// checkModel validates a "<provider>/<name>" model string and checks for required credentials.
func (v *validator) checkModel(field, model string) {
	parts := strings.SplitN(model, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		v.errorf(field, "invalid model %q: expected format <provider>/<model-name> (e.g. \"anthropic/claude-sonnet-5-5\")", model)
		return
	}

	provider := parts[0]

	switch provider {
	case "anthropic":
		v.checkAuthCredentialEither(field, "anthropic:oauth", "anthropic:default",
			"run 'aviary auth set anthropic:default <your-api-key>' or 'aviary auth login anthropic'")
	case "openai":
		v.checkAuthCredential(field, "openai:default",
			"run 'aviary auth set openai:default <your-api-key>'")
	case "openai-codex":
		v.checkAuthCredential(field, "openai:oauth", "run 'aviary auth login openai'")
	case "google":
		v.checkAuthCredential(field, "gemini:default",
			"run 'aviary auth set gemini:default <your-api-key>'")
	case "google-gemini", "gemini-code-assist":
		v.checkAuthCredential(field, "gemini:oauth",
			"run 'aviary auth login gemini'")
	case "github-copilot":
		v.checkAuthCredentialEither(field, "github-copilot:oauth", "github-copilot:default",
			"run 'aviary auth login github-copilot' or set GH_TOKEN/GITHUB_TOKEN")
	case "meta":
		v.checkAuthCredential(field, "meta:default",
			"run 'aviary auth set meta:default <your-api-key>'")
	case "vllm", "ollama":
	case "cli":
		v.checkCLIModel(field, model)
	default:
		registry := cliRegistry(v.models)
		if _, ok := registry.Lookup(provider); ok {
			v.checkCLIModel(field, model)
			return
		}
		v.errorf(field, "%v", llm.UnknownProviderError(registry, provider, model))
	}
}

// checkProjectTaskModel validates a project task's model override as any
// model is checked, except that a provider reached through a CLI that only
// Code Loop jobs run on, such as cli/cline/<model>, is fine: the task runs as
// a Code Loop job, never as an agent prompt.
func (v *validator) checkProjectTaskModel(field, model string) {
	if _, ok := v.projectsOnlyCLI(model); ok {
		return
	}
	v.checkModel(field, model)
}

// cliRegistry returns the CLI providers models names: the built-in
// definitions overlaid with models.cli_definitions. Definitions that do not
// load fall back to the built-in set; checkModels reports them on their own.
func cliRegistry(models ModelsConfig) *clidefs.Registry {
	if registry, err := clidefs.Load(models.CLIDefinitions); err == nil {
		return registry
	}
	return clidefs.MustBuiltin()
}

// checkCLIModel checks a CLI provider model string, "<cli>/<model>" or
// "cli/<cli>/<model>", and that the backend's CLI is installed.
func (v *validator) checkCLIModel(field, model string) {
	registry := cliRegistry(v.models)
	backend, _, err := cliagent.ParseModelIn(registry, model)
	if err != nil {
		if name, ok := v.projectsOnlyCLI(model); ok {
			v.warnf(field, "%s is a provider reached through a CLI that runs Code Loop jobs, but its definition resumes no session, so it cannot answer agent prompts; %q will not respond to messages", name, model)
			return
		}
		v.errorf(field, "%v", err)
		return
	}
	// clidefs requires every definition to name its binary.
	definition, _ := registry.Lookup(string(backend))
	if _, err := exec.LookPath(definition.Binary); err != nil {
		v.errorf(field, "%s CLI not found in PATH; install it to use model %q", backend, model)
	}
}

// projectsOnlyCLI reports the CLI provider a model names when it is one of
// the providers reached through a CLI, built in or from models.cli_definitions,
// that Code Loop jobs run on but agent turns cannot, because its definition
// resumes no session of its own, such as cline/<model> or cli/cline/<model>.
func (v *validator) projectsOnlyCLI(model string) (string, bool) {
	rest, _ := strings.CutPrefix(strings.TrimSpace(model), cliagent.ModelPrefix)
	name, _, _ := strings.Cut(rest, "/")
	name, _, _ = strings.Cut(name, ":")
	if name == "" {
		return "", false
	}
	if definition, ok := cliRegistry(v.models).Lookup(name); ok {
		return name, !definition.ResumesSessions()
	}
	_, ok := v.models.CLIDefinitions[name]
	return name, ok
}

// CLIBackends returns the CLI backends referenced by any agent model,
// fallback, or model default.
func CLIBackends(cfg *Config) []cliagent.Backend {
	registry := cliRegistry(cfg.Models)
	seen := map[cliagent.Backend]bool{}
	var out []cliagent.Backend
	add := func(model string) {
		if b, _, err := cliagent.ParseModelIn(registry, model); err == nil && !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	if cfg.Models.Defaults != nil {
		for _, model := range cfg.Models.Defaults.Model.Names() {
			add(model)
		}
		for _, fb := range cfg.Models.Defaults.Fallbacks {
			add(fb)
		}
	}
	for _, a := range cfg.Agents {
		for _, model := range a.Model.Names() {
			add(model)
		}
		for _, fb := range a.Fallbacks {
			add(fb)
		}
	}
	return out
}

// checkAuthCredential checks that key is present in the auth store.
// Errors for the same key are only reported once regardless of how many agents reference it.
func (v *validator) checkAuthCredential(field, key, hint string) {
	if v.authGet == nil || v.skipModelCredentials || v.checkedAuth[key] {
		return
	}
	v.checkedAuth[key] = true

	val, err := v.authGet(key)
	if err != nil || val == "" {
		v.warnf(field, "credential %q not found in auth store — %s", key, hint)
	}
}

// checkAuthCredentialEither checks that at least one of oauthKey or apiKey is
// present in the auth store. If neither is found, a single warning is emitted.
// Deduplication is based on the combination of both keys.
func (v *validator) checkAuthCredentialEither(field, oauthKey, apiKey, hint string) {
	dedupKey := oauthKey + "|" + apiKey
	if v.authGet == nil || v.skipModelCredentials || v.checkedAuth[dedupKey] {
		return
	}
	v.checkedAuth[dedupKey] = true

	if oauthVal, _ := v.authGet(oauthKey); oauthVal != "" {
		return
	}
	if apiVal, _ := v.authGet(apiKey); apiVal != "" {
		return
	}
	v.warnf(field, "credential %q not found in auth store — %s", apiKey, hint)
}

// checkChannel validates a ChannelConfig.
func (v *validator) checkChannel(field string, ch ChannelConfig) {
	switch ch.Type {
	case "slack", "discord", "signal":
		// valid
	case "":
		v.errorf(field+".type", "channel type is required; must be \"slack\", \"discord\", or \"signal\"")
	default:
		v.errorf(field+".type", "unknown channel type %q; must be \"slack\", \"discord\", or \"signal\"", ch.Type)
	}
	// The id keys the channel's session, which exists whether or not the
	// channel is enabled, so a disabled channel needs one too.
	if strings.TrimSpace(ch.ID) == "" {
		v.errorf(field+".id", "channel id is required; use a stable unique identifier per agent and channel type")
	}
	if ch.GroupChatHistory < -1 {
		v.errorf(field+".group_chat_history", "group_chat_history must be a whole number of at least -1 (-1 disables, 0 uses the default), not %d", ch.GroupChatHistory)
	}

	if !BoolOr(ch.Enabled, true) {
		return
	}

	if ch.ShowTyping != nil && ch.Type != "" && ch.Type != "signal" && ch.Type != "slack" {
		v.errorf(field+".show_typing", "show_typing is only supported for signal and Slack; %s apps cannot send typing indicators, including in direct messages", ch.Type)
	}

	enabledEntries := 0
	for i, entry := range ch.AllowFrom {
		if !BoolOr(entry.Enabled, true) {
			continue
		}
		enabledEntries++
		ef := fmt.Sprintf("%s.allowFrom[%d]", field, i)
		if strings.TrimSpace(entry.From) == "" {
			v.errorf(ef+".from", "allowFrom entry must have a non-empty \"from\" field")
		}
	}
	if enabledEntries == 0 {
		v.warnf(field+".allowFrom", "no enabled allowFrom entries; all incoming messages will be rejected until at least one entry is enabled")
	}

	if ch.Token != "" && strings.HasPrefix(ch.Token, "auth:") {
		if !validAuthRef(ch.Token) {
			v.errorf(field+".token", "malformed auth reference %q; expected format auth:<key>", ch.Token)
		} else if v.authGet != nil {
			key := strings.TrimPrefix(ch.Token, "auth:")
			val, err := v.authGet(key)
			if err != nil || val == "" {
				v.warnf(field+".token", "auth reference %q not found in credential store — run 'aviary auth set %s <token>'", ch.Token, key)
			}
		}
	}
	if ch.URL != "" && strings.HasPrefix(ch.URL, "auth:") {
		if !validAuthRef(ch.URL) {
			v.errorf(field+".url", "malformed auth reference %q; expected format auth:<key>", ch.URL)
		} else if v.authGet != nil {
			key := strings.TrimPrefix(ch.URL, "auth:")
			val, err := v.authGet(key)
			if err != nil || val == "" {
				v.warnf(field+".url", "auth reference %q not found in credential store — run 'aviary auth set %s <token>'", ch.URL, key)
			}
		}
	}

	if ch.Type == "signal" {
		v.checkSignalChannel(field, ch)
	}
}

// signalPhonePattern matches an E.164 phone number, the only account ID
// signal-cli accepts.
var signalPhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

// slackTokenPattern matches a Slack app-level (xapp-) or bot/user (xox?-)
// token.
var slackTokenPattern = regexp.MustCompile(`^(xox[a-z]-|xapp-)`)

// checkSignalChannel validates the Signal-specific fields of ch: its ID is
// the account's E.164 phone number and its URL, when set, the host:port of a
// signal-cli daemon. Values that look like a Slack token are rejected: they
// are left over from switching a Slack channel's type, and keeping them would
// store a secret in a field the settings form shows in plain text.
func (v *validator) checkSignalChannel(field string, ch ChannelConfig) {
	if id := strings.TrimSpace(ch.ID); id != "" && !signalPhonePattern.MatchString(id) {
		v.warnf(field+".id", "signal id %q is not an E.164 phone number; expected a leading '+' and digits (e.g. +15551234567)", ch.ID)
	}
	if strings.TrimSpace(ch.Token) != "" {
		v.warnf(field+".token", "signal channels do not use a token; remove it (it may be left over from another channel type)")
	}
	addr := strings.TrimSpace(ch.URL)
	if addr == "" || strings.HasPrefix(addr, "auth:") {
		return
	}
	if slackTokenPattern.MatchString(addr) {
		v.errorf(field+".url", "signal daemon address looks like a Slack token; expected host:port (e.g. 127.0.0.1:7583)")
		return
	}
	if host, port, err := net.SplitHostPort(addr); err != nil || host == "" || !validPort(port) {
		v.warnf(field+".url", "signal daemon address %q is not host:port (e.g. 127.0.0.1:7583)", addr)
	}
}

// validPort reports whether port is a TCP port number from 1 to 65535.
func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}

// checkModels validates ModelsConfig provider auth refs and default model strings.
func (v *validator) checkModels(m ModelsConfig) {
	if m.Defaults != nil {
		v.checkModelList("models.defaults.model", m.Defaults.Model, v.checkModel)
		v.checkModelBalance("models.defaults.model_balance", m.Defaults.ModelBalance)
		for i, fb := range m.Defaults.Fallbacks {
			v.checkModel(fmt.Sprintf("models.defaults.fallbacks[%d]", i), fb)
		}
	}
	for k, p := range m.Providers {
		if p.BaseURI != "" {
			if err := ValidateBaseURI(p.BaseURI); err != nil {
				v.errorf("models.providers."+k+".base_uri", "%v", err)
			}
		}
		pf := fmt.Sprintf("models.providers[%q].auth", k)
		if p.Auth == "" {
			continue
		}
		if !strings.HasPrefix(p.Auth, "auth:") {
			continue // literal value — no format check needed
		}
		if !validAuthRef(p.Auth) {
			v.errorf(pf, "malformed auth reference %q; expected format auth:<key>", p.Auth)
			continue
		}
		if v.authGet != nil {
			key := strings.TrimPrefix(p.Auth, "auth:")
			val, err := v.authGet(key)
			if err != nil || val == "" {
				v.errorf(pf, "auth reference %q not found in credential store — run 'aviary auth set %s <api-key>'", p.Auth, key)
			}
		}
	}
}

// ValidateBaseURI reports whether raw is an absolute http:// or https:// URL
// with a host and, when a port is given, a port in 1–65535.
func ValidateBaseURI(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return fmt.Errorf("base URI %q must be an absolute http:// or https:// URL", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("base URI %q must use http or https, not %s", raw, u.Scheme)
	}
	if u.Hostname() == "" {
		return fmt.Errorf("base URI %q has no host", raw)
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("base URI %q has port %s out of range; must be 1–65535", raw, port)
		}
	}
	return nil
}

// checkBrowser validates BrowserConfig.
func (v *validator) checkBrowser(b BrowserConfig) {
	if b.Binary != "" {
		if _, err := os.Stat(b.Binary); os.IsNotExist(err) {
			if _, err2 := exec.LookPath(b.Binary); err2 != nil {
				v.errorf("browser.binary", "binary %q not found as an absolute path or on PATH", b.Binary)
			}
		}
	}
	if b.CDPPort != 0 && (b.CDPPort < 1 || b.CDPPort > 65535) {
		v.errorf("browser.cdp_port", "CDP port %d is out of range; must be 1–65535", b.CDPPort)
	}
}

// checkScheduler validates SchedulerConfig.
func (v *validator) checkScheduler(s SchedulerConfig) {
	switch val := s.Concurrency.(type) {
	case nil:
		// not set; defaults to "auto" — fine
	case string:
		if val != "auto" && val != "" {
			v.errorf("scheduler.concurrency", "invalid string value %q; must be \"auto\" or a positive integer", val)
		}
	case int:
		if val <= 0 {
			v.warnf("scheduler.concurrency", "concurrency %d is not positive; will behave as \"auto\" (GOMAXPROCS)", val)
		}
	case float64:
		if val != math.Trunc(val) {
			v.errorf("scheduler.concurrency", "concurrency %v is not a whole number; must be \"auto\" or a positive integer", val)
		} else if val <= 0 {
			v.warnf("scheduler.concurrency", "concurrency %v is not positive; will behave as \"auto\" (GOMAXPROCS)", val)
		}
	default:
		v.errorf("scheduler.concurrency", "unexpected type %T (value %v); must be \"auto\" or a positive integer", s.Concurrency, s.Concurrency)
	}
}

// validAuthRef reports whether ref has the form "auth:<key>" with a non-empty key.
// The key may itself contain ":" characters.
func validAuthRef(ref string) bool {
	if !strings.HasPrefix(ref, "auth:") {
		return false
	}
	return strings.TrimSpace(strings.TrimPrefix(ref, "auth:")) != ""
}

// ModelIssues returns the issues Validate reports for a single model string:
// a malformed name, an unknown provider, or a missing provider credential.
// Callers that probe providers use it to skip a provider whose problem the
// synchronous validation already reports on the field that uses it.
func ModelIssues(cfg *Config, model string, authGet func(key string) (string, error)) []Issue {
	v := &validator{authGet: authGet, checkedAuth: map[string]bool{}, models: cfg.Models}
	v.checkModel("", model)
	return v.issues
}

// UniqueProviderModels returns a map of provider name → one representative
// model string (e.g. "anthropic" → "anthropic/claude-sonnet-5-5") drawn from
// all agents and model defaults. CLI provider models, "cli/..." and
// "<cli>/...", are excluded because they run through a local CLI rather than
// a remote endpoint; see CLIBackends.
func UniqueProviderModels(cfg *Config) map[string]string {
	registry := cliRegistry(cfg.Models)
	seen := map[string]string{}
	add := func(model string) {
		if model == "" {
			return
		}
		idx := strings.Index(model, "/")
		if idx < 0 {
			return
		}
		provider := model[:idx]
		if provider == "cli" {
			return
		}
		if _, ok := registry.Lookup(provider); ok && !llm.IsAPIProvider(provider) {
			return
		}
		if _, ok := seen[provider]; !ok {
			seen[provider] = model
		}
	}
	if cfg.Models.Defaults != nil {
		for _, model := range cfg.Models.Defaults.Model.Names() {
			add(model)
		}
		for _, fb := range cfg.Models.Defaults.Fallbacks {
			add(fb)
		}
	}
	for _, a := range cfg.Agents {
		for _, model := range a.Model.Names() {
			add(model)
		}
		for _, fb := range a.Fallbacks {
			add(fb)
		}
	}
	return seen
}

// checkProjectModels validates the job model override, projects.model and
// projects.fallbacks.
func (v *validator) checkProjectModels(p ProjectsConfig) {
	if p.Model.Empty() && len(p.Fallbacks) > 0 {
		v.errorf("projects.fallbacks", "fallbacks apply only with projects.model set")
	}
	v.checkModelList("projects.model", p.Model, v.checkProjectModel)
	v.checkModelBalance("projects.model_balance", p.ModelBalance)
	for i, fallback := range p.Fallbacks {
		if err := ValidateProjectModel(v.models, fallback); err != nil {
			v.errorf(fmt.Sprintf("projects.fallbacks[%d]", i), "%v", err)
		}
	}
	if _, err := NormalizeProjectMode(p.Mode); err != nil {
		v.errorf("projects.mode", "%v", err)
	}
	if p.QuotaLowWater < 0 || p.QuotaLowWater > 100 {
		v.errorf("projects.quota_low_water", "must be a percent from 0 to 100, got %d", p.QuotaLowWater)
	}
	if strings.TrimSpace(p.FinishedTTL) != "" {
		if _, err := ParseFinishedTTL(p.FinishedTTL); err != nil {
			v.errorf("projects.finished_ttl", "%v", err)
		}
	}
}

// checkProjectEntryModels checks a project entry's <prefix>model and
// <prefix>fallbacks, such as merge_model and merge_fallbacks.
func (v *validator) checkProjectEntryModels(path, prefix string, model ModelList, fallbacks []string) {
	if model.Empty() && len(fallbacks) > 0 {
		v.errorf(path+"."+prefix+"fallbacks", "%sfallbacks apply only with %smodel set", prefix, prefix)
	}
	v.checkModelList(path+"."+prefix+"model", model, v.checkProjectModel)
	for k, fallback := range fallbacks {
		if err := ValidateProjectModel(v.models, fallback); err != nil {
			v.errorf(fmt.Sprintf("%s.%sfallbacks[%d]", path, prefix, k), "%v", err)
		}
	}
}

// checkProjects rejects a project target that is not OWNER/REPO or a GitHub
// repository, project or discussions URL, and a project listed more than
// once: twice under one agent, or owned by more than one agent, since a
// project has exactly one parent agent. Targets are compared however each is
// spelled, so acme/one, https://github.com/acme/one and ACME/ONE/ are the
// same project.
func (v *validator) checkProjects(agents []AgentConfig) {
	type owner struct{ agent, target string }
	owners := map[string]owner{}
	for i, agent := range agents {
		for j, project := range agent.Projects {
			target := strings.TrimSpace(project.Target)
			if target == "" {
				v.errorf(fmt.Sprintf("agents[%d].projects[%d].target", i, j), "a project needs a target")
				continue
			}
			key, err := projectscore.TargetKey(target)
			if err != nil {
				v.errorf(fmt.Sprintf("agents[%d].projects[%d].target", i, j), "%q: %v", target, err)
				continue
			}
			if _, err := NormalizeProjectMode(project.Mode); err != nil {
				v.errorf(fmt.Sprintf("agents[%d].projects[%d].mode", i, j), "%v", err)
			}
			if _, err := NormalizeFinishedTTLOverride(project.FinishedTTL); err != nil {
				v.errorf(fmt.Sprintf("agents[%d].projects[%d].finished_ttl", i, j), "%v", err)
			}
			path := fmt.Sprintf("agents[%d].projects[%d]", i, j)
			if err := ValidateProjectConcurrency(project.Concurrency); err != nil {
				v.errorf(path+".concurrency", "%v", err)
			}
			if err := ValidateProjectReserve(project.Reserve, project.Concurrency); err != nil {
				v.errorf(path+".reserve", "%v", err)
			}
			v.checkProjectEntryModels(path, "", project.Model, project.Fallbacks)
			v.checkProjectEntryModels(path, "merge_", project.MergeModel, project.MergeFallbacks)
			v.checkProjectEntryModels(path, "discuss_", project.DiscussModel, project.DiscussFallbacks)
			v.checkModelList(path+".unblock_model", project.UnblockModel, v.checkProjectModel)
			v.checkModelBalance(path+".model_balance", project.ModelBalance)
			if prev, ok := owners[key]; ok {
				if prev.agent == agent.Name {
					v.errorf(fmt.Sprintf("agents[%d].projects[%d].target", i, j), "%s is listed more than once for agent %q (as %s)", target, agent.Name, prev.target)
				} else {
					v.errorf(fmt.Sprintf("agents[%d].projects[%d]", i, j), "%s is already owned by agent %q; a project belongs to exactly one agent", target, prev.agent)
				}
				continue
			}
			owners[key] = owner{agent: agent.Name, target: target}
		}
	}
	// A project task runs against a project of its own agent's.
	for i, agent := range agents {
		for j, task := range agent.Tasks {
			project := strings.TrimSpace(task.Project)
			if project == "" {
				continue
			}
			key, err := projectscore.TargetKey(project)
			if err != nil {
				continue
			}
			if owner, ok := owners[key]; ok && owner.agent != agent.Name {
				v.warnf(fmt.Sprintf("agents[%d].tasks[%d].project", i, j), "%s belongs to agent %q, not %q; its runs use %q's models", project, owner.agent, agent.Name, owner.agent)
			}
		}
	}
}

// checkModelList checks every model of list with check, naming a single
// model field and each entry of a list ("field[i]") in errors, and rejects
// empty entries and negative weights.
func (v *validator) checkModelList(field string, list ModelList, check func(field, model string)) {
	if len(list) == 1 {
		if model := strings.TrimSpace(list[0].Model); model != "" {
			check(field, model)
		}
		return
	}
	for i, entry := range list {
		f := fmt.Sprintf("%s[%d]", field, i)
		if strings.TrimSpace(entry.Model) == "" {
			v.errorf(f, "empty model in model list")
			continue
		}
		if entry.Weight < 0 {
			v.errorf(f+".weight", "weight must be positive, got %d", entry.Weight)
		}
		check(f, strings.TrimSpace(entry.Model))
	}
}

// checkModelBalance rejects a model_balance that names no strategy.
func (v *validator) checkModelBalance(field, balance string) {
	if _, err := NormalizeModelBalance(balance); err != nil {
		v.errorf(field, "%v", err)
	}
}

// checkProjectModel reports a model ValidateProjectModel rejects.
func (v *validator) checkProjectModel(field, model string) {
	if err := ValidateProjectModel(v.models, model); err != nil {
		v.errorf(field, "%v", err)
	}
}
