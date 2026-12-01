package logging

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"
)

// PriorityKeys lists the top-level attribute keys written right after time
// and level, ahead of msg, in this order. Keys a record lacks are skipped.
var PriorityKeys = []string{"component", "tool"}

// orderedHandler writes records like slog's text or JSON handler, but puts
// the PriorityKeys attributes between level and msg so the fields that
// identify a line come first: time, level, component, tool, msg, then every
// other attribute in its original order.
//
// Each piece is rendered by slog's own handler, so quoting and escaping are
// byte-identical to slog.TextHandler and slog.JSONHandler.
type orderedHandler struct {
	w      io.Writer
	mu     *sync.Mutex
	level  slog.Leveler
	json   bool
	groups []string
	// attrs holds the WithAttrs attributes, each already nested in the groups
	// that were open when it was added.
	attrs []slog.Attr
}

// NewOrderedTextHandler returns a handler that writes slog.TextHandler lines
// with the PriorityKeys attributes moved ahead of msg.
func NewOrderedTextHandler(w io.Writer, level slog.Leveler) slog.Handler {
	return &orderedHandler{w: w, mu: &sync.Mutex{}, level: level}
}

// NewOrderedJSONHandler returns a handler that writes slog.JSONHandler lines
// with the PriorityKeys attributes moved ahead of msg.
func NewOrderedJSONHandler(w io.Writer, level slog.Leveler) slog.Handler {
	return &orderedHandler{w: w, mu: &sync.Mutex{}, level: level, json: true}
}

func (h *orderedHandler) Enabled(_ context.Context, level slog.Level) bool {
	minLevel := slog.LevelInfo
	if h.level != nil {
		minLevel = h.level.Level()
	}
	return level >= minLevel
}

func (h *orderedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	resolved := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		a.Value = a.Value.Resolve()
		resolved[i] = a
	}
	c := *h
	c.attrs = append(slices.Clip(h.attrs), nest(h.groups, resolved)...)
	return &c
}

func (h *orderedHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.groups = append(slices.Clip(h.groups), name)
	return &c
}

func (h *orderedHandler) Handle(_ context.Context, r slog.Record) error {
	recAttrs := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		recAttrs = append(recAttrs, a)
		return true
	})
	all := append(slices.Clip(h.attrs), nest(h.groups, recAttrs)...)

	var first, rest []slog.Attr
	for _, key := range PriorityKeys {
		for _, a := range all {
			if a.Key == key {
				first = append(first, a)
			}
		}
	}
	for _, a := range all {
		if !slices.Contains(PriorityKeys, a.Key) {
			rest = append(rest, a)
		}
	}

	f := textFormat
	if h.json {
		f = jsonFormat
	}
	line := f.render(r, first, rest)

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.w.Write(line)
	return err
}

// timeZero leaves time out of a rendered piece.
var timeZero time.Time

// nest wraps attrs in the given groups, outermost first.
func nest(groups []string, attrs []slog.Attr) []slog.Attr {
	if len(attrs) == 0 {
		return nil
	}
	for i := len(groups) - 1; i >= 0; i-- {
		attrs = []slog.Attr{{Key: groups[i], Value: slog.GroupValue(attrs...)}}
	}
	return attrs
}

// lineFormat describes how slog's handler for one format frames a record,
// so a line can be cut into pieces and put back together in another order.
type lineFormat struct {
	newHandler func(io.Writer) slog.Handler
	// emptyMsg is what the handler writes after level for an empty msg,
	// including the separator before it.
	emptyMsg string
	// levelInfo is what the handler writes for a record with only an INFO
	// level and no time, up to and including the separator before msg.
	levelInfo string
	sep       string
	end       string
}

var textFormat = lineFormat{
	newHandler: func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) },
	emptyMsg:   ` msg=""`,
	levelInfo:  "level=INFO ",
	sep:        " ",
	end:        "\n",
}

var jsonFormat = lineFormat{
	newHandler: func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) },
	emptyMsg:   `,"msg":""`,
	levelInfo:  `{"level":"INFO",`,
	sep:        ",",
	end:        "}\n",
}

func (f lineFormat) handle(r slog.Record) []byte {
	var buf bytes.Buffer
	_ = f.newHandler(&buf).Handle(context.Background(), r)
	return buf.Bytes()
}

// render writes time and level, then first, then msg, then rest.
func (f lineFormat) render(r slog.Record, first, rest []slog.Attr) []byte {
	head := f.handle(slog.NewRecord(r.Time, r.Level, "", 0))
	head = bytes.TrimSuffix(head, []byte(f.emptyMsg+f.end))

	msg := f.handle(slog.NewRecord(timeZero, slog.LevelInfo, r.Message, 0))
	msg = bytes.TrimSuffix(bytes.TrimPrefix(msg, []byte(f.levelInfo)), []byte(f.end))

	out := head
	if b := f.attrs(first); len(b) > 0 {
		out = append(append(out, f.sep...), b...)
	}
	out = append(append(out, f.sep...), msg...)
	if b := f.attrs(rest); len(b) > 0 {
		out = append(append(out, f.sep...), b...)
	}
	return append(out, f.end...)
}

// attrs renders attrs as the handler would after msg, without the separator
// before them or the line ending, or nil when they render to nothing.
func (f lineFormat) attrs(attrs []slog.Attr) []byte {
	if len(attrs) == 0 {
		return nil
	}
	r := slog.NewRecord(timeZero, slog.LevelInfo, "", 0)
	r.AddAttrs(attrs...)
	b := f.handle(r)
	b = bytes.TrimPrefix(b, []byte(f.levelInfo+f.emptyMsg[len(f.sep):]))
	b = bytes.TrimSuffix(b, []byte(f.end))
	return bytes.TrimPrefix(b, []byte(f.sep))
}
