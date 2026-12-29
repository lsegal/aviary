// Package config handles loading, validation, and watching of aviary.yaml.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/testenv"
)

// Config is the top-level configuration for Aviary.
type Config struct {
	Server    ServerConfig    `yaml:"server"              json:"server"`
	Agents    []AgentConfig   `yaml:"agents,omitempty"    json:"agents,omitempty"`
	Models    ModelsConfig    `yaml:"models,omitempty"    json:"models,omitempty"`
	Browser   BrowserConfig   `yaml:"browser,omitempty"   json:"browser,omitempty"`
	Search    SearchConfig    `yaml:"search,omitempty"    json:"search,omitempty"`
	Scheduler SchedulerConfig `yaml:"scheduler,omitempty" json:"scheduler,omitempty"`
	// Transcription turns voice messages and composer recordings into text.
	Transcription TranscriptionConfig    `yaml:"transcription,omitempty" json:"transcription,omitzero"`
	Skills        map[string]SkillConfig `yaml:"skills,omitempty" json:"skills,omitempty"`
	// Approval is how much CLI providers may do without asking; see
	// ApprovalConfig.
	Approval ApprovalConfig `yaml:"approval,omitempty" json:"approval,omitzero"`
	// Projects is the one set of Code Loop settings, shared by every project
	// of every agent; the projects themselves are listed under the agents
	// that own them.
	Projects ProjectsConfig `yaml:"projects,omitempty" json:"projects,omitzero"`
	// CodingSkills controls how Aviary keeps the skills it ships for
	// providers (gh-fix, gh-discuss, gh-create, gh-safe-merge) installed and current.
	CodingSkills *CodingSkillsConfig `yaml:"coding_skills,omitempty" json:"coding_skills,omitempty"`
	// Chat controls replies and reactions in chats; see ChatConfig.
	Chat ChatConfig `yaml:"chat,omitempty" json:"chat,omitzero"`

	// unknownFields holds the keys Load found in the file that match no
	// field, which Validate reports as warnings.
	unknownFields []Issue
}

// CodingSkillsConfig controls the automatic upkeep of the skills Aviary ships.
// Both settings default to true when unset.
type CodingSkillsConfig struct {
	// AutoUpdate reinstalls outdated skills at startup, so each release runs
	// the skills it was built with.
	AutoUpdate *bool `yaml:"auto_update,omitempty" json:"auto_update,omitempty"`
	// InstallNewCLIs installs the skills for any CLI provider found later.
	InstallNewCLIs *bool `yaml:"install_new_clis,omitempty" json:"install_new_clis,omitempty"`
}

// DefaultAckEmoji is the emoji an agent acknowledges an instruction with
// when chat.ack_emoji is unset.
const DefaultAckEmoji = "👍"

// ChatConfig controls replies and reactions in every chat surface (#2639).
// Every setting is on when unset.
type ChatConfig struct {
	// AckReactions lets agents react to a user's message, such as with 👍,
	// to acknowledge it instead of, or as well as, replying in text.
	AckReactions *bool `yaml:"ack_reactions,omitempty" json:"ack_reactions,omitempty"`
	// AckEmoji is the emoji agents acknowledge with; DefaultAckEmoji when
	// unset.
	AckEmoji string `yaml:"ack_emoji,omitempty" json:"ack_emoji,omitempty"`
	// ShowReactions shows reactions under messages.
	ShowReactions *bool `yaml:"show_reactions,omitempty" json:"show_reactions,omitempty"`
	// ShowReplyQuotes shows the quoted message above a reply.
	ShowReplyQuotes *bool `yaml:"show_reply_quotes,omitempty" json:"show_reply_quotes,omitempty"`
}

// AckReactionsEnabled reports whether agents may acknowledge with reactions.
func (c ChatConfig) AckReactionsEnabled() bool { return BoolOr(c.AckReactions, true) }

// AckEmojiOrDefault returns the acknowledgement emoji.
func (c ChatConfig) AckEmojiOrDefault() string {
	if e := strings.TrimSpace(c.AckEmoji); e != "" {
		return e
	}
	return DefaultAckEmoji
}

// ShowReactionsEnabled reports whether reactions are shown.
func (c ChatConfig) ShowReactionsEnabled() bool { return BoolOr(c.ShowReactions, true) }

// ShowReplyQuotesEnabled reports whether reply quotes are shown.
func (c ChatConfig) ShowReplyQuotesEnabled() bool { return BoolOr(c.ShowReplyQuotes, true) }

// SkillConfig configures an installed skill runtime.
type SkillConfig struct {
	Enabled  bool           `yaml:"enabled,omitempty"  json:"enabled,omitempty"`
	Settings map[string]any `yaml:"settings,omitempty" json:"settings,omitempty"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Port           int        `yaml:"port,omitempty"            json:"port,omitempty"`
	TLS            *TLSConfig `yaml:"tls,omitempty"             json:"tls,omitempty"`
	ExternalAccess bool       `yaml:"external_access,omitempty" json:"external_access,omitempty"` // bind to 0.0.0.0 instead of 127.0.0.1
	NoTLS          bool       `yaml:"no_tls,omitempty"          json:"no_tls,omitempty"`          // disable TLS (plain HTTP)
	// DisableTokenAuth turns off bearer-token checks on the HTTP, WebSocket,
	// and MCP endpoints, so anyone who can reach the server can use it.
	DisableTokenAuth bool `yaml:"disable_token_auth,omitempty" json:"disable_token_auth,omitempty"`
	// FailedTaskTimeout is the maximum age of a pending run checkpoint before
	// the agent gives up and notifies the session instead of resuming.
	// Accepts Go duration strings like "6h", "30m". Defaults to 6h if unset.
	FailedTaskTimeout string `yaml:"failed_task_timeout,omitempty" json:"failed_task_timeout,omitempty"`
	// AutoUpdate installs new releases automatically as soon as they are
	// available, checkpointing running jobs so they resume after the restart.
	// Unset means on; see EffectiveServerAutoUpdate.
	AutoUpdate *bool `yaml:"auto_update,omitempty" json:"auto_update,omitempty"`
	// RestartCallGrace is how long a pending automatic restart keeps admitting
	// new MCP tool calls while it waits for in-flight ones. Go duration
	// string; defaults to 1m.
	RestartCallGrace string `yaml:"restart_call_grace,omitempty" json:"restart_call_grace,omitempty"`
	// RestartCallMaxWait is how long a restart waits for in-flight MCP tool
	// calls before it proceeds anyway. Go duration string; defaults to 5m.
	RestartCallMaxWait string `yaml:"restart_call_max_wait,omitempty" json:"restart_call_max_wait,omitempty"`
}

// TLSConfig holds paths to TLS certificate and key.
type TLSConfig struct {
	Cert string `yaml:"cert,omitempty" json:"cert,omitempty"`
	Key  string `yaml:"key,omitempty"  json:"key,omitempty"`
	// SANs lists extra hostnames and IP addresses the generated self-signed
	// cert covers, on top of localhost, the hostname, and the LAN addresses.
	SANs []string `yaml:"sans,omitempty" json:"sans,omitempty"`
	// NoHostSANs leaves the hostname and LAN addresses out of the generated
	// cert, for hosts such as containers whose own names clients never use.
	NoHostSANs bool `yaml:"no_host_sans,omitempty" json:"no_host_sans,omitempty"`
}

// FilesystemPermissionsConfig restricts file tool access to ordered allow/deny
// path rules. Rules use gitignore-style globbing and are processed in order.
type FilesystemPermissionsConfig struct {
	AllowedPaths []string `yaml:"allowed_paths,omitempty" json:"allowed_paths,omitempty"`
}

// ExecPermissionsConfig restricts host command execution for an agent.
// Rules are ordered glob patterns matched against the raw command string.
// A leading "!" negates a match. Rules are processed in order.
type ExecPermissionsConfig struct {
	AllowedCommands  []string `yaml:"allowed_commands,omitempty"  json:"allowed_commands,omitempty"`
	ShellInterpolate bool     `yaml:"shell_interpolate,omitempty" json:"shell_interpolate,omitempty"`
	Shell            string   `yaml:"shell,omitempty"            json:"shell,omitempty"`
}

// PermissionsConfig restricts which MCP tools an agent may use.
// When Tools is non-empty it acts as an allow-list: only the named tools are
// offered to the agent.  An empty or absent Permissions block means all tools
// are available (no restriction).
type PermissionsConfig struct {
	Preset        PermissionsPreset            `yaml:"preset,omitempty"        json:"preset,omitempty"`
	Tools         []string                     `yaml:"tools,omitempty"         json:"tools,omitempty"`
	DisabledTools []string                     `yaml:"disabled_tools,omitempty" json:"disabled_tools,omitempty"`
	Filesystem    *FilesystemPermissionsConfig `yaml:"filesystem,omitempty"    json:"filesystem,omitempty"`
	Exec          *ExecPermissionsConfig       `yaml:"exec,omitempty"          json:"exec,omitempty"`
	// CLIBuiltinTools lets a CLI-backed agent (model "cli/...") use the CLI's
	// own shell, file-edit and web tools. Requires the full preset; otherwise
	// the CLI only gets Aviary's MCP tools.
	CLIBuiltinTools bool `yaml:"cli_builtin_tools,omitempty" json:"cli_builtin_tools,omitempty"`
}

// AgentConfig describes a single agent.
type AgentConfig struct {
	Name string `yaml:"name"                    json:"name"`
	// Model is the agent's model, or a list of interchangeable primary
	// models balanced per request by ModelBalance (issue #2718).
	Model ModelList `yaml:"model" json:"model"`
	// ModelBalance is how a Model list is balanced: round_robin (the
	// default) or random.
	ModelBalance string   `yaml:"model_balance,omitempty" json:"model_balance,omitempty"`
	Fallbacks    []string `yaml:"fallbacks,omitempty"     json:"fallbacks,omitempty"`
	Memory       string   `yaml:"memory,omitempty"        json:"memory,omitempty"`
	MemoryTokens int      `yaml:"memory_tokens,omitempty" json:"memory_tokens,omitempty"`
	CompactKeep  int      `yaml:"compact_keep,omitempty"  json:"compact_keep,omitempty"`
	// WorkingDir is the default working directory for this agent. When set it
	// overrides the process working directory for file-path resolution and
	// filesystem-policy base-dir expansion.  Supports ~ and environment
	// variable expansion.  Defaults to the process working directory.
	WorkingDir string `yaml:"working_dir,omitempty" json:"working_dir,omitempty"`
	// Rules is an optional set of operating rules injected at the top of every
	// system prompt for this agent.  It may be inline markdown text or a path
	// to a file (e.g. "./RULES.md"); file paths are resolved relative to the
	// agent working directory at prompt time.
	Rules       string             `yaml:"rules,omitempty"       json:"rules,omitempty"`
	Permissions *PermissionsConfig `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	Channels    []ChannelConfig    `yaml:"channels,omitempty"    json:"channels,omitempty"`
	Tasks       []TaskConfig       `yaml:"tasks,omitempty"       json:"tasks,omitempty"`
	// Projects are the GitHub projects this agent owns. A project belongs to
	// exactly one agent, whose model and fallbacks run its jobs; the
	// settings are the shared top-level projects: section.
	Projects AgentProjectsConfig `yaml:"projects,omitempty" json:"projects,omitzero"`
	// Verbose enables progress status messages before each tool call when the
	// agent is responding via a channel (Slack, Signal, etc.). When true the
	// agent emits a brief "I am doing X..." message before executing each tool,
	// allowing channels that do not support real-time streaming to display
	// incremental updates by sending or editing a status message.
	Verbose *bool `yaml:"verbose,omitempty" json:"verbose,omitempty"`
	// Builtin marks an agent Aviary supplies itself, such as the Code Loop
	// agent, rather than one defined in aviary.yaml. It is never saved.
	Builtin bool `yaml:"-" json:"-"`
}

// AllowFromEntry defines a set of allowed senders and optional group-chat
// filtering settings that apply when a message matches this entry.
//
// The From field is a comma-separated list of sender IDs:
//   - A phone number (Signal) or user ID (Slack/Discord), e.g. "+15551234567"
//   - "*" to match any sender (DMs or groups, combined with AllowedGroups for groups)
//
// To allow group/channel messages, AllowedGroups must be set.  When AllowedGroups
// is empty the entry only applies to direct messages.
//
// MentionPrefixes and RespondToMentions apply to group messages by default.
// Set MentionPrefixGroupOnly to false to also require a matching prefix in
// direct messages; when false, DMs from allowed senders must still match a
// MentionPrefixes pattern or trigger RespondToMentions to be forwarded.
// For direct-message IDs all messages from the matched sender are forwarded
// without further filtering when MentionPrefixGroupOnly is true (the default).
//
// For YAML backward compatibility a plain string entry is equivalent to
// AllowFromEntry{From: "<string>"}.
type AllowFromEntry struct {
	// Enabled controls whether this allowFrom entry is active. Defaults to true.
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// From is a comma-separated list of sender IDs.
	From string `yaml:"from" json:"from"`
	// AllowedGroups is a comma-separated list of group/channel IDs that this
	// entry permits.  Use "*" to allow any group.  When empty (the default) the
	// entry only matches direct messages.
	AllowedGroups string `yaml:"allowed_groups,omitempty" json:"allowed_groups,omitempty"`
	// MentionPrefixes is a list of glob patterns matched against the message
	// text in group chats.  At least one must match for the message to be
	// forwarded (unless RespondToMentions is true and the bot is mentioned).
	MentionPrefixes []string `yaml:"mention_prefixes,omitempty" json:"mention_prefixes,omitempty"`
	// ExcludePrefixes is a list of glob patterns matched against the message
	// text.  If any pattern matches, the message is silently dropped regardless
	// of other rules.  Applies to both direct messages and group messages.
	ExcludePrefixes []string `yaml:"exclude_prefixes,omitempty" json:"exclude_prefixes,omitempty"`
	// RespondToMentions, when true, also forwards group messages that directly
	// mention the bot.  On Slack and Discord this checks for platform @mention
	// syntax (e.g. <@BOTID>).  On Signal this uses the envelope's wasMentioned
	// field provided by signal-cli.
	RespondToMentions bool `yaml:"respond_to_mentions,omitempty" json:"respond_to_mentions,omitempty"`
	// MentionPrefixGroupOnly controls whether MentionPrefixes and
	// RespondToMentions filtering is restricted to group chats only.
	// Defaults to true (current behaviour). Set to false to also require a
	// mention prefix in direct messages; DMs without a matching prefix are
	// then silently dropped even when the sender is in the allow-list.
	MentionPrefixGroupOnly *bool `yaml:"mention_prefix_group_only,omitempty" json:"mention_prefix_group_only,omitempty"`
	// RestrictTools overrides the agent's tool allow-list for messages that
	// match this entry.  When set, only the listed tools are available, and
	// an empty list allows no tools; when absent (nil) the agent-level
	// permissions apply.
	RestrictTools ToolRestriction `yaml:"restrict_tools,omitempty" json:"restrict_tools,omitzero"`
	// Model overrides the agent's default model for messages matching this entry.
	Model string `yaml:"model,omitempty" json:"model,omitempty"`
	// Fallbacks overrides the agent's default fallbacks for messages matching this entry.
	Fallbacks []string `yaml:"fallbacks,omitempty" json:"fallbacks,omitempty"`
}

// ToolRestriction is an allow-from entry's tool allow-list. A nil
// ToolRestriction leaves tools unrestricted (the agent's own permissions
// apply); a non-nil empty one restricts the entry's senders to no tools, and
// is written to YAML and JSON as an empty list so the distinction survives a
// save.
type ToolRestriction []string

// IsZero reports whether r is unset. yaml.v3 omitempty and encoding/json
// omitzero call it, so an empty but set restriction is still written.
func (r ToolRestriction) IsZero() bool { return r == nil }

// UnmarshalYAML lets a plain YAML string act as AllowFromEntry{From: "<string>"}
// for backward compatibility with the old []string allowFrom format.
func (e *AllowFromEntry) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		e.From = value.Value
		return nil
	}
	type plain AllowFromEntry
	return value.Decode((*plain)(e))
}

// UnmarshalJSON lets a plain JSON string act as AllowFromEntry{From: "<string>"}
// for backward compatibility with the old []string allowFrom format.
func (e *AllowFromEntry) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		e.From = s
		return nil
	}
	type plain AllowFromEntry
	return json.Unmarshal(b, (*plain)(e))
}

// ChannelConfig describes a communication channel for an agent.
type ChannelConfig struct {
	Enabled *bool  `yaml:"enabled,omitempty"         json:"enabled,omitempty"`
	Type    string `yaml:"type"                    json:"type"`
	Token   string `yaml:"token,omitempty"         json:"token,omitempty"`
	// ID is the channel's stable key within its agent and type. Its own
	// session is keyed by it, so renaming the channel keeps that session.
	ID string `yaml:"id,omitempty"            json:"id,omitempty"`
	// Name is the channel's display name in the sidebar and the name
	// delivery targets pick it by ("channel:<name>"). Empty means the ID.
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
	// DeliverTo is the conversation the channel's own session sends to: a
	// Slack or Discord channel ID, or a Signal phone number or group ID.
	// Messages delivered to the channel by name land in that session and go
	// out here. Empty keeps them in Aviary only.
	DeliverTo string `yaml:"deliver_to,omitempty" json:"deliver_to,omitempty"`
	// Primary optionally identifies the configured sender ID of the "primary"
	// person for this channel (for example a Signal phone number or a Slack/
	// Discord user ID). When set, messages originating from this ID will be
	// annotated as coming from the primary person in historical context
	// displays.
	Primary       string           `yaml:"primary,omitempty"       json:"primary,omitempty"`
	URL           string           `yaml:"url,omitempty"           json:"url,omitempty"`
	AllowFrom     []AllowFromEntry `yaml:"allow_from,omitempty"     json:"allow_from,omitempty"`
	DisabledTools []string         `yaml:"disabled_tools,omitempty" json:"disabled_tools,omitempty"`
	// ShowTyping controls whether a typing indicator is shown while the agent
	// processes a message. Defaults to true for channels that support it.
	// Currently this is implemented for Signal only.
	ShowTyping *bool `yaml:"show_typing,omitempty"     json:"show_typing,omitempty"`
	// SeparateTopLevelSessions controls Slack channel session naming. When true,
	// every top-level Slack message gets its own session keyed by the Slack
	// thread/root timestamp, so all replies in that Slack thread share a session.
	SeparateTopLevelSessions *bool `yaml:"separate_top_level_sessions,omitempty" json:"separate_top_level_sessions,omitempty"`
	// ReactToEmoji controls whether emoji reactions placed on the agent's own
	// messages are delivered to the agent as reaction events it can act on.
	// Reactions are stored on the message either way. Defaults to true.
	ReactToEmoji *bool `yaml:"react_to_emoji,omitempty"   json:"react_to_emoji,omitempty"`
	// ReplyToReplies controls whether the agent responds when someone replies
	// to one of its own messages. Replies still have to match the entry's
	// sender/group allowFrom scope, but can continue the conversation without
	// re-satisfying mention-based group gating.
	// Defaults to true for channels that support it.
	ReplyToReplies *bool `yaml:"reply_to_replies,omitempty" json:"reply_to_replies,omitempty"`
	// SendReadReceipts controls whether the agent sends read receipts for
	// messages it will respond to. Read receipts are only sent for messages
	// that pass the allowFrom filter (i.e. messages the agent will act on).
	// Defaults to true for channels that support it.
	SendReadReceipts *bool `yaml:"send_read_receipts,omitempty" json:"send_read_receipts,omitempty"`
	// Model overrides the agent's default model for all messages on this channel.
	Model string `yaml:"model,omitempty" json:"model,omitempty"`
	// Fallbacks overrides the agent's default fallbacks for all messages on this channel.
	Fallbacks []string `yaml:"fallbacks,omitempty" json:"fallbacks,omitempty"`
	// GroupChatHistory is the number of recent group chat messages to log and
	// provide as context to the agent. 0 means use the default (50).
	// Set to -1 to disable group chat history logging entirely.
	GroupChatHistory int `yaml:"group_chat_history,omitempty" json:"group_chat_history,omitempty"`
}

// DefaultGroupChatHistory is the default number of group chat messages retained
// in the chat log and provided as context to the agent.
const DefaultGroupChatHistory = 50

// EffectiveGroupChatHistory returns the number of group chat messages to retain.
// Returns 0 if logging is disabled (GroupChatHistory == -1).
func (c ChannelConfig) EffectiveGroupChatHistory() int {
	if c.GroupChatHistory < 0 {
		return 0 // disabled
	}
	if c.GroupChatHistory == 0 {
		return DefaultGroupChatHistory
	}
	return c.GroupChatHistory
}

// BoolOr returns the value of b if non-nil, otherwise def.
func BoolOr(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

// TaskConfig describes a scheduled or file-watch task.
type TaskConfig struct {
	Enabled  *bool  `yaml:"enabled,omitempty"  json:"enabled,omitempty"`
	Name     string `yaml:"name"               json:"name"`
	Type     string `yaml:"type,omitempty"     json:"type,omitempty"`
	Schedule string `yaml:"schedule,omitempty" json:"schedule,omitempty"`
	StartAt  string `yaml:"start_at,omitempty" json:"start_at,omitempty"`
	RunOnce  bool   `yaml:"run_once,omitempty" json:"run_once,omitempty"`
	// Trigger selects how a scheduled task fires: once, interval, daily,
	// weekly or cron. When empty it is inferred from the other fields.
	Trigger string `yaml:"trigger,omitempty"  json:"trigger,omitempty"`
	// Every is the interval trigger's period, e.g. "30m" or "2h".
	Every string `yaml:"every,omitempty"    json:"every,omitempty"`
	// At is the daily or weekly trigger's time of day ("HH:MM"); several
	// comma-separated times fire on the same day.
	At string `yaml:"at,omitempty"       json:"at,omitempty"`
	// Days lists the weekly trigger's weekdays, comma-separated ("mon,wed").
	Days string `yaml:"days,omitempty"     json:"days,omitempty"`
	// Channel, Entry and Match configure a workflow: a task whose trigger is
	// "message". Channel names the agent's channel (its name or ID), Entry
	// the conversation on it the workflow watches (a Slack channel ID, a
	// Signal phone number or group ID; empty watches every conversation),
	// and Match a case-insensitive wildcard pattern the message text must
	// match (empty matches every message).
	Channel string `yaml:"channel,omitempty"  json:"channel,omitempty"`
	Entry   string `yaml:"entry,omitempty"    json:"entry,omitempty"`
	Match   string `yaml:"match,omitempty"    json:"match,omitempty"`
	// Timezone is the IANA zone triggers are evaluated in (default: local).
	Timezone string `yaml:"timezone,omitempty" json:"timezone,omitempty"`
	// Overlap decides what a fire does while a previous run is still
	// pending or running: "queue" (default) or "skip".
	Overlap string `yaml:"overlap,omitempty"  json:"overlap,omitempty"`
	// Missed decides what happens to fires missed while Aviary was stopped
	// or the machine slept: "skip" (default) or "run_once".
	Missed string `yaml:"missed,omitempty"   json:"missed,omitempty"`
	Watch  string `yaml:"watch,omitempty"    json:"watch,omitempty"`
	Prompt string `yaml:"prompt,omitempty"   json:"prompt,omitempty"`
	Target string `yaml:"target,omitempty"   json:"target,omitempty"`
	// Project is the watched Code Loop target a "project" task runs its prompt
	// against as a board job.
	Project string `yaml:"project,omitempty"  json:"project,omitempty"`
	// Model overrides the project agent's default model for a project task's
	// runs, or a list of models balanced per run by ModelBalance; empty runs
	// them with the agent's own model.
	Model        ModelList `yaml:"model,omitempty"    json:"model,omitempty"`
	ModelBalance string    `yaml:"model_balance,omitempty" json:"model_balance,omitempty"`
	// Precompile asks for a prompt or project task's prompt to be compiled
	// into a script that runs without the model, falling back to the model
	// when the script fails; the task keeps its prompt. See
	// PrecompilesBesidePrompt for which tasks support it.
	Precompile *bool `yaml:"precompile,omitempty" json:"precompile,omitempty"`
	// Compiled is the task's compiled Lua script, empty when its
	// prompt did not pass the determinism gate, and CompiledKey identifies
	// the prompt, project and tool set it was compiled from, so a change to
	// any of them recompiles it.
	Compiled    string `yaml:"compiled,omitempty"     json:"compiled,omitempty"`
	CompiledKey string `yaml:"compiled_key,omitempty" json:"compiled_key,omitempty"`
	// ScriptVerified is set once the compiled script has completed a run,
	// ScriptFailures counts its consecutive failed runs since, and
	// ScriptLastError is the last failure's short cause. They are for
	// display only: a failing script stays compiled and precompile stays
	// on, each failed run falling back to the model. A successful run or a
	// recompile resets them.
	ScriptVerified  bool   `yaml:"script_verified,omitempty"   json:"script_verified,omitempty"`
	ScriptFailures  int    `yaml:"script_failures,omitempty"   json:"script_failures,omitempty"`
	ScriptLastError string `yaml:"script_last_error,omitempty" json:"script_last_error,omitempty"`
	// PrecompileNote is the note older versions left when they set a failing
	// compiled script aside or turned precompile off. Aviary no longer
	// writes it; MigrateAutoDisabledPrecompile restores those tasks and
	// clears it.
	PrecompileNote string `yaml:"precompile_note,omitempty" json:"-"`
	// Summary is a one-to-two-line plain-language summary of a prompt,
	// project or workflow task's prompt, generated by a model when the prompt
	// is saved or changed, and SummaryKey is TaskSummaryKey of the prompt it
	// summarizes. Load drops a summary whose key no longer matches its
	// prompt, so a stale one is never shown.
	Summary    string `yaml:"summary,omitempty"     json:"summary,omitempty"`
	SummaryKey string `yaml:"summary_key,omitempty" json:"summary_key,omitempty"`
	// IdleTimeout is how long a prompt run may go without any output before
	// it is stopped and marked failed, e.g. "30m". "0" disables it. Empty
	// uses DefaultTaskIdleTimeout.
	IdleTimeout string `yaml:"idle_timeout,omitempty" json:"idle_timeout,omitempty"`
	// NotifyOnFinish overrides whether a project task's finished runs notify:
	// "" (TaskNotifyInherit) follows the codeloop.scheduled_done event type,
	// TaskNotifyAlways notifies even with the type off, and TaskNotifyNever
	// stays quiet even with it on. Failed runs notify as codeloop.failed
	// either way (#1720).
	NotifyOnFinish string `yaml:"notify_on_finish,omitempty" json:"notify_on_finish,omitempty"`
	// FromFile is set when the task was loaded from a markdown file rather than
	// defined inline in aviary.yaml. It is intentionally excluded from YAML
	// serialization so it never gets written back to the config file.
	FromFile bool `yaml:"-" json:"from_file,omitempty"`
}

// The values of TaskConfig.NotifyOnFinish.
const (
	TaskNotifyInherit = ""
	TaskNotifyAlways  = "always"
	TaskNotifyNever   = "never"
)

// TriggerMessage is the trigger of a workflow: a task that runs when a
// matching message arrives on one of its agent's channels.
const TriggerMessage = "message"

// IsWorkflow reports whether t is a workflow, triggered by channel messages
// instead of a schedule or file watch.
func (t TaskConfig) IsWorkflow() bool {
	return strings.EqualFold(strings.TrimSpace(t.Trigger), TriggerMessage)
}

// PrecompilesBesidePrompt reports whether t can be precompiled: whether its
// prompt can be compiled into a script stored beside it, in Compiled, which
// runs in place of the model and falls back to it when the script fails.
// Prompt tasks, scheduled or workflows, and project tasks can; a script task
// already runs its own Lua script, so it has no prompt to compile. It is the
// one rule the validator, the scheduler and compiler, the task tools and the
// editors share.
func (t TaskConfig) PrecompilesBesidePrompt() bool {
	switch strings.ToLower(strings.TrimSpace(t.Type)) {
	case "", "prompt", "project":
		return true
	}
	return false
}

// UnmarshalYAML reads a task, accepting the old "run_agent" and "cli" keys
// (see LegacyTaskModel) for Model. Saving the task writes it back as model.
func (t *TaskConfig) UnmarshalYAML(value *yaml.Node) error {
	type plain TaskConfig
	var legacy struct {
		RunAgent string `yaml:"run_agent"`
		CLI      string `yaml:"cli"`
	}
	if err := value.Decode((*plain)(t)); err != nil {
		return err
	}
	if err := value.Decode(&legacy); err != nil {
		return err
	}
	if t.Model.Empty() {
		t.Model = Models(LegacyTaskModel(legacy.RunAgent, legacy.CLI))
	}
	return nil
}

// LegacyTaskModel returns the model override a project task stored under one
// of its old keys holds: run_agent, or cli before #501, whichever is set
// first. Both held a CLI provider's model spec. One naming a model ("claude/opus") is
// already that CLI's model; a bare CLI ("codex") is the model cli/codex, as
// an agent's model names it.
func LegacyTaskModel(specs ...string) string {
	for _, spec := range specs {
		if spec = strings.TrimSpace(spec); spec != "" {
			if strings.Contains(spec, "/") {
				return spec
			}
			return cliagent.ModelPrefix + spec
		}
	}
	return ""
}

// ModelsConfig holds model provider configuration and defaults.
type ModelsConfig struct {
	Providers map[string]ProviderConfig `yaml:"providers,omitempty" json:"providers,omitempty"`
	Defaults  *ModelDefaults            `yaml:"defaults,omitempty"  json:"defaults,omitempty"`
	// CLIDefinitions overrides built-in CLI definitions field by field
	// and adds new ones, keyed by agent name. A null field drops it.
	// Providers reached through a CLI are like any other, so Code Loop reads
	// them from here rather than owning a registry of its own.
	CLIDefinitions map[string]any `yaml:"cli_definitions,omitempty" json:"cli_definitions,omitempty"`
}

// ProviderConfig holds auth for a model provider.
type ProviderConfig struct {
	Auth    string `yaml:"auth,omitempty" json:"auth,omitempty"`
	BaseURI string `yaml:"base_uri,omitempty" json:"base_uri,omitempty"`
}

// ProviderOptions returns the options models.providers sets for provider, and
// whether it has an entry there. Every llm.Factory is built with it.
func (c *Config) ProviderOptions(provider string) (llm.ProviderOptions, bool) {
	if c == nil {
		return llm.ProviderOptions{}, false
	}
	pc, ok := c.Models.Providers[strings.TrimSpace(provider)]
	return llm.ProviderOptions{Auth: pc.Auth, BaseURI: pc.BaseURI}, ok
}

// ModelDefaults holds default model settings.
type ModelDefaults struct {
	Model        ModelList `yaml:"model,omitempty"     json:"model,omitempty"`
	ModelBalance string    `yaml:"model_balance,omitempty" json:"model_balance,omitempty"`
	Fallbacks    []string  `yaml:"fallbacks,omitempty" json:"fallbacks,omitempty"`
}

// BrowserConfig holds browser control settings.
type BrowserConfig struct {
	Binary  string `yaml:"binary,omitempty"            json:"binary,omitempty"`
	CDPPort int    `yaml:"cdp_port,omitempty"          json:"cdp_port,omitempty"`
	// ProfileDir is the Chrome user data directory path.
	// Defaults to <OS config dir>/aviary/browser if unset.
	ProfileDir string `yaml:"profile_directory,omitempty" json:"profile_directory,omitempty"`
	Headless   bool   `yaml:"headless,omitempty"          json:"headless,omitempty"`
	ReuseTabs  *bool  `yaml:"reuse_tabs,omitempty"        json:"reuse_tabs,omitempty"`
}

// TranscriptionConfig configures speech-to-text for voice messages.
type TranscriptionConfig struct {
	// Enabled turns transcription on; it defaults to true when unset. When
	// off, voice messages reach the agent as plain file attachments.
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// Engine is the transcription engine; only "local" (whisper.cpp) is
	// supported, and it is the default.
	Engine string `yaml:"engine,omitempty" json:"engine,omitempty"`
	// Model is a whisper.cpp model name such as "base.en", or a path to a
	// ggml model file. Defaults to "base.en".
	Model string `yaml:"model,omitempty" json:"model,omitempty"`
	// Language is "auto" or an ISO 639-1 code such as "en". Defaults to "auto".
	Language string `yaml:"language,omitempty" json:"language,omitempty"`
}

// SearchConfig holds search backend settings.
type SearchConfig struct {
	Web WebSearchConfig `yaml:"web,omitempty" json:"web,omitempty"`
}

// WebSearchConfig holds web search provider credentials.
type WebSearchConfig struct {
	BraveAPIKey string `yaml:"brave_api_key,omitempty" json:"brave_api_key,omitempty"`
}

// SchedulerConfig holds scheduler settings.
type SchedulerConfig struct {
	Concurrency     any   `yaml:"concurrency,omitempty"      json:"concurrency,omitempty"` // "auto" or a number
	PrecomputeTasks *bool `yaml:"precompute_tasks,omitempty" json:"precompute_tasks,omitempty"`
}

// UnmarshalJSON decodes SchedulerConfig, turning a whole-number concurrency
// into an int. encoding/json decodes numbers in an any field as float64,
// which validation rejects and which would not round-trip to YAML as an
// integer.
func (s *SchedulerConfig) UnmarshalJSON(b []byte) error {
	type plain SchedulerConfig
	var decoded plain
	if err := json.Unmarshal(b, &decoded); err != nil {
		return err
	}
	if f, ok := decoded.Concurrency.(float64); ok && f == math.Trunc(f) && math.Abs(f) <= math.MaxInt32 {
		decoded.Concurrency = int(f)
	}
	*s = SchedulerConfig(decoded)
	return nil
}

// Workers returns the configured task worker count, or 0 for "auto": unset,
// "auto", or a value that is not a positive whole number.
func (s SchedulerConfig) Workers() int {
	switch val := s.Concurrency.(type) {
	case int:
		return max(val, 0)
	case int64:
		return int(max(val, 0))
	case float64:
		if val >= 1 && val == float64(int(val)) {
			return int(val)
		}
	}
	return 0
}

// DefaultCDPPort is the default Chrome DevTools Protocol port used when not set in config.
const DefaultCDPPort = 9222

// Default returns a Config populated with sensible defaults.
// Only fields that must be explicitly written to YAML are set here.
// Other defaults (CDPPort, Concurrency) live in the consuming code so that
// unset fields remain absent from the YAML file.
func Default() Config {
	return Config{
		Server: ServerConfig{
			Port: DefaultServerPort,
		},
	}
}

// DefaultFailedTaskTimeout is used when failed_task_timeout is not set in config.
const DefaultFailedTaskTimeout = 6 * time.Hour

// EffectiveFailedTaskTimeout returns the parsed duration for FailedTaskTimeout,
// falling back to DefaultFailedTaskTimeout if unset or invalid.
func (s ServerConfig) EffectiveFailedTaskTimeout() time.Duration {
	if s.FailedTaskTimeout == "" {
		return DefaultFailedTaskTimeout
	}
	d, err := time.ParseDuration(s.FailedTaskTimeout)
	if err != nil || d <= 0 {
		return DefaultFailedTaskTimeout
	}
	return d
}

// DefaultTaskIdleTimeout is how long a task run may go without output when
// its idle_timeout is not set.
const DefaultTaskIdleTimeout = 15 * time.Minute

// EffectiveIdleTimeout returns the parsed IdleTimeout: zero when disabled,
// DefaultTaskIdleTimeout when unset or invalid.
func (t TaskConfig) EffectiveIdleTimeout() time.Duration {
	v := strings.TrimSpace(t.IdleTimeout)
	if v == "" {
		return DefaultTaskIdleTimeout
	}
	if v == "0" {
		return 0
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return DefaultTaskIdleTimeout
	}
	return d
}

// EffectiveRestartCallGrace returns the parsed RestartCallGrace, or 0 (the
// restart gate's default) when unset or invalid.
func (s ServerConfig) EffectiveRestartCallGrace() time.Duration {
	return positiveDuration(s.RestartCallGrace)
}

// EffectiveRestartCallMaxWait returns the parsed RestartCallMaxWait, or 0 (the
// restart gate's default) when unset or invalid.
func (s ServerConfig) EffectiveRestartCallMaxWait() time.Duration {
	return positiveDuration(s.RestartCallMaxWait)
}

func positiveDuration(v string) time.Duration {
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

// EffectiveServerExternalAccess returns whether the server should bind to
// 0.0.0.0 instead of localhost. Resolution order is:
// 1. AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS environment variable
// 2. server.external_access from aviary.yaml
// 3. default false
func EffectiveServerExternalAccess(s ServerConfig) bool {
	if raw := strings.TrimSpace(os.Getenv("AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			return parsed
		}
	}
	return s.ExternalAccess
}

// EffectiveServerNoTLS returns whether the server serves plain HTTP.
// AVIARY_CONFIG_SERVER_NO_TLS overrides server.no_tls from aviary.yaml.
func EffectiveServerNoTLS(s ServerConfig) bool {
	if raw := strings.TrimSpace(os.Getenv("AVIARY_CONFIG_SERVER_NO_TLS")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			return parsed
		}
	}
	return s.NoTLS
}

// DefaultServerPort is the port the server listens on when server.port is unset.
const DefaultServerPort = 16677

// EffectiveServerPort returns the port the server listens on.
func EffectiveServerPort(s ServerConfig) int {
	if s.Port > 0 {
		return s.Port
	}
	return DefaultServerPort
}

// ServerURL returns the base URL local clients use to reach the server:
// https://localhost:<port>, or http:// when the server serves plain HTTP.
// Every internal client of the local server resolves its URL here, so none
// of them talks plain HTTP to the TLS listener or TLS to a plain one.
func ServerURL(s ServerConfig) string {
	scheme := "https"
	if EffectiveServerNoTLS(s) {
		scheme = "http"
	}
	return fmt.Sprintf("%s://localhost:%d", scheme, EffectiveServerPort(s))
}

// EffectiveServerTLS returns the server's TLS settings.
// AVIARY_CONFIG_SERVER_TLS_CERT and AVIARY_CONFIG_SERVER_TLS_KEY override
// server.tls.cert and server.tls.key, and AVIARY_CONFIG_SERVER_TLS_SANS, a
// comma-separated list, overrides server.tls.sans.
// AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS overrides server.tls.no_host_sans;
// a non-boolean value is ignored here and reported by ServerTLSIssues.
// A leading ~ in the cert and key paths stands for the user's home directory.
func EffectiveServerTLS(s ServerConfig) TLSConfig {
	var t TLSConfig
	if s.TLS != nil {
		t = *s.TLS
		t.SANs = slices.Clone(s.TLS.SANs)
	}
	if v := strings.TrimSpace(os.Getenv("AVIARY_CONFIG_SERVER_TLS_CERT")); v != "" {
		t.Cert = v
	}
	if v := strings.TrimSpace(os.Getenv("AVIARY_CONFIG_SERVER_TLS_KEY")); v != "" {
		t.Key = v
	}
	if sans, ok := envTLSSANs(); ok {
		t.SANs = sans
	}
	if raw := strings.TrimSpace(os.Getenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			t.NoHostSANs = parsed
		}
	}
	t.Cert = ExpandHomePath(t.Cert)
	t.Key = ExpandHomePath(t.Key)
	return t
}

// ExpandHomePath replaces a leading ~ or ~/ in path with the user's home
// directory. Other paths, and paths whose home directory cannot be found,
// are returned unchanged.
func ExpandHomePath(path string) string {
	rest, ok := strings.CutPrefix(path, "~")
	if !ok || (rest != "" && rest[0] != '/' && rest[0] != filepath.Separator) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	return filepath.Join(home, filepath.FromSlash(rest))
}

// EffectiveAgentModel returns the runtime model for an agent, preferring the
// agent-specific value and falling back to models.defaults.model. For a list
// of primaries it is the first, the model single-model uses such as one-off
// summaries run on; EffectiveAgentModels returns the whole list.
func EffectiveAgentModel(agent AgentConfig, models ModelsConfig) string {
	list, _ := EffectiveAgentModels(agent, models)
	return list.Primary()
}

// EffectiveAgentModels returns an agent's primary models and how they are
// balanced, preferring the agent-specific value and falling back to
// models.defaults.
func EffectiveAgentModels(agent AgentConfig, models ModelsConfig) (ModelList, string) {
	if list := agent.Model.Normalized(nil); len(list) > 0 {
		return list, EffectiveModelBalance(agent.ModelBalance)
	}
	if models.Defaults == nil {
		return nil, ModelBalanceRoundRobin
	}
	return models.Defaults.Model.Normalized(nil), EffectiveModelBalance(models.Defaults.ModelBalance)
}

// EffectiveAgentFallbacks returns the runtime fallback list for an agent,
// preferring the agent-specific list and otherwise using models.defaults.fallbacks.
func EffectiveAgentFallbacks(agent AgentConfig, models ModelsConfig) []string {
	if len(agent.Fallbacks) > 0 {
		out := make([]string, len(agent.Fallbacks))
		copy(out, agent.Fallbacks)
		return out
	}
	if models.Defaults == nil || len(models.Defaults.Fallbacks) == 0 {
		return nil
	}
	out := make([]string, len(models.Defaults.Fallbacks))
	copy(out, models.Defaults.Fallbacks)
	return out
}

// EffectivePrecomputeTasks returns whether prompt tasks should be precompiled
// before scheduling. The default is true when the setting is unset.
func EffectivePrecomputeTasks(s SchedulerConfig) bool {
	return BoolOr(s.PrecomputeTasks, true)
}

// EffectiveBrowserReuseTabs returns whether browser_open should reuse an
// existing tab whose URL exactly matches the requested URL.
// Defaults to true when unset.
func EffectiveBrowserReuseTabs(b BrowserConfig) bool {
	return BoolOr(b.ReuseTabs, true)
}

// EffectiveServerAutoUpdate reports whether new releases install
// automatically. Defaults to true when unset.
func EffectiveServerAutoUpdate(cfg *Config) bool {
	if cfg == nil {
		return true
	}
	return BoolOr(cfg.Server.AutoUpdate, true)
}

// EffectiveCodingSkillsAutoUpdate reports whether outdated skills Aviary ships
// are reinstalled automatically. Defaults to true when unset.
func EffectiveCodingSkillsAutoUpdate(cfg *Config) bool {
	if cfg == nil || cfg.CodingSkills == nil {
		return true
	}
	return BoolOr(cfg.CodingSkills.AutoUpdate, true)
}

// EffectiveCodingSkillsInstallNewCLIs reports whether the skills Aviary ships
// are installed for CLIs found later. Defaults to true when unset.
func EffectiveCodingSkillsInstallNewCLIs(cfg *Config) bool {
	if cfg == nil || cfg.CodingSkills == nil {
		return true
	}
	return BoolOr(cfg.CodingSkills.InstallNewCLIs, true)
}

// normalize strips zero/empty fields that would produce noisy YAML output.
// It is called automatically by Save.
func normalize(cfg *Config) {
	// Nil out TLS block if no cert/key are configured.
	if cfg.Server.TLS != nil && cfg.Server.TLS.Cert == "" && cfg.Server.TLS.Key == "" && len(cfg.Server.TLS.SANs) == 0 && !cfg.Server.TLS.NoHostSANs {
		cfg.Server.TLS = nil
	}
	// Nil out empty slices/maps so they are omitted from YAML.
	if len(cfg.Agents) == 0 {
		cfg.Agents = nil
	}
	if len(cfg.Models.Providers) == 0 {
		cfg.Models.Providers = nil
	}
	if BoolOr(cfg.Server.AutoUpdate, true) {
		cfg.Server.AutoUpdate = nil
	}
	if EffectiveBrowserReuseTabs(cfg.Browser) {
		cfg.Browser.ReuseTabs = nil
	}
	if cfg.Search.Web.BraveAPIKey == "" {
		cfg.Search.Web = WebSearchConfig{}
	}
	if len(cfg.Skills) == 0 {
		cfg.Skills = nil
	}
	if cs := cfg.CodingSkills; cs != nil {
		if BoolOr(cs.AutoUpdate, true) {
			cs.AutoUpdate = nil
		}
		if BoolOr(cs.InstallNewCLIs, true) {
			cs.InstallNewCLIs = nil
		}
		if cs.AutoUpdate == nil && cs.InstallNewCLIs == nil {
			cfg.CodingSkills = nil
		}
	}
	if cfg.Models.Defaults != nil && cfg.Models.Defaults.Model.Empty() && cfg.Models.Defaults.ModelBalance == "" && len(cfg.Models.Defaults.Fallbacks) == 0 {
		cfg.Models.Defaults = nil
	}
	for name, sk := range cfg.Skills {
		if len(sk.Settings) == 0 {
			sk.Settings = nil
		}
		if !sk.Enabled && len(sk.Settings) == 0 {
			delete(cfg.Skills, name)
			continue
		}
		cfg.Skills[name] = sk
	}
	if len(cfg.Skills) == 0 {
		cfg.Skills = nil
	}
	for i := range cfg.Agents {
		if cfg.Agents[i].Permissions != nil {
			preset := EffectivePermissionsPreset(cfg.Agents[i].Permissions)
			if preset == PermissionsPresetStandard {
				cfg.Agents[i].Permissions.Preset = ""
			}
			cfg.Agents[i].Permissions.Tools = ClampToolNamesForPreset(preset, cfg.Agents[i].Permissions.Tools)
			cfg.Agents[i].Permissions.DisabledTools = ClampToolNamesForPreset(preset, cfg.Agents[i].Permissions.DisabledTools)
		}
		if len(cfg.Agents[i].Channels) == 0 {
			cfg.Agents[i].Channels = nil
		}
		for j := range cfg.Agents[i].Channels {
			ch := &cfg.Agents[i].Channels[j]
			preset := EffectivePermissionsPreset(cfg.Agents[i].Permissions)
			if len(ch.Fallbacks) == 0 {
				ch.Fallbacks = nil
			}
			ch.DisabledTools = ClampToolNamesForPreset(preset, ch.DisabledTools)
			if len(ch.DisabledTools) == 0 {
				ch.DisabledTools = nil
			}
			if len(ch.AllowFrom) == 0 {
				ch.AllowFrom = nil
			}
			for k := range ch.AllowFrom {
				if len(ch.AllowFrom[k].Fallbacks) == 0 {
					ch.AllowFrom[k].Fallbacks = nil
				}
				if len(ch.AllowFrom[k].MentionPrefixes) == 0 {
					ch.AllowFrom[k].MentionPrefixes = nil
				}
				if restrict := ch.AllowFrom[k].RestrictTools; restrict != nil {
					// An empty restriction means "no tools", so clamping
					// keeps it set instead of dropping it to nil, which
					// would hand the entry's senders every tool.
					ch.AllowFrom[k].RestrictTools = append(ToolRestriction{}, ClampToolNamesForPreset(preset, restrict)...)
				}
			}
		}
		if len(cfg.Agents[i].Tasks) == 0 {
			cfg.Agents[i].Tasks = nil
		}
		if len(cfg.Agents[i].Fallbacks) == 0 {
			cfg.Agents[i].Fallbacks = nil
		}
		if cfg.Agents[i].Permissions != nil && len(cfg.Agents[i].Permissions.Tools) == 0 {
			cfg.Agents[i].Permissions.Tools = nil
		}
		if cfg.Agents[i].Permissions != nil && len(cfg.Agents[i].Permissions.DisabledTools) == 0 {
			cfg.Agents[i].Permissions.DisabledTools = nil
		}
		if cfg.Agents[i].Permissions != nil &&
			cfg.Agents[i].Permissions.Filesystem != nil &&
			len(cfg.Agents[i].Permissions.Filesystem.AllowedPaths) == 0 {
			cfg.Agents[i].Permissions.Filesystem = nil
		}
		if cfg.Agents[i].Permissions != nil &&
			cfg.Agents[i].Permissions.Exec != nil &&
			len(cfg.Agents[i].Permissions.Exec.AllowedCommands) == 0 {
			cfg.Agents[i].Permissions.Exec.AllowedCommands = nil
		}
		if cfg.Agents[i].Permissions != nil &&
			cfg.Agents[i].Permissions.Exec != nil &&
			len(cfg.Agents[i].Permissions.Exec.AllowedCommands) == 0 &&
			!cfg.Agents[i].Permissions.Exec.ShellInterpolate &&
			cfg.Agents[i].Permissions.Exec.Shell == "" {
			cfg.Agents[i].Permissions.Exec = nil
		}
		if cfg.Agents[i].Permissions != nil &&
			cfg.Agents[i].Permissions.Preset == "" &&
			!cfg.Agents[i].Permissions.CLIBuiltinTools &&
			len(cfg.Agents[i].Permissions.Tools) == 0 &&
			len(cfg.Agents[i].Permissions.DisabledTools) == 0 &&
			cfg.Agents[i].Permissions.Filesystem == nil &&
			cfg.Agents[i].Permissions.Exec == nil {
			cfg.Agents[i].Permissions = nil
		}
	}
	// Strip concurrency if it's the implicit default so it doesn't clutter the YAML.
	if s, ok := cfg.Scheduler.Concurrency.(string); ok && (s == "" || s == "auto") {
		cfg.Scheduler.Concurrency = nil
	}
	if EffectivePrecomputeTasks(cfg.Scheduler) {
		cfg.Scheduler.PrecomputeTasks = nil
	}
}

// customDefaultPath overrides DefaultPath; see SetDefaultPath.
var customDefaultPath atomic.Pointer[string]

// goTestConfigHome is the per-process config home DefaultPath uses under
// `go test`; tests replace it to reach the home-directory fallback.
var goTestConfigHome = testenv.GoTestConfigHome

// SetDefaultPath makes DefaultPath return path, so every load and save that
// names no file uses it. `aviary watch` points it at its temporary config.
// An empty path restores the automatic resolution.
func SetDefaultPath(path string) { customDefaultPath.Store(&path) }

// DefaultPath returns the default path to aviary.yaml.
func DefaultPath() string {
	if path := customDefaultPath.Load(); path != nil && *path != "" {
		return *path
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "aviary", "aviary.yaml")
	}
	if testHome := goTestConfigHome(); testHome != "" {
		return filepath.Join(testHome, "aviary", "aviary.yaml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "aviary", "aviary.yaml")
}

// BaseDir returns the Aviary config base directory.
// If AVIARY_CONFIG_BASE_DIR is set, it takes precedence. Otherwise it is the
// parent directory containing aviary.yaml.
func BaseDir() string {
	if base := os.Getenv("AVIARY_CONFIG_BASE_DIR"); base != "" {
		return base
	}
	// Prefer an existing config file if one is present. DefaultPath() still
	// points to aviary.yaml, but we also accept aviary.yml when looking up
	// the base config directory.
	def := DefaultPath()
	if _, err := os.Stat(def); err == nil {
		return filepath.Dir(def)
	}
	// Fallback: check for aviary.yml in the same directory.
	alt := filepath.Join(filepath.Dir(def), "aviary.yml")
	if _, err := os.Stat(alt); err == nil {
		return filepath.Dir(alt)
	}
	return filepath.Dir(def)
}

// Save writes cfg to path as YAML (creating parent directories as needed).
// If path is empty, DefaultPath() is used.
func Save(path string, cfg *Config) error {
	if path == "" {
		path = DefaultPath()
	}
	normalize(cfg)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	if err := backupConfigFile(path); err != nil {
		return err
	}
	var node yaml.Node
	if err := node.Encode(withoutFileTasks(cfg)); err != nil {
		return fmt.Errorf("building config yaml node: %w", err)
	}
	applyFoldedStyleToLongStrings(&node)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&node); err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("finalizing config yaml: %w", err)
	}
	data := buf.Bytes()
	if err := os.WriteFile(path, data, 0o640); err != nil {
		return fmt.Errorf("writing config %s: %w", path, err)
	}
	return nil
}

// withoutFileTasks returns cfg as it should be written to aviary.yaml: a
// shallow copy whose agents omit the tasks Load merged in from markdown
// files (FromFile). Those tasks live in their files, and writing them inline
// would leave a second, stale definition that outlives edits to or removal
// of the file. cfg itself is not modified.
func withoutFileTasks(cfg *Config) *Config {
	hasFileTasks := false
	for _, a := range cfg.Agents {
		if slices.ContainsFunc(a.Tasks, func(t TaskConfig) bool { return t.FromFile }) {
			hasFileTasks = true
			break
		}
	}
	if !hasFileTasks {
		return cfg
	}
	out := *cfg
	out.Agents = make([]AgentConfig, len(cfg.Agents))
	for i, a := range cfg.Agents {
		var tasks []TaskConfig
		for _, t := range a.Tasks {
			if !t.FromFile {
				tasks = append(tasks, t)
			}
		}
		a.Tasks = tasks
		out.Agents[i] = a
	}
	return &out
}

func applyFoldedStyleToLongStrings(node *yaml.Node) {
	applyFoldedStyle(node, false)
}

func applyFoldedStyle(node *yaml.Node, mappingKey bool) {
	if node == nil {
		return
	}
	if !mappingKey && node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		if strings.Contains(node.Value, "\n") {
			node.Style = yaml.LiteralStyle
		} else if len(node.Value) > 80 {
			node.Style = yaml.FoldedStyle
		}
	}
	if node.Kind == yaml.MappingNode {
		for i, child := range node.Content {
			applyFoldedStyle(child, i%2 == 0)
		}
		return
	}
	for _, child := range node.Content {
		applyFoldedStyle(child, false)
	}
}

func backupConfigFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reading existing config for backup: %w", err)
	}
	backupDir := filepath.Join(filepath.Dir(path), "backups")
	if err := os.MkdirAll(backupDir, 0o750); err != nil {
		return fmt.Errorf("creating backup dir: %w", err)
	}
	oldest := filepath.Join(backupDir, "aviary.yml.bak.5")
	if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing oldest backup: %w", err)
	}
	for i := 4; i >= 1; i-- {
		src := filepath.Join(backupDir, fmt.Sprintf("aviary.yml.bak.%d", i))
		dst := filepath.Join(backupDir, fmt.Sprintf("aviary.yml.bak.%d", i+1))
		if err := os.Rename(src, dst); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("rotating backup %d: %w", i, err)
		}
	}
	if err := os.WriteFile(filepath.Join(backupDir, "aviary.yml.bak.1"), data, 0o640); err != nil {
		return fmt.Errorf("writing config backup: %w", err)
	}
	return nil
}

// RestoreLatestBackup copies the newest rotating backup (aviary.yml.bak.1)
// back to the live config path.
func RestoreLatestBackup(path string) error {
	if path == "" {
		path = DefaultPath()
	}
	backupPath := filepath.Join(filepath.Dir(path), "backups", "aviary.yml.bak.1")
	data, err := os.ReadFile(backupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("latest config backup not found")
		}
		return fmt.Errorf("reading latest config backup: %w", err)
	}
	// The backup was read from beneath path's directory, so it exists.
	if err := os.WriteFile(path, data, 0o640); err != nil {
		return fmt.Errorf("restoring config from backup: %w", err)
	}
	return nil
}

// Load reads and parses the config file at path, then merges task definitions
// from each agent's tasks/ directory. If path is empty, DefaultPath() is used.
// Only fields present in the file are populated; unset fields remain zero so
// they are omitted from YAML on the next save. Consuming code applies its own
// runtime defaults (e.g. port 16677, CDP port 9222).
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultPath()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Try alternate filename aviary.yml in the same directory.
			alt := filepath.Join(filepath.Dir(path), "aviary.yml")
			data, err = os.ReadFile(alt)
			if err != nil {
				if os.IsNotExist(err) {
					return &Config{}, nil
				}
				return nil, fmt.Errorf("reading config %s: %w", alt, err)
			}
			// Use the alternate path for error messages further down.
			path = alt
		} else {
			return nil, fmt.Errorf("reading config %s: %w", path, err)
		}
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}
	cfg.unknownFields = UnknownFields(data)

	for i := range cfg.Agents {
		fileTasks, ftErr := LoadAgentTaskFiles(cfg.Agents[i])
		if ftErr != nil {
			slog.Warn("config: failed to load agent task files",
				"agent", cfg.Agents[i].Name, "err", ftErr)
			continue
		}
		if len(fileTasks) > 0 {
			cfg.Agents[i].Tasks = mergeTasksByName(cfg.Agents[i].Tasks, fileTasks)
		}
	}
	migrateChannelTargets(&cfg)
	dropStaleTaskSummaries(&cfg)

	return &cfg, nil
}
