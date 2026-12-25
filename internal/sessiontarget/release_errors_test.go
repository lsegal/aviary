package sessiontarget

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// readOnlyDir makes dir unwritable for the rest of the test so removing
// anything in it fails, restoring it at cleanup so the temp dir can go.
// Permission bits do not stop removals on Windows or for root, so the test
// is skipped there.
func readOnlyDir(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions do not block removal on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

func TestSessionContentUnreadableSession(t *testing.T) {
	setupStore(t)
	// A directory where the session file belongs exists but cannot be read
	// as JSONL, so it counts as empty rather than failing the count.
	p := store.SessionPath("bot", "broken")
	require.NoError(t, os.MkdirAll(p, 0o700))
	require.NotEmpty(t, store.FindSessionPath("bot", "broken"))

	messages, files := sessionContent("bot", "broken")
	assert.Zero(t, messages)
	assert.Nil(t, files)
}

func TestTaskRunsSkipsDirectoriesAndOtherFiles(t *testing.T) {
	setupStore(t)
	_, run := taskWithData(t, "be-nice")
	jobs := filepath.Dir(run)
	require.NoError(t, os.MkdirAll(filepath.Join(jobs, "nested.json"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(jobs, "notes.txt"), []byte(`{"task_id":"bot/be-nice"}`), 0o600))

	assert.Equal(t, []string{run}, taskRuns("bot", "be-nice"))
	assert.Equal(t, 1, TaskData("bot", "be-nice").Runs)
}

func TestReleaseTaskMediaRemovalFails(t *testing.T) {
	setupStore(t)
	media, run := taskWithData(t, "be-nice")
	readOnlyDir(t, filepath.Dir(media))

	err := ReleaseTask("bot", "be-nice", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deleting "+media)
	assert.FileExists(t, media)
	assert.FileExists(t, run, "runs are not deleted after the session fails")
}

func TestReleaseTaskRunRemovalFails(t *testing.T) {
	setupStore(t)
	media, run := taskWithData(t, "be-nice")
	readOnlyDir(t, filepath.Dir(run))

	err := ReleaseTask("bot", "be-nice", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deleting run "+run)
	assert.Empty(t, store.FindSessionPath("bot", "be-nice"), "the session went first")
	assert.NoFileExists(t, media)
	assert.FileExists(t, run)
}

func TestReleaseAgentMediaRemovalFails(t *testing.T) {
	setupStore(t)
	media, _ := taskWithData(t, "be-nice")
	readOnlyDir(t, filepath.Dir(media))

	err := ReleaseAgent(config.AgentConfig{Name: "bot"}, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deleting "+media)
	assert.FileExists(t, media)
	assert.DirExists(t, store.AgentDir("bot"), "the data directory stays when media cannot go")
}

func TestReleaseAgentDataRemovalFails(t *testing.T) {
	setupStore(t)
	taskWithData(t, "be-nice")
	dir := filepath.Clean(store.AgentDir("bot"))
	readOnlyDir(t, filepath.Dir(dir))

	err := ReleaseAgent(config.AgentConfig{Name: "bot"}, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deleting agent data "+dir)
	assert.DirExists(t, dir)
}

func TestFindOrphansSessionListError(t *testing.T) {
	setupStore(t)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", store.DataDir())
	failListing(t)

	orphans, err := FindOrphans(&config.Config{Agents: []config.AgentConfig{{Name: "bot"}}})
	require.ErrorIs(t, err, errList)
	assert.Contains(t, err.Error(), `agent "bot"`)
	assert.Nil(t, orphans)
}

func TestReleaseTaskKeepDataRunUpdateFails(t *testing.T) {
	setupStore(t)
	_, run := taskWithData(t, "be-nice")
	readOnlyDir(t, filepath.Dir(run))

	err := ReleaseTask("bot", "be-nice", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "updating run "+run)
}

func TestReleaseTaskKeepDataArchiveFails(t *testing.T) {
	setupStore(t)
	_, run := taskWithData(t, "be-nice")
	readOnlyDir(t, filepath.Dir(store.FindSessionPath("bot", "be-nice")))

	require.Error(t, ReleaseTask("bot", "be-nice", false))
	assert.Equal(t, []string{run}, taskRuns("bot", "be-nice"), "runs stay with the task when its session cannot move")
}
