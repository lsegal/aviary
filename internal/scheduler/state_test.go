package scheduler

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// captureWarnings routes the default logger to a buffer for the test and
// returns a func reading everything logged so far.
func captureWarnings(t *testing.T) func() string {
	t.Helper()
	buf := &lockedBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() string {
		buf.mu.Lock()
		defer buf.mu.Unlock()
		return buf.buf.String()
	}
}

func TestLoadStateStoreMalformedFileLoadsEmpty(t *testing.T) {
	logs := captureWarnings(t)
	path := filepath.Join(t.TempDir(), "schedules.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	s := loadStateStore(path)

	assert.Equal(t, path, s.path)
	assert.Empty(t, s.tasks)
	assert.NotNil(t, s.tasks)
	assert.Contains(t, logs(), "scheduler: reading schedule state")
}

func TestLoadStateStoreMissingFileIsSilent(t *testing.T) {
	logs := captureWarnings(t)

	s := loadStateStore(filepath.Join(t.TempDir(), "missing.json"))

	assert.Empty(t, s.tasks)
	assert.NotContains(t, logs(), "reading schedule state")
}

func TestStateStoreUpdateLogsWriteFailure(t *testing.T) {
	logs := captureWarnings(t)
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	// A path under a regular file can never be created.
	s := loadStateStore(filepath.Join(file, "schedules.json"))

	s.update("task", func(st *taskState) { st.addRun(domain.TaskRun{JobID: "job-1"}) })

	assert.Contains(t, logs(), "scheduler: saving schedule state")
	// The in-memory state still reflects the update.
	got := s.get("task")
	require.Len(t, got.History, 1)
	assert.Equal(t, "job-1", got.History[0].JobID)
}

func TestSummarizeTruncatesLongLine(t *testing.T) {
	long := strings.Repeat("é", 250)

	got := summarize("\n  \n" + long + "\nsecond line")

	assert.Equal(t, 200, utf8.RuneCountInString(got))
	assert.True(t, strings.HasSuffix(got, "…"))
	assert.Equal(t, strings.Repeat("é", 199)+"…", got)
}

func TestSummarizeKeepsLineAtLimit(t *testing.T) {
	line := strings.Repeat("a", 200)

	assert.Equal(t, line, summarize(line+"\nmore"))
	assert.Empty(t, summarize("\n \n"))
}

func TestStateStoreRenameMovesHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schedules.json")
	s := loadStateStore(path)
	fire := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	s.update("bot/hello", func(st *taskState) {
		st.LastFire = fire
		st.addRun(domain.TaskRun{JobID: "job_1"})
	})

	s.rename("bot/hello", "bot/greet")
	s.rename("bot/missing", "bot/other")

	assert.Empty(t, s.get("bot/hello").History)
	got := s.get("bot/greet")
	assert.Equal(t, fire, got.LastFire, "the schedule anchor moves too")
	require.Len(t, got.History, 1)
	assert.Equal(t, "job_1", got.History[0].JobID)
	assert.NotContains(t, s.tasks, "bot/other")
	reloaded := loadStateStore(path)
	assert.Len(t, reloaded.get("bot/greet").History, 1, "the rename is saved")
}

func TestRenameTaskStateWithoutScheduler(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	loadStateStore(scheduleStatePath()).update("bot/hello", func(st *taskState) {
		st.addRun(domain.TaskRun{JobID: "job_1"})
	})

	RenameTaskState("bot/hello", "bot/greet")

	reloaded := loadStateStore(scheduleStatePath())
	assert.Empty(t, reloaded.get("bot/hello").History)
	assert.Len(t, reloaded.get("bot/greet").History, 1)
}
