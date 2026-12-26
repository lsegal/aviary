package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var orderedTestTime = time.Date(2026, 11, 30, 17, 31, 15, 667000000, time.UTC)

// logOrdered logs one record through an ordered text handler wrapped by
// setup and returns the line.
func logOrdered(t *testing.T, setup func(*slog.Logger) *slog.Logger, level slog.Level, msg string, args ...any) string {
	t.Helper()
	var buf bytes.Buffer
	l := slog.New(NewOrderedTextHandler(&buf, slog.LevelDebug))
	if setup != nil {
		l = setup(l)
	}
	r := slog.NewRecord(orderedTestTime, level, msg, 0)
	r.Add(args...)
	require.NoError(t, l.Handler().Handle(context.Background(), r))
	return buf.String()
}

func TestOrderedTextHandlerOrder(t *testing.T) {
	const ts = "time=2026-11-30T17:31:15.667Z"
	tests := []struct {
		name  string
		setup func(*slog.Logger) *slog.Logger
		msg   string
		args  []any
		want  string
	}{
		{
			name: "component and tool",
			msg:  "mcp: tool call",
			args: []any{"component", "mcp", "source", "http", "tool", "server_version_check", "arguments", "{}"},
			want: ts + ` level=INFO component=mcp tool=server_version_check msg="mcp: tool call" source=http arguments={}` + "\n",
		},
		{
			name: "component only",
			msg:  "started",
			args: []any{"a", 1, "component", "server", "b", 2},
			want: ts + " level=INFO component=server msg=started a=1 b=2\n",
		},
		{
			name: "tool only",
			msg:  "call",
			args: []any{"a", 1, "tool", "x"},
			want: ts + " level=INFO tool=x msg=call a=1\n",
		},
		{
			name: "neither",
			msg:  "hello",
			args: []any{"b", 2, "a", 1},
			want: ts + " level=INFO msg=hello b=2 a=1\n",
		},
		{
			name: "no attrs",
			msg:  "",
			want: ts + ` level=INFO msg=""` + "\n",
		},
		{
			name:  "component from With",
			setup: func(l *slog.Logger) *slog.Logger { return l.With("x", "y", "component", "mcp") },
			msg:   "call",
			args:  []any{"tool", "t", "z", 1},
			want:  ts + " level=INFO component=mcp tool=t msg=call x=y z=1\n",
		},
		{
			name:  "groups keep prefixes and are not priority",
			setup: func(l *slog.Logger) *slog.Logger { return l.With("component", "c").WithGroup("g").With("a", 1) },
			msg:   "m",
			args:  []any{"tool", "nested", slog.Group("h", "b", 2)},
			want:  ts + " level=INFO component=c msg=m g.a=1 g.tool=nested g.h.b=2\n",
		},
		{
			name:  "empty group is omitted",
			setup: func(l *slog.Logger) *slog.Logger { return l.WithGroup("g") },
			msg:   "m",
			want:  ts + " level=INFO msg=m\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, logOrdered(t, tt.setup, slog.LevelInfo, tt.msg, tt.args...))
		})
	}
}

func TestOrderedTextHandlerMatchesSlogQuoting(t *testing.T) {
	// Without priority keys the order matches slog.TextHandler's, so the
	// whole line must be byte-identical.
	args := []any{
		"space", "a b", "quote", `say "hi"`, "eq", "k=v", "nl", "line1\nline2",
		"empty", "", "err", errors.New("boom: x"), "dur", 1500 * time.Millisecond,
		"bad key", "v", slog.Group("grp", "inner", "x y"),
	}
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelWarn, slog.LevelError + 2} {
		var want bytes.Buffer
		r := slog.NewRecord(orderedTestTime, level, `msg with "quotes" and = sign`, 0)
		r.Add(args...)
		require.NoError(t, slog.NewTextHandler(&want, nil).Handle(context.Background(), r))

		got := logOrdered(t, nil, level, `msg with "quotes" and = sign`, args...)
		assert.Equal(t, want.String(), got)
	}

	// Priority values are quoted the same way.
	got := logOrdered(t, nil, slog.LevelInfo, "m", "component", "a b", "tool", "")
	assert.Equal(t, `time=2026-11-30T17:31:15.667Z level=INFO component="a b" tool="" msg=m`+"\n", got)
}

func TestOrderedTextHandlerLevel(t *testing.T) {
	h := NewOrderedTextHandler(&bytes.Buffer{}, slog.LevelWarn)
	assert.False(t, h.Enabled(context.Background(), slog.LevelInfo))
	assert.True(t, h.Enabled(context.Background(), slog.LevelWarn))
	assert.True(t, NewOrderedTextHandler(&bytes.Buffer{}, nil).Enabled(context.Background(), slog.LevelInfo))
	assert.False(t, NewOrderedTextHandler(&bytes.Buffer{}, nil).Enabled(context.Background(), slog.LevelDebug))
}

func TestOrderedJSONHandler(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(NewOrderedJSONHandler(&buf, slog.LevelDebug)).With("component", "mcp").WithGroup("g")
	r := slog.NewRecord(orderedTestTime, slog.LevelWarn, "say \"hi\"\n", 0)
	r.Add("tool", "t", "n", 1)
	require.NoError(t, l.Handler().Handle(context.Background(), r))
	assert.Equal(t, `{"time":"2026-11-30T17:31:15.667Z","level":"WARN","component":"mcp","msg":"say \"hi\"\n","g":{"tool":"t","n":1}}`+"\n", buf.String())

	buf.Reset()
	l = slog.New(NewOrderedJSONHandler(&buf, slog.LevelDebug))
	l.Info("hello", "tool", "x", "a", "b c", "component", "srv")
	line := buf.String()
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(line), &got))
	assert.Equal(t, "hello", got["msg"])
	assert.Equal(t, "INFO", got["level"])
	assert.True(t, strings.HasSuffix(line, `"level":"INFO","component":"srv","tool":"x","msg":"hello","a":"b c"}`+"\n"), line)

	buf.Reset()
	l.Info("")
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.True(t, strings.HasSuffix(buf.String(), `"level":"INFO","msg":""}`+"\n"), buf.String())
}

func TestOrderedHandlerNoOpWithAttrsAndWithGroup(t *testing.T) {
	for _, h := range []slog.Handler{
		NewOrderedTextHandler(&bytes.Buffer{}, nil),
		NewOrderedJSONHandler(&bytes.Buffer{}, nil),
	} {
		assert.Same(t, h, h.WithAttrs(nil))
		assert.Same(t, h, h.WithAttrs([]slog.Attr{}))
		assert.Same(t, h, h.WithGroup(""))
	}

	var buf bytes.Buffer
	h := NewOrderedTextHandler(&buf, nil).WithGroup("g").WithAttrs(nil).WithGroup("")
	r := slog.NewRecord(orderedTestTime, slog.LevelInfo, "m", 0)
	r.Add("k", "v")
	require.NoError(t, h.Handle(context.Background(), r))
	assert.Equal(t, `time=2026-11-30T17:31:15.667Z level=INFO msg=m g.k=v`+"\n", buf.String())
}
