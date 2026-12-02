package projects

import (
	"bytes"
	"context"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// gatedOutputRunner runs a session that does nothing until the test lets it,
// then acts as the agent and blocks until the run is cancelled, so the test
// can read the job's card mid-run (issue #2128).
type gatedOutputRunner struct {
	start chan struct{}
	act   func(update func(AgentSession), output io.Writer)
}

func (*gatedOutputRunner) AgentName() string                { return "codex" }
func (*gatedOutputRunner) Run(context.Context, Issue) error { return nil }

func (r *gatedOutputRunner) RunWithOutput(ctx context.Context, issue Issue, output io.Writer) error {
	return r.RunSessionWithOutput(ctx, issue, AgentSession{}, func(AgentSession) {
		// No-op: this test runner has no session updates to report.
	}, output)
}

func (r *gatedOutputRunner) RunSessionWithOutput(ctx context.Context, _ Issue, _ AgentSession, update func(AgentSession), output io.Writer) error {
	select {
	case <-r.start:
	case <-ctx.Done():
		return ctx.Err()
	}
	r.act(update, output)
	<-ctx.Done()
	return ctx.Err()
}

func TestEngineMovesJobToRunningOnFirstAgentOutput(t *testing.T) {
	reporter := &snapshotReporter{}
	runner := &gatedOutputRunner{start: make(chan struct{}), act: func(_ func(AgentSession), output io.Writer) {
		_, _ = io.WriteString(output, "thinking\n")
	}}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1,
		Issues: &fakeSource{batches: [][]Issue{{{Number: 1, Title: "bug"}}}},
		Runner: runner, UI: reporter,
	}
	startEngine(t, w)

	waitForReportedJob(t, reporter, 1, func(job JobSnapshot) bool {
		return job.Status == "active" && job.BoardState() == core.BoardStarting
	})
	close(runner.start)
	job := waitForReportedJob(t, reporter, 1, func(job JobSnapshot) bool {
		return job.BoardState() == core.BoardRunning
	})
	if job.Status != "active" || job.CheckoutDirectory != "" || job.PullRequest != 0 {
		t.Fatalf("job = %+v, want an active job moved to Running by its output alone", job)
	}
}

func TestEngineShowsPullRequestAsSoonAsTheAgentNamesIt(t *testing.T) {
	reporter := &snapshotReporter{}
	source := &fakeClosureSource{fakeSource: &fakeSource{batches: [][]Issue{{{Number: 7, Title: "bug"}}}}}
	runner := &gatedOutputRunner{start: make(chan struct{}), act: func(update func(AgentSession), _ io.Writer) {
		// gh pr create succeeded: GitHub has the pull request, and the
		// agent's output names it.
		source.mu.Lock()
		source.state = OriginatingWorkState{IssueState: "open", PullRequests: []core.PullRequestWorkState{{Number: 434, State: "open", IsDraft: true}}}
		source.mu.Unlock()
		update(AgentSession{PullRequest: 434})
	}}
	w := &Engine{
		Repo: "o/r", Interval: time.Hour, Concurrency: 1,
		Issues: source, Runner: runner, UI: reporter,
		// The watch never ticks during the test, so only the agent naming
		// the pull request can make the engine read it.
		closureInterval: time.Hour,
	}
	startEngine(t, w)

	waitForReportedJob(t, reporter, 7, func(job JobSnapshot) bool {
		return job.Status == "active"
	})
	close(runner.start)
	job := waitForReportedJob(t, reporter, 7, func(job JobSnapshot) bool {
		return job.PullRequest == 434
	})
	if job.PullRequestState != core.PullRequestDraft || job.BoardState() != core.BoardRunning {
		t.Fatalf("job = %+v, want draft #434 on a Running card", job)
	}
}

func TestAgentActivityWriterReportsFirstOutputAndPullRequests(t *testing.T) {
	var mu sync.Mutex
	var updates []AgentSession
	var out bytes.Buffer
	w := newAgentActivityWriter(&out, "lsegal/aviary", func(update AgentSession) {
		mu.Lock()
		updates = append(updates, update)
		mu.Unlock()
	})
	stream := `{"type":"system","subtype":"init"}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"https://github.com/lsegal/aviary/pull/2129\n"}]}}` + "\n" +
		"see https://github.com/other/repo/pull/5 and https://github.com/lsegal/aviary/pull/2129 again\n" +
		"https://github.com/LSEGAL/aviary/pull/12"
	for _, chunk := range []string{stream[:10], stream[10:57], stream[57:]} {
		if _, err := io.WriteString(w, chunk); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()

	if out.String() != stream {
		t.Fatalf("output = %q, want the stream passed through", out.String())
	}
	want := []AgentSession{{Active: true}, {PullRequest: 2129}, {PullRequest: 12}}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(updates, want) {
		t.Fatalf("updates = %+v, want %+v", updates, want)
	}
}

func TestProjectStatesReportJobsThatChangeWithoutChangingCounts(t *testing.T) {
	var states projectStates
	job := JobSnapshot{Kind: core.JobKindIssue, Number: 430, Target: "o/r", Status: "active"}
	snapshot := func(job JobSnapshot) core.Snapshot {
		return core.Snapshot{Targets: []string{"o/r"}, Jobs: []JobSnapshot{job}}
	}
	states.changed(snapshot(job))

	job.AgentActive = true
	if got := states.changed(snapshot(job)); !slices.Equal(got, []string{"o/r"}) {
		t.Fatalf("Starting to Running changed %v, want o/r", got)
	}
	job.PullRequest, job.PullRequestState = 434, core.PullRequestDraft
	if got := states.changed(snapshot(job)); !slices.Equal(got, []string{"o/r"}) {
		t.Fatalf("a new pull request changed %v, want o/r", got)
	}
	job.Log = "more output"
	if got := states.changed(snapshot(job)); len(got) != 0 {
		t.Fatalf("new output changed %v, want nothing", got)
	}
}
