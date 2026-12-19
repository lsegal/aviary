package projects

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/transcript"
)

// runnerCovFailingWriter fails every write whose text contains match, or
// every write when match is empty.
type runnerCovFailingWriter struct {
	match string
	err   error
}

func (w runnerCovFailingWriter) Write(p []byte) (int, error) {
	if w.match == "" || bytes.Contains(p, []byte(w.match)) {
		return 0, w.err
	}
	return len(p), nil
}

// runnerCovDefinition is an agent run by the fake agent stub with the given
// output block.
func runnerCovDefinition(t *testing.T, binary, output string) *clidefs.Registry {
	t.Helper()
	return loadDefinitions(t, fmt.Sprintf(`{"agents":[{
		"name": "acme",
		"binary": %q,
		"session": {"assign": "aviary"},
		"output": %s,
		"args": {
			"run": [{"args": ["--session", "{session}", "{prompt}"]}],
			"resume": [{"args": ["resume", "{session}", "{prompt}"]}]
		}
	}]}`, binary, output))
}

// A job's output writer that fails makes the run fail once its output is
// drained, and RunWithOutput reports it as an agent failure with a bug report.
func TestRunWithOutputReportsAJobOutputWriteFailure(t *testing.T) {
	binary, log := writeFakeAgent(t, "", 0)
	runner := CommandRunner{Agent: "acme", Definitions: runnerCovDefinition(t, binary, `{"format":"text"}`), Repo: "o/r"}
	writeErr := errors.New("job log is gone")
	err := runner.RunWithOutput(context.Background(), Issue{Number: 4, Target: "o/r"}, runnerCovFailingWriter{err: writeErr})
	if !errors.Is(err, writeErr) {
		t.Fatalf("RunWithOutput() error = %v, want the job output's write error", err)
	}
	var failure *domain.RunFailure
	if !errors.As(err, &failure) {
		t.Fatalf("RunWithOutput() error = %T, want a run failure", err)
	}
	if !strings.HasPrefix(failure.BugReportURL, "https://github.com/o/r/issues/new?") {
		t.Fatalf("bug report URL = %q", failure.BugReportURL)
	}
	if got := fakeAgentInvocations(t, log); len(got) != 1 || !strings.Contains(got[0], "/gh-fix o/r#4") {
		t.Fatalf("agent invocations = %q, want one fresh run", got)
	}
}

// A streamed message the decoder only writes at the end of the stream fails
// the run when that final write fails.
func TestRunFailsWhenTheDecoderCannotFlushTheLastMessage(t *testing.T) {
	binary, _ := writeFakeAgent(t, `{"text":"FLUSHED"}`, 0)
	registry := runnerCovDefinition(t, binary, `{"format":"jsonl","jsonl":{"text":"text","textDelta":true}}`)
	runner := CommandRunner{Agent: "acme", Definitions: registry, Repo: "o/r"}
	writeErr := errors.New("job log rejected the final message")
	session := AgentSession{ID: "s-1", Agent: "acme", Resume: true}
	err := runner.run(context.Background(), Issue{Number: 5, Target: "o/r"}, session, nil, runnerCovFailingWriter{match: "FLUSHED", err: writeErr})
	if !errors.Is(err, writeErr) {
		t.Fatalf("run() error = %v, want the flush's write error", err)
	}
}

// A scheduled prompt too large for argv is written to a file; when the
// temporary directory cannot take it, the run fails before the agent starts.
func TestRunOnceFailsWhenTheOversizedPromptCannotBeWritten(t *testing.T) {
	binary, log := writeFakeAgent(t, "", 0)
	registry := runnerCovDefinition(t, binary, `{"format":"text"}`)
	missing := filepath.Join(t.TempDir(), "missing")
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, missing)
	}
	runner := CommandRunner{Agent: "acme", Definitions: registry, Repo: "o/r"}
	issue := Issue{Number: 6, Target: "o/r", Prompt: strings.Repeat("x", oneShotArgvPromptLimit+1), ScheduleID: "nightly"}
	_, err := runner.runOnce(context.Background(), issue, AgentSession{}, nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "write the prompt file") {
		t.Fatalf("runOnce() error = %v, want the prompt file failure", err)
	}
	if _, statErr := os.Stat(log); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("agent ran despite the prompt failure: %v", statErr)
	}
}

func TestRecordUsageSkipsWithoutARecorderOrUsage(t *testing.T) {
	recorder := newTranscriptStore("").For("o/r#1").Recorder(transcript.NewMapper(transcript.FormatClaudeStreamJSON))
	spec := agentSpec{Name: "claude", Model: "opus"}
	// No RecordUsage hook: nothing to report to, even for a failed run.
	CommandRunner{}.recordUsage(Issue{Number: 1, Target: "o/r"}, spec, recorder, errors.New("failed"))

	var records []domain.UsageRecord
	runner := CommandRunner{RecordUsage: func(record domain.UsageRecord) { records = append(records, record) }}
	runner.recordUsage(Issue{Number: 1, Target: "o/r"}, spec, recorder, nil)
	if len(records) != 0 {
		t.Fatalf("a run with no usage that succeeded recorded %+v", records)
	}
	runner.recordUsage(Issue{Number: 1, Target: "o/r"}, spec, recorder, errors.New("failed"))
	if len(records) != 1 || records[0].Model != "claude/opus" || records[0].Provider != "claude" {
		t.Fatalf("a failed run recorded %+v, want one claude/opus record", records)
	}
}

func TestJobPromptSafeMergeWithoutRepository(t *testing.T) {
	prompt := jobPrompt(CommandRunner{}, Issue{Number: 9, Skill: SkillSafeMerge}, AgentSession{})
	if !strings.HasPrefix(prompt, "/gh-safe-merge 9") {
		t.Fatalf("prompt = %q, want a bare /gh-safe-merge dispatch", prompt)
	}
}

func TestCommandArgsForUnknownAgent(t *testing.T) {
	runner := CommandRunner{Agent: "nosuchagent", Definitions: clidefs.MustBuiltin(), Repo: "o/r"}
	if args := commandArgsForSession(runner, Issue{Number: 1}, AgentSession{}); args != nil {
		t.Fatalf("commandArgsForSession() = %q, want nil for an unknown agent", args)
	}
	if _, mode, _, ok := commandValuesForSession(runner, Issue{Number: 1}, AgentSession{}); ok || mode != "" {
		t.Fatalf("commandValuesForSession() = %q, %v; want no mode and not ok", mode, ok)
	}
}

func TestScheduledRunPromptNamesRepositoryAndIdentity(t *testing.T) {
	runner := CommandRunner{Identity: "ABCD1234"}
	prompt := scheduledRunPrompt(runner, Issue{Prompt: "  sweep  ", ScheduleID: "s1", Title: "Nightly", Repository: "o/r"}, AgentSession{RunDir: "/clones"})
	for _, want := range []string{
		"clone the repository into a new directory inside this clone directory and nowhere else",
		"remove it before you finish: /clones",
		"sweep\n\nThis is a scheduled prompt (schedule \"s1\", \"Nightly\")",
		"\n\nRepository: o/r",
		"Instance identity: /aviary:ABCD1234.",
		"`**Created by Engine:** /aviary:ABCD1234`",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt = %q, missing %q", prompt, want)
		}
	}
}

// A balanced pool without its own balancer uses the process's, and a kind's
// pool rotates under its own key.
func TestAssignAgentUsesDefaultBalancerForAKindPool(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	pool := config.NewModelChoice(config.Models("claude/opus", "codex/gpt-5"), "", nil)
	runner := CommandRunner{
		Agents:     []string{"claude/opus"},
		KindAgents: map[string]map[string][]string{SkillSafeMerge: {"o/r": pool.Chain()}},
		KindPools:  map[string]map[string]config.ModelChoice{SkillSafeMerge: {"o/r": pool}},
	}
	seen := map[string]bool{}
	for range 2 {
		spec, reason := runner.AssignAgent("o/r", SkillSafeMerge)
		if !strings.HasPrefix(reason, "round_robin ") {
			t.Fatalf("assignment reason = %q, want a round-robin pick", reason)
		}
		seen[spec] = true
	}
	if !seen["claude/opus"] || !seen["codex/gpt-5"] {
		t.Fatalf("picks = %v, want both primaries in turn", seen)
	}
	if !runner.Balanced("o/r", SkillSafeMerge) || runner.Balanced("o/r", "") {
		t.Fatal("only the merge kind balances its jobs")
	}
}

func TestFirstWithQuotaWithoutSpecs(t *testing.T) {
	if got := (CommandRunner{}).firstWithQuota(); got != "" {
		t.Fatalf("firstWithQuota() = %q, want empty", got)
	}
}

// An overlay that cannot be built still launches the agent with the
// definition's own env, against the user's settings directory.
func TestLaunchEnvKeepsDefinitionEnvWhenTheOverlayFails(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RUNNERCOV_HOME", filepath.Join(file, "home"))
	definition := clidefs.Definition{
		Name:       "acme",
		Env:        map[string]string{"ACME_MODE": "headless"},
		ConfigHome: &clidefs.ConfigHome{Env: "RUNNERCOV_HOME"},
	}
	if got := launchEnv(definition, t.TempDir()); len(got) != 1 || got[0] != "ACME_MODE=headless" {
		t.Fatalf("launchEnv() = %q, want only the definition's env", got)
	}
}

func TestCheckoutCaptureScansMalformedJSONAsText(t *testing.T) {
	checkout := t.TempDir()
	var updates []AgentSession
	capture := &checkoutCapture{onUpdate: func(update AgentSession) { updates = append(updates, update) }}
	capture.captureRaw("{not json AVIARY_CHECKOUT_DIRECTORY=" + checkout)
	if len(updates) != 1 || updates[0].CheckoutDirectory != checkout {
		t.Fatalf("captured = %+v, want the checkout from the malformed line", updates)
	}
}

func TestSessionMetadataCaptureWriterReportsOutputFailure(t *testing.T) {
	writeErr := errors.New("closed")
	w := &sessionMetadataCaptureWriter{output: runnerCovFailingWriter{err: writeErr}, onUpdate: func(AgentSession) {
		// The write fails before any line is parsed, so no update arrives.
	}}
	if n, err := w.Write([]byte("hello\n")); n != 0 || !errors.Is(err, writeErr) {
		t.Fatalf("Write() = %d, %v; want 0 and the output's error", n, err)
	}
}

func TestSessionMetadataCaptureWriterFlushesAPartialLine(t *testing.T) {
	checkout := t.TempDir()
	var output bytes.Buffer
	var updates []AgentSession
	w := &sessionMetadataCaptureWriter{output: &output, onUpdate: func(update AgentSession) { updates = append(updates, update) }}
	line := "AVIARY_CHECKOUT_DIRECTORY=" + checkout
	if _, err := io.WriteString(w, line); err != nil {
		t.Fatal(err)
	}
	if len(updates) != 0 {
		t.Fatalf("an unterminated line was captured before Flush: %+v", updates)
	}
	w.Flush()
	if len(updates) != 1 || updates[0].CheckoutDirectory != checkout {
		t.Fatalf("captured after Flush = %+v", updates)
	}
	if output.String() != line {
		t.Fatalf("forwarded output = %q", output.String())
	}
}

func TestClaudeToolUseSummaryWithoutName(t *testing.T) {
	input, _ := json.Marshal(map[string]string{"pattern": "needle"})
	if got := claudeToolUseSummary("", input); got != "needle" {
		t.Fatalf("claudeToolUseSummary() = %q, want the detail alone", got)
	}
}

func TestExitReasonDescribesFailures(t *testing.T) {
	if got := exitReason(fmt.Errorf("wait: %w", exec.ErrWaitDelay)); got != "it did not exit cleanly (WaitDelay expired)" {
		t.Fatalf("exitReason(WaitDelay) = %q", got)
	}
	if got := exitReason(errors.New("exit status 2\nmore detail")); got != "exit status 2" {
		t.Fatalf("exitReason() = %q, want the first line", got)
	}
}

// A run on a project board has no repository to file a bug report against,
// so its failure carries no bug report URL.
func TestAgentFailureWithoutBugReportRepository(t *testing.T) {
	runner := CommandRunner{Repo: "https://github.com/users/o/projects/3"}
	err := runner.agentFailure(Issue{Number: 3}, []string{"agent"}, "boom", errors.New("exit status 1"))
	var failure *domain.RunFailure
	if !errors.As(err, &failure) {
		t.Fatalf("agentFailure() = %T, want a run failure", err)
	}
	if failure.BugReportURL != "" || failure.Output != "boom" {
		t.Fatalf("failure = %+v, want the output and no bug report", failure)
	}
}

func TestAgentOutputTailOfNilWriter(t *testing.T) {
	var w *agentOutputTailWriter
	if got := w.Tail(); got != "" {
		t.Fatalf("Tail() = %q, want empty", got)
	}
}

func TestBugReportURLRequiresARepository(t *testing.T) {
	if _, err := bugReportURL("https://github.com/users/o/projects/3", Issue{Number: 1}, nil, ""); err == nil || !strings.Contains(err.Error(), "require a repository target") {
		t.Fatalf("bugReportURL(project) error = %v", err)
	}
	if _, err := bugReportURL("not a target", Issue{Number: 1}, nil, ""); err == nil {
		t.Fatal("bugReportURL(invalid) did not fail")
	}
}
