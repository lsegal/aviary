package cmd

import (
	"errors"
	"testing"
)

func TestWaitWatchTUIReturnsFirstNonNilError(t *testing.T) {
	serveErr := errors.New("serve failed")
	tuiErr := errors.New("tui failed")
	tests := []struct {
		name       string
		serveFirst bool
		serve, tui error
		want       error
	}{
		{name: "tui quits cleanly", tui: nil, serve: nil, want: nil},
		{name: "tui fails", tui: tuiErr, serve: serveErr, want: tuiErr},
		{name: "tui quits, server fails", tui: nil, serve: serveErr, want: serveErr},
		{name: "server stops cleanly", serveFirst: true, serve: nil, tui: nil, want: nil},
		{name: "server fails", serveFirst: true, serve: serveErr, tui: tuiErr, want: serveErr},
		{name: "server stops, tui fails", serveFirst: true, serve: nil, tui: tuiErr, want: tuiErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			served := make(chan error, 1)
			canceled := make(chan struct{})
			cancel := func() {
				close(canceled)
				if !tt.serveFirst {
					served <- tt.serve
				}
			}
			if tt.serveFirst {
				served <- tt.serve
			}
			runTUI := func() error {
				if tt.serveFirst {
					// The TUI keeps running until the server side cancels it.
					<-canceled
				}
				return tt.tui
			}
			if got := waitWatchTUI(cancel, served, runTUI); !errors.Is(got, tt.want) || (tt.want == nil && got != nil) {
				t.Fatalf("waitWatchTUI() = %v, want %v", got, tt.want)
			}
			select {
			case <-canceled:
			default:
				t.Fatal("waitWatchTUI did not cancel the other side")
			}
		})
	}
}
