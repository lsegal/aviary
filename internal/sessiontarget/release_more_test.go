package sessiontarget

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func TestMediaFile(t *testing.T) {
	setupStore(t)
	saved := filepath.Join(store.IncomingMediaDir("slack"), "pic.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(saved), 0o700))
	require.NoError(t, os.WriteFile(saved, []byte("png"), 0o600))
	outside := filepath.Join(t.TempDir(), "elsewhere.png")
	require.NoError(t, os.WriteFile(outside, []byte("png"), 0o600))

	assert.Equal(t, filepath.Clean(saved), mediaFile("  "+saved+"  "), "surrounding space is trimmed")
	if runtime.GOOS != "windows" {
		fileURL := (&url.URL{Scheme: "file", Path: saved}).String()
		assert.Equal(t, filepath.Clean(saved), mediaFile(fileURL), "a file URL names the saved file")
	}
	assert.Empty(t, mediaFile("pic.png"), "a relative path is not a saved file")
	assert.Empty(t, mediaFile("data:image/png;base64,AA=="), "inline data owns no file")
	assert.Empty(t, mediaFile(outside), "files outside the media directory are left alone")
	assert.Empty(t, mediaFile(store.MediaDir()), "the media directory itself is not a file")
	assert.Empty(t, mediaFile(filepath.Dir(saved)), "a directory under media is not a file")
	assert.Empty(t, mediaFile(filepath.Join(filepath.Dir(saved), "missing.png")), "a missing file is skipped")
}

func TestSessionContentSkipsUntypedLinesAndMissingSessions(t *testing.T) {
	setupStore(t)
	messages, files := sessionContent("bot", "nope")
	assert.Zero(t, messages)
	assert.Nil(t, files)

	sess, err := agent.NewSessionManager().GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	require.NoError(t, agent.AppendMessageToSession("bot", sess.ID, domain.MessageRoleUser, "hi"))
	// A line without a role, such as session metadata, is not a message.
	f, err := os.OpenFile(store.FindSessionPath("bot", sess.ID), os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString("{\"content\":\"no role\"}\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	messages, files = sessionContent("bot", sess.ID)
	assert.Equal(t, 1, messages)
	assert.Empty(t, files)
}

func TestTaskDataIgnoresNonTaskSessions(t *testing.T) {
	setupStore(t)
	// A regular chat that happens to share the task's name is not its session.
	_, err := agent.NewSessionManager().GetOrCreateNamed("bot", "standup")
	require.NoError(t, err)

	assert.Nil(t, taskSession("bot", "standup"))
	assert.Nil(t, taskSession("bot", "  "))
	assert.Equal(t, DataCounts{}, TaskData("bot", "standup"))

	require.NoError(t, ReleaseTask("bot", "standup", true))
	assert.NotEmpty(t, store.FindSessionPath("bot", "standup"), "the chat is not deleted")
}

func TestChannelDataOutOfRange(t *testing.T) {
	setupStore(t)
	a := config.AgentConfig{Name: "bot", Channels: []config.ChannelConfig{{Type: "slack", ID: "ws"}}}
	counts, err := ChannelData(a, 3)
	require.Error(t, err)
	assert.Equal(t, DataCounts{}, counts)
}

func TestReleaseAgentRemovesSeparateTasksDir(t *testing.T) {
	setupStore(t)
	base := t.TempDir()
	t.Setenv("AVIARY_CONFIG_BASE_DIR", base)
	a := config.AgentConfig{Name: "bot"}
	media, _ := taskWithData(t, "be-nice")
	tasksDir := config.AgentTasksDir(a)
	require.NoError(t, os.MkdirAll(tasksDir, 0o700))
	taskFile := filepath.Join(tasksDir, "be-nice.md")
	require.NoError(t, os.WriteFile(taskFile, []byte("# be-nice\n"), 0o600))

	dirs := agentDataDirs(a)
	require.Len(t, dirs, 2, "task files live outside the data directory")
	assert.Equal(t, filepath.Clean(store.AgentDir("bot")), dirs[0])
	assert.Equal(t, filepath.Dir(filepath.Clean(tasksDir)), dirs[1])

	counts := AgentData(a)
	assert.Equal(t, 1, counts.Sessions)
	assert.Equal(t, 2, counts.Runs)
	assert.GreaterOrEqual(t, counts.Files, 1, "the task file counts")

	require.NoError(t, ReleaseAgent(a, true))
	assert.NoDirExists(t, store.AgentDir("bot"))
	assert.NoDirExists(t, tasksDir)
	assert.NoFileExists(t, media, "attached media is deleted with the agent")
}

func TestFindOrphansNilConfigAndUnloadableTasks(t *testing.T) {
	setupStore(t)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", store.DataDir())
	orphans, err := FindOrphans(nil)
	require.NoError(t, err)
	assert.Nil(t, orphans)

	// An agent whose task files cannot be globbed is skipped rather than
	// reporting every task session as orphaned.
	bad := "bad["
	_, err = agent.EnsureTaskSession(bad, "gone")
	require.NoError(t, err)
	orphans, err = FindOrphans(&config.Config{Agents: []config.AgentConfig{{Name: bad}}})
	require.NoError(t, err)
	assert.Empty(t, orphans)
}

func TestFindOrphansTitleFallsBackToName(t *testing.T) {
	setupStore(t)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", store.DataDir())
	gone, err := agent.NewSessionManager().GetOrCreateNamedTyped("bot", "channel:signal:+1", domain.SessionTypeChannel)
	require.NoError(t, err)

	orphans, err := FindOrphans(&config.Config{Agents: []config.AgentConfig{{Name: "bot"}}})
	require.NoError(t, err)
	require.Len(t, orphans, 1)
	assert.Equal(t, gone.ID, orphans[0].Session)
	want := gone.Title
	if want == "" {
		want = gone.Name
	}
	assert.Equal(t, want, orphans[0].Title)
	assert.NotEmpty(t, orphans[0].Title)
}

func TestReleaseOrphansDeleteData(t *testing.T) {
	setupStore(t)
	sess, err := agent.EnsureTaskSession("bot", "be-nice")
	require.NoError(t, err)
	media := filepath.Join(store.IncomingMediaDir("slack"), "orphan.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(media), 0o700))
	require.NoError(t, os.WriteFile(media, []byte("png"), 0o600))
	require.NoError(t, agent.AppendMediaMessageToSession("bot", sess.ID, domain.MessageRoleUser, "pic", []string{media}))

	require.NoError(t, ReleaseOrphans([]Orphan{{Agent: "bot", Session: sess.ID, Title: "be-nice"}}, true))
	assert.Empty(t, store.FindSessionPath("bot", sess.ID))
	assert.NoFileExists(t, media)
	assert.NotContains(t, sessionTitles(t), "be-nice (archived)", "deleted, not archived")
}

func TestReleaseOrphansErrors(t *testing.T) {
	setupStore(t)
	err := ReleaseOrphans([]Orphan{{Agent: "bot", Session: "missing"}}, true)
	require.Error(t, err, "a session that cannot be loaded stops the release")

	// A hidden session cannot be deleted; the failure names the session and
	// leaves it in place.
	hidden, err := agent.NewSessionManager().GetOrCreateNamedTyped("bot", "hidden", domain.SessionTypeHidden)
	require.NoError(t, err)
	err = ReleaseOrphans([]Orphan{{Agent: "bot", Session: hidden.ID, Title: "hidden"}}, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `agent "bot" session "`+hidden.ID+`"`)
	assert.NotEmpty(t, store.FindSessionPath("bot", hidden.ID))
}
