package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for `aviary tool`, run as separate processes against a
// real `aviary serve` (see cli_env_test.go). tool_test.go covers the flag
// parser and help writers on their own.

// writeAgentFile runs agent_file_write for bot with extra flags.
func (e *fileToolsEnv) writeAgentFile(t *testing.T, args ...string) cliResult {
	t.Helper()
	return e.run(t, append([]string{"tool", "agent_file_write", "--agent", "bot"}, args...)...)
}

// requireWritten requires res to be a successful write of name with content.
func (e *fileToolsEnv) requireWritten(t *testing.T, res cliResult, name, content string) {
	t.Helper()
	require.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, name+" written")
	requireFileContent(t, filepath.Join(e.agentDir("bot"), name), content)
}

// requireToolError requires res to exit 1 with want in its error.
func requireToolError(t *testing.T, res cliResult, want string) {
	t.Helper()
	require.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, want)
}

func TestToolE2E_ConfigSaveConfigFlagReachesTool(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	var cfg map[string]any
	require.NoError(t, json.Unmarshal([]byte(e.mustRun(t, "tool", "config_get").stdout), &cfg))
	agents, _ := cfg["agents"].([]any)
	cfg["agents"] = append(agents, map[string]any{"name": "saved", "working_dir": e.workDir})
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)

	res := e.run(t, "tool", "config_save", "--config", string(raw))
	require.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, "config saved")
	data, err := os.ReadFile(filepath.Join(e.dataDir(), "aviary.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "name: saved")
}

func TestToolE2E_HelpWordsAreFlagValues(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	for name, value := range map[string]string{"word.md": "help", "short.md": "-h"} {
		res := e.writeAgentFile(t, "--file", name, "--content", value)
		assert.NotContains(t, res.stdout, "Usage:", value)
		e.requireWritten(t, res, name, value)
	}
}

func TestToolE2E_FlagsAndArgs(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	bot := e.agentDir("bot")

	t.Run("repeated flag keeps the last value", func(t *testing.T) {
		e.requireWritten(t, e.writeAgentFile(t, "--file", "repeat.md", "--content", "one", "--content", "two"), "repeat.md", "two")
	})

	t.Run("args merge with flags and later wins", func(t *testing.T) {
		e.requireWritten(t, e.writeAgentFile(t, "--args", `{"file":"merged.md"}`, "--content", "from flag"), "merged.md", "from flag")
		e.requireWritten(t, e.writeAgentFile(t, "--file", "late-flag.md", "--args", `{"content":"from args"}`, "--content", "later flag"), "late-flag.md", "later flag")
		e.requireWritten(t, e.writeAgentFile(t, "--file", "late-args.md", "--content", "flag", "--args", `{"content":"later args"}`), "late-args.md", "later args")
	})

	t.Run("args failing the schema exit 1", func(t *testing.T) {
		res := e.writeAgentFile(t, "--file", "typed.md", "--args", `{"content":5}`)
		requireToolError(t, res, "validating /properties/content")
		assert.Contains(t, res.stderr, `want "string"`)

		requireToolError(t, e.writeAgentFile(t, "--file", "extra.md", "--content", "x", "--args", `{"bogus":1}`),
			`unexpected additional properties ["bogus"]`)

		requireToolError(t, e.writeAgentFile(t, "--file", "null.md", "--content", "x", "--args", `{"content":null}`),
			"--content is required")

		for _, name := range []string{"typed.md", "extra.md", "null.md"} {
			assert.NoFileExists(t, filepath.Join(bot, name))
		}
	})

	t.Run("unparseable values and unknown flags exit 1", func(t *testing.T) {
		requireToolError(t, e.run(t, "tool", "file_glob", "--pattern", "*", "--include_ignored", "yes"),
			"--include_ignored must be true or false")
		requireToolError(t, e.run(t, "tool", "file_read", "--path", "x", "--limit", "ten"),
			"--limit must be an integer")
		requireToolError(t, e.writeAgentFile(t, "--file", "unknown.md", "--content", "x", "--nope", "1"),
			`unknown flag --nope for tool "agent_file_write"`)
		assert.NoFileExists(t, filepath.Join(bot, "unknown.md"))
	})
}

// The local env runs no server, so its commands would run in-process
// against its own config if --server were ignored.
func TestToolE2E_GlobalServerFlag(t *testing.T) {
	t.Parallel()
	local := newStoppedFileToolsEnv(t, `["./**"]`)
	remote := newFileToolsEnv(t, `["./**"]`)
	writeTestFile(t, filepath.Join(local.agentDir("bot"), "notes.md"), "local notes")
	writeTestFile(t, filepath.Join(remote.agentDir("bot"), "notes.md"), "remote notes")
	global := []string{"--server", remote.serverURL(), "--token", remote.token(t)}
	read := []string{"agent_file_read", "--agent", "bot", "--file", "notes.md"}

	assert.Contains(t, local.mustRun(t, append([]string{"tool"}, read...)...).stdout, "local notes")
	for name, args := range map[string][]string{
		"before tool":      append(append(append([]string{}, global...), "tool"), read...),
		"before tool name": append(append([]string{"tool"}, global...), read...),
		"after tool name":  append(append([]string{"tool"}, read...), global...),
	} {
		res := local.run(t, args...)
		require.Zero(t, res.code, "%s\n%s", name, res)
		assert.Contains(t, res.stdout, "remote notes", name)
	}
}

// The env runs no server, so an unreachable --server must fail rather than
// fall back to an in-process server.
func TestToolE2E_UnreachableServer(t *testing.T) {
	t.Parallel()
	e := newStoppedFileToolsEnv(t, `["./**"]`)
	writeTestFile(t, filepath.Join(e.agentDir("bot"), "x.md"), "local x")
	unreachable := "http://127.0.0.1:" + strconv.Itoa(freePort(t))

	res := e.run(t, "tool", "agent_file_read", "--agent", "bot", "--file", "x.md", "--server", unreachable)
	require.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, unreachable)
	assert.NotContains(t, res.stdout, "local x")

	res = e.run(t, "tool", "--server", unreachable, "--help")
	require.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, toolHelpIntro[0])
	assert.Contains(t, res.stdout, "Available Tools:\n  unavailable: ")
	assert.Contains(t, res.stdout, unreachable)
}
