package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// cliRunRecorder collects what a cliTurnRun hands its consumers.
type cliRunRecorder struct {
	mu        sync.Mutex
	events    []StreamEvent
	delivered []string
	errs      []error
}

func (rec *cliRunRecorder) types() []StreamEventType {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var types []StreamEventType
	for _, ev := range rec.events {
		types = append(types, ev.Type)
	}
	return types
}

// newTestCLIRun builds a turn in flight on proc for the runner's session
// "sess", recording its output.
func newTestCLIRun(r *AgentRunner, proc *cliProc, message string) (*cliTurnRun, *cliRunRecorder) {
	rec := &cliRunRecorder{}
	in := cliTurnInput{
		model:     "cli/claude/opus",
		message:   message,
		sessionID: "sess",
		usage:     &domain.UsageRecord{},
		emit: func(ev StreamEvent) {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.events = append(rec.events, ev)
		},
		deliver: func(text string) {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.delivered = append(rec.delivered, text)
		},
		deliverError: func(err error) {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.errs = append(rec.errs, err)
		},
	}
	state := newCLITurn(func() { /* the test drives folding itself */ }, in)
	return &cliTurnRun{r: r, in: in, backend: cliagent.Claude, proc: proc, state: state, ctx: context.Background()}, rec
}

// foldTestCLITurn marks t as taken over by a follow-up.
func foldTestCLITurn(t *cliTurn) {
	cliProcs.mu.Lock()
	defer cliProcs.mu.Unlock()
	t.folded = true
}

func TestCLITurnRun_FoldedTurnDropsOutputAndAnswer(t *testing.T) {
	setTestDataDir(t)
	runner := newCLITestRunner(t, "agent_folded_run", nil)
	run, rec := newTestCLIRun(runner, &cliProc{}, "hi")
	foldTestCLITurn(run.state)

	run.emit(StreamEvent{Type: StreamEventText, Text: "dropped"})
	run.emit(StreamEvent{Type: StreamEventTool, Tool: &ToolEvent{ID: "t1"}})
	run.emit(StreamEvent{Type: StreamEventStatus, Text: "kept"})
	run.finish(cliagent.Result{Text: "never delivered"})

	assert.Equal(t, []StreamEventType{StreamEventStatus, StreamEventDone}, rec.types(),
		"a folded turn passes on only status and its end")
	assert.Empty(t, rec.delivered)
	_, err := os.Stat(store.SessionPath("agent_folded_run", "sess"))
	assert.True(t, os.IsNotExist(err), "a folded turn records no answer")
}

func TestCLITurnRun_EmptyAnswerStillMarksPromptsResponded(t *testing.T) {
	setTestDataDir(t)
	runner := newCLITestRunner(t, "agent_empty_answer", nil)
	run, rec := newTestCLIRun(runner, &cliProc{}, "hi")
	run.state.promptMsgIDs = []string{"prompt-1"}
	// A directory where the session file belongs makes marking fail; the turn
	// still ends normally.
	require.NoError(t, os.MkdirAll(store.SessionPath("agent_empty_answer", "sess"), 0o700))

	run.finish(cliagent.Result{Text: "   "})

	assert.Equal(t, []StreamEventType{StreamEventDone}, rec.types(), "an empty answer streams no text")
	assert.Equal(t, []string{""}, rec.delivered)
	assert.Empty(t, run.recordAnswer(""), "an empty answer is not recorded")

	// With a writable session the minted response ID is recorded.
	require.NoError(t, os.Remove(store.SessionPath("agent_empty_answer", "sess")))
	run.markResponded("")
	lines, err := store.ReadJSONL[domain.Message](store.SessionPath("agent_empty_answer", "sess"))
	require.NoError(t, err)
	var marked []domain.Message
	for _, line := range lines {
		if line.ID == "prompt-1" {
			marked = append(marked, line)
		}
	}
	require.Len(t, marked, 1)
	assert.True(t, strings.HasPrefix(marked[0].ResponseID, "resp"), "got %q", marked[0].ResponseID)
}

func TestCLITurnRun_RestartFailsToStart(t *testing.T) {
	setTestDataDir(t)
	cli := useScriptedCLI(t, &scriptedCLI{startErr: errors.New("claude vanished")})
	cli.send = func(context.Context, cliagent.Options, cliagent.Turn, func(cliagent.Event)) (cliagent.Result, error) {
		return cliagent.Result{}, errors.New("no conversation found")
	}
	runner := newCLITestRunner(t, "agent_restart_fail", nil)
	stale := &scriptedCLISession{cli: cli}
	run, rec := newTestCLIRun(runner, &cliProc{sess: stale}, "hi")
	run.resumed = true

	run.send("agent_restart_fail\x00sess")

	assert.True(t, stale.closed, "the failed resume's session is closed")
	assert.Equal(t, []StreamEventType{StreamEventError}, rec.types())
	require.Len(t, rec.errs, 1)
	assert.EqualError(t, rec.errs[0], "claude vanished")
	assert.True(t, run.in.usage.HasError)
}

func TestCLITurnRun_FoldedDuringRestartEndsTheTurn(t *testing.T) {
	setTestDataDir(t)
	runner := newCLITestRunner(t, "agent_restart_fold", nil)
	var run *cliTurnRun
	cli := useScriptedCLI(t, &scriptedCLI{})
	cli.send = func(_ context.Context, opts cliagent.Options, _ cliagent.Turn, _ func(cliagent.Event)) (cliagent.Result, error) {
		if opts.NewSessionID == "" {
			return cliagent.Result{}, errors.New("no conversation found")
		}
		// A follow-up takes the turn over while the fresh session answers.
		foldTestCLITurn(run.state)
		return cliagent.Result{Text: "too late"}, nil
	}
	run, rec := newTestCLIRun(runner, &cliProc{sess: &scriptedCLISession{cli: cli}}, "hi")
	run.resumed = true

	run.send("agent_restart_fold\x00sess")

	require.Len(t, cli.sessions, 1, "the fresh session was started")
	assert.Equal(t, []StreamEventType{StreamEventDone}, rec.types())
	assert.Empty(t, rec.delivered, "the folded turn's answer is dropped")
	assert.Empty(t, rec.errs)
}

func TestCLITurnRun_RestartCarriesInFlightToolCalls(t *testing.T) {
	setTestDataDir(t)
	cli := useScriptedCLI(t, &scriptedCLI{send: replyCLI("ok")})
	runner := newCLITestRunner(t, "agent_restart_inflight", nil)
	run, _ := newTestCLIRun(runner, &cliProc{sess: &scriptedCLISession{cli: cli}}, "hi")
	run.message = "hi"
	run.inFlight = "<in_flight_tool_calls>web_search</in_flight_tool_calls>"

	res, err := run.restartAndSend(errors.New("stale"))
	require.NoError(t, err)
	assert.Equal(t, "ok", res.Text)
	require.Len(t, cli.texts, 1)
	assert.Equal(t, run.inFlight+"\n\nhi", cli.texts[0], "the in-flight tool calls lead the retried message")
}

func TestWaitCLIProc_RetriesAConversationClosedOrReplacedMeanwhile(t *testing.T) {
	key := "agent_wait\x00" + t.Name()
	t.Cleanup(func() {
		cliProcs.mu.Lock()
		delete(cliProcs.m, key)
		cliProcs.mu.Unlock()
	})
	register := func(p *cliProc) {
		cliProcs.mu.Lock()
		cliProcs.m[key] = p
		cliProcs.mu.Unlock()
	}

	closed := &cliProc{key: key, closed: true}
	register(closed)
	assert.Nil(t, waitCLIProc(key, closed), "a conversation closed while waiting is retried")
	assert.True(t, closed.mu.TryLock(), "it is unlocked again")
	closed.mu.Unlock()

	replaced := &cliProc{key: key}
	register(&cliProc{key: key})
	assert.Nil(t, waitCLIProc(key, replaced), "a conversation replaced while waiting is retried")
	assert.True(t, replaced.mu.TryLock())
	replaced.mu.Unlock()

	current := &cliProc{key: key}
	register(current)
	require.Same(t, current, waitCLIProc(key, current))
	assert.False(t, current.mu.TryLock(), "the current conversation is returned locked")
	current.mu.Unlock()
}

func TestStartCLIProc_ToolEndpointFailures(t *testing.T) {
	setTestDataDir(t)
	useScriptedCLI(t, &scriptedCLI{send: replyCLI("unused")})
	runner := newCLITestRunner(t, "agent_start_fail", nil)
	tools := []ToolInfo{{Name: "memory_search"}}
	opts := cliagent.Options{Backend: cliagent.Claude}
	boom := errors.New("boom")

	t.Run("token", func(t *testing.T) {
		orig := cliScopeRandRead
		cliScopeRandRead = func([]byte) (int, error) { return 0, boom }
		t.Cleanup(func() { cliScopeRandRead = orig })
		proc := &cliProc{}
		_, err := runner.startCLIProc(proc, opts, tools, "sess")
		require.ErrorIs(t, err, boom)
		assert.Nil(t, proc.sess, "no CLI starts without its tool endpoint")
	})

	t.Run("listener", func(t *testing.T) {
		_, _ = cliMCPURL() // start the listener so its result can be replaced
		origErr := cliMCP.err
		cliMCP.err = boom
		t.Cleanup(func() { cliMCP.err = origErr })
		proc := &cliProc{}
		_, err := runner.startCLIProc(proc, opts, tools, "sess")
		require.ErrorIs(t, err, boom)
		assert.Nil(t, proc.sess)
		assert.Nil(t, proc.scope)
	})
}

func TestScheduleCLIIdle_DropsAnIdleConversation(t *testing.T) {
	orig := cliIdleTimeout
	cliIdleTimeout = time.Millisecond
	t.Cleanup(func() { cliIdleTimeout = orig })

	key := "agent_idle_drop\x00" + t.Name()
	sess := &scriptedCLISession{cli: &scriptedCLI{}}
	p := &cliProc{key: key, sess: sess}
	cliProcs.mu.Lock()
	cliProcs.m[key] = p
	cliProcs.mu.Unlock()

	r := &AgentRunner{agent: &domain.Agent{ID: "agent_idle_drop"}}
	p.mu.Lock()
	r.scheduleCLIIdle(p)
	p.mu.Unlock()

	require.Eventually(t, func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.closed
	}, 5*time.Second, time.Millisecond, "an idle conversation is closed")
	sess.cli.mu.Lock()
	assert.True(t, sess.closed, "its CLI session is closed")
	sess.cli.mu.Unlock()
	cliProcs.mu.Lock()
	_, registered := cliProcs.m[key]
	cliProcs.mu.Unlock()
	assert.False(t, registered, "it leaves the registry")
}

func TestCLIPermissionArgs_UnexpandableFilesystemRulesAreSkipped(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "") // plan9
	perms := &config.PermissionsConfig{
		Exec:       &config.ExecPermissionsConfig{AllowedCommands: []string{"git *"}},
		Filesystem: &config.FilesystemPermissionsConfig{AllowedPaths: []string{"~/code/**"}},
	}
	args, enforce := cliPermissionArgs(cliagent.Claude, clidefs.ApprovalFull, perms, t.TempDir())
	assert.NotEmpty(t, args, "the command rules still reach the CLI")
	for _, arg := range args {
		assert.NotContains(t, arg, "code/**", "a rule that cannot be expanded is left out")
	}
	assert.NotEmpty(t, enforce, "without the filesystem rules the narrowed commands are enforced")
}

func TestCLICommandHook_WithoutOwnBinary(t *testing.T) {
	orig := cliExecutable
	cliExecutable = func() (string, error) { return "", errors.New("no executable") }
	t.Cleanup(func() { cliExecutable = orig })
	perms := &config.PermissionsConfig{Exec: &config.ExecPermissionsConfig{AllowedCommands: []string{"git *"}}}
	assert.Nil(t, cliCommandHook("agent_hook", perms), "shell calls go unchecked when aviary's binary cannot be found")
}

func TestCLILaunchEnv_UnwritableOverlayFallsBackToUserSettings(t *testing.T) {
	setTestDataDir(t)
	// A file where the overlay directories belong makes preparing them fail.
	require.NoError(t, os.MkdirAll(filepath.Dir(store.CLIHomesDir()), 0o700))
	require.NoError(t, os.WriteFile(store.CLIHomesDir(), []byte("not a directory"), 0o600))
	env := cliLaunchEnv(cliagent.Claude, t.TempDir())
	for _, kv := range env {
		assert.NotContains(t, kv, store.CLIHomesDir(), "no overlay is passed when it cannot be prepared")
	}
}
