package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/server"
	"github.com/lsegal/aviary/internal/store"
)

// fakeWatchServer returns the next of the shared results from each
// ListenAndServe, counting the calls.
type fakeWatchServer struct {
	results *[]error
	calls   *int
}

func (f *fakeWatchServer) ListenAndServe(context.Context) error {
	*f.calls++
	err := (*f.results)[0]
	*f.results = (*f.results)[1:]
	return err
}

// setNewWatchServer makes serveWatch's restarts build servers returning
// results, recording the token each was built with.
func setNewWatchServer(t *testing.T, calls *int, toks *[]string, results ...error) {
	t.Helper()
	old := newWatchServer
	t.Cleanup(func() { newWatchServer = old })
	newWatchServer = func(cfg *config.Config, tok string) watchServer {
		if cfg == nil {
			t.Error("restart built a server without a config")
		}
		*toks = append(*toks, tok)
		return &fakeWatchServer{results: &results, calls: calls}
	}
}

func writeServeWatchConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServeWatch(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name string
		// first is what the session's first server returns; restarted is
		// what each restarted server returns.
		first      error
		restarted  []error
		config     string
		storedTok  string
		wantError  string
		wantCalls  int
		wantTokens []string
	}{
		{name: "server error", first: boom, config: "{}\n", wantError: "boom", wantCalls: 1},
		{name: "clean stop", first: nil, config: "{}\n", wantCalls: 1},
		{name: "unreadable config on restart", first: server.ErrRestartRequired, config: "agents: [\n", wantError: "reloading the watch session config", wantCalls: 1},
		{
			name: "restart keeps the token", first: server.ErrRestartRequired, restarted: []error{nil}, config: "{}\n",
			wantCalls: 2, wantTokens: []string{"start"},
		},
		{
			name: "restart follows a rotated token", first: server.ErrRestartRequired, restarted: []error{server.ErrRestartRequired, boom}, config: "{}\n",
			storedTok: "rotated", wantError: "boom", wantCalls: 3, wantTokens: []string{"rotated", "rotated"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			store.SetDataDir(dir)
			t.Cleanup(func() { store.SetDataDir(dataDir) })
			if tt.storedTok != "" {
				if err := os.WriteFile(filepath.Join(dir, "token"), []byte(tt.storedTok+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			var toks []string
			setNewWatchServer(t, &calls, &toks, tt.restarted...)
			firstResults := []error{tt.first}
			first := &fakeWatchServer{results: &firstResults, calls: &calls}
			err := serveWatch(context.Background(), first, "start", writeServeWatchConfig(t, tt.config))
			if tt.wantError == "" && err != nil || tt.wantError != "" && (err == nil || !strings.Contains(err.Error(), tt.wantError)) {
				t.Fatalf("error = %v, want %q", err, tt.wantError)
			}
			if calls != tt.wantCalls {
				t.Errorf("ListenAndServe calls = %d, want %d", calls, tt.wantCalls)
			}
			if strings.Join(toks, ",") != strings.Join(tt.wantTokens, ",") {
				t.Errorf("restart tokens = %v, want %v", toks, tt.wantTokens)
			}
		})
	}
}

func TestServeWatchStopsWhenContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	var toks []string
	setNewWatchServer(t, &calls, &toks)
	firstResults := []error{server.ErrRestartRequired}
	first := &fakeWatchServer{results: &firstResults, calls: &calls}
	if err := serveWatch(ctx, first, "start", writeServeWatchConfig(t, "{}\n")); err != nil {
		t.Fatalf("error = %v, want nil after the context ends", err)
	}
	if calls != 1 || len(toks) != 0 {
		t.Errorf("calls = %d, restarts = %v; want one call and no restart", calls, toks)
	}
}

func TestWatchAgentRefusesANonRepeatableModelFlag(t *testing.T) {
	flags := pflag.NewFlagSet("watch", pflag.ContinueOnError)
	flags.String("agent", "", "")
	flags.String("model", "", "")
	if _, err := watchAgent(flags, &bytes.Buffer{}); err == nil || err.Error() != "--model is not a repeatable flag" {
		t.Fatalf("error = %v, want the non-repeatable --model error", err)
	}
}

func TestRunWatchSessionWarnsWhenLoggingFails(t *testing.T) {
	old := watchInitLogging
	t.Cleanup(func() { watchInitLogging = old })
	watchInitLogging = func() error { return errors.New("no logs") }
	session := newServableWatchSession(t)
	if err := os.WriteFile(session.ConfigPath, []byte("agents: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := runWatchSession(context.Background(), &out, session, []string{"o/r"}, false, false)
	if err == nil || !strings.Contains(err.Error(), "loading the watch session config") {
		t.Fatalf("error = %v, want the config load error", err)
	}
	if want := "warning: failed to initialize logging: no logs\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}
