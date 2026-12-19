package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/logging"
)

// A process keeping its logs in memory, as `aviary watch` does, serves its
// log history and live appends from there.
func TestLogsFromMemory(t *testing.T) {
	logging.Shutdown()
	t.Cleanup(logging.Shutdown)
	assert.NoError(t, logging.InitMemory())
	slog.Info("memory-line-1")
	slog.Info("memory-line-2")

	entries, hasMore, err := readHistoricalLogEntries(-1, 1)
	assert.NoError(t, err)
	assert.True(t, hasMore)
	if assert.Len(t, entries, 1) && assert.NotNil(t, entries[0].Offset) {
		assert.Equal(t, "memory-line-2", entries[0].Message)
		// Paging from the entry's offset reaches the line before it.
		slog.Info("memory-line-2b")
		older, _, err := readHistoricalLogEntries(*entries[0].Offset, 1)
		assert.NoError(t, err)
		if assert.Len(t, older, 1) {
			assert.Equal(t, "memory-line-1", older[0].Message)
		}
	}

	_, offset, _ := readLogAppends(-1)
	slog.Info("memory-line-3")
	chunk, next, reset := readLogAppends(offset)
	assert.False(t, reset)
	assert.Equal(t, 1, strings.Count(string(chunk), "\n"))
	assert.Contains(t, string(chunk), "memory-line-3")

	chunk, _, _ = readLogAppends(next)
	assert.Empty(t, chunk)

	// An offset past the end means the log started over.
	_, _, reset = readLogAppends(next + 1000)
	assert.True(t, reset)
}

// fileLogDir points the log at an empty temp data directory, with logs kept
// in the file rather than in memory, and returns the log file path.
func fileLogDir(t *testing.T) string {
	t.Helper()
	logging.Shutdown()
	t.Cleanup(logging.Shutdown)
	setupServerDataDir(t)
	path := logging.LogFilePath()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	return path
}

func jsonLogLine(msg string) string {
	return fmt.Sprintf(`{"time":"2024-01-01T00:00:00Z","level":"info","msg":%q}`, msg)
}

func appendLog(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, f.Close())
}

// A subscriber that is not ready to receive misses the entry rather than
// blocking the logger; a ready one still gets it.
func TestLogHubDropsEntriesForSlowSubscriber(t *testing.T) {
	hub := newLogHub(10)
	slow := make(chan logEntry)
	ready := make(chan logEntry, 1)
	hub.subs[slow] = struct{}{}
	hub.subs[ready] = struct{}{}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = hub.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "agent: hello", 0))
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Handle blocked on a slow subscriber")
	}

	select {
	case e := <-slow:
		t.Fatalf("slow subscriber got %q", e.Message)
	default:
	}
	if assert.Len(t, ready, 1) {
		assert.Equal(t, "agent: hello", (<-ready).Message)
	}
}

// plainWriter is a ResponseWriter that cannot flush.
type plainWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *plainWriter) Header() http.Header         { return w.header }
func (w *plainWriter) Write(b []byte) (int, error) { return w.body.Write(b) }
func (w *plainWriter) WriteHeader(code int)        { w.code = code }

func TestLogsHandlerRequiresFlusher(t *testing.T) {
	w := &plainWriter{header: http.Header{}}
	logsHandler(w, httptestRequest(context.Background(), "/api/logs"))
	assert.Equal(t, http.StatusInternalServerError, w.code)
	assert.Contains(t, w.body.String(), "streaming not supported")
	assert.NotEqual(t, "text/event-stream", w.header.Get("Content-Type"))
}

func httptestRequest(ctx context.Context, target string) *http.Request {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost"+target, nil)
	return req
}

// flushRecorder is a flushing ResponseWriter that records the body.
type flushRecorder struct {
	plainWriter
	flushes int
}

func (w *flushRecorder) Flush() { w.flushes++ }

// The tail parameter falls back to 200 when unparseable and is clamped to
// [0, 1000].
func TestLogsHandlerTailClamps(t *testing.T) {
	path := fileLogDir(t)
	var sb strings.Builder
	for i := 1; i <= 1001; i++ {
		sb.WriteString(jsonLogLine(fmt.Sprintf("line-%d", i)) + "\n")
	}
	require.NoError(t, os.WriteFile(path, []byte(sb.String()), 0o600))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // send the initial entries, then return

	for _, tc := range []struct {
		query string
		want  int
	}{
		{"", 200},
		{"?tail=abc", 200},
		{"?tail=-5", 0},
		{"?tail=5000", 1000},
		{"?tail=3", 3},
	} {
		t.Run(tc.query, func(t *testing.T) {
			w := &flushRecorder{plainWriter: plainWriter{header: http.Header{}}}
			logsHandler(w, httptestRequest(ctx, "/api/logs"+tc.query))
			body := w.body.String()
			assert.Equal(t, tc.want, strings.Count(body, "data: "))
			assert.Equal(t, tc.want, w.flushes)
			assert.Equal(t, "text/event-stream", w.header.Get("Content-Type"))
			if tc.want > 0 {
				assert.Contains(t, body, `"msg":"line-1001"`)
				assert.Contains(t, body, fmt.Sprintf(`"msg":"line-%d"`, 1002-tc.want))
				assert.NotContains(t, body, fmt.Sprintf(`"msg":"line-%d"`, 1001-tc.want)+",")
			}
		})
	}
}

// The live stream skips blank lines, holds a partial line until it is
// finished, sees nothing when the log has not grown, and drops a held partial
// line when the log starts over.
func TestLogFollowerPoll(t *testing.T) {
	path := fileLogDir(t)
	appendLog(t, path, jsonLogLine("before")+"\n")

	var f logFollower
	_, f.offset, _ = readLogAppends(-1)
	start := f.offset

	first := jsonLogLine("first")
	appendLog(t, path, first+"\n\n   \n"+`{"msg":"part`)
	entries := f.poll()
	if assert.Len(t, entries, 1) {
		assert.Equal(t, "first", entries[0].Message)
		assert.Equal(t, start, *entries[0].Offset)
	}

	// Nothing new: no entries, the partial line still held.
	assert.Nil(t, f.poll())
	assert.Equal(t, `{"msg":"part`, f.remainder)

	partStart := start + int64(len(first)) + 1 + 1 + 4
	appendLog(t, path, `ial"}`+"\n")
	entries = f.poll()
	if assert.Len(t, entries, 1) {
		assert.Equal(t, "partial", entries[0].Message)
		assert.Equal(t, partStart, *entries[0].Offset)
	}
	assert.Empty(t, f.remainder)

	// The log starts over shorter than before: the held line is stale.
	appendLog(t, path, `{"msg":"stale`)
	assert.Nil(t, f.poll())
	assert.Equal(t, `{"msg":"stale`, f.remainder)
	require.NoError(t, os.WriteFile(path, []byte(jsonLogLine("fresh")+"\n"), 0o600))
	entries = f.poll()
	if assert.Len(t, entries, 1) {
		assert.Equal(t, "fresh", entries[0].Message)
		assert.Equal(t, int64(0), *entries[0].Offset)
	}
	assert.Empty(t, f.remainder)
}

func TestReadLogAppendsFromFile(t *testing.T) {
	path := fileLogDir(t)

	// No log file yet: nothing to read, and the offset stays usable.
	chunk, next, reset := readLogAppends(-1)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(0), next)
	assert.False(t, reset)
	chunk, next, reset = readLogAppends(7)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(7), next)
	assert.False(t, reset)

	appendLog(t, path, "one\n")
	_, end, _ := readLogAppends(-1)
	assert.Equal(t, int64(4), end)

	// Unchanged size: nothing new.
	chunk, next, reset = readLogAppends(end)
	assert.Nil(t, chunk)
	assert.Equal(t, end, next)
	assert.False(t, reset)

	appendLog(t, path, "two\n")
	chunk, next, reset = readLogAppends(end)
	assert.Equal(t, "two\n", string(chunk))
	assert.Equal(t, int64(8), next)
	assert.False(t, reset)

	// The log was truncated below the offset: read it from the start.
	require.NoError(t, os.WriteFile(path, []byte("x\n"), 0o600))
	chunk, next, reset = readLogAppends(next)
	assert.Equal(t, "x\n", string(chunk))
	assert.Equal(t, int64(2), next)
	assert.True(t, reset)

	// Truncated to empty: reset, with nothing to read.
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	chunk, next, reset = readLogAppends(2)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(0), next)
	assert.True(t, reset)
}

// failingFile is a log file whose Stat, Seek, or Read can fail.
type failingFile struct {
	*os.File
	statErr, seekErr, readErr error
}

func (f *failingFile) Stat() (os.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	return f.File.Stat()
}

func (f *failingFile) Seek(offset int64, whence int) (int64, error) {
	if f.seekErr != nil {
		return 0, f.seekErr
	}
	return f.File.Seek(offset, whence)
}

func (f *failingFile) Read(p []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	return f.File.Read(p)
}

func openFailingFile(t *testing.T, content string) *failingFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), "aviary.log")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	f, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return &failingFile{File: f}
}

func TestReadFileAppendsErrors(t *testing.T) {
	boom := errors.New("boom")

	f := openFailingFile(t, "abc\n")
	f.statErr = boom
	chunk, next, reset := readFileAppends(f, 2)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(2), next)
	assert.False(t, reset)
	_, next, _ = readFileAppends(f, -1)
	assert.Equal(t, int64(0), next)

	f = openFailingFile(t, "abc\n")
	f.seekErr = boom
	chunk, next, reset = readFileAppends(f, 1)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(1), next)
	assert.False(t, reset)
	// A failed read after a reset still reports the reset.
	chunk, next, reset = readFileAppends(f, 10)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(0), next)
	assert.True(t, reset)

	f = openFailingFile(t, "abc\n")
	f.readErr = boom
	chunk, next, reset = readFileAppends(f, 1)
	assert.Nil(t, chunk)
	assert.Equal(t, int64(1), next)
	assert.False(t, reset)
}

// Blank lines inside the history are skipped, and entries are numbered
// without gaps.
func TestReadHistoricalLogEntriesSkipsBlankLines(t *testing.T) {
	path := fileLogDir(t)
	content := jsonLogLine("a") + "\n\n  \n" + jsonLogLine("b") + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	entries, hasMore, err := readHistoricalLogEntries(-1, 10)
	require.NoError(t, err)
	assert.False(t, hasMore)
	if assert.Len(t, entries, 2) {
		assert.Equal(t, "a", entries[0].Message)
		assert.Equal(t, int64(1), entries[0].Seq)
		assert.Equal(t, int64(0), *entries[0].Offset)
		assert.Equal(t, "b", entries[1].Message)
		assert.Equal(t, int64(2), entries[1].Seq)
		assert.Equal(t, int64(strings.Index(content, jsonLogLine("b"))), *entries[1].Offset)
	}
}

func TestReadLogLinesBeforeEdges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.log")
	require.NoError(t, os.WriteFile(path, []byte("a\nb\n"), 0o600))

	// A zero limit reads nothing, without even opening the file.
	lines, hasMore, err := readLogLinesBefore(filepath.Join(t.TempDir(), "missing.log"), -1, 0)
	assert.NoError(t, err)
	assert.Nil(t, lines)
	assert.False(t, hasMore)

	_, _, err = readLogLinesBefore(filepath.Join(t.TempDir(), "missing.log"), -1, 5)
	assert.ErrorIs(t, err, os.ErrNotExist)

	f := openFailingFile(t, "a\nb\n")
	f.statErr = errors.New("stat failed")
	_, _, err = readFileLinesBefore(f, -1, 5)
	assert.EqualError(t, err, "stat failed")

	lines, hasMore, err = readLogLinesBefore(path, -1, 5)
	assert.NoError(t, err)
	assert.False(t, hasMore)
	assert.Len(t, lines, 2)
}

// errReaderAt fails every read.
type errReaderAt struct{ err error }

func (r errReaderAt) ReadAt([]byte, int64) (int, error) { return 0, r.err }

func TestReadLinesBeforeReadError(t *testing.T) {
	boom := errors.New("boom")
	lines, hasMore, err := readLinesBefore(errReaderAt{boom}, 0, 10, -1, 5)
	assert.ErrorIs(t, err, boom)
	assert.Nil(t, lines)
	assert.False(t, hasMore)

	// io.EOF from a short final read is not an error.
	lines, _, err = readLinesBefore(errReaderAt{io.EOF}, 0, 3, -1, 5)
	assert.NoError(t, err)
	assert.Len(t, lines, 1)
}

func TestReadLinesBeforeOnlyBlankLines(t *testing.T) {
	data := []byte("\n  \n\t\n")
	lines, hasMore, err := readLinesBefore(bytes.NewReader(data), 0, int64(len(data)), -1, 5)
	assert.NoError(t, err)
	assert.Nil(t, lines)
	assert.False(t, hasMore)
}
