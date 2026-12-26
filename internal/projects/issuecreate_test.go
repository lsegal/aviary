package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/testenv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/projects/core"
)

// The create-issue tool runs gh-create through the prompt agent with this
// instance's identity, and reports the issue it filed.
func TestCreateIssueRunsGhCreateWithTheIdentity(t *testing.T) {
	var specs []agentSpec
	var prompts []string
	output := "Looked at https://github.com/o/r/issues/3 and https://github.com/x/y/issues/9.\nFiled https://github.com/o/r/issues/12\n"
	var runErr error
	w := &Engine{Identity: "ABCD1234", Registry: clidefs.MustBuiltin(), Runner: CommandRunner{Agent: "claude/opus", Agents: []string{"claude/opus"}}, Out: &testenv.LogBuffer{}}
	w.oneShotRun = func(_ context.Context, spec agentSpec, prompt string) (string, error) {
		specs = append(specs, spec)
		prompts = append(prompts, prompt)
		return output, runErr
	}
	result, err := w.CreateIssue(context.Background(), core.IssueCreate{Repository: "o/r", Text: " Add a dark mode "})
	if err != nil || result.URL != "https://github.com/o/r/issues/12" || result.Agent != "claude/opus" {
		t.Fatalf("CreateIssue = %+v, %v", result, err)
	}
	if want := "/gh-create o/r Add a dark mode identity:/aviary:ABCD1234"; prompts[0] != want {
		t.Errorf("prompt = %q, want %q", prompts[0], want)
	}
	if _, err := w.CreateIssue(context.Background(), core.IssueCreate{Repository: "o/r", Text: "x", Model: "sonnet"}); err != nil || specs[1].String() != "claude/sonnet" {
		t.Errorf("model override ran %s, %v; want claude/sonnet", specs[1], err)
	}
	output = "I could not file it: gh is signed out."
	if _, err := w.CreateIssue(context.Background(), core.IssueCreate{Repository: "o/r", Text: "x"}); err == nil || !strings.Contains(err.Error(), "signed out") {
		t.Errorf("output with no new issue returned %v", err)
	}
	runErr = errors.New("exit status 1")
	if _, err := w.CreateIssue(context.Background(), core.IssueCreate{Repository: "o/r", Text: "x"}); err == nil || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("a failed run returned %v", err)
	}
	calls := len(prompts)
	for _, bad := range []core.IssueCreate{{Repository: "not a repo", Text: "x"}, {Repository: "o/r", Text: "   "}, {Repository: "o/r", Text: strings.Repeat("x", maxIssueDescription+1)}} {
		if _, err := w.CreateIssue(context.Background(), bad); err == nil {
			t.Errorf("CreateIssue(%+v) was accepted", bad)
		}
	}
	if len(prompts) != calls {
		t.Errorf("invalid requests ran the agent %d times", len(prompts)-calls)
	}
}

// A gh-create run that outlasts its caller keeps filing, and asking again
// with the same request waits for that run's issue instead of filing a
// duplicate (issue #710).
func TestCreateIssueOutlastingItsCallerFilesOnce(t *testing.T) {
	var runs atomic.Int32
	release := make(chan struct{})
	w := &Engine{Registry: clidefs.MustBuiltin(), Runner: CommandRunner{Agent: "claude/opus", Agents: []string{"claude/opus"}}, Out: &testenv.LogBuffer{}}
	w.oneShotRun = func(ctx context.Context, _ agentSpec, _ string) (string, error) {
		runs.Add(1)
		select {
		case <-release: // gh-create takes longer than its first caller waits
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return "Filed https://github.com/o/r/issues/12\n", nil
	}
	request := core.IssueCreate{Repository: "o/r", Text: "Add a dark mode"}

	// The first caller gives up, the way the CLI's MCP client does.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := w.CreateIssue(ctx, request); err == nil || !strings.Contains(err.Error(), "still filing") || !strings.Contains(err.Error(), "call project_issue_create again") {
		t.Fatalf("a caller that stopped waiting got %v", err)
	}

	// Asking again joins the run still filing.
	type outcome struct {
		result core.IssueCreateResult
		err    error
	}
	again := make(chan outcome, 1)
	go func() {
		result, err := w.CreateIssue(context.Background(), core.IssueCreate{Repository: "O/R", Text: " Add a dark mode "})
		again <- outcome{result, err}
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	got := <-again
	if got.err != nil || got.result.URL != "https://github.com/o/r/issues/12" {
		t.Fatalf("asking again = %+v, %v", got.result, got.err)
	}

	// Once filed, the same request returns the issue without filing again.
	result, err := w.CreateIssue(context.Background(), request)
	if err != nil || result.URL != "https://github.com/o/r/issues/12" {
		t.Fatalf("asking after it filed = %+v, %v", result, err)
	}
	if n := runs.Load(); n != 1 {
		t.Errorf("gh-create ran %d times, want 1", n)
	}

	// A different request files its own issue.
	if _, err := w.CreateIssue(context.Background(), core.IssueCreate{Repository: "o/r", Text: "Add a light mode"}); err != nil || runs.Load() != 2 {
		t.Errorf("a different request ran gh-create %d times in all, %v", runs.Load(), err)
	}
}

// A failed filing is not remembered, so asking again retries it.
func TestCreateIssueRetriesAFailedFiling(t *testing.T) {
	output := "I could not file it: gh is signed out."
	runs := 0
	w := &Engine{Registry: clidefs.MustBuiltin(), Runner: CommandRunner{Agent: "claude/opus", Agents: []string{"claude/opus"}}, Out: &testenv.LogBuffer{}}
	w.oneShotRun = func(context.Context, agentSpec, string) (string, error) {
		runs++
		return output, nil
	}
	request := core.IssueCreate{Repository: "o/r", Text: "x"}
	if _, err := w.CreateIssue(context.Background(), request); err == nil {
		t.Fatal("a filing with no new issue succeeded")
	}
	output = "Filed https://github.com/o/r/issues/4"
	if result, err := w.CreateIssue(context.Background(), request); err != nil || result.URL != "https://github.com/o/r/issues/4" || runs != 2 {
		t.Errorf("retry = %+v, %v after %d runs", result, err, runs)
	}
}

func TestCreatedIssueURLMatchesWholeURLsOnly(t *testing.T) {
	for _, test := range []struct {
		output, want string
	}{
		{"Filed https://github.com/o/r/issues/12.", "https://github.com/o/r/issues/12"},
		{"see [#3](https://github.com/o/r/issues/3) then filed (https://github.com/O/R/issues/9)", "https://github.com/O/R/issues/9"},
		{"filed `https://github.com/o/r/issues/4`, done", "https://github.com/o/r/issues/4"},
		{"https://github.com/o/r/issues/5 and https://github.com/x/y/issues/6", "https://github.com/o/r/issues/5"},
		{"https://evil.example/https://github.com/o/r/issues/7", ""},
		{"https://github.com/o/r/issues/8.evil.example", ""},
		{"https://github.com/o/r/pull/9", ""},
	} {
		if got := createdIssueURL(test.output, "o/r"); got != test.want {
			t.Errorf("createdIssueURL(%q) = %q, want %q", test.output, got, test.want)
		}
	}
}

// A reworded request from a session that is filing, or just filed, an issue
// on the same repository is refused with that issue, unless marked distinct
// (issue #1174).
func TestCreateIssueRefusesARewordedDuplicateFromTheSameSession(t *testing.T) {
	var runs atomic.Int32
	release := make(chan struct{})
	w := &Engine{Registry: clidefs.MustBuiltin(), Runner: CommandRunner{Agent: "claude/opus", Agents: []string{"claude/opus"}}, Out: &testenv.LogBuffer{}}
	w.oneShotRun = func(_ context.Context, _ agentSpec, prompt string) (string, error) {
		n := runs.Add(1)
		if n == 1 {
			<-release
		}
		repository := "o/r"
		if strings.Contains(prompt, "o/other") {
			repository = "o/other"
		}
		return fmt.Sprintf("Filed https://github.com/%s/issues/%d\n", repository, 70+n), nil
	}
	first := core.IssueCreate{Repository: "o/r", Text: "Browser profile is reported in use by another instance", Session: "s1"}
	filed := make(chan error, 1)
	go func() {
		_, err := w.CreateIssue(context.Background(), first)
		filed <- err
	}()
	require.Eventually(t, func() bool { return runs.Load() == 1 }, 5*time.Second, time.Millisecond)

	// While the first is filing, a reworded one is refused.
	reworded := core.IssueCreate{Repository: "O/R", Text: "Aviary can't open its own browser: profile lock false positive", Session: "s1"}
	_, err := w.CreateIssue(context.Background(), reworded)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already being filed on o/r")
	assert.Contains(t, err.Error(), `"Browser profile is reported in use by another instance"`)
	assert.Contains(t, err.Error(), "distinct: true")

	close(release)
	require.NoError(t, <-filed)

	// Once filed, the reworded one gets the filed issue's URL.
	_, err = w.CreateIssue(context.Background(), reworded)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "issue https://github.com/o/r/issues/71 was filed from this session")
	assert.EqualValues(t, 1, runs.Load())

	// Another session, another repository, or a distinct request files its own.
	for _, request := range []core.IssueCreate{
		{Repository: "o/r", Text: "Another bug", Session: "s2"},
		{Repository: "o/other", Text: "Another bug", Session: "s1"},
		{Repository: "o/r", Text: "A separate bug", Session: "s1", Distinct: true},
		{Repository: "o/r", Text: "No session"},
	} {
		if _, err := w.CreateIssue(context.Background(), request); err != nil {
			t.Errorf("CreateIssue(%+v) = %v", request, err)
		}
	}
	assert.EqualValues(t, 5, runs.Load())
}

// A session's filed issue stops refusing other requests after
// sessionFilingMemory, and a failed filing never refuses them.
func TestIssueFilingsSessionWindow(t *testing.T) {
	var f issueFilings
	now := time.Now()
	asker := issueAsker{session: "s", text: "one"}
	key := issueFilingKey{repository: "o/r", text: "one"}
	filing, started, err := f.start(key, asker, now)
	require.NoError(t, err)
	require.True(t, started)
	f.finish(key, filing, core.IssueCreateResult{URL: "https://github.com/o/r/issues/1"}, nil, now)

	other := issueFilingKey{repository: "o/r", text: "two"}
	_, _, err = f.start(other, issueAsker{session: "s", text: "two"}, now.Add(sessionFilingMemory-time.Second))
	require.Error(t, err)
	_, started, err = f.start(other, issueAsker{session: "s", text: "two"}, now.Add(sessionFilingMemory+time.Second))
	require.NoError(t, err)
	require.True(t, started)

	var g issueFilings
	filing, _, _ = g.start(key, asker, now)
	g.finish(key, filing, core.IssueCreateResult{}, errors.New("gh is signed out"), now)
	_, started, err = g.start(other, issueAsker{session: "s", text: "two"}, now)
	require.NoError(t, err)
	assert.True(t, started)
}

// oneShotRunner prefers the test override, falls back to the configured
// CommandRunner, and refuses an engine with no coding agent.
func TestOneShotRunner(t *testing.T) {
	called := false
	override := &Engine{Runner: &fakeRunner{}, oneShotRun: func(context.Context, agentSpec, string) (string, error) {
		called = true
		return "out", nil
	}}
	run, err := override.oneShotRunner()
	require.NoError(t, err)
	out, err := run(context.Background(), agentSpec{}, "p")
	require.NoError(t, err)
	assert.Equal(t, "out", out)
	assert.True(t, called)

	run, err = (&Engine{Runner: CommandRunner{Agent: "claude/opus"}}).oneShotRunner()
	require.NoError(t, err)
	assert.NotNil(t, run)

	run, err = (&Engine{Runner: &fakeRunner{}}).oneShotRunner()
	require.EqualError(t, err, "no coding agent is configured")
	assert.Nil(t, run)
}

// CreateIssue refuses to file when it has no coding agent to run gh-create, or
// when the requested model cannot run on it, without starting a filing.
func TestCreateIssueReportsWhenTheCodingAgentCannotRun(t *testing.T) {
	request := core.IssueCreate{Repository: "o/r", Text: "Fix the thing", Session: "s"}

	none := &Engine{Registry: clidefs.MustBuiltin(), Runner: &fakeRunner{}, Out: &testenv.LogBuffer{}}
	_, err := none.CreateIssue(context.Background(), request)
	require.EqualError(t, err, "the coding agent cannot run: no coding agent is configured")

	registry := acmeRegistry(t)
	refused := &Engine{Registry: registry, Runner: CommandRunner{Agent: "acme", Definitions: registry}, Out: &testenv.LogBuffer{}}
	refused.oneShotRun = func(context.Context, agentSpec, string) (string, error) {
		t.Fatal("gh-create ran for a model the coding agent refuses")
		return "", nil
	}
	request.Model = "acme-2"
	_, err = refused.CreateIssue(context.Background(), request)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the coding agent cannot run:")
	assert.Contains(t, err.Error(), "acme-1")

	for _, w := range []*Engine{none, refused} {
		assert.Empty(t, w.filings.filings)
		assert.Empty(t, w.filings.bySession)
	}
}

// A session's earlier filing that failed, or finished longer than
// sessionFilingMemory ago, refuses nothing.
func TestIssueFilingsSessionDuplicateIgnoresStaleFilings(t *testing.T) {
	now := time.Now()
	key := sessionFilingKey{session: "s", repository: "o/r"}
	for name, old := range map[string]*issueFiling{
		"failed":  {text: "one", started: now, finished: now, err: errors.New("gh is signed out")},
		"expired": {text: "one", started: now, finished: now.Add(-sessionFilingMemory - time.Second), result: core.IssueCreateResult{URL: "https://github.com/o/r/issues/1"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := issueFilings{bySession: map[sessionFilingKey]*issueFiling{key: old}}
			assert.NoError(t, f.sessionDuplicate(key, now))
		})
	}
	var empty issueFilings
	assert.NoError(t, empty.sessionDuplicate(key, now))
}

// An identical request answers with the filed issue for filedIssueMemory,
// after which it is forgotten and asking again files a new issue.
func TestIssueFilingsForgetFiledIssuesAfterTheirMemory(t *testing.T) {
	var f issueFilings
	now := time.Now()
	key := issueFilingKey{repository: "o/r", text: "one"}
	asker := issueAsker{text: "one"}
	filing, started, err := f.start(key, asker, now)
	require.NoError(t, err)
	require.True(t, started)
	f.finish(key, filing, core.IssueCreateResult{URL: "https://github.com/o/r/issues/1"}, nil, now)

	again, started, err := f.start(key, asker, now.Add(filedIssueMemory))
	require.NoError(t, err)
	assert.False(t, started)
	assert.Same(t, filing, again)

	fresh, started, err := f.start(key, asker, now.Add(filedIssueMemory+time.Second))
	require.NoError(t, err)
	assert.True(t, started)
	assert.NotSame(t, filing, fresh)
	assert.Same(t, fresh, f.filings[key])
}
