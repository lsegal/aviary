package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// useExecHelperProcess points execCommandContext at TestExecToolsHelperProcess,
// which prints its working directory and exits with exitCode, and records the
// name and arguments each exec call asked for.
func useExecHelperProcess(t *testing.T, exitCode int) *[][]string {
	t.Helper()
	t.Setenv("AVIARY_EXEC_TOOLS_HELPER", "1")
	t.Setenv("AVIARY_EXEC_TOOLS_HELPER_EXIT", strconv.Itoa(exitCode))
	var calls [][]string
	orig := execCommandContext
	t.Cleanup(func() { execCommandContext = orig })
	execCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		calls = append(calls, append([]string{name}, args...))
		return exec.CommandContext(ctx, os.Args[0], "-test.run=^TestExecToolsHelperProcess$")
	}
	return &calls
}

func TestExecToolsHelperProcess(_ *testing.T) {
	if os.Getenv("AVIARY_EXEC_TOOLS_HELPER") != "1" {
		return
	}
	wd, _ := os.Getwd()
	_, _ = fmt.Fprintf(os.Stdout, "cwd=%s\n", wd)
	_, _ = fmt.Fprintln(os.Stderr, "helper stderr")
	code, _ := strconv.Atoi(os.Getenv("AVIARY_EXEC_TOOLS_HELPER_EXIT"))
	os.Exit(code)
}

func TestShellInvocation(t *testing.T) {
	defaultShell, defaultFlag := "sh", "-c"
	if runtime.GOOS == "windows" {
		defaultShell, defaultFlag = "powershell", "-Command"
	}
	tests := []struct {
		shell    string
		wantName string
		wantFlag string
	}{
		{"", defaultShell, defaultFlag},
		{"   ", defaultShell, defaultFlag},
		{"cmd", "cmd", "/C"},
		{"CMD.EXE", "CMD.EXE", "/C"},
		{"powershell", "powershell", "-Command"},
		{"powershell.exe", "powershell.exe", "-Command"},
		{"pwsh", "pwsh", "-Command"},
		{"pwsh.exe", "pwsh.exe", "-Command"},
		{"fish", "fish", "-c"},
		{" bash ", "bash", "-c"},
		{"/usr/local/bin/zsh", "/usr/local/bin/zsh", "-c"},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			name, args, err := shellInvocation(tt.shell, "echo hi")
			require.NoError(t, err)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, []string{tt.wantFlag, "echo hi"}, args)
		})
	}
}

func TestParseExecCommand(t *testing.T) {
	argv, err := parseExecCommand(`go env "GO OS" $HOME` + " `x`")
	require.NoError(t, err)
	assert.Equal(t, []string{"go", "env", "GO OS", "$HOME", "`x`"}, argv, "env and backticks are not expanded")

	_, err = parseExecCommand("   ")
	require.EqualError(t, err, "command is required")

	_, err = parseExecCommand(`echo "unterminated`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing command:")
}

func TestConfineExecCwd(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	for _, cwd := range []string{"", "  ", "sub", "./sub/deeper", filepath.Join(root, "sub"), root, "sub/../other"} {
		assert.NoError(t, confineExecCwd(root, cwd), "cwd %q", cwd)
	}
	for _, cwd := range []string{"..", "../sibling", "sub/../../escape", outside} {
		err := confineExecCwd(root, cwd)
		require.Error(t, err, "cwd %q", cwd)
		assert.Contains(t, err.Error(), "must be inside its clone "+root)
	}
}

func TestMustMarshalJSON(t *testing.T) {
	data := mustMarshalJSON(execResult{Command: "go version", ExitCode: 2})
	var got execResult
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, "go version", got.Command)
	assert.Equal(t, 2, got.ExitCode)
	assert.Contains(t, string(data), "\n  ", "result is indented")

	assert.JSONEq(t, `{"error":"failed to marshal exec result"}`, string(mustMarshalJSON(make(chan int))))
}

func TestRunExecCommand_ResolvesCwdAndRecordsInvocation(t *testing.T) {
	agentDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(agentDir, "sub"), 0o700))
	calls := useExecHelperProcess(t, 0)

	res, err := runExecCommand(context.Background(), nil, execArgs{Command: `  tool "a b" c  `, Cwd: "sub"}, agentDir)
	require.NoError(t, err)
	assert.Equal(t, `tool "a b" c`, res.Command)
	assert.Equal(t, filepath.Join(agentDir, "sub"), res.Cwd)
	assert.Equal(t, []string{"tool", "a b", "c"}, res.Argv)
	assert.False(t, res.Interpolated)
	assert.Empty(t, res.Shell)
	assert.Equal(t, 0, res.ExitCode)
	assert.Contains(t, res.Stdout, "cwd=")
	assert.Contains(t, res.Stderr, "helper stderr")
	assert.Equal(t, [][]string{{"tool", "a b", "c"}}, *calls)

	*calls = nil
	res, err = runExecCommand(context.Background(), &config.ExecPermissionsConfig{ShellInterpolate: true, Shell: "fish"}, execArgs{Command: "a | b"}, agentDir)
	require.NoError(t, err)
	assert.Equal(t, agentDir, res.Cwd, "empty cwd defaults to the agent directory")
	assert.True(t, res.Interpolated)
	assert.Equal(t, "fish", res.Shell)
	assert.Nil(t, res.Argv)
	assert.Equal(t, [][]string{{"fish", "-c", "a | b"}}, *calls)
}

func TestRunExecCommand_ReportsExitCode(t *testing.T) {
	useExecHelperProcess(t, 3)

	res, err := runExecCommand(context.Background(), &config.ExecPermissionsConfig{}, execArgs{Command: "tool"}, t.TempDir())
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, res.ExitCode)
	assert.Equal(t, err.Error(), res.Error)
	assert.Contains(t, res.Stderr, "helper stderr")
}

func TestRunExecCommand_ParseFailureAndMissingCommand(t *testing.T) {
	calls := useExecHelperProcess(t, 0)
	res, err := runExecCommand(context.Background(), nil, execArgs{Command: `echo "open`}, t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing command:")
	assert.Equal(t, `echo "open`, res.Command)
	assert.Empty(t, *calls, "nothing runs when the command cannot be parsed")

	execCommandContext = exec.CommandContext
	res, err = runExecCommand(context.Background(), nil, execArgs{Command: "aviary-no-such-command-1784 --flag"}, t.TempDir())
	require.Error(t, err)
	assert.True(t, errors.Is(err, exec.ErrNotFound), "got %v", err)
	assert.Equal(t, -1, res.ExitCode)
	assert.Equal(t, err.Error(), res.Error)
	assert.Equal(t, []string{"aviary-no-such-command-1784", "--flag"}, res.Argv)
}

func TestResolveAllowedAgentExec_Errors(t *testing.T) {
	_, ctx := setupMCPWithExecAgent(t, &config.ExecPermissionsConfig{AllowedCommands: []string{"go *"}})

	_, _, err := resolveAllowedAgentExec(ctx, "  ")
	require.EqualError(t, err, "command is required")

	_, _, err = resolveAllowedAgentExec(agent.WithSessionAgentID(context.Background(), "ghost"), "go version")
	require.EqualError(t, err, `agent "ghost" not found`)

	_, _, err = resolveAllowedAgentExec(agent.WithProjectTaskScript(ctx), "go version")
	require.EqualError(t, err, "exec in a project task script needs its clone")

	useInProcessDispatch(t, &Deps{})
	_, _, err = resolveAllowedAgentExec(ctx, "go version")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "agent manager not initialized")
}

func TestResolveAllowedAgentExec_InvalidAllowlistRule(t *testing.T) {
	_, ctx := setupMCPWithExecAgent(t, &config.ExecPermissionsConfig{AllowedCommands: []string{"go *", "!"}})
	_, _, err := resolveAllowedAgentExec(ctx, "go version")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid command allowlist rule "!"`)
}

func TestResolveAllowedAgentExec_ProjectTaskScript(t *testing.T) {
	clone := t.TempDir()

	// Without an allowlist, a project task script may run anything in its clone.
	_, ctx := setupMCPWithExecAgent(t, nil)
	scriptCtx := agent.WithProjectTaskScript(agent.WithFilesystemGrant(ctx, clone))
	perms, dir, err := resolveAllowedAgentExec(scriptCtx, "anything goes")
	require.NoError(t, err)
	assert.Nil(t, perms)
	assert.Equal(t, clone, dir)

	// An allowlist the agent has still applies.
	execPerms := &config.ExecPermissionsConfig{AllowedCommands: []string{"go *"}}
	_, ctx = setupMCPWithExecAgent(t, execPerms)
	scriptCtx = agent.WithProjectTaskScript(agent.WithFilesystemGrant(ctx, clone))
	perms, dir, err = resolveAllowedAgentExec(scriptCtx, "go version")
	require.NoError(t, err)
	assert.Equal(t, []string{"go *"}, perms.AllowedCommands)
	assert.Equal(t, clone, dir)

	_, _, err = resolveAllowedAgentExec(scriptCtx, "rm -rf .")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Allowed Exec Commands have no rule allowing it: rm -rf .")

	// Outside a job, commands run in the agent's own directory.
	_, dir, err = resolveAllowedAgentExec(ctx, "go version")
	require.NoError(t, err)
	assert.Equal(t, store.AgentDir("bot"), dir)
}

func TestExecTool_ProjectTaskScriptConfinedToClone(t *testing.T) {
	d, ctx := setupMCPWithExecAgent(t, nil)
	clone := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(clone, "pkg"), 0o700))
	scriptCtx := agent.WithProjectTaskScript(agent.WithFilesystemGrant(ctx, clone))
	calls := useExecHelperProcess(t, 0)

	_, err := d.CallTool(scriptCtx, "exec", map[string]any{"command": "make test", "cwd": "../elsewhere"})
	out := requireToolErrorText(t, err)
	assert.Contains(t, out, "must be inside its clone")
	assert.Empty(t, *calls, "a refused cwd runs nothing")

	out, err = d.CallTool(scriptCtx, "exec", map[string]any{"command": "make test", "cwd": "pkg"})
	require.NoError(t, err)
	res := decodeToolJSON(t, out)
	assert.Equal(t, filepath.Join(clone, "pkg"), res["cwd"])
	assert.Equal(t, [][]string{{"make", "test"}}, *calls)
}

func TestExecTool_FailedCommandReturnsResultAsToolError(t *testing.T) {
	d, ctx := setupMCPWithExecAgent(t, &config.ExecPermissionsConfig{AllowedCommands: []string{"tool *"}})
	useExecHelperProcess(t, 7)

	_, err := d.CallTool(ctx, "exec", map[string]any{"command": "tool run"})
	out := requireToolErrorText(t, err)
	var res execResult
	require.NoError(t, json.Unmarshal([]byte(out), &res), out)
	assert.Equal(t, 7, res.ExitCode)
	assert.Equal(t, "tool run", res.Command)
	assert.Contains(t, res.Stderr, "helper stderr")
	assert.NotEmpty(t, res.Error)
}
