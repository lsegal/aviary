package projects

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/browser"
	"github.com/lsegal/aviary/internal/projects/core"
)

// retryWait matches the wait before a retry scheduled an hour out, which a
// slow runner may read a few seconds later.
var retryWait = regexp.MustCompile(`; retrying in (1h0m0s|59m\d+s)$`)

// TestManagerToolsReportTheEngineStartError checks that, with projects
// watched but an engine that cannot start because gh has no signed-in user,
// the tools that need an engine report that failure and the retry wait
// instead of claiming no projects are watched, and that further project
// changes do not push the retry out (issue #2051).
func TestManagerToolsReportTheEngineStartError(t *testing.T) {
	initial := loginRetryInitial
	loginRetryInitial = time.Hour
	t.Cleanup(func() { loginRetryInitial = initial })
	previous := startBrowserDriver
	t.Cleanup(func() { startBrowserDriver = previous })
	startBrowserDriver = func(context.Context, browser.Config) (*browser.Browser, error) {
		t.Error("the engine launched a browser")
		return nil, errors.New("no browser in tests")
	}
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Shutdown)
	m.agents = ownedBy(config.ProjectsConfig{})
	// gh exits 4 when it is not signed in.
	m.ghRunCommand = func(context.Context, ...string) ([]byte, error) {
		return []byte("To get started with GitHub CLI, please run:  gh auth login\n"), errors.New("exit status 4")
	}

	// With nothing watched the tools still say so.
	if _, err := m.Refresh(""); !errors.Is(err, ErrNotWatching) {
		t.Fatalf("Refresh without projects = %v, want ErrNotWatching", err)
	}

	watch := func(target string) {
		t.Helper()
		err := m.AddWatch(Watch{Targets: []string{target}, Agent: "coder", Settings: config.ProjectsConfig{Delivery: DeliveryPoll}})
		if !errors.Is(err, errLoginLookup) {
			t.Fatalf("AddWatch(%s) = %v, want the login lookup failure", target, err)
		}
	}
	watch("o/a")
	m.mu.Lock()
	retryAt, nextDelay := m.loginRetryAt, m.loginRetryDelay
	m.mu.Unlock()
	watch("o/b")
	watch("o/c")
	m.mu.Lock()
	if !m.loginRetryAt.Equal(retryAt) || m.loginRetryDelay != nextDelay {
		t.Errorf("project changes moved the retry: at %v→%v, next delay %v→%v", retryAt, m.loginRetryAt, nextDelay, m.loginRetryDelay)
	}
	m.mu.Unlock()

	calls := map[string]func() error{
		"Refresh":   func() error { _, err := m.Refresh("o/a"); return err },
		"CloneList": func() error { _, err := m.CloneList(t.Context()); return err },
		"QueueCandidates": func() error {
			_, err := m.QueueCandidates(t.Context(), "o/a", "", "gh-fix")
			return err
		},
		"QueueJobs": func() error {
			_, err := m.QueueJobs(t.Context(), "o/a", "", "gh-fix", []int{1}, nil)
			return err
		},
		"JobAction": func() error { _, err := m.JobAction(t.Context(), "retry", "o/a", 1); return err },
		"IssueCreate": func() error {
			_, err := m.IssueCreate(t.Context(), core.IssueCreate{Repository: "o/a", Text: "x"})
			return err
		},
	}
	for name, call := range calls {
		err := call()
		if errors.Is(err, ErrNotWatching) || !errors.Is(err, ErrEngineNotRunning) {
			t.Errorf("%s = %v, want ErrEngineNotRunning", name, err)
			continue
		}
		if !strings.Contains(err.Error(), "gh auth login") || !retryWait.MatchString(err.Error()) {
			t.Errorf("%s = %q, want the gh login failure and the retry wait", name, err)
		}
	}

	status := m.Status(t.Context(), 0, nil)
	if text, _ := status["error"].(string); !strings.Contains(text, "gh auth login") {
		t.Errorf("status error = %q, want the startup failure", text)
	}
	if targets, _ := status["targets"].([]string); !slices.Equal(targets, []string{"o/a", "o/b", "o/c"}) {
		t.Errorf("status targets = %v", targets)
	}
}

// TestManagerNotRunningReasons checks why the tools say there is no engine
// when projects are watched but none failed to start.
func TestManagerNotRunningReasons(t *testing.T) {
	m := newTestManager(t)
	if err := m.notRunning(); !errors.Is(err, ErrNotWatching) {
		t.Fatalf("without projects = %v, want ErrNotWatching", err)
	}
	m.Reconcile(ownedBy(config.ProjectsConfig{Delivery: DeliveryPoll}, "o/r"))
	if err := m.notRunning(); !errors.Is(err, ErrEngineNotRunning) || !strings.Contains(err.Error(), "turned off") {
		t.Fatalf("engine off = %v", err)
	}
	m.setStartError("boom")
	if err := m.notRunning(); !errors.Is(err, ErrEngineNotRunning) || !strings.HasSuffix(err.Error(), ": boom") {
		t.Fatalf("after a start failure = %v", err)
	}
}
