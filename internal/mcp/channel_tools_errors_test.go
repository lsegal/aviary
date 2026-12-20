package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// stubVar replaces *v with stub for the rest of the test.
func stubVar[T any](t *testing.T, v *T, stub T) {
	t.Helper()
	prev := *v
	*v = stub
	t.Cleanup(func() { *v = prev })
}

// failSaveConfig makes every config save after the first skip saves fail.
func failSaveConfig(t *testing.T, skip int) {
	t.Helper()
	save := saveConfig
	calls := 0
	stubVar(t, &saveConfig, func(path string, cfg *config.Config) error {
		calls++
		if calls <= skip {
			return save(path, cfg)
		}
		return errors.New("disk full")
	})
}

// toolError calls a tool that must fail and returns its error text.
func toolError(t *testing.T, d *Dispatcher, tool string, args map[string]any) string {
	t.Helper()
	out, err := d.CallTool(context.Background(), tool, args)
	require.Error(t, err, "tool %s returned %q", tool, out)
	return err.Error()
}

// setupOpsChannel is a dispatcher whose agent "bot" has the channel "Ops".
func setupOpsChannel(t *testing.T) *Dispatcher {
	t.Helper()
	d, _ := setupDispatcherWithScheduler(t)
	callJSON(t, d, "channel_create", map[string]any{"agent": "bot", "name": "Ops", "type": "slack"})
	return d
}

func opsChannel(t *testing.T) config.ChannelConfig {
	t.Helper()
	a := cfpAgent(t, cfpLoadConfig(t), "bot")
	idx := a.ChannelByName("Ops")
	require.GreaterOrEqual(t, idx, 0, "channel Ops is configured")
	return a.Channels[idx]
}

func TestChannelSessionsReportsListError(t *testing.T) {
	d := setupOpsChannel(t)
	stubVar(t, &channelSessions, func(config.AgentConfig, int) ([]*domain.Session, error) {
		return nil, errors.New("sessions unreadable")
	})

	assert.Contains(t, toolError(t, d, "channel_sessions", map[string]any{"agent": "bot", "channel": "Ops"}), "sessions unreadable")
}

func TestChannelToolsReportBrokenConfig(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("agents: [\n"), 0o600))

	msg := toolError(t, d, "channel_create", map[string]any{"agent": "bot", "name": "Ops", "type": "slack"})
	assert.NotContains(t, msg, "not configured", "the load error is reported, not a missing agent")
	data, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	assert.Equal(t, "agents: [\n", string(data), "the broken config is left alone")
}

func TestChannelCreateReportsSaveError(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	failSaveConfig(t, 0)

	assert.Contains(t, toolError(t, d, "channel_create", map[string]any{"agent": "bot", "name": "Ops", "type": "slack"}), "disk full")
	assert.Empty(t, cfpAgent(t, cfpLoadConfig(t), "bot").Channels)
}

func TestChannelCreateReportsFailedRollback(t *testing.T) {
	d, _ := setupDispatcherWithScheduler(t)
	// A file where the agent's sessions directory goes makes creating the
	// channel's session fail, and the save that takes the channel back out
	// fails too.
	dir := filepath.Join(store.AgentDir("bot"), "sessions")
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, []byte("not a directory"), 0o600))
	failSaveConfig(t, 1)

	msg := toolError(t, d, "channel_create", map[string]any{"agent": "bot", "name": "Ops", "type": "discord"})
	assert.Contains(t, msg, "creating session")
	assert.Contains(t, msg, "removing the channel again also failed: disk full")
	// The first save went through, so the channel is still configured.
	assert.Equal(t, "discord", opsChannel(t).Type)
}

func TestChannelChangesReportSaveErrors(t *testing.T) {
	d := setupOpsChannel(t)
	failSaveConfig(t, 0)

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"channel_rename", map[string]any{"agent": "bot", "channel": "Ops", "new_name": "Alerts"}},
		{"channel_update", map[string]any{"agent": "bot", "channel": "Ops", "enabled": true}},
		{"channel_remove", map[string]any{"agent": "bot", "channel": "Ops"}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			assert.Contains(t, toolError(t, d, tc.tool, tc.args), "disk full")
			ch := opsChannel(t)
			assert.Equal(t, "Ops", ch.Name)
			assert.False(t, config.BoolOr(ch.Enabled, true), "the channel is unchanged")
		})
	}
}

func TestChannelRemoveReportsReleaseError(t *testing.T) {
	d := setupOpsChannel(t)
	stubVar(t, &releaseChannel, func(config.AgentConfig, int, bool) error {
		return errors.New("session locked")
	})

	assert.Contains(t, toolError(t, d, "channel_remove", map[string]any{"agent": "bot", "channel": "Ops", "delete_data": true}), "session locked")
	assert.Equal(t, "Ops", opsChannel(t).Name, "the channel stays configured")
}

// weeklyFileTaskConfig is the running config with a file task "weekly" on bot
// whose target in cfg differs from its file's.
func weeklyFileTaskConfig(t *testing.T) (*config.Config, string) {
	t.Helper()
	setupDispatcherWithScheduler(t)
	cfg := cfpLoadConfig(t)
	path := cfpWriteTaskFile(t, cfg.Agents[0], "old-weekly.md", "---\nname: weekly\nschedule: \"0 9 * * 1\"\ntarget: channel:Ops\n---\nSummarize the week\n")
	cfg.Agents[0].Tasks = append(cfg.Agents[0].Tasks, config.TaskConfig{
		Name: "weekly", Schedule: "0 9 * * 1", Prompt: "Summarize the week", Target: "channel:Alerts", FromFile: true,
	})
	return cfg, path
}

func TestSaveChannelConfigSkipsFileTaskWithoutFile(t *testing.T) {
	setupDispatcherWithScheduler(t)
	cfg := cfpLoadConfig(t)
	cfg.Agents[0].Tasks = []config.TaskConfig{
		{Name: "gone", Schedule: "0 9 * * 1", Prompt: "x", Target: "channel:Ops", FromFile: true},
		{Name: "inline", Schedule: "0 9 * * 1", Prompt: "y"},
	}

	require.NoError(t, saveChannelConfig(cloneChannels(cfg), cfg))
	a := cfpAgent(t, cfpLoadConfig(t), "bot")
	_, ok := cfpTask(a, "gone")
	assert.False(t, ok, "a file task whose file is gone is neither written back nor saved inline")
	_, ok = cfpTask(a, "inline")
	assert.True(t, ok)
	_, err := config.FindMarkdownTask(config.AgentTasksDir(a), "gone")
	assert.Error(t, err)
}

func TestSaveChannelConfigReportsTaskFileWriteError(t *testing.T) {
	cfg, path := weeklyFileTaskConfig(t)
	stubVar(t, &saveTaskFile, func(string, config.TaskConfig) (string, error) {
		return "", errors.New("read-only")
	})

	err := saveChannelConfig(cloneChannels(cfg), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "writing task file: read-only")
	onDisk, err := config.LoadMarkdownTask(path)
	require.NoError(t, err)
	assert.Equal(t, "channel:Ops", onDisk.Target, "the task file is unchanged")
}

func TestSaveChannelConfigOldTaskFileRemoval(t *testing.T) {
	t.Run("fails", func(t *testing.T) {
		cfg, path := weeklyFileTaskConfig(t)
		stubVar(t, &removeTaskFile, func(string) error { return errors.New("file busy") })

		err := saveChannelConfig(cloneChannels(cfg), cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "file busy")
		_, statErr := os.Stat(path)
		assert.NoError(t, statErr, "the old task file is still there")
	})

	t.Run("already gone", func(t *testing.T) {
		cfg, path := weeklyFileTaskConfig(t)
		// Something else deletes the old file just before the save does.
		removed := ""
		stubVar(t, &removeTaskFile, func(p string) error {
			removed = p
			require.NoError(t, os.Remove(p))
			return os.Remove(p)
		})

		require.NoError(t, saveChannelConfig(cloneChannels(cfg), cfg))
		assert.Equal(t, path, removed)
		task, ok := cfpTask(cfpAgent(t, cfpLoadConfig(t), "bot"), "weekly")
		require.True(t, ok)
		assert.Equal(t, "channel:Alerts", task.Target)
	})
}

func TestSaveChannelConfigReportsMetadataError(t *testing.T) {
	setupDispatcherWithScheduler(t)
	cfg := cfpLoadConfig(t)
	stubVar(t, &updateChannelMetadata, func(*config.Config, *config.Config, time.Time) error {
		return errors.New("metadata unwritable")
	})

	err := saveChannelConfig(cloneChannels(cfg), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "metadata unwritable")
}
