package mcp

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestTimedToolWarnsOnSlowCall(t *testing.T) {
	buf := captureLogs(t)
	prev := slowToolThreshold
	slowToolThreshold = 20 * time.Millisecond
	t.Cleanup(func() { slowToolThreshold = prev })

	handler := timedTool("slow_tool", restartGated(func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, struct{}, error) {
		done := toolStep(ctx, "work")
		time.Sleep(30 * time.Millisecond)
		done()
		return text("ok")
	}))
	if _, _, err := handler(context.Background(), nil, struct{}{}); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{"level=WARN", "mcp: slow tool call", "tool=slow_tool", "duration=", "gate_wait=", "handler=", `steps="work=`} {
		if !strings.Contains(got, want) {
			t.Fatalf("slow call log missing %q: %s", want, got)
		}
	}
}

func TestTimedToolLogsFastCallAtDebug(t *testing.T) {
	buf := captureLogs(t)
	handler := timedTool("fast_tool", func(context.Context, *sdkmcp.CallToolRequest, struct{}) (*sdkmcp.CallToolResult, struct{}, error) {
		return text("ok")
	})
	if _, _, err := handler(context.Background(), nil, struct{}{}); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, "level=DEBUG") || !strings.Contains(got, "mcp: tool timing") || !strings.Contains(got, "tool=fast_tool") {
		t.Fatalf("expected a debug timing line, got %s", got)
	}
	if strings.Contains(got, "slow tool call") {
		t.Fatalf("fast call logged as slow: %s", got)
	}
}

func TestToolStepOutsideTimedCallIsNoop(t *testing.T) {
	toolStep(context.Background(), "noop")()
	recordGateWait(context.Background(), time.Second)
}
