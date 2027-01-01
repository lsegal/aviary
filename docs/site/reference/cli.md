# CLI Reference

## Global Flags

These flags apply to every `aviary` command.

| Flag | Default | Description |
| --- | --- | --- |
| `--config <path>` | `~/.config/aviary/aviary.yaml` | Path to the config file |
| `--data-dir <path>` | `~/.config/aviary` | Data directory |
| `--server <url>` | `https://localhost:16677` | Aviary server URL |
| `--token <token>` | _(stored token)_ | Authentication token (overrides stored token) |

Without `--server`, a command goes to the local server when it is running and runs in-process against the local config otherwise. With `--server`, commands always go to that server and never fall back to running in-process, even when no local server is running. When the `--server` URL can't be reached, the command fails with [exit status](#exit-status) 1 and an error that names the URL. When no token is stored and none is passed with `--token`, the error names the server the token was for.

## Exit Status

Commands that call an Aviary tool, such as `aviary task add`, `aviary task rm`, `aviary task update`, `aviary task run`, `aviary agent run`, `aviary project job get` and `aviary tool …`, exit with status 1 when the tool fails, and print only the tool's error message on stderr. Hints in the message that name MCP tools are rewritten as CLI commands: `use task_list` becomes `` run `aviary task list` ``. Scripts and CI can rely on the exit status instead of parsing output.

---

## aviary serve

Start the Aviary server over HTTPS on the configured port (default: 16677).

```
aviary serve [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-d, --daemon` | `false` | Run in the background |
| `--trace-startup` | `false` | Print the per-phase startup trace once every subsystem has finished initializing |

The HTTP server and `/mcp` accept requests as soon as config and state are loaded, with a target of under 2 seconds on a warm restart. Channel connections, the skills Aviary ships, and Code Loop discovery initialize afterwards in the background. Until a subsystem is ready, MCP tools that need it answer with an "initializing, retry in Ns" error. `GET /healthz` answers while the process is serving, and `GET /readyz` reports each subsystem's readiness and the boot's phase timings, answering 503 until every subsystem is ready.

---

## aviary stop

Stop the running Aviary server.

```
aviary stop
```

No flags.

---

## aviary service status

Show whether the Aviary server is currently running.

```
aviary service status
```

No flags.

---

## aviary logs

Tail Aviary server logs from the filesystem.

```
aviary logs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-f, --follow` | `true` | Follow log output as it is written |
| `-n, --lines <n>` | `200` | Number of trailing lines to show before following |

Each log line starts with `time` and `level`, then the `component` and `tool` attributes when the line has them, then `msg`, and then every other attribute in its original order. The stderr text output and the JSON log file that `aviary logs` prints use the same order, for example:

```
time=2026-11-30T17:31:15.667-08:00 level=INFO component=mcp tool=server_version_check msg="mcp: tool call" source=http arguments={}
```

The Logs page in the web UI follows it too, showing `tool=` before the message and the other attributes after it.

Console logging never blocks the server. When the terminal falls behind, for example because it is paused or scrolled back, further lines are dropped from the console only. Once it catches up, the console prints how many:

```
(12 log lines not shown: the console was not keeping up; see the log file)
```

The log file still has those lines, and `aviary logs` shows them.

---

## aviary token

Show or regenerate the Aviary server authentication token. The token is used to authenticate with the Aviary web UI and API.

```
aviary token [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--new` | `false` | Generate and store a new token, replacing the existing one |

`aviary token` takes no arguments, and fails if the token file is empty or unreadable. A running server switches to a token from `--new` at once, without a restart: the old token stops working for the API and CLI, and web UI sessions must sign in again with the new token.

---

## aviary cert

Show or regenerate the TLS certificate the server serves with. Prints the paths of the certificate and key:

```
aviary cert [flags]
```

```
cert: /home/me/.config/aviary/certs/cert.pem
key:  /home/me/.config/aviary/certs/key.pem
```

| Flag | Default | Description |
| --- | --- | --- |
| `--regenerate` | `false` | Replace the self-signed certificate with a freshly generated one |
| `--json` | `false` | Print the paths as JSON |

With `--json`, the output is a single object with the fields `cert` (certificate path), `key` (key path), and `server_url` (the server's address, such as `https://localhost:16677`).

When `server.tls.cert` and `server.tls.key` are both set, `aviary cert` checks that they load and prints those paths. Otherwise it prints the self-signed certificate in `~/.config/aviary/certs/`, generating it when it is missing, expired, or no longer covers the names listed in [TLS Certificates](/guide/operations#tls-certificates). It does this even with `server.no_tls: true`. It exits non-zero on any TLS error: only one of `server.tls.cert` and `server.tls.key` set, an unreadable certificate or key file, or an invalid [`server.tls.sans` entry](/guide/operations#san-entries). Warnings, such as a certificate that expires soon, are printed without failing.

`--regenerate` only applies to the self-signed certificate. When `server.tls.cert` and `server.tls.key` are set, it fails with an error explaining that only the self-signed certificate can be regenerated; renew your own certificate with the tool that issued it. A running server keeps serving the old certificate until it restarts, and devices that trusted the old certificate have to trust the new one.

The `pnpm dev` server gets its certificate from `aviary cert` (`pnpm dev:cert` runs it with `--regenerate`), so a device trusts one certificate for both. See [Development over HTTPS](/guide/operations#development-over-https).

---

## aviary ui

Open the Code Loop board in the server's web UI. With a project argument such as `owner/repo`, open that project's board. Uses the server address from `--server`.

```
aviary ui [project]
```

---

## aviary doctor

Validate `aviary.yaml` and verify that required credentials exist in the auth store. Exits with status 1 if any errors are found. The closing `N error(s), M warning(s)` summary counts exactly the `[ERROR]` and `[WARN]` lines the doctor printed.

The `System information` block starts with the Aviary version and an `Install type` line naming how the binary was built:

- `release build <version>`: a release binary, which upgrades from GitHub releases.
- `dev build from the source checkout at <dir>`: a dev build that found its checkout, which upgrades with `git pull`.
- `dev build without a source checkout`: a dev build with no checkout to pull, such as `go run` without `AVIARY_CHECKOUT`, or a dev build inside Docker.

The `Config` block reports whether the config file loaded:

- `[OK] loaded`: the file was found and parsed. When `aviary.yaml` is missing but `aviary.yml` sits beside it, that file counts as found, the same way Aviary loads it.
- `[WARN] file not found`: neither file exists, so Aviary uses its built-in defaults. This counts as a warning.
- `[ERROR] <parse error>`: the file could not be parsed. The sections that need your config are skipped. The ones that don't, `Code Loop agents` and `Browser profile`, still run against the built-in defaults, the summary still prints, and the doctor exits with status 1.

The `Validation` block warns about every key in `aviary.yaml` that matches no setting, naming its path and, for a likely typo, the setting it probably meant, such as `[WARN] agents[0].permisions: unknown field (did you mean "permissions"?)`. Aviary ignores those keys, so a misspelled block such as `permisions` leaves the default in effect. They are warnings rather than errors so a config written for a newer version still loads; `aviary serve` prints the same warnings at startup. Validation does not check whether model credentials exist.

The `Model credentials` block is the only one that reports whether each configured provider's credentials exist. It marks a provider it does not recognize `[SKIP] unknown provider; see Validation`, which is not counted, since Validation already reports that provider as an error.

When the server is running, a `Startup` line summarizes its latest boot: total boot time, when `/mcp` became ready, any subsystems still initializing, and the slowest phases.

The `Orphaned sessions` block lists task and channel sessions whose task, workflow or channel was deleted without releasing them, which would otherwise show under Chats as if their owner still existed. Each counts as a warning. `--fix` archives them as regular chats titled `<name> (archived)`.

The `Version check` line reports whether a newer release is available. It offers to upgrade on the spot only when the doctor found no errors and both stdin and stdout are terminals. When output is piped, as in `aviary doctor | tee report.txt`, or there is no terminal, it prints a hint to run `aviary upgrade` instead of prompting.

The `Browser profile` block reports the lock on the browser `profile_directory`. When a running Aviary instance holds it, the block names that instance: its PID, host, start time, config directory, and DevTools endpoint. Stop that instance to free the profile. The lock is held by the operating system, so it never outlives the process that took it. A lock record left by a run that exited is cleared when the doctor runs.

```
aviary doctor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--disable-version-check` | `false` | Skip the GitHub release version check and upgrade prompt |
| `--fix` | `false` | Archive orphaned sessions as regular chats |

---

## aviary upgrade

Upgrade Aviary to the latest release, or to `--version`. Does nothing when Aviary is already at that version. See [Upgrades](../guide/operations.md#upgrades) for how upgrades restart the server and resume jobs.

```
aviary upgrade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--version <version>` | _(latest release)_ | Upgrade to a specific release instead of the latest release, with or without a leading `v` |
| `--when <now\|idle>` | `now` | When the running server restarts: `now`, or `idle` (once no jobs are running, holding new jobs until then) |
| `--release` | `false` | Upgrade from GitHub releases, even on a dev build |
| `--source` | `false` | Upgrade by pulling the source checkout, even on a release build |
| `--verbose` | `false` | Explain how the install type was detected |

`--release` and `--source` exclude each other, and `--source` rejects `--version`, which picks a release.

Without either flag, the mode follows the install type `aviary doctor` shows, never the working directory. The first line of output names it, such as `Installed release v0.7.3 at /usr/local/bin/aviary.` or `Running a dev build of 588e26e2abcd from the source checkout at ~/src/aviary.`; `--verbose` adds the reasons: the stamped version, the embedded VCS revision, and whether `AVIARY_CHECKOUT` or the executable's location found the checkout.

- **Release mode** (a release build, or `--release`) prints `Aviary v0.7.4 is up to date.` when there is nothing to install, or `Upgrading v0.7.3 → v0.7.5` and then `Aviary upgraded to v0.7.5.` once the release replaces the binary. `--release` on a dev build installs the latest release.
- **Source mode** (a dev build running from its checkout, or `--source`) fetches the checkout's upstream and prints what it compared, such as `Fetched origin/main: local 588e26e2 vs origin/main 9f1c0d3a (0 ahead, 2 behind).`, then runs `git pull --ff-only` and prints `Pulled N commit(s) into <dir> (<from> → <to>).`, or `The source checkout at <dir> is already up to date with origin/main (<sha>).`. On a dev build it then says whether the running binary was built from the checkout's HEAD; when it is stale it prints the `go build` command that rebuilds it, and it offers `aviary upgrade --release` to switch to the release binary. It never pulls over local changes or a diverged branch. The checkout is the one holding the binary or named by `AVIARY_CHECKOUT`; with no other checkout known, `--source` uses the checkout containing the working directory. See [Dev checkouts](../guide/operations.md#dev-checkouts).

A dev build with no source checkout cannot check for updates and reports that, unless `--version` or `--release` names a release.

When the server is running and is the same kind of install, the upgrade goes through it as a safe restart (`server_upgrade`): running jobs stop at a checkpoint and resume after the restart, and `--when idle` waits until no jobs are running. In source mode the server must also run from the same checkout. Otherwise the command upgrades on its own and leaves a server of the other kind alone, printing which command upgrades it (`aviary upgrade --release` or `aviary upgrade --source`).

---

## aviary version

Show the Aviary version.

```
aviary version
```

No flags. The output is one line:

```
aviary version v0.7.5
```

---

## aviary deps

Show or install the external programs voice transcription uses. See [Voice Messages](../guide/voice.md).

Both subcommands read the whisper model from the configuration. They exit with an error when `aviary.yaml` can't be loaded or the `--config` file doesn't exist, rather than falling back to the default `base.en` model.

### aviary deps status

Show whether `whisper-cli`, the configured whisper model, and `ffmpeg` are installed, with their paths.

```
aviary deps status
```

### aviary deps install

Install what is missing: `whisper-cli` and `ffmpeg` through Homebrew (or winget on Windows), and the configured whisper model, downloaded to `deps/whisper/` under Aviary's data directory. The download prints its progress every few seconds. Stopping it with Ctrl-C deletes the partial file, and the next download removes any partial `.download-*` file an earlier, killed run left behind. Exits with an error naming anything it could not install.

```
aviary deps install
```

---

## aviary install-skills

Install the skills Aviary ships (`gh-create`, `gh-discuss`, `gh-fix` and `gh-safe-merge`) globally with `npx skills` (skills.sh): into `~/.agents/skills` and the skills directory of every CLI provider on the `PATH`. A release installs them from its own tag; a development build installs the copies bundled with it. Skills already installed are refreshed, so running it again is safe. Aviary runs the same install on its first launch. Requires Node.js.

```
aviary install-skills
```

No flags.

---

## aviary configure

Interactive configuration wizard for initial setup and ongoing configuration. Covers providers, agents, server settings, and more.

```
aviary configure [subcommand]
```

Running `aviary configure` with no subcommand runs the full onboarding wizard.

### aviary configure providers

Authenticate with AI providers via OAuth or API key, and list, add, or remove the extra secrets that tools and agents refer to as `auth:<name>` (such as a Brave Search API key). Secret values are stored in the same auth store the web UI uses and are never shown. Alias: `auth`.

```
aviary configure providers
```

The providers are Anthropic, OpenAI, Gemini, GitHub Copilot, Meta (Muse), vLLM and Ollama. The `aviary configure` menu's **Providers & Auth** row counts how many are connected, such as `3/7 connected`. An endpoint provider (vLLM, Ollama) counts when it has a base URI. Any other provider counts when it has an OAuth token or an API key, and counts once when it has both.

Each provider row shows its status:

- OAuth sign-ins show `oauth: Authorized`, `oauth: Expired: re-authorize`, or `oauth: Invalid token: re-authorize`. A provider with both an OAuth token and an API key adds `+ api key`, as in `oauth: Authorized + api key`.
- Ollama and vLLM, whenever they have a `models.providers.<provider>` block, are listed as `endpoint · <base URI or Default endpoint> · bearer token` (or `no bearer token`).

Press Enter on a row to configure or add a credential. Anthropic, OpenAI and Gemini offer **API key** or **OAuth sign-in**. GitHub Copilot offers **Personal Access Token**, stored as `github-copilot:default`, or **GitHub sign-in (device flow)**, stored as `github-copilot:oauth`. These are the same keys the web UI and `aviary auth login github-copilot` use. Meta (Muse) takes an API key only.

OAuth sign-in runs the same flows as [`aviary auth login`](#aviary-auth-login) and stores a refreshable token under `<provider>:oauth`:

- **Anthropic** opens the PKCE consent URL in your browser and also shows it. Paste the code the consent page shows after you approve, and press Enter to exchange it.
- **OpenAI** and **Gemini** start the browser PKCE flow with a local callback, and show the consent URL in case the browser opened on another machine. The Gemini step also shows a note: Google sign-in needs a Gemini Code Assist Enterprise account. With a personal Google account, use a Gemini API key instead.
- **GitHub Copilot** shows the verification URL and a device code to enter there, then polls until you finish.

Esc cancels a sign-in that is still waiting. A sign-in that fails returns to the method picker with `Sign-in failed: …`.

The Ollama and vLLM endpoint form works like the web UI's:

- A non-blank **Base URI** must be a valid `http` or `https` URL. An invalid one shows an error and nothing is saved. A blank Base URI uses the default endpoint.
- A blank token field keeps the stored bearer token. When a token is stored, a **Remove token** checkbox (Tab to it, Space toggles) deletes it.
- `auth` is written to the provider block only when a token exists, so the form never leaves a reference to a missing credential.

Press `d` on a provider row to remove a credential. Ollama and vLLM offer **Endpoint connection**, plus **Bearer token only** when a token is stored; other providers offer **OAuth token** and **API key**, whichever are stored. As in the web UI, removing a credential also clears every `models.providers.*.auth` that refers to it.

**Extra Secrets** rejects provider credential names, such as `anthropic:oauth`, regardless of case or surrounding spaces. Adding a name that already exists asks "Overwrite secret …?": `y` or Enter overwrites, `n` or Esc goes back to the form.

### aviary configure general

Configure shared runtime settings: server, browser, scheduler (concurrency and precompute tasks), web search, the default model and its fallbacks, and the approval and chat approval modes. Enter fallbacks as a comma-separated list; pick an approval mode with ←/→ or Space.

```
aviary configure general
```

The General, Server, Browser, Chat and Scheduler forms check their values before saving, the same way [`aviary config`](#aviary-config) and the web UI's **Settings** do. A value that adds a new validation error, such as `chat.ack_emoji: hello` or `server.port: 70000`, is refused: the form shows a `field: message` error line, stays open with the values you typed, and saves nothing, either to `aviary.yaml` or to the running config. An existing error on an unrelated field doesn't block saving the form's other fields.

### aviary configure agents

Add, view, or remove agents interactively. The agent editor edits:

- **Agent settings**, in this order: **Name**, **Model**, **Model balance**, **Fallbacks** (comma-separated), **Memory**, **Memory tokens**, **Compact keep**, **Rules**, **Working dir** (`working_dir`) and **Verbose**.
- **Permissions**: the agent's `permissions` block. See [Security & Permissions](/guide/security-permissions#agent-access-permissions) for what each field does.
  - **Permissions preset**.
  - **CLI built-in tools** (`cli_builtin_tools`). It can only be turned on with the Full preset, and switching the preset away from Full clears it, as in the web UI. With any other preset the row shows "off (requires Full preset)", and turning it on shows "CLI built-in tools requires the Full permissions preset". With Full it shows `on` or `off`, and Enter or Space toggles it; turning it off always works. While the row is selected, the editor warns that the CLI's own shell, file-edit and web tools run outside Aviary's exec and filesystem policies.
  - **Allowed tools** and **Disabled tools**, comma-separated.
  - **Filesystem paths**: the filesystem allowed paths, comma-separated.
  - **Exec commands**, **Exec interpolate** and **Exec shell**: the exec allowed commands, shell interpolation and shell.
- **Channels**: every channel setting, including enabled, `deliver_to`, primary, sessions, history and disabled tools, and the allow-from entries as a list, each with its groups, prefixes, `restrict_tools` and model.
  - Each allow-from entry has a **Restrict tools** on/off toggle and a separate **Allowed tools** list (comma-separated). An unrestricted entry shows "all tools". A restricted entry with an empty list saves `restrict_tools: []` and shows as "No tools". Confirming an empty **Allowed tools** list leaves the entry's restriction as it was: an unrestricted entry stays unrestricted, and a restricted one is left with no tools.
  - New allow-from entries start with `respond_to_mentions` on.
  - Changing a channel's **Type** clears its `id`, `url` and `token`. Switching back to the earlier type during the same edit restores them, as the web form does.
  - **Group chat history** must be empty (the default) or a whole number of at least -1 (`-1` disables it). Any other value shows an inline error and isn't applied.
- **Tasks**: every task setting, including enabled, trigger kind, timezone, overlap and missed-run policies, model, project, precompile and notify.
- **Projects**: adds, edits, and removes the projects the agent owns (`agents[].projects`): each project's target, issue filter, mode, how long finished jobs are kept, job reports through the agent's channels, and its job models: **Job model**, **Job fallbacks**, **Merge model**, **Merge fallbacks**, **Discuss model**, **Discuss fallbacks**, and **Unblock model** (the stuck-job watchdog), plus **Model balance** (`round_robin`, the default, or `random`: how a model list is balanced across new jobs), the same settings as the project's **Job models** card in the web UI and [`project_update`](/reference/mcp/projects#project-update). An empty row shows what it inherits from, such as "shared job model" or "agent's model". Fallbacks are comma-separated, and clearing a model also clears its fallbacks; **Unblock model** has no fallbacks. Saving checks the models the same way `project_update` does: an unknown or uninstalled provider, or fallbacks without their model, shows an error in the editor and nothing is saved, as does a **Model balance** other than `round_robin` or `random`. Saving `round_robin` removes the project's `model_balance` key.

Saving an agent runs config validation on the result, the same way [`aviary config`](#aviary-config) does. A new error blocks the save: the editor shows `Not saved: <field>: <message>` and nothing is written. A new warning is shown as `Warning: <field>: <message>` but doesn't block the save. Problems already in the config before the edit are ignored.

```
aviary configure agents
```

### aviary configure skills

Enable installed skills, and choose whether Aviary keeps its coding skills current when it updates and installs them for CLI providers set up later (`coding_skills.auto_update` and `coding_skills.install_new_clis`).

Press Enter on a skill to enable or disable it. Skills whose `aviary-skill.json` defines a `settings` schema, such as `himalaya` and `gogcli`, also show one field per setting (for example **Binary override** and **Allowed commands**), saved to `skills.<name>.settings` when you choose **Save**. List settings take comma-separated values, an empty field removes the setting, and Esc discards unsaved edits.

```
aviary configure skills
```

### aviary configure server

Configure server port and TLS options.

```
aviary configure server
```

Saving checks the values first, as [`aviary configure general`](#aviary-configure-general) describes.

### aviary configure browser

Configure browser automation settings.

```
aviary configure browser
```

Saving checks the values first, as [`aviary configure general`](#aviary-configure-general) describes.

### aviary configure scheduler

Configure task concurrency and whether new recurring prompt tasks are precomputed.

```
aviary configure scheduler
```

Saving checks the values first, as [`aviary configure general`](#aviary-configure-general) describes.

### aviary configure projects

Configure the Code Loop settings shared by every project of every agent (the top-level `projects:` section), the same settings as **System → Projects** in the web UI. Only values that differ from the defaults are saved. Also available as **Code Loop** in the `aviary configure` menu, and as `aviary configure code-loop`.

```
aviary configure projects
```

### aviary configure chat

Configure replies and reactions (the top-level [`chat:`](./config#chat) section): whether agents acknowledge messages with a reaction and with which emoji, and whether reactions and reply quotes are shown. Also available as **Chat** in the `aviary configure` menu.

```
aviary configure chat
```

Saving checks the values first, as [`aviary configure general`](#aviary-configure-general) describes.

### aviary configure notifications

Edit the notification preferences shared with the web UI's **Settings → Notifications** page (gear menu → **Settings** → **Notifications**): the master switch, delivery methods (in-app, system, and macOS Notification Center), each event type's on/off, style, and sound, repeated-failure handling, sound, and quiet hours. Changes are saved on the server, so the web page shows them the next time it loads, and changes made there show up here.

```
aviary configure notifications
```

---

## aviary config

Get or set a single value in `aviary.yaml` from the command line, git-style. With one argument it prints the value; with two it sets it and saves the file. Use [`aviary configure`](#aviary-configure) for the interactive editor.

```
aviary config <key> [value]
```

Get a value:

```
aviary config browser.profile_directory
aviary config server.port
```

Set a value:

```
aviary config browser.profile_directory Aviary
aviary config browser.binary /usr/bin/chromium
aviary config browser.cdp_port 9333
aviary config browser.reuse_tabs false
aviary config server.port 8080
aviary config models.defaults.model anthropic/claude-sonnet-5-5
aviary config scheduler.concurrency 4
```

**Keys** are the YAML field names from the [configuration reference](/reference/config), joined with dots. List items can't be addressed by index: `aviary config agents.0.name` fails with `cannot traverse into []interface {}`. Replace a whole list instead, for example `aviary config agents '[{name: a, model: anthropic/claude-sonnet-5-5}]'`.

**Values** are parsed as YAML, so `false` and `4` are stored as a boolean and a number, and a quoted or bracketed value can set a string, list or map. `null`, `~` and `""` unset the field, so its runtime default applies. A value that starts with `-` is read as a flag; put `--` before the arguments: `aviary config -- browser.profile_directory -work`.

**Getting** a key that isn't written in the file prints `not found`, even when it has a default (such as `browser.cdp_port`, or `models.defaults.model` on a fresh config): `aviary config` reads the file, not the effective settings. A boolean saved as `false` is also reported as `not found` when its field is omitted from the file at its zero value (such as `server.no_tls`). Lists and maps print in Go's `map[...]` form. Secrets written inline in the file are printed in plain text; keep secrets in the auth store and refer to them as `auth:<name>`.

**Setting** an unknown or misspelled key fails with an error such as `unknown config key "server.prot" (did you mean "port"?)`, exits non-zero, and leaves `aviary.yaml` unchanged.

**Setting** a value validates the updated config first. When the new value causes a configuration error that `aviary serve` would refuse to start with, such as `server.port 99999` or an agent whose model names an unknown provider, the errors are printed as `[ERROR] <field>: <message>`, `aviary.yaml` is left unchanged and the command exits non-zero. New warnings are printed but don't block the save. Errors the file already had don't block a set, so they can be fixed one key at a time. Credentials aren't checked; `aviary doctor` reports missing ones.

**Setting** a value changes only that key and keeps the file's comments, key order and formatting. It falls back to rewriting the whole file when the file is missing, isn't a YAML mapping, or a parent key of the one being set is a scalar or a list. The web UI and `aviary configure` still rewrite the whole file.

**Setting** a value keeps the previous file as `backups/aviary.yml.bak.1` next to `aviary.yaml`, rotating older copies up to `aviary.yml.bak.5`.

### aviary config convert-task-to-script

Turn precompile on for a prompt task, project task or prompt workflow and compile a Lua script for it. See [Precompiling Existing Prompt Tasks](/guide/scheduled-tasks#precompiling-existing-prompt-tasks).

```
aviary config convert-task-to-script [agent] <task>
```

### aviary config move-task-to-file

Move a task defined inline in `aviary.yaml` to `<task>.md` in the agent's `tasks/` directory. Only that task's entry is removed from `aviary.yaml`; the file's comments and formatting are kept. If `<task>.md` already exists, the task is written to `<task>-2.md` (and so on) instead of overwriting it. See [Migrating Inline Tasks](/guide/scheduled-tasks#migrating-inline-tasks).

```
aviary config move-task-to-file [agent] <task>
```

---

## aviary agent

Manage agents.

```
aviary agent <subcommand>
```

Agent-scoped commands take the agent's name, which may be omitted when only one agent exists (the built-in Code Loop agent does not count): the command then acts on that agent. With several agents, omitting it is an error that lists the agents to choose from.

### aviary agent list

List all configured agents and their current state.

```
aviary agent list
```

Prints the [`agent_list`](mcp/agents.md#agent-list) result: each agent's `id`, `name`, `model` and `state`. `state` is `running` while a prompt is in flight, `stopped` once the agent's runner has stopped, and `idle` otherwise.

### aviary agent run

Send a message to an agent and stream the response.

```
aviary agent run [name] [message] [flags]
```

With a single agent, `aviary agent run "hello"` sends `hello` to it; with `--file`, the name alone may be omitted too.

| Flag | Default | Description |
| --- | --- | --- |
| `--file <path>` | | Read the prompt from a file instead of inline |
| `--bare` | `false` | Run without any system prompt, rules, memory, or tool preamble |
| `--history` | `true` | Include prior session history in the prompt |
| `--output-format <format>` | `text` | `text` prints the reply; `json` prints one JSON event per line as the run goes: `message`, `tool_call`, `tool_result` (paired by `id`), `file_change`, `media`, and `error`. A failed run prints its `error` event on stdout, nothing on stderr, and exits with status 1 |
| `--workdir <dir>` | | Grant the run's file tools and `exec` this directory for the run only, without a `permissions.filesystem.allowedPaths` entry |
| `--session <name>` | `main` | The chat session to send to, by name |
| `--reply-to <message-id>` | | Reply to (quote) this message of the session; the agent sees the quoted message with the new one |

### aviary agent react

Add your emoji reaction to a message in one of an agent's chats, or remove it with `--remove`. A reaction added to one of the agent's messages is delivered to the agent as an event naming the message and the emoji, so 👍 can approve a proposal and ❌ reject it.

```
aviary agent react [name] <session-id> <message-id> <emoji> [--remove]
```

### aviary agent stop

Immediately stop all work in progress for an agent.

```
aviary agent stop [name]
```

The agent stays available afterwards; the next `aviary agent run` starts a fresh turn. A run cut short by the stop prints `agent run stopped` and exits non-zero.

### aviary agent template-sync

Sync embedded template files into an agent directory. Missing files are added; existing files are preserved.

```
aviary agent template-sync [name]
```

---

## aviary task

Manage scheduled tasks.

```
aviary task <subcommand>
```

### aviary task list

List scheduled tasks with their trigger, next run, and last result.

```
aviary task list [--json]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--json` | `false` | Print the raw task list as JSON |

### aviary task add

Add a scheduled task for an agent, or replace the task with the same name. The agent may be omitted when only one agent exists. A trigger is required: pass `--schedule`, `--every`, `--at`, `--days`, or `--start-at`.

```
aviary task add [agent] <name> <prompt> [flags]
```

```sh
aviary task add assistant standup "Summarize yesterday" --days mon-fri --at 09:00
aviary task add assistant digest "Send the digest" --every 2h --overlap skip
aviary task add assistant triage "Triage new issues" --project lsegal/aviary --at 02:00
```

Trigger flags, shared by `add`, `update`, and `preview`:

| Flag | Description |
| --- | --- |
| `--schedule <cron>` | Cron expression (5 fields, or 6 with leading seconds) |
| `--trigger <kind>` | Trigger kind: `once`, `interval`, `daily`, `weekly`, or `cron` |
| `--every <period>` | Interval period, such as `30m`, `2h`, or `1d` |
| `--at <HH:MM>` | Daily or weekly time of day; comma-separate several |
| `--days <days>` | Weekly days, such as `mon,wed,fri`; ranges such as `mon-fri` are expanded |
| `--timezone <zone>` | IANA timezone the trigger is evaluated in (default: local) |
| `--start-at <time>` | Time of a `once` trigger, or the earliest fire (RFC 3339 or `YYYY-MM-DDTHH:MM`) |
| `--overlap <policy>` | While a run is still active: `queue` (default) or `skip` |
| `--missed <policy>` | Fires missed while stopped or asleep: `skip` (default) or `run_once` |

Other flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--target <target>` | | Output delivery: `silent`, `session:<name>`, or `channel:<channel name>` |
| `--type <type>` | `prompt` | Task type: `prompt`, `script`, or `project` |
| `--project <owner/repo>` | | Watched project to run the prompt on as a Code Loop job; implies `--type project` |
| `--model <provider/model>` | | Model override for a project task (default: the project agent's model) |
| `--run-once` | `false` | Fire only once |

### aviary task update

Change fields of a scheduled task. Only the flags you pass change; pass an empty value (such as `--target ""`) to clear a field.

```
aviary task update <name> [flags]
```

Takes the trigger flags listed under [`aviary task add`](#aviary-task-add), plus:

| Flag | Description |
| --- | --- |
| `--prompt <text>` | New task prompt |
| `--target <target>` | Output delivery |
| `--watch <glob>` | File glob that triggers the task |
| `--run-once` | Fire only once |
| `--enabled` | Enable or disable the task (`--enabled=false` pauses it) |
| `--project <owner/repo>` | Watched project of a project task |
| `--model <provider/model>` | Model override for a project task (empty: the project agent's model) |

### aviary task preview

Show the next fires of a saved task, or of the trigger flags given without saving anything.

```
aviary task preview [name] [flags]
```

Takes the trigger flags listed under [`aviary task add`](#aviary-task-add), plus:

| Flag | Default | Description |
| --- | --- | --- |
| `--count <n>` | `3` | Number of fires to show (at most 20) |

### aviary task run

Run a scheduled task right now, ignoring its overlap policy.

```
aviary task run <name>
```

### aviary task stop

Stop running scheduled task jobs. Without an argument it stops every pending and running job; with one it stops only that task's jobs, named as `<agent>/<task>` or by task name.

```
aviary task stop [name]
```

### aviary task rm

Delete a scheduled task. Its session becomes a regular chat titled `<name> (archived)` and its run records stay on disk, detached from the task so a new task with the same name starts with no runs, unless `--delete-data` deletes both. Aliases: `remove`, `delete`.

```
aviary task rm <name> [--delete-data]
```

---

## aviary watch

Watch GitHub projects and fix ready issues with a CLI provider, in a one-off session isolated from your Aviary config. The session runs its own server against a temporary config and data directory that is removed when it ends; only the browser profile and provider credentials are shared, read in place. See [aviary watch](/guide/watch) and [Watch sessions](/guide/projects#watch-sessions).

```
aviary watch [TARGET ...] [--agent NAME] [--model M ...] [--model-balance round_robin|random] [--fallback M ...]
             [--concurrency N] [--interval D]
             [--delivery browser|poll|webhook] [--ready-state S]
             [--filter F ...] [--all-issues] [--manual] [--allowed-commenters LOGINS]
             [--yolo] [--no-merge] [--no-changelog]
             [--browser-vision] [--browser-visible] [--no-webui] [--no-tui]
```

With no `TARGET`, the current checkout's `origin` repository is watched. `--agent` runs the targets under an Aviary agent, whose model and fallbacks pick the jobs' CLI providers; without it a target runs under the agent that owns it, or `models.defaults`. `--model` sets the session's [job model override](/guide/projects#job-model-override), the shared `projects.model`, in place of that agent's model, and each `--fallback`, in the order given, sets `projects.fallbacks`. Repeating `--model` lists [several primary models](/guide/projects#several-primary-models) that new jobs are balanced across by `--model-balance` (`round_robin`, the default, or `random`). Without them, `AVIARY_WATCH_MODEL` and the comma-separated `AVIARY_WATCH_FALLBACKS` set them, and without those, `projects.model` and `projects.fallbacks` in your `aviary.yaml`. Models are `<provider>/<model>`, such as `claude/opus`, or the shorthand `claude:opus`, of a provider reached through a CLI that is installed; anything else is an error. `--provider` is a deprecated name for `--model`: it still works, prints `--provider is deprecated; use --model`, and is an error together with `--model`. Flags override the shared `projects:` settings for the session.

The session serves a minimal web UI, Code Loop and Scheduled Tasks only with no token prompt, on the first free `localhost` port from `server.port` up, and shows a TUI board in the terminal. The TUI's prompt chat (`c`, or `/` to type) talks to the Code Loop agent in the same session as the web board's prompt chat; `?` lists its keys. `--no-webui` serves no web UI; `--no-tui` prints the Code Loop log instead of the TUI. `--manual` starts the targets in [manual mode](/guide/projects#manual-mode): the session never searches them for issues, so jobs start only from queued work, scheduled prompts and agent tools, and the board's eye button switches a target back to watch mode. Ctrl+C, `SIGTERM` or `SIGHUP` stops and checkpoints running jobs, then removes the temporary directory; directories left by killed sessions are swept on the next start.

---

## aviary project

Manage Code Loop. Each subcommand calls the `project_*` tool of the same name with the same arguments, given as `--<field> <value>` flags; a leading positional argument fills the main field. See [Code Loop tools](/reference/mcp/projects).

```
aviary project status
aviary project add <target> [--agent NAME] [--runtime] [--mode watch|manual|inherit]
aviary project remove <target> [--runtime] [--delete_data]
aviary project update <target> --filter "label:bug -label:wip" | --reset_filter true | --mode watch|manual|inherit
aviary project filter check <target> --filter FILTER
aviary project refresh [target]
aviary project job list [--target T] [--status S] [--offset N] [--limit N]
aviary project job get|explain|retry|pause|resume|stop <number> [--target T]
aviary project job queue <gh-safe-merge|gh-discuss|gh-fix> --numbers N,N [--target T]
aviary project queue candidates <gh-safe-merge|gh-discuss> [--target T]
aviary project clone list|clear
aviary project unblock [number] [--target T]
aviary project issue comment <number> --text TEXT [--repository R]
aviary project issue create --text TEXT [--repository R] [--model M]
```

An unknown subcommand, such as `aviary project bogus`, fails with an `unknown command` error and exits 1, as it does for every command group; the group name alone prints its help.

`project remove --delete_data` also deletes the project's job records, job transcripts and the clones no job still uses, once its jobs have stopped; without it they stay on disk.

---

## aviary job

View job history and logs.

```
aviary job <subcommand>
```

### aviary job list

Show job history across all tasks, newest first, with each job's ID, task, status, trigger, and creation time.

```
aviary job list [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--task <name>` | | Only show runs of this task (`<agent>/<task>` or task name) |
| `--json` | `false` | Print the raw job list as JSON |

### aviary job logs

Show the captured output of a job run. For a project task's job this is its Code Loop run's log. Exits non-zero when the job does not exist.

```
aviary job logs <job-id>
```

---

## aviary auth

Manage authentication credentials.

```
aviary auth <subcommand>
```

### aviary auth login

Authorize with an AI provider. Supported providers: `anthropic`, `openai`, `gemini`, `github-copilot`.

`gemini` signs in with Google for the `google-gemini/*` models, which need a Gemini Code Assist **Enterprise** account. Google refuses individual accounts, and Aviary says so: `aviary auth login gemini` prints a note after signing in, and a `google-gemini/*` request from an individual account fails with the same explanation. With a personal Google account, use a Gemini API key (`google/*` models, `aviary auth set gemini:default <key>`) or the `agy` CLI instead.

```
aviary auth login <provider> [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--code <code>` | | Authorization code (skips interactive browser prompt) |
| `--pat <token>` | | GitHub personal access token for `github-copilot` (skips device flow) |

### aviary auth set

Store a credential (API key or token) by name.

```
aviary auth set <name> <value>
```

### aviary auth get

Show whether a credential is stored (value is masked).

```
aviary auth get <name>
```

### aviary auth list

List all stored credential names.

```
aviary auth list
```

### aviary auth delete

Remove a stored credential.

```
aviary auth delete <name>
```

---

## aviary browser

Control a Chromium browser via the Chrome DevTools Protocol (CDP). All subcommands share the following persistent flags.

```
aviary browser <subcommand> [flags]
```

**Persistent flags:**

| Flag | Default | Description |
| --- | --- | --- |
| `--browser-binary <path>` | _(auto-detected)_ | Path to a Chromium or Chrome binary |
| `--cdp-port <port>` | `9222` | Chrome DevTools Protocol debugging port |
| `--profile-directory <name>` | | Chrome profile directory name (e.g. `Default`, `Work`) |
| `--tab <id>` | | CDP tab ID returned by `browser open` |

`--browser-binary`, `--cdp-port` and `--profile-directory` override the `browser.binary`, `browser.cdp_port` and `browser.profile_directory` settings in `aviary.yaml`. They apply only when no Aviary server is running and the CLI runs the browser itself. A running server uses its own browser settings, so with a server running these flags fail with an error. Change the settings in `aviary.yaml` instead, or stop the server.

### aviary browser open

Open a URL in a new browser tab. Prints the tab ID for use with `--tab`.

```
aviary browser open <url>
```

### aviary browser tabs

List all open browser tabs.

```
aviary browser tabs
```

### aviary browser navigate

Navigate an existing tab to a new URL.

```
aviary browser navigate <url>
```

### aviary browser click

Click an element by CSS selector.

```
aviary browser click [flags]
```

| Flag | Description |
| --- | --- |
| `--selector <selector>` | CSS selector of the element to click |

### aviary browser type

Send keystrokes into an element.

```
aviary browser type [text] [flags]
```

| Flag | Description |
| --- | --- |
| `--selector <selector>` | CSS selector of the target element |
| `--text <text>` | Text to type |

### aviary browser fill

Fill text into an element (clears existing value first).

```
aviary browser fill [text] [flags]
```

| Flag | Description |
| --- | --- |
| `--selector <selector>` | CSS selector of the target element |
| `--text <text>` | Text to fill |

### aviary browser screenshot

Capture a screenshot of the current tab as a PNG.

```
aviary browser screenshot
```

### aviary browser wait

Wait for an element to become visible.

```
aviary browser wait [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--selector <selector>` | | CSS selector to wait for |
| `--timeout-ms <ms>` | `10000` | Wait timeout in milliseconds |

### aviary browser text

Extract normalized page text.

```
aviary browser text [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--selector <selector>` | | Optional CSS selector to scope extraction |
| `--max-length <n>` | `4000` | Maximum number of characters to return |

### aviary browser query

Extract structured element data by CSS selector.

```
aviary browser query [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `--selector <selector>` | | CSS selector |
| `--count <n>` | `20` | Maximum number of elements to return |
| `--max-length <n>` | `500` | Maximum text length per element |
| `--include-html` | `false` | Include outer HTML for each element |

### aviary browser eval

Evaluate a JavaScript expression in the current tab.

```
aviary browser eval <expr>
```

---

## aviary models

Inspect supported provider and model pairs.

```
aviary models [flags]
aviary models list [flags]
aviary models update
aviary models clis
```

| Flag | Description |
| --- | --- |
| `--provider <name>` | Filter results to a specific provider name |

The model catalog is published at `https://aviary.bot/providers/catalog.json` with every docs deploy. `aviary serve` downloads it on startup, and `aviary models update` downloads it on demand, caching it at `~/.config/aviary/cache/catalog.json`. A valid cached catalog is used in place of the one built into the binary; when there is none, or it does not parse, the built-in catalog is used. A failed download never blocks startup or changes the catalog in use.

---

## aviary tool

Run any [MCP tool](/reference/mcp/) by name from a terminal. Every tool the server exposes can be called this way, including the ones with no dedicated command; commands such as `aviary project` are shortcuts for the same calls.

```
aviary tool <name> [--field value ...] [--args '{...}']
aviary tool list
aviary tool <name> --help
```

`aviary tool list` prints every tool the server exposes with its description, sorted by name. `aviary tool <name> --help` (or `-h`) prints the tool's description, a usage line, and its flags, one per input field, with each field's type, whether it is required, and its description. `aviary tool` alone, or `aviary tool --help`, prints the command's help followed by the tool list.

```
aviary tool task_list
aviary tool agent_run --name assistant --message "Summarize today's notes"
aviary tool project_job_list --status running --limit 5
aviary tool session_create --args '{"agent": "assistant"}'
```

### Flags and the tool's schema

Each property of the tool's input schema becomes a `--<field>` flag, given as `--field value` or `--field=value`:

| Schema type | Flag value |
| --- | --- |
| `string` | Passed as is |
| `integer`, `number` | Parsed; a value that does not parse is an error such as `--limit must be an integer` |
| `boolean` | `--flag` alone means `true`; `--flag=false` or `--flag false` sets it explicitly |
| `array` | Comma-separated, such as `--numbers 12,15,18`; each item is trimmed, empty items are dropped, and items are parsed by the array's item type. Items cannot contain commas; use `--args` for those |
| `object` | Not supported as a flag; set it through `--args` |

A flag the schema does not declare fails with `unknown flag --<field> for tool "<name>"`, and an argument that is not a flag fails with `unexpected argument`. A required field missing from both the flags and `--args` fails with `--<field> is required` before the tool is called.

### Merging `--args`

`--args` takes a JSON object (`--args '{...}'` or `--args='{...}'`) and is the way to pass objects, arrays whose items contain commas, or any payload easier to write as JSON. Flags and `--args` can be combined and repeated: they are merged into one payload in the order given, and a later one wins for the same field, so `--limit 5 --args '{"limit": 10}'` sends `10` and `--args '{"limit": 10}' --limit 5` sends `5`. A repeated flag keeps only its last value; repeating an array flag does not append. Keys in `--args` are not checked against the tool's flags: a key the tool does not accept is rejected by the server's schema validation when the tool is called.

### Global flags

The [global flags](#global-flags) `--server`, `--token`, `--config` and `--data-dir` are accepted anywhere on the command line, before or after the tool name, in either the `--flag value` or `--flag=value` form. They configure the CLI's connection and are never passed to the tool, so a tool field with the same name, such as `config_save`'s `config`, cannot be set with that flag; use `--args` instead.

### Errors and session-only tools

When the tool fails, `aviary tool` prints only its error message on stderr and exits with status 1, as described under [Exit Status](#exit-status). On success it prints the tool's result on stdout.

Some tools work only inside an agent session, such as the [`file_*` tools](/reference/mcp/files-and-notes), and always fail when called directly from a terminal. Run them in an agent's session with [`agent_run_script`](/reference/mcp/agents#agent-run-script):

```
aviary tool agent_run_script --agent <name> --script 'print(tool.file_read({ path = "README.md" }).content)'
```
