package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

// captureLogs routes the default logger to a buffer for the test and returns
// a func reading everything logged so far.
func captureLogs(t *testing.T) func() string {
	t.Helper()
	buf := &lockedBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() string {
		buf.mu.Lock()
		defer buf.mu.Unlock()
		return buf.buf.String()
	}
}

// scriptedPrompt returns a runPrompt that plays events to the run's handler
// in place of a model turn and then ends with err.
func scriptedPrompt(err error, events ...agent.StreamEvent) func(context.Context, time.Duration, func(context.Context, agent.StreamConsumer), agent.StreamConsumer) error {
	return func(_ context.Context, _ time.Duration, _ func(context.Context, agent.StreamConsumer), handle agent.StreamConsumer) error {
		for _, e := range events {
			handle(e)
		}
		return err
	}
}

// unsavedJob is a job the queue has no record of, so every update to it
// fails.
func unsavedJob(taskID string) *domain.Job {
	return &domain.Job{ID: "job_unsaved_" + strings.ReplaceAll(taskID, "/", "_"), TaskID: taskID, AgentID: "alpha"}
}

func TestWorkerPool_PollWait(t *testing.T) {
	p := NewWorkerPool(NewJobQueue(), nil, 1)
	shrunk := make(chan struct{})
	close(shrunk)
	assert.True(t, p.pollWait(context.Background(), shrunk), "a shrink wakes the worker to retire")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assert.False(t, p.pollWait(ctx, nil), "a canceled context ends the worker")

	p.Halt()
	assert.False(t, p.pollWait(context.Background(), nil), "a halted pool ends the worker")
}

func TestWorkerPool_RunHeldClaimsNothingUntilHalted(t *testing.T) {
	setupSchedulerDataDir(t)
	p, q := newAlphaPool(t)
	job, err := q.Enqueue("alpha/daily", "alpha", "hello", "", 1, "", "")
	require.NoError(t, err)

	p.held.Store(true)
	p.Start(context.Background())
	time.Sleep(50 * time.Millisecond)
	p.Stop()
	assert.Equal(t, domain.JobStatusPending, readJob(t, job.ID).Status, "a held pool leaves queued work alone")
}

func TestWorkerPool_RunLogsClaimErrorsAndKeepsPolling(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	// A jobs "directory" that is a file cannot be listed, so every claim fails.
	agentDir := filepath.Join(store.DataDir(), store.DirAgents, "broken")
	require.NoError(t, os.MkdirAll(agentDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(agentDir, "jobs"), []byte("x"), 0o600))
	p, _ := newAlphaPool(t)

	p.Start(context.Background())
	assert.Eventually(t, func() bool { return strings.Contains(logs(), "worker: claim error") }, 10*time.Second, 10*time.Millisecond)
	done := make(chan struct{})
	go func() {
		p.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the polling worker did not stop")
	}
}

func TestWorkerPool_HeartbeatJobRenewsLease(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	p, q := newAlphaPool(t)
	_, err := q.Enqueue("alpha/daily", "alpha", "hello", "", 1, "", "")
	require.NoError(t, err)
	job, err := q.Claim()
	require.NoError(t, err)
	claimedAt := *job.LockedAt

	beat := func(ctx context.Context, jobID string, until func() bool) {
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			p.heartbeatJob(ctx, jobID, time.Millisecond, stop)
		}()
		assert.Eventually(t, until, 10*time.Second, time.Millisecond)
		close(stop)
		<-done
	}
	beat(context.Background(), job.ID, func() bool { return readJob(t, job.ID).LockedAt.After(claimedAt) })
	beat(context.Background(), "job_missing", func() bool { return strings.Contains(logs(), "job: heartbeat failed") })

	// A canceled job ends its heartbeat too.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.heartbeatJob(ctx, job.ID, time.Hour, make(chan struct{}))
}

func TestWorkerPool_ExecuteJob_RecordsEveryStreamEvent(t *testing.T) {
	setupSchedulerDataDir(t)
	p, q := newAlphaPool(t)
	var delivered []string
	p.SetTaskOutputDelivery(func(_ domain.OutputSource, _, _, text string) (*domain.JobDelivery, error) {
		delivered = append(delivered, text)
		return nil, errors.New("channel down")
	})
	boom := errors.New("provider exploded")
	p.runPrompt = scriptedPrompt(nil,
		agent.StreamEvent{Type: agent.StreamEventStatus, Text: "thinking"},
		agent.StreamEvent{Type: agent.StreamEventTool, Tool: &agent.ToolEvent{Name: "web_search"}},
		agent.StreamEvent{Type: agent.StreamEventTool, Tool: &agent.ToolEvent{Name: "web_search", Done: true}},
		agent.StreamEvent{Type: agent.StreamEventMedia, MediaURL: "https://example.test/chart.png"},
		agent.StreamEvent{Type: agent.StreamEventText, Text: "Here is the digest."},
		agent.StreamEvent{Type: agent.StreamEventError, Err: boom},
	)
	job, err := q.Enqueue("alpha/daily", "alpha", "hello", "session:ops", 1, "", "")
	require.NoError(t, err)

	err = p.executeJob(context.Background(), job)
	assert.ErrorIs(t, err, boom)
	output := readJob(t, job.ID).Output
	assert.Contains(t, output, "status: thinking")
	assert.Contains(t, output, "media: https://example.test/chart.png")
	assert.Contains(t, output, "error: provider exploded")
	assert.Equal(t, []string{"Here is the digest."}, delivered, "a failed delivery is still attempted once")
}

func TestWorkerPool_ExecuteJob_StalledRunStopsSession(t *testing.T) {
	setupSchedulerDataDir(t)
	p, q := newAlphaPool(t)
	stalled := &jobStalledError{idle: time.Minute, started: true}
	p.runPrompt = scriptedPrompt(stalled, agent.StreamEvent{Type: agent.StreamEventText, Text: "partial"})
	var delivered []string
	p.SetTaskOutputDelivery(func(_ domain.OutputSource, _, _, text string) (*domain.JobDelivery, error) {
		delivered = append(delivered, text)
		return nil, nil
	})
	job, err := q.Enqueue("alpha/daily", "alpha", "hello", "session:ops", 1, "", "")
	require.NoError(t, err)

	err = p.executeJob(context.Background(), job)
	var got *jobStalledError
	require.ErrorAs(t, err, &got)
	assert.Contains(t, readJob(t, job.ID).Output, "error: run timed out: no output received for 1m0s")
	assert.Equal(t, []string{"partial"}, delivered, "a stalled run still reports what it did")
}

func TestWorkerPool_ExecuteJob_RunErrorEndsTheRun(t *testing.T) {
	setupSchedulerDataDir(t)
	p, q := newAlphaPool(t)
	failed := errors.New("could not start the run")
	p.runPrompt = scriptedPrompt(failed, agent.StreamEvent{Type: agent.StreamEventStatus, Text: "starting"})
	job, err := q.Enqueue("alpha/daily", "alpha", "hello", "", 1, "", "")
	require.NoError(t, err)

	assert.ErrorIs(t, p.executeJob(context.Background(), job), failed)
	assert.Empty(t, readJob(t, job.ID).Output, "a run that failed to run records no output")
}

func TestWorkerPool_ExecuteJob_UnreadableSessionAndFailedReply(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	p, q := newAlphaPool(t)
	sess, err := agent.EnsureTaskSession("alpha", "daily")
	require.NoError(t, err)
	// Mid-run the session's history becomes unreadable and unwritable.
	p.runPrompt = func(_ context.Context, _ time.Duration, _ func(context.Context, agent.StreamConsumer), handle agent.StreamConsumer) error {
		path := store.SessionPath("alpha", sess.ID)
		require.NoError(t, os.Remove(path))
		require.NoError(t, os.MkdirAll(path, 0o700))
		handle(agent.StreamEvent{Type: agent.StreamEventText, Text: "done"})
		return nil
	}
	job, err := q.Enqueue("alpha/daily", "alpha", "hello", "", 1, "alpha", sess.ID)
	require.NoError(t, err)

	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, sess.ID, job.SessionID)
	assert.Contains(t, readJob(t, job.ID).Output, "error collecting tool logs")
	assert.Contains(t, logs(), "job: failed to send reply to session")
}

func TestWorkerPool_ExecuteJob_UnsavedJobLogsPersistFailures(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	p, _ := newAlphaPool(t)

	// A script run's logs, and a prompt run's, cannot be saved for a job the
	// queue lost, but the run still ends with its own result.
	script := unsavedJob("alpha/lua")
	script.TaskType, script.Script = "script", `print("hi")`
	require.NoError(t, p.executeJob(context.Background(), script))

	p.runPrompt = scriptedPrompt(nil, agent.StreamEvent{Type: agent.StreamEventStatus, Text: "working"})
	require.NoError(t, p.executeJob(context.Background(), unsavedJob("alpha/daily")))
	assert.Equal(t, 2, strings.Count(logs(), "job: failed to persist output"))
	assert.Contains(t, logs(), "job: failed to persist session")
}

func TestWorkerPool_ExecuteProjectJob_UnsavedJobLogsPersistFailures(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	p, _ := newAlphaPool(t, config.TaskConfig{Name: "triage", Type: "project", Project: "o/r", Prompt: "Triage", Target: "session:ops"})
	var prompt string
	p.projectRunner = func(_ context.Context, run ProjectRun) (string, error) {
		prompt = run.Prompt
		run.RecordLog("Running: gh issue list\n")
		return "Filed #12.", nil
	}
	p.SetTaskOutputDelivery(func(domain.OutputSource, string, string, string) (*domain.JobDelivery, error) {
		return &domain.JobDelivery{Target: "session:ops", Status: domain.DeliveryFailed}, errors.New("channel down")
	})
	job := unsavedJob("alpha/triage")
	job.TaskType, job.OutputChannel = "project", "session:ops"
	job.ResumeNote, job.ScriptError = "Resume where you left off.", "earlier script failure"

	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, "Resume where you left off.\n\nTriage", prompt)
	assert.Empty(t, job.Transcript, "an unsaved transcript is not kept on the job")
	assert.Empty(t, job.ScriptError, "the earlier script error is cleared")
	for _, msg := range []string{
		"job: failed to clear resume note",
		"job: failed to persist project task transcript",
		"job: failed to persist script error",
		"job: failed to persist output",
		"job: failed to record output delivery",
		"job: failed to deliver project task output",
	} {
		assert.Contains(t, logs(), msg)
	}
}

func TestWorkerPool_RunCompiledPrompt_ReportAndPersistFailures(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	precompile := true
	p, _ := newAlphaPool(t, config.TaskConfig{Name: "digest", Every: "1h", Prompt: "Post the digest", Precompile: &precompile})
	p.taskCompiler = func(context.Context, string, string) (string, error) { return `print("digest ready")`, nil }
	var reported []string
	p.scriptReporter = func(agentName, taskName string, err error) error {
		reported = append(reported, agentName+"/"+taskName)
		return errors.New("stats store down")
	}
	job := unsavedJob("alpha/digest")
	cfg, _ := p.agents.Get("alpha")

	logsOut, handled, err := p.runCompiledPrompt(context.Background(), job, cfg.Config(), nil)
	require.NoError(t, err)
	assert.True(t, handled)
	assert.Contains(t, logsOut, "running the precompiled script")
	assert.Equal(t, []string{"alpha/digest"}, reported)
	assert.Contains(t, logs(), "job: failed to record precompiled script result")
	assert.Contains(t, logs(), "job: failed to persist output")
}

func TestWorkerPool_SkipReplyForUnsavedJob(t *testing.T) {
	setupSchedulerDataDir(t)
	logs := captureLogs(t)
	p, _ := newAlphaPool(t)
	job := unsavedJob("alpha/daily")
	job.OutputChannel = "session:ops"
	agent.SkipReply(job.ID, "nothing new")

	assert.True(t, p.skipReply(job))
	require.NotNil(t, job.Delivery)
	assert.Equal(t, domain.DeliverySkipped, job.Delivery.Status)
	assert.Equal(t, "nothing new", job.Delivery.Message)
	assert.Contains(t, logs(), "job: failed to record skipped reply")
}

func TestWorkflowOverridesBalancesModelLists(t *testing.T) {
	cfg := &config.AgentConfig{Name: "alpha", Tasks: []config.TaskConfig{{
		Name: "triage", Trigger: config.TriggerMessage, Channel: "team",
		Model: config.Models("anthropic/opus", "openai/gpt"), ModelBalance: config.ModelBalanceRoundRobin,
	}}}
	job := &domain.Job{TaskID: "alpha/triage", TriggerContext: &domain.TriggerContext{Entry: "C1"}}

	got := workflowOverrides(job, cfg, []string{"google/gemini"})
	require.Contains(t, []string{"anthropic/opus", "openai/gpt"}, got.Model)
	other := "openai/gpt"
	if got.Model == other {
		other = "anthropic/opus"
	}
	assert.Equal(t, []string{other, "google/gemini"}, got.Fallbacks, "the other model runs ahead of the agent's fallbacks")
}
