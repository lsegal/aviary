# Files and Notes Tools

These tools provide agents with access to the filesystem and their own workspace directory.

**File tools** (`file_*`) operate on the host filesystem, constrained to paths permitted by the agent's `permissions.filesystem.allowed_paths` rules. They require either the `full` permissions preset or explicit allowlist inclusion.

The `file_*` tools work only inside an agent session, because the session's agent decides which paths are allowed. Called directly from a terminal, as in `aviary tool file_read --path ...`, they always fail with `file tools require an agent session context`. To try one from a terminal, run it in an agent's session with [`agent_run_script`](./agents#agent-run-script):

```bash
aviary tool agent_run_script --agent <name> --script 'print(tool.file_read({ path = "README.md" }).content)'
```

The agent's permissions and `allowed_paths` still apply. A tool that returns a JSON object returns a Lua table to the script, so print one of its fields, such as `content`.

**Agent file tools** (`agent_file_*`) provide full read/write/delete access to the calling agent's own data directory. Callers without an agent session, such as the web UI and `aviary tool` on the command line, must name a configured agent with the `agent` argument; inside a session `agent` is ignored. Available under the `standard` preset.

---

## agent_file_list

List all files in the current agent's data directory, including subdirectories and built-in files such as `AGENTS.md`, `RULES.md`, and `MEMORY.md`.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `agent` | string | outside a session | Agent name. Required from the CLI; ignored inside an agent session |

**Returns:** JSON array of relative file paths, empty when the agent has no files.

---

## agent_file_read

Read a text file from the current agent's data directory. Use `agent_file_list` first when you need extra context and are unsure which file is relevant.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `file` | string | yes | Path relative to the agent's data directory (e.g. `"MEMORY.md"`, `"notes/foo.json"`) |
| `agent` | string | outside a session | Agent name. Required from the CLI; ignored inside an agent session |

**Returns:** The file's exact text, including any HTML comments. Aviary leaves comments out only when it adds `AGENTS.md`, `RULES.md` and `MEMORY.md` to the prompt. A file that is not UTF-8 text, such as an image, fails with `file is not UTF-8 text`.

---

## agent_file_write

Create or replace a file in the current agent's data directory. Supports both root-level files (e.g. `MEMORY.md`) and subdirectories (e.g. `notes/summary.json`). This is the primary way for agents to persist information.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `file` | string | yes | Path relative to the agent's data directory |
| `content` | string | yes | Text content to write |
| `previous` | string | no | The file's content when it was last read. When set, the write fails if the file has changed or been deleted since |
| `agent` | string | outside a session | Agent name. Required from the CLI; ignored inside an agent session |

**Returns:** Text confirmation.

---

## agent_file_delete

Delete a file from the current agent's data directory. Directories cannot be deleted. Protected built-in files (`AGENTS.md`, `SYSTEM.md`, `MEMORY.md`, `RULES.md`) cannot be deleted.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `file` | string | yes | Path relative to the agent's data directory |
| `agent` | string | outside a session | Agent name. Required from the CLI; ignored inside an agent session |

**Returns:** Text confirmation.

---

## agent_file_rename

Rename or move a file within the current agent's data directory. Fails when the destination already exists. Directories cannot be renamed. Protected built-in files (`AGENTS.md`, `SYSTEM.md`, `MEMORY.md`, `RULES.md`) cannot be renamed, and no file can be renamed to one of their names.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `file` | string | yes | Current path relative to the agent's data directory |
| `to` | string | yes | New path relative to the agent's data directory |
| `agent` | string | outside a session | Agent name. Required from the CLI; ignored inside an agent session |

**Returns:** Text confirmation.

---

## file_read

Read a file within the current agent's filesystem allowlist. A file up to 256 KB is returned whole, as UTF-8 text or base64 for binary files. Pass `offset` and `limit` to read a range of lines; ranged reads, and whole reads of larger files, return numbered lines and a note saying how to read the rest.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | Absolute or relative file path |
| `offset` | int | | First line to read, 1-based |
| `limit` | int | | Number of lines to read (at most 2000) |

**Returns:** JSON object. A whole read:

```json
{
  "path": "/home/user/projects/app/README.md",
  "content": "# My App\n...",
  "encoding": "utf-8"
}
```

A ranged read prefixes each line with its number and a tab:

```json
{
  "path": "/home/user/projects/app/main.go",
  "content": "    10\tfunc main() {\n    11\t\trun()\n",
  "encoding": "utf-8",
  "start_line": 10,
  "end_line": 11,
  "total_lines": 3000,
  "truncated": true,
  "note": "showing lines 10-11 of 3000; call file_read with offset 12 to read more"
}
```

**Constraint:** The path must be within the agent's configured `allowed_paths`. Requires `full` preset or explicit allowlist entry.

---

## file_edit

Replace an exact string in a file without reading or rewriting the whole file. The edit fails when `old_string` is not found, or appears more than once without `replace_all`; add surrounding lines to make it unique. The file is written atomically, and keeps its line endings (CRLF files accept LF in `old_string` and `new_string`), byte order mark, and permissions.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | File path |
| `old_string` | string | yes | Exact text to replace |
| `new_string` | string | yes | Replacement text |
| `replace_all` | bool | | Replace every occurrence |

**Returns:** JSON object with a unified diff of the change.

```json
{
  "path": "/home/user/projects/app/main.go",
  "replacements": 1,
  "diff": "--- a/home/user/projects/app/main.go\n+++ b/home/user/projects/app/main.go\n@@ -9,3 +9,3 @@\n..."
}
```

---

## file_multi_edit

Apply several `file_edit` replacements to one file in order. Each edit sees the result of the previous one. Either every edit applies or the file is left unchanged, and the error names the edit that failed.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | File path |
| `edits` | array | yes | Objects with `old_string`, `new_string`, and optional `replace_all` |

**Returns:** JSON object like `file_edit`, with the total number of replacements.

---

## file_write

Create a file, or deliberately rewrite one whole. Creates parent directories as needed and writes atomically. During an agent run, an existing file must have been read with `file_read` in the same session, and not changed since, before `file_write` will overwrite it; use `file_edit` for changes.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | File path |
| `content` | string | yes | File content |
| `encoding` | string | | `"utf-8"` (default) or `"base64"` |

**Returns:** JSON object with `path`, `created`, `bytes`, and a unified `diff` for text files.

---

## file_glob

List files matching a glob pattern under a directory. `*` and `?` stay within one path segment, `**` spans directories, `{a,b}` matches either, and a pattern without a slash matches file names at any depth. `.gitignore` files are respected and `.git` is skipped.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `pattern` | string | yes | Glob pattern, such as `**/*.go` |
| `path` | string | | Directory to search (defaults to the working directory) |
| `include_ignored` | bool | | Include files matched by `.gitignore` |

**Returns:** JSON object with `root`, `files` (paths relative to `root`, at most 1000), and `truncated`.

---

## file_grep

Search file contents with a regular expression (Go RE2 syntax). `.gitignore` files are respected, and binary files are skipped. Files over 10 MB are also skipped, even when `path` names the file: the search returns no matches for them, and neither an error nor `truncated` reports the skip.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `pattern` | string | yes | Regular expression |
| `path` | string | | File or directory to search (defaults to the working directory) |
| `glob` | string | | Only search files matching this glob, such as `*.ts` |
| `mode` | string | | `content` (default) returns matching lines, `files` returns file names, `count` returns match counts per file |
| `context` | int | | Lines of context before and after each match (`content` mode, at most 20) |
| `case_insensitive` | bool | | Ignore case |
| `include_ignored` | bool | | Include files matched by `.gitignore` |
| `limit` | int | | Maximum results (default and maximum 500) |

**Returns:** JSON object with `root`, `mode`, `truncated`, and `matches` (`file`, `line`, `text`, `before`, `after`), `files`, or `counts` (`file`, `count`).

**Constraint:** The search and file tools only touch paths within the agent's `allowed_paths`; files the allowlist denies are skipped, and a search rooted outside it is refused.

---

## file_append

Append data to a file. Creates the file if it does not exist.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | File path |
| `content` | string | yes | Content to append |
| `encoding` | string | | `"utf-8"` (default) or `"base64"` |

**Returns:** Text confirmation.

---

## file_truncate

Truncate or extend a file to a specific byte size. Extending pads the file with NUL bytes. If the file does not exist, it is created, along with any missing parent directories, and filled with NUL bytes to the requested size.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | File path |
| `size` | int | yes | Target size in bytes (must be ≥ 0) |

**Returns:** Text confirmation with the resulting byte count.

---

## file_delete

Delete a file within the current agent's filesystem allowlist. Directories are refused. Deleting a symlink removes the link and leaves its target alone.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `path` | string | yes | File path |

**Returns:** Text confirmation.

---

## file_copy

Copy a file. Both paths must be within the agent's allowlist. Creates parent directories for the destination as needed and writes atomically. During an agent run, replacing an existing destination follows the same read-first rule as [`file_write`](#file-write).

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `source` | string | yes | Source file path |
| `destination` | string | yes | Destination file path |

**Returns:** Text confirmation with both paths, which says when an existing file was replaced.

---

## file_move

Move or rename a file. Both paths must be within the agent's allowlist. A directory source is refused, so files a deny rule covers cannot be moved out from under it. Creates parent directories for the destination as needed. Moving a symlink moves the link and leaves its target alone. During an agent run, replacing an existing destination follows the same read-first rule as [`file_write`](#file-write).

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `source` | string | yes | Source file path |
| `destination` | string | yes | Destination file path |

**Returns:** Text confirmation with both paths, which says when an existing file was replaced.

---

## exec

Execute a host OS command. Only available when the agent's `permissions.exec.allowed_commands` is configured and the command matches an allow rule, or to a [precompiled project task's](/guide/scheduled-tasks#precompiled-project-tasks) script, which runs commands inside its clone.

**Arguments:**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `command` | string | yes | Command string to execute |
| `cwd` | string | | Working directory (defaults to the agent's data directory, or to the job's granted directory during a job) |

**Returns:** JSON execution result.

```json
{
  "command": "go test ./...",
  "cwd": "/home/user/projects/app",
  "stdout": "ok  github.com/...",
  "stderr": "",
  "exit_code": 0,
  "shell_interpolate": false
}
```

**Constraint:** The command must match an `allowed_commands` pattern. Shell interpolation is disabled unless `exec.shell_interpolate: true` is set in config.
