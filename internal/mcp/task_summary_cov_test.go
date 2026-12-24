package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
)

// useTaskSummaryProvider replaces the provider generateTaskSummary uses.
func useTaskSummaryProvider(t *testing.T, fn func(string) (llm.Provider, error)) {
	t.Helper()
	prev := taskSummaryProvider
	taskSummaryProvider = fn
	t.Cleanup(func() { taskSummaryProvider = prev })
}

// blockConfigSaves makes every later config.Save fail by putting a file
// where its backup directory goes.
func blockConfigSaves(t *testing.T) {
	t.Helper()
	backups := filepath.Join(filepath.Dir(config.DefaultPath()), "backups")
	require.NoError(t, os.RemoveAll(backups))
	require.NoError(t, os.WriteFile(backups, []byte("not a dir"), 0o600))
}

func summaryBotConfig(model string, tasks ...config.TaskConfig) *config.Config {
	return &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models(model), Tasks: tasks}}}
}

func TestGenerateTaskSummary_FailsWhenConfigCannotLoad(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x"), nil)
	require.NoError(t, os.WriteFile(config.DefaultPath(), []byte("agents: [unterminated\n"), 0o600))
	useTaskSummaryProvider(t, func(string) (llm.Provider, error) {
		t.Fatal("no provider is compiled when the config does not load")
		return nil, nil
	})

	reply, err := generateTaskSummary(context.Background(), "bot", "Say hi.")
	require.Error(t, err)
	assert.Empty(t, reply)
}

func TestGenerateTaskSummary_FailsForUnknownAgent(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x"), nil)

	_, err := generateTaskSummary(context.Background(), "ghost", "Say hi.")
	require.ErrorContains(t, err, `agent "ghost" not found`)
}

func TestGenerateTaskSummary_FailsWhenAgentHasNoModel(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig(""), nil)
	useTaskSummaryProvider(t, func(string) (llm.Provider, error) {
		t.Fatal("no provider is compiled without a model")
		return nil, nil
	})

	_, err := generateTaskSummary(context.Background(), "bot", "Say hi.")
	require.EqualError(t, err, `agent "bot" has no model configured`)
}

func TestGenerateTaskSummary_FailsWhenProviderCannotCompile(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("anthropic/claude-opus-5-5"), nil)
	var gotModel string
	useTaskSummaryProvider(t, func(model string) (llm.Provider, error) {
		gotModel = model
		return nil, errors.New("anthropic auth missing")
	})

	reply, err := generateTaskSummary(context.Background(), "bot", "Say hi.")
	require.EqualError(t, err, "anthropic auth missing")
	assert.Empty(t, reply)
	assert.Equal(t, "anthropic/claude-haiku-5-5", gotModel, "the cheapest model of the agent's provider is used")
}

func TestGenerateTaskSummary_FailsWithoutCredentials(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("openai/gpt-test"), nil)

	_, err := generateTaskSummary(context.Background(), "bot", "Say hi.")
	require.ErrorContains(t, err, "openai auth")
}

func TestGenerateTaskSummary_ReturnsProviderCompletion(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("anthropic/claude-opus-5-5"), nil)
	provider := &recordingProvider{events: []llm.Event{
		{Type: llm.EventTypeText, Text: "  Says hi "},
		{Type: llm.EventTypeText, Text: "to the team.\n"},
	}}
	useTaskSummaryProvider(t, func(string) (llm.Provider, error) { return provider, nil })

	reply, err := generateTaskSummary(context.Background(), "bot", "Say hi to the team.")
	require.NoError(t, err)
	assert.Equal(t, "Says hi to the team.", reply)
	require.Len(t, provider.requests, 1)
	req := provider.requests[0]
	assert.Equal(t, "anthropic/claude-haiku-5-5", req.Model)
	assert.Equal(t, taskSummarySystem, req.System)
	require.Len(t, req.Messages, 1)
	assert.Equal(t, llm.RoleUser, req.Messages[0].Role)
	assert.Equal(t, "Say hi to the team.", req.Messages[0].Content)
	assert.Empty(t, req.Tools)
}

func TestGenerateTaskSummary_ReturnsProviderStreamError(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("anthropic/claude-opus-5-5"), nil)
	useTaskSummaryProvider(t, func(string) (llm.Provider, error) {
		return tccStreamErrProvider{err: errors.New("rate limited")}, nil
	})

	_, err := generateTaskSummary(context.Background(), "bot", "Say hi.")
	require.EqualError(t, err, "rate limited")
}

func summaryTask() config.TaskConfig {
	return config.TaskConfig{Name: "p", Schedule: "0 0 * * *", Prompt: "Say hi."}
}

func TestSummarizeTask_TrimsAndCapsPromptSentToGenerator(t *testing.T) {
	var got string
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(_ context.Context, _, prompt string) (string, error) {
		got = prompt
		return "Says hi.", nil
	})
	task := loadTask(t, "p")
	long := "  " + repeatWords("word", taskSummaryPromptCap) + "  "

	require.NoError(t, summarizeTask("bot", "p", long, config.TaskSummaryKey(task)))
	assert.Len(t, []rune(got), taskSummaryPromptCap)
	assert.Equal(t, "word", got[:4], "leading whitespace is trimmed")
	saved := loadTask(t, "p")
	assert.Equal(t, "Says hi.", saved.Summary)
	assert.Equal(t, config.TaskSummaryKey(task), saved.SummaryKey)
}

func TestSummarizeTask_EmptyReplyIsAnError(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(context.Context, string, string) (string, error) {
		return " \n ** \"\" ", nil
	})
	task := loadTask(t, "p")

	err := summarizeTask("bot", "p", task.Prompt, config.TaskSummaryKey(task))
	require.EqualError(t, err, "the model returned no summary")
	assert.Empty(t, loadTask(t, "p").Summary)
}

func TestSummarizeTask_TaskRemovedWhileSummarizing(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(context.Context, string, string) (string, error) {
		return "Says hi.", nil
	})
	task := loadTask(t, "p")

	err := summarizeTask("bot", "gone", task.Prompt, config.TaskSummaryKey(task))
	require.Error(t, err)
	assert.Empty(t, loadTask(t, "p").Summary, "no other task is changed")
}

func TestSummarizeTask_PromptChangedWhileSummarizing(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(context.Context, string, string) (string, error) {
		// The task is edited while the model is still answering.
		_, agentCfg, current, err := findConfiguredTask("bot", "p")
		require.NoError(t, err)
		current.Prompt = "Say bye."
		require.NoError(t, saveConfiguredTask(agentCfg, current))
		return "Says hi.", nil
	})
	task := loadTask(t, "p")

	require.NoError(t, summarizeTask("bot", "p", task.Prompt, config.TaskSummaryKey(task)))
	saved := loadTask(t, "p")
	assert.Equal(t, "Say bye.", saved.Prompt)
	assert.Empty(t, saved.Summary, "a summary of the old prompt is not saved")
	assert.Empty(t, saved.SummaryKey)
}

func TestSummarizeTask_UnchangedSummaryIsNotWritten(t *testing.T) {
	task := summaryTask()
	task.Summary = "Says hi."
	task.SummaryKey = config.TaskSummaryKey(task)
	setupSummaryTest(t, summaryBotConfig("test/x", task), func(context.Context, string, string) (string, error) {
		return "Summary: Says hi.", nil
	})
	before, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	// Any write would now fail, so success proves nothing was saved.
	blockConfigSaves(t)

	require.NoError(t, summarizeTask("bot", "p", task.Prompt, task.SummaryKey))
	after, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func TestSummarizeTask_SaveFailure(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(context.Context, string, string) (string, error) {
		return "Says hi.", nil
	})
	task := loadTask(t, "p")
	blockConfigSaves(t)

	err := summarizeTask("bot", "p", task.Prompt, config.TaskSummaryKey(task))
	require.ErrorContains(t, err, "saving the summary")
	assert.Empty(t, loadTask(t, "p").Summary)
}

func TestSummarizeTask_TaskDeletedWhileGenerating(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(context.Context, string, string) (string, error) {
		// The task is deleted while the model is still answering.
		require.NoError(t, config.Save("", summaryBotConfig("test/x")))
		return "Says hi.", nil
	})
	task := loadTask(t, "p")

	err := summarizeTask("bot", "p", task.Prompt, config.TaskSummaryKey(task))
	require.EqualError(t, err, `task "p" not found; use task_list to see tasks`)
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Agents[0].Tasks, "the deleted task is not written back")
}

func TestSummarizeTask_SummarySavedByConcurrentGeneration(t *testing.T) {
	var before []byte
	setupSummaryTest(t, summaryBotConfig("test/x", summaryTask()), func(context.Context, string, string) (string, error) {
		// Another generation saves the same summary while this one runs.
		_, agentCfg, current, err := findConfiguredTask("bot", "p")
		require.NoError(t, err)
		require.NoError(t, config.SetTaskSummary("", agentCfg.Name, current.Name, "Says hi.", config.TaskSummaryKey(current)))
		before, err = os.ReadFile(config.DefaultPath())
		require.NoError(t, err)
		// Any write would now fail, so success proves nothing was saved again.
		blockConfigSaves(t)
		return "Says hi.", nil
	})
	task := loadTask(t, "p")

	require.NoError(t, summarizeTask("bot", "p", task.Prompt, config.TaskSummaryKey(task)))
	after, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	saved := loadTask(t, "p")
	assert.Equal(t, "Says hi.", saved.Summary)
	assert.Equal(t, config.TaskSummaryKey(task), saved.SummaryKey)
}

func TestSummarizeTask_SavesFileBackedTaskSummaryToItsFile(t *testing.T) {
	setupSummaryTest(t, summaryBotConfig("test/x"), func(context.Context, string, string) (string, error) {
		return "Summary: Says hi.", nil
	})
	tasksDir := config.AgentTasksDir(config.AgentConfig{Name: "bot"})
	path, err := config.SaveMarkdownTask(tasksDir, summaryTask())
	require.NoError(t, err)
	configBefore, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	task := loadTask(t, "p")
	require.True(t, task.FromFile)
	key := config.TaskSummaryKey(task)

	require.NoError(t, summarizeTask("bot", "p", task.Prompt, key))
	saved := loadTask(t, "p")
	assert.True(t, saved.FromFile)
	assert.Equal(t, "Says hi.", saved.Summary)
	assert.Equal(t, key, saved.SummaryKey)
	assert.True(t, config.TaskSummaryCurrent(saved))
	file, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(file), "Says hi.", "the summary is written to the task's markdown file")
	configAfter, err := os.ReadFile(config.DefaultPath())
	require.NoError(t, err)
	assert.Equal(t, string(configBefore), string(configAfter), "aviary.yaml is not rewritten for a file-backed task")
}
