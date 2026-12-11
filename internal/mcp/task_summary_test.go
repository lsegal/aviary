package mcp

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/scheduler"
)

// setupSummaryTest saves cfg as the config in a fresh base dir, turns summary
// generation on and replaces the generator with gen.
func setupSummaryTest(t *testing.T, cfg *config.Config, gen func(context.Context, string, string) (string, error)) {
	t.Helper()
	useTempStore(t)
	require.NoError(t, config.Save("", cfg))

	old := GetDeps()
	t.Cleanup(func() { SetDeps(old) })
	SetDeps(&Deps{})
	prevGen := taskSummaryGenerator
	taskSummaryGenerator = gen
	EnableTaskSummaries(true)
	t.Cleanup(func() {
		backgroundSummaries.Wait()
		EnableTaskSummaries(false)
		taskSummaryGenerator = prevGen
		failedTaskSummaries.Clear()
	})
}

func loadTask(t *testing.T, name string) config.TaskConfig {
	t.Helper()
	cfg, err := config.Load("")
	require.NoError(t, err)
	for _, task := range cfg.Agents[0].Tasks {
		if task.Name == name {
			return task
		}
	}
	t.Fatalf("task %q not found", name)
	return config.TaskConfig{}
}

func TestSummarizeTasks_GeneratesOnceAndCachesByPromptHash(t *testing.T) {
	var calls atomic.Int32
	// The edited prompt's generation waits until the test has read the task
	// without a summary.
	release := make(chan struct{})
	releaseEdited := sync.OnceFunc(func() { close(release) })
	setupSummaryTest(t, &config.Config{Agents: []config.AgentConfig{{
		Name:  "bot",
		Model: config.Models("test/x"),
		Tasks: []config.TaskConfig{
			{Name: "codecs", Type: "project", Project: "o/r", Schedule: "0 0 * * 6", Prompt: "Find codecs we can't decode and add them."},
			{Name: "lua", Type: "script", Schedule: "0 0 * * *", Prompt: "-- prints hi\nprint('hi')"},
		},
	}}}, func(_ context.Context, agentName, prompt string) (string, error) {
		calls.Add(1)
		if prompt == "Triage new issues." {
			<-release
		}
		assert.Equal(t, "bot", agentName)
		return "Summary: \"Finds codecs zvidlib can't decode yet and adds support for them.\"\n", nil
	})
	t.Cleanup(releaseEdited)

	cfg, err := config.Load("")
	require.NoError(t, err)
	SummarizeTasksInBackground(cfg)
	backgroundSummaries.Wait()

	task := loadTask(t, "codecs")
	assert.Equal(t, "Finds codecs zvidlib can't decode yet and adds support for them.", task.Summary)
	assert.Equal(t, config.TaskSummaryKey(task), task.SummaryKey)
	assert.Empty(t, loadTask(t, "lua").Summary, "a script task is never summarized by a model")
	assert.Equal(t, int32(1), calls.Load())

	// A reload with the same prompt reuses the cached summary.
	cfg, err = config.Load("")
	require.NoError(t, err)
	SummarizeTasksInBackground(cfg)
	backgroundSummaries.Wait()
	assert.Equal(t, int32(1), calls.Load())

	// Editing the prompt drops the stale summary on load and regenerates it.
	task.Prompt = "Triage new issues."
	_, agentCfg, _, err := findConfiguredTask("bot", "codecs")
	require.NoError(t, err)
	require.NoError(t, saveConfiguredTask(agentCfg, task))
	edited := loadTask(t, "codecs")
	assert.Empty(t, edited.Summary, "a summary of an older prompt is dropped")
	assert.Empty(t, edited.SummaryKey)
	cfg, err = config.Load("")
	require.NoError(t, err)
	releaseEdited()
	SummarizeTasksInBackground(cfg)
	backgroundSummaries.Wait()
	assert.Equal(t, int32(2), calls.Load())
	assert.NotEmpty(t, loadTask(t, "codecs").Summary)
}

// A config loaded before a summary was saved does not generate it again once
// that generation has finished (#2579).
func TestSummarizeTasks_StaleConfigReusesSavedSummary(t *testing.T) {
	var calls atomic.Int32
	setupSummaryTest(t, &config.Config{Agents: []config.AgentConfig{{
		Name:  "bot",
		Model: config.Models("test/x"),
		Tasks: []config.TaskConfig{{Name: "p", Schedule: "0 0 * * *", Prompt: "Say hi."}},
	}}}, func(context.Context, string, string) (string, error) {
		calls.Add(1)
		return "Says hi.", nil
	})
	stale, err := config.Load("")
	require.NoError(t, err)
	for range 2 {
		SummarizeTasksInBackground(stale)
		backgroundSummaries.Wait()
		assert.Equal(t, "Says hi.", loadTask(t, "p").Summary)
	}
	assert.Equal(t, int32(1), calls.Load())
}

// A summary is saved without the user asking, so the rest of aviary.yaml,
// comments included, stays as they wrote it.
func TestSummarizeTasks_KeepsConfigComments(t *testing.T) {
	setupSummaryTest(t, &config.Config{}, func(context.Context, string, string) (string, error) {
		return "Says hi: politely.", nil
	})
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte(`# top comment
agents:
  - name: bot
    model: test/x
    # tasks comment
    tasks:
      - name: greet
        schedule: "0 11 * * *" # schedule comment
        prompt: say hi
      # second comment
      - name: lua
        type: script
        schedule: "0 13 * * *"
        prompt: print('hi')
`), 0o600))

	cfg, err := config.Load("")
	require.NoError(t, err)
	SummarizeTasksInBackground(cfg)
	backgroundSummaries.Wait()

	task := loadTask(t, "greet")
	assert.Equal(t, "Says hi: politely.", task.Summary)
	data, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	assert.Equal(t, `# top comment
agents:
  - name: bot
    model: test/x
    # tasks comment
    tasks:
      - name: greet
        schedule: "0 11 * * *" # schedule comment
        prompt: say hi
        summary: 'Says hi: politely.'
        summary_key: `+task.SummaryKey+`
      # second comment
      - name: lua
        type: script
        schedule: "0 13 * * *"
        prompt: print('hi')
`, string(data))
}

func TestSummarizeTasks_FailureWaitsBeforeRetrying(t *testing.T) {
	var calls atomic.Int32
	setupSummaryTest(t, &config.Config{Agents: []config.AgentConfig{{
		Name:  "bot",
		Model: config.Models("test/x"),
		Tasks: []config.TaskConfig{{Name: "p", Schedule: "0 0 * * *", Prompt: "Say hi."}},
	}}}, func(context.Context, string, string) (string, error) {
		calls.Add(1)
		return "", errors.New("no provider")
	})
	for range 2 {
		cfg, err := config.Load("")
		require.NoError(t, err)
		SummarizeTasksInBackground(cfg)
		backgroundSummaries.Wait()
	}
	assert.Equal(t, int32(1), calls.Load())
	assert.Empty(t, loadTask(t, "p").Summary)
}

func TestSummarizeTasks_OffUntilEnabled(t *testing.T) {
	var calls atomic.Int32
	setupSummaryTest(t, &config.Config{Agents: []config.AgentConfig{{
		Name:  "bot",
		Tasks: []config.TaskConfig{{Name: "p", Schedule: "0 0 * * *", Prompt: "Say hi."}},
	}}}, func(context.Context, string, string) (string, error) {
		calls.Add(1)
		return "Says hi.", nil
	})
	EnableTaskSummaries(false)
	cfg, err := config.Load("")
	require.NoError(t, err)
	SummarizeTasksInBackground(cfg)
	backgroundSummaries.Wait()
	assert.Zero(t, calls.Load())
}

func TestTaskList_IncludesCurrentSummary(t *testing.T) {
	setupSummaryTest(t, &config.Config{}, func(context.Context, string, string) (string, error) { return "", nil })
	task := config.TaskConfig{Name: "p", Schedule: "0 0 * * *", Prompt: "Say hi.", Summary: "Says hi."}
	task.SummaryKey = config.TaskSummaryKey(task)
	stale := config.TaskConfig{Name: "q", Schedule: "0 0 * * *", Prompt: "Say bye.", Summary: "Says hi.", SummaryKey: task.SummaryKey}
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Tasks: []config.TaskConfig{task, stale}}}}
	mgr := agent.NewManager(nil)
	mgr.Reconcile(cfg)
	s, err := scheduler.New(mgr, 1)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	s.Reconcile(cfg)
	got := map[string]string{}
	for _, listed := range s.ListTasks() {
		got[listed.Name] = listed.Summary
	}
	assert.Equal(t, map[string]string{"p": "Says hi.", "q": ""}, got)
}

func TestTaskSummaryModel_PicksCheapestOfProvider(t *testing.T) {
	assert.Equal(t, "anthropic/claude-haiku-5-5", taskSummaryModel("anthropic/claude-opus-5-5"))
	assert.Equal(t, "", taskSummaryModel(""))
	assert.Equal(t, "unknown/model", taskSummaryModel("unknown/model"))
}

func TestCleanTaskSummary(t *testing.T) {
	assert.Equal(t, "Checks the build.", cleanTaskSummary("  **Checks the build.**\n"))
	long := cleanTaskSummary(repeatWords("word", 100))
	assert.LessOrEqual(t, len([]rune(long)), taskSummaryMaxRunes)
	assert.True(t, len(long) > 0 && long[len(long)-len("…"):] == "…")
}

func repeatWords(w string, n int) string {
	out := w
	for range n - 1 {
		out += " " + w
	}
	return out
}
