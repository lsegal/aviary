# MCP Tool Reference

Aviary exposes all of its capabilities as MCP tools. Any MCP-compatible client — Claude Code, another LLM, or a custom integration — can connect to the running server and invoke these tools directly.

Connect at `https://localhost:16677/mcp` using the bearer token from `~/.config/aviary/token`.

## Tool Categories

| Category | Tools | Description |
| --- | --- | --- |
| [Agent Tools](./agents) | `agent_list`, `agent_run`, `agent_stop`, `agent_run_script`, `agent_get`, `agent_add`, `agent_update`, `agent_delete`, `agent_template_sync`, `agent_rules_get`, `agent_rules_set` | Lifecycle, execution, and configuration of agents |
| [Session Tools](./sessions) | `session_list`, `session_create`, `session_messages`, `session_history`, `message_react`, `session_react`, `session_stop`, `session_turn`, `session_remove`, `session_clear`, `session_rename`, `session_send`, `channel_sessions`, `channel_create`, `channel_rename`, `channel_update`, `channel_remove` | Conversation history, and channels and their sessions |
| [Task and Job Tools](./tasks-and-jobs) | `task_list`, `task_run`, `task_schedule`, `task_update`, `task_delete`, `delete_preview`, `task_preview`, `task_upcoming`, `task_stop`, `task_no_reply`, `task_compile_query`, `task_compile_get`, `job_list`, `job_query`, `job_logs`, `job_run_now` | Scheduled automation and execution history |
| [Browser and Channel Tools](./browser-and-channels) | `browser_open`, `browser_tabs`, `browser_navigate`, `browser_wait`, `browser_click`, `browser_keystroke`, `browser_fill`, `browser_text`, `browser_query`, `browser_screenshot`, `browser_resize`, `browser_eval`, `browser_close`, `channel_send_file`, `workflow_entries`, `workflow_preview`, `channel_activity` | Browser automation, file delivery to channels, and channel [workflows](/guide/workflows) |
| [Files and Notes Tools](./files-and-notes) | `agent_file_list`, `agent_file_read`, `agent_file_write`, `agent_file_delete`, `agent_file_rename`, `file_read`, `file_edit`, `file_multi_edit`, `file_write`, `file_glob`, `file_grep`, `file_append`, `file_truncate`, `file_delete`, `file_copy`, `file_move`, `exec` | Workspace files, filesystem access, and command execution |
| [Auth Tools](./auth) | `auth_set`, `auth_get`, `auth_list`, `auth_delete`, `auth_login_anthropic`, `auth_login_anthropic_complete`, `auth_login_gemini`, `auth_login_openai`, `auth_login_github_copilot`, `auth_login_github_copilot_complete` | Credential storage and OAuth login flows |
| [Auth Tools](./auth#provider_cli_list) | `provider_cli_list` | Providers reached through a CLI and their install, sign-in, quota and models |
| [Server and Config Tools](./server-and-config) | `ping`, `server_status`, `server_version_check`, `server_upgrade`, `server_restart`, `config_get`, `config_save`, `config_restore_latest_backup`, `config_validate` | Server health, upgrades, and configuration management |
| [Code Loop Tools](./projects) | `project_status`, `project_job_list`, `project_job_get`, `project_job_explain`, `project_job_retry`, `project_job_pause`, `project_job_resume`, `project_job_stop`, `project_job_dismiss`, `project_job_clear`, `project_job_queue`, `project_queue_candidates`, `project_refresh`, `project_add`, `project_update`, `project_filter_check`, `project_remove`, `project_clone_list`, `project_clone_clear`, `project_unblock_run`, `project_issue_comment`, `project_issue_create`, `project_github_read`, `project_issue_read`, `project_pr_read`, `project_pr_checks`, `project_wait_for`, `project_site_fetch`, `project_task_list`, `project_task_get`, `project_task_create`, `project_task_update`, `project_task_duplicate`, `project_task_pause`, `project_task_resume`, `project_task_run`, `project_task_delete`, `project_check` | Watched GitHub projects and their CLI jobs |
| [Notification Tools](./notifications) | `notify`, `notification_list`, `notification_settings_get`, `notification_settings_set` | Send notifications and read or change notification settings |
| [Usage and Skills Tools](./usage-and-skills) | `usage_query`, `usage_sessions`, `skills_list`, `coding_skills_list`, `coding_skills_install`, `web_search` | Token analytics, skill discovery, skills Aviary ships, and web search |

## Permissions

Which tools are available to an agent depends on its [permissions preset](/reference/config#agentspermissions):

| Preset | Available groups |
| --- | --- |
| `standard` _(default)_ | session, task, job, browser, memory, search, skills, usage, project, notify, notification |
| `full` | all tools |
| `minimal` | session, memory, task, job, search, usage, notify, notification |

Tools in the `agent`, `auth`, `exec`, `file`, and `server` groups are blocked by the `standard` preset. Add them via `permissions.tools` or switch to `full` to use them.

The Settings → Providers & Authentication panel and the Tools runner in the control panel expose all tools regardless of agent permissions.
