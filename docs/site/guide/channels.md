# Channels

Channels are a core part of Aviary. They connect an agent to the communication systems where conversations already happen, so the same agent can answer in the control panel, over MCP, or inside a team chat.

Currently supported channel systems are:

- Slack
- Discord
- Signal

You can configure channels either in `aviary.yaml` or in the control panel's **Channels** sidebar section, below **Code Loop** under each agent.

## The Channels Section

Each agent's **Channels** section lists its channels:

- **+** on the **Channels** row adds a channel: give it a name and a type. It starts disabled, its settings open next, and its own chat session is created right away.
- Clicking a channel opens its conversation in the normal chat UI: the channel's own session first, plus any conversations the channel received from other chats. The gear in the header opens the channel's settings, the only place a channel is edited.
- A channel's **…** menu offers **Edit** (its settings), **Rename** and **Remove**. Renaming keeps its session and history, and tasks and reports that deliver to it follow the new name. Changing the **Integration ID** or **Channel ID** in its settings also keeps them: the channel's session and history move to the new ID. Changing its **Type** keeps them the same way: the channel's own session and history move to the new type's key. Conversations the channel received from the old service are archived as regular chats under **Chats**. In the settings form, changing **Type** clears the type-specific connection fields, such as tokens and the Signal daemon address, so one service's secret never lands in another's field; switching back to the previous type restores them. Removing offers **Delete session data and files**, checked by default, which deletes its sessions with their messages and media; unchecked keeps them with their history as regular chats under **Chats**.

Channel sessions live under their channel, not under **Chats**.

With no channel picked, the **Channels** page shows an overview:

- **Summary**: how many channels the agent has and how many are enabled, the messages received in the last 24 hours, the workflows and how many are running. **Add channel** and **Add workflow** sit in the header. **Add workflow** asks which channel the workflow watches, then opens that channel's Workflows tab.
- **Channels**: a card per channel with its type, whether it's enabled, its last activity, its messages in the last 24 hours and its workflow count. From a card you can open the chat, open its settings, or enable and disable it.
- **Workflows**: every workflow of the agent as a card, with its active or paused state, its last run's result and the running animation.
- **Recent messages**: each channel's latest messages, under a heading that opens that channel's chat. Each row shows the sender's name, how long ago it was sent, its attachments and the workflow that handled it. A long message fits one line: hover it to read it all, or click it to expand it. Search filters the messages across channels.

Senders are named by the latest name the channel has seen for them, so a message that only recorded a phone number, such as a Signal contact's first message before their profile name arrived, still shows their name. Phone numbers and IDs are never shown; a sender the channel only knows by ID is labelled **Unknown sender**.

For the exact `agents[].channels` schema, see the [Configuration Reference](/reference/config#agents-channels).

## Channel Basics

Multiple channels can be attached to one agent. Each channel can override the agent's model, disable additional tools, and apply sender-specific rules.

```yaml
agents:
  - name: lobby
    model: anthropic/claude-sonnet-4-6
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
```

Shared channel behavior:

- `id` is Aviary's configured integration name for that channel connection, not the remote platform's workspace or channel ID. The channel's own session is keyed by its type and `id`, and its session files are named after them. Two channels of the same type whose IDs differ only in letter case, such as `Alerts` and `alerts`, fail validation with `duplicate channel id`. Every channel needs an `id`, including a disabled one, so saving a channel with an empty `id` fails validation with `channel id is required`.
- `name` is the channel's display name, and the name delivery targets pick it by. It defaults to the `id`.
- `deliver_to` is the conversation the channel's own session sends to: a Slack or Discord channel ID, or a Signal number or group ID. Without it, messages delivered to the channel stay in Aviary.
- `disabled_tools` can only restrict what the agent already has permission to use.
- `allow_from` controls which senders and group contexts are allowed to reach the agent.
- Channel-level `model` and `fallbacks` override the agent defaults for messages arriving through that channel.
- `show_typing` applies to Signal typing notifications and the Slack "is working" agent session indicator. Discord does not support it.
- `send_read_receipts` applies to Signal only. Slack and Discord ignore it, so the settings form shows **Send read receipts** only for Signal channels.
- An `allow_from` entry's `restrict_tools` narrows the agent's tools for matching messages. An empty list (`restrict_tools: []`) gives matching senders no tools; leaving the field out keeps the agent's tools.
- An `allow_from` entry without `respond_to_mentions` keeps it `false` when the settings form saves; saving never turns it on for you. Entries added with **+ Add Entry** start with **Respond to @mentions** checked. See the [Configuration Reference](/reference/config#agents-channels) for what it does.

### Settings Form Checks

The channel settings form checks these fields before it saves:

- **From** is required on every **Allow From** entry. Enter `*`, a user ID or a phone number, or remove the entry.
- **Group chat history** must be a whole number of at least `-1`. Leave it empty to use the default.

Either problem shows an inline error next to the field, and **Save Changes** is blocked with a message naming the agent, channel and entry, such as `Settings not saved. lobby / Team Slack, Allow From entry 2: From is required. …`. Entries are never dropped silently.

Signal channels have their own checks; see [Signal](#signal).

### Attachments

Slack, Discord, and Signal handle files sent with a message the same way. Every attachment is saved under Aviary's data directory in `media/incoming/<channel type>/`, up to 50 MB each.

- Images up to 8 MB go to the model as images.
- Every other file appears in the message as a placeholder with its name, type, size, and saved path, such as `[file attached: log.json (application/json, 1.2 MB) saved at /path/to/log.json]`. The agent can open it there with its file tools.
- Text files (`text/*`, JSON, XML, YAML, CSV, logs) are also given to the model inline, up to 32 KB. Longer files are truncated with a pointer to the saved path.
- PDFs go to the model as documents on providers that read them natively: Anthropic, Gemini, and OpenAI (`openai` and `openai-codex`) models that take file input. On OpenAI-compatible endpoints such as Ollama and vLLM, older OpenAI models, and CLI agents, the agent gets the saved path.
- Session history keeps the placeholder, not the file's contents.
- Images from earlier messages stay visible to the model. When a turn's request is rebuilt from session history, the latest images (up to 4) from your earlier messages are attached again to the current message, oldest first, with a note telling the model they come from earlier in the chat. That happens on providers without a resumable server-side conversation, such as Anthropic, and in CLI sessions that start fresh after the first turn, an idle timeout, a restart, or a failed resume. Text files and documents are not sent again, images the agent sent are not replayed, and the current message's own images are not duplicated.
- Voice notes and other audio are transcribed with a local whisper.cpp engine, and the transcript is added before the placeholder as `[voice message 0:12, transcribed]: …`. See [Voice Messages](./voice.md).

### Replies and Reactions {#replies-and-reactions}

Replies and reactions work across Aviary and the channel in both directions, on Slack, Discord, and Signal:

- **Replies into Aviary:** a native reply in the channel to a message Aviary has stored arrives as a reply quote (`reply_to`), shown above the message in the [web chat](./sessions-conversations#replies-and-reactions).
- **Agent answers:** the agent's answer to a channel message goes out as a native reply: a message reference on Discord and a quote on Signal. Slack answers in the message's thread, as before.
- **Reactions into Aviary:** a reaction in the channel is stored on the message and shows as a chip in the web chat. A reaction on one of the agent's messages is also delivered to the agent, so 👍 or ❌ can approve or reject what it proposed, when the channel's **Deliver reactions to agent** setting (`react_to_emoji`) is on. It is on by default.
- **Reactions out of Aviary:** a reaction you or the agent add in Aviary is sent to the channel as a native reaction. A reaction that came from the channel is never echoed back to it.

**Deliver reactions to agent** was previously labelled **React to emojis** in the channel settings.

## Workflows

A workflow is a channel automation that works like a [scheduled task](./scheduled-tasks.md), but runs when a message arrives on the channel instead of on a schedule. For example, a workflow can triage every message containing "crash" in a Slack channel and reply in the same conversation. When an active workflow matches a message, it handles the message instead of the agent's normal chat reply.

Manage a channel's workflows in its settings, on the **Workflows** tab, and follow their runs from the cards above the channel's chat. See the [Workflows guide](./workflows.md) for setup, reply behavior, run history, examples and the YAML shape.

## Slack

Slack setup depends on five pieces:

- A Slack app is the container for the integration. It is where you configure permissions, events, and tokens.
- A bot is the automated Slack user created by that app. This is the thing that appears in channels and can reply to messages.
- A bot token is the secret Aviary uses to act as that bot. It starts with `xoxb-`.
- An app-level token is the secret Aviary uses to keep a live connection to Slack itself. It starts with `xapp-`.
- Socket Mode is Slack's name for that live connection. Instead of Slack calling a public web server on the internet, Aviary opens an outbound connection to Slack and listens there. That is why Aviary can work without you setting up a public webhook URL.

For Aviary, Slack uses two values:

- `token`: the Slack Bot token (`xoxb-...`) used for posting messages and reading channel context
- `url`: the Slack App-Level token (`xapp-...`) used for Socket Mode

The channel `id` is Aviary's own name for this Slack connection, not a Slack workspace ID or Slack channel ID. Use a stable name such as `workspace-bot`, `alerts-bot`, or `main-workspace`.

### Before You Start

You usually need to be a workspace admin, app manager, or someone allowed to install apps in the Slack workspace.

### Get The Slack Tokens

1. Go to [Slack app management](https://api.slack.com/apps).
2. Click **Create New App**.
3. Choose **From scratch**.
4. Give the app a name like `Aviary` and choose the Slack workspace where you want the bot to live.
5. Open **OAuth & Permissions**.
6. Under **Bot Token Scopes**, add the permissions Aviary needs. A practical starting set is `chat:write`, `channels:history`, `groups:history`, `channels:read`, `groups:read`, `users:read`, `app_mentions:read`, `reactions:read`, and `reactions:write`. The two `reactions:` scopes let Aviary receive reactions and add its own; see [Replies and Reactions](#replies-and-reactions).
7. Still on **OAuth & Permissions**, click **Install to Workspace** or **Reinstall to Workspace**.
8. After installation, copy the **Bot User OAuth Token**. This is the value that starts with `xoxb-`. Put that into Aviary's `token` field.
9. Open **Socket Mode** in the Slack app settings and turn on **Enable Socket Mode**.
10. If Slack asks for an app-level token while enabling Socket Mode, create one. If not, open **Basic Information**, scroll to **App-Level Tokens**, and click **Generate Token and Scopes**.
11. Name the token something recognizable like `aviary-socket`.
12. Grant it the `connections:write` scope.
13. Copy the generated token that starts with `xapp-`. Put that into Aviary's `url` field.

At that point you have the two Slack secrets Aviary needs.

### Finish The Slack Setup

Your Slack app should also have:

- Socket Mode enabled
- Event Subscriptions enabled, including channel and direct message events, the `app_mention` event, the `reaction_added` and `reaction_removed` events, and the `agent_session_stopped` event
- The app installed to the workspace
- The bot invited to any channels you want it to read or answer in

If the bot should respond when you type something like `@Aviary hi` in a channel, Slack must be configured to deliver `app_mention` events to the app.

If you want the bot to work in a channel like `#alerts`, invite it there in Slack the same way you would invite a teammate.

### Enable The Stop Control

While Aviary works on a reply in a Slack thread, it marks that thread's [agent session](https://docs.slack.dev/ai/agent-sessions/) as processing. Slack then shows "is working" with a **Stop** control. Pressing **Stop** cancels the run in that thread only. Runs in other threads, channels, and DMs keep going. Aviary keeps any partial reply, adds "Stopped." to it, and clears the working status. The next message in the thread starts a normal new run.

To turn this on:

1. In the Slack app settings, open the **Agent** tab and switch the app from the assistant view to the agent view (`agent_view`). Slack only offers Stop for agent sessions. This switch cannot be undone, and an existing app may need its manifest re-applied and admin re-approval.
2. Under **Event Subscriptions** → **Subscribe to bot events**, add `agent_session_stopped`.
3. Make sure the bot has the `chat:write` scope. Both `agents.sessions.setStatus` and `agent_session_stopped` use it.
4. Reinstall the app to the workspace if Slack asks you to.

Without the `agent_session_stopped` subscription, Slack still shows the working indicator, but hovering it says "Stop isn't available for this agent". Aviary logs Slack's `missing_agent_session_stopped_event_subscription` warning to the Slack channel log when this happens.

### What Goes Into Aviary

- `token`: your `xoxb-...` Bot User OAuth Token
- `url`: your `xapp-...` app-level token for Socket Mode
- `id`: any stable name you want Aviary to use for this Slack connection

Example:

```yaml
agents:
  - name: lobby
    model: anthropic/claude-sonnet-4-6
    channels:
      - type: slack
        id: workspace-bot
        url: xapp-your-app-level-token
        token: xoxb-your-bot-token
        allow_from:
          - from: "*"
            allowed_groups: "#alerts"
            respond_to_mentions: true
```

Slack-specific notes:

- `allow_from[].from` accepts raw Slack user IDs or human-friendly names such as `alice` or `@alice`.
- `allow_from[].allowed_groups` accepts raw Slack channel IDs or human-friendly names such as `alerts` or `#alerts`.
- Slack apps connected through Events API and Socket Mode cannot emit classic typing notifications. When `show_typing` is enabled, Aviary marks the thread's Slack agent session as processing instead, which shows "is working" with a Stop control. See [Enable The Stop Control](#enable-the-stop-control).
- Reactions need the `reactions:read` and `reactions:write` scopes and the `reaction_added` and `reaction_removed` event subscriptions. Reactions on any message Aviary stored are routed, including replies inside a thread, not just the thread's first message. Reinstall the app after adding scopes.
- `users:read` is required if you want Aviary to resolve Slack user names and support name-based routing instead of raw user IDs only.
- In the control panel, a Slack channel's settings include a **Browse Channels** action that validates the bot token and lists the channels visible to the app, with their IDs. The list is for reference only: picking a channel there does not fill in anything. Copy a channel's ID into **Deliver to** or **Allowed Groups** yourself.

### Common Confusions

- If you only have an `xapp-...` token, you are missing the bot token. Aviary needs both.
- If you only have an `xoxb-...` token, Aviary can identify the bot but cannot hold the live Slack connection. You still need Socket Mode and the `xapp-...` token.
- If the bot is installed but does not answer in a channel, it is often because the bot was never invited to that specific Slack channel.

## Discord

Discord uses a single bot token from the [Discord Developer Portal](https://discord.com/developers/applications).

To make Discord work end to end:

1. Create a new Discord application and add a bot user.
2. Copy the bot token and store it directly in `token` or via an auth reference.
3. In the bot settings, enable the **Message Content Intent** so Aviary can read guild-channel message text.
4. Invite the bot to your server:
  - Open **OAuth2 > URL Generator** in the Discord Developer Portal.
  - Under **Scopes**, enable `bot`.
  - Under **Bot Permissions**, enable `View Channels`, `Read Message History`, `Send Messages`, and `Add Reactions`.
  - Copy the generated URL, open it, choose the target server, and authorize the bot.
  - If you prefer to build the URL yourself, use `https://discord.com/oauth2/authorize?client_id=<application-client-id>&scope=bot&permissions=68672`.
5. Turn on Developer Mode in Discord so you can copy user IDs, server IDs, and channel IDs.

To complete the invite successfully, your Discord user must be allowed to add bots to that server, which usually means having **Manage Server** or equivalent admin rights.

After the bot is installed, make sure it can access the specific channels you want Aviary to read or answer in. On private or restricted channels, you may need to open the channel's permissions and explicitly grant the bot `View Channel`, `Read Message History`, `Send Messages`, and `Add Reactions` there too.

Example:

```yaml
agents:
  - name: discord-lobby
    model: anthropic/claude-sonnet-4-6
    verbose: true
    channels:
      - type: discord
        token: auth:discord:default
        id: ops-guild
        disabled_tools:
          - exec
        allow_from:
          - from: "*"
            allowed_groups: "234567890123456789"
            respond_to_mentions: true
```

Discord-specific notes:

- `token` is the bot token.
- `id` is Aviary's configured integration name for that Discord connection, not a Discord channel ID.
- `from` uses a Discord user ID.
- `allowed_groups` is a comma-separated list of Discord channel IDs, or `*` to allow any matched guild channel.
- Direct messages do not need `allowed_groups`; server channels do.
- Aviary asks Discord for the guild and direct-message reaction intents so it receives reactions. They are not privileged, so there is nothing to enable in the Developer Portal for them; only **Message Content Intent** needs turning on.
- The agent's answer to a message is sent as a native reply that references it.

## Signal

Aviary connects to Signal via [signal-cli](https://github.com/AsamK/signal-cli). Install `signal-cli` and register or link your account before configuring this channel.

```bash
# Register a new number with Signal
signal-cli -a +15551234567 register
signal-cli -a +15551234567 verify <code>

# Or link to an existing Signal account as a secondary device
signal-cli link -n "Aviary"
```

Once registered, add the channel using the phone number as the `id`:

```yaml
agents:
  - name: assistant
    channels:
      - type: signal
        id: "+15551234567"
        allow_from:
          - from: "+19995550100"
```

Aviary launches and manages `signal-cli` automatically. The `signal-cli` binary must be on your `$PATH`.

If you are already running `signal-cli` as a daemon on a known TCP port, point Aviary at it with `url` to avoid a second process:

```yaml
      - type: signal
        id: "+15551234567"
        url: "127.0.0.1:7583"
```

Signal-specific notes:

- `from: "*"` matches any sender; a specific phone number matches only that sender.
- `allowed_groups` restricts to specific group IDs. Without it, only direct messages match.
- `mention_prefixes` filters group messages by text pattern.
- `exclude_prefixes` silently drops matching messages before any other rule applies. Every enabled entry's exclusions apply to all senders, whatever the entry order, so an entry can set only `exclude_prefixes`.
- Reactions pass through `allow_from` the same as messages: a reaction from a sender or group the rules don't allow is dropped. Aviary no longer copies a user's reaction back onto the agent's message.
- The agent's answer to a message is sent as a native reply that quotes it.
- By default, group mention filtering applies only to group messages. Set `mention_prefix_group_only: false` if you also want direct messages to require a prefix match.

Signal settings are checked both inline in the settings form and by `aviary config` validation:

- **Error:** a Slack token (`xapp-…` or `xox…-`) in the daemon address (`url`). This usually means the channel was switched from Slack and still holds its token.
- **Warning:** an `id` that is not an E.164 phone number, such as `+15551234567`.
- **Warning:** a daemon address that is not `host:port`, such as `127.0.0.1:7583`.
- **Warning:** a `token` set on a Signal channel. Signal does not use one, so remove it.

A plain string in `allow_from` is shorthand for `{ from: "<string>" }`:

```yaml
allow_from:
  - "+15551234567"
  - from: "U9876543210"
    allowed_groups: "*"
    respond_to_mentions: true
```

## Delivery Targets

Anything that sends to a channel picks it by name with `channel:<name>`: scheduled task delivery (`target`), project reports (`reports.targets`), and tasks an agent schedules from a channel conversation. The message lands in the channel's own session, which sends it on to the channel's `deliver_to` conversation.

```yaml
agents:
  - name: lobby
    channels:
      - type: slack
        id: workspace-bot
        name: Team Slack
        deliver_to: C0123456789
    tasks:
      - name: daily-summary
        schedule: "0 9 * * *"
        target: channel:Team Slack
        prompt: Summarize yesterday's alerts.
```

Older configs are migrated when they load: a `<channel-type>:<configured-id>:<delivery-id>` target, or a `session:` target naming one of a channel's sessions, becomes `channel:<name>`, and a channel with no `deliver_to` takes the target's conversation.
