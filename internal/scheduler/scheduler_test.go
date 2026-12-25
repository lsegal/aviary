package scheduler

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func setupSchedulerDataDir(t *testing.T) {
	t.Helper()
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	err := store.EnsureDirs()
	assert.NoError(t, err)

}

func TestNewIDAndTaskKey(t *testing.T) {
	id := newID("job")
	assert.True(t, strings.HasPrefix(id, "job_"))
	assert.False(t, strings.Contains(id, "."))
	got := taskKey("agentA", "task1")
	assert.Equal(t, "agentA/task1", got)

}

func TestJobQueue_EnqueueClaimCompleteAndList(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	job, err := q.Enqueue("taskA", "a", "hello", "", 0, "", "")
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusPending, job.Status)
	assert.Equal(t, defaultRetries, job.MaxRetries)

	claimed, err := q.Claim()
	assert.NoError(t, err)
	assert.NotNil(t, claimed)
	assert.Equal(t, domain.JobStatusInProgress, claimed.Status)
	assert.Equal(t, 1, claimed.Attempts)
	assert.NotNil(t, claimed.LockedAt)
	err = q.Complete(claimed.ID)
	assert.NoError(t, err)

	jobs, err := q.List("taskA")
	assert.NoError(t, err)
	assert.Len(t, jobs, 1)
	assert.Equal(t, domain.JobStatusCompleted, jobs[0].Status)

	all, err := q.List("")
	assert.NoError(t, err)
	assert.Equal(t, 1, len(all))

}

func TestJobQueue_Cancel(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	job, err := q.Enqueue("taskCancel", "a", "hello", "", 0, "", "")
	assert.NoError(t, err)
	err = q.Cancel(job.ID)
	assert.NoError(t, err)

	persisted, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusCanceled, persisted.Status)

}

func TestJobQueue_FailWithRetryThenFailTerminal(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	job, err := q.Enqueue("taskB", "b", "go", "", 2, "", "")
	assert.NoError(t, err)

	first, err := q.Claim()
	assert.NoError(t, err)
	assert.NotNil(t, first)
	err = q.Fail(first.ID, errors.New("boom1"))
	assert.NoError(t, err)

	afterFirst, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusPending, afterFirst.Status)
	assert.NotNil(t, afterFirst.NextRetryAt)

	next := time.Now().Add(-time.Second)
	afterFirst.NextRetryAt = &next
	err = store.WriteJSON(store.JobPath(job.AgentID, job.ID), &afterFirst)
	assert.NoError(t, err)

	second, err := q.Claim()
	assert.NoError(t, err)
	assert.NotNil(t, second)
	err = q.Fail(second.ID, errors.New("boom2"))
	assert.NoError(t, err)

	afterSecond, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusFailed, afterSecond.Status)
	assert.Equal(t, "boom2", afterSecond.Error, "the failure reason is kept for the run details panel")

}

// A failure's agent output and bug report are stored beside its short
// message, never inside it, and cleared when the job completes (#1122).
func TestJobQueue_FailKeepsRunFailureDetailsApart(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	job, err := q.Enqueue("taskF", "f", "go", "", 0, "", "")
	assert.NoError(t, err)
	claimed, err := q.Claim()
	assert.NoError(t, err)
	assert.NotNil(t, claimed)
	failure := &domain.RunFailure{Err: errors.New("agent failed: exit status 1"), Output: "last line", BugReportURL: "https://github.com/o/r/issues/new?body=x"}
	assert.NoError(t, q.Fail(claimed.ID, fmt.Errorf("wrapped: %w", failure)))

	failed, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, "wrapped: agent failed: exit status 1", failed.Error)
	assert.Equal(t, "last line", failed.ErrorOutput)
	assert.Equal(t, failure.BugReportURL, failed.BugReportURL)

	assert.NoError(t, q.Complete(job.ID))
	completed, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Empty(t, completed.Error)
	assert.Empty(t, completed.ErrorOutput)
	assert.Empty(t, completed.BugReportURL)
}

func TestJobQueue_RecoverStuck(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	job := domain.Job{
		ID:         newID("job"),
		TaskID:     "taskC",
		AgentID:    "c",
		Prompt:     "run",
		Status:     domain.JobStatusInProgress,
		Attempts:   1,
		MaxRetries: 3,
		CreatedAt:  time.Now().Add(-10 * time.Minute),
		UpdatedAt:  time.Now().Add(-10 * time.Minute),
	}
	lockedAt := time.Now().Add(-lockTimeout - time.Second)
	job.LockedAt = &lockedAt
	err := store.WriteJSON(store.JobPath(job.AgentID, job.ID), &job)
	assert.NoError(t, err)

	q.RecoverStuck()

	recovered, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusPending, recovered.Status)
	assert.Nil(t, recovered.LockedAt)

}

func TestJobQueue_RecoverStuck_RecoversRecentInProgress(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	now := time.Now()
	job := domain.Job{
		ID:         newID("job"),
		TaskID:     "taskRecent",
		AgentID:    "recent",
		Prompt:     "run",
		Status:     domain.JobStatusInProgress,
		Attempts:   1,
		MaxRetries: 3,
		CreatedAt:  now,
		UpdatedAt:  now,
		LockedAt:   &now,
	}
	err := store.WriteJSON(store.JobPath(job.AgentID, job.ID), &job)
	assert.NoError(t, err)

	q.RecoverStuck()

	recovered, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusPending, recovered.Status)
	assert.Nil(t, recovered.LockedAt)
}

func TestJobQueue_RecoverStuck_ExhaustedJobFailsInsteadOfRequeueing(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	now := time.Now()
	job := domain.Job{
		ID:         newID("job"),
		TaskID:     "taskExhausted",
		AgentID:    "exhausted",
		Prompt:     "run",
		Status:     domain.JobStatusInProgress,
		Attempts:   1,
		MaxRetries: 1,
		CreatedAt:  now,
		UpdatedAt:  now,
		LockedAt:   &now,
	}
	err := store.WriteJSON(store.JobPath(job.AgentID, job.ID), &job)
	assert.NoError(t, err)

	q.RecoverStuck()

	recovered, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusFailed, recovered.Status)
	assert.Nil(t, recovered.LockedAt)
}

func TestFileWatcher_AddStartAndRemove(t *testing.T) {
	fw, err := NewFileWatcher()
	assert.NoError(t, err)

	tmp := t.TempDir()
	glob := filepath.Join(tmp, "*.txt")
	triggered := make(chan string, 1)
	fw.Add("watch1", glob, func(path string) {
		select {
		case triggered <- path:
		default:
		}
	})

	_, ok := fw.handlers["watch1"]
	assert.True(t, ok)

	go fw.Start()
	t.Cleanup(fw.Stop)

	path := filepath.Join(tmp, "event.txt")
	err = os.WriteFile(path, []byte("hello"), 0o644)
	assert.NoError(t, err)

	select {
	case got := <-triggered:
		assert.Equal(t, path, got)
	case <-time.After(3 * time.Second):
		assert.FailNow(t, "timeout")
	}

	fw.Remove("watch1")
	_, ok = fw.handlers["watch1"]
	assert.False(t, ok)

}

func TestFileWatcher_StopWithoutStartClosesWatcher(t *testing.T) {
	fw, err := NewFileWatcher()
	require.NoError(t, err)

	fw.Stop()
	fw.Stop()

	assert.ErrorIs(t, fw.watcher.Add(t.TempDir()), fsnotify.ErrClosed)
}

func TestScheduler_NewStartStopAndReconcile(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)
	assert.NotNil(t, s.Queue())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	t.Cleanup(s.Stop)

	watchDir := t.TempDir()
	cfg := &config.Config{
		Agents: []config.AgentConfig{
			{
				Name: "alpha",
				Tasks: []config.TaskConfig{
					{Name: "cronTask", Schedule: "*/1 * * * * *", Prompt: "tick"},
					{Name: "watchTask", Watch: filepath.Join(watchDir, "*.md"), Prompt: "watch"},
				},
			},
		},
	}
	s.Reconcile(cfg)
	assert.Equal(t, 2, len(s.tasks))
	_, ok := s.armed["alpha/cronTask"]
	assert.True(t, ok)

	_, ok = s.watch.handlers["alpha/watchTask"]
	assert.True(t, ok)

	s.Reconcile(&config.Config{})
	assert.Len(t, s.tasks, 0)
	assert.Len(t, s.armed, 0)
	assert.Len(t, s.watch.handlers, 0)

}

func TestScheduler_Reconcile_ResolvesRelativeWatchAgainstAgentDir(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)
	t.Cleanup(s.Stop)

	cfg := &config.Config{
		Agents: []config.AgentConfig{
			{
				Name: "alpha",
				Tasks: []config.TaskConfig{
					{Name: "watchTask", Watch: filepath.Join("docs", "*.md"), Prompt: "watch"},
				},
			},
		},
	}

	s.Reconcile(cfg)

	entry, ok := s.watch.handlers["alpha/watchTask"]
	assert.True(t, ok)
	assert.Equal(t, filepath.Join(store.AgentDir("alpha"), "docs", "*.md"), entry.glob)
	assert.Equal(t, filepath.Join("docs", "*.md"), s.tasks["alpha/watchTask"].Watch)
}

func TestScheduler_RunOnceStartAt_EnqueuesSingleJob(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)

	t.Cleanup(s.Stop)

	startAt := time.Now().UTC().Add(250 * time.Millisecond).Format(time.RFC3339)
	cfg := &config.Config{
		Agents: []config.AgentConfig{{
			Name: "alpha",
			Tasks: []config.TaskConfig{{
				Name:    "once",
				RunOnce: true,
				StartAt: startAt,
				Prompt:  "ping",
			}},
		}},
	}
	s.Reconcile(cfg)

	time.Sleep(1200 * time.Millisecond)
	jobs, err := s.Queue().List("alpha/once")
	assert.NoError(t, err)
	assert.Equal(t, 1, len(jobs))

	time.Sleep(1200 * time.Millisecond)
	jobs, err = s.Queue().List("alpha/once")
	assert.NoError(t, err)
	assert.Equal(t, 1, len(jobs))

}

func TestScheduler_DelayedCronStart(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)

	t.Cleanup(s.Stop)

	startAt := time.Now().UTC().Truncate(time.Second).Add(3 * time.Second)
	cfg := &config.Config{
		Agents: []config.AgentConfig{{
			Name: "alpha",
			Tasks: []config.TaskConfig{{
				Name:     "delayed",
				Schedule: "*/1 * * * * *",
				StartAt:  startAt.Format(time.RFC3339),
				Prompt:   "tick",
			}},
		}},
	}
	s.Reconcile(cfg)

	var jobs []domain.Job
	require.Eventually(t, func() bool {
		var err error
		jobs, err = s.Queue().List("alpha/delayed")
		return err == nil && len(jobs) > 0
	}, 30*time.Second, 10*time.Millisecond)

	// The cron fires on whole seconds, so a fire that ignored StartAt would be
	// at least a second early. The half second allows for clock adjustments.
	for _, job := range jobs {
		assert.False(t, job.CreatedAt.Before(startAt.Add(-500*time.Millisecond)),
			"job created at %s, before StartAt %s", job.CreatedAt, startAt)
	}
}

func TestScheduler_RunOnceCron_OnlyEnqueuesOneJob(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)

	t.Cleanup(s.Stop)

	cfg := &config.Config{
		Agents: []config.AgentConfig{{
			Name: "alpha",
			Tasks: []config.TaskConfig{{
				Name:     "oncecron",
				Schedule: "*/1 * * * * *",
				RunOnce:  true,
				Prompt:   "tick",
			}},
		}},
	}
	s.Reconcile(cfg)

	time.Sleep(3200 * time.Millisecond)
	jobs, err := s.Queue().List("alpha/oncecron")
	assert.NoError(t, err)
	assert.Equal(t, 1, len(jobs))

}

func TestScheduler_ListTasksReturnsConfiguredDefinitions(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)

	t.Cleanup(s.Stop)

	startAt := time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339)
	cfg := &config.Config{
		Agents: []config.AgentConfig{{
			Name: "alpha",
			Tasks: []config.TaskConfig{
				{
					Name:     "daily",
					Schedule: "0 0 10 * * *",
					StartAt:  startAt,
					RunOnce:  true,
					Prompt:   "send report",
					Target:   "slack:alerts:C999",
				},
				{
					Name:   "watch-docs",
					Watch:  "./docs/**/*.md",
					Prompt: "summarize changes",
				},
			},
		}},
	}
	s.Reconcile(cfg)

	tasks := s.ListTasks()
	assert.Equal(t, 2, len(tasks))
	assert.Equal(t, "alpha/daily", tasks[0].ID)
	assert.Equal(t, "alpha", tasks[0].AgentName)
	assert.Equal(t, "daily", tasks[0].Name)
	assert.Equal(t, domain.TriggerTypeCron, tasks[0].TriggerType)
	assert.Equal(t, "0 0 10 * * *", tasks[0].Schedule)
	assert.NotNil(t, tasks[0].StartAt)
	assert.Equal(t, "slack:alerts:C999", tasks[0].Target)
	assert.True(t, tasks[0].RunOnce)
	assert.Equal(t, "alpha/watch-docs", tasks[1].ID)
	assert.Equal(t, domain.TriggerTypeWatch, tasks[1].TriggerType)
	assert.Equal(t, "./docs/**/*.md", tasks[1].Watch)

}

func TestScheduler_ReconcileIgnoresDisabledTasks(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)

	s, err := New(mgr, 1)
	assert.NoError(t, err)

	t.Cleanup(s.Stop)

	disabled := false
	cfg := &config.Config{
		Agents: []config.AgentConfig{{
			Name: "alpha",
			Tasks: []config.TaskConfig{
				{
					Name:     "enabled",
					Schedule: "*/1 * * * * *",
					Prompt:   "run",
				},
				{
					Name:     "disabled",
					Schedule: "*/1 * * * * *",
					Prompt:   "skip",
					Enabled:  &disabled,
				},
			},
		}},
	}
	s.Reconcile(cfg)

	assert.Contains(t, s.tasks, "alpha/enabled")
	assert.NotContains(t, s.tasks, "alpha/disabled")
	assert.Contains(t, s.armed, "alpha/enabled")
	assert.NotContains(t, s.armed, "alpha/disabled")

	tasks := s.ListTasks()
	assert.Len(t, tasks, 2)
	assert.Equal(t, "alpha/disabled", tasks[0].ID)
	assert.False(t, tasks[0].Enabled)
	assert.Nil(t, tasks[0].NextRun)
	assert.Equal(t, "alpha/enabled", tasks[1].ID)
	assert.True(t, tasks[1].Enabled)
}

func TestWorkerPool_ExecuteJob(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m"), Tasks: []config.TaskConfig{{Name: "t", Schedule: "*/1 * * * * *", Prompt: "p"}}}}})

	p := NewWorkerPool(NewJobQueue(), mgr, 1)

	err := p.executeJob(context.Background(), &domain.Job{AgentID: "missing", Prompt: "hello"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	err = p.executeJob(context.Background(), &domain.Job{AgentID: "alpha", Prompt: "hello"})
	assert.NoError(t, err)

}

func TestWorkerPool_ExecuteJob_RepliesToSessionDelivery(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	p := NewWorkerPool(NewJobQueue(), mgr, 1)

	const (
		replyAgentID   = "alpha"
		replySessionID = "alpha-signal:+15551234567"
	)

	var delivered string
	agent.RegisterSessionDelivery(replyAgentID, replySessionID, "signal", "+15551234567", func(text string, _ *domain.Message) {
		delivered = text
	})

	job := &domain.Job{
		ID:             "job_reply",
		TaskID:         "oneshot/alpha",
		AgentID:        "alpha",
		Prompt:         "hello",
		ReplyAgentID:   replyAgentID,
		ReplySessionID: replySessionID,
	}
	err := p.executeJob(context.Background(), job)
	assert.NoError(t, err)

	assert.NotEqual(t, "", delivered)

	data, err := os.ReadFile(store.SessionPath(replyAgentID, replySessionID))
	assert.NoError(t, err)
	assert.Contains(t, string(data), "\"role\":\"assistant\"")
	assert.Contains(t, string(data), "no LLM provider configured")

}

func TestWorkerPool_TaskDeliveryGuardSuppressesNoReply(t *testing.T) {
	assert.False(t, agent.ShouldDeliverReply("NO_REPLY"))
	assert.False(t, agent.ShouldDeliverReply("   "))
	assert.True(t, agent.ShouldDeliverReply("hello"))
}

func TestWorkerPool_ExecuteJob_ReusesPersistedSession(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	p := NewWorkerPool(NewJobQueue(), mgr, 1)

	sess, err := agent.NewSessionManager().GetOrCreateNamed("alpha", "resume")
	assert.NoError(t, err)

	job := &domain.Job{
		ID:        "job_resume",
		TaskID:    "alpha/daily",
		AgentID:   "alpha",
		SessionID: sess.ID,
		Prompt:    "finish report",
		Attempts:  2,
	}
	err = p.executeJob(context.Background(), job)
	assert.NoError(t, err)

	sessions, err := agent.NewSessionManager().List("alpha")
	assert.NoError(t, err)
	assert.Len(t, sessions, 1)
	assert.Equal(t, sess.ID, sessions[0].ID)

	data, err := os.ReadFile(store.SessionPath("alpha", sess.ID))
	assert.NoError(t, err)
	assert.Contains(t, string(data), "Continue the unfinished scheduled task")
	assert.Contains(t, string(data), "no LLM provider configured")
}

func TestJobSessionName_UsesStableTaskName(t *testing.T) {
	assert.Equal(t, "daily-report", jobSessionName(&domain.Job{TaskID: "alpha/daily-report"}))
	assert.Equal(t, "follow-up", jobSessionName(&domain.Job{TaskID: "oneshot/follow-up"}))
	assert.Equal(t, "adhoc", jobSessionName(&domain.Job{TaskID: "adhoc"}))
}

func TestWorkerPool_ExecuteJob_UsesStableNamedSession(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	p := NewWorkerPool(NewJobQueue(), mgr, 1)

	first := &domain.Job{
		ID:      "job_first",
		TaskID:  "alpha/daily-report",
		AgentID: "alpha",
		Prompt:  "first run",
	}
	err := p.executeJob(context.Background(), first)
	assert.NoError(t, err)
	assert.Equal(t, "daily-report", first.SessionID)

	second := &domain.Job{
		ID:      "job_second",
		TaskID:  "alpha/daily-report",
		AgentID: "alpha",
		Prompt:  "second run",
	}
	err = p.executeJob(context.Background(), second)
	assert.NoError(t, err)
	assert.Equal(t, first.SessionID, second.SessionID)

	sessions, err := agent.NewSessionManager().List("alpha")
	assert.NoError(t, err)
	assert.Len(t, sessions, 1)
	assert.Equal(t, "daily-report", sessions[0].Name)
}

func TestWorkerPool_ExecuteJob_UsesBareOneShotTaskIDAsSessionID(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	p := NewWorkerPool(NewJobQueue(), mgr, 1)

	job := &domain.Job{
		ID:      "job_oneshot",
		TaskID:  "subscript-uptime-check",
		AgentID: "alpha",
		Prompt:  "first run",
	}
	err := p.executeJob(context.Background(), job)
	assert.NoError(t, err)
	assert.Equal(t, "subscript-uptime-check", job.SessionID)
}

func TestExecuteScriptJob(t *testing.T) {
	setupSchedulerDataDir(t)

	job := &domain.Job{
		ID:       "job_script",
		TaskID:   "alpha/scripted",
		TaskType: "script",
		AgentID:  "alpha",
		Script:   testScriptBody(),
	}

	result, err := executeScriptJob(context.Background(), job, &config.AgentConfig{}, nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, "script-ok", result.Output)
	assert.Contains(t, result.Logs, "print: script-ok")
}

func TestExecuteScriptJob_ShowsOutputInTaskSessionAndForwards(t *testing.T) {
	setupSchedulerDataDir(t)

	sess, err := agent.NewSessionManager().GetOrCreateNamed("alpha", "digest")
	require.NoError(t, err)
	job := &domain.Job{
		ID:            "job_script_forward",
		TaskID:        "alpha/digest",
		TaskType:      "script",
		AgentID:       "alpha",
		SessionID:     sess.ID,
		OutputChannel: "session:sess_channel",
		Script:        testScriptBody(),
	}

	var delivered []string
	_, err = executeScriptJob(context.Background(), job, &config.AgentConfig{}, func(agentName, route, text string) error {
		delivered = append(delivered, agentName+"|"+route+"|"+text)
		return nil
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"alpha|session:sess_channel|script-ok"}, delivered)
	assertSessionContains(t, "alpha", sess.ID, "script-ok")
}

func assertSessionContains(t *testing.T, agentID, sessionID, text string) {
	t.Helper()
	data, err := os.ReadFile(store.FindSessionPath(agentID, sessionID))
	require.NoError(t, err)
	assert.Contains(t, string(data), text)
}

func TestCollectJobSessionToolLogs(t *testing.T) {
	setupSchedulerDataDir(t)

	sess, err := agent.NewSessionManager().GetOrCreateNamed("alpha", "logs")
	assert.NoError(t, err)

	before := time.Now().UTC()
	err = agent.AppendMessageToSession("alpha", sess.ID, domain.MessageRoleTool, `{"name":"browser_open","args":{"url":"https://example.com"},"result":"{\"ok\":true}"}`)
	assert.NoError(t, err)
	err = agent.AppendMessageToSession("alpha", sess.ID, domain.MessageRoleAssistant, "final answer")
	assert.NoError(t, err)

	logs, err := collectJobSessionToolLogs("alpha", sess.ID, before.Add(-time.Second), time.Now().UTC().Add(time.Second))
	assert.NoError(t, err)
	assert.Contains(t, logs, "tool [")
	assert.Contains(t, logs, "browser_open")
	assert.Contains(t, logs, "\"url\": \"https://example.com\"")
	assert.Contains(t, logs, "\"ok\": true")
	assert.NotContains(t, logs, "final answer")
}

func testScriptBody() string {
	return "print('script-ok')\n"
}

func TestEnqueueAt(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	at := time.Now().Add(1 * time.Hour)
	job, err := q.EnqueueAt("task1", "alpha", "do something", "", 0, at, "", "")
	assert.NoError(t, err)
	assert.NotNil(t, job.ScheduledFor)
	assert.True(t, job.ScheduledFor.Equal(at))

}

func TestUpdateOutput(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	job, err := q.Enqueue("task1", "alpha", "prompt", "", 0, "", "")
	assert.NoError(t, err)
	err = q.UpdateOutput(job.ID, "some output")
	assert.NoError(t, err)

	// Verify output persisted.
	jobs, err := q.List("")
	assert.NoError(t, err)

	var found *domain.Job
	for i := range jobs {
		if jobs[i].ID == job.ID {
			found = &jobs[i]
		}
	}
	assert.NotNil(t, found)
	assert.Equal(t, "some output", found.Output)

}

func TestUpdateOutput_NotFound(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()
	err := q.UpdateOutput("nonexistent_job_id", "output")
	assert.Error(t, err)

}

func TestTrigger(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	s, err := New(mgr, 1)
	assert.NoError(t, err)
	t.Cleanup(s.Stop)

	// Reconcile a config with a task to register it.
	cfg := &config.Config{
		Agents: []config.AgentConfig{
			{
				Name:  "alpha",
				Model: config.Models("test/model"),
				Tasks: []config.TaskConfig{
					{Name: "daily", Prompt: "run daily", Schedule: "0 9 * * *"},
				},
			},
		},
	}
	mgr.Reconcile(cfg)
	s.Reconcile(cfg)

	job, err := s.Trigger("alpha/daily")
	assert.NoError(t, err)
	assert.NotNil(t, job)
	assert.Equal(t, "alpha/daily", job.TaskID)
	assert.Equal(t, domain.JobStatusInProgress, job.Status)
	assert.Equal(t, "manual", job.Trigger)

	deadline := time.Now().Add(2 * time.Second)
	for {
		persisted, readErr := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
		assert.Nil(t, readErr)

		if persisted.Status == domain.JobStatusCompleted {
			assert.Equal(t, "manual", persisted.Trigger, "the trigger survives the run")
			break
		}
		assert.False(t, time.Now().After(deadline))

		time.Sleep(25 * time.Millisecond)
	}
}

func TestRunJobNow_ForceStartsPendingJob(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	s, err := New(mgr, 1)
	assert.NoError(t, err)

	t.Cleanup(s.Stop)

	at := time.Now().Add(1 * time.Hour)
	job, err := s.Queue().EnqueueAt("alpha/daily", "alpha", "hello", "", 1, at, "", "")
	assert.NoError(t, err)

	started, err := s.RunJobNow(job.ID)
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusInProgress, started.Status)
	assert.Nil(t, started.ScheduledFor)

}

func TestRunJobNow_ReturnedJobIsNotSharedWithWorker(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	s, err := New(mgr, 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)

	job, err := s.Queue().EnqueueAt("alpha/daily", "alpha", "hello", "", 1, time.Now().Add(1*time.Hour), "", "")
	require.NoError(t, err)

	started, err := s.RunJobNow(job.ID)
	require.NoError(t, err)
	assertJobNotSharedWithWorker(t, s, started)
}

// assertJobNotSharedWithWorker waits for the worker to assign the job's
// session, then checks the job returned to the caller did not change
// underneath it.
func assertJobNotSharedWithWorker(t *testing.T, s *Scheduler, started *domain.Job) {
	t.Helper()
	assert.Eventually(t, func() bool {
		persisted, err := store.ReadJSON[domain.Job](store.FindJobPath(started.ID))
		return err == nil && persisted.SessionID != ""
	}, 5*time.Second, 10*time.Millisecond)
	s.Stop()
	assert.Empty(t, started.SessionID)
}

func TestRunJobNow_RejectsExhaustedPendingJob(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m")}}})
	s, err := New(mgr, 1)
	assert.NoError(t, err)
	t.Cleanup(s.Stop)

	job := domain.Job{
		ID:         newID("job"),
		TaskID:     "alpha/daily",
		AgentID:    "alpha",
		Prompt:     "run",
		Status:     domain.JobStatusPending,
		Attempts:   1,
		MaxRetries: 1,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	err = store.WriteJSON(store.JobPath(job.AgentID, job.ID), &job)
	assert.NoError(t, err)

	started, err := s.RunJobNow(job.ID)
	assert.Nil(t, started)
	assert.ErrorContains(t, err, "has exhausted its 1 allowed attempt")
}

func TestTrigger_ReturnedJobIsNotSharedWithWorker(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	s, err := New(mgr, 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name:  "alpha",
		Model: config.Models("m"),
		Tasks: []config.TaskConfig{{Name: "daily", Prompt: "run daily", Schedule: "0 9 * * *"}},
	}}}
	mgr.Reconcile(cfg)
	s.Reconcile(cfg)

	started, err := s.Trigger("alpha/daily")
	require.NoError(t, err)
	assertJobNotSharedWithWorker(t, s, started)
}

func TestTrigger_RunsPausedTaskWithoutResumingIt(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	s, err := New(mgr, 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	paused := false
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name:  "alpha",
		Model: config.Models("m"),
		Tasks: []config.TaskConfig{{Name: "daily", Prompt: "run daily", Schedule: "0 9 * * *", Enabled: &paused}},
	}}}
	mgr.Reconcile(cfg)
	s.Reconcile(cfg)

	for _, name := range []string{"alpha/daily", "daily"} {
		job, err := s.Trigger(name)
		require.NoError(t, err, name)
		assert.Equal(t, "alpha/daily", job.TaskID)
		assert.Equal(t, "manual", job.Trigger)
	}
	assert.Empty(t, s.Upcoming(10, 1), "the paused task stays unarmed")
	tasks := s.ListTasks()
	require.Len(t, tasks, 1)
	assert.False(t, tasks[0].Enabled)
}

func TestTrigger_NotFound(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	s, err := New(mgr, 1)
	assert.NoError(t, err)
	t.Cleanup(s.Stop)

	_, err = s.Trigger("nonexistent/task")
	assert.Error(t, err)

}

func TestScheduler_StopJobs_CancelsPending(t *testing.T) {
	setupSchedulerDataDir(t)

	mgr := agent.NewManager(nil)
	s, err := New(mgr, 1)
	assert.NoError(t, err)

	job, err := s.Queue().Enqueue("alpha/daily", "alpha", "prompt", "", 1, "", "")
	assert.NoError(t, err)

	stopped, err := s.StopJobs("alpha/daily")
	assert.NoError(t, err)
	assert.Equal(t, 1, stopped)

	persisted, err := store.ReadJSON[domain.Job](store.JobPath(job.AgentID, job.ID))
	assert.NoError(t, err)
	assert.Equal(t, domain.JobStatusCanceled, persisted.Status)

}

func TestJobQueue_ListCorrupted(t *testing.T) {
	setupSchedulerDataDir(t)
	q := NewJobQueue()

	// Enqueue a valid job first.
	job, err := q.Enqueue("task1", "alpha", "prompt", "", 0, "", "")
	assert.NoError(t, err)

	// Write a corrupted file alongside it.
	jobsDir := filepath.Join(store.AgentDir("alpha"), "jobs")
	err = os.WriteFile(filepath.Join(jobsDir, "job_bad.json"), []byte("not-json"), 0o600)
	assert.NoError(t, err)

	// List should skip corrupted file and return the valid job.
	jobs, err := q.List("")
	assert.NoError(t, err)

	found := false
	for _, j := range jobs {
		if j.ID == job.ID {
			found = true
		}
	}
	assert.True(t, found)

}

func TestWorkerPool_ExecuteProjectJob(t *testing.T) {
	setupSchedulerDataDir(t)
	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m"), Tasks: []config.TaskConfig{{
		Name: "triage", Type: "project", Every: "1h", Project: "o/r", Model: config.Models("cli/claude/opus"), Prompt: "Triage new issues",
	}}}}})
	q := NewJobQueue()
	p := NewWorkerPool(q, mgr, 1)
	var delivered []string
	p.SetTaskOutputDelivery(func(_ domain.OutputSource, agentName, route, text string) (*domain.JobDelivery, error) {
		delivered = append(delivered, agentName+"|"+route+"|"+text)
		return nil, nil
	})

	job, err := q.EnqueueWithType("alpha/triage", "project", "alpha", "Triage new issues", "Triage new issues", "", 1, "", "")
	require.NoError(t, err)
	assert.ErrorContains(t, p.executeJob(context.Background(), job), "Code Loop engine")

	var got ProjectRun
	p.projectRunner = func(_ context.Context, run ProjectRun) (string, error) {
		got = run
		return "Opened issue #12", nil
	}
	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, "alpha/triage", got.TaskID)
	assert.Equal(t, "triage", got.Name)
	assert.Equal(t, "o/r", got.Project)
	assert.Equal(t, "cli/claude/opus", got.Model.String())
	assert.Equal(t, "Triage new issues", got.Prompt)
	persisted, err := store.ReadJSON[domain.Job](store.FindJobPath(job.ID))
	require.NoError(t, err)
	assert.Equal(t, "Opened issue #12", persisted.Output)
	assertSessionContains(t, "alpha", persisted.SessionID, "Opened issue #12")
	assert.Empty(t, delivered)

	// With a delivery target, the summary is forwarded as well as kept in the
	// task session.
	job.OutputChannel = "session:sess_channel"
	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, []string{"alpha|session:sess_channel|Opened issue #12"}, delivered)

	p.projectRunner = func(context.Context, ProjectRun) (string, error) {
		return "agent exited 1", errors.New("agent exited 1")
	}
	assert.ErrorContains(t, p.executeJob(context.Background(), job), "agent exited 1")
}

func TestWorkerPool_ExecutePrecompiledProjectJob(t *testing.T) {
	setupSchedulerDataDir(t)
	precompile := true
	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m"), Tasks: []config.TaskConfig{
		{Name: "stale", Type: "project", Every: "1h", Project: "o/r", Prompt: "Label stale issues", Precompile: &precompile},
		{Name: "plain", Type: "project", Every: "1h", Project: "o/r", Prompt: "Label stale issues"},
	}}}})
	q := NewJobQueue()
	p := NewWorkerPool(q, mgr, 1)
	checkout := t.TempDir()
	// The runner stands in for Code Loop: it runs the compiled script when
	// there is one, and the model when the script did not complete.
	modelRuns := 0
	var cloned bool
	p.projectRunner = func(ctx context.Context, run ProjectRun) (string, error) {
		if run.RunCompiled != nil {
			out, err := run.RunCompiled(ctx, func(context.Context) (string, error) { cloned = true; return checkout, nil }, discardLogf)
			if err == nil {
				return out, nil
			}
		}
		modelRuns++
		return "model summary", nil
	}
	var compiledFor []string
	script, compileErr := `print("Labeled 2 stale issues")`, error(nil)
	p.taskCompiler = func(_ context.Context, agentName, taskName string) (string, error) {
		compiledFor = append(compiledFor, agentName+"/"+taskName)
		return script, compileErr
	}
	var reported []string
	p.scriptReporter = func(agentName, taskName string, err error) error {
		result := "ok"
		if err != nil {
			result = err.Error()
		}
		reported = append(reported, agentName+"/"+taskName+": "+result)
		return nil
	}
	persisted := func(job *domain.Job) domain.Job {
		persisted, err := store.ReadJSON[domain.Job](store.FindJobPath(job.ID))
		require.NoError(t, err)
		return persisted
	}
	output := func(job *domain.Job) string { return persisted(job).Output }

	job, err := q.EnqueueWithType("alpha/stale", "project", "alpha", "Label stale issues", "", "", 1, "", "")
	require.NoError(t, err)
	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, []string{"alpha/stale"}, compiledFor)
	assert.True(t, cloned)
	assert.Zero(t, modelRuns, "a deterministic project task runs no model")
	assert.Equal(t, "Labeled 2 stale issues", output(job))
	assert.Empty(t, persisted(job).ScriptError)
	assert.Equal(t, []string{"alpha/stale: ok"}, reported)

	// A script that fails falls back to the model. The run's summary and chat
	// message are the model's result and a short note; the traceback and
	// gh's JSON body are kept for the run's logs only.
	script = `error("failed to read main SHA: gh: Not Found (HTTP 404) {\n  \"message\": \"Not Found\",\n  \"status\": \"404\"\n}")`
	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, 1, modelRuns)
	assert.Equal(t, "model summary\n\n_Precompiled script failed (gh 404), fell back to the model; details in the run logs._", output(job))
	scriptErr := persisted(job).ScriptError
	assert.Contains(t, scriptErr, "failed to read main SHA")
	assert.Contains(t, scriptErr, `"message": "Not Found"`)
	assert.Contains(t, scriptErr, "stack traceback")
	sess := persisted(job).SessionID
	assertSessionContains(t, "alpha", sess, "Precompiled script failed (gh 404)")
	sessPath := store.FindSessionPath("alpha", sess)
	require.NotEmpty(t, sessPath)
	raw, err := os.ReadFile(sessPath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "stack traceback")
	assert.NotContains(t, string(raw), "Not Found")
	require.Len(t, reported, 2)
	assert.Contains(t, reported[1], "alpha/stale: ")
	assert.Contains(t, reported[1], "HTTP 404")

	// A compile that fails falls back too, but is not the script's failure.
	script, compileErr = "", errors.New("provider unavailable")
	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, 2, modelRuns)
	assert.Contains(t, output(job), "Precompiled script failed (provider unavailable)")
	assert.Len(t, reported, 2, "a failed compile is not reported as a script result")

	// A prompt that is not deterministic just runs on the model.
	compileErr = nil
	require.NoError(t, p.executeJob(context.Background(), job))
	assert.Equal(t, 3, modelRuns)
	assert.Equal(t, "model summary", output(job))
	assert.Empty(t, persisted(job).ScriptError, "a run without a script failure clears the last one")
	assert.Len(t, reported, 2)

	// A task without precompile never compiles.
	compiledFor = nil
	plain, err := q.EnqueueWithType("alpha/plain", "project", "alpha", "Label stale issues", "", "", 1, "", "")
	require.NoError(t, err)
	require.NoError(t, p.executeJob(context.Background(), plain))
	assert.Empty(t, compiledFor)
	assert.Equal(t, 4, modelRuns)
}

func TestScheduler_StopJobsByBareTaskName(t *testing.T) {
	setupSchedulerDataDir(t)
	s, err := New(agent.NewManager(nil), 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	q := s.Queue()

	pending := map[string]*domain.Job{}
	for _, task := range []string{"alpha/daily", "beta/daily", "alpha/other"} {
		job, err := q.Enqueue(task, strings.Split(task, "/")[0], "p", "", 1, "", "")
		require.NoError(t, err)
		pending[task] = job
	}
	running := map[string]*domain.Job{}
	for _, task := range []string{"gamma/daily", "gamma/nightly"} {
		job, err := q.StartImmediate(task, "gamma", "p", "", "", "")
		require.NoError(t, err)
		running[task] = job
		startFakeRun(t, s.pool, job)
	}
	status := func(job *domain.Job) domain.JobStatus { return readJob(t, job.ID).Status }

	stopped, err := s.StopJobs("daily")
	require.NoError(t, err)
	assert.Equal(t, 3, stopped, "both queued daily runs and the running one")
	assert.Equal(t, domain.JobStatusCanceled, status(pending["alpha/daily"]))
	assert.Equal(t, domain.JobStatusCanceled, status(pending["beta/daily"]))
	assert.Equal(t, domain.JobStatusPending, status(pending["alpha/other"]))
	assert.Eventually(t, func() bool { return status(running["gamma/daily"]) == domain.JobStatusCanceled }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, domain.JobStatusInProgress, status(running["gamma/nightly"]))

	stopped, err = s.StopJobs("")
	require.NoError(t, err)
	assert.Equal(t, 2, stopped, "everything left")
	assert.Equal(t, domain.JobStatusCanceled, status(pending["alpha/other"]))
	assert.Eventually(t, func() bool { return status(running["gamma/nightly"]) == domain.JobStatusCanceled }, 5*time.Second, 10*time.Millisecond)
}

func TestScheduler_StopJobsReportsUnlistableJobs(t *testing.T) {
	setupSchedulerDataDir(t)
	s, err := New(agent.NewManager(nil), 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	breakJobDir(t, "broken")

	stopped, err := s.StopJobs("")
	assert.Error(t, err)
	assert.Zero(t, stopped)
}

// The hooks set on the scheduler reach the runs its workers execute.
func TestScheduler_HooksReachTaskRuns(t *testing.T) {
	setupSchedulerDataDir(t)
	precompile := true
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "alpha", Model: config.Models("m"), Tasks: []config.TaskConfig{{
		Name: "stale", Type: "project", Every: "1h", Project: "o/r", Prompt: "Label stale issues", Target: "session:ops", Precompile: &precompile,
	}}}}}
	mgr := agent.NewManager(nil)
	mgr.Reconcile(cfg)
	s, err := New(mgr, 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	s.Reconcile(cfg)

	var mu sync.Mutex
	var events []string
	record := func(e string) { mu.Lock(); events = append(events, e); mu.Unlock() }
	checkout := t.TempDir()
	s.SetProjectRunner(func(ctx context.Context, run ProjectRun) (string, error) {
		record("run " + run.Project)
		return run.RunCompiled(ctx, func(context.Context) (string, error) { return checkout, nil }, discardLogf)
	})
	s.SetTaskCompiler(func(_ context.Context, agentName, taskName string) (string, error) {
		record("compile " + agentName + "/" + taskName)
		return `print("Labeled 2 issues")`, nil
	})
	s.SetTaskScriptReporter(func(_, taskName string, err error) error {
		record(fmt.Sprintf("report %s %v", taskName, err))
		return nil
	})
	s.SetTaskOutputDelivery(func(_ domain.OutputSource, _, route, text string) (*domain.JobDelivery, error) {
		record("deliver " + route + " " + text)
		return nil, nil
	})
	s.SetWorkflowHooks(
		func(string, domain.TriggerContext, string) error { return nil },
		func(string, domain.TriggerContext) []domain.TriggerMessage { return nil },
	)
	assert.NotNil(t, s.pool.workflowReply)
	assert.NotNil(t, s.pool.workflowAfter)

	job, err := s.Trigger("stale")
	require.NoError(t, err)
	assert.Eventually(t, func() bool { return readJob(t, job.ID).Status == domain.JobStatusCompleted }, 10*time.Second, 10*time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{
		"run o/r",
		"compile alpha/stale",
		"report stale <nil>",
		"deliver session:ops Labeled 2 issues",
	}, events)
}

func TestScheduler_ReconcileAppliesConcurrency(t *testing.T) {
	setupSchedulerDataDir(t)
	s, err := New(agent.NewManager(nil), 2)
	require.NoError(t, err)
	assert.Equal(t, 2, s.Workers())

	s.Reconcile(&config.Config{Scheduler: config.SchedulerConfig{Concurrency: 5}})
	assert.Equal(t, 5, s.Workers())

	s.Reconcile(&config.Config{Scheduler: config.SchedulerConfig{Concurrency: "auto"}})
	assert.Equal(t, runtime.GOMAXPROCS(0), s.Workers())

	s.Reconcile(&config.Config{})
	assert.Equal(t, runtime.GOMAXPROCS(0), s.Workers())
}
