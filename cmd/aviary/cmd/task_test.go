package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
	internalmcp "github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/scheduler"
	"github.com/lsegal/aviary/internal/store"
)

func setupTaskCLI(t *testing.T) *scheduler.Scheduler {
	t.Helper()
	return setupAgentsCLI(t, "bot")
}

// setupAgentsCLI points the CLI dispatcher at an in-process server with the
// named agents configured.
func setupAgentsCLI(t *testing.T, names ...string) *scheduler.Scheduler {
	t.Helper()
	return setupCLIWithModel(t, nil, "test/x", names...)
}

// setupCLIWithModel is setupAgentsCLI with agents on model, built by factory
// (nil for the default factory).
func setupCLIWithModel(t *testing.T, factory *llm.Factory, model string, names ...string) *scheduler.Scheduler {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	// Task files live under the config base dir, which TestMain shares
	// across the package; give each test its own.
	t.Setenv("AVIARY_CONFIG_BASE_DIR", base+"/aviary")
	store.SetDataDir(base + "/aviary")
	t.Cleanup(func() { store.SetDataDir("") })
	require.NoError(t, store.EnsureDirs())

	cfg := &config.Config{}
	for _, name := range names {
		cfg.Agents = append(cfg.Agents, config.AgentConfig{Name: name, Model: config.Models(model)})
	}
	require.NoError(t, config.Save("", cfg))
	mgr := agent.NewManager(factory)
	t.Cleanup(mgr.Stop)
	mgr.Reconcile(cfg)
	s, err := scheduler.New(mgr, 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	s.Reconcile(cfg)

	oldDeps, oldDispatcher := internalmcp.GetDeps(), dispatcher
	t.Cleanup(func() {
		internalmcp.SetDeps(oldDeps)
		dispatcher = oldDispatcher
		internalmcp.SetServerChecker(func() bool { return false })
	})
	internalmcp.SetServerChecker(func() bool { return false })
	internalmcp.SetDeps(&internalmcp.Deps{Agents: mgr, Scheduler: s})
	dispatcher = internalmcp.NewDispatcher("https://localhost:16677", "")
	return s
}

// runTaskCmd runs c with args and returns its output, resetting flag state
// so commands can run more than once in a test binary.
func runTaskCmd(t *testing.T, c *cobra.Command, args ...string) (string, error) {
	t.Helper()
	c.Flags().VisitAll(func(f *pflag.Flag) {
		_ = f.Value.Set(f.DefValue)
		f.Changed = false
	})
	require.NoError(t, c.Flags().Parse(args))
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetContext(t.Context())
	err := c.RunE(c, c.Flags().Args())
	return out.String(), err
}

func TestTaskCLI_AddListPreviewRunRemove(t *testing.T) {
	s := setupTaskCLI(t)

	out, err := runTaskCmd(t, taskAddCmd, "bot", "standup", "Summarize yesterday", "--days", "mon-fri", "--at", "09:00", "--timezone", "UTC", "--overlap", "skip")
	require.NoError(t, err)
	assert.Contains(t, out, "weekly on Mon, Tue, Wed, Thu, Fri at 09:00 (UTC)")

	_, err = runTaskCmd(t, taskAddCmd, "bot", "nothing", "x")
	assert.ErrorContains(t, err, "a trigger is required")

	out, err = runTaskCmd(t, taskListCmd)
	require.NoError(t, err)
	assert.Contains(t, out, "bot/standup")
	assert.Contains(t, out, "weekly on Mon")

	_, err = runTaskCmd(t, taskAddCmd, "bot", "weekly", "x", "--schedule", "0 9 * * 1", "--timezone", "UTC")
	require.NoError(t, err)
	out, err = runTaskCmd(t, taskListCmd)
	require.NoError(t, err)
	assert.Contains(t, out, "cron 0 9 * * 1 (UTC)")
	assert.NotContains(t, out, "0 9 * * 1 0 9 * * 1")
	_, err = runTaskCmd(t, taskRmCmd, "bot/weekly")
	require.NoError(t, err)

	out, err = runTaskCmd(t, taskPreviewCmd, "standup")
	require.NoError(t, err)
	assert.Contains(t, out, "09:00 UTC")
	assert.Len(t, bytes.Split(bytes.TrimSpace([]byte(out)), []byte("\n")), 4)

	out, err = runTaskCmd(t, taskPreviewCmd, "--every", "15m", "--count", "2")
	require.NoError(t, err)
	assert.Contains(t, out, "every 15m0s")

	out, err = runTaskCmd(t, taskUpdateCmd, "standup", "--at", "10:30")
	require.NoError(t, err)
	assert.Contains(t, out, "updated")
	assert.Equal(t, "10:30", s.ListTasks()[0].At)

	out, err = runTaskCmd(t, taskRunCmd, "standup")
	require.NoError(t, err)
	assert.Contains(t, out, `Started task "bot/standup"`)

	out, err = runTaskCmd(t, taskRmCmd, "bot/standup")
	require.NoError(t, err)
	assert.Contains(t, out, "deleted")
	assert.Empty(t, s.ListTasks())
}

func TestTaskCLI_AddProjectTask(t *testing.T) {
	s := setupTaskCLI(t)
	// Validation refuses a cli/ model whose CLI is not on PATH.
	bin := t.TempDir()
	for _, name := range []string{"claude", "codex"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, err := runTaskCmd(t, taskAddCmd, "bot", "triage", "Triage new issues", "--project", "o/r", "--model", "cli/claude/opus", "--at", "02:00")
	require.NoError(t, err)
	tasks := s.ListTasks()
	require.Len(t, tasks, 1)
	assert.Equal(t, "project", tasks[0].Type)
	assert.Equal(t, "o/r", tasks[0].Project)
	assert.Equal(t, "cli/claude/opus", tasks[0].Model)

	out, err := runTaskCmd(t, taskListCmd)
	require.NoError(t, err)
	assert.Contains(t, out, "o/r: daily at 02:00")

	_, err = runTaskCmd(t, taskUpdateCmd, "triage", "--model", "cli/codex/gpt-5.5", "--enabled=false")
	require.NoError(t, err)
	assert.Equal(t, "cli/codex/gpt-5.5", s.ListTasks()[0].Model)
	out, err = runTaskCmd(t, taskListCmd)
	require.NoError(t, err)
	assert.Contains(t, out, "disabled")
}

func TestExpandDayRange(t *testing.T) {
	assert.Equal(t, "mon,tue,wed,thu,fri", expandDayRange("mon-fri"))
	assert.Equal(t, "fri,sat,sun,mon", expandDayRange("Friday-Monday"))
	assert.Equal(t, "mon,wed", expandDayRange("mon,wed"))
}

func TestSetupAgentsCLIStartsWithoutEarlierTasks(t *testing.T) {
	s := setupAgentsCLI(t, "bot")
	_, err := runTaskCmd(t, taskAddCmd, "bot", "leftover", "x", "--at", "09:00")
	require.NoError(t, err)
	require.Contains(t, taskIDs(s), "bot/leftover")

	// Adding a task reloads the config from disk, which is where tasks
	// left by an earlier setup would reappear.
	s = setupAgentsCLI(t, "bot")
	_, err = runTaskCmd(t, taskAddCmd, "bot", "fresh", "x", "--at", "09:00")
	require.NoError(t, err)
	assert.Equal(t, []string{"bot/fresh"}, taskIDs(s))
}
