package projects

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeFakeGH writes a stand-in for the real gh into a new directory that
// records each call's arguments in a log beside it and exits with code 3, so
// a test sees the shim pass arguments and the exit code through.
func writeFakeGH(t *testing.T) (dir, log string) {
	t.Helper()
	dir = t.TempDir()
	log = filepath.Join(dir, "real.log")
	if runtime.GOOS == "windows" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "gh.cmd"), []byte("@echo off\r\n>>\""+log+"\" echo %*\r\nexit /b 3\r\n"), 0o755))
		return dir, log
	}
	writeScript(t, filepath.Join(dir, "gh"), "printf '%s\\n' \"$*\" >> '"+log+"'\nexit 3\n")
	return dir, log
}

// runThroughShim runs gh with args in a shell launched with env, the way an
// agent's shell tool runs it, and returns its exit code.
func runThroughShim(t *testing.T, env []string, args ...string) int {
	t.Helper()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", append([]string{"/c", "gh"}, args...)...)
	} else {
		cmd = exec.Command("sh", "-c", `gh "$@"`, "sh")
		cmd.Args = append(cmd.Args, args...)
	}
	cmd.Env = env
	err := cmd.Run()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit, "the shim keeps the real gh's failure")
	return exit.ExitCode()
}

func TestGHShimCountsCallsAndPassesThemThrough(t *testing.T) {
	realDir, realLog := writeFakeGH(t)
	environ := append(os.Environ(), "PATH="+realDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	shim := ghShimFor(environ)
	require.NotNil(t, shim, "gh is on the run's PATH")
	defer shim.remove()
	env := shim.env(environ)

	assert.Equal(t, 3, runThroughShim(t, env, "api", "repos/o/r/pulls/1"))
	assert.Equal(t, 3, runThroughShim(t, env, "pr", "checks", "1"))
	assert.Equal(t, 3, runThroughShim(t, env, "api", "rate_limit"))

	calls := shim.calls()
	assert.Equal(t, 3, calls.Total)
	assert.Equal(t, map[string]int{"api": 2, "pr": 1}, calls.By)
	assert.Equal(t, "3 (api 2, pr 1)", calls.String())
	assert.Equal(t, 1, calls.Reads, "gh pr checks is a read the MCP tools answer; gh api is not counted")
	assert.Equal(t, "1 (pr checks 1)", calls.readsString())
	logged, err := os.ReadFile(realLog)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(logged), "\r\n", "\n")), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	assert.Equal(t, []string{"api repos/o/r/pulls/1", "pr checks 1", "api rate_limit"}, lines, "every call reaches the real gh")
}

func TestGHShimSkipsARunWithoutGH(t *testing.T) {
	assert.Nil(t, ghShimFor([]string{"PATH=" + t.TempDir()}))
}

func TestGHShimPrependsItsDirectoryToPATH(t *testing.T) {
	shim := &ghShim{dir: "shim"}
	env := shim.env([]string{"HOME=h", "PATH=a"})
	assert.Equal(t, "PATH=shim"+string(os.PathListSeparator)+"a", env[len(env)-1], "the last PATH wins when the command starts")
	assert.Equal(t, "PATH=shim", shim.env([]string{"HOME=h"})[1])
}

// The Windows shim is written alongside the shell script so Git Bash, cmd and
// PowerShell all find it; it is checked here on every platform, and run by
// TestGHShimCountsCallsAndPassesThemThrough on Windows.
func TestGHShimBatchRecordsTheSubcommandAndKeepsTheExitCode(t *testing.T) {
	batch := ghShimBatch(`C:\Program Files\GitHub CLI\gh.exe`, `C:\Temp\shim\calls`)
	assert.Contains(t, batch, `>>"C:\Temp\shim\calls" echo(%1 %2`)
	assert.Contains(t, batch, `"C:\Program Files\GitHub CLI\gh.exe" %*`)
	assert.Contains(t, batch, "exit /b %ERRORLEVEL%")

	script := ghShimScript(`C:\Program Files\GitHub CLI\gh.exe`, `C:\it's\calls`)
	// Git Bash reads forward slashes, which ToSlash only writes on Windows.
	assert.Contains(t, script, "exec '"+filepath.ToSlash(`C:\Program Files\GitHub CLI\gh.exe`)+`' "$@"`)
	assert.Contains(t, script, ">> '"+filepath.ToSlash(`C:\it`)+`'\''`+filepath.ToSlash(`s\calls`)+"'")
}

// A path with a double quote could end the batch shim's quotes early, so the
// shim refuses one and batchQuote escapes it anyway, along with % (go/unsafe-quoting).
func TestGHShimRefusesAndEscapesQuotedPaths(t *testing.T) {
	shim, err := newGHShim(`C:\evil" & calc & "\gh.exe`)
	assert.Nil(t, shim)
	assert.ErrorContains(t, err, "double quote")

	assert.Equal(t, `"C:\a""b\100%%\gh.exe"`, batchQuote(`C:\a"b\100%\gh.exe`))
	batch := ghShimBatch(`C:\a"b\gh.exe`, `C:\c"d\calls`)
	assert.Contains(t, batch, `>>"C:\c""d\calls" echo(%1`)
	assert.Contains(t, batch, `"C:\a""b\gh.exe" %*`)
}

// cmd's echo(%1 keeps a quoted argument's quotes and ends lines with CRLF.
func TestGHShimCountsWindowsLines(t *testing.T) {
	dir := t.TempDir()
	shim := &ghShim{dir: dir, countFile: filepath.Join(dir, "calls")}
	require.NoError(t, os.WriteFile(shim.countFile, []byte("api \r\n\"pr\" \"view\"\r\n \r\n"), 0o600))
	assert.Equal(t, ghCalls{Total: 2, By: map[string]int{"api": 1, "pr": 1}, Reads: 1, ReadsBy: map[string]int{"pr view": 1}}, shim.calls())
}

// A run's direct gh calls reach the Code Loop log and the job through its
// session update, and a run that makes none logs zero.
func TestRunReportsDirectGHCalls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agent is a shell script; the Windows shim is covered above")
	}
	realDir, _ := writeFakeGH(t)
	t.Setenv("PATH", realDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tc := range []struct {
		name, body string
		jobTools   bool
		calls      int
		fallbacks  int
		logged     []string
		notLogged  string
	}{
		{"polling with gh", "gh api repos/o/r/pulls/1 || true\ngh pr checks 1 || true\ngh api rate_limit || true\n", false, 3, 0,
			[]string{"direct gh calls: 3 (api 2, pr 1)"}, "fallbacks"},
		{"only MCP tools", "true\n", true, 0, 0, []string{"direct gh calls: 0", "gh fallbacks from its MCP read tools: 0"}, ""},
		// A run handed the MCP read tools that reads with gh anyway falls
		// back to gh, and each such read is counted (#1742).
		{"falling back to gh", "gh pr checks 1 || true\ngh pr view 1 || true\ngh pr merge 1 || true\n", true, 3, 2,
			[]string{"direct gh calls: 3 (pr 3)", "gh fallbacks from its MCP read tools: 2 (pr checks 1, pr view 1)"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := filepath.Join(t.TempDir(), "claude")
			writeScript(t, agent, tc.body)
			var mu sync.Mutex
			var logs []string
			runner := CommandRunner{Agent: "claude", ClaudeBinary: agent, Repo: "o/r", Logf: func(format string, args ...any) {
				mu.Lock()
				defer mu.Unlock()
				logs = append(logs, fmt.Sprintf(format, args...))
			}}
			if tc.jobTools {
				runner.JobTools = func(JobScope) (JobMCP, error) {
					return JobMCP{URL: "http://127.0.0.1:1/mcp", Token: "t"}, nil
				}
			}
			reported, fallbacks := 0, 0
			var output bytes.Buffer
			err := runner.RunSessionWithOutput(context.Background(), Issue{Number: 7, Target: "o/r"}, AgentSession{ID: "s-7", Agent: "claude"}, func(update AgentSession) {
				reported += update.GHCalls
				fallbacks += update.GHFallbacks
			}, &output)
			require.NoError(t, err)
			assert.Equal(t, tc.calls, reported)
			assert.Equal(t, tc.fallbacks, fallbacks)
			for _, line := range tc.logged {
				assert.Contains(t, logs, "Code Loop job o/r#7 "+line)
			}
			if tc.notLogged != "" {
				for _, line := range logs {
					assert.NotContains(t, line, tc.notLogged, "a run without the MCP tools has nothing to fall back from")
				}
			}
			assert.NotContains(t, output.String(), "gh calls", "the job's output stays the agent's own")
		})
	}
}
