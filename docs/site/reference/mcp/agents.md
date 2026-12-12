# Agent Tools

Agent tools manage the lifecycle and execution of configured agents — listing them, sending prompts, running scripts, and editing configuration.

Most of these tools require the `full` permissions preset (or explicit allowlist inclusion) because they expose agent management and config mutation capabilities.

---

## agent_list

List all configured agents and their current runtime state.

**Arguments:** none

**Returns:** JSON array of agent state objects.

```json
[
  {
    "id": "assistant",
    "name": "assistant",
    "model": "anthropic/claude-sonnet-4-6",
    "state": "idle"
  }
]
```

`state` is the agent's live runtime state:

- `running`: a prompt is in flight.
- `stopped`: the agent's runner has stopped.
- `idle`: otherwise.

The Overview page's agent badges show the same state.

---

## agent_run

Send a message to an agent and stream the response. This is the primary tool for interacting with a configured agent. The agent must be configured or built in, and an unknown name is an error. An unknown `session` name creates that session.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes* | Agent name. Required unless `session_id` is provided. |
| `message` | string | yes | The prompt to send |
| `session` | string | | Session name; defaults to `"main"` |
| `session_id` | string | | Session ID to resume instead of looking up by name |
| `file` | string | | Local file path to attach to the message |
| `media_urls` | string[] | | Attachments: image URLs (data URLs or remote URLs) and text file data URLs (`data:text/plain;name=<file>;base64,...`), whose text is given to the model inline. Channel attachments arrive as `file://` URLs under Aviary's media directory: text files are inlined (truncated past 32 KB), PDFs are sent as documents where the provider supports them, and other files are left for the agent to open by path |
| `bare` | bool | | Skip system prompt, rules, memory, and tool preamble |
| `history` | bool | | Include prior session messages (defaults to `true`, `false` when `bare=true`) |
| `include_tool_progress` | bool | | Emit tool-call events in MCP progress notifications (for streaming UIs) |
| `workdir` | string | | Absolute directory the run's file tools and `exec` may use for this call only, without a `permissions.filesystem.allowedPaths` entry; relative paths and `exec`'s default `cwd` resolve against it |
| `reply_to` | string | | ID of a message in the session that this message replies to. The message is stored with a `reply_to` quote, and the agent sees the quoted message's ID and text before the prompt. On a Discord or Signal session, the agent's answer is sent as a native reply to the quoted message when that message came from or was sent to the channel. An ID not in the session is an error |

**Returns:** The agent's full text response. On error, returns an error result with `isError: true`. A run stopped before it finishes (by `agent_stop`, `session_stop`, or a stop message) also returns `isError: true`, with any partial reply followed by `agent run stopped`.

**Streaming:** When the caller provides an MCP progress token, text chunks and (optionally) tool events are emitted as `ProgressNotification` messages before the final result is returned. Tool events are prefixed `[tool]`; media URLs are prefixed `[media]`.

**Stop shortcut:** Sending `/stop` as the `message` cancels any active work in the session instead of starting a new run.

---

## agent_stop

Immediately cancel all work in progress for an agent across all sessions, or only one session's work when `session` or `session_id` is given. It never creates a session: an unknown agent or `session` name is an error. The agent stays available: the next `agent_run` starts a fresh turn.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes | Agent name |
| `session` | string | | Name of the only session to stop |
| `session_id` | string | | ID of the only session to stop; takes precedence over `session` |

**Returns:** Text confirmation (e.g. `agent "assistant" stopped`).

---

## agent_run_script

Run an embedded Lua script directly against the agent's tool sandbox without invoking the LLM. Useful for deterministic automation and compiled task scripts. As with `agent_run`, an unknown agent is an error.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `script` | string | yes | Lua source code |
| `agent` | string | | Agent name; defaults to the current session's agent |
| `session` | string | | Session name; defaults to `"main"` |
| `session_id` | string | | Session ID to run in |

**Script environment:**

- `tool.<name>({ ... })` — call any tool available to the agent
- `environment.agent_id` — current agent ID
- `environment.session_id` — current session ID
- `environment.task_id` — task ID (when called from a task)
- `environment.job_id` — job ID (when called from a job)

**Returns:** Text output captured from the script.

---

## agent_get

Return the full configuration for a named agent.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes | Agent name |

**Returns:** JSON object containing the full `AgentConfig` for the agent.

---

## agent_add

Add a new agent to the configuration. Creates the agent's data directory and syncs the default template files.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes | New agent name (must be unique) |
| `model` | string | | Model ID (e.g. `anthropic/claude-sonnet-4-6`), or several interchangeable primary models separated by commas, each optionally followed by `*<weight>` (e.g. `claude/opus,codex/gpt-5*2`). Chats pick one per prompt; see [Model lists](/reference/config#model-lists) |
| `model_balance` | string | | How a `model` list is balanced across prompts: `round_robin` (default) or `random` |
| `fallbacks` | []string | | Ordered fallback model IDs, tried only once every primary is out of quota or failing |

**Returns:** Text confirmation.

**Side effects:** Creates `~/.config/aviary/agents/<name>/`, syncs template files, writes updated `aviary.yaml`.

---

## agent_update

Update fields of an existing agent's configuration.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes | Agent name to update |
| `model` | string | | New model ID, or a comma-separated list of primaries with optional `*<weight>` suffixes, as for `agent_add` |
| `model_balance` | string | | New balance for a `model` list: `round_robin` or `random` |
| `fallbacks` | []string | | New fallback list |

**Returns:** Text confirmation.

**Side effects:** Writes updated `aviary.yaml`, reconciles running agent state.

---

## agent_delete

Remove an agent from the configuration. Without `delete_data` the agent is only deregistered: its data directory stays, so adding an agent with the same name brings it back.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes | Agent name to remove |
| `delete_data` | boolean | no | `true` also deletes the agent's data directory: `AGENTS.md`, `MEMORY.md`, `memory/`, `notes/`, sessions, run history, task files and other files |

**Returns:** Text confirmation.

**Side effects:** Removes agent entry from `aviary.yaml`, and with `delete_data` its data directory.

---

## agent_template_sync

Sync the embedded agent template files into an agent's data directory. Missing files are created; existing files are preserved; markdown files are updated only within the `Synced by Aviary` section.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |

**Returns:** Text confirmation.

---

## agent_rules_get

Read the `RULES.md` file for an agent. The name must be a configured agent, matched case-insensitively. An agent that isn't configured fails with `agent "x" not found`; a directory left behind by a removed agent does not count. A blank name fails with `agent name is required`.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | string | yes | Agent name |

**Returns:** Text content of the agent's `RULES.md`, or empty string if none exists.

---

## agent_rules_set

Write (create or replace) the `RULES.md` file for an agent. The name must be a configured agent, matched case-insensitively. An agent that isn't configured fails with `agent "x" not found` and nothing is created; a directory left behind by a removed agent does not count. A blank name fails with `agent name is required`.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `content` | string | yes | Markdown content |

**Returns:** Text confirmation.

**Side effects:** For a configured agent only, creates or overwrites `~/.config/aviary/agents/<name>/RULES.md`.

---

> **Agent file management** (`agent_file_list`, `agent_file_read`, `agent_file_write`, `agent_file_delete`, `agent_file_rename`) has moved to [Files and Notes Tools](./files-and-notes).
