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

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/store"
)

// failDeletes makes deleteCheckpointFile fail for every path, recording the
// paths it was asked to delete.
func failDeletes(t *testing.T) *[]string {
	t.Helper()
	var asked []string
	prev := deleteCheckpointFile
	deleteCheckpointFile = func(p string) error {
		asked = append(asked, filepath.Base(p))
		return errors.New("disk on fire")
	}
	t.Cleanup(func() { deleteCheckpointFile = prev })
	return &asked
}

func TestDeleteSessionCheckpoints(t *testing.T) {
	useTempStore(t)
	dir := store.CheckpointDir("bot")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, store.WriteJSON(filepath.Join(dir, "mine.json"), agent.RunCheckpoint{SessionID: "s1"}))
	require.NoError(t, store.WriteJSON(filepath.Join(dir, "other.json"), agent.RunCheckpoint{SessionID: "s2"}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "corrupt.json"), []byte("{not json"), 0o600))

	t.Run("failed deletes leave the files in place", func(t *testing.T) {
		asked := failDeletes(t)
		deleteSessionCheckpoints("bot", "s1")
		assert.ElementsMatch(t, []string{"corrupt.json", "mine.json"}, *asked)
		for _, name := range []string{"mine.json", "other.json", "corrupt.json"} {
			assert.FileExists(t, filepath.Join(dir, name))
		}
	})

	t.Run("deletes the session's and unreadable checkpoints", func(t *testing.T) {
		deleteSessionCheckpoints("bot", "s1")
		assert.NoFileExists(t, filepath.Join(dir, "mine.json"))
		assert.NoFileExists(t, filepath.Join(dir, "corrupt.json"))
		assert.FileExists(t, filepath.Join(dir, "other.json"))
	})
}

func TestJobSessionLogWithoutReadableSession(t *testing.T) {
	useTempStore(t)
	assert.Empty(t, jobSessionLog(domain.Job{AgentID: "bot"}), "no session ID")
	assert.Empty(t, jobSessionLog(domain.Job{AgentID: "bot", SessionID: "missing"}), "no session file")

	// A directory where the session file belongs exists but cannot be read.
	require.NoError(t, os.MkdirAll(store.SessionPath("bot", "broken"), 0o700))
	assert.Empty(t, jobSessionLog(domain.Job{AgentID: "bot", SessionID: "broken"}))
}

func TestJobSessionLogRendersMessages(t *testing.T) {
	useTempStore(t)
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	path := store.SessionPath("bot", "s1")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	for _, msg := range []domain.Message{
		{Role: domain.MessageRoleUser, Content: "hi", Timestamp: ts, JobID: "job_a"},
		{Content: "marker"},
		{Role: domain.MessageRoleTool, Content: `{"ok":true}`, JobID: "job_a"},
	} {
		require.NoError(t, store.AppendJSONL(path, msg))
	}
	assert.Equal(t, "[2026-01-02T03:04:05Z] <user>: hi\n[] <tool>: {\n  \"ok\": true\n}\n",
		jobSessionLog(domain.Job{ID: "job_a", AgentID: "bot", SessionID: "s1"}))
}

func TestSessionLogContent(t *testing.T) {
	tool := domain.MessageRoleTool
	assert.Equal(t, "not json", sessionLogContent(domain.Message{Role: tool, Content: " not json "}))
	assert.Equal(t, "[media: a.png]", sessionLogContent(domain.Message{Role: tool, MediaURLs: []string{"a.png"}}))
	assert.Equal(t, "", sessionLogContent(domain.Message{Role: tool}))
	assert.Equal(t, "[\n  1,\n  2\n]", sessionLogContent(domain.Message{Role: tool, Content: "[1,2]"}))
	assert.Equal(t, `see [media: a.png] [media: b.png]`,
		sessionLogContent(domain.Message{Role: domain.MessageRoleAssistant, Content: "see", MediaURLs: []string{"a.png", "b.png"}}))
}

func TestCompleteBrowserLoginAuthStoreError(t *testing.T) {
	useTempStore(t)
	useInProcessDispatch(t, &Deps{})
	// A directory where the credentials file belongs cannot be read.
	require.NoError(t, os.MkdirAll(filepath.Join(store.SubDir(store.DirAuth), "credentials.json"), 0o700))

	_, _, err := completeBrowserLogin(context.Background(), browserLogin{
		label:    "test",
		display:  "Test",
		storeKey: "test:oauth",
		complete: func(context.Context) (*auth.OAuthToken, error) {
			return &auth.OAuthToken{AccessToken: "tok"}, nil
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading auth file")
}

// fileTaskConfig is a config whose agent bot had the file-backed task name.
func fileTaskConfig(t *testing.T, name string) (prev, cfg *config.Config, path string) {
	t.Helper()
	agentCfg := config.AgentConfig{Name: "bot", Model: config.Models("test/x")}
	task := config.TaskConfig{Name: name, Prompt: "do it", Schedule: "0 * * * *", FromFile: true}
	path, err := config.SaveMarkdownTask(config.AgentTasksDir(agentCfg), task)
	require.NoError(t, err)
	prevAgent := agentCfg
	prevAgent.Tasks = []config.TaskConfig{task}
	return &config.Config{Agents: []config.AgentConfig{prevAgent}}, &config.Config{Agents: []config.AgentConfig{agentCfg}}, path
}

// stubDeleteAgentFile replaces deleteAgentFile for the test.
func stubDeleteAgentFile(t *testing.T, fn func(agentID, file string) error) {
	t.Helper()
	prev := deleteAgentFile
	deleteAgentFile = fn
	t.Cleanup(func() { deleteAgentFile = prev })
}

func TestSyncFileBackedTasksDeleteError(t *testing.T) {
	useTempStore(t)
	prev, cfg, path := fileTaskConfig(t, "daily")
	stubDeleteAgentFile(t, func(string, string) error { return errors.New("disk on fire") })

	err := syncFileBackedTasks(prev, cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deleting task file")
	assert.Contains(t, err.Error(), "disk on fire")
	assert.FileExists(t, path)
}

func TestSyncFileBackedTasksIgnoresMissingFile(t *testing.T) {
	useTempStore(t)
	prev, cfg, path := fileTaskConfig(t, "daily")
	var deleted []string
	stubDeleteAgentFile(t, func(_ string, file string) error {
		deleted = append(deleted, filepath.ToSlash(file))
		return &os.PathError{Op: "remove", Path: file, Err: os.ErrNotExist}
	})

	require.NoError(t, syncFileBackedTasks(prev, cfg))
	assert.Equal(t, []string{"tasks/daily.md"}, deleted)
	assert.FileExists(t, path)
}

func TestSyncFileBackedTasksWriteError(t *testing.T) {
	useTempStore(t)
	agentCfg := config.AgentConfig{Name: "bot", Model: config.Models("test/x")}
	// A file where the tasks directory belongs cannot hold task files.
	tasksDir := config.AgentTasksDir(agentCfg)
	require.NoError(t, os.MkdirAll(filepath.Dir(tasksDir), 0o700))
	require.NoError(t, os.WriteFile(tasksDir, []byte("x"), 0o600))
	agentCfg.Tasks = []config.TaskConfig{
		{Name: "inline", Prompt: "stay"},
		{Name: "daily", Prompt: "do it", Schedule: "0 * * * *", FromFile: true},
	}
	cfg := &config.Config{Agents: []config.AgentConfig{agentCfg}}

	err := syncFileBackedTasks(&config.Config{}, cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "writing task file")
	assert.Len(t, cfg.Agents[0].Tasks, 2, "inline tasks are left alone on failure")
}

func TestDeleteTaskFileRelativePathError(t *testing.T) {
	useTempStore(t)
	_, _, path := fileTaskConfig(t, "daily")
	// A relative data directory cannot be related to the absolute task path.
	store.SetDataDir("relative-data")

	err := deleteTaskFile("bot", []string{path}, "daily")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "computing relative task file path")
	assert.FileExists(t, path)
}

func TestProjectRunLogWaitsForActiveRunOutput(t *testing.T) {
	_, m := cfpSetupWatchedProjects(t)
	m.Snapshot(core.Snapshot{Targets: []string{"acme/app"}, LastPoll: time.Now(), Jobs: []core.JobSnapshot{
		{Target: "acme/app", Number: 1, Kind: core.JobKindSchedule, ScheduleID: "bot/qa", RunID: "job_busy", Status: "running", Started: time.Now()},
	}})

	log, ok := projectRunLog(domain.Job{ID: "job_busy", TaskID: "bot/qa", Status: domain.JobStatusInProgress}, m)
	assert.False(t, ok)
	assert.Empty(t, log)
}

func TestJobSessionLogShowsOnlyItsOwnRun(t *testing.T) {
	useTempStore(t)
	path := store.SessionPath("bot", "task")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	// Two overlapping runs of one task and a chat message share the session.
	for _, msg := range []domain.Message{
		{Role: domain.MessageRoleUser, Content: "prompt a", JobID: "job_a"},
		{Role: domain.MessageRoleUser, Content: "prompt b", JobID: "job_b"},
		{Role: domain.MessageRoleUser, Content: "typed in chat"},
		{Role: domain.MessageRoleAssistant, Content: "reply b", JobID: "job_b"},
		{Role: domain.MessageRoleAssistant, Content: "reply a", JobID: "job_a"},
	} {
		require.NoError(t, store.AppendJSONL(path, msg))
	}
	assert.Equal(t, "[] <user>: prompt a\n[] <assistant>: reply a\n",
		jobSessionLog(domain.Job{ID: "job_a", AgentID: "bot", SessionID: "task"}))
	assert.Equal(t, "[] <user>: prompt b\n[] <assistant>: reply b\n",
		jobSessionLog(domain.Job{ID: "job_b", AgentID: "bot", SessionID: "task"}))
	assert.Empty(t, jobSessionLog(domain.Job{ID: "job_c", AgentID: "bot", SessionID: "task"}))
}
