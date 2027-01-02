# Control Panel

The Aviary control panel is a web UI served at `https://localhost:16677`. It provides a browser-based interface for every major operation: chatting with agents, editing configuration, monitoring jobs, and managing credentials.

Log in with the bearer token from `~/.config/aviary/token`. **Invalid token** means the server rejected the token. **Can't reach the server** and **The server returned an error** mean the token was not checked, for example during a restart; try again once the server is back.

Opening a page while signed out sends you to the login page and, once you sign in, back to that page; the login page carries it as `/login?redirect=<path>`. Only paths on the control panel's own origin are followed: an absolute URL, `//host`, `/\host` or `/login` itself is ignored, and you land on **Agents** (`/agents`), which is also where signing in goes when no page was requested. Visiting `/login` while already signed in goes straight into the app, to the requested page or `/agents`. If the token stops working mid-session, for example after `aviary token --new` rotates it, the next request that gets a 401 sends you to the login page, and signing in again returns you to the page you were on.

---

## Sidebar

The sidebar has two top-level sections:

- **Agents** — always expanded, listing every configured agent, with **+ Add Agent** at the end. Each agent's pages open under it: **Chats**, **Code Loop**, **Channels**, **Scheduled Tasks**, **Files** and **Agent Settings**. Moving from one agent to another keeps you on the same page.
- **System** — the instance's overview, and under it the instance's own pages: **Usage**, **Tools**, **Skills**, **Sessions**, **Models**, **Logs** and **Daemons**. The section starts collapsed; the overview lists every System page as a card.

The **gear** at the bottom left opens a menu of **Settings**, **Edit sidebar**, **Reload app** (reloads the page, for the installed app, which has no reload button of its own), **Restart** (a safe restart that waits for running jobs) and **Logout** (forgets the saved token and ends the browser's session: the server expires its session cookie, so the browser has no API access until someone signs in again; it opens a plain login page, so signing in afterwards lands on `/agents`).

On narrow screens the sidebar becomes a row of buttons along the top: one per agent plus **System**, or, with a single agent, that agent's pages plus **System**. The current section's pages, projects, tasks or channels show in a second row below it. Both rows stay on one line and scroll sideways instead of wrapping.

### Edit sidebar

**Edit sidebar** opens [Settings → Display](#settings-display) at its **Sidebar** section, which has two lists: **Agent pages** (**Pages** when there is only one agent) and **System pages**. Drag an item by its handle (on touch screens, long-press the row) and the other items slide aside to make room, or move it one place with its up and down buttons or the arrow keys on its handle. Each item's eye button hides or shows it. Changes save as you go and are stored on the server per user, so they follow you to other devices; another open tab or device shows them right away. If a save fails, because the server refuses it or it never reaches the server, the change is undone in the list and in the browser's copy, and an error toast says "Couldn't save sidebar settings; the change was undone." A failed **Reset sidebar** is reported the same way.

The **Pages** order is shared: every agent's pages in the sidebar, the collapsed rail and the top row on narrow screens all follow it. When pages are hidden, the sidebar offers **Show N hidden pages** to list them for the current visit. **Reset sidebar** restores the built-in order and shows every page again.

### Reordering a section's items

The items inside an agent's **Code Loop**, **Channels**, **Scheduled Tasks** and **Chats** sections can be put in any order, within their own section. Press an item and drag it: it follows the pointer and a line marks where it will land. On touch screens, long-press the item to pick it up; a quick swipe still scrolls and a tap still opens it. From the keyboard, focus an item and press **Alt+↑** or **Alt+↓**, or use **Move up** and **Move down** in its **…** menu; each move is announced to screen readers. Once a section has its own order, its items' **…** menus offer **Reset order**, which restores the default.

The order is saved on the server per user, so it follows you to other devices and the installed app, which show it after a reload. Settings → Display's **Reset to defaults** does not reset it. A new item takes its default place without disturbing the rest, and a deleted one drops out. The same order applies to the narrow-screen row and the collapsed rail's lists, the project tabs and project grouping on an agent's Code Loop board, the **Channels** page, the **Scheduled Tasks** page and the items behind **More**.

### Navigation

Every page shares one page header, the same on System pages, settings pages, Code Loop boards, channels, chats, files, scheduled tasks and job details. It has two rows:

- **Breadcrumb bar.** A **←** arrow back to the parent page, such as a task's settings back to the task or a task back to **Scheduled Tasks**, then a breadcrumb from the page's agent or System down to the current page, such as `Aviary › Scheduled Tasks › release-aviary`. Every crumb but the current one links to its page. On narrow screens the bar shortens to `← Parent › Page`.
- **Title row.** The section's icon in a muted tile, the page's title in bold, and, where the page has them, a status chip (a task's **Enabled**, a channel's **Enabled** or **Disabled**, a project's **live**) and a one-line subtitle (a task's type and schedule, a project's issue filter and delivery). The page's actions sit on the right: outlined buttons with an icon and a label, such as **Run now**, **Pause**, **Refresh** or **Save**, then icon-only buttons such as the chat or logs toggle and the gear for the page's settings. On narrow screens the actions wrap below the title instead of scrolling sideways.

Some pages add a row of stat chips below the header, such as a task's run counts and a Code Loop board's job counts. Leaving a page with unsaved changes through the back arrow or a crumb asks first.

With the sidebar collapsed to its icon rail, hovering or focusing an icon that has subpages opens a flyout listing them: another agent's icon lists its pages, **System** lists the System pages, and an agent page's icon lists its projects, tasks, channels or files.

On a project, task, channel or file page, the breadcrumb's current crumb has a caret that opens a switcher, like GitHub's repository switcher: a search box over that page's siblings, so you can jump straight to another project, task, channel or file. `Alt+S` (`⌥S` on a Mac) opens it from anywhere on the page.

### Pull to refresh

On a touch screen, pull the page down from its top to refresh it. The installed app has no browser reload button, so this and the gear menu's **Reload app** are how you refresh it or pick up a new build. Mouse and trackpad input never start a pull.

- A pull starts only when the page, and whatever list is under your finger, is scrolled all the way to the top, with the page's title row fully shown. It doesn't start in a dialog, menu or text field, while a field has focus, or while text is selected.
- An indicator follows your finger down. Once it has been pulled far enough it arms, turning blue; release it then to refresh, or push it back up before letting go to cancel.
- When a new build is available (an updated service worker is waiting, or the server reports a different version), the pull reloads the app. Otherwise it fetches the current page's data again and reconnects the live connection, without reloading.
- When an editor on the page has unsaved changes, the unsaved-changes prompt appears first, and the refresh happens only if you choose to leave.

### Reconnecting

When the control panel can't reach the server, for example during a restart, it shows **Server unavailable, reconnecting…** and keeps retrying instead of sending you to the login page. It continues where you were once the server answers. While you are signed in, the connection indicator shows **Disconnected**; click it to retry at once.

---

## Agents

Everything an agent owns lives under its entry (`/agents/<agent>/…`). Changes on the agent's Tasks, Files and Agent Settings pages are validated before saving and take effect immediately upon write. A rotating backup is created on every save.

### Chat (`/agents/<agent>/chat/:sessionId?`)

The primary conversational interface. Which agent you talk to is the agent you opened in the sidebar.

- **Session switching** — select a previous session to resume it, or create a new one with the **+** button.
- **Streaming responses** — the agent's reply streams token-by-token. Tool events appear inline as collapsible cards.
- **Media attachments** — images sent or received are rendered inline. Images from your earlier messages stay visible to the model, up to the latest 4; see [Attachments](./channels.md#attachments).
- **Replies and reactions** — click a message for **Reply** and **…**, hold it for the reaction bar and its menu, or swipe it right on a phone to reply. Replies show a quote of the original, and reactions show as chips on the message. See [Replies and Reactions](./sessions-conversations#replies-and-reactions).
- **Stop** — click the stop button or send `/stop` to cancel an in-progress agent run immediately.
- **Session controls** — rename, delete, or create sessions from the session panel.

### Code Loop (`/agents/<agent>/projects`)

One board of the jobs of every [project](/guide/projects) the agent owns: the same search, state filters and job cards as a single project's board, with each card naming its project. The page holds no settings; its **Settings** gear opens the agent's projects in [Code Loop Settings](#projects-settings-projects-settings). Each project's own board opens beneath it (`/agents/<agent>/projects/<owner%2Frepo>`), and the sidebar always lists them, expanded under **Code Loop** on every page, with live job counts. **+ Add project** in the sidebar adds one to the agent.

The board's state chips (Starting, Paused, Running, Done, Failed) each toggle on and off, showing jobs in any selected state; with none selected every job and scheduled task shows, and **Clear** deselects them all. Each board remembers its own selection across pages and reloads, and the URL carries it as `?state=running,failed`, so a shared link opens the same filter. **Failed** means terminal and unrecoverable only: nothing will continue the job on its own. A run whose agent exits with an error while its issue is still open is dispatched again by the next poll, so it waits under **Paused** with the error and the retry as its reason, and moves to **Failed**, raising a failed report, only once a poll no longer lists the issue. Failing CI on a job's pull request never fails the job.

### Code Loop Settings (`/projects/settings`)

Opened from the **Settings** gear on any Code Loop board. Every agent's projects, one tab per agent (`/projects/settings?agent=<agent>`): add and remove them, set their reports, and see the models their jobs run on. Below them, the one set of [Code Loop](/guide/projects) settings, shared by every project of every agent: how many jobs run at once across all of them, how GitHub is read, which issues are picked up, merging and changelogs, the approval mode, and where clones go. It also lists the job clones on disk, in a list that scrolls once it grows long.

### Scheduled Tasks (`/agents/<agent>/tasks`)

The one place for the agent's scheduled and file-watch tasks and their runs. **+ New task** adds one.

- **Summary** — stat cards for the chosen range (Today, 7d, 30d or custom dates). Ranges are your browser's local calendar days, and **7d** and **30d** cover exactly 7 and 30 days, today included. The cards show runs over time (succeeded and failed), success rate, average and median duration, runs coming up in the next 24 hours, running and pending runs, and recent failures.
- **More analytics** — expands to the runs by day, the job queue with a status filter, paging, Run Now and Stop, and below it the latest compile attempts of precomputed prompt tasks (with their LLM stages and resulting Lua script). Clicking a run opens its details: timing, attempts, and its live or saved output.
- **Tasks** — each task as a compact card with its enabled switch, its agent or target project, its schedule in words with its next run (or "paused"), its last run, a running-now dot, and quick actions: run now, pause or resume, view runs, and last the gear (**Task settings**), which opens the task's full settings. Search and the Enabled, Paused, Running and Failed chips filter them. The Cards / List toggle switches to a dense list with the same fields, and the choice is remembered.

Clicking a task opens its editor (`/agents/<agent>/tasks?task=<name>`), which has its own **Save Changes** and asks before leaving unsaved edits. The page refreshes itself, so it has no Reload or Save.

### Files (`/agents/<agent>/files`)

Browse and edit the files at the root of the agent's data directory, such as `RULES.md` and `MEMORY.md`. Files in subdirectories, such as `notes/`, are not listed. Text files of any type can be edited. A file that is not UTF-8 text, such as an image, opens as a notice instead of in the editor; it can be renamed or deleted, but not saved. The sidebar lists the files under **Files**; click one to open it in the editor.

The open file is in the page address as `?file=`. A `?file` that isn't listed at the agent's root, because it is missing or is in a subdirectory, shows "… does not exist at the agent's root." with an empty, disabled editor, and **Save** is disabled; no other file opens in its place. When you go to an unlisted file from inside the app, the file list reloads first, so a file just created on disk still opens. If you click a file that was deleted on disk after the list loaded, the read fails and no file stays open to save.

- **Create** — the **+** on the sidebar's **Files** row asks for a file name, then creates an empty Markdown file and opens it. `.md` is added when the name lacks it, and the name cannot contain a `/`.
- **Save** — **Save**, or `Cmd+S` / `Ctrl+S` in the editor, writes the open file. If the file changed on disk since you opened it, for example because the agent wrote to it, it asks whether to overwrite it or discard your edits and reload it. With unsaved edits, opening another of the agent's files, or a page outside the settings pages, asks first; switching to **Agent Settings** and back keeps them.
- **Preview** — for Markdown files, **Preview** shows or hides a rendered panel beside the editor that follows your typing. Drag its divider to resize it, or double-click the divider to reset it. On narrow screens, **Edit** and **Preview** tabs replace the panel.
- **Refresh** — reloads the file list and the open file from disk. With unsaved edits it asks first; keeping them reloads only the list.
- **Sync Templates** — restores any missing or empty template files, such as `AGENTS.md`, `MEMORY.md`, `RULES.md` and `TOOLS.md`, and updates the parts Aviary maintains: the `Synced by Aviary` section of a file that has one, and the whole of `AGENTS.md` while it keeps its "This file is synced by Aviary" comment. Put your own instructions in `RULES.md`, or remove that comment to keep edits to `AGENTS.md`. Other content is left alone.
- **Rename** and **Delete** — in the header's **…** menu for the open file, or in a file's **…** menu in the sidebar, where renaming is called **Edit**. A renamed Markdown file always keeps `.md`; any other file keeps its extension unless the new name has one. The built-in files `AGENTS.md`, `SYSTEM.md`, `MEMORY.md` and `RULES.md` are locked: they can be edited, but not renamed or deleted.

### Channels (`/agents/<agent>/channels`)

The agent's Slack, Discord and Signal channels, listed in the sidebar below **Code Loop**. **+** adds a channel and creates its session. Clicking a channel opens its conversation (`/agents/<agent>/channels/<name>`) in the chat UI; the header's gear opens its settings (`/agents/<agent>/channels/<name>/settings`): connection, deliver-to conversation, model, tools and `allow_from` rules. Slack channels can also validate the bot token and browse visible workspace channels. A channel's **…** menu offers **Enable** or **Disable**, **Rename** (keeping its session), **Settings** and **Delete**, which deletes its sessions or keeps them as regular chats (see [Deleting data with an object](#deleting-data-with-an-object)). A new channel starts disabled until its connection settings are filled in. Disabled channels are greyed out with a disabled marker in the sidebar and the narrow-screen row, and listed after the enabled ones unless you [reordered the channels](#reordering-a-section-s-items). The old `/agents/<agent>/settings/channels` address redirects here.

### Agent Settings (`/agents/<agent>/settings`)

The agent's own settings, as sections on one scrolling page. **Save Changes** saves every section at once, and **Reload** discards unsaved edits. A section's URL opens the page scrolled to it.

- **General** — name, model, fallbacks, working directory, and verbose mode. Saving a new name moves the agent's data with it; see [Renaming an agent](#renaming-an-agent). The model picker takes one model or several interchangeable primaries; once two or more are picked it shows a **Balance across them** choice, and chats pick one per prompt. Fallbacks are used only once every primary is out of quota or failing. See [Model lists](/reference/config#model-lists).
- **Permissions** (`/agents/<agent>/settings/permissions`) — preset selector, the **CLI built-in tools** toggle (Full preset only), tool allow/blocklist, filesystem paths, and exec rules. With **Restrict tools** unchecked the agent gets every tool its preset allows, which is what an empty `tools` list means in `aviary.yaml`. Unchecking every tool leaves **Restrict tools** checked and shows "Select at least one tool, or uncheck Restrict tools. To block more tools, switch the preset to Minimal." **Save Changes** then refuses to save, with `Settings not saved. <agent> / Restrict tools: …`, until you select a tool or uncheck **Restrict tools**.
- **Danger Zone** — **Remove Agent** deletes the agent, after a confirmation. It acts on the saved agent, even when its **Name** field has an unsaved edit: the confirmation dialog and its data preview name the saved agent, not the unsaved name, and **Delete session data and files** deletes `agents/<saved name>/`. An agent that was never saved is only dropped from the draft.

#### Renaming an agent

An agent's data lives in its data directory, `agents/<name>/` under Aviary's data directory (`~/.config/aviary` by default): `AGENTS.md`, `MEMORY.md`, `memory/`, `notes/`, its sessions and chats, and its run history. Changing **Name** and clicking **Save Changes** renames that directory to the new name, so the agent keeps its memory, chats and run history.

The directory moves even when the same save changes the agent's other settings too, such as its model or working directory, and when several agents are renamed in one save. If a directory already exists under the new name and holds anything beyond the starting template files, the move is skipped and the agent uses the existing directory.

Editing `name` in `aviary.yaml` by hand does not move the directory: the server reloads the file, and the renamed agent starts with a fresh directory. Rename in the control panel instead, or stop the server and rename `agents/<old>/` to `agents/<new>/` yourself before starting it again.

### Deleting data with an object

Deleting an agent, a scheduled task, a workflow or a channel, or removing a Code Loop project, asks for confirmation with a **Delete session data and files** checkbox, checked by default. The dialog lists what checking it deletes, such as "1 session, 34 messages, 12 runs, 3 files", counted by [`delete_preview`](/reference/mcp/tasks-and-jobs#delete-preview). Workflows have a Danger Zone too, on the Edit workflow form; see [Workflows](/guide/workflows#deleting-a-workflow).

- **Checked** deletes the object with its sessions and their messages, its run history, and its media. For an agent it deletes the whole data directory: `AGENTS.md`, `MEMORY.md`, `memory/`, `notes/`, sessions and other files. For a project it deletes its job records, job transcripts and the clones no job still uses, once its jobs have stopped; a clone a job still holds is never removed.
- **Unchecked** only removes the object from the configuration and keeps its data on disk. A task's, workflow's or channel's sessions become regular chats titled `<name> (archived)`. An agent's data directory stays, so adding an agent with the same name brings it back. A project's job records, transcripts and clones stay on disk.

Either way, no session of the deleted object stays in **Chats** as if it still existed. Sessions left behind by deletes from earlier versions are listed by `aviary doctor`, and `aviary doctor --fix` archives them.

---

## System

The System section groups the instance's settings and operational dashboards.

### Overview (`/system/overview`)

The home screen. The header has a **Refresh** button that reloads the whole page: agents, jobs and config validation. The page shows:

- **Agents** card — the number of agents and a badge per state: `idle`, `running` or `stopped`. Like the sidebar, the count leaves out the built-in Code Loop agent (`projects`). The card links to Agents.
- **Jobs** card — the number of jobs in the whole job history (every job `job_list` returns, not only recent ones). Only two status badges appear: **running** for in-progress jobs and **failed** for failed ones; pending, canceled and completed jobs have no badge. "no jobs yet" shows when there are none. The card is not a link; instead, a chip per agent with jobs, such as **bot: 2**, links to that agent's **Scheduled Tasks**. Jobs of an agent the sidebar doesn't list, such as the built-in one, show as a chip without a link.
- **Sessions** card — a placeholder "—" with "history available in Sessions"; it links to [Sessions](#sessions-system-sessions) and shows no count.
- **Config Health** card — **Healthy**, **Warnings** or **Errors**, with the number of errors and warnings, or "all checks passed".
- **Config Validation** — the errors and warnings `config_validate` returns for `aviary.yaml` and stored credentials, grouped by level, each with its config field. It runs on each load. The "checked Xs ago" time shows when it last ran, and **Re-check** runs only the validation again. On the first check, each provider still being pinged shows a `provider connectivity check pending` warning; the result replaces it on a later check (see [Provider Health](/guide/operations#provider-health)).
- **System** — a card for every System page, as in the sidebar's System section, plus a **Watch: owner/repo** card for each runtime watch that no agent owns.

**Re-check** and **Refresh** are both disabled while either one runs, and Re-check reads **Running checks…** meanwhile.

When one of the page's data calls fails, the page shows that instead of stale or empty results:

- An error banner at the top lists every failed call as `<tool>: <message>`, such as `agent_list: connection refused`. A section's error clears the next time that section loads successfully.
- If `agent_list` or `job_list` fails, the **Agents** or **Jobs** card shows "—" with "couldn't load agents" or "couldn't load jobs", not a zero or an old count.
- If `config_validate` fails, the **Config Health** card shows **Unknown** with "couldn't run checks" in neutral gray, and the **Config Validation** panel shows **Couldn't run checks** with the error, not "No issues found".

### Setup wizard (`/onboarding`)

The setup wizard is its own route, not part of the Overview. While no agent of your own is configured, every page opens the wizard first, even when a provider such as an installed CLI is already detected. The built-in Code Loop agent (`projects`) does not count, but a `projects` agent defined in `aviary.yaml` does. It walks through provider auth and first-agent creation (see [Getting Started](/guide/getting-started#create-your-first-agent)); **Skip for now** opens the control panel without an agent for the rest of the browser session.

### Settings (`/system/settings`)

Opened from the sidebar's gear menu, with four tabs: **General**, **Providers & Authentication**, **Display** and **Notifications**. **General** covers the `server`, `models`, `browser`, `scheduler`, and `search` config sections. Port and TLS changes require a server restart to take effect. The numeric fields are checked as you type: **Concurrency** must be empty, `auto`, or a whole number of at least 1, and **CDP port** and the server's **Port** must be empty or a number from 1 to 65535. An empty field means the default. An invalid value shows an error under its field, and **Save Changes** and the save shortcut refuse to save while any field is invalid, with a message such as "Settings not saved. Concurrency must be …". After a save, **Concurrency** shows the value that was saved.

### Settings → Providers & Authentication (`/system/providers`)

Three cards: **Providers**, **Extra Secrets** and **Token**.

#### Providers

One table lists every way Aviary reaches models, with a Provider, Auth Type and Status column. Configured entries show stored settings only; Aviary does not test the connection for them.

- **OAuth** rows (Anthropic, OpenAI Codex, Google (Gemini), GitHub Copilot) read **Authorized** only when the stored token is usable: it has an access token and is unexpired or can be refreshed. An expired token with no refresh token reads **Expired: re-authorize**, and a malformed one (such as `{}`) reads **Invalid token: re-authorize**. Every OAuth row has a **Re-authorize** action that starts the sign-in flow again.
- **API Key** rows (Anthropic, OpenAI, Google (Gemini), Meta (Muse), GitHub Copilot) show the key masked as `••••••••`.
- **Endpoint** rows (Ollama, vLLM) show the base URI and either "Bearer token configured" or "No bearer token". A block with a bearer token but no base URI is still listed, reading "Default endpoint" in place of the URI. **Edit** reopens the form with the saved base URI. Remove deletes both the `models.providers.<id>` config entry and the stored token (`ollama:default` or `vllm:default`).
- The trash button on an OAuth or API Key row deletes that stored credential (`<provider>:oauth` or `<provider>:default`). Deleting an API key also clears any `models.providers.<provider>.auth: auth:<key>` reference to it: a provider block left with nothing else is removed, and one with a base URI keeps the URI.

**CLI providers** follow the configured entries, one row per installed CLI that signs in with its own command-line tool:

- A status dot (green when ready, amber with a note when something needs attention, hollow when Aviary could not confirm it), the CLI's name, version and path.
- Its sign-in state, its quota when the CLI reports one, and a collapsible model list with the CLI's default model marked.
- CLIs not on `PATH` collapse into one **Not installed:** line that expands to each missing binary.
- **↻ Check CLIs again** reprobes the CLIs; **↻ Refresh models** also asks each CLI for its models again instead of using the cached lists. The probe runs when the tab opens, with "Checking CLIs" shown while it runs.

**+ Add provider** expands into a tile for each provider and kind not yet configured (OAuth, API Key, or Endpoint). Picking one opens its form:

- **API Key** — paste the key and click **Add**; it is stored as `<provider>:default`.
- **Endpoint** — a base URI, pre-filled with the saved one or the local default (`http://127.0.0.1:11434` for Ollama, `http://127.0.0.1:8000` for vLLM), and an optional bearer token, then **Save**.
  - The Base URI must be an absolute `http://` or `https://` URL with a host and, if it gives a port, a port from 1–65535. An invalid value shows an error in the settings banner and is not saved. A blank Base URI means the provider default.
  - When the endpoint already has a token, the token field reads "Leave blank to keep token": saving with it blank keeps the stored token. Tick **Remove token** to delete it, which disables the token field.
  - Saving with both fields empty, on an endpoint without a stored token, removes the endpoint.
  - **Save** and **Remove** write only that provider's `models.providers.<id>` change. Unsaved edits on the **General** tab stay pending until **Save Changes**.
- **OAuth** — **Authorize** starts the provider's flow, which continues inline below the table:
  - **Anthropic** shows a sign-in link; after signing in, paste the code it shows and click **Complete**.
  - **OpenAI Codex** and **Gemini** show a sign-in link and the local callback URL, which has to be reachable from the browser that signs in. A countdown shows the 2 minutes the callback stays open; click **I've authorized — Complete** after signing in, or start again once it reads **Timed out**.
  - **GitHub Copilot** uses GitHub's device flow: open the GitHub device page, enter the one-time code shown (with a **Copy** button) on GitHub, not in Aviary, then click **I've authorized on GitHub — Complete**.

OAuth tokens are stored with the other credentials and refreshed automatically.

#### Extra Secrets

Named secrets for tools, channels and agents, such as a Brave Search API key or a Twilio auth token. Enter a name and a value and click **Add** (a leading `auth:` on the name is dropped); stored values are always masked, and each row has a delete button. Config refers to a secret as `auth:<name>`, for example `auth:brave_api_key`; see [Configuration](/guide/configuration). Names of the form `<provider>:oauth` and `<provider>:default` hold provider credentials and are listed in the Providers card instead, so **Add** refuses them and points to **+ Add provider**. Adding a name that already exists asks before overwriting its value.

#### Token

The Aviary token authenticates the web UI and API. The card shows the command that rotates it, `aviary token --new`; rotating signs out existing sessions and clients that use the old token.

### Settings → Display (`/system/display`) {#settings-display}

Your own display preferences. Every change applies at once, with no Save button, and is stored on the server per user, so it follows you to other devices; the browser keeps a copy so pages open in your theme and size without a flash. Another open tab or device shows a change right away, and saves only what you change there, so a page left open never undoes a change made elsewhere. If a save fails, because the server refuses it or it never reaches the server, the change is undone on the page and in the browser's copy, and an error toast says "Couldn't save display settings; the change was undone." A failed **Reset to defaults** is reported the same way. The cards appear in this order:

- **Text size** — Small, Default, Large or Extra large; scales the whole control panel.
- **Theme** — Light, Dark or System. System follows your device's light or dark setting and switches with it.
- **Tool calls** — Verbose or Compact. Verbose shows every tool call inline in chats, Code Loop chats and job transcripts, with consecutive calls to the same tool collapsed into one pill with a count (for example `project_github_read ×5`) and an aggregate status: a spinner while any call runs, otherwise the error styling and `N failed` when any call failed. Expanding the pill lists each call with its arguments and result. Compact puts all of a reply's tool calls behind one **Thinking…** disclosure that names what the reply is doing (such as *Reading GitHub…*) with a live timer, then settles to a summary such as `Thought for 42s · 12 tool calls`; a failed call marks it with the error styling and `· N failed`. The reply's text stays visible. Animations stop when your device asks for reduced motion.
- **Chat** — acknowledgement reactions, the acknowledgement emoji, show reactions, and show reply quotes. Unlike the rest of this tab, these are server settings saved to the [`chat:` config section](/reference/config#chat), so they apply to everyone. The acknowledgement emoji must be one emoji, which can be a sequence shown as a single character, such as 👩‍👩‍👧‍👦, a flag or a keycap; it saves when you press Enter or leave the field. Any other text, or more than one emoji, shows an error at the bottom of the card and is not saved, and an empty field uses 👍. The field is disabled while acknowledgement reactions are off. See [Chat settings](./sessions-conversations#chat-settings).
- **Sidebar** — the [Edit sidebar](#edit-sidebar) lists.
- **Reset to defaults** — restores the default text size, theme, tool-call display and sidebar pages (their order and which are hidden). It leaves the **Chat** settings in `aviary.yaml` unchanged, and it does not reset the order of the items inside a sidebar section; reset that per section with **Reset order** in an item's **…** menu (see [Reordering a section's items](#reordering-a-section-s-items)). With only an item order saved, the button stays disabled.

An `aviary watch` session's gear menu has only **Display**, **Notifications** and **Reload app**, and Settings shows only the Display and Notifications tabs.

### Settings → Notifications (`/system/notifications`)

The master switch, delivery methods (in-app, system with the browser's permission state, and macOS Notification Center when no browser is open), each event type's on/off, style and sound, sound (off by default), quiet hours, and **Test notification**. Changes apply at once and are stored on the server per user. The header's bell holds the history. See [Notifications](/guide/notifications).

### Usage (`/system/usage`)

Token analytics for a date range. The page opens on the last **7d**.

- **Range.** The **Today**, **7d** and **30d** buttons set both date pickers, ending today; picking a start or end date by hand switches to a custom range. The end date includes that whole day. Days are your browser's local calendar days. The header shows the range's total tokens, its cost when one is known, and **Refresh**.
- **Custom range checks.** Clearing either date puts back the date that was last applied and doesn't run a query. If the end date is before the start date, the page shows "End date is before start date." under the pickers and outlines both in red; the current results stay on screen and no query runs until the range is fixed. Picking a preset or entering a valid range clears the message.
- **Cost.** Only cost that CLI backends report on their usage records is shown; the page does not estimate cost from provider pricing. When no record in the range reports a cost, the **Cost** card and every cost figure are hidden rather than showing $0.00.
- **Stat cards.** **Cost** (when known), **Messages**, **Tool Calls**, **Throttles**, **Errors**, **Avg Tokens/Msg**, **Sessions**, **Input Tokens**, **Output Tokens**, **Throttle Rate** and **Error Rate**. Throttles and errors turn amber and red when there are any, and the two rates turn green at 0% and amber or red above 5%.
- **Code Loop.** A summary for the same range: how many project issues jobs worked on, how many of those merged, how many ended failed (an issue that failed and was then retried to a merge counts as merged), the total wall time project job runs took, and the code those jobs changed: the lines added (+) and removed (−) by the pull requests that merged in the range. A table below breaks the same figures down per project repository. A job that opened no pull request adds no lines.
- **Top Models**, **Top Providers** and **Top Agents.** The five that spent the most input and output tokens, each with its reported cost when known.
- **Activity by Time.** Tokens by day of the week as bars, and by hour of the day as a heatmap from low to high token density. Hover a bar or hour to see its tokens.
- **Daily Token Usage.** One stacked bar per day of the range, split into input, output and cache-read tokens; hover a bar for its figures.
- **Tokens by Type.** One bar splitting the range's tokens into output, input, cache read and cache write, with each total.
- **Sessions.** Every session that spent tokens in the range, 50 to a page with **Prev** and **Next**. Paging and sorting happen on the server, so they cover every matching session, not just the loaded page. Click a column heading (**Session**, **Agent**, **Model**, **Tokens**, **Tools**, **Last Activity**) to sort by it, and click it again to flip the order; the list starts with the latest activity first. Each row shows a status dot (red for an error, amber for a throttle, green otherwise) and the session's kind (**Chat**, **Code Loop job**, **Task** or **Workflow**); a live chat's name opens it in Chat. A deleted session keeps the name it had, shown struck through with a trash icon whose tooltip gives when it was deleted. On phones each session is a card instead of a table row.
- **Filters.** The **Agent**, **Model**, **Status** (**Any status**, **OK**, **Error**) and **Deleted sessions** (**With deleted**, **Without deleted**, **Only deleted**) filters above the Sessions list also narrow the header total, the stat cards, the top lists and the charts. They don't narrow the Code Loop summary.

### Tools (`/system/tools`)

A catalog of every registered MCP tool, with a runner for calling a tool directly without an agent. Useful for debugging, testing and manual operations. The page has no search or filter; **Refresh** in the header reloads the catalog.

- **Voice transcription.** The card at the top shows whether `whisper-cli`, the whisper model and `ffmpeg` are installed, with each one's path. When transcription isn't ready, **Install** downloads what is missing. See [Voice](/guide/voice).
- **Summary cards.** **Tool Groups**, **MCP Tools** and **Activated Skills** count the groups, the tools and the enabled skills.
- **Tool groups.** Tools are grouped by category, with groups sorted by name and tools sorted by name within each group. Each row shows the tool's name, its group and its description.
- **Activated Skills.** The list at the bottom shows each enabled skill with its source, path and description. Manage skills on the [Skills](#skills-system-skills) page.

Each tool row has a **Run** button that opens the **Run Tool** dialog. Clicking the row itself does nothing. The dialog shows the tool's description and a form built from its input schema, with fields in name order:

- Booleans and enums are selects; objects and arrays are JSON text areas; integer and number fields are single-line inputs; string fields are multi-line text areas, so a trailing newline can be entered. Integer and number fields must hold a valid integer or number, and JSON fields valid JSON, or the run stops with an error.
- String fields are sent exactly as entered, whitespace included; text that is only spaces still counts as a value. Typed fields (integer, number, boolean, enum and JSON) are trimmed only to check whether they are blank and before parsing.
- Required fields are marked **Required**, and running with one blank fails with "`<field>` is required." A schema default fills the field when it opens.
- A blank optional field is left out of the call by default, so the tool uses its own default. When the field can also send an empty value, a "*field* when empty" select appears under it: **Leave unset** (the default), **Send empty string** (string fields), or **Send null** (nullable types, meaning a `null` type or a `null` enum value). The choice is saved with the tool's run state.
- A tool with no input arguments says so instead of showing a form.

**Run Tool** calls the tool and shows its result under **Output**. Each tool's last field values, when-empty choices and output are kept for the browser session (`sessionStorage`), so reopening the dialog, or reloading the page, restores them. Restored output is dimmed with a **Showing stale output** badge until the next run replaces it. A failed run shows its error and keeps the previous output dimmed, with the **Showing stale output** badge. The dialog closes only with **Close**; Escape and clicking outside it don't close it.

Closing the dialog while a tool is running doesn't lose the result. A successful run's output is stored for that tool and shown when you reopen its dialog. Reopening the dialog while the run is still going shows a disabled **Running…** button, and the result or error appears there when the run ends. A run that fails after the dialog was closed keeps the earlier stored output, marked stale.

Some tools work only inside an agent session, such as the [`file_*` tools](/reference/mcp/files-and-notes), and always fail when run here. Run them in an agent's session with [`agent_run_script`](/reference/mcp/agents#agent-run-script) instead, as described for [`aviary tool`](/reference/cli#errors-and-session-only-tools).

### Skills (`/system/skills`)

Every installed skill on one page: the version of each skill Aviary ships installed in each provider's CLI, and the skills Aviary agents use, which you can search, filter, enable or disable, and configure with their per-skill settings. Counts show how many agent skills are installed, enabled and showing under the current filters. Skills are detected immediately when added or removed.

The **Looking for more skills?** card at the top is the skills browser: Aviary detects built-in skills plus disk-installed skills from `~/.config/aviary/skills` and `~/.agents/skills`. You can search for installable skills with `npx skills find` or on [skills.sh](https://skills.sh/), and the card shows an example install. This is also the easiest place to confirm that a skill installed with a command like `npx skills add --global -a universal 4ier/notion-cli` has been detected by Aviary.

How disk skills are found:

- Every `SKILL.md` below either directory counts, at any depth, and symlinked folders are followed, including a skills directory that is itself a symlink. A skill is named by its frontmatter `name`, or by its folder when there is none. Frontmatter may use LF or CRLF line endings.
- When two skills share a name, the one in `~/.config/aviary/skills` wins over `~/.agents/skills`, which wins over a built-in skill. Within one directory the first path in alphabetical order wins. The winning skill shows an amber warning naming what it shadows, and the same warning is logged once.
- A disk skill that overrides a built-in skill with a tool, such as `himalaya`, keeps the built-in tool and settings unless its folder has its own `aviary-skill.json`.
- A skill whose frontmatter does not parse, or whose `aviary-skill.json` is not valid JSON, is still listed with a red **Failed to load** line giving the error, and its **Enabled** checkbox is disabled. Other skills and their tools are unaffected. The error is also logged once as `skills: skill failed to load`.

### Sessions (`/system/sessions`)

Session administration for one agent at a time, useful for cleanup without opening the agent's Chat:

- **Agent** picks whose sessions are listed. It defaults to the first agent and isn't kept across reloads or in the URL.
- **+ Create Session** adds an empty "New chat" session to that agent. **Refresh Sessions** reloads the list, which also updates on its own while chats run.
- Each row shows the session's name and when it was last updated.
- **Stop** cancels the session's active work. It is enabled only while the session is processing.
- **Remove** deletes the session and all its messages. **Main Chat** can't be removed: its button is **Clear**, which deletes its messages and keeps the chat. Both ask for confirmation and can't be undone.

### Models (`/system/models`)

Every `provider/model` pair Aviary accepts for agent and default model selection: the built-in model catalog, the models of every installed CLI provider (listed as `<cli>/<model>`), and the models served by configured Ollama and vLLM endpoints (listed as `ollama/<model>` or `vllm/<model>`, as the endpoint reports them). A model listed by more than one source appears once. Endpoint models are fetched from each configured endpoint when the page opens; an endpoint that can't be reached adds none. The page shows no availability or connectivity status.

- Summary cards count **Models** (all listed pairs), **Providers** (distinct providers among them) and **Text + Image** (built-in catalog models that accept image input).
- **Search provider/model pairs** matches the full ID, the provider, the model name, and the input and output token labels (such as `200k`), all case-insensitively and by any part of the text. A badge (`via CLI`, `via endpoint`, `text only`) matches only when the search term is the whole label or one of its whole words, such as `cli`, `via` or `text only`. A single letter or a partial word, such as `c` or `endp`, matches only IDs, providers, model names and token labels.
- The **Provider** buttons filter the list to one provider, or **All**. Models stay in a single grid rather than grouped by provider, and **Showing N models** (**Showing 1 model** for a single result) counts what matches the search and filter. **No models match the current filters.** appears when nothing does.
- Search text and the provider filter aren't kept in the URL or across reloads.

Each card shows a provider badge, the full `provider/model` ID and the model name. A built-in catalog model shows its **Input** and **Output** token limits, plus a **text only** badge when it doesn't accept images. A CLI model shows a **via CLI** badge and says it's reached through the installed CLI, with the CLI's model note when it reports one, in place of token limits. An endpoint model shows a **via endpoint** badge and says it's listed by the configured `ollama` or `vllm` endpoint, also in place of token limits.

### Logs (`/system/logs`)

Live streaming log output from the server process. Filter by log level and component. Useful for diagnosing errors in real time.

### Daemons (`/system/daemons`)

Process monitor for the Aviary server and its channels. The page lists one card for the **Aviary Server** process, then one card per configured channel (Slack, Discord, Signal), sorted by channel key (`<agent>/<type>/<id>`), so the order stays the same between refreshes. Nothing else appears here: scheduled tasks are on each agent's **Scheduled Tasks** page and server output is on **Logs**. The list refreshes every 5 seconds; **Refresh** reloads it immediately. An open **Logs** panel stays open across refreshes.

Each card shows:

- **PID**, **Address**, **Started** and uptime. The Aviary Server's address is its listen port. A channel shows a PID only when it runs its own process, such as an Aviary-launched `signal-cli`, and an address only when it uses a daemon (`signal-cli`'s RPC address).
- **Memory** and **CPU**, with a memory bar scaled to the largest process on the page. A channel without its own process shows neither.
- **Status**, described below.
- A **managed** badge when Aviary launched the process and supervises it.
- A red box with the channel's last error, when it has one.
- On channel cards, a **Logs** panel. Open it to stream the channel's log through `/api/daemons/logs`: the stdout and stderr of a managed `signal-cli`, or connection and runtime messages for Slack and Discord. Opening it replays the recent history, and the panel keeps the last 500 lines.

Status values:

| Status | Meaning |
|---|---|
| `running`, `sleeping` | The process exists; these are the operating system's process states. A channel without its own process shows `running`. |
| `starting` | A managed daemon that Aviary has not finished launching yet. |
| `connected`, `unreachable` | An external daemon (configured with `url:`), checked with a 300 ms TCP connection to its address on every refresh. |
| `error` | The channel reported an error; the card shows it. A managed `signal-cli` that exits, before or after it becomes ready, shows its exit status and last output line, and Aviary relaunches it on its own with a growing delay (5 seconds, doubling up to 5 minutes), as the message says. |
| `gone`, `zombie` | The process has exited, or has exited without being reaped. |

Channels that use the same Signal number share one managed `signal-cli` process and appear as a single card. Its title lists every agent that uses it, such as `bot, bot2 (signal +1555…)`, and `/api/daemons` returns those agents, sorted, in the entry's `agents` field. The card's own key, used by its **Logs** panel and **Restart**, is the first of those channels' keys.

**Restart** is available only on the Aviary Server card and on managed daemons:

- On the Aviary Server card it restarts the whole server, including every channel, with the same safe restart as the gear menu: running jobs are checkpointed and resume afterwards, and the restart banner shows its progress with **Cancel**.
- On a managed daemon used by one channel, it restarts that channel without restarting the server. Aviary waits for the channel to let go of its `signal-cli` and stops it, then the restarted channel launches a new one, so the card always shows a new **PID**.
- On a shared managed daemon, it restarts only the card's own channel, the first agent's. The shared `signal-cli` keeps running with the same **PID** for the other agents, and the restarted channel reattaches to it. The tooltip says so, for example `Restart bot's channel only; the shared daemon keeps running for 1 other agent`. The process stops only when the last channel using it is stopped; to relaunch it, restart the whole server.
- External daemons (`url:`), Slack and Discord have the button disabled, with the tooltip "Only Aviary-managed daemons can be restarted here". Restart the whole server to reconnect them.

### Watches (`/system/watches/<owner%2Frepo>`)

A runtime watch (`project_add` with `runtime`) that no agent owns has its board here, listed under **More**.

---

## Installing as an App

The control panel can be installed as a standalone app, with its own icon and window and no browser toolbar. Browsers only offer to install a site served over HTTPS with a **trusted** certificate, so first make sure the device you install on trusts Aviary's certificate. The default self-signed certificate is not enough: Chrome then shows "Not secure" and reports that the app cannot be installed. Pick one of these:

- **mkcert:** create a certificate with [mkcert](/guide/operations#trusted-certificates-with-mkcert) and install its root CA on each device, as described under [Trusting the certificate](/guide/operations#trusting-the-certificate).
- **Tailscale HTTPS:** turn on [HTTPS certificates](https://tailscale.com/kb/1153/enabling-https) for your tailnet, run `tailscale cert <machine>.<tailnet>.ts.net`, point `server.tls.cert` and `server.tls.key` at the files it writes, and open Aviary at `https://<machine>.<tailnet>.ts.net:16677`. Alternatively, `tailscale serve` can terminate TLS in front of an Aviary started with `server.no_tls`.
- **Reverse proxy:** put Aviary behind a proxy with a publicly trusted certificate (for example Caddy or nginx with Let's Encrypt) and set `server.no_tls: true` so the proxy terminates TLS.

Then open the control panel at that address and install it:

- **Android (Chrome):** open the menu and choose **Add to Home screen** → **Install**, or tap the install prompt when Chrome shows one.
- **Desktop Chrome and Edge:** click the install icon at the right end of the address bar, or open the menu and choose **Cast, save, and share → Install page as app** (Chrome) or **Apps → Install this site as an app** (Edge).
- **iOS and iPadOS (Safari):** tap **Share** → **Add to Home Screen**, keep the name **Aviary**, and tap **Add**.

The installed app's icon is the Aviary bird on a white rounded tile on every platform, including the Windows taskbar, Start menu and desktop shortcuts. The browser tab keeps the bird without a tile, which looks better on light and dark tab strips. The theme color matches the control panel header (light gray, or dark gray in dark mode), and the splash screen is white. All icon sizes are generated from `web/icons/icon.svg` by `pnpm icons`.

The installed app opens in its own window. Navigate with the sidebar (or the menu button on narrow screens); on Android the system back gesture also works. Links to other sites, such as GitHub issues or provider sign-in pages, open in your browser instead of replacing the app window.

The app always loads the current control panel from the server, so after an upgrade it shows the new version on the next launch without clearing any cache. Its service worker caches nothing but a "server unreachable" page, which it shows when the app is opened while the Aviary server is stopped or the device can't reach it; tap **Try again** once the server is back. The service worker is only registered by the production server (`aviary serve`), not by `pnpm dev`.

## Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl+Enter` | Send message (Chat) |
| `Esc` | Stop active agent run |
| `Alt+S` (`⌥S` on a Mac) | Switch to another project, task, channel or file from its page's breadcrumb (see [Navigation](#navigation)) |

---

## Streaming Cancellation

If the browser tab is closed or navigated away while an agent is running, the run continues in the background. The response is stored in the session and visible when you return. Use the Stop button or `session_stop` MCP tool to actively cancel it.
