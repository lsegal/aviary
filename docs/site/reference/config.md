# Configuration Reference

All configuration lives in `aviary.yaml`, located at `~/.config/aviary/aviary.yaml` by default. The path can be overridden with the `--config` flag.

## Top-Level Structure

```yaml
server:    { ... }
agents:    [ ... ]
models:    { ... }
browser:   { ... }
search:    { ... }
scheduler: { ... }
transcription: { ... }
skills:    { ... }
approval:  { ... }
projects:  { ... }
coding_skills: { ... }
chat:      { ... }
```

---

## server

Controls the HTTP server.

```yaml
server:
  port: 16677
  external_access: false
  no_tls: false
  disable_token_auth: false
  failed_task_timeout: "6h"
  tls:
    cert: /path/to/cert.pem
    key:  /path/to/key.pem
    sans:
      - aviary.lan
      - 192.168.1.50
    no_host_sans: false
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `port` | int | `16677` | Port the server listens on |
| `external_access` | bool | `false` | Bind to `0.0.0.0` instead of `127.0.0.1` |
| `no_tls` | bool | `false` | Disable TLS and serve plain HTTP |
| `disable_token_auth` | bool | `false` | Skip bearer-token checks on the HTTP, WebSocket, and MCP endpoints, so anyone who can reach the server can use it. Not recommended, especially with `external_access` on or `no_tls` set. The web UI skips its login prompt while this is on. Changing it restarts the service. |
| `failed_task_timeout` | string | `"6h"` | Maximum age of a pending checkpoint before the agent gives up. Accepts Go duration strings (`"30m"`, `"6h"`, `"24h"`). |
| `auto_update` | bool | `false` | Install new releases automatically as soon as they are available. Running jobs are checkpointed and resume after the restart. Dev builds in a git checkout fast-forward the checkout instead (see [Upgrades](/guide/operations#dev-checkouts)). |
| `restart_call_grace` | string | `"1m"` | How long a pending restart keeps admitting new MCP tool calls while it waits for in-flight ones. Go duration string. |
| `restart_call_max_wait` | string | `"5m"` | How long a restart waits for in-flight MCP tool calls before it proceeds anyway. Go duration string. |
| `tls.cert` | string | | Path to a PEM certificate to serve instead of the self-signed one. A leading `~` stands for your home directory. Set together with `tls.key`: setting only one of them, here or through env, is an error, and so is a file that cannot be read. Env override: `AVIARY_CONFIG_SERVER_TLS_CERT`. |
| `tls.key` | string | | Path to the PEM private key for `tls.cert`; a leading `~` stands for your home directory. Required when `tls.cert` is set. Env override: `AVIARY_CONFIG_SERVER_TLS_KEY`. |
| `tls.sans` | list of strings | `[]` | Extra hostnames and IP addresses the self-signed certificate covers, on top of `localhost`, `127.0.0.1`, `::1`, the hostname, and the LAN IPv4 addresses. Ignored when `tls.cert` and `tls.key` are set. Each entry must be an IP address (a bracketed IPv6 address such as `[::1]` is accepted without the brackets) or a DNS name, optionally with a leading `*.`; URLs, `host:port`, zone-scoped IPv6 addresses, and names with spaces are errors. See [SAN entries](/guide/operations#san-entries). Env override: `AVIARY_CONFIG_SERVER_TLS_SANS` (comma-separated). |
| `tls.no_host_sans` | bool | `false` | Leave the hostname and LAN addresses out of the self-signed certificate, for hosts such as containers whose own names clients never use. Env override: `AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS`. |

Environment variables override the config file, and TLS changes take effect after a server restart. `aviary cert` prints the certificate and key the server uses. See [TLS Certificates](/guide/operations#tls-certificates) for how the self-signed certificate is generated and trusted.

---

## agents

A list of agent definitions.

```yaml
agents:
  - name: assistant
    model: anthropic/claude-sonnet-4-6
    fallbacks:
      - openai/gpt-6.2-sol
    memory: shared
    memory_tokens: 4096
    compact_keep: 20
    working_dir: ~/workspace
    rules: |
      You are a helpful assistant.
    verbose: true
    permissions: { ... }
    channels: [ ... ]
    tasks: [ ... ]
    projects: { ... }
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | _(required)_ | Unique agent name. Also names the agent's data directory, `agents/<name>/`; see [Renaming an agent](/guide/control-panel#renaming-an-agent) for when a rename moves it. |
| `model` | string or list | | Model ID (e.g. `anthropic/claude-sonnet-4-6`), or a list of interchangeable primary models that prompts are balanced across by `model_balance`; an entry may be `{model, weight}`. See [Model lists](#model-lists). Falls back to `models.defaults.model`. |
| `model_balance` | string | `round_robin` | How a `model` list is balanced: `round_robin` or `random` |
| `fallbacks` | []string | | Ordered fallback model IDs, tried only once every primary model is unavailable |
| `memory` | string | | Memory pool: `"shared"`, `"private"`, or a named pool (e.g. `"team-memory"`) |
| `memory_tokens` | int | | Maximum tokens of memory content injected into each prompt |
| `compact_keep` | int | | Number of recent messages to retain during context compaction |
| `working_dir` | string | | Default working directory for file-path resolution. Supports `~` and environment variables. Defaults to the agent's data directory. |
| `rules` | string | | Inline markdown rules or a path to a file (e.g. `"./RULES.md"`) injected at the top of every system prompt. Paths are resolved relative to `working_dir`. |
| `verbose` | bool | `false` | Emit a brief status message before each tool call when responding via a channel |
| `projects` | object | | The GitHub [projects](#agents-projects) this agent owns |

### agents[].permissions

Restricts which tools an agent may use.

```yaml
permissions:
  preset: standard
  tools:
    - agent_run
    - file_read
  disabled_tools:
    - exec
  filesystem:
    allowed_paths:
      - "./workspace/**"
      - "!./workspace/private/**"
  exec:
    allowed_commands:
      - "git *"
      - "!git push *"
    shell_interpolate: false
    shell: /bin/bash
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `preset` | string | `"standard"` | Base tool surface: `"full"`, `"standard"`, or `"minimal"` |
| `tools` | []string | | Explicit tool allowlist. When non-empty, only the listed tools are offered. An empty or missing list means unrestricted: every tool the preset allows. |
| `disabled_tools` | []string | | Tools to remove from the available set regardless of preset |
| `filesystem.allowed_paths` | []string | | Ordered allow/deny glob rules for `file_*` tools. Rules use gitignore-style globbing; prefix with `!` to deny. On a case-insensitive filesystem, such as the macOS default, deny rules cover a path in any letter case. Relative paths resolve to the agent's data directory. |
| `exec.allowed_commands` | []string | | Ordered glob rules matched against the raw command string. Prefix with `!` to deny. An `exec` block with only `shell_interpolate` and/or `shell` and no `allowed_commands` passes validation with a warning and saves, but exec stays unavailable until a command is allowed. A fully empty `exec` block is an error. |
| `exec.shell_interpolate` | bool | `false` | Allow shell variable interpolation in commands |
| `cli_builtin_tools` | bool | `false` | For `cli/...` models, let the Claude Code or Codex CLI use its own shell, file-edit and web tools. Requires `preset: full`. |
| `exec.shell` | string | | Shell binary to use for command execution |

**Preset levels:**

| Preset | Blocked tool groups |
| --- | --- |
| `"standard"` _(default)_ | `auth`, `exec`, `file`, `server`. `agent_*`, browser, skills and the other groups stay available. |
| `"full"` | None: all tools available |
| `"minimal"` | `agent`, `auth`, `exec`, `file`, `server`, `browser`, `skills`, `usage`, `project`. Every other group, such as `session`, `memory`, `search` and `job`, stays available. |

A tool's group is the part of its name before the first `_` (`memory_search` is in `memory`), except that `ping`, `server_*`, `config_*` and `coding_skills_*` are in `server`, `web_*` is in `search`, `skills_list` and `skill_*` are in `skills`, and `exec_*` is in `exec`. The server and the web UI both read this table from `internal/config/permissions_presets.json`. See [Permission Presets](/guide/security-permissions#permission-presets).

**Path prefix shortcuts** for `allowed_paths`:

| Prefix | Resolves to |
| --- | --- |
| `./` or relative | Agent's data directory (`~/.config/aviary/agents/<name>/`) |
| `~/` | User home directory |
| Absolute path | Used as-is |

**Globs** in `allowed_paths`: `*` and `?` stay within one path segment, `**` spans directories, and `[abc]` matches one of the characters. To name a directory that has one of these characters in its name, put the character in brackets: `./app/[[]slug]/**` matches files under `app/[slug]`, while `./app/[slug]/**` matches `app/s`, `app/l` and so on. `[*]` and `[?]` work the same way. Only rules are patterns: the paths passed to the `file_*` tools, and the agent's `working_dir`, are always literal.

### agents[].channels

A list of messaging channel connections for this agent.

```yaml
channels:
  - type: slack
    id: workspace-bot
    url: xapp-...
    token: xoxb-...
    model: anthropic/claude-haiku-5-5
    react_to_emoji: true
    reply_to_replies: true
    send_read_receipts: true
    group_chat_history: 50
    disabled_tools:
      - exec
    allow_from:
      - from: "@alice"
        allowed_groups: "#alerts,#engineering"
        mention_prefixes:
          - "hey bot*"
        respond_to_mentions: true
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | string | _(required)_ | Channel type: `"slack"`, `"discord"`, or `"signal"` |
| `enabled` | bool | `true` | Whether this channel connection is active |
| `token` | string | | Bot token for the channel. For Slack this is the `xoxb-...` token. For Discord this is the bot token from the Discord Developer Portal. |
| `id` | string | | Aviary's configured channel/integration ID. The channel's own session is keyed by its type and `id`, and its session files are named after them, so two channels of the same type whose IDs differ only in letter case (`Alerts` and `alerts`) fail validation with `duplicate channel id`. |
| `name` | string | `id` | Display name in the **Channels** sidebar section, and the name delivery targets pick the channel by (`channel:<name>`). Unique per agent. |
| `deliver_to` | string | | The conversation the channel's own session sends to: a Slack or Discord channel ID, or a Signal number or group ID. Empty keeps deliveries in Aviary. |
| `url` | string | | Channel transport address. For Slack this is the App-Level token (`xapp-...`) used by Socket Mode. For Signal this is the `signal-cli` daemon address. Discord does not use `url`. |
| `model` | string | | Override model for all messages on this channel |
| `fallbacks` | []string | | Override fallbacks for all messages on this channel |
| `show_typing` | bool | `true` | Show a typing or progress indicator while processing on supported channels (Signal typing notifications and the Slack "is working" agent session indicator with its Stop control) |
| `separate_top_level_sessions` | bool | `false` | For Slack, start a distinct session for each top-level message thread instead of sharing one channel session |
| `react_to_emoji` | bool | `true` | Deliver emoji reactions on the agent's own messages to the agent as reaction events (Signal, Slack, Discord). Reactions are stored on the message either way |
| `reply_to_replies` | bool | `true` | Respond when someone replies to one of the agent's messages. On Discord and Signal, the agent's answer to any channel message is sent as a native reply to that message |
| `send_read_receipts` | bool | `true` | Signal only. Send read receipts for messages the agent will act on. Slack and Discord ignore it, and the settings form shows it only for Signal channels |
| `group_chat_history` | int | `50` | Number of recent group chat messages retained as context. Set to `-1` to disable; `0` or unset uses the default. Values below `-1` are a config validation error, reported by `aviary config`, `config_save`, `aviary serve` and `aviary doctor`. |
| `disabled_tools` | []string | | Tools disabled for messages arriving on this channel |
| `allow_from` | []AllowFromEntry | | Sender and group filtering rules (see below) |

### Slack-specific Notes

- `id` is not a Slack workspace ID or channel ID. It is your Aviary integration name for that Slack connection.
- `url` must contain the Slack App-Level token (`xapp-...`) when `type: slack`.
- `token` must contain the Slack Bot token (`xoxb-...`) when `type: slack`.
- Slack apps using Events API and Socket Mode cannot send classic typing indicators, but `show_typing` marks the thread's Slack agent session as processing while Aviary is working, which also enables Slack's Stop control. See [Enable The Stop Control](/guide/channels#enable-the-stop-control).
- Slack replies inside an existing thread are treated as replies and do not require an `@bot` mention or configured mention prefix.
- Set `separate_top_level_sessions: true` to keep each new top-level Slack message and its thread replies in a separate session.
- `users:read` is required on the Slack bot token if you want Aviary to resolve Slack user names for name-based routing.
- Slack Event Subscriptions should include both message events and the `app_mention` event if you want the bot to answer `@bot` mentions in channels.
- For Slack, Aviary accepts either raw IDs or friendly names in many places:
  `@alice` for users, and `#alerts` for channels in the common case. Raw Slack IDs still work when needed.

### Discord-specific Notes

- Enable the **Message Content Intent** for the bot in the Discord Developer Portal.
- `token` must contain the Discord bot token when `type: discord`.
- `id` is Aviary's configured integration name for that Discord connection, not a Discord channel ID.
- `allow_from[].from` should contain Discord user IDs.
- `allow_from[].allowed_groups` should contain Discord channel IDs.

**allow_from entries:**

Each entry controls which senders and groups can trigger the agent.

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `from` | string | _(required)_ | Sender ID (phone number, user ID) or `"*"` for any sender |
| `enabled` | bool | `true` | Whether this entry is active |
| `allowed_groups` | string | | Comma-separated group/channel IDs or `"*"` for any group. When empty, only direct messages match. |
| `mention_prefixes` | []string | | Glob patterns matched against group message text. At least one must match (unless `respond_to_mentions` triggers). |
| `exclude_prefixes` | []string | | Glob patterns; messages matching any pattern are silently dropped, whatever the sender or entry order |
| `respond_to_mentions` | bool | `false` | Also forward group messages that directly @mention the bot |
| `mention_prefix_group_only` | bool | `true` | When `true`, prefix/mention filtering applies only to group messages; direct messages from allowed senders are always forwarded. |
| `restrict_tools` | []string | | Override the tool allowlist for messages matching this entry. Tools the permissions preset does not allow are dropped. When set, only the listed tools are available; an empty list (`restrict_tools: []`), including one left empty after that, allows no tools. Leave it out to use the agent's tools. |
| `model` | string | | Override model for messages matching this entry |
| `fallbacks` | []string | | Override fallbacks for messages matching this entry |

A plain string in `allow_from` is equivalent to `{ from: "<string>" }`.

### agents[].tasks

A list of scheduled, file-watch or message-triggered tasks for this agent. A task with `trigger: message` is a [workflow](/guide/workflows).

```yaml
tasks:
  - name: daily-summary
    schedule: "0 9 * * *"
    prompt: "Summarize what happened yesterday and post to Slack."
    target: channel:Alerts

  - name: process-new-files
    watch: "./inbox/*.csv"
    type: script
    script: |
      local files = aviary.changed_files()
      for _, f in ipairs(files) do
        aviary.run_agent("processor", "Process file: " .. f)
      end
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | _(required)_ | Unique task name within this agent |
| `enabled` | bool | `true` | Whether this task is active |
| `type` | string | `"prompt"` | Task type: `"prompt"` or `"script"` |
| `schedule` | string | | Cron expression for time-based scheduling. Supports standard 5-field cron and shortcuts like `@hourly`, `@daily`, `@weekly`. |
| `start_at` | string | | ISO 8601 datetime for the first run (e.g. `"2026-01-01T09:00:00Z"`) |
| `run_once` | bool | `false` | Run the task once then disable it |
| `watch` | string | | File glob pattern; the task runs when matching files change |
| `prompt` | string | | Prompt text sent to the agent (for `type: prompt`) |
| `script` | string | | Lua script executed directly (for `type: script`) |
| `target` | string | | Target session or output destination. Use `session:<name>` for a session or `channel:<name>` for one of the agent's channels, which delivers into that channel's session. Workflows may also use `reply`, which answers in the conversation that triggered the run. |
| `trigger` | string | | `once`, `interval`, `daily`, `weekly` or `cron` for a schedule, or `message` for a workflow |
| `channel` | string | | Workflows: the agent's channel, by name or ID, whose messages run it |
| `entry` | string | | Workflows: the conversation on the channel to watch; empty watches every conversation |
| `match` | string | | Workflows: case-insensitive wildcard (`*`, `?`) the whole message must match; empty matches every message |
| `model` | string or list | | Project tasks and workflows: a model override for the task's runs, or a list balanced per run by `model_balance` |
| `model_balance` | string | `round_robin` | How a `model` list is balanced: `round_robin` or `random` |
| `overlap` | string | `queue` | What a fire or matching message does while an earlier run is still queued or running: `queue` another run or `skip` it. Any other value is a validation error (`invalid overlap "bogus"; must be "queue" or "skip"`), reported by `aviary doctor` and refused by `task_schedule` and `task_update` |

A [workflow](/guide/workflows) is a task with `trigger: message`. It takes `channel`, `entry` and `match` instead of a schedule, and its `target` may be `reply`:

```yaml
tasks:
  - name: be-nice
    trigger: message
    channel: Family Signal  # the agent's channel, by name or ID
    entry: ""               # one conversation on it; empty watches every conversation
    match: "*"              # case-insensitive wildcard; empty matches every message
    target: reply           # silent (empty), reply, session:<name>, channel:<name>, codeloop:<owner/repo>#<number>, notify or notify?failures
    overlap: queue          # queue (default) or skip a match while a run is active
    precompile: true        # run a compiled script, falling back to the model
    prompt: |
      If this message is positive, reply with one short, warm sentence.
      Otherwise call task_no_reply with a short reason.
```

The related MCP tools are [`workflow_entries`](/reference/mcp/browser-and-channels#workflow-entries), [`workflow_preview`](/reference/mcp/browser-and-channels#workflow-preview) and [`task_no_reply`](/reference/mcp/tasks-and-jobs#task-no-reply).

### agents[].projects

The [projects](/guide/projects) this agent owns. A project belongs to exactly one agent: it is listed under that agent, its jobs run on that agent's model and fallbacks unless the project sets its own `model`, and the list is managed on the agent's tab in **Code Loop Settings** (`/projects/settings?agent=<agent>`). Each `target` must be `OWNER/REPO` or a GitHub repository, project or discussions URL; anything else is a validation error. Targets are compared however each is spelled (`acme/one`, `https://github.com/acme/one` and `ACME/ONE/` are one project), so listing the same project twice under one agent, or under two agents, is a validation error. The settings every project runs under are the shared top-level [`projects`](#projects) section, not the agent's.

```yaml
agents:
  - name: coder
    model: cli/claude/opus
    fallbacks: [cli/codex/gpt-6.1-terra:high]
    projects:
      - target: owner/repo
        filter: ["label:bug -label:wip"]   # this project only
      - target: https://github.com/orgs/acme/projects/3
        reports:                   # off unless set
          agent: assistant
          targets: [slack:main:C0123456789]
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `[].target` | string | | `owner/repo`, a repository URL, a Project board, or a Discussions board. The agent's model and fallbacks are its jobs' provider and model defaults, in fallback order: a `<cli>/<model>` (or `cli/<cli>/<model>`) model runs jobs on that CLI provider; any other model runs them on the agent itself |
| `[].filter` | string[] | the shared `projects.filter` | This project's own [issue filter](/guide/projects#issue-filter), replacing the shared `filter` (and `all_issues`) for it alone. Changing it applies to the running engine in place |
| `[].finished_ttl` | duration | the shared `projects.finished_ttl` | How long this project's done and failed jobs are kept in the [job history](/guide/projects#job-history), overriding the shared value; `inherit` or unset follows it. The same format and limits as the shared value: no negative day or week counts, and at most `106751d` or `15250w` |
| `[].concurrency` | int | the shared `projects.concurrency` | Caps how many of this project's jobs run at once, under the shared `projects.concurrency`, which stays the ceiling across all projects (a value above it acts as it). Fix, merge (`gh-safe-merge`), discuss (`gh-discuss`) and scheduled-task runs all count toward it. At least `1`; unset uses only the shared limit ([Per-project concurrency](/guide/projects#per-project-concurrency)) |
| `[].reserve` | int | none | Keeps this many of the shared `projects.concurrency` slots for this project alone: other projects never take them, even while it is idle. At least `1` and at most the project's own `concurrency`; every project's `reserve` together must fit under `projects.concurrency` ([Reserved slots](/guide/projects#reserved-slots)) |
| `[].model` | string or list | the shared `projects.model`, else the agent's model | This project's own job model, or a list of primaries new jobs are balanced across ([Several primary models](/guide/projects#several-primary-models)), a CLI provider model such as `codex/gpt-5`, overriding the shared `projects.model` and the agent's model for all of its jobs ([Per-project job models](/guide/projects#per-project-job-models)). The CLI must be installed. Unset inherits |
| `[].fallbacks` | string[] | | This project's own fallback models, tried in order when `model`'s quota runs out; only with `model` set |
| `[].model_balance` | string | `round_robin` | How this project's `model`, `merge_model`, `discuss_model` and `unblock_model` lists are balanced: `round_robin` or `random` |
| `[].merge_model` | string or list | `[].model`, as inherited | The model of this project's merge (`gh-safe-merge`) jobs only, a CLI provider model ([Per-skill models](/guide/projects#per-skill-models)). Unset inherits the project's job models |
| `[].merge_fallbacks` | string[] | | Fallback models of this project's merge jobs; only with `merge_model` set |
| `[].discuss_model` | string or list | `[].model`, as inherited | The model of this project's discuss (`gh-discuss`) jobs only, a CLI provider model. Unset inherits the project's job models |
| `[].discuss_fallbacks` | string[] | | Fallback models of this project's discuss jobs; only with `discuss_model` set |
| `[].unblock_model` | string or list | the shared `projects.unblock_agent` and `projects.unblock_model` | The CLI provider model, such as `claude/opus`, of the stuck-job watchdog's call for this project's jobs |
| `[].mode` | string | the shared `projects.mode` | This project's own [mode](/guide/projects#manual-mode), `watch` or `manual`, overriding the shared `mode` for it alone. Leave it out to follow the shared mode. Changing it applies to the running engine in place |
| `[].reports.agent` | string | | Aviary agent whose channels deliver this project's [reports](/guide/projects#reports); reports are off unless `agent` and `targets` are set |
| `[].reports.targets` | string[] | | Where reports go, in a scheduled task's target form: `channel:<name>` (one of the reports agent's channels) or `session:<name>` |
| `[].reports.events` | string[] | all | Events to report: `merged`, `failed`, `waiting` |

---

## models

Provider credentials, default model settings, and the providers reached through a CLI.

```yaml
models:
  providers:
    anthropic:
      auth: auth:anthropic:default
    openai:
      auth: auth:openai:default
    google:
      auth: auth:gemini:default
    github-copilot:
      auth: auth:github-copilot:default
    meta:
      auth: auth:meta:default
    ollama:
      base_uri: http://gpu-box.local:11434
  defaults:
    model: anthropic/claude-sonnet-4-6
    fallbacks:
      - openai/gpt-6.2-sol
  cli_definitions:
    claude:
      binary: /opt/claude/bin/claude
```

| Field | Type | Description |
| --- | --- | --- |
| `providers.<name>.auth` | string | Credential reference in the form `auth:<key>` (see `aviary auth set`) |
| `providers.<name>.base_uri` | string | Endpoint override for the `meta`, `vllm` and `ollama` providers; other providers ignore it. Defaults: `meta` `https://api.meta.ai/v1`, `vllm` `http://127.0.0.1:8000`, `ollama` `http://127.0.0.1:11434`. For `vllm` and `ollama`, `/v1` is added when the URI has no path. Must be an absolute `http://` or `https://` URL with a host and, if it gives a port, a port from 1–65535; otherwise `config_validate` reports an ERROR at `models.providers.<name>.base_uri` and `config_save` refuses the config. Leave it unset for the provider default |
| `defaults.model` | string or list | Default model used by agents that do not specify one, or a list balanced per prompt |
| `defaults.model_balance` | string | How a `defaults.model` list is balanced: `round_robin` (default) or `random` |
| `defaults.fallbacks` | []string | Default fallback models used by agents that do not specify their own |
| `cli_definitions` | map | CLI definitions by agent name: field-by-field overrides of the built-ins (`codex`, `claude`, `gemini`, `muse`, `opencode`, `cline`, `agy`; `null` drops a field) and new CLIs. Settings → Providers & Authentication and Code Loop both read the CLIs from here; a `binary` override (a path, or a name looked up on `PATH`) is the executable the doctor reports and the one Code Loop jobs run. `wakeup` declares how a CLI signals a deferred turn; see [Deferred turns](/guide/projects#deferred-turns). The schema is in [CLI provider definitions](/reference/cli-definitions) |

**Supported providers:** `anthropic`, `openai`, `openai-codex`, `google`, `google-gemini`, `github-copilot`, `meta`, `vllm`, `ollama`

`google` uses a Gemini API key (`auth:gemini:default`); `google-gemini` and `openai-codex` use the OAuth logins from `aviary auth login gemini` and `aviary auth login openai`. Google sign-in (`google-gemini`) needs a Gemini Code Assist Enterprise account; Google refuses individual accounts, so with a personal account use `google` with a Gemini API key, or the `agy` CLI. `vllm` and `ollama` reach local OpenAI-compatible servers, with optional `auth`.

Provider settings live under `models.providers`; a top-level `providers:` block is not read. To use an Ollama server on another host:

```yaml
models:
  providers:
    ollama:
      base_uri: http://gpu-box.local:11434 # becomes http://gpu-box.local:11434/v1
  defaults:
    model: ollama/llama3.3
```

`meta` serves the Muse models (`meta/muse-spark-1.3` and the rest of the lineup) straight from Meta's Model API with an API key, so they work without the `muse` CLI installed. Store the key with `aviary auth set meta:default <your-api-key>`; `models.providers.meta.base_uri` overrides the default `https://api.meta.ai/v1`.

---

### Model lists

Every agent, `models.defaults`, project, scheduled task and Code Loop `model` setting takes one model or a list of interchangeable primary models (issue #2718):

```yaml
model: claude/opus
# or
model: [claude/opus, codex/gpt-6.1-terra]
# or, weighted
model:
  - claude/opus
  - { model: codex/gpt-5, weight: 2 }
model_balance: random   # round_robin (the default) or random
```

Each entry is validated as a single model is, with its index in errors (`agents[0].model[1]`). Work is spread across the primaries whose provider has quota: `round_robin` takes them in turn, each as many times in a row as its weight, and `random` draws them in proportion to their weights. The round-robin position is kept in Aviary's `state.json`, so it carries on after a restart. `fallbacks` keep their meaning and are tried only once every primary is out of quota or failing. Agent chats balance per prompt and scheduled tasks per run; Code Loop jobs are assigned a model when they start and keep it (see [Several primary models](/guide/projects#several-primary-models)). In tool arguments, `aviary configure` and the general settings, a list is written as models separated by commas, each optionally followed by `*<weight>`: `claude/opus,codex/gpt-5*2`.

## browser

Browser automation settings.

```yaml
browser:
  binary: /usr/bin/chromium
  cdp_port: 9222
  profile_directory: Default
  headless: false
  reuse_tabs: true
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `binary` | string | _(auto-detected)_ | Path to a Chrome or Chromium binary |
| `cdp_port` | int | `9222` | Chrome DevTools Protocol debugging port |
| `profile_directory` | string | `~/.config/aviary/browser` | Chrome user data directory |
| `headless` | bool | `false` | Run Chrome in headless mode |
| `reuse_tabs` | bool | `true` | Reuse an existing page tab in `browser_open` when the requested URL exactly matches the current URL |

---

## search

Web search backend settings.

```yaml
search:
  web:
    brave_api_key: BSA...
```

| Field | Type | Description |
| --- | --- | --- |
| `search.web.brave_api_key` | string | Brave Search API key for web search |

---

## scheduler

Task execution settings.

```yaml
scheduler:
  concurrency: auto
  precompute_tasks: true
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `concurrency` | int or `"auto"` | `"auto"` | Maximum concurrent task jobs. `"auto"` uses Go's `GOMAXPROCS` (the number of CPUs available to the process). A change applies when the config reloads: running jobs finish, and the new limit governs which queued jobs start. |
| `precompute_tasks` | bool | `true` | Pre-compile prompt tasks when they are scheduled, rather than at run time |

---

## transcription

Speech-to-text for channel voice messages and the chat composer's mic button. See [Voice Messages](../guide/voice.md).

```yaml
transcription:
  enabled: true
  engine: local
  model: base.en
  language: auto
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `enabled` | bool | `true` | Transcribe voice messages. When `false`, they reach the agent as plain file attachments and the mic button reports that transcription is off. |
| `engine` | string | `"local"` | Transcription engine. `local` runs whisper.cpp's `whisper-cli`. |
| `model` | string | `"base.en"` | whisper.cpp model name (`tiny`, `base`, `base.en`, `small`, `small.en`, `medium`, `large-v3`, …) or a path to a ggml model file. A value containing `/` or `\`, or ending in `.bin`, is a path: a leading `~` expands to your home directory, and a relative path is resolved against Aviary's data directory (`~/.config/aviary` by default), never the current working directory, so the CLI and the server always look at the same file. `aviary deps install` downloads named models. When unset, the `AVIARY_CONFIG_TRANSCRIPTION_MODEL` environment variable is used if set; the Docker image sets it to its bundled `base.en` model. |
| `language` | string | `"auto"` | Spoken language: `auto` to detect it, or an ISO 639-1 code such as `en`. |

---

## chat

Replies and reactions in every chat: the web chat, the Code Loop prompt chat, `aviary watch`'s prompt chat, and channels. Also editable in `aviary configure chat` and with [`aviary config`](./cli#aviary-config), such as `aviary config chat.ack_emoji ✅`.

```yaml
chat:
  ack_reactions: true
  ack_emoji: "👍"
  show_reactions: true
  show_reply_quotes: true
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `ack_reactions` | bool | `true` | Let agents react to a user's message to acknowledge it, instead of or as well as replying in text. When `false`, the agent's react tool refuses. |
| `ack_emoji` | string | `"👍"` | The emoji agents acknowledge with when they don't pick one. Must be a single emoji, such as `"✅"` or a ZWJ sequence; other text is rejected. |
| `show_reactions` | bool | `true` | Show emoji reactions under messages. |
| `show_reply_quotes` | bool | `true` | Show the quoted message above a reply. |

---

## skills

Enables and configures installed skill runtimes. Keys are skill names.

Installed disk skills are loaded from `~/.config/aviary/skills` and `~/.agents/skills`. Search for published skills with `npx skills find` or on [skills.sh](https://skills.sh/), then install one globally with a command like `npx skills add --global -a universal owner/skill-name`.

```yaml
skills:
  my-skill:
    enabled: true
    settings:
      api_url: https://example.com/api
      timeout: 30
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `<name>.enabled` | bool | `false` | Whether this skill is active |
| `<name>.settings` | map | | Skill-specific key/value settings passed to the skill runtime |

How skills are found and named:

- Every `SKILL.md` under either directory is a skill, at any depth below it. Frontmatter may use LF or CRLF line endings.
- Symlinked skill directories are followed, and so is a skills directory that is itself a symlink. A skill's path stays under the skills directory. Each resolved directory is read once, so symlink loops end.
- A skill's name is the `name:` in its `SKILL.md` frontmatter, falling back to the name of the directory holding it. The `skills.<name>` key must match that name.
- When names collide, `~/.config/aviary/skills` wins over `~/.agents/skills`, which wins over a built-in skill. Within one directory, the first path in alphabetical order wins. The winner gets a warning (`shadows <path>, which has the same name` or `overrides builtin <name>`), shown on `/system/skills` and logged once.
- A disk skill that overrides a built-in skill keeps the built-in's runtime tool and settings unless it has its own `aviary-skill.json`.
- A skill with invalid frontmatter or an invalid `aviary-skill.json` is listed under its folder name with an `error` (`invalid frontmatter: ...` or `invalid aviary-skill.json: ...`). It is never enabled and registers no tool; other skills are unaffected. The error shows on `/system/skills`, in `skills_list`, and once in the log as `skills: skill failed to load`.
- The [skills for providers](/guide/skills/) (`gh-*`) are skipped; see [`coding_skills`](#coding-skills).

---

## coding_skills

Controls how Aviary keeps the [skills for providers](/guide/skills/) (`gh-fix`, `gh-discuss`, `gh-create`, `gh-safe-merge`) installed and current. Both settings default to `true` and are only written when turned off.

The skills Aviary ships are not listed under `skills` and are not available to Aviary's own agents.

```yaml
coding_skills:
  auto_update: false
  install_new_clis: false
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `auto_update` | bool | `true` | At startup, reinstall any skill whose installed copy differs from the one this release was built with |
| `install_new_clis` | bool | `true` | Install the skills for providers found on the `PATH` later (checked every 15 minutes) |

---

## projects

The one set of [Code Loop](/guide/projects) settings, shared by every project of every agent and edited on **Code Loop Settings** (`/projects/settings`). One engine runs every agent's projects under them: `concurrency`, for example, is how many jobs run at once in total, across every agent's projects. The projects themselves are listed under the agents that own them; see [`agents[].projects`](#agents-projects).

Every field is optional and holds only a value that differs from its default. Changes apply to the running engine when the file changes. Changing a live setting (concurrency, allowed commenters, mode, no-merge, no-changelog, the watchdog, clone directories) updates it in place. Changing anything else restarts the engine, and running jobs are checkpointed and resume.

```yaml
projects:
  concurrency: 4
  no_merge: true
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `concurrency` | int | `3` | Jobs that run at once across every project. Can't be below every project's `reserve` together, whether set or left at the default; config validation and the **Jobs at once** field on **Code Loop Settings** both reject a lower value ([Reserved slots](/guide/projects#reserved-slots)) |
| `interval` | duration | `30s` | Time between GitHub polls |
| `delivery` | string | `poll` | `poll` or `webhook` (ngrok tunnel and repository webhooks) |
| `ready_state` | string | `Todo` or `Ready` | Project board status that marks an item ready |
| `filter` | string[] | `assignee:@me` | Issue search filter, for every project without its own `filter` |
| `all_issues` | bool | `false` | Drop the issue filter and pick up every open issue |
| `allowed_commenters` | string[] | the `gh` user | GitHub logins whose comments steer jobs |
| `mode` | string | `watch` | [Mode](/guide/projects#manual-mode) of every project without its own `mode`: `watch` searches for issues, `manual` never does. Changing it applies to the running engine in place |
| `finished_ttl` | duration | `2w` | How long done and failed jobs stay in the [job history](/guide/projects#job-history) before they expire, for every project without its own: a Go duration, or whole days (`14d`) or weeks (`2w`); `0` keeps them until cleared. Negative day or week counts are rejected, and so is a count over `106751d` or `15250w`, with `finished_ttl <value> is too long; use 0 to keep finished jobs until cleared` |
| `approval_mode` | string | `approval.mode` | Code Loop's [approval-mode](#approval) override for the CLI runs it launches: `read-only`, `auto`, or `full` |
| `yolo` | bool | `false` | The `full` approval mode, used when `approval_mode` is unset |
| `no_merge` | bool | `false` | Leave finished pull requests ready for a human to merge |
| `no_changelog` | bool | `false` | Skip changelog entries in `gh-fix` pull requests |
| `model`, `fallbacks` | string or list, string[] | the owning agent's | [Job model override](/guide/projects#job-model-override): CLI provider models, such as `claude/opus` or `claude:opus`, that every project's jobs run on in place of the owning agent's model and fallbacks. `model` may list [several primaries](/guide/projects#several-primary-models). Each CLI must be installed; `fallbacks` applies only with `model` set |
| `model_balance` | string | `round_robin` | How the shared `model`, `chat_model` and `unblock_model` lists are balanced: `round_robin` or `random` |
| `quota_low_water` | int | `0` | Percent of quota left below which new jobs start on the next of their models with quota, so they don't start on a provider about to run out. `0` moves new work only at 0% left; a job already running moves to a fallback as soon as its provider has 0% left and a fallback has quota, and otherwise keeps running until it fails with a quota error, when it moves or waits for the quota to reset |
| `unblock_interval` | duration | `15m` | How often the stuck-job watchdog runs; `0` turns it off |
| `unblock_agent`, `unblock_model` | string | the coding agent | Agent spec and model for the watchdog's unblock call; a saved project's own [`unblock_model`](#agents-projects) wins for its jobs |
| `chat_model`, `chat_fallbacks` | string, string[] | `models.defaults` | Model and fallbacks of the built-in `projects` agent behind the board's prompt chat |
| `temp_dirs` | string[] | system temp | Absolute directories job clones go in, tried in order |
| `webhook.listen` | string | `:0` | Webhook listener address |
| `webhook.path` | string | `/webhook` | Webhook path |
| `webhook.secret` | string | | Webhook signature secret, plain or a credential reference in the form `auth:<key>` (see `aviary auth set`) |
| `webhook.ngrok_binary` | string | `ngrok` | ngrok executable; fetched through `npx` when not installed |

---

## approval

How much CLI providers may do without asking. Aviary owns the mode: every CLI launch (chat turns, Code Loop jobs, one-shot prompts) works out its surface's mode and translates it into that CLI's own permission flags at launch. Aviary never creates or edits a CLI's settings files to set it, so the CLI behaves as configured when you use it yourself.

```yaml
approval:
  mode: auto        # the general setting
  chat: read-only   # override for chat turns
projects:
  approval_mode: full  # override for Code Loop jobs
```

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `mode` | string | `auto` | The general setting, used by every surface without its own override |
| `chat` | string | `mode` | Override for agent chat turns run through a CLI provider: the web UI chat, including the Code Loop board's prompt chat |

`projects.approval_mode` (or `projects.yolo`, which means `full`) is the Code Loop override; see [`projects`](#projects).

| Mode | Meaning |
| --- | --- |
| `read-only` | Read and inspect, but change nothing |
| `auto` | Work inside the workspace without asking; the CLI's own sandbox or safety checks refuse riskier actions |
| `full` | No sandbox or permission checks |

Each CLI definition's `approval` field maps the modes to flags. Where a CLI has nothing that matches a mode exactly, the mapping takes the closest mode that is not more permissive. The built-in mappings:

| CLI | `read-only` | `auto` | `full` |
| --- | --- | --- | --- |
| `claude` | `--permission-mode dontAsk` | `--permission-mode auto` | `--dangerously-skip-permissions` |
| `codex` | `-c sandbox_mode=read-only` | `-c sandbox_mode=workspace-write` with network access | `--dangerously-bypass-approvals-and-sandbox` |
| `gemini` | `--approval-mode plan` | `--approval-mode auto_edit` | `--yolo` |
| `muse` | `--permission-profile :read-only` | `--approval-mode never` | `--yolo` |
| `agy` | `--mode plan` | `--mode auto` | `--dangerously-skip-permissions` |
| `cline` | `--plan --auto-approve true` | `--auto-approve true` | same as `auto` |
| `opencode` | `--agent plan` | `--auto` | same as `auto` |

Claude's `dontAsk` runs only pre-approved tools and refuses the rest, so reads work but edits and shell commands do not. Muse's built-in `:read-only` permission profile reads files and runs commands in a sandbox that refuses writes; its `--approval-mode untrusted` would instead wait headlessly on an approval prompt nobody can answer. Cline and opencode have no sandbox and no partial-approval mode that can run unattended: the only way to keep them from changing files is their plan mode, so `auto` is their default auto-approving mode, the same as `full`. Pick `read-only` to keep them from making changes.

In a chat turn, Aviary's own MCP tools are always pre-approved for the CLI, so a mode never blocks them behind a separate prompt. The agent's [permissions](#agents-permissions) still decide which Aviary tools it gets, and Aviary checks every call. The mode governs the CLI's own tools, which a chat turn only gets with the `full` preset and `cli_builtin_tools`.

A chat turn's CLI runs in the agent's `working_dir` and always also has the agent's own directory (its `MEMORY.md` and `memory/`) in scope, so the agent can keep its memory wherever it works. Each definition's `extraDir` field grants that directory per mode, with the same fallback as `approval`: Claude gets `--add-dir` and, outside `read-only`, an `Edit` allow rule for that directory; Codex gets the directory as a writable root of its workspace sandbox. The grant covers only that directory and never changes the mode, so `read-only` still refuses writes there. A `cli_definitions` entry names the directory as `{dir}`, as `{dirQuoted}` (a quoted TOML string), or as `{dirPosix}` (`C:\a` becomes `/c/a`).

When a chat turn's CLI has its own tools, the agent's `exec.allowed_commands` and `filesystem.allowed_paths` reach it too, as the CLI's own allow and deny rules, so a command or path the agent allows is not then refused by the CLI. Each definition's `permissions` field declares the translation per mode. Claude gets, outside `read-only`, an allow rule for the `Bash` and `PowerShell` tools per command rule (`*` allows every command) and `--add-dir` plus an `Edit` allow rule per path rule. In every mode, including `full`, a `!` rule becomes a `--disallowedTools` rule, which Claude enforces even with its permission checks off. Claude weighs a deny above every allow, so a deny followed by a narrower allow is more restrictive in the CLI than in Aviary, never less.

A refusal names the layer and rule behind it. Aviary's own tools answer, for example, `write refused by Aviary: the agent's Filesystem Allowed Paths deny it with rule "!@/token"`. A refusal from the CLI's own permission check gets a note saying it came from the CLI, under which chat approval mode, and that no rule from the agent's permissions allowed it.

A `cli_definitions` entry declares its own mapping under `approval` and renders it with an argument that is exactly `{approval}` in its templates:

```yaml
models:
  cli_definitions:
    mycli:
      binary: mycli
      approval:
        read-only: [--sandbox, read-only]
        auto: [--sandbox, workspace]
        full: [--no-sandbox]
      args:
        run:
          - args: ["{approval}"]
          - args: ["{prompt}"]
```

A mode a definition leaves out falls back to the closest less permissive mode it declares. If it declares none of those, the flag is left off. The `yolo` fragment condition still holds in the `full` mode.

---

## Full Example

```yaml
server:
  port: 16677
  external_access: false
  failed_task_timeout: "6h"

models:
  providers:
    anthropic:
      auth: auth:anthropic:default
  defaults:
    model: anthropic/claude-sonnet-4-6

agents:
  - name: assistant
    model: anthropic/claude-sonnet-4-6
    memory: private
    memory_tokens: 2048
    working_dir: ~/projects/my-app
    rules: |
      You are a helpful coding assistant with access to the project workspace.
    permissions:
      preset: standard
      filesystem:
        allowed_paths:
          - "./src/**"
          - "./tests/**"
      exec:
        allowed_commands:
          - "go test *"
          - "go build *"

  - name: lobby
    model: anthropic/claude-sonnet-4-6
    memory: shared
    channels:
      - type: slack
        id: workspace-bot
        url: xapp-your-app-level-token
        token: xoxb-your-bot-token
        allow_from:
          - from: "*"
            allowed_groups: "#alerts"
            respond_to_mentions: true
    tasks:
      - name: morning-standup
        schedule: "0 9 * * 1-5"
        prompt: "Post a good morning message to the team."
```
