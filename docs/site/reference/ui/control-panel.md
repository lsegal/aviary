# Control Panel Surface

This page summarizes the implemented browser UI as it exists today. The sidebar has two top-level sections: **Agents**, listing every agent with **+ Add Agent**, and **System**.

## Agent Pages

Each agent's pages, in sidebar order:

| Page | Route | Exposed Functionality |
| --- | --- | --- |
| Chats | `/agents/<agent>/chat/:sessionId?` | Real-time conversation and session management with that agent. |
| Code Loop | `/agents/<agent>/projects` | One board of the jobs of every project the agent owns, with no settings; each project's board at `/agents/<agent>/projects/<owner%2Frepo>` and its job runs under `/jobs/<number>`. |
| Code Loop Settings | `/projects/settings` | Opened from the boards' Settings gear: each agent's projects (add, remove, reports), the Code Loop settings every agent's GitHub projects share (concurrency, delivery, issue selection, merging), and the job clones on disk. |
| Channels | `/agents/<agent>/channels/:channel?` | The agent's Slack, Discord and Signal channels; a channel's conversation in the chat UI, and its settings at `/agents/<agent>/channels/<name>/settings`. A channel's **…** menu has **Enable**/**Disable**, **Rename**, **Settings** and **Delete**; disabled channels are marked and listed last. `/agents/<agent>/settings/channels` redirects here. |
| Scheduled Tasks | `/agents/<agent>/tasks` | Run stats and analytics (job queue, compile attempts), and the agent's tasks as cards or a list with quick actions; `?task=<name>` opens a task's settings. A task's page, at `/agents/<agent>/tasks/<name>`, is a dashboard for that task: run stats, the current or last run's live logs, the run history (each run at `…/runs/<job id>`), Run now, Pause/Resume and Stop, a gear to its settings, and the session all its runs share in a resizable bottom chat panel the chat icon hides. The sidebar always lists the tasks; a row opens the task's page, and its **…** menu has **Settings** and **Delete**. |
| Files | `/agents/<agent>/files` | The agent's root markdown files. |
| Settings | `/agents/<agent>/settings` | General (name, model, fallbacks, working directory), and Permissions (`/settings/permissions`) sections. |

`/agents` opens the first agent's chat; `/agents?add=1` adds an agent.

## System Pages

| Page | Route | Exposed Functionality |
| --- | --- | --- |
| Overview | `/system/overview` | Agent and job counts, config health and validation, and a card for every System page and unowned watch. |
| Usage | `/system/usage` | Token and session analytics. |
| Tools | `/system/tools` | MCP tool catalog and direct invocation. |
| Skills | `/system/skills` | Every installed skill on one page: the installed version of each skill Aviary ships in each provider's CLI, and search, filtering, activation and per-skill settings for the skills Aviary agents use. |
| Sessions | `/system/sessions` | Session list, stop, create, and remove operations. |
| Models | `/system/models` | Built-in model catalog plus installed CLI providers' and configured Ollama/vLLM endpoints' models, with search and a provider filter. |
| Logs | `/system/logs` | Streaming log inspection and filtering. |
| Daemons | `/system/daemons` | Process monitoring and restart support. |
| Watches | `/system/watches/<owner%2Frepo>` | Boards of runtime watches no agent owns. |

The System sidebar item is the Overview; the section lists the other pages and starts collapsed.

## Settings

Settings opens from the sidebar's gear menu, which also holds **Edit sidebar** (opens the Display tab's Sidebar section), **Reload app** (reloads the page; on touch screens, pulling the page down from its top also refreshes it, see [Pull to refresh](/guide/control-panel#pull-to-refresh)), **Restart** and **Logout**. An `aviary watch` session's gear menu has **Display**, **Notifications** and **Reload app**. Every page shares one page header: a breadcrumb bar with a **←** arrow back to the parent page, then a title row with the section's icon tile, the page's title, an optional status chip and subtitle, and the page's actions on the right (outlined icon-and-label buttons, then icon-only buttons). On narrow screens the breadcrumb shortens to `← Parent › Page` and the actions wrap below the title. The collapsed rail shows subpages in flyouts, and the current crumb on project, task, channel and file pages opens a sibling switcher (`Alt+S`); see [Navigation](/guide/control-panel#navigation).

| Tab | Route | Exposed Functionality |
| --- | --- | --- |
| General | `/system/settings` | Server, models, browser, scheduler, and search settings. |
| Providers & Authentication | `/system/providers` | Providers table (API key, OAuth and endpoint credentials, plus detected CLI providers with sign-in, quota and models), **+ Add provider** with inline OAuth flows, Extra Secrets, and the `aviary token --new` rotation hint. |
| Display | `/system/display` | Per-user text size, Light/Dark/System theme, Verbose/Compact tool-call display, the Chat card (the server-wide [`chat:` settings](/reference/config#chat)), and the sidebar editor (reorder and hide agent and System pages; the agent pages' order also sets the narrow-screen top row), then **Reset to defaults**, which resets the display and sidebar pages but not the Chat settings or the item order inside sidebar sections (`/api/preferences/sidebar-order`). Saved per user on the server at `/api/preferences/display` and `/api/preferences/navigation` and applied at once. A `PUT` saves only the fields, or sidebar lists, it names, and other open tabs and devices pick up the change right away, so a page left open never undoes one made elsewhere. An `aviary watch` session keeps this tab. |

Skills detects built-in skills plus disk-installed skills from `~/.config/aviary/skills` and `~/.agents/skills`, and is where users can confirm installs from `npx skills find`, [skills.sh](https://skills.sh/), or commands like `npx skills add --global -a universal 4ier/notion-cli`. Each skill card shows a red **Failed to load** line for a skill with invalid frontmatter or `aviary-skill.json` (its Enabled checkbox is disabled), and amber warnings for name collisions it won.

Other routes: `/login` (token-based access to the local control plane) and `/onboarding` (the setup wizard, which every page redirects to while no agent other than the built-in Code Loop `projects` agent is configured).
