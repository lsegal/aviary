package cmd

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// waitWatchTUI stops the other side when either the TUI or the server ends
// first, and returns the first error, falling back to the other side's.
func TestWaitWatchTUIReturnsTheFirstError(t *testing.T) {
	serveErr, tuiErr := errors.New("serve failed"), errors.New("tui failed")
	for _, tc := range []struct {
		name        string
		serve, tui  error
		serverFirst bool
		want        error
	}{
		{name: "server fails first", serve: serveErr, tui: tuiErr, serverFirst: true, want: serveErr},
		{name: "server stops cleanly, TUI fails", tui: tuiErr, serverFirst: true, want: tuiErr},
		{name: "server stops cleanly", serverFirst: true},
		{name: "TUI fails first", serve: serveErr, tui: tuiErr, want: tuiErr},
		{name: "TUI quits cleanly, server fails", serve: serveErr, want: serveErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			served := make(chan error, 1)
			if tc.serverFirst {
				served <- tc.serve
			} else {
				go func() { <-ctx.Done(); served <- tc.serve }()
			}
			runTUI := func() error {
				if tc.serverFirst {
					<-ctx.Done()
				}
				return tc.tui
			}

			err := waitWatchTUI(cancel, served, runTUI)
			assert.Equal(t, tc.want, err)
			assert.Error(t, ctx.Err(), "the other side is stopped")
		})
	}
}
