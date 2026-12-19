package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/schedule"
)

// failingJobs is a job store whose calls fail with the errors set on it and
// otherwise reach the real queue.
type failingJobs struct {
	*JobQueue
	enqueueErr, startErr, triggerErr, contextErr, listErr, cancelErr error
}

func (f *failingJobs) EnqueueWithType(taskID, taskType, agentID, prompt, script, outputChannel string, maxRetries int, replyAgentID, replySessionID string) (*domain.Job, error) {
	if f.enqueueErr != nil {
		return nil, f.enqueueErr
	}
	return f.JobQueue.EnqueueWithType(taskID, taskType, agentID, prompt, script, outputChannel, maxRetries, replyAgentID, replySessionID)
}

func (f *failingJobs) StartImmediateWithType(taskID, taskType, agentID, prompt, script, outputChannel string, replyAgentID, replySessionID string) (*domain.Job, error) {
	if f.startErr != nil {
		return nil, f.startErr
	}
	return f.JobQueue.StartImmediateWithType(taskID, taskType, agentID, prompt, script, outputChannel, replyAgentID, replySessionID)
}

func (f *failingJobs) SetTrigger(id, trigger string) error {
	if f.triggerErr != nil {
		return f.triggerErr
	}
	return f.JobQueue.SetTrigger(id, trigger)
}

func (f *failingJobs) SetTriggerContext(id string, tc *domain.TriggerContext) error {
	if f.contextErr != nil {
		return f.contextErr
	}
	return f.JobQueue.SetTriggerContext(id, tc)
}

func (f *failingJobs) List(taskID string) ([]domain.Job, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.JobQueue.List(taskID)
}

func (f *failingJobs) Cancel(id string) error {
	if f.cancelErr != nil {
		return f.cancelErr
	}
	return f.JobQueue.Cancel(id)
}

// newBranchScheduler returns a scheduler on a fresh data dir whose job store
// is a failingJobs over its real queue. Nothing is started, so queued jobs
// stay queued.
func newBranchScheduler(t *testing.T) (*Scheduler, *failingJobs) {
	t.Helper()
	setupSchedulerDataDir(t)
	s, err := New(agent.NewManager(nil), 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	jobs := &failingJobs{JobQueue: s.queue}
	s.jobs = jobs
	return s, jobs
}

// addTask registers tc under key without arming any trigger.
func addTask(s *Scheduler, key string, tc config.TaskConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[key] = tc
}

func fire(s *Scheduler, key string, spec schedule.Spec, trigger *domain.TriggerContext) *domain.Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fireLocked(key, spec, "watch", time.Time{}, trigger)
}

func TestNew_ReportsFileWatcherFailure(t *testing.T) {
	setupSchedulerDataDir(t)
	orig := newFileWatcher
	t.Cleanup(func() { newFileWatcher = orig })
	newFileWatcher = func() (*FileWatcher, error) { return nil, errors.New("too many watchers") }

	s, err := New(agent.NewManager(nil), 1)
	assert.Nil(t, s)
	assert.ErrorContains(t, err, "creating file watcher: too many watchers")
}

func TestArmLocked_RunOncePastStartIsNotArmed(t *testing.T) {
	s, _ := newBranchScheduler(t)
	spec, err := schedule.Parse(schedule.Fields{StartAt: time.Now().Add(-time.Hour).Format(time.RFC3339), RunOnce: true})
	require.NoError(t, err)

	s.mu.Lock()
	s.armLocked("alpha/once", spec, false)
	_, armed := s.armed["alpha/once"]
	s.mu.Unlock()
	assert.False(t, armed, "a run-once trigger with no future fire stays unarmed")
}

func TestOnTimer_LateTimerSettlesMissedFireAndRearms(t *testing.T) {
	s, _ := newBranchScheduler(t)
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name:  "alpha",
		Tasks: []config.TaskConfig{{Name: "hourly", Prompt: "p", Every: "1h"}},
	}}}
	s.Reconcile(cfg)

	s.mu.Lock()
	a := s.armed["alpha/hourly"]
	require.NotNil(t, a)
	late := a.next.Add(3 * time.Hour)
	s.now = func() time.Time { return late }
	gen := a.gen
	s.mu.Unlock()

	s.onTimer("alpha/hourly", gen)

	s.mu.Lock()
	rearmed := s.armed["alpha/hourly"]
	s.mu.Unlock()
	require.NotNil(t, rearmed)
	assert.True(t, rearmed.next.After(late), "the next fire is after the late wake")
	assert.Equal(t, domain.TaskRunMissed, lastRun(t, s, "alpha/hourly").Status, "the slept-through fire is missed, not run")
	jobs, err := s.queue.List("alpha/hourly")
	require.NoError(t, err)
	assert.Empty(t, jobs)
}

func TestFireFromWatch_UnknownTaskEnqueuesNothing(t *testing.T) {
	s, _ := newBranchScheduler(t)

	s.fireFromWatch("alpha/gone")

	jobs, err := s.queue.List("")
	require.NoError(t, err)
	assert.Empty(t, jobs)
	assert.Empty(t, s.state.get("alpha/gone").History)
}

func TestFireLocked_EnqueueFailureRecordsFailedRun(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	addTask(s, "alpha/report", config.TaskConfig{Name: "report", Prompt: "p"})
	jobs.enqueueErr = errors.New("disk full")

	job := fire(s, "alpha/report", schedule.Spec{}, nil)

	assert.Nil(t, job)
	run := lastRun(t, s, "alpha/report")
	assert.Equal(t, domain.TaskRunFailed, run.Status)
	assert.Equal(t, "disk full", run.Summary)
	assert.Empty(t, run.JobID)
}

func TestFireLocked_TriggerRecordingFailuresKeepTheQueuedJob(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	addTask(s, "alpha/flow", config.TaskConfig{Name: "flow", Prompt: "p"})
	jobs.triggerErr = errors.New("trigger write failed")
	jobs.contextErr = errors.New("context write failed")

	job := fire(s, "alpha/flow", schedule.Spec{}, &domain.TriggerContext{Channel: "slack"})

	require.NotNil(t, job)
	assert.Empty(t, job.Trigger, "a trigger that was not recorded is not reported")
	assert.Nil(t, job.TriggerContext)
	run := lastRun(t, s, "alpha/flow")
	assert.Equal(t, domain.TaskRunQueued, run.Status)
	assert.Equal(t, job.ID, run.JobID)
	persisted := readJob(t, job.ID)
	assert.Equal(t, domain.JobStatusPending, persisted.Status)
	assert.Empty(t, persisted.Trigger)
}

func TestFireLocked_RecordsTriggerContext(t *testing.T) {
	s, _ := newBranchScheduler(t)
	addTask(s, "alpha/flow", config.TaskConfig{Name: "flow", Prompt: "p"})
	tc := &domain.TriggerContext{Channel: "slack"}

	job := fire(s, "alpha/flow", schedule.Spec{}, tc)

	require.NotNil(t, job)
	assert.Equal(t, "watch", job.Trigger)
	assert.Same(t, tc, job.TriggerContext)
	persisted := readJob(t, job.ID)
	require.NotNil(t, persisted.TriggerContext)
	assert.Equal(t, "slack", persisted.TriggerContext.Channel)
}

func TestHasActiveJob_ListFailureDoesNotSkipFire(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	addTask(s, "alpha/report", config.TaskConfig{Name: "report", Prompt: "p"})
	jobs.listErr = errors.New("unreadable jobs")

	job := fire(s, "alpha/report", schedule.Spec{Overlap: schedule.OverlapSkip}, nil)

	require.NotNil(t, job)
	assert.Equal(t, domain.TaskRunQueued, lastRun(t, s, "alpha/report").Status)
}

func TestHasActiveJob_FinishedJobsDoNotBlockSkipOverlap(t *testing.T) {
	s, _ := newBranchScheduler(t)
	addTask(s, "alpha/report", config.TaskConfig{Name: "report", Prompt: "p"})
	done, err := s.queue.Enqueue("alpha/report", "alpha", "p", "", 1, "", "")
	require.NoError(t, err)
	require.NoError(t, s.queue.Complete(done.ID))

	job := fire(s, "alpha/report", schedule.Spec{Overlap: schedule.OverlapSkip}, nil)

	require.NotNil(t, job, "a completed run is not active")
	assert.NotEqual(t, done.ID, job.ID)
}

func TestReconcileStranded_ListFailureLeavesHistory(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	s.state.update("alpha/report", func(st *taskState) {
		st.addRun(domain.TaskRun{JobID: "job_missing", Status: domain.TaskRunQueued})
	})
	jobs.listErr = errors.New("unreadable jobs")

	s.reconcileStranded()

	assert.Equal(t, domain.TaskRunQueued, lastRun(t, s, "alpha/report").Status, "nothing is settled without the job list")
}

func TestReconcileStranded_FailedJobTakesItsError(t *testing.T) {
	s, _ := newBranchScheduler(t)
	job, err := s.queue.Enqueue("alpha/report", "alpha", "p", "", 1, "", "")
	require.NoError(t, err)
	require.NoError(t, s.queue.updateJob(job.ID, func(j *domain.Job) bool {
		j.Status = domain.JobStatusFailed
		j.Error = "\nmodel unavailable\nstack trace"
		return true
	}))
	s.state.update("alpha/report", func(st *taskState) {
		st.addRun(domain.TaskRun{JobID: job.ID, Status: domain.TaskRunRunning, Summary: "working"})
	})

	s.reconcileStranded()

	run := lastRun(t, s, "alpha/report")
	assert.Equal(t, domain.TaskRunFailed, run.Status)
	assert.Equal(t, "model unavailable", run.Summary)
}

func TestListTasks_SkipsMalformedKeysAndSortsByAgent(t *testing.T) {
	s, _ := newBranchScheduler(t)
	summarized := config.TaskConfig{Name: "report", Prompt: "write the report", Summary: " Writes the report "}
	summarized.SummaryKey = config.TaskSummaryKey(summarized)
	stale := config.TaskConfig{Name: "digest", Prompt: "new prompt", Summary: "old summary", SummaryKey: "outdated"}
	addTask(s, "beta/report", summarized)
	addTask(s, "alpha/digest", stale)
	addTask(s, "malformed", config.TaskConfig{Name: "malformed", Prompt: "p"})

	tasks := s.ListTasks()

	require.Len(t, tasks, 2, "a key without an agent is not listed")
	assert.Equal(t, "alpha/digest", tasks[0].ID)
	assert.Empty(t, tasks[0].Summary, "a summary of an older prompt is not shown")
	assert.Equal(t, "beta/report", tasks[1].ID)
	assert.Equal(t, "Writes the report", tasks[1].Summary)
}

func TestPreview_ReturnsUpcomingFires(t *testing.T) {
	s, _ := newBranchScheduler(t)
	addTask(s, "alpha/hourly", config.TaskConfig{Name: "hourly", Prompt: "p", Every: "1h"})
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }

	fires, err := s.Preview("hourly", 3)

	require.NoError(t, err)
	require.Len(t, fires, 3)
	assert.True(t, fires[0].After(now))
	assert.Equal(t, time.Hour, fires[1].Sub(fires[0]))
	assert.Equal(t, time.Hour, fires[2].Sub(fires[1]))
}

func TestUpcoming_SkipsOverdueFires(t *testing.T) {
	s, _ := newBranchScheduler(t)
	spec, err := schedule.Parse(schedule.Fields{Every: "1h"})
	require.NoError(t, err)
	now := s.now()
	s.mu.Lock()
	s.armed["alpha/overdue"] = &armed{spec: spec, next: now.Add(-time.Hour), timer: time.NewTimer(time.Hour)}
	s.armed["alpha/soon"] = &armed{spec: spec, next: now.Add(time.Minute), timer: time.NewTimer(time.Hour)}
	s.mu.Unlock()

	runs := s.Upcoming(10, 2)

	require.Len(t, runs, 2)
	for _, r := range runs {
		assert.Equal(t, "alpha/soon", r.TaskID, "an overdue fire is not upcoming")
	}
}

func TestTrigger_StartFailureIsReturned(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	addTask(s, "alpha/report", config.TaskConfig{Name: "report", Prompt: "p"})
	jobs.startErr = errors.New("disk full")

	job, err := s.Trigger("report")

	assert.Nil(t, job)
	assert.EqualError(t, err, "disk full")
	assert.Empty(t, s.state.get("alpha/report").History, "a run that never started is not recorded")
}

func TestTrigger_TriggerRecordingFailureStillRuns(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	addTask(s, "alpha/report", config.TaskConfig{Name: "report", Prompt: "p"})
	jobs.triggerErr = errors.New("trigger write failed")

	job, err := s.Trigger("alpha/report")

	require.NoError(t, err)
	require.NotNil(t, job)
	assert.Empty(t, job.Trigger)
	run := lastRun(t, s, "alpha/report")
	assert.Equal(t, "manual", run.Reason)
	assert.Equal(t, job.ID, run.JobID)
}

func TestStopJobs_CancelFailureReturnsCountSoFar(t *testing.T) {
	s, jobs := newBranchScheduler(t)
	_, err := s.queue.Enqueue("alpha/report", "alpha", "p", "", 1, "", "")
	require.NoError(t, err)
	jobs.cancelErr = errors.New("cancel failed")

	stopped, err := s.StopJobs("alpha/report")

	assert.EqualError(t, err, "cancel failed")
	assert.Zero(t, stopped)
}

func TestStopJobs_StopsRunningJobByFullTaskKey(t *testing.T) {
	s, _ := newBranchScheduler(t)
	job, err := s.queue.StartImmediate("gamma/daily", "gamma", "p", "", "", "")
	require.NoError(t, err)
	other, err := s.queue.StartImmediate("gamma/nightly", "gamma", "p", "", "", "")
	require.NoError(t, err)
	startFakeRun(t, s.pool, job)
	startFakeRun(t, s.pool, other)

	stopped, err := s.StopJobs("gamma/daily")

	require.NoError(t, err)
	assert.Equal(t, 1, stopped)
	assert.Eventually(t, func() bool { return readJob(t, job.ID).Status == domain.JobStatusCanceled }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, domain.JobStatusInProgress, readJob(t, other.ID).Status)
}

func TestReconcile_WatchHandlerQueuesRun(t *testing.T) {
	s, _ := newBranchScheduler(t)
	s.Reconcile(&config.Config{Agents: []config.AgentConfig{{
		Name:  "alpha",
		Tasks: []config.TaskConfig{{Name: "onchange", Prompt: "p", Watch: "*.txt"}},
	}}})
	s.watch.mu.Lock()
	entry, ok := s.watch.handlers["alpha/onchange"]
	s.watch.mu.Unlock()
	require.True(t, ok)

	entry.fn("notes.txt")

	jobs, err := s.queue.List("alpha/onchange")
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	assert.Equal(t, "watch", jobs[0].Trigger)
	assert.Equal(t, domain.TaskRunQueued, lastRun(t, s, "alpha/onchange").Status)
}
