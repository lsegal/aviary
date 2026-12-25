package process

import (
	"context"
	"errors"
	"os"
	"testing"
)

// Canceling the shutdown context before any signal arrives ends the watcher
// without running prepare.
func TestWatchShutdownReturnsWhenCanceledBeforeSignal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	prepared := false
	watchShutdown(ctx, make(chan os.Signal), func() { prepared = true }, cancel)
	if prepared {
		t.Fatal("prepare ran without a shutdown signal")
	}
}

func TestShutdownContextStopCancelsContext(t *testing.T) {
	ctx, stop := ShutdownContext(nil)
	stop()
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("context error = %v, want %v", err, context.Canceled)
	}
}
