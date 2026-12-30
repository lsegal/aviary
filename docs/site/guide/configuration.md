# Configuration

Aviary is configured through a single YAML file, `aviary.yaml`, located at `~/.config/aviary/aviary.yaml` by default. The server reads this file at startup and watches it for changes — most settings take effect immediately without a restart.

For the full field-by-field schema, see the [Configuration Reference](/reference/config).

## File Location and Loading

The config file path is resolved in this order:

1. `$XDG_CONFIG_HOME/aviary/aviary.yaml` — if `XDG_CONFIG_HOME` is set
2. `~/.config/aviary/aviary.yaml` — the default
3. `--config` flag — overrides the path for a single server run

The directory containing `aviary.yaml` is the **config base directory**. By default this is `~/.config/aviary`. Agent data directories, skill files, and relative filesystem paths in the config resolve under this root.

Every time the file is saved, Aviary rotates up to five timestamped backups in `~/.config/aviary/backups/`. The settings UI triggers the same rotation before writing changes.

## Live Reload

Most settings are applied as soon as the file changes on disk. The server uses fsnotify with a 300 ms debounce so rapid saves (e.g. editor auto-save) do not thrash the reload. Server settings that change the port, the bind address, TLS or token auth take effect on reload too: the server opens its new address and then closes the old one, without a restart. When the new settings can't be applied, such as when the new port is already in use or the TLS certificate or key fails to load, the server keeps serving on its current address. It logs `server: new server settings could not be applied; still serving on the current address` and raises a **Server settings not applied** [notification](./notifications) that links to Settings, where you can fix the value.

## Minimal Configuration

A minimal working config needs only a server port (which defaults to `16677`) and at least one agent with a model:

```yaml
models:
  providers:
    anthropic:
      auth: auth:anthropic:default
  defaults:
    model: anthropic/claude-sonnet-4-6

agents:
  - name: assistant
    memory: private
```

The `auth` value is a credential reference of the form `auth:<key>`, where `<key>` is the credential name stored via `aviary auth set` (for example `anthropic:default` or `slack_bot_token`). The model can be specified per-agent or inherited from `models.defaults`.

For browser automation, `browser.reuse_tabs` defaults to `true`, so `browser_open` reuses an existing page tab when the requested URL already matches exactly. Set it to `false` if you always want a fresh tab.

## Model Providers and Fallbacks

Aviary talks to LLM providers through a unified model string: `<provider>/<model-id>`. Configure API credentials once under `models.providers`:

```yaml
models:
  providers:
    anthropic:
      auth: auth:anthropic:default
    openai:
      auth: auth:openai:default
  defaults:
    model: anthropic/claude-sonnet-4-6
    fallbacks:
      - openai/gpt-6.2-sol
```

An agent's `model` can also list several interchangeable primary models, balanced by `model_balance` (`round_robin`, the default, or `random`, optionally weighted):

```yaml
agents:
  - name: assistant
    model: [anthropic/claude-sonnet-4-6, { model: openai/gpt-6.2-sol, weight: 2 }]
    model_balance: round_robin
    fallbacks:
      - anthropic/claude-haiku-4-5
```

Chats pick one primary per prompt, among those whose provider has quota. `models.defaults.model`, and Code Loop's `projects.chat_model` and `projects.unblock_model`, take lists the same way. See [Model lists](/reference/config#model-lists).

An agent's `fallbacks` list is tried in order only once every primary model is out of quota or failing. Individual agents can override both `model` and `fallbacks`; a channel within an agent can override them again; and a specific sender rule within a channel can override them a final time. Each level narrows the scope of the override.

### Claude Code and Codex CLIs

An agent can run its turns through the Claude Code or Codex CLI instead of calling a model API. This uses the CLI's own sign-in, such as a Claude or ChatGPT subscription, and its coding harness. Each CLI is a provider, so select it with a `<cli>/<model>` model string:

```yaml
agents:
  - name: coder
    model: claude/opus            # claude -p --model opus
  - name: helper
    model: codex/gpt-6-sol        # codex exec --model gpt-6-sol
```

The same models written with a `cli/` prefix, such as `cli/claude/opus`, are accepted too. Any other CLI provider whose [definition](/reference/cli-definitions) resumes its own sessions (`session.assign` is `aviary` or `capture`), such as `gemini/<model>`, `muse/<model>` or one of your own `cli_definitions`, can answer agent prompts as well. Its turns render the definition's `args.run` the first time and `args.resume` with the stored session ID after that, so each later turn sends only the new message. When the definition declares [`mcp`](/reference/cli-definitions#mcp-and-systemprompt), the CLI is also offered Aviary's tools through a scoped MCP endpoint, as `claude` and `codex` are; otherwise it runs on its own tools only (read-only unless `cli_builtin_tools` is on). When it declares [`systemPrompt`](/reference/cli-definitions#mcp-and-systemprompt), the agent's system prompt reaches the CLI as its system prompt; otherwise it opens the session's first turn. The built-in `gemini` definition declares both. A model on a CLI with no resumable session, such as `cline/<model>`, is valid for Code Loop jobs but warns when an agent uses it.

The CLI runs the agent loop. Aviary passes it the agent's system prompt and rules, and serves the agent's tools to it over MCP on a loopback-only endpoint with a token scoped to that session. The CLI's text, tool calls, and usage come back as ordinary chat events, so the chat UI, channels, session history and Usage work the same way.

- **Sessions:** Claude Code keeps one process per active session, fed through stream-json input, and closes it after 15 idle minutes. Codex runs `codex exec` per turn and resumes its thread with `codex exec resume`. Other CLIs run once per turn from their definition's run and resume templates. Every way the CLI session is resumed on later turns, including after a restart.
- **Images** attached to a message reach the CLI.
- **Permissions** are enforced by Aviary. The MCP token only exposes the tools the agent is allowed, and calls to anything else are refused. The CLI's own shell, file-edit and web tools are off unless the agent uses the `full` preset and sets `permissions.cli_builtin_tools: true`.
- **Fallbacks** do not apply to CLI turns.

`aviary doctor` reports, for each CLI in use, whether it is installed, its version, and whether it is signed in. Sign in with `claude auth login` or `codex login`.

## The Permission Model

Every agent has a **permissions preset** that determines its base tool surface, plus optional fine-grained overrides.

### Presets

| Preset | What it allows |
| --- | --- |
| `standard` _(default)_ | Memory, sessions, scheduler, browser, search, skills, and agent workspace tools. Blocks exec, filesystem writes, auth, and server config. |
| `full` | Every available tool |
| `minimal` | Only session and memory tools — no browser, exec, file, agent, auth, or skills |

Choose `standard` for most agents. Use `full` only for trusted automation agents running in a controlled environment. Use `minimal` for agents exposed to untrusted channel senders.

```yaml
permissions:
  preset: standard
```

### Allowlists and Blocklists

On top of a preset you can add individual tools with `tools` (an allowlist) or remove them with `disabled_tools`:

```yaml
permissions:
  preset: standard
  tools:
    - file_read       # add file_read even though standard blocks file_*
  disabled_tools:
    - browser_navigate  # remove browser_navigate from what standard allows
```

`tools` is additive relative to the preset. `disabled_tools` is subtractive. Both are filtered to the tools actually accessible under the preset, so listing a tool blocked by the preset in `tools` has no effect.

### Filesystem Access

When an agent has access to `file_*` tools (either through `full` preset or via `tools`), you can restrict which paths it can read or write:

```yaml
permissions:
  preset: full
  filesystem:
    allowed_paths:
      - "~/projects/my-app/**"
      - "!~/projects/my-app/.env"
```

Rules are processed in order using gitignore-style glob matching. A leading `!` negates the match. Relative paths (starting with `./`) resolve under the agent's data directory (`~/.config/aviary/agents/<name>/`). Absolute paths and `~/` paths are used directly.

### Exec Access

Command execution is blocked by all presets except `full`. To enable it selectively:

```yaml
permissions:
  preset: full
  exec:
    allowed_commands:
      - "go test *"
      - "go build *"
      - "!go build -ldflags *"   # deny flag injection
    shell_interpolate: false
    shell: /bin/bash
```

`allowed_commands` patterns are matched against the raw command string. Deny rules (prefix `!`) are processed in order with allow rules. `shell_interpolate: false` prevents the agent from using shell variables or subshells in commands, even when a shell is configured.

Exec stays unavailable until `allowed_commands` has at least one entry. An `exec` block that sets only `shell_interpolate` or `shell`, with no `allowed_commands`, still saves, with the warning "permissions.exec has no allowedCommands entries; exec stays unavailable until one is added", so clearing the command list keeps your shell settings. An `exec` block with none of these fields is an error.

### Channel and Sender Overrides

Permissions can be narrowed further at the channel level via `disabled_tools`, and at the sender level via `restrict_tools`. These only restrict - they cannot grant tools the agent-level preset does not allow.

```yaml
channels:
  - type: slack
    token: xoxb-...
    disabled_tools:
      - memory_append   # disable memory writes from Slack
    allow_from:
      - from: "@alice"
        restrict_tools:
          - session_send    # this specific user can only send messages
```

## Agents and Working Directories

Each agent has a data directory at `~/.config/aviary/agents/<name>/`. The `working_dir` field overrides the base directory for file operations and path resolution:

```yaml
agents:
  - name: coder
    model: anthropic/claude-sonnet-4-6
    working_dir: ~/projects/my-app
    rules: ./RULES.md    # resolved relative to working_dir
```

`rules` can be an inline markdown string or a path to a file. The file is read at prompt time, so updates to `RULES.md` take effect without restarting the server.

## Channels

Channels connect an agent to a messaging system. Aviary supports Slack, Discord, and Signal, and each channel can carry its own model overrides, tool restrictions, and sender rules.

Use the dedicated [Channels guide](/guide/channels) for setup steps, platform-specific requirements, and delivery-routing examples.

## Scheduled Tasks

Tasks run prompts or scripts automatically on a schedule or in response to file changes. See the [Scheduled Tasks](/guide/scheduled-tasks) guide for a full walkthrough.

```yaml
agents:
  - name: assistant
    tasks:
      - name: daily-summary
        schedule: "0 9 * * 1-5"   # weekdays at 9 AM
        prompt: "Summarize open issues and post to Slack."
        target: channel:Team Slack
```

A task target picks one of the agent's channels by name (`channel:<name>`), which delivers into that channel's session, or a session (`session:<name>`). See the [Channels guide](/guide/channels#delivery-targets).

## Skills

Skills extend the agent's tool surface with custom runtimes. Enable them by name and pass any skill-specific settings:

Disk-installed skills are discovered from both `~/.config/aviary/skills` and `~/.agents/skills`.

- **Discovery.** Every `SKILL.md` under either directory is a skill, at any depth: `~/.agents/skills/notes/nested/deep/SKILL.md` is found as well as `~/.agents/skills/notes/SKILL.md`. Frontmatter may use LF or CRLF line endings.
- **Symlinks.** Symlinked skill directories are followed, and so is a skills directory that is itself a symlink, such as `~/.agents/skills` pointing into a dotfiles repository. Skills keep the path under the skills directory, not the link target. Each real directory is read once, so a symlink loop cannot hang discovery.
- **Naming.** A skill's name is the `name:` in its `SKILL.md` frontmatter, or its directory name when the frontmatter has none. The key under `skills:` in `aviary.yaml` must match that name, not the directory.
- **Precedence.** When two skills share a name, `~/.config/aviary/skills` wins over `~/.agents/skills`, which wins over a built-in skill. Within one directory, the first path in alphabetical order wins. A disk skill that replaces a built-in skill with a tool, such as `himalaya`, keeps the built-in tool and settings unless its folder has its own `aviary-skill.json`.
- **Collisions.** The winning skill carries a warning naming what it hides, such as `shadows /home/me/.agents/skills/notes/SKILL.md, which has the same name` or `overrides builtin himalaya`. The warning shows on the skill's card on [System → Skills](/guide/control-panel#skills-system-skills) and is logged once.
- **Broken skills.** A skill whose frontmatter does not parse, or whose `aviary-skill.json` is not valid JSON, is still listed under its folder name with the error (`invalid frontmatter: ...` or `invalid aviary-skill.json: ...`). It cannot be enabled and registers no tool. Every other skill loads as usual. The error shows as **Failed to load** on System → Skills, under the skill in the `aviary configure` skill manager, and in the `error` field of `skills_list`, and is logged once as `skills: skill failed to load` with the skill's name, path and error.
- **Skills for providers.** The skills Aviary installs for CLI providers (`gh-create`, `gh-discuss`, `gh-fix` and `gh-safe-merge`) live in `~/.agents/skills` but are not listed among Aviary's skills and are not available to Aviary's own agents. See [Skills for providers](/guide/skills/).

You can browse community-published skills with `npx skills find` or on [skills.sh](https://skills.sh/). To install a universal skill globally for Aviary to detect, use:

```bash
npx skills add --global -a universal owner/skill-name
```

```yaml
skills:
  my-skill:
    enabled: true
    settings:
      endpoint: https://example.com/api
```

Disabled skills (or skills with no settings) are omitted from the saved file automatically.

## Advanced Example

```yaml
server:
  port: 16677
  failed_task_timeout: "6h"

models:
  providers:
    anthropic:
      auth: auth:anthropic:default
    openai:
      auth: auth:openai:default
  defaults:
    model: anthropic/claude-sonnet-4-6
    fallbacks:
      - openai/gpt-6.2-sol

agents:
  - name: coder
    model: anthropic/claude-sonnet-4-6
    memory: private
    memory_tokens: 4096
    working_dir: ~/projects/my-app
    rules: ./RULES.md
    permissions:
      preset: full
      filesystem:
        allowed_paths:
          - "~/projects/my-app/**"
          - "!~/projects/my-app/.env"
          - "!~/projects/my-app/secrets/**"
      exec:
        allowed_commands:
          - "go *"
          - "make *"
          - "!make deploy *"

  - name: lobby
    model: anthropic/claude-haiku-5-5
    memory: shared
    verbose: true
    channels:
      - type: slack
        id: workspace-bot
        url: xapp-your-app-level-token
        token: xoxb-your-bot-token
        disabled_tools:
          - exec
        allow_from:
          - from: "*"
            allowed_groups: "#alerts"
            respond_to_mentions: true
          - from: "@alice"           # admin: DMs always forwarded
    tasks:
      - name: morning-standup
        schedule: "0 9 * * 1-5"
        prompt: "Post a good morning message and list today's open tasks."

browser:
  headless: false
  cdp_port: 9222
  reuse_tabs: true

search:
  web:
    brave_api_key: BSA...

scheduler:
  concurrency: auto
  precompute_tasks: true
```
