package cmd

import (
	"context"
	"errors"
	"testing"
)

func TestWaitWatchTUIReturnsTheFirstError(t *testing.T) {
	serverErr := errors.New("server stopped")
	tuiErr := errors.New("tui crashed")
	for _, c := range []struct {
		name        string
		serve, tui  error
		serverFirst bool
		want        error
	}{
		{"server stops with an error", serverErr, tuiErr, true, serverErr},
		{"server stops cleanly, TUI fails", nil, tuiErr, true, tuiErr},
		{"TUI quits with an error", serverErr, tuiErr, false, tuiErr},
		{"TUI quits cleanly, server fails", serverErr, nil, false, serverErr},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			served := make(chan error, 1)
			var runTUI func() error
			if c.serverFirst {
				// The server stops; the TUI exits only once it is canceled.
				served <- c.serve
				runTUI = func() error {
					<-ctx.Done()
					return c.tui
				}
			} else {
				// The TUI quits; the server stops only once it is canceled.
				go func() {
					<-ctx.Done()
					served <- c.serve
				}()
				runTUI = func() error { return c.tui }
			}
			if err := waitWatchTUI(cancel, served, runTUI); !errors.Is(err, c.want) {
				t.Fatalf("waitWatchTUI() = %v, want %v", err, c.want)
			}
		})
	}
}
