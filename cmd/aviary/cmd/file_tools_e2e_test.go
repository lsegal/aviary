package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for the file_* and agent_file_* tools, run as separate
// processes against a real `aviary serve` and real files (see
// cli_env_test.go).

// fileToolsEnv is a running server with one agent, bot, whose file_* tools
// work in workDir.
type fileToolsEnv struct {
	*cliEnv
	workDir string
}

// newFileToolsEnv starts a server whose agent bot has the filesystem
// allowlist rules, written as a YAML list.
func newFileToolsEnv(t *testing.T, rules string) *fileToolsEnv {
	t.Helper()
	e := newStoppedFileToolsEnv(t, rules)
	e.startServer(t)
	return e
}

// newStoppedFileToolsEnv is newFileToolsEnv without starting the server, so
// its commands run in-process unless they name another server.
func newStoppedFileToolsEnv(t *testing.T, rules string) *fileToolsEnv {
	t.Helper()
	e := &fileToolsEnv{cliEnv: newCLIEnv(t), workDir: t.TempDir()}
	e.writeConfig(t, fmt.Sprintf(`agents:
  - name: bot
    working_dir: '%s'
    permissions:
      preset: full
      filesystem:
        allowed_paths: %s
`, e.workDir, rules))
	return e
}

// script runs a Lua script as bot and returns what it printed. A refused
// tool call is the call's result, not a script failure.
func (e *fileToolsEnv) script(t *testing.T, script string) string {
	t.Helper()
	return e.mustRun(t, "tool", "agent_run_script", "--agent", "bot", "--script", script).stdout
}

// agentFile runs an agent_file_* tool on bot's data directory.
func (e *fileToolsEnv) agentFile(t *testing.T, op string, args ...string) cliResult {
	t.Helper()
	return e.run(t, append([]string{"tool", "agent_file_" + op, "--agent", "bot"}, args...)...)
}

func (e *fileToolsEnv) agentDir(name string) string {
	return filepath.Join(e.dataDir(), "agents", name)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func requireFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, want, string(data))
}

func TestFileToolsE2E_SymlinkOutOfAllowedDirReachesNothingOutside(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.txt")
	writeTestFile(t, outside, "outside secret")
	writeTestFile(t, filepath.Join(e.workDir, "inside.txt"), "inside text")
	link := filepath.Join(e.workDir, "link.txt")
	for path, target := range map[string]string{link: outside, filepath.Join(e.workDir, "linkdir"): outsideDir} {
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}

	assert.Contains(t, e.script(t, `print(tool.file_read({path="inside.txt"}).content)`), "inside text")

	for _, path := range []string{"link.txt", "linkdir/outside.txt"} {
		out := e.script(t, fmt.Sprintf("print(tool.file_read({path=%q}))", path))
		assert.Contains(t, out, "read refused by Aviary", path)
		assert.NotContains(t, out, "outside secret", path)
	}

	out := e.script(t, `print(tool.file_delete({path="linkdir/outside.txt"}))`)
	assert.Contains(t, out, "delete refused by Aviary")
	requireFileContent(t, outside, "outside secret")

	// The link itself is inside the allowed directory, so it can be deleted.
	out = e.script(t, `print(tool.file_delete({path="link.txt"}))`)
	assert.Contains(t, out, "file deleted")
	_, err := os.Lstat(link)
	require.ErrorIs(t, err, os.ErrNotExist)
	requireFileContent(t, outside, "outside secret")
}

func TestFileToolsE2E_DenyRuleWinsAndIsNamed(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**", "!./.env"]`)
	env := filepath.Join(e.workDir, ".env")
	writeTestFile(t, env, "API_KEY=hunter2")
	writeTestFile(t, filepath.Join(e.workDir, "app.txt"), "app text")

	assert.Contains(t, e.script(t, `print(tool.file_read({path="app.txt"}).content)`), "app text")

	for op, args := range map[string]string{
		"read":   `{path=".env"}`,
		"write":  `{path=".env", content="x"}`,
		"delete": `{path=".env"}`,
	} {
		out := e.script(t, fmt.Sprintf("print(tool.file_%s(%s))", op, args))
		assert.Contains(t, out, op+" refused by Aviary")
		assert.Contains(t, out, `deny it with rule "!./.env"`)
		assert.NotContains(t, out, "hunter2")
	}
	requireFileContent(t, env, "API_KEY=hunter2")
}

func TestFileToolsE2E_AgentFileListWithoutFiles(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	requireEmptyList := func() {
		t.Helper()
		res := e.agentFile(t, "list")
		require.Zero(t, res.code, res.String())
		assert.JSONEq(t, "[]", res.stdout)
	}

	require.NoDirExists(t, e.agentDir("bot"))
	requireEmptyList()

	require.NoError(t, os.MkdirAll(e.agentDir("bot"), 0o750))
	requireEmptyList()
}

func TestFileToolsE2E_AgentFileMissingOrOutside(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	require.NoError(t, os.MkdirAll(e.agentDir("bot"), 0o750))
	other := filepath.Join(e.agentDir("other"), "x.md")
	writeTestFile(t, other, "another agent's notes")

	const outside = "file must stay within the agent directory"
	for _, tc := range []struct {
		op   string
		args []string
		want string
	}{
		{"read", []string{"--file", "missing.md"}, "missing.md"},
		{"delete", []string{"--file", "missing.md"}, "missing.md"},
		{"read", []string{"--file", "../other/x.md"}, outside},
		{"write", []string{"--file", "../other/x.md", "--content", "x"}, outside},
		{"delete", []string{"--file", "../other/x.md"}, outside},
		{"rename", []string{"--file", "../other/x.md", "--to", "x.md"}, outside},
	} {
		res := e.agentFile(t, tc.op, tc.args...)
		assert.Equal(t, 1, res.code, "%s %v: %s", tc.op, tc.args, res)
		assert.Contains(t, res.stderr, tc.want, "%s %v", tc.op, tc.args)
		assert.Empty(t, res.stdout, "%s %v", tc.op, tc.args)
	}
	requireFileContent(t, other, "another agent's notes")
	assert.NoFileExists(t, filepath.Join(e.agentDir("bot"), "missing.md"))
}

func TestFileToolsE2E_BuiltInFileCannotBeDeletedByAnySpelling(t *testing.T) {
	t.Parallel()
	e := newFileToolsEnv(t, `["./**"]`)
	rules := filepath.Join(e.agentDir("bot"), "RULES.md")
	writeTestFile(t, rules, "Be kind.\n")

	for _, file := range []string{"RULES.md", "./RULES.md", "rules.md", "notes/../Rules.md"} {
		res := e.agentFile(t, "delete", "--file", file)
		assert.Equal(t, 1, res.code, "%s: %s", file, res)
		assert.Contains(t, res.stderr, "is protected and cannot be deleted", file)
	}
	requireFileContent(t, rules, "Be kind.\n")
}
