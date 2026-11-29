package mcp

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// slowToolThreshold is how long a tool call may take before it is logged as a
// warning with its name and durations.
var slowToolThreshold = 2 * time.Second

type toolTimingKey struct{}

// toolTiming collects the durations of one tool call: how long it waited on
// the restart gate and how long each step its handler marked took.
type toolTiming struct {
	mu       sync.Mutex
	gateWait time.Duration
	steps    []toolTimingStep
}

type toolTimingStep struct {
	name string
	took time.Duration
}

func timingFrom(ctx context.Context) *toolTiming {
	t, _ := ctx.Value(toolTimingKey{}).(*toolTiming)
	return t
}

// toolStep starts timing the named step of the tool call in ctx; calling the
// returned func ends it. It does nothing outside a timed tool call.
func toolStep(ctx context.Context, name string) func() {
	t := timingFrom(ctx)
	if t == nil {
		return func() { // not a timed tool call, so there is no step to end
		}
	}
	start := time.Now()
	return func() {
		took := time.Since(start)
		t.mu.Lock()
		t.steps = append(t.steps, toolTimingStep{name: name, took: took})
		t.mu.Unlock()
	}
}

// recordGateWait records how long the tool call in ctx waited to be admitted
// by the restart gate.
func recordGateWait(ctx context.Context, d time.Duration) {
	if t := timingFrom(ctx); t != nil {
		t.mu.Lock()
		t.gateWait += d
		t.mu.Unlock()
	}
}

// timedTool times each call of the named tool. Every call logs its total
// duration, restart-gate wait, and marked steps at debug level; a call that
// takes slowToolThreshold or longer logs them as a warning.
func timedTool[Args any](
	name string,
	handler func(context.Context, *sdkmcp.CallToolRequest, Args) (*sdkmcp.CallToolResult, struct{}, error),
) func(context.Context, *sdkmcp.CallToolRequest, Args) (*sdkmcp.CallToolResult, struct{}, error) {
	return func(ctx context.Context, req *sdkmcp.CallToolRequest, args Args) (*sdkmcp.CallToolResult, struct{}, error) {
		t := &toolTiming{}
		start := time.Now()
		res, out, err := handler(context.WithValue(ctx, toolTimingKey{}, t), req, args)
		logToolTiming(ctx, name, time.Since(start), t, err)
		return res, out, err
	}
}

func logToolTiming(ctx context.Context, name string, total time.Duration, t *toolTiming, err error) {
	t.mu.Lock()
	gateWait := t.gateWait
	var steps strings.Builder
	for i, s := range t.steps {
		if i > 0 {
			steps.WriteString(" ")
		}
		steps.WriteString(s.name)
		steps.WriteString("=")
		steps.WriteString(s.took.Round(time.Microsecond).String())
	}
	t.mu.Unlock()

	level := slog.LevelDebug
	msg := "mcp: tool timing"
	if total >= slowToolThreshold {
		level = slog.LevelWarn
		msg = "mcp: slow tool call"
	}
	attrs := []any{
		"component", "mcp",
		"tool", name,
		"duration", total.Round(time.Microsecond).String(),
		"gate_wait", gateWait.Round(time.Microsecond).String(),
		"handler", (total - gateWait).Round(time.Microsecond).String(),
	}
	if steps.Len() > 0 {
		attrs = append(attrs, "steps", steps.String())
	}
	if err != nil {
		attrs = append(attrs, "err", err)
	}
	slog.Log(ctx, level, msg, attrs...)
}
