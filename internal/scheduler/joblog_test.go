package scheduler

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func writeJobLogSession(t *testing.T, agentID, sessionID string, lines ...string) string {
	t.Helper()
	path := store.SessionPath(agentID, sessionID)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return path
}

func jobLogMessageLine(t *testing.T, msg domain.Message) string {
	t.Helper()
	data, err := json.Marshal(msg)
	require.NoError(t, err)
	return string(data)
}

func TestJobLogBuilderAddfAndAddBlock(t *testing.T) {
	var b jobLogBuilder
	b.Addf("   ")
	b.Addf("%s", "")
	b.AddBlock(" \n\t ")
	assert.Empty(t, b.lines)
	assert.Equal(t, "", b.String())

	b.Addf("  step %d: %s  ", 1, "start")
	b.AddBlock("\n block\nline \n")
	b.Addf("done")
	assert.Equal(t, []string{"step 1: start", "block\nline", "done"}, b.lines)
	assert.Equal(t, "step 1: start\nblock\nline\ndone", b.String())
}

func TestPrettyLogText(t *testing.T) {
	assert.Equal(t, "", prettyLogText(""))
	assert.Equal(t, "", prettyLogText(" \n "))
	assert.Equal(t, "plain output", prettyLogText("  plain output  "))
	assert.Equal(t, "{not json", prettyLogText("{not json"))
	assert.Equal(t, "{\n  \"a\": 1,\n  \"b\": [\n    true\n  ]\n}", prettyLogText(` {"b":[true],"a":1} `))
	assert.Equal(t, "42", prettyLogText("42"))
}

func TestFormatToolMessageLog(t *testing.T) {
	ts := time.Date(2026, 11, 29, 12, 0, 0, 500, time.UTC)

	t.Run("empty content", func(t *testing.T) {
		assert.Equal(t, "", formatToolMessageLog(domain.Message{Content: "  \n "}))
	})

	t.Run("non-JSON content is returned trimmed", func(t *testing.T) {
		assert.Equal(t, "raw tool text", formatToolMessageLog(domain.Message{Content: " raw tool text \n", Timestamp: ts}))
	})

	t.Run("event with args, result and error", func(t *testing.T) {
		content := `{"name":" file_read ","args":{"path":"a.txt","limit":2},"result":"{\"ok\":true}","error":" boom "}`
		got := formatToolMessageLog(domain.Message{Content: content, Timestamp: ts})
		want := strings.Join([]string{
			"tool [" + ts.Format(time.RFC3339Nano) + "] file_read",
			"args:",
			"{\n  \"limit\": 2,\n  \"path\": \"a.txt\"\n}",
			"result:",
			"{\n  \"ok\": true\n}",
			"error:",
			"boom",
		}, "\n")
		assert.Equal(t, want, got)
	})

	t.Run("event without name, timestamp or details", func(t *testing.T) {
		assert.Equal(t, "tool", formatToolMessageLog(domain.Message{Content: `{"name":"  ","result":"  "}`}))
	})

	t.Run("plain text result is kept as is", func(t *testing.T) {
		got := formatToolMessageLog(domain.Message{Content: `{"name":"echo","result":"hello"}`})
		assert.Equal(t, "tool echo\nresult:\nhello", got)
	})
}

func TestCollectJobSessionToolLogsMissingInputs(t *testing.T) {
	setupSchedulerDataDir(t)

	for _, tc := range []struct{ name, agentID, sessionID string }{
		{"blank agent", " ", "sess"},
		{"blank session", "alpha", ""},
		{"missing session", "alpha", "does-not-exist"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs, err := collectJobSessionToolLogs(tc.agentID, tc.sessionID, time.Time{}, time.Time{})
			require.NoError(t, err)
			assert.Equal(t, "", logs)
		})
	}
}

func TestCollectJobSessionToolLogsFiltersByRoleAndWindow(t *testing.T) {
	setupSchedulerDataDir(t)
	base := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	tool := func(name string, at time.Time) string {
		return jobLogMessageLine(t, domain.Message{
			Role:      domain.MessageRoleTool,
			Content:   `{"name":"` + name + `"}`,
			Timestamp: at,
		})
	}
	writeJobLogSession(t, "alpha", "sess1",
		tool("before", base.Add(-time.Minute)),
		jobLogMessageLine(t, domain.Message{Role: domain.MessageRoleUser, Content: "user text", Timestamp: base.Add(time.Second)}),
		jobLogMessageLine(t, domain.Message{Role: domain.MessageRoleAssistant, Content: `{"name":"assistant"}`, Timestamp: base.Add(time.Second)}),
		"{corrupt json line",
		tool("inside1", base.Add(2*time.Second)),
		jobLogMessageLine(t, domain.Message{Role: domain.MessageRoleTool, Content: "  ", Timestamp: base.Add(3 * time.Second)}),
		tool("inside2", base.Add(4*time.Second)),
		tool("after", base.Add(time.Hour)),
	)

	logs, err := collectJobSessionToolLogs("alpha", "sess1", base, base.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, strings.Join([]string{
		"tool [" + base.Add(2*time.Second).Format(time.RFC3339Nano) + "] inside1",
		"tool [" + base.Add(4*time.Second).Format(time.RFC3339Nano) + "] inside2",
	}, "\n"), logs)

	// Zero bounds keep every tool message.
	logs, err = collectJobSessionToolLogs("alpha", "sess1", time.Time{}, time.Time{})
	require.NoError(t, err)
	for _, name := range []string{"before", "inside1", "inside2", "after"} {
		assert.Contains(t, logs, "] "+name)
	}
	assert.NotContains(t, logs, "assistant")
	assert.NotContains(t, logs, "user text")
}

func TestCollectJobSessionToolLogsUnreadableFile(t *testing.T) {
	setupSchedulerDataDir(t)
	path := store.SessionPath("alpha", "huge")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	f, err := os.Create(path)
	require.NoError(t, err)
	// A single line longer than the JSONL reader's 16 MiB buffer makes the
	// scanner fail, which must surface as an error.
	w := bufio.NewWriter(f)
	chunk := strings.Repeat("x", 1<<20)
	for range 17 {
		_, err = w.WriteString(chunk)
		require.NoError(t, err)
	}
	require.NoError(t, w.Flush())
	require.NoError(t, f.Close())

	logs, err := collectJobSessionToolLogs("alpha", "huge", time.Time{}, time.Time{})
	require.Error(t, err)
	assert.Equal(t, "", logs)
}
