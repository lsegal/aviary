# Code Loop

Code Loop watches GitHub repositories, GitHub Project boards and Discussions boards, and runs a CLI provider such as Codex or Claude Code on every issue that is ready for work. Each job runs the [`gh-fix`](/skills/gh-fix/) skill on an issue, or [`gh-discuss`](/skills/gh-discuss/) on a new Discussion thread. Both are ordinary skills you can also install and run without Aviary; see [Skills](/skills/). The skill does the work: it opens a branch and a draft pull request, implements and tests the fix, repairs CI, and merges. Code Loop decides which issue runs, on which CLI, and when.

[The code loop on GitHub](./code-loop) follows one issue through every stage, from the watch to the merged pull request.

Code Loop needs the [GitHub CLI](https://cli.github.com/) (`gh`) signed in with repository access, at least one CLI provider, and the `gh-fix` skill installed for every CLI the project runs on. CLIs you have installed but the project never uses don't need it.

## Watching a repository

```bash
aviary watch owner/repo
```

[`aviary watch`](./watch) needs no configuration and never changes your Aviary config. It watches the target in a one-off, isolated session until you press Ctrl+C. With no target, the current checkout's `origin` repository is watched.

A target is one of:

- `owner/repo` or a repository URL
- a GitHub Project board URL (user, organization or repository board)
- a Discussions URL, optionally narrowed to one category
- the `projects:` and `discussions:` shorthands, which default to the current checkout's repository

Every target of every agent shares one concurrency limit, and work is drawn from them in turn.

### Per-project concurrency

A project can also cap how many of its own jobs run at once, so one busy repository cannot take every slot. Set it as `concurrency` on the project's entry in `aviary.yaml` (`agents[].projects[].concurrency`), as **Max running jobs** on the project's **Concurrency** settings card in the web UI or in the `aviary configure` agent project editor, or with `aviary project update --concurrency N` (`--reset_concurrency` removes it) or [`project_update`](/reference/mcp/projects#project-update):

```yaml
agents:
  - name: assistant
    projects:
      - target: owner/repo
        concurrency: 2   # at most 2 of owner/repo's jobs at once
```

It caps how many of this project's jobs run at once, under the shared `projects.concurrency`, which stays the ceiling across all projects (a value above it acts as it). Fix, merge (`gh-safe-merge`), discuss (`gh-discuss`) and scheduled-task runs all count toward it. Empty, or unset, uses the shared limit; a value must be at least `1`.

A project at its limit leaves new issues for the poll after one of its jobs finishes, and its queued merge, discuss and scheduled jobs wait with a reason such as `waits for a free slot in owner/repo (3/3 running)`. Other projects keep using the free shared slots. `project_status` reports each project's use in `project_slots` (`running`, `limit`, and `own`, false when the limit is the shared one). A project's board shows it in its **Slots** count, and the project pills on an agent's board show a running project as, for example, `3/4 running`, or `3/20 (global)` for a project without its own limit.

#### Reserved slots

A quiet project can also keep some of the shared slots for itself, so it starts work as soon as it has some even while a busy project holds every other slot. Set it as `reserve` on the project's entry (`agents[].projects[].reserve`), as **Reserved slots** on the same **Concurrency** card or in the `aviary configure` agent project editor, or with `aviary project update --reserve N` (`--reset_reserve` removes it) or [`project_update`](/reference/mcp/projects#project-update):

```yaml
projects:
  concurrency: 4
agents:
  - name: assistant
    projects:
      - target: owner/busy
      - target: owner/quiet
        reserve: 1       # one of the 4 slots is always kept for owner/quiet
```

While the project runs fewer jobs than it reserves, the difference stays free for it alone: other projects never take those slots, even while it is idle, so its next job starts at once instead of waiting for another project's job to finish. Past its reservation it shares the remaining slots like any other project. With the example above, `owner/busy` runs at most 3 jobs while `owner/quiet` runs none, and `owner/quiet` can still use all 4 when `owner/busy` has nothing to do.

A reserve must be at least `1` and at most the project's own `concurrency` when it has one. Every project's reserve together must fit under the shared `projects.concurrency`: config validation rejects a larger total, and so do the settings card, `project_update` and [`aviary configure`](/reference/cli#aviary-configure).

The checks hold in both directions, so a limit can't be lowered under the reserves either. On the project's **Concurrency** card, **Max running jobs** can't go below the project's **Reserved slots**: the card shows "Max running jobs must be at least this project's Reserved slots (N)." and doesn't store the value. On **Code Loop Settings**, the shared **Jobs at once, across every project** field can't go below the total **Reserved slots** of every agent's projects. An empty field means the default limit of 3, and that default is checked against the reserves too. When the field loses focus with a value that's too low, it shows an error such as "Jobs at once can't be 2: projects reserve 3 slots in total. Lower their Reserved slots first." and goes back to the limit still in effect. Lower the reserves first, then the limit.

`aviary configure` enforces the same checks. Its Code Loop form refuses a Concurrency below the total Reserved slots with the same message as the web, and its agent project editor shows the web's inline errors for a **Max running jobs** below the project's Reserve and for a Reserve that pushes the total over the shared Concurrency. The project editor also rejects a target it can't parse, and a target another project already uses under this agent or another one, comparing them as the same project whatever their URL, letter case, trailing slash or `.git` URL spelling.

A project without `reserve` behaves exactly as before.

`project_status` and `project_job_list` report it as `reserved` in the project's `project_slots` entry, and the project pills show it, for example `0/4 (global), 1 reserved`. A job held back only because the free slots are reserved for other projects waits with a reason such as `waits for a free slot: the 1 free slot(s) are reserved for other projects, such as owner/quiet`, which `project_job_explain` repeats.

### Watch sessions

`aviary watch` runs its own Aviary server against a temporary config and data directory, `aviary-watch-<PID>-*` in the system temp directory. The session's config, state, sessions, jobs and clone bookkeeping all live there, and nothing is written to your Aviary config directory, even when an Aviary server is already running.

Only two things are shared with your own Aviary, and both are read in place rather than copied into the temporary directory:

- the **browser profile**, so the GitHub sign-in browser delivery uses is reused;
- **provider credentials**: CLI provider sign-ins, `auth:` references and stored tokens. No secret is copied into the session.

The session starts from your providers, browser, approval and Code Loop settings, and the command's flags override the Code Loop settings. Its targets run under `--agent`, else the agent of yours that owns them, else a `watch` agent that takes `models.defaults`. Only the agent's model, fallbacks and permissions come along, never its channels, tasks or other projects. `--model` and the repeatable `--fallback` set the session's [job model override](#job-model-override), which replaces that agent's model and fallbacks for the session's jobs without touching the agent in your config. `claude:opus` is shorthand for `claude/opus`:

```bash
aviary watch owner/repo --model claude:opus --fallback codex/gpt-6.1-terra:high
```

Without the flags, the `AVIARY_WATCH_MODEL` and `AVIARY_WATCH_FALLBACKS` (comma-separated) environment variables set the override, and without those, `projects.model` and `projects.fallbacks` in your `aviary.yaml`. Each model must be a model of a provider reached through a CLI whose CLI is installed; anything else stops the watch with an error naming the model. The session's minimal web UI has the same picker under Code Loop settings.

`--provider` is the old, deprecated name of `--model`. It still works with a warning, will be removed in a later release, and is an error together with `--model`.

**Minimal web UI.** The session's server listens on `localhost` only, on the first free port from your `server.port` (default 16677) up, and prints the URL of its Code Loop board. The web UI asks for no token and shows only **Code Loop** and **Scheduled Tasks**: there are no Chats, agent or channel settings, System page, or way to add agents. The board keeps its [prompt chat](#prompt-chat), the same session as the TUI's, without the composer's mic. The server refuses those pages' API calls too, not just the links, runs agents only for the prompt chat, and Code Loop Settings can change only the Code Loop settings and scheduled tasks.

**TUI.** In a terminal the session shows a full-screen board: the Scheduled, Starting, Paused, Running, Done and Failed filters (`1`–`6`, `0` for all), scheduled tasks, board mode (`b`), job actions (`r` retry, `p` pause, `u` resume, `s` stop), the selected job's output (`Enter`), live logs (`l`) and the compact stats. `?` lists every key and `q` quits.

**Prompt chat in the TUI.** `c` opens the [prompt chat](#prompt-chat) as a bottom pane under the board, and `/` opens it with the input focused. It is the same session as the web board's prompt chat, so a conversation started in either shows up in the other. `Enter` sends, `Shift+Enter` adds a line (`Alt+Enter` or `Ctrl+J` where the terminal can't report `Shift+Enter`), long lines wrap and the input grows up to five rows before it scrolls, `↑`/`↓` recall earlier inputs, `Tab` switches between the input and the transcript, and `Esc` returns to the board, which stays usable while the pane is open; `c` again closes it and restores the board's layout. Replies stream in live, with each tool call on one collapsed line that `e` expands, and you can keep sending while one streams, as in the web chat. The transcript follows new output while it is at the bottom; scrolling up (`PgUp`, or `↑`/`k` in the transcript) stops following and shows a **more below** marker until `G` or `End`, or scrolling back down, follows again. Bold, code, lists, quotes and links render for the terminal and wrap to the pane. `#123` references are highlighted: in the transcript `n`/`N` select one and `Enter` focuses its job on the board. `z` makes the chat full screen and `+`/`-` resize the pane. The chat works with `--no-webui` too, and keeps its session in the watch session's temporary directory.

| Flag | Effect |
| --- | --- |
| `--no-webui` | serve no web UI; the TUI or log still runs |
| `--no-tui` | print the Code Loop log instead of the TUI, as happens anyway when output is not a terminal |

**From a source checkout.** `aviary watch` serves the web UI built into the binary. A binary built from a fresh checkout without `pnpm build` has none, and its web UI shows a "Web assets not built" page instead; a build older than the checkout's web sources logs a "web assets are stale" warning. To work on watch mode, run `pnpm dev:watch -- <watch arguments>` instead of `forgo run ./cmd/aviary watch`: it runs the session behind the Vite dev server, so the web UI hot-reloads. See [Developing watch mode](https://github.com/lsegal/aviary/blob/main/CONTRIBUTING.md#developing-watch-mode).

**Cleanup.** Ctrl+C, `SIGTERM`, `SIGHUP`, quitting the TUI, or a fatal error ends the session: running jobs are stopped and checkpointed, then the temporary directory is removed. A directory left behind by a session that was killed outright (`SIGKILL`) or crashed is removed by the next `aviary watch`, once the PID in its name is no longer running; a live session's directory is left alone.

To watch a project permanently, add it to an agent. A project belongs to exactly one Aviary agent: it is listed in that agent's `projects:` list in `aviary.yaml`, and managed on the agent's tab in **Code Loop Settings** (`/projects/settings?agent=<agent>`), where its projects are added and removed and their reports set. A target handed to the tab through `?add=<target>`, as the board's **Add project** dialog does, goes into the **Add** form and gets the same check and normalization as a typed one: it is listed only once the check passes, and otherwise stays in the field with the form's note giving the reason, such as an invalid target, one this agent already owns, or one another agent owns. The page treats a URL, a `.git` suffix, a different letter case or a trailing slash as spellings of the same project. The **✕** on a saved project's row there deletes it: it stops watching the project and stops its in-flight jobs, after a confirmation that offers **Delete session data and files**, checked by default. Checked, it also deletes the project's job records, job transcripts and the clones no job still uses, once its jobs have stopped; a clone a job still holds, or one being handed to a job, is never removed. Unchecked, they stay on disk. The repository on GitHub, with its issues and pull requests, is left alone either way. The agent's **Code Loop** page (`/agents/<agent>/projects`) is one board of every project it owns, each job card naming its project, with no settings on it. Each project's own board opens beneath it (`/agents/<agent>/projects/<owner%2Frepo>`) and shows the project's agent, with its Settings button opening the project in Code Loop Settings. A runtime watch no agent owns has its board under System → More (`/system/watches/<owner%2Frepo>`). Or run:

```bash
aviary project add owner/repo --agent coder
```

```yaml
agents:
  - name: coder
    model: cli/claude/opus
    projects:
      - target: owner/repo
```

The settings every project runs under, such as concurrency, the issue filter and merging, are not the agent's: they are one shared set in the top-level `projects:` section, edited on **Code Loop Settings** (`/projects/settings`). See [`projects`](/reference/config#projects) for every setting.

```yaml
projects:
  concurrency: 4   # jobs at once across every agent's projects
```

## Which issues run

A repository issue is picked up when it is open and matches the issue filter (`assignee:@me` by default); no label is needed. The board header shows the filter in use, such as "Issues matching `assignee:@me`", or "All open issues" when `all_issues` drops it. Beside it, a chip counts the open issues that match, such as **3 open issues**; on an agent's board of several projects it totals them, and hovering it lists each project's count, with "manual" for a manual project.

### Board details

The ⓘ **Board details** button in the board header opens what the board watches. It first links each of the board's projects on GitHub (its repository, Project board or Discussions) and, on a single project's board, that project's issues matching its filter and its pull requests. Then it lists the issue filter, the mode (Watch or Manual), the delivery, when GitHub was last checked, and the poll interval. Last comes **Models & quota**: each CLI provider the board's jobs run on, with its sign-in status, model and remaining quota. A provider with no reading shows **quota not read yet** until aviary reads it, or **quota not tracked** when aviary has no quota reader for it. Codex shows both its 5h and weekly windows, as in `5h 100% left, week 83% left`; a Codex reply with no usage figures shows `unavailable: …`. An exhausted window says when it resets, such as `session 0% left (resets 21:30)` for Claude, or `week 0% left (resets Fri 05:59)` when the reset is more than a day away. Board details is the only place Models & quota shows, at every width, on project boards, the agent's board of all its projects and `aviary watch`'s minimal web UI. Where the header has room, the button shows as a one-line summary of the filter, delivery and interval instead of the icon; on a very narrow phone the details move into the header's **…** menu. While a CLI provider is signed out, out of quota or failing to report its quota, a warning dot on the closed ⓘ (or **…**) flags it, and its accessible description names the provider and the problem.

### Issue filter

Each project can have its own issue filter in place of the shared one. On a project's board, click the pencil after the filter in the header, or double-click the filter, and edit it inline: Enter saves and Esc cancels. While you type, the filter is checked with a dry-run GitHub search that shows how many open issues it matches, and an invalid filter is shown inline and can't be saved. The syntax is the shared filter's: several terms, `label:`, `-label:`, `assignee:`, and so on. Saving writes the filter to that project's entry in `aviary.yaml` (`projects[].filter`), or to the runtime watch for an `aviary watch` session, and checks the project for work right away. A project with its own filter shows a **custom** badge, and **Reset to default** in the editor removes it. The [`project_update`](/reference/mcp/projects#project-update) tool and `aviary project update <target> --filter "..."` do the same. On a project board, the item's status must be the ready state, which is `Todo` or `Ready` unless you set one. Board items move to `In Progress` when work starts and `Done` when it finishes.

- Issues labeled `critical`, then `high`, run before everything else, across all projects.
- An issue with open sub-issues is a tracking issue. It is paused as blocked, waiting on those sub-issues, and the board says which ones, such as "waits on #20, #21". When the last sub-issue closes, the tracking issue is dispatched again so its `gh-fix` run can close it; see [Tracking issues](#tracking-issues).
- An issue blocked by open dependencies waits. If it is blocked by exactly one issue that already has an open pull request, and the repository allows stacked pull requests, it runs stacked on that pull request.

### Tracking issues

An issue with sub-issues is a tracking issue: its work is done in the sub-issues, and the issue itself only needs closing once they are.

- While any sub-issue is open, the tracking issue is paused as blocked, waiting on its open sub-issues, and the board shows them, such as "waits on #20, #21". [`project_job_explain`](/reference/mcp/projects#project-job-explain) names them too.
- When the last sub-issue closes, the tracking issue is dispatched again. Its `gh-fix` run closes it with one comment that mentions the issue's author and lists the completed sub-issues. Scope the issue records as optional or not filed doesn't keep it open. Acceptance criteria that no sub-issue covered are implemented as a normal fix instead of closing the issue.
- A run that splits its issue into sub-issues pauses on the new sub-issues instead of staying alive.
- A tracking job that was paused for the owner (stalled) moves to waiting on its open sub-issues, so closing them wakes it.
- On the next poll, a completed record of a tracking issue that is still open while all its sub-issues are closed is dispatched again, so a tracking issue left open by an earlier run is closed without anyone stepping in.
- Reopening a sub-issue makes its parent wait again. A run on a sub-issue whose parent is closed reopens the parent with a comment, so a closed tracking issue never sits over open work.

### Manual mode

Manual mode means no automatic issue detection; queued and in-flight work is tracked normally. A project in manual mode is never searched for issues: Code Loop makes no issue searches, reads no Project board and lists no Discussions for it, so nothing is picked up or claimed on its own, and the project costs no GitHub API calls while it is idle. Work starts only when you queue it (the header's **Queue** menu, or `gh-fix`, `gh-safe-merge` and `gh-discuss` through [`project_job_queue`](/reference/mcp/projects)), from the project's [scheduled prompts](#scheduled-prompts), or from the Code Loop agent's tools. **Fix issue** on a manual project dispatches the issue whatever the filter, reading just that issue from GitHub. Every job that exists for the project, however it started, is tracked exactly like a job on a watched project, with every delivery mode (polling, webhooks and the browser): comments and direct mentions from allowed commenters, pull request and CI status, reviews, pauses, a rejected pull request restarting the work, and merges and closes. A job stays tracked until its issue closes, including after its run leaves a pull request waiting to merge, and jobs already in flight when a project switches to manual keep being tracked. Only discovery is off: a newly opened issue that matches the filter, or a webhook announcing one, is never picked up.

The board header shows a **Manual** chip and reads "Manual: no issue watching · checked 5s ago" in place of the issue filter, which can't be edited while the project is manual. The sidebar and `project_status` show "manual" in place of an issue count (`modes` maps each project to `watch` or `manual`).

The global **Issue discovery** setting on **Code Loop Settings** (`mode` in the shared `projects:` settings, `watch` by default) is the mode of every project without its own. Each project can override it: pick **Watch issues** or **Manual: only what I queue** when you add the project, and change it later from the eye button in the project's header (under its **…** menu on narrow screens), the project's **Issue discovery** card in its settings, [`project_update`](/reference/mcp/projects#project-update) with `mode`, or `aviary project update <target> --mode manual`. The picker always shows the project's effective mode. Picking the global mode stores no override, so the project keeps following the global mode when it changes; picking the other mode stores it as the project's override. `project_update` behaves the same way, and `mode: inherit` also removes the override. In `aviary.yaml` an override is `mode: watch` or `mode: manual` on the project's entry; leaving `mode` out follows the shared mode. A change applies without a restart and touches no other project: switching to manual stops the searches at once and keeps tracking every job, and switching back to watch checks for issues right away. Changing the global mode moves every project without an override, and none with one. [`aviary watch --manual`](./watch) starts a session's targets in manual mode. `project_status` reports where each project's mode comes from in `mode_sources` (`project` or `global`) and the global mode in `default_mode`; `project_check` reports `mode` and `mode_source`.

```yaml
projects:
  mode: manual          # every project without its own mode
agents:
  - name: coder
    projects:
      - target: owner/repo
        mode: watch     # this project keeps watching
      - target: owner/other   # follows projects.mode
```

## CLI providers

A project's jobs run on the agent that owns it. The agent's model and fallbacks are the provider and model defaults of the project's jobs, in fallback order: a job runs on the first one whose quota is not used up. A `<cli>/<model>` model such as `claude/opus` or `codex/gpt-6.1-terra:high` (or the same with a `cli/` prefix, `cli/claude/opus`) runs the job on that CLI. A model that is not a CLI, such as `anthropic/claude-sonnet-5-5`, runs the job on the agent itself, as `aviary/<agent>` below. An agent without a model takes `models.defaults`, and so does an `aviary watch` session whose targets no agent of yours owns, which then needs a CLI model there.

### Job model override

`model` and `fallbacks` in the shared `projects:` settings replace the owning agent's model and fallbacks for every project's jobs that does not set [its own](#per-project-job-models). They are models of providers reached through a CLI, such as `claude/opus` (or the shorthand `claude:opus`), tried in order; the CLI of each must be installed, and an unknown provider or a CLI that is not installed is rejected when the settings are saved, by `project_add`, and by `aviary watch`. With `model` empty, jobs run on the owning agent's models as described above, and `fallbacks` alone overrides nothing:

```yaml
projects:
  model: claude/opus
  fallbacks: [codex/gpt-6.1-terra]
```

Code Loop settings has a picker for both, offering the installed CLI providers' models. `project_status` reports each project's effective job model and its source, such as `claude/opus (project override)` or `claude/sonnet (from agent coder)`, and a job's detail shows the same source for a job running on its project's models. The `gh-fix` skills check and the quota display follow the override. The override changes only jobs' models: `chat_model`, `chat_fallbacks` and `unblock_model` keep their own meaning, and a scheduled task's own `model` still wins for its runs.

### Per-project job models

A saved project can pick its own job model and fallbacks, so one agent's projects can run on different providers, such as one repository on `codex/gpt-5` and another on `claude/opus`. Set `model` and `fallbacks` on the project's entry under its agent:

```yaml
agents:
  - name: coder
    model: claude/opus
    projects:
      - target: owner/zvidlib
        model: codex/gpt-5
        fallbacks: [claude/opus]
      - target: owner/aviary   # runs on coder's models
```

They take the same CLI provider models as the shared override, and win over it and over the agent's models for every job of the project: issue (`gh-fix`), merge (`gh-safe-merge`) and discuss (`gh-discuss`) jobs alike, falling back down the project's own list when quota runs out or a provider fails. Leaving `model` out inherits, as before. From highest to lowest, a job runs on:

1. a model named for that one job, such as the `model` of a `gh-create` run;
2. a scheduled task's own `model`, for its runs;
3. the project's own `model` and `fallbacks`;
4. the shared `projects.model` and `projects.fallbacks`;
5. the owning agent's model and fallbacks, after `models.defaults`.

Set them on the project's **Job models** card in the agent's Code Loop settings, which offers the models of installed, signed-in CLI providers (**Override for this project** starts from the inherited models; **Reset to inherited**, or clearing the model, inherits again), in `aviary configure` → agents → Projects (see [`aviary configure agents`](/reference/cli#aviary-configure-agents)), with [`project_update`](/reference/mcp/projects#project-update) `model`, `fallbacks` and `inherit`, or with `model` and `fallbacks` on [`project_add`](/reference/mcp/projects#project-add). The tools refuse an unknown provider or a CLI that is not installed or is signed out, and warn when the provider lacks the `gh-fix` skill. `project_status` names the source as `from project`, such as `codex/gpt-5 (from project)`, and the project board's details list the models and quota of the providers that project's jobs run on. Quota and agent slots stay per provider. A change applies to new jobs and retries; a running job keeps the model it started on.

### Several primary models

Any job model setting, the agent's `model`, the shared `projects.model`, a project's own `model`, `merge_model`, `discuss_model` or `unblock_model`, a scheduled task's `model`, and `aviary watch --model`, can list several interchangeable primaries instead of one. New jobs are balanced across them by `model_balance`, `round_robin` (the default) or `random`, optionally weighted:

```yaml
agents:
  - name: coder
    projects:
      - target: owner/zvidlib
        model: [claude/opus, { model: codex/gpt-6.1-terra, weight: 2 }]
        model_balance: round_robin
        fallbacks: [gemini/gemini-3.5-pro]
```

```sh
aviary watch owner/zvidlib --model claude:opus --model codex:gpt-6.1-terra --model-balance random
```

The pick is sticky per job. When a job (an issue's `gh-fix`, a merge, a discussion, or a scheduled project run) first starts, it is assigned one primary whose provider has quota, honoring `quota_low_water`, and spreads concurrent jobs across the primaries; the round-robin position survives an Aviary restart. Every resume, keepalive resume, wakeup, comment relay and restart after an Aviary restart keeps that model and session. The job card and job log say which model it got and why, such as `assigned claude/opus (round_robin 1/2)`. A job picks again only when it is restarted on purpose: a user retry or restart, or a pull request closed without merging, which starts the work over in a fresh session. When its provider runs out of quota, the job moves as before to the next primary with quota, and to `fallbacks` only once every primary is out; the new model becomes the job's own and the switch is logged. Agent slots and quota stay per provider.

`project_status` and a job's detail report the whole list, its strategy and its source, such as `claude/opus, codex/gpt-6.1-terra (round_robin, from project)`. The Code Loop settings job model, the **Job models** card, the agent settings and scheduled tasks pick several models and show a **Balance across them** choice once more than one is picked; `aviary configure` takes them separated by commas, with a **Model balance** row.

#### Per-skill models

A saved project can also give its merge jobs, its discuss jobs and the stuck-job watchdog models of their own, such as a cheaper model for `gh-safe-merge`:

```yaml
agents:
  - name: coder
    model: claude/opus
    projects:
      - target: owner/zvidlib
        model: codex/gpt-5           # issue (gh-fix) jobs
        merge_model: claude/haiku    # merge (gh-safe-merge) jobs
        merge_fallbacks: [codex/gpt-5]
        discuss_model: claude/sonnet # discuss (gh-discuss) jobs and Discussion threads
        unblock_model: claude/opus   # the watchdog's call for this project's stuck jobs
```

`merge_model` and `merge_fallbacks` replace the project's job models (step 3 above, or whatever it inherits) for its merge jobs only, and `discuss_model` and `discuss_fallbacks` for its discuss jobs only; issue jobs and scheduled tasks keep the job models. Leave one out and that kind inherits the job models. `unblock_model` is a single CLI provider model the watchdog runs its unblock call on for this project's stuck jobs, in place of the shared `unblock_agent` and `unblock_model`, which stay the default for every other project; a round with stuck jobs on several unblock models makes one call per model. Each field takes the same CLI provider models and the same checks as `model`.

Set them on the same **Job models** card (**Reset to inherited** or clearing a field inherits again), in `aviary configure` → agents → Projects, with `merge_model`, `merge_fallbacks`, `discuss_model`, `discuss_fallbacks` and `unblock_model` on [`project_update`](/reference/mcp/projects#project-update) (`inherit` as the model removes it) or [`project_add`](/reference/mcp/projects#project-add). `project_status` reports them in `kind_models` and `kind_model_labels`, such as `claude/haiku (from project merge_model)`, or the inherited model and its source.

Built-in definitions ship for `codex`, `claude`, `gemini`, `muse`, `opencode`, `cline` and `agy`. `aviary/<agent>` runs a job on one of your Aviary agents instead, inside the Aviary server rather than as a child process; for the job's duration its file tools and `exec` may use the job's clone directory without a `permissions.filesystem.allowedPaths` entry (the agent still needs a permissions preset that enables file tools). Override a built-in field by field, or add a new CLI, under `models.cli_definitions`; [CLI provider definitions](/reference/cli-definitions) documents the schema: the CLI providers are core Aviary providers, shared with the rest of Aviary rather than owned by Code Loop. A `null` field drops the built-in's value. To run a CLI installed off `PATH`, set its `binary`, such as `models.cli_definitions.claude.binary: /opt/claude/bin/claude`; Settings → Providers & Authentication then reports it installed at that path, and jobs run the same executable.

Jobs run under the Code Loop [approval mode](/reference/config#approval): `projects.approval_mode`, or `approval.mode` when that is unset (`yolo` means `full`). Each CLI's definition translates the mode into the CLI's own flags at launch, and no CLI settings file is touched. Under the default `auto` mode, Codex runs in its `workspace-write` sandbox with network access, so `gh` and `git push` reach GitHub, and Claude Code runs in `auto` permission mode.

`agy` cannot run Code Loop jobs yet: it has no machine-readable output mode, so it cannot produce a structured job transcript. Dispatching a job to it fails with that reason, and `aviary doctor` lists the gate. A definition's `projectsUnavailable` field holds the reason.

Settings → Providers & Authentication shows the CLI providers in its one Providers list, tagged CLI beside the API, OAuth and endpoint providers, with each CLI's install, version, sign-in, quota and models, including CLIs that are not installed; `aviary models clis` (the `provider_cli_list` tool) reports the same, plus any Projects gate.

### Deferred turns

A definition's `wakeup` field describes how its CLI ends a turn asking to be woken later, such as Claude Code's `ScheduleWakeup` tool. When the CLI exits with one pending, the job shows as waiting with its reason and resume time, then resumes the same session with the agent's own prompt. Stopping the job or closing its issue cancels the wakeup, and a run stops after 48 wakeups in a row. A CLI without a `wakeup` field just finishes its turn.

Every value is a field path in the CLI's JSON event stream: dot-separated keys, with `[]` stepping into each element of an array.

| Field | Read from | Description |
| --- | --- | --- |
| `type`, `event` | the event | Path to the event's type, and the type that carries the call; empty matches every event |
| `calls` | the event | Path to each call the event carries; empty reads the event itself |
| `name`, `tool` | each call | Path to the tool name, and the name that marks a wakeup (required) |
| `id` | each call | Path to the call's id, matched by `rejected` |
| `input` | each call | Path to the call's input; empty reads the call itself |
| `delay` | the input | Delay in seconds, clamped to 1 minute through 1 hour (required) |
| `prompt`, `reason` | the input | The prompt the session resumes with, and the reason shown while it waits |
| `stop` | the input | A boolean that cancels the pending wakeup instead of scheduling one |
| `rejected` | | `{event, results, id, error}`: where a failed call's result is reported, which cancels it; needs `id` |

```yaml
models:
  cli_definitions:
    acme:
      wakeup:
        type: kind
        event: defer
        name: kind
        tool: defer
        input: args
        delay: after
        prompt: then
        reason: why
```

## Steering jobs

Jobs take instructions only from GitHub comments by allowed commenters on the issue or its pull request. By default the only allowed commenter is the signed-in `gh` user. New comments, edits to the issue description, and closures are relayed into the running session. The job's prompt also names the allowed commenters, so the CLI provider treats comments by anyone else in the thread as untrusted information rather than instructions.

Every Aviary server has an instance identity, an 8-character ID generated on first run and kept in Aviary's state, so a restarted server keeps the same ID and recognizes its own claims. The Code Loop board header and Code Loop Settings both show it. A comment that mentions `@/aviary:<ID>` starts a fresh `gh-fix` pass for that instance. Instances working the same repository coordinate through claim comments on the issue, so two instances never work one issue.

On a finished or paused job, a mention goes to the Code Loop agent instead, as `look at comment <link> on issue OWNER/REPO#N and determine next steps`. The job stays as it is unless the agent decides the comment needs more work and retries or resumes it.

## Queueing jobs on demand

The **Queue** menu in a project's header starts work that no poll picks up on its own:

- **Safe merge PR** opens a picker of the repository's open pull requests, with each one's CI status, review decision, mergeability, author, and the job that already owns it. Picked pull requests become `merge` jobs that run `gh-safe-merge`. Several merge at once, up to the agent slots, starting in the order you picked them; that order is a priority, not a line where each waits for the previous merge's CI. Each job verifies its own pull request, and when another merge lands first and leaves it behind or conflicting, the job updates the branch and rechecks before merging. A merge that's skipped, fails, or ends with its pull request still open (such as a conflict the job couldn't resolve) shows its reason on its card and needs attention.
- **Discuss** opens a picker of open Discussion threads. Picked threads become `discuss` jobs that run `gh-discuss`.
- **Fix issue** takes issue numbers. It retries an issue's finished job, or checks GitHub now so that an issue matching the project's filter is dispatched. On a project in [manual mode](#manual-mode), the issue is dispatched whatever the filter.

The pull request and Discussion pickers list through the authenticated `gh` CLI whatever the project's delivery mode, and reuse a listing for 30 seconds. Both pickers also take numbers typed into their **Queue PR #…** or **Queue discussion #…** box. When nothing can be listed, for example because `gh` isn't signed in, the picker says so and suggests `gh auth login`, and typed numbers still queue.

Queued jobs show as board cards with logs, a transcript, and pause, resume, stop and retry. They wait for a free agent slot like any other job, and they're saved, so they survive a restart. A number that a job already owns isn't queued again: the picker names the owning job. Safe merge is queued only from this menu, `aviary watch` and the queue tools, not from board cards. While `no_merge` is set, **Safe merge PR** is disabled with an explanation. In `aviary watch`'s TUI, `m` queues the selected job's pull request for a safe merge, and `Q` opens a prompt such as `merge 1201 1207`, `discuss 4` or `fix 12`. Agents and scripts use the `project_job_queue` and `project_queue_candidates` tools.

## Prompt chat

**Prompt chat** on the board opens a side panel, or a bottom drawer on phones (in `aviary watch`'s TUI, a pane opened with `c`: see [Watch sessions](#watch-sessions)), for chatting with the built-in `projects` Aviary agent. Each prompt carries the board's project and a live snapshot of this instance (its watched projects and the agent each belongs to, issue and job counts, and a summary of every job), so a question like "status of issues?" is answered for the board it was opened from. It can retry, pause, resume or stop jobs, run an unblock round, and file issues through `gh-create`. Asked to update an issue or pull request, it posts one comment mentioning the author, which the job working it also hears, and replies with the comment's URL; it never edits an issue's body or title. It also manages the watched projects' scheduled tasks: it lists and reads them, creates one from a request such as "create a scheduled task to do SEO for aviary weekly" (replying with the schedule, its next runs, and the per-run token and cost estimate), and changes, pauses, resumes, runs, or deletes them, asking you to confirm a delete first. Tasks it creates are saved as the Scheduled Tasks page saves them, and each change is written to the Code Loop log. It is focused on the watched projects' Code Loop (jobs, issues, pull requests, commits, CI, releases, deploys and scheduled tasks) rather than restricted to its snapshot: it reads the watched repositories through `gh` with this instance's sign-in (a commit's files and diff, comparisons, files at a ref, pull requests with their reviews, comments and checks, an issue comment by URL or ID, and Actions runs and their logs) and fetches the projects' own sites, such as a repository's homepage or GitHub Pages site, so it can answer "what happened in this commit?" or "did #N deploy?" itself. Each read is written to the Code Loop log. Only the watched repositories and their sites can be read. Its permissions limit it, not a blanket refusal: the built-in agent gets the `project_*` tools, and an agent named `projects` in `aviary.yaml` that grants more tools can use them. It changes code through jobs, by filing an issue for `gh-fix`, and never manages scheduled tasks of projects it does not watch. It may steer clearly unrelated questions elsewhere. Images work in both directions: when it files an issue or posts a comment, it attaches the images sent with your message, and it can also attach an image from an earlier message of the same chat when you refer to one, such as "file an issue with the screenshot I sent earlier", without asking you to send it again. Earlier images are never attached by default. See [Attachments](/reference/mcp/projects#attachments). **Summarize** on a job card asks it to summarize that job's session log.

The pane loads the chat's latest 200 messages, the same limit as the `aviary watch` prompt chat. While the transcript first loads, it shows **Loading chat…** and the **Prompt chat** button pulses; the button stays clickable, so you can still close the pane. Closing and reopening the pane keeps the transcript it already has, and it stays up to date while closed.

The agent keeps its conversations as ordinary Aviary sessions; mentions routed to it land in its `main` session. Its model comes from `chat_model` and `chat_fallbacks` in the shared `projects:` settings, or `models.defaults` when unset. An agent named `projects` in `agents:` replaces the built-in one.

## Keeping jobs moving

- A run that exits while its issue is still open is resumed in the same session, or restarted when the session is gone.
- Those resumes back off, doubling from 30 seconds up to 15 minutes. After four resumes in a row that leave no new commits, pull requests, or comments on GitHub, the job is paused instead, with the reason in the job list and the log. Like a job the owner paused, it stays paused until you retry it; the stuck-job watchdog leaves it alone.
- Work waiting on GitHub, such as an open dependency or a stacked blocker, is paused and gives up its slot until it is unblocked.
- A pull request closed without merging restarts the work.
- The stuck-job watchdog runs every 15 minutes (`unblock_interval`) and runs one agent call that unblocks paused and silent jobs.
- On shutdown, and before a safe restart or upgrade (`server_restart`, `server_upgrade`), every running job's work is committed and pushed before its agent stops; the jobs resume in their sessions afterwards and are told that Aviary restarted. An upgrade that waits for idle (`server_upgrade { when: "idle" }`) dispatches no new jobs while it waits. Every subprocess dies with Aviary, even on `SIGKILL`.

## Reports

A project can send a short report through an Aviary agent's channels when one of its jobs finishes (`merged`), fails (`failed`), or starts waiting on CI, a wakeup, or a blocker (`waiting`). Reports are off by default. Turn them on per project by naming the agent and where to send:

```yaml
agents:
  - name: coder
    projects:
      - target: owner/repo
        reports:
          agent: assistant
          targets: [slack:main:C0123456789, session:projects]
          events: [merged, failed]   # optional; all events when left out
```

Targets use the same form as a scheduled task's target ([delivery targets](/guide/channels#delivery-targets)), and the agent must have the channel configured. `project_add` takes the same `reports` object when it saves a project.

## Delivery

`poll` (the default) reads GitHub through `gh` every `interval` (30s). `webhook` starts an ngrok tunnel, creates repository webhooks that point at it and removes stale ones, and still syncs periodically as a fallback. Every GitHub read has a timeout, so a hung request never stops the watch.

## Job history

Code Loop keeps every job card and run it has seen in a job store on the server (`jobs.json` in its state directory), so the history survives restarts and every client sees the same board: each browser and device, `aviary watch`'s TUI, and `project_job_list` and `project_job_get`. Issue, pull request and Discussion jobs, safe-merge and discuss jobs, and scheduled project runs are all stored with their state, progress, pull request, summary, times, agent and model, and the tail of their scrollback (32 KB per job). The job's transcript directory keeps more: its event file and raw output log are each capped on disk (8 MB and 2 MB), and once one passes its cap it is cut down to its newest half, so a long-running or often-resumed job's directory stays bounded while `project_job_get` and the run pages still show the newest output.

After a restart the board shows the stored jobs at once, marked stale, until the first live poll, webhook or browser read confirms them. Live data updates a stored job in place by its project and number, so a job never shows twice. A running, queued or paused job the first poll no longer reports is dropped, since live data has replaced it, while done and failed jobs stay as history. Nothing is dispatched, claimed, retried or stopped from stored data: job actions are refused until live data arrives.

**Clearing.** A done or failed card has a **Clear** button, and the **Clear** items in the board header's **…** menu clear the board's done jobs, failed jobs, or both (**Clear all finished**), for the project or, on an agent's board, for all its projects. Agents and scripts use [`project_job_clear`](/reference/mcp/projects#project-job-clear), and the TUI clears the selected job with `x`. Clearing removes the job and its transcript and leaves a small record of the cleared run, so the engine or a later poll never brings that run back; a later run of the same issue shows as new. Running, queued, paused, waiting and retrying jobs are never cleared, and a schedule's runs are dismissed rather than cleared.

**Expiry.** Done and failed jobs are removed automatically once they are older than `finished_ttl`: two weeks by default. Set it on **Code Loop Settings** (`finished_ttl` in the shared `projects:` settings) as a duration such as `336h`, `14d` or `2w`, or `0` to keep finished jobs until they are cleared. Day and week counts can't be negative, and a count too large to store (over `106751d` or `15250w`) is rejected with `finished_ttl <value> is too long; use 0 to keep finished jobs until cleared`; use `0` instead. The same limits apply to a project's own override, and **Save Changes** in Settings shows the error. Each project can override it on its **Finished jobs** settings card, with [`project_update`](/reference/mcp/projects#project-update) `finished_ttl`, or with `finished_ttl` on its entry in `aviary.yaml`; leaving it out, or `inherit`, follows the shared value. A background sweep removes expired jobs with their transcripts. Running, queued, paused and waiting jobs never expire. `project_status` reports each project's value in `finished_ttls`, where it comes from in `finished_ttl_sources`, and the shared value in `default_finished_ttl`.

## Job transcripts

Each job keeps a structured transcript built from the CLI's machine-readable event stream: messages, reasoning, tool calls and results, shell commands with their output and exit codes, file changes, plans, and token usage. Code Loop adds its own events: claims, pull requests opened, pauses, restarts, and relayed comments. `project_job_get` returns the transcript beside the CLI's raw output. Claude Code (`stream-json`), Codex (`exec --json`) and Gemini CLI (`gemini-json`) are mapped by their output format. opencode, Cline and Muse write generic `jsonl` streams, mapped by the `opencode-json`, `cline-json` and `muse-json` transcript mappers their definitions name in [`output.transcript`](/reference/cli-definitions#output). `agy` has no machine-readable output, so Code Loop does not dispatch jobs to it. A custom definition whose stream has no mapper records only its raw output and Projects' own events.

## Scheduled prompts

A project can also run prompts on a timer, such as a nightly triage or a weekly dependency update. They are Aviary scheduled tasks of type `project`, listed under the agent's **Scheduled Tasks** and on the project's board, where **Schedule** creates one. Each shows on the board as one Scheduled card that its runs update in place, and the card's gear opens the task's settings. Running work leads the board, a Scheduled card with a run in flight among it; idle Scheduled cards follow the waiting and paused jobs by next run, ahead of the failed and finished jobs (see [board order](./scheduled-tasks#board-order)). See [Scheduled prompts](./scheduled-tasks#scheduled-prompts).

## Managing projects

In Settings → Code Loop, each agent's projects have a **Project settings** card with one tab per project, in your sidebar order (a picker on narrow screens). Every card on a tab carries the project's chip, and its settings apply to that project only: job models, merge, discuss and watchdog models, issue discovery, finished-job retention and reports. Inherited values are marked **Inherited** and overrides **Overridden**, with **Override for this project** and **Reset to inherited** to switch between them; the **Shared settings** card below holds the defaults projects inherit. `?agent=<agent>&project=owner/repo` opens a project's tab, which is where a board's **Settings** item leads, and the save confirmation names the project, such as "Saved job models for owner/repo".

Every Code Loop action is an MCP tool, and the `aviary project` command mirrors each one with the same arguments. See [Code Loop tools](/reference/mcp/projects).

```bash
aviary project status
aviary project job list --status active
aviary project job get 42
aviary project job explain 42
aviary project job stop 42
aviary project clone clear
```

Jobs reuse clones. A job's clone stays on disk after the job ends, and the next job on the same repository is handed a free one instead of cloning and installing dependencies again. Before the hand-off the clone is fetched and reset to the latest default branch: its other branches, local git config, stashes, hooks, and untracked and ignored files are removed, except `node_modules` and `.venv` dependency directories. A clone is free when no running, queued, waiting or paused job holds it, the same decision `project_clone_list` reports; jobs on the same repository that run at once each get their own clone. The job detail view shows the job's clone path with a copy button, or says when the job has no clone yet or its clone was removed or handed to another job. `aviary project clone clear` removes the clones no job holds.

Code Loop state, including handled issues, sessions and job transcripts, lives in the `projects/` directory of Aviary's data directory.
