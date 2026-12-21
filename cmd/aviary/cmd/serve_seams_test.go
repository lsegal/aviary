package cmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authpkg "github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// stubSeams restores the OS-call seams when the test ends.
func stubSeams(t *testing.T) {
	t.Helper()
	prevExe, prevAbs, prevChdir, prevWrite, prevFind := osExecutable, absPath, chdir, writePID, findProcess
	t.Cleanup(func() {
		osExecutable, absPath, chdir, writePID, findProcess = prevExe, prevAbs, prevChdir, prevWrite, prevFind
	})
}

func TestStartDaemonExecutableError(t *testing.T) {
	setupServeEnv(t)
	stubSeams(t)
	prevStart := startBackground
	t.Cleanup(func() { startBackground = prevStart })
	started := false
	startBackground = func(*exec.Cmd) (int, error) { started = true; return 1, nil }
	osExecutable = func() (string, error) { return "", errors.New("no exe") }

	err := startDaemon()
	require.EqualError(t, err, "resolving executable: no exe")
	assert.False(t, started, "nothing is started without an executable")
}

func TestResolveConfigPathAbsError(t *testing.T) {
	env := setupServeEnv(t)
	stubSeams(t)
	before := os.Getenv("AVIARY_CONFIG_BASE_DIR")
	absPath = func(string) (string, error) { return "", errors.New("no cwd") }

	_, err := resolveConfigPath(env.cfgPath)
	require.EqualError(t, err, "resolving config path: no cwd")

	_, err = useConfigBaseDir(env.cfgPath)
	require.EqualError(t, err, "resolving config path: no cwd")
	assert.Equal(t, before, os.Getenv("AVIARY_CONFIG_BASE_DIR"), "the base dir is left alone on error")
}

func TestRunStartChdirError(t *testing.T) {
	env := setupServeEnv(t)
	stubSeams(t)
	calls := serveWith(func(context.Context, int) error { return nil })
	var dirs []string
	chdir = func(dir string) error {
		dirs = append(dirs, dir)
		return errors.New("denied")
	}

	err := runStart(nil, nil)
	require.EqualError(t, err, "changing to config dir: denied")
	assert.Equal(t, []string{filepath.Dir(env.cfgPath)}, dirs)
	assert.Equal(t, env.cfgPath, cfgFile, "cfgFile is only replaced after a successful chdir")
	assert.Zero(t, *calls)
}

func TestRunStartWritePIDError(t *testing.T) {
	env := setupServeEnv(t)
	stubSeams(t)
	calls := serveWith(func(context.Context, int) error { return nil })
	writePID = func() error { return errors.New("read-only") }

	_, err := captureStdout(t, func() error {
		_, serr := captureStderr(t, func() error { return runStart(nil, nil) })
		return serr
	})
	require.EqualError(t, err, "writing PID: read-only")
	assert.Zero(t, *calls, "the server does not start without a PID file")
	assert.NoFileExists(t, env.pidPath())
}

func TestRunStartChecksModelCredentials(t *testing.T) {
	run := func(t *testing.T, env *serveEnv) string {
		t.Helper()
		require.NoError(t, config.Save(env.cfgPath, &config.Config{
			Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("openai/gpt-5")}},
		}))
		calls := serveWith(func(context.Context, int) error { return nil })
		var stderr string
		_, err := captureStdout(t, func() error {
			var serr error
			stderr, serr = captureStderr(t, func() error { return runStart(nil, nil) })
			return serr
		})
		require.NoError(t, err)
		assert.Equal(t, 1, *calls)
		return stderr
	}
	t.Run("missing credential warns", func(t *testing.T) {
		env := setupServeEnv(t)
		stderr := run(t, env)
		assert.Contains(t, stderr, `credential "openai:default" not found in auth store`)
	})
	t.Run("stored credential passes", func(t *testing.T) {
		env := setupServeEnv(t)
		require.NoError(t, store.EnsureDirs())
		st, err := authpkg.NewFileStore(filepath.Join(store.SubDir(store.DirAuth), "credentials.json"))
		require.NoError(t, err)
		require.NoError(t, st.Set("openai:default", "sk-test"))
		stderr := run(t, env)
		assert.NotContains(t, stderr, "openai:default")
	})
}

func TestRunStopProcessErrors(t *testing.T) {
	t.Run("find process", func(t *testing.T) {
		env := setupServeEnv(t)
		stubSeams(t)
		child := startHelperProcess(t)
		env.writePID(t, child.Process.Pid)
		findProcess = func(int) (*os.Process, error) { return nil, errors.New("lookup failed") }

		err := runStop(nil, nil)
		require.EqualError(t, err, "finding process "+strconv.Itoa(child.Process.Pid)+": lookup failed")
	})
	t.Run("signal", func(t *testing.T) {
		env := setupServeEnv(t)
		stubSeams(t)
		child := startHelperProcess(t)
		env.writePID(t, child.Process.Pid)
		// A process that has been waited on cannot be signalled on any
		// platform.
		exe, err := os.Executable()
		require.NoError(t, err)
		done := exec.Command(exe, "-test.run=^$")
		require.NoError(t, done.Run())
		findProcess = func(int) (*os.Process, error) { return done.Process, nil }

		err = runStop(nil, nil)
		require.ErrorContains(t, err, "sending interrupt to PID "+strconv.Itoa(child.Process.Pid))
		require.ErrorIs(t, err, os.ErrProcessDone)
	})
}
