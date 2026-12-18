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

// setTempDir points os.TempDir at dir for the test on every platform.
func setTempDir(t *testing.T, dir string) {
	t.Helper()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
}

// A shim that cannot make its directory fails, and a run whose shim fails
// gets none, so it calls the real gh as it would have without one.
func TestGHShimFailsWithoutATempDir(t *testing.T) {
	realDir, _ := writeFakeGH(t)
	setTempDir(t, filepath.Join(t.TempDir(), "missing"))

	shim, err := newGHShim(filepath.Join(realDir, "gh"))
	assert.Nil(t, shim)
	assert.Error(t, err)
	assert.Nil(t, ghShimFor([]string{"PATH=" + realDir}), "gh is on PATH but the shim cannot be written")
}

// A temp directory holding a double quote would break the batch shim's
// quoting, so the shim refuses it and removes what it made. Windows paths
// cannot hold a double quote.
func TestGHShimRefusesAQuotedTempDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows paths cannot hold a double quote")
	}
	tmp := filepath.Join(t.TempDir(), `a"b`)
	require.NoError(t, os.Mkdir(tmp, 0o700))
	setTempDir(t, tmp)

	shim, err := newGHShim("/usr/bin/gh")
	assert.Nil(t, shim)
	assert.ErrorContains(t, err, "gh shim path")
	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries, "the half-made shim directory is removed")
}

// A shim whose count file is gone, such as after it was removed, reports no
// calls instead of failing.
func TestGHShimCallsWithoutACountFile(t *testing.T) {
	dir := t.TempDir()
	shim := &ghShim{dir: dir, countFile: filepath.Join(dir, "calls")}
	assert.Equal(t, ghCalls{}, shim.calls())
	assert.Equal(t, "0", shim.calls().String())
}

func TestPathKeyMatchesThePlatformsCase(t *testing.T) {
	assert.True(t, pathKey("PATH"))
	assert.False(t, pathKey("PATHEXT"))
	assert.Equal(t, runtime.GOOS == "windows", pathKey("Path"), "only Windows names PATH case-insensitively")
}

// lookPathIn skips empty PATH entries, missing files, directories, and on
// Unix files without an execute bit, and returns the first real executable.
func TestLookPathInSkipsEntriesThatAreNotExecutables(t *testing.T) {
	name := "gh"
	if runtime.GOOS == "windows" {
		name = "gh.exe"
	}
	missing := t.TempDir()
	directory := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(directory, name), 0o700))
	notExecutable := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(notExecutable, name), []byte("#!/bin/sh\n"), 0o600))
	executable := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(executable, name), []byte("#!/bin/sh\n"), 0o700))

	sep := string(os.PathListSeparator)
	dirs := []string{"", missing, directory}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, notExecutable)
	}
	path := strings.Join(dirs, sep)

	_, err := lookPathIn("gh", []string{"HOME=h", "PATH=" + path})
	assert.ErrorIs(t, err, exec.ErrNotFound)
	_, err = lookPathIn("gh", []string{"HOME=h"})
	assert.ErrorIs(t, err, exec.ErrNotFound, "no PATH finds nothing")

	found, err := lookPathIn("gh", []string{"PATH=" + path + sep + executable})
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(executable, name), found)
}

// An issue without its own target is reported under the runner's repository,
// and a run handed the MCP read tools reports its covered gh reads as
// fallbacks.
func TestReportGHCallsUsesTheRunnersRepositoryAndCountsFallbacks(t *testing.T) {
	var logs []string
	var updates []AgentSession
	runner := CommandRunner{Repo: "o/r", Logf: func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}}
	calls := ghCalls{Total: 3, By: map[string]int{"api": 1, "pr": 2}, Reads: 2, ReadsBy: map[string]int{"pr view": 2}}

	runner.reportGHCalls(Issue{Number: 9}, calls, true, func(update AgentSession) { updates = append(updates, update) })

	assert.Equal(t, []string{
		"Code Loop job o/r#9 direct gh calls: 3 (api 1, pr 2)",
		"Code Loop job o/r#9 gh fallbacks from its MCP read tools: 2 (pr view 2)",
	}, logs)
	assert.Equal(t, []AgentSession{{GHCalls: 3, GHFallbacks: 2}}, updates)
}

// A shim whose count file or scripts cannot be written fails with that
// write's error. A directory where a file belongs makes each write fail.
func TestGHShimWriteFailsWhenAFileCannotBeWritten(t *testing.T) {
	for _, blocked := range []string{"calls", "gh", "gh.cmd"} {
		t.Run(blocked, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(dir, blocked), 0o700))
			shim := &ghShim{dir: dir, countFile: filepath.Join(dir, "calls")}

			err := shim.write("windows", "/usr/bin/gh")
			require.Error(t, err)
			assert.Contains(t, err.Error(), blocked)
		})
	}
}

// Only a Windows shim writes gh.cmd beside the shell script, and its batch
// file calls the same binary and counts into the same file.
func TestGHShimWritesTheBatchFileOnlyForWindows(t *testing.T) {
	unix := &ghShim{dir: t.TempDir()}
	unix.countFile = filepath.Join(unix.dir, "calls")
	require.NoError(t, unix.write("linux", "/usr/bin/gh"))
	assert.FileExists(t, filepath.Join(unix.dir, "gh"))
	assert.NoFileExists(t, filepath.Join(unix.dir, "gh.cmd"))

	windows := &ghShim{dir: t.TempDir()}
	windows.countFile = filepath.Join(windows.dir, "calls")
	require.NoError(t, windows.write("windows", `C:\gh\gh.exe`))
	batch, err := os.ReadFile(filepath.Join(windows.dir, "gh.cmd"))
	require.NoError(t, err)
	assert.Equal(t, ghShimBatch(`C:\gh\gh.exe`, windows.countFile), string(batch))
	count, err := os.ReadFile(windows.countFile)
	require.NoError(t, err)
	assert.Empty(t, count, "the count file starts empty")
}

func TestPathKeyOnMatchesEachPlatformsCase(t *testing.T) {
	assert.True(t, pathKeyOn("windows", "Path"), "Windows names PATH case-insensitively")
	assert.False(t, pathKeyOn("windows", "PATHEXT"))
	assert.True(t, pathKeyOn("linux", "PATH"))
	assert.False(t, pathKeyOn("linux", "Path"))
}

// On Windows, lookPathOn reads a Path variable of any case, tries the
// executable extensions in order, and needs no execute bit.
func TestLookPathOnWindowsTriesExecutableExtensions(t *testing.T) {
	bare := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bare, "gh"), nil, 0o700))
	batch := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(batch, "gh.cmd"), nil, 0o600))
	exe := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(exe, "gh.exe"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(exe, "gh.cmd"), nil, 0o600))
	sep := string(os.PathListSeparator)

	found, err := lookPathOn("windows", "gh", []string{"Path=" + bare + sep + batch + sep + exe})
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(batch, "gh.cmd"), found, "an extensionless gh is skipped")

	found, err = lookPathOn("windows", "gh", []string{"Path=" + exe})
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(exe, "gh.exe"), found, ".exe comes before .cmd")

	_, err = lookPathOn("windows", "gh", []string{"Path=" + bare})
	assert.ErrorIs(t, err, exec.ErrNotFound)
}
