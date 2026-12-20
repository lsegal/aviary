# Session Tools

Session tools manage the conversation history between agents and their callers. Each agent can have multiple named sessions; sessions persist messages, and a channel's sessions deliver output to that channel.

---

## Sessions and Identifiers

A **session** is an ordered log of messages between one agent and one caller. Each session has:

- **`id`** — a stable identifier: `main` for Main Chat, and `sess_<timestamp>_<n>` for sessions made with `session_create`. Use it when calling tools that accept `session_id`
- **`name`** — a human-readable label (`"main"` for Main Chat; the same as `id` for sessions made with `session_create`)
- **`type`** — the kind of session, such as `main` for Main Chat or `user` for a created chat
- **`title`** — the display name, set by `session_rename` or generated from a new chat's first prompt; absent until then. An untitled chat is named by its next prompt
- **`last_message_at`** — when the last user or assistant message was sent; absent for an empty session
- **`deletable`** — whether `session_remove` may delete the session. The `"main"` session is permanent: it can only be emptied with `session_clear`

The `"main"` session is created automatically on first use. Additional sessions can be created explicitly with `session_create`.

Message roles follow the standard LLM convention: `user`, `assistant`, and `tool`.

---

## session_list

List all sessions for an agent, leaving out hidden sessions and the sessions of its channels (see [Channel Sessions](#channel-sessions)). Creates the `"main"` session if it does not exist. The agent must be configured or built in; its name matches case-insensitively, and an unknown name is an error.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |

**Returns:** JSON array of session objects.

```json
[
  {
    "id": "main",
    "agent_id": "assistant",
    "name": "main",
    "type": "main",
    "created_at": "2026-03-01T09:00:00Z",
    "updated_at": "2026-03-22T14:30:00Z",
    "last_message_at": "2026-03-22T14:30:05Z",
    "is_processing": false,
    "deletable": false
  }
]
```

---

## session_create

Create a new session for an agent. As with `session_list`, an unknown agent is an error.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |

**Returns:** JSON session object. It has the fields of a `session_list` entry except `is_processing` and `deletable`.

```json
{
  "id": "sess_1774189800000000000_1",
  "agent_id": "assistant",
  "name": "sess_1774189800000000000_1",
  "type": "user",
  "created_at": "2026-03-22T14:30:00Z",
  "updated_at": "2026-03-22T14:30:00Z"
}
```

The first prompt sent to a chat created this way names it: Aviary asks the agent's model for a short title from that prompt and stores it as the session's `title`, falling back to the prompt's opening words. A chat that is still untitled after its first prompt (for example, one sent with only an image) is named by its next prompt.

---

## session_messages

Return persisted messages for a session. Supports pagination and reverse ordering for efficient recent-history reads.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `session_id` | string | yes | Session ID |
| `id` | string | | Message ID; returns only that message |
| `limit` | int | | Maximum number of messages to return |
| `skip` | int | | Number of messages to skip (for pagination) |
| `order` | string | | `"asc"` (oldest first, default) or `"desc"` (newest first) |

**Returns:** JSON array of message objects. An unknown `session_id`, or an `id` that matches no message in the session, returns `[]` rather than an error.

```json
[
  {
    "id": "msg_1774189800000000000",
    "session_id": "main",
    "role": "user",
    "content": "Hello",
    "response_id": "msg_1774189805000000000",
    "timestamp": "2026-03-22T14:30:00Z"
  },
  {
    "id": "msg_1774189805000000000",
    "session_id": "main",
    "role": "assistant",
    "content": "Hi there!",
    "model": "anthropic/claude-sonnet-4-6",
    "timestamp": "2026-03-22T14:30:05Z"
  }
]
```

Every message has `id`, `session_id`, `role`, `content`, and `timestamp`. These fields are present only when they apply:

| Field | Description |
| --- | --- |
| `sender` | Who wrote the message: `id`, `name`, and `participant` (false for a user whose messages are kept only as context) |
| `media_urls` | Array of URLs of the message's media |
| `model` | Model that wrote an assistant message |
| `response_id` | On an answered user message, the ID of the reply |
| `workflows` | Workflows that handled a channel message in place of the agent's reply, each with `task_id`, `name`, and `job_id` when it has a run |
| `reply_to` | The message this one replies to: its `id`, `role`, `sender`, and the start of its `content` |
| `reactions` | Emoji reactions on the message, each with `emoji`, `by` (`user` or `agent`), `name` when known, and `timestamp` |
| `event` | `reaction` on a user message that delivered a reaction to the agent rather than text the user typed |

Use `order=desc` with `limit=20` to quickly recover recent context in resumed sessions or group chats.

---

## message_react

Add or remove the user's emoji reaction on a message. Reactions are stored with the message and listed in its `reactions`. A reaction added to one of the agent's messages is also delivered to the agent as an event that names the message and the emoji, so it can act on it, for example treating 👍 as approval and ❌ as rejection. The agent answers in the background, and an agent that has nothing to say answers `NO_REPLY`, which no chat shows.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `session_id` | string | yes | Session ID |
| `message_id` | string | yes | The message to react to |
| `emoji` | string | yes | The emoji |
| `remove` | bool | | Remove this reaction instead of adding it |

**Returns:** `{"message_id": "...", "reactions": [...], "delivered": true}`, where `delivered` is present when the reaction was sent to the agent.

---

## session_react

For agents: react to a message in the current chat, for example with 👍 to acknowledge an instruction instead of, or as well as, replying in text. The reaction shows under the message in the web UI and CLI, and as a native reaction on channels that support them. It fails when `chat.ack_reactions` is `false`.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `message_id` | string | | The message to react to; defaults to the message the agent is answering |
| `emoji` | string | | The emoji; defaults to `chat.ack_emoji` (👍) |
| `remove` | bool | | Remove the agent's reaction instead of adding it |

**Returns:** `{"message_id": "...", "reactions": [...]}`.

---

## session_history

Alias for `session_messages` with the same arguments and return shape. Prefer `order=desc` and `limit=20` for recent-context recovery.

---

## session_stop

Stop all in-progress work for a specific session. Without `session_id`, which session it stops depends on where it is called:

- **Within an agent run**, it stops the current session. `session` is ignored, so pass `agent` and `session_id` to stop another one.
- **Outside an agent run**, it stops the agent's session named `session`, or `main` when that is left out too. It never creates a session: an unknown name is an error.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes* | Agent name |
| `session_id` | string | | Session ID |
| `session` | string | | Session name (alternative to `session_id` outside an agent run) |

\* Optional only within an agent run when `session_id` is left out.

**Returns:** Text message with the count of runs stopped (e.g. `stopped 1 active run(s) in session "main"`), or `session "main" has no active work` when nothing is running.

---

## session_turn

Get what a session's running turn has streamed so far. The control panel uses it to restore a chat's typing indicator, tool calls, and partial reply when it opens mid-turn. The `/api/ws` stream sends the same state as `session_turn` events while the turn runs.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `session_id` | string | yes | Session ID |

**Returns:** JSON object with `agent_id`, `session_id`, `processing` (true while a turn runs), and `items`, in streamed order. Each item has one of `text` (partial reply text), `media_url`, or `tool` (`id`, `name`, `args`, `result`, `error`, `done`). Items are empty once the turn ends.

---

## session_remove

Permanently delete a session and all of its messages, stopping any in-progress work first. A reply that was still running is discarded.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `session_id` | string | yes | Session ID to delete |

**Returns:** Text confirmation.

**Side effects:** Removes the session file and its sidecar files from disk. This operation is irreversible.

**Errors:** Refuses to delete a permanent session such as `"main"` (`deletable: false` in `session_list`); clear it with `session_clear` instead.

---

## session_clear

Remove every message from a session, stopping any in-progress work first. The session keeps its `id`, `name`, `title`, and channel bindings, so task delivery targets and channels that point at it keep working. The model's stored conversation is dropped, so the next prompt starts fresh.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `session_id` | string | yes | Session ID to clear |

**Returns:** Text confirmation.

---

## session_rename

Set a session's display title. The session's `name` and `id` do not change, so channels and the `"main"` session still resolve to it.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `session_id` | string | yes | Session ID |
| `name` | string | yes | New display title |

**Returns:** Text confirmation.

---

## session_send

Send a plain-text assistant message to a session. If the session has a configured channel target, the message is also delivered there.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `content` | string | yes | Message text |
| `agent` | string | | Agent name |
| `session_id` | string | | Session ID (defaults to current session when called from within an agent run) |

**Returns:** Text confirmation.

**Side effects:** Appends the message to the session log. Delivers to any connected channel target.

---

## Channel Sessions

Each of an agent's channels owns its sessions: its own session, created with the channel and keyed by its type and ID, and the conversations it receives. They live under the channel, not in `session_list`.

### channel_sessions

List a channel's sessions: its own session first (where messages delivered to the channel by name land), then the conversations it received, most recent first.

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `channel` | string | yes | Channel name |

**Returns:** JSON array of sessions in `session_list`'s shape, each with `own` set on the channel's own session.

### channel_create

Add a channel to an agent and create its session. The channel starts disabled until its connection settings are filled in; its ID is derived from its name. A derived ID is lowercased and at most 64 characters long, since it names the channel's session file. It is unique among the agent's channels of that type, compared without regard to letter case: when it is taken, it gets a `-2`, `-3`… suffix, shortening the ID so the suffix stays within the 64 characters. If creating the session fails, the channel is removed from the config again, so a failed call leaves no channel behind.

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `name` | string | yes | Channel name, unique within the agent |
| `type` | string | yes | `"slack"`, `"discord"`, or `"signal"` |

**Returns:** JSON object with the new `channel` and its `session_id`.

### channel_rename

Rename a channel. Its session and history stay, and task and report targets that pick it by name follow the new name.

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `channel` | string | yes | Current channel name |
| `new_name` | string | yes | New channel name |

### channel_update

Enable or disable a channel. Disabled channels are not started and do not receive or send messages until re-enabled.

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `channel` | string | yes | Channel name |
| `enabled` | boolean | yes | `true` enables the channel; `false` disables it |

### channel_remove

Remove a channel and delete its [workflows](/guide/workflows). Task and report targets that pick it by name are cleared.

If a workflow's file can't be deleted, the tool returns an error and the channel stays configured, so you can retry the removal. Its sessions may already have been released as regular chats, or deleted with `delete_data`, by then.

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | yes | Agent name |
| `channel` | string | yes | Channel name |
| `delete_data` | boolean | no | `true` deletes its sessions with their messages and media; without it they are kept, with their history, as regular chats |
