# Scheduled Tasks and Script Compilation

Scheduled tasks are the core automation primitive in Aviary. They let agents do work on a timer or in response to file changes — without requiring a human to be in the conversation. The task scheduler and precompiler together make it practical to run high-frequency background work at near-zero cost.

## Task Types

Aviary runs three kinds of scheduled work:

**Prompt tasks** send a natural-language prompt to the agent's LLM at each trigger. The model reads the prompt, calls tools as needed, and produces a response. Every execution draws tokens.

**Script tasks** run a sandboxed Lua script directly against the agent's MCP tools. No LLM is involved at runtime. Executions are deterministic and cost zero tokens.

**Project tasks** run a prompt as a [Code Loop](./projects) job instead of sending it to the agent's LLM. Each fire takes a slot on the project's board like any job, runs the project's agent on the prompt in an isolated clone of the repository (in place of [`/gh-fix`](/skills/gh-fix/)), and finishes when the agent's run ends. See [Scheduled prompts](#scheduled-prompts).

All types support the same triggers and appear identically in the job queue. The difference is entirely in how they execute.

## Defining Tasks in Files

The preferred way to define tasks is as markdown files inside the agent's `tasks/` directory. This keeps task definitions alongside the agent's workspace and out of `aviary.yaml`.

Each file is named `<task-name>.md` and contains an optional YAML frontmatter block followed by the task prompt as the file body:

```markdown
---
schedule: "*/5 * * * *"
target: channel:Alerts
---

Check the weather forecast and alert me if rain is likely today.
```

Aviary loads all `*.md` files from the agent's `tasks/` directory at startup and on every config reload. A running server also watches each agent's `tasks/` directory, so creating, editing, renaming or deleting a task file applies right away without a restart or a change to `aviary.yaml`. The filename stem (`weather-check` for `weather-check.md`) becomes the task name unless the frontmatter overrides it with a `name:` field.

Supported frontmatter fields mirror the `aviary.yaml` task fields:

| Field | Description |
|-------|-------------|
| `name` | Override the task name (defaults to filename stem). Names can't contain `/`, which separates the agent from the task in task IDs (`agent/task`); `aviary validate` reports a task whose name has one |
| `schedule` | Cron expression (5-field or 6-field with leading seconds) |
| `watch` | Glob pattern to watch for file changes |
| `target` | Output delivery route (for example `channel:Alerts`) |
| `type` | `prompt` (default) or `script` |
| `start_at` | ISO-8601 timestamp for deferred start |
| `run_once` | `true` to disarm after the first execution |
| `enabled` | `false` to disable without deleting the file |

For script tasks, the Lua source goes in the file body — the same position as a prompt:

```markdown
---
type: script
schedule: "0 * * * *"
target: channel:Ops Alerts
---

local result = tool.bash({ command = "df -h /" })
local pct = tonumber(result:match("(%d+)%%"))
if pct and pct > 85 then
  print("Disk usage at " .. pct .. "% — investigate soon.")
else
  print("SKIP")
end
```

The agent's tasks directory is `<data-dir>/agents/<name>/tasks/`, regardless of the agent's `working_dir`.

When the `task_schedule` MCP tool creates a recurring task it writes to the agent's `tasks/` directory automatically. Tasks defined in `aviary.yaml` under `agents[].tasks` are still supported and are merged with any file-based tasks (file definitions take precedence on name conflicts).

If you want a prompt task to always run on the model even when global precompilation is enabled, call `task_schedule` with `precompile=false`.

## Precompiling Existing Prompt Tasks

A prompt task that was already created can be precompiled at any time. This is useful when a task was created before the precompiler ran, when precompilation was disabled at the time, or when you want to retry compilation after improving the prompt. The task keeps its prompt and type; the compiled script is stored beside it, and runs fall back to the model if the script fails (see [Precompiled prompt tasks](#precompiled-prompt-tasks)).

**CLI:**

```sh
aviary config convert-task-to-script <agent> <task-name>
```

For example:

```sh
aviary config convert-task-to-script assistant weather-check
```

The command returns immediately, turns `precompile` on for the task, and compiles it in the background. YAML-defined tasks stay in `aviary.yaml` and file-based tasks stay in their `.md` file.

**MCP tool:** `config_task_convert_to_script` — accepts `agent` and `task` arguments. It discards any existing compiled script and compiles a fresh one.

**Web UI:** Turn on **Try to precompile** in the task's editor, or click **Recompile** on the task page.

## Migrating Inline Tasks

Tasks that were originally defined inline in `aviary.yaml` can be migrated to the file-based format without losing any configuration. This is useful when you want to manage tasks as plain files alongside your agent's workspace.

**CLI:**

```sh
aviary config move-task-to-file <agent> <task-name>
```

For example:

```sh
aviary config move-task-to-file assistant daily-report
```

This removes the `daily-report` task from `aviary.yaml` and writes it as `~/.config/aviary/agents/assistant/tasks/daily-report.md`. All task fields (schedule, prompt, target, etc.) are preserved in the file's frontmatter and body. Only that task's entry is removed from `aviary.yaml`, so the rest of the file, including its comments, is left as it was.

Task filenames are derived from task names, so two names can map to the same file (for example `Daily Report` and `daily report` both become `daily-report.md`). No save overwrites another task's file: the move, creating or updating a task (`task_schedule`, `task_update`), renaming one (`config_task_rename`) and the workflow **Edit** form all write the second task to `daily-report-2.md` (and so on) and record its name in the frontmatter. A task updated in place keeps its own `-N` file, and a file that can't be parsed is never replaced. See [Names](./workflows#names) in the workflows guide.

**MCP tool:** `config_task_move_to_file` — accepts `agent` and `task` arguments.

**Web UI:** In **Agents → *agent* → Scheduled Tasks**, each inline task has a **Move to File** button that performs the same operation.

## Triggering Tasks

Tasks are defined under an agent in `aviary.yaml` or as markdown files in the agent's `tasks/` directory (see above). Three trigger modes are supported:

**Cron schedule** — runs on a fixed interval using a standard 5-field cron expression or a 6-field expression with a leading seconds field.

```yaml
agents:
  - name: assistant
    tasks:
      - name: weather-monitor
        schedule: "*/5 * * * *"   # every 5 minutes
        prompt: "Check the weather…"
```

**File watch** — fires when a file matching a glob pattern is created or modified. The glob is resolved relative to the agent's data directory.

```yaml
tasks:
  - name: process-report
    watch: "incoming/*.csv"
    prompt: "Summarize the CSV that just arrived and email a report."
```

**One-shot** — runs once, either at the next cron tick or at a specific time, then disarms itself.

```yaml
tasks:
  - name: release-announcement
    schedule: "0 9 * * MON"
    run_once: true
    prompt: "Post the weekly release notes to Slack."
```

### Schedule triggers

Instead of a cron expression, a task can pick its trigger with `trigger` (inferred from the other fields when omitted):

| Trigger | Fields | Example |
| --- | --- | --- |
| `once` | `start_at` | `start_at: "2026-12-01T09:00"` |
| `interval` | `every` (`90s`, `30m`, `2h`, `1d`), optional `start_at` anchor | `every: 2h` |
| `daily` | `at` (`HH:MM`, comma-separate several) | `at: "09:00, 17:30"` |
| `weekly` | `days` and `at` | `days: mon,wed,fri` |
| `cron` | `schedule` | `schedule: "0 9 * * 1-5"` |

Every trigger is evaluated in `timezone`, an IANA zone such as `America/Toronto` (default: the host's local zone). A wall-clock time skipped by a daylight-saving change fires at the first time after the jump. `start_at` also delays the first fire of a recurring trigger, and `run_once: true` makes any trigger fire once.

A task uses one trigger's fields. `task_schedule` and `task_update` refuse fields the trigger would ignore, such as `every` together with `schedule`, and a `once` trigger whose `start_at` is in the past. When `task_update` gets another trigger's fields without `trigger`, it switches the task to that trigger and drops the fields it no longer uses: `--days mon --at 10:00` turns an interval task into a weekly one.

Before saving, `task_schedule` and `task_update` also check the new or changed task with the same config validation `aviary serve` and [`aviary doctor`](/reference/cli#aviary-doctor) run. When it finds an error in that task, the call fails with the error and nothing is saved, for example `target: agent "bot" has no channel named "Nope"` for a channel the agent doesn't have, or an invalid `model`, including a `cli/` model whose CLI isn't on `PATH`. Errors in other tasks or settings don't block the save.

Three settings control what happens when things do not go to plan:

- **`overlap`**: what a fire does while the previous run is still pending or running. `queue` (default) queues another run; `skip` drops the fire.
- **`missed`**: what happens to fires that were due while Aviary was stopped or the machine slept. `skip` (default) drops them; `run_once` runs a single catch-up run, however many fires were missed. Aviary persists each task's last fire, and checks for overdue fires every 30 seconds so it notices a wake from sleep.
- **`idle_timeout`**: how long a prompt run may go without any output (reply text, status or tool call) before Aviary stops it and marks the attempt failed with "agent did not start" or "run timed out: no output received for …". Defaults to `15m`; `"0"` disables it. A failed attempt is retried while attempts remain.

A project task's **`notify_on_finish`** decides whether its finished runs notify: empty (**Inherit**) follows the [scheduled project task run finished](/guide/notifications#events) notification, `always` notifies every finished run even with it off, and `never` stays quiet even with it on. Failed runs notify either way.

```yaml
tasks:
  - name: standup
    trigger: weekly
    days: mon,tue,wed,thu,fri
    at: "09:15"
    timezone: America/Toronto
    overlap: skip
    missed: run_once
    idle_timeout: 30m
    prompt: "Summarize what changed yesterday."
```

Each task keeps a run history of its last 20 fires: fire time, what fired it, status, a one-line summary and duration. `task_list` returns it with the next run time.

A running job streams its output, a line at a time, into the **Live Output** pane of the run details panel. When an attempt fails, the panel shows why, and the failure reason becomes the run-history summary.

### Managing schedules

| Tool | CLI | Purpose |
| --- | --- | --- |
| `task_schedule` | `aviary task add [agent] <name> <prompt> --every 2h` | Create or replace a task |
| `task_list` | `aviary task list` | Tasks with next run and last result |
| `task_update` | `aviary task update <name> --at 10:00` | Change fields; an empty value clears one, `enabled=false` pauses |
| `task_preview` | `aviary task preview [<name>] [--every 15m]` | Next fires of a saved task or unsaved trigger (default 3) |
| `task_run` | `aviary task run <name>` | Run now, ignoring the overlap policy; a paused task runs once and stays paused |
| `task_delete` | `aviary task rm <name>` | Delete a task file; `delete_data` (`--delete-data`) also deletes its session and run history |
| `task_session` | | The task's session, which every run shares, titled with the task's name |
| `task_upcoming` | | Next fires across enabled tasks (default 5, at most 1 per task), optionally for one project |

`aviary task add` and `update` take every trigger field as a flag (`--schedule`, `--trigger`, `--every`, `--at`, `--days`, `--timezone`, `--start-at`, `--overlap`, `--missed`); `--days` also accepts ranges such as `mon-fri`. The agent may be omitted when only one agent exists.

#### Duplicating a task

**Duplicate…** in a task's menu in the sidebar, its buttons on the Scheduled Tasks page, its page header, and the Duplicate button in its Code Loop board card's footer opens the create form prefilled with every setting of the task: prompt, type, trigger fields, timezone, overlap and missed policies, model override, Send To, precompile and enabled state, and its agent or project. Nothing is saved until you click **Create**.

The name gets the next free numeric suffix (`release` → `release-2`, `release-2` → `release-3`), checked in the destination: copying into a project whose agent has no task by that name keeps it. Change **Project** to copy the task to another watched project, or **Target** to switch between an agent task and a project task; the trigger preview and the cost estimate follow the destination. When the prompt mentions the source project (its `owner/repo`, GitHub URLs or checkout paths), the form warns and offers to replace those mentions with the destination's; **Keep as is** leaves the prompt alone. The copy starts with no compiled script, run history or session, and is compiled for its destination when precompile is on. Agents copy project tasks with [`project_task_duplicate`](/reference/mcp/projects#project-scheduled-tasks).

The task's settings page has a **Duplicate** button in its header too, beside **Reload** and **Save Changes**, for every task type, including project tasks opened from a Code Loop board. After you create the copy, its settings page opens so you can rename or tweak it. If the page has unsaved edits, Duplicate first asks whether to copy the **Saved version** or the task **With my edits**. Either way your edits stay on the page until you save or reload them. A workflow is copied straight away under the next free name, without the create form, since the form cannot edit its message trigger. On a narrow screen, or at a large text size, Duplicate, Reload and Revert move into the header's **…** menu when they don't fit on one line.

### Scheduled prompts

A `project` task runs its prompt on the board of a watched project, always on the project's agent. `project` names the project (its `owner/repo` target) and `model` optionally overrides that agent's model for the task's runs, exactly like a channel's model override: a `<provider>/<model>` string such as `claude/opus` or `anthropic/claude-sonnet-5-5`, validated the same way. Without it the agent runs the task with its own model. `model` can also list several interchangeable primaries, balanced per run by `model_balance` (`round_robin`, the default, or `random`, optionally weighted), so each run uses one of them; see [Model lists](/reference/config#model-lists). A model of a provider reached through a CLI runs the job on that CLI; any other model runs it on the agent itself with the overridden model, which needs the project to be attached to an agent. Task files and configuration written with the older `run_agent` or `cli` keys still load into `model` (a value naming only a CLI, such as `codex`, loads as `cli/codex`), and are saved back as `model`.

```yaml
tasks:
  - name: nightly-triage
    type: project
    project: lsegal/aviary
    model: claude/opus
    at: "02:00"
    timezone: America/Toronto
    overlap: skip
    prompt: "Triage issues opened since the last run and label them."
```

```bash
aviary task add assistant nightly-triage "Triage new issues" --project lsegal/aviary --model claude/opus --at 02:00
```

Core's scheduler owns the schedule; Code Loop only runs each fire as a job. The board shows each project task as one **Scheduled** card, however often it fires: it shows the next run (or **Paused**, or **Queued** while a fire waits on the overlap policy), and the last run's result (✓ succeeded, ✖ failed, ⚠ fell back to the model), when it ran and its summary. The summary wraps, clamped to 4 lines; when it is cut off, a **more** link opens the run, and clicking the summary also opens the run. A run in flight shows on the same card as **Running**, with its elapsed time and live output, and when it ends the card goes back to Scheduled with the new last run; runs never leave cards of their own, and finished runs never count under **Done**. A task whose last run failed also shows under **Failed** until a run succeeds or the failure is dismissed. Clicking the card opens the task's page. Its footer has **Run now**, **Pause**/**Resume**, **Duplicate…**, and last the gear (**Task settings**), which opens the task's full settings in the **Edit task** dialog, the only way to edit the task from a card. Stop cancels the run and Retry fires the task again through the scheduler, so the rerun lands in the task's run history; a scheduled job cannot be paused, and the shutdown checkpoint skips it. The run's last line of output becomes its run-history summary. The run's page, and the task page's last run and run history, show the full transcript of the Code Loop job it ran as. The transcript is kept with the task's run history (its last 32 KB, marked as truncated when longer), so it stays after the board job is cleared or expires under the project's `finished_ttl`. Project tasks need a schedule trigger, and the project must be watched when the task fires. Each run counts toward the project's [concurrency limit](/guide/projects#per-project-concurrency), when it has one, as well as the shared one.

Project tasks are scheduled tasks like any other: there is one list of them, one scheduler that runs them, and they are created and edited under **Agents → *agent* → Scheduled Tasks**: set **Task type** to **Project**, then pick the watched project and, optionally, a **Model override**, which the project's agent runs the task with instead of its own model. The picker takes one model or several; once two or more are picked it shows a **Balance across them** choice (round robin or random), and each run uses one of the picked models.

The project's board is a second place to create and edit the same tasks. Its **Schedule** button opens the same **Add task** dialog the **+** on **Scheduled Tasks** opens, with the task already set to type `project` and to target the project, so it creates a project scheduled task that also shows in **Scheduled Tasks**. A Scheduled card's gear opens the same **Edit task** dialog as the gear on **Scheduled Tasks**; the task's editor under Settings → Agents links to the project's scheduled items on its board. The board's **Up next** strip shows one chip per scheduled task whose next run is due within 5 minutes. A chip appears as its run enters that window and leaves once the run fires, and each chip opens its task's page. The strip is hidden when nothing is due that soon.

#### Board order

The board orders its cards by what needs attention now:

1. Running work: running jobs, and Scheduled cards with a run starting or running, most recently started first.
2. Waiting, paused and queued jobs.
3. Idle Scheduled cards, by next run, soonest first. Paused cards and cards with no next run come last.
4. Failed jobs, then finished jobs.

A Scheduled card moves to the top when its run starts and back among the idle cards when the run ends, live, with no reload. A card that is due soon stays among the idle cards until its run starts. The same order applies to the kanban **Scheduled** column, an agent's board of all its projects, and the **Scheduled** filter. In `aviary watch`'s TUI, Scheduled items with a run in flight lead the Scheduled column.

### Task pages and sessions

Every run of a task shares one session, named and titled after the task. In the control panel it lives under the task in the sidebar's **Scheduled Tasks** section, not in **Chats**. Renaming the task moves its session and its run history, including its run records and its last fire, to the new name, so the task page keeps its stats and runs and the schedule is not reset. A deleted task's session stays in **Chats**, and its kept run records are detached from the task's name, so a new task created under that name starts with an empty history.

Clicking the task in the sidebar opens its page, a dashboard for that one task:

- **Header** — the task's name, its schedule with the next fire, and whether it is enabled or paused, with **Run now**, **Pause**/**Resume**, and **Stop** while a run is active. **Run now** on a paused task starts one manual run and leaves the task paused. When an action fails, its error shows under the header until the next action. The chat icon shows or hides the chat panel, and the gear opens the task's settings.
- **Summary** — the task's [prompt summary](#task-summaries) in a card. **Show full prompt** expands the prompt below it, read-only and collapsed by default, with **Copy** and an **Edit** link to the task's editor.
- **Stats** — a row of pills: queued, running, succeeded and failed runs, success rate, the last run and its result, the next run, and the average duration. Clicking a count filters the run history.
- **Current run** — while a run is active, its status, start time, elapsed time and live logs, which keep scrolling to the newest line until you scroll up, with copy and stop buttons. When nothing is running, the last run's logs and result show instead.
- **Run history** — every run, newest first, with its start time, duration, result (succeeded, failed, canceled or skipped), and trigger (schedule, catch-up, file watch or manual), twenty at a time and filterable by result. A failed or skipped run shows why. **Open run** opens a run's full logs at its own URL, `/agents/<agent>/tasks/<task>/runs/<job id>`. A run's logs hold only the messages that run wrote to the task's session, so other runs, including ones that overlap it, and anything typed in the chat panel are left out. For a [project task](#scheduled-prompts), the run page, the **Current run** panel's last run and each run in the history show the transcript of the Code Loop job the run ran as.
- **Chat** — the task's session, in a panel along the bottom. Drag its top edge to resize it. On a phone it opens as a bottom sheet. Whether it shows and how tall it is are remembered in the browser.

### Task summaries

Each prompt, project and workflow task carries a short plain-language summary of its prompt, so you can tell what a task does without opening its editor. Aviary generates it once, when the prompt is saved, with the cheapest priced model of the agent's own provider (for example Haiku for an Anthropic agent), or with the agent's own model when none of its provider's models is priced, as with CLI models. Viewing a page never calls a model.

The summary is stored with the task as `summary`, plus `summary_key`, a hash of the prompt it describes, in `aviary.yaml` or the task file's frontmatter. Aviary writes both; you don't set them. When the prompt changes, the key no longer matches, so the old summary is dropped on the next load and a new one is generated. A failed generation is retried on a later config reload, at most once every 10 minutes.

The summary shows on the task's page, on the cards and list rows of **Scheduled Tasks**, on a project board's Scheduled cards and Scheduled column, and in the tooltips of its **Up next** chips, and the Scheduled Tasks search matches it. `task_list` returns it as `summary`. Until a task has a summary, these places show the start of its prompt instead. Script tasks have no generated summary: they show the script's leading Lua comment (`--` lines or a `--[[ ]]` block), or nothing when it has none.

### Workflows

A task with `trigger: message` is a workflow: it runs when a matching message arrives on one of the agent's channels instead of on a schedule, and replaces the agent's own reply to that message. Workflows are managed from their channel's settings and stay out of the Scheduled Tasks list. See [Workflows](./workflows.md).

## Output Delivery

Tasks that produce output can deliver it to a channel automatically. Set `target` to a channel route:

```yaml
tasks:
  - name: weather-monitor
    schedule: "*/5 * * * *"
    prompt: "…"
    target: channel:Weather Alerts
```

A run's final message is delivered verbatim, so a run that has nothing to report calls the `task_no_reply` tool with a short reason instead of saying so; it then delivers nothing, and its run log and run history show **Skipped reply** with the reason. See [Not replying](./workflows.md#not-replying).

A channel target picks one of the agent's channels by name: `channel:<name>`. The output lands in that channel's own session, under the agent's **Channels** sidebar section, and is sent on to the channel's `deliver_to` conversation. See [Delivery Targets](/guide/channels#delivery-targets).

- For sessions, use `session:<session-name>`
- For a Code Loop job, use `codeloop:<project>#<number>`, such as `codeloop:owner/repo#123`
- For a [notification](/guide/notifications#notify-from-tasks-and-workflows) with the run's summary, use `notify`, or `notify?failures` to notify only when a run fails
- In the control panel, a task's **Send Via** picks **Session**, **Code Loop job**, **Notify**, **Notify on failure only**, or one of the agent's channels by name

### Sending output to a Code Loop job

A `codeloop:<project>#<number>` target hands the output to a [Code Loop](/guide/code-loop) job the way a comment from an allowed commenter reaches it: an issue job, a Discussion job, or a [scheduled project run](#scheduled-prompts). `<project>` is the project as configured on an agent (`owner/repo`, or a project board URL), and saving a target whose project no agent has is rejected. For issue and Discussion jobs, what happens depends on the job's state:

- **Running or waiting:** the agent is interrupted and resumed in the same session with the output, so it sees it on its next turn.
- **Paused, queued, or failed:** the output is queued and the job keeps its state. The agent sees it when the job next runs. A failed Discussion job runs again when the next poll finds the thread still unanswered.
- **Complete:** the delivery fails with an error in the run log. A Discussion job is complete once its agent has answered the thread.
- **No longer exists:** the delivery fails, and the task's page warns that its job is gone.

Two optional settings change the paused and complete cases. Add them after the job number as `?resume`, `?reopen`, or `?resume,reopen` (for example `codeloop:owner/repo#123?resume,reopen`), or tick **Resume the job if it is paused** and **Reopen the job if it is complete** under the job picker:

- **Resume:** a paused job is resumed when output arrives, as the board's Resume button does, and the agent sees the output on its first turn. If the job cannot be resumed right now, the output stays queued.
- **Reopen:** a completed issue job is retried with the output, as the board's Retry button does, instead of failing the delivery. An answered Discussion job is never retried, so output to it still fails.

A scheduled project run's number is its fire time, so any run of a schedule names the whole schedule, and output to it is never rejected for a finished run:

- **A run in flight:** the agent is interrupted and resumed in the same session with the output, as for an issue job. A run still waiting for an agent slot starts with the output instead.
- **Between runs:** the output is queued for the schedule, and its next run starts with it, added to the end of the task's prompt. That run uses the model even when the task is [precompiled](#precompiled-project-tasks), because a script can't read the output. Output that arrives while a precompiled script runs, or too late for the run to see it, also waits for the next run.

The **Code Loop job** picker lists issue jobs, Discussion jobs, and schedules, one entry per schedule, and stores the schedule's latest run. A target saved from an earlier run still names the schedule, including after a restart, as long as the run is in the task's run history.

The job's transcript labels the output with the task or workflow that sent it, linking to the run. Each run's log records the delivery ("delivered to Code Loop owner/repo#123", linking to the job), and every delivery is written to the usage log.

Any text printed from a script — or returned from a prompt run — is delivered to that route. If the output is `SKIP` or empty, delivery is suppressed. This lets scripts opt out of noisy no-op notifications cheaply.

## The Precompiler

When a new scheduled prompt task is saved with precompile on, Aviary's precompiler runs an analysis pass in the background. It asks:

> Can this task be expressed as a fixed sequence of tool calls that produce the right output without further LLM judgment at runtime?

Tasks that qualify are **deterministic**: the tool calls and their arguments are fully knowable from the prompt, even if the data returned by those tools changes from run to run. Checking a fixed URL, querying a fixed API endpoint, reading a fixed file, and filtering results against a fixed threshold are all deterministic steps. Open-ended reasoning, fuzzy interpretation, and undiscoverable selectors are not.

When the precompiler decides a task can be compiled, it:

1. Generates a Lua script that reproduces the task's behavior exactly.
2. Validates the Lua syntax without executing it.
3. Stores the script beside the prompt in the task definition (`compiled` and `compiled_key`). The task stays a prompt task — future executions run the Lua script with zero token usage, and fall back to the model if the script fails.

A task whose prompt is not deterministic keeps running on the model.

The compilation itself costs tokens once. For any task running more than a few times per day, that cost is recovered quickly.

### Live feedback in the editor

The task editor and the workflow editor analyze a prompt as you type and show, under it, whether the precompiler would compile it (✔ deterministic, ◐ partial, or ✖ not deterministic), the estimated tokens and cost of each run, and a monthly projection for a recurring trigger. The analysis uses the agent's model, and its own tokens are recorded under the task editor in usage.

Analyses are cached on the server, keyed by everything that affects them: the prompt, task type, agent, target, project, trigger type (scheduled task or workflow), and Aviary's compiler version. The cache is kept in `<data-dir>/task-analyses.json`, so it is shared by every browser and survives reloads and restarts. Opening an editor whose prompt was already analyzed shows the last result immediately, labelled **Cached · checked 2h ago**, without calling the model. Editing the prompt analyzes it again once typing pauses, and changing it back shows the cached result. The model and precompile choices only change how a cached analysis is priced, so they never re-run it. Click **Re-check** to analyze again and replace the cached entry. A new Aviary release whose compiler changed re-analyzes every prompt, and a cached analysis expires after 30 days.

Precompilation is on by default: `task_schedule` and the **Add task** dialog set `precompile: true` on new scheduled prompt tasks. Pass `precompile=false`, or clear **Try to precompile**, to opt a task out. One-time tasks (`task_schedule` with `in`, or neither `in` nor a schedule) always run their prompt on the model. To change the default globally:

```yaml
scheduler:
  precompute_tasks: false
```

### Precompiled prompt tasks

A scheduled prompt task keeps its prompt and is precompiled beside it, as a project task is. Turn on **Try to precompile** in the **Add task** or **Edit task** dialog or in the task's editor under Settings → Agents, set `precompile: true` in its definition, or pass `precompile=true` to `task_schedule` or `task_update`. Aviary compiles the prompt into a script stored in `compiled` and `compiled_key`. Each run then executes the script without the model and falls back to a model run if the script fails. Recompiling, failing scripts and **Recompile** work as they do for [project tasks](#precompiled-project-tasks). `precompile`, `compiled` and `compiled_key` apply only to prompt and project tasks. A `type: script` task is already a script, so `aviary doctor` and config validation report those fields on it as an error.

### Precompiled project tasks

[Project tasks](#scheduled-prompts) can be precompiled too. Turn on **Try to precompile** in the **Add task** or **Edit task** dialog, or pass `precompile=true` to `task_schedule` or `task_update`. New project tasks follow `precompute_tasks`; a project task without `precompile` set stays on the model. Both editors show the same live feedback for project tasks as for agent tasks: ✔ deterministic, ◐ partial, or ✖ not deterministic, with the per-run token estimate and the monthly projection.

Like a precompiled prompt task, a project task is not rewritten into a script task. It keeps its prompt and stores the compiled script beside it (`compiled` and `compiled_key` in its definition, written by Aviary). The prompt is analyzed and compiled against the tools of the agent the task belongs to, with the clone it runs in described. Each run then:

1. Recompiles first if the prompt, the project, the agent's tools (including its allowed exec commands), or Aviary's compiler changed since the last compile. A new Aviary release whose compiler or script runtime changed recompiles every existing compiled task this way, including one whose script was failing. A prompt that is not deterministic is not analyzed again until one of them changes.
2. Makes a fresh clone of the project under Code Loop's clone directories and runs the script there, as the task's agent. Its tool calls are granted the clone. The script always has `exec`, even when the agent's own permissions don't include it: commands run in the clone with gh's authentication and can't use a `cwd` outside it, and an agent's allowed exec commands, when it has any, still apply. The compiler, `task_analyze`, and the script all see this same tool list. `AVIARY_CHECKOUT_DIRECTORY` and `GH_REPO` name the clone and the repository. `exec` runs commands directly, not through a shell, so the compiler is given the project's `owner/repo` and writes it literally in commands (for example `gh api repos/lsegal/aviary/commits/main`). The clone is removed when the script ends.
3. Falls back to a normal model run on the project's agent if the script, the clone, or the compile fails. The run shows **Succeeded via fallback** in amber instead of **Succeeded**, and the task page counts it under **Script failures**. Its result and chat message are the model's result plus a short note such as "Precompiled script failed (gh 404), fell back to the model; details in the run logs". The script's full error, including any Lua traceback, is only in the run's logs.

A compile is rejected, and the task keeps running on the model, when the script only raises an error, when it names the repository through gh's `{owner}/{repo}` placeholders or a shell variable such as `$GH_REPO` (which `exec` doesn't expand), or when the compiler's own reason says the task can't be done deterministically or should stay a prompt task.

Aviary never changes a task's `precompile` setting or discards its compiled script because runs fail. A failing script stays in place and each failed run falls back to the model, so the run still does its job. Aviary counts the script's failed runs in a row (`script_failures`) and keeps the last one's short cause (`script_last_error`). While the count is above zero, the task's card and page show a red **Script failing** chip with the last error, and the card's actions and the task page offer **Recompile**. The first failure of a streak sends one notification ("compiled script is failing"), and later failures stay quiet. A completed script run ends the streak, so the next failure notifies again.

Transient failures don't count as a broken script: a rate limit (gh's HTTP 403 or 429 that says "rate limit"), a GitHub 502, 503 or 504, or a network error such as a DNS or connection failure. The run waits and retries the script twice, after 15 and 45 seconds, and falls back to the model if it still fails, without adding to the count.

Task cards, the task page header, the task editor and the chips in the **Tasks overview** on an agent's **Scheduled Tasks** page show the task's compiled state, the same badges as for [workflows](./workflows#precompiled-workflows). Hover a chip for its details:

- **Compiled** — runs execute the compiled script with no model calls, falling back to the model if it fails.
- **Compiled (stale: prompt changed)** — the prompt changed since its script was compiled; saving compiles it again.
- **Script failing** — the compiled script failed its last runs, which fell back to the model; hover for the last error.
- **Compiling…** — the script is compiled in the background.
- **Compile failed** — the last background compile failed; hover for the compile error. Runs use the model. The chip changes from **Compiling…** to **Compile failed** once the attempt fails, instead of staying on **Compiling…**.
- **Not compiled** — the prompt is not deterministic enough to compile, so runs use the model; hover for the analyzer's reason.

A task that doesn't precompile shows no chip.

Click **Recompile** (or call `config_task_convert_to_script` for the task) to discard the script and compile a fresh one. Recompiling stays your action: Aviary doesn't recompile a failing script on its own, except when the prompt, project, tools or compiler change.

Run results, run history, usage, and Send To delivery are the same as for a project task that is not precompiled. A deterministic run records no model usage. A task whose work needs judgment, such as editing code and opening pull requests, is reported as not deterministic, with the analyzer's reason, and keeps running on the model.

## Example: Rain Alert Monitor

Consider a request like:

> "I want you to check the weather every 5 minutes and let me know if there are any days where it might rain (>30% chance)."

Submitted as a prompt task, this becomes:

```yaml
agents:
  - name: assistant
    tasks:
      - name: rain-alert
        schedule: "*/5 * * * *"
        prompt: >
          Check the weather forecast for the next 7 days. If any day has a
          precipitation probability above 30%, send me an alert listing those
          days and their percentages. Otherwise, do nothing.
        target: channel:Weather Alerts
```

After the task is created, the precompiler analyzes the prompt in the background. It identifies three deterministic steps: fetch the forecast with a fixed tool call, filter by a fixed threshold, and print a message or skip. Because all three steps are deterministic, it compiles the prompt to a Lua script and stores it beside the prompt:

```yaml
agents:
  - name: assistant
    tasks:
      - name: rain-alert
        schedule: "*/5 * * * *"
        prompt: >
          Check the weather forecast for the next 7 days. …
        target: channel:Weather Alerts
        precompile: true
        compiled_key: …
        compiled: |
          local result = tool.web_fetch({
            url = "https://api.open-meteo.com/v1/forecast"
              .. "?latitude=40.71&longitude=-74.01"
              .. "&daily=precipitation_probability_max"
              .. "&forecast_days=7&timezone=America%2FNew_York",
            format = "json"
          })

          local data = json.decode(result)
          local dates = data.daily.time
          local probs = data.daily.precipitation_probability_max

          local rainy = {}
          for i, prob in ipairs(probs) do
            if prob > 30 then
              table.insert(rainy, string.format("%s: %d%%", dates[i], prob))
            end
          end

          if #rainy == 0 then
            print("SKIP")
            return
          end

          print("Rain alert — days above 30% chance:")
          for _, day in ipairs(rainy) do
            print("  • " .. day)
          end
```

Every trigger after compilation runs this script directly. No LLM is invoked unless the script fails, in which case that run falls back to the prompt. The script calls `tool.web_fetch`, decodes the JSON, filters the results, and either prints `SKIP` (suppressing delivery) or emits the alert.

### Token Usage Comparison

| Mode | Tokens per run | Runs per day | Tokens per day |
|------|---------------|--------------|----------------|
| Prompt task | ~5,000 avg † | 288 | ~1,440,000 |
| Prompt task (precompiled) | **0** | 288 | **0** |

† Measured from real Aviary usage data across simple scheduled tasks (URL checks, API polls). Research tasks and multi-step workflows run significantly higher.

The precompiler runs once after task creation, and again only when the prompt or the agent's tools change. Depending on the complexity of the compilation pass, that costs roughly 2,000–8,000 tokens total — recovered within the first hour of a 5-minute recurring task.

## Writing Scripts Directly

You can skip the precompiler entirely and write the Lua script yourself. Set `type: script` and provide the `script` field directly:

```yaml
tasks:
  - name: disk-check
    type: script
    schedule: "0 * * * *"
    target: channel:Ops Alerts
    script: |
      local result = tool.bash({ command = "df -h /" })
      local pct = tonumber(result:match("(%d+)%%"))
      if pct and pct > 85 then
        print("Disk usage at " .. pct .. "% — investigate soon.")
      else
        print("SKIP")
      end
```

The Lua runtime exposes:

- `tool.<name>(args)` — call any MCP tool the agent has access to; returns a string or a decoded JSON table
- `json.encode(val)` / `json.decode(str)` — convert between Lua values and JSON
- `os.date(fmt)` / `os.time()` / `os.difftime(t2, t1)` — time utilities
- `print(...)` — emit output; joined lines are delivered to `target` when the run completes
- `tool.task_no_reply({reason = "..."})` — end the run without delivering anything, recording the reason in the run log
- `environment.agent_id`, `.session_id`, `.task_id`, `.job_id` — runtime context
- `trigger` — in a [workflow](./workflows.md) run, the message that triggered it: `trigger.message` (`text`, `sender`, `from_agent`, `timestamp`, `attachments`), `trigger.before` (the messages just before it), and `trigger.channel`, `.channel_type` and `.entry`; `nil` in other runs

File I/O, `os.execute`, `loadfile`, and `dofile` are disabled. Scripts run fully sandboxed with access only to the tools explicitly granted to their agent.

## Managing the Job Queue

The job queue shows all pending, running, completed, and failed jobs. You can inspect and control jobs through the control panel or directly via MCP tools.

**Stopping a job** — cancel a specific pending or running job by ID:

```
job_stop id=<job-id>
```

The job transitions to `canceled` status. If the job is actively running, its context is interrupted and the agent session is stopped; the run keeps its logs and delivers no partial reply to its target. Stopping a run from its chat session does the same. If the job is pending, it is removed from the queue without executing.

**Running a pending job immediately** — bypass the scheduled time and concurrency limits:

```
job_run_now id=<job-id>
```

**Querying jobs** — list jobs by date range, status, or agent:

```
job_query start=2024-01-01 end=2024-01-31
```

**Stopping all jobs for a task** — cancel every pending and running job for a given task:

```
task_stop name=<task-name>
task_stop name=<agent/task>
task_stop           # stops all pending and running jobs
```

The control panel Jobs page also provides a **Stop** button next to any running job and a **Run Now** button for pending jobs.

## Inspecting Compile Attempts

The control panel System area shows compile attempt records for every task. Each record includes the compiler's analysis, whether a script was compiled, and the reason if it was not. You can also query compile records through the MCP:

```
task_compile_query  — list compile attempts by agent, date, or status
task_compile_get    — fetch the full record for a specific attempt
```

This makes it straightforward to audit which tasks run compiled scripts, which run on the model, and why.
