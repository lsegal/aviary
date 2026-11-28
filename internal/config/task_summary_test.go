package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTaskSummaryKeyTracksPrompt(t *testing.T) {
	a := TaskConfig{Prompt: "Say hi."}
	assert.Equal(t, TaskSummaryKey(a), TaskSummaryKey(TaskConfig{Prompt: "  Say hi.\n"}), "surrounding space does not change the key")
	assert.NotEqual(t, TaskSummaryKey(a), TaskSummaryKey(TaskConfig{Prompt: "Say bye."}))
	assert.False(t, TaskConfig{Type: "script", Prompt: "print(1)"}.HasPromptSummary())
	assert.True(t, TaskConfig{Type: "project", Prompt: "x"}.HasPromptSummary())
}

func TestMarkdownTaskRoundTripsSummary(t *testing.T) {
	dir := t.TempDir()
	task := TaskConfig{Name: "p", Prompt: "Say hi.", Summary: "Says hi."}
	task.SummaryKey = TaskSummaryKey(task)
	path, err := SaveMarkdownTask(dir, task)
	assert.NoError(t, err)
	got, err := LoadMarkdownTask(path)
	assert.NoError(t, err)
	assert.Equal(t, "Says hi.", got.Summary)
	assert.Equal(t, task.SummaryKey, got.SummaryKey)
	assert.True(t, TaskSummaryCurrent(got))
}

func TestDropStaleTaskSummaries(t *testing.T) {
	current := TaskConfig{Name: "a", Prompt: "Say hi.", Summary: "Says hi."}
	current.SummaryKey = TaskSummaryKey(current)
	stale := TaskConfig{Name: "b", Prompt: "Say bye.", Summary: "Says hi.", SummaryKey: current.SummaryKey}
	cfg := &Config{Agents: []AgentConfig{{Tasks: []TaskConfig{current, stale}}}}
	dropStaleTaskSummaries(cfg)
	assert.Equal(t, "Says hi.", cfg.Agents[0].Tasks[0].Summary)
	assert.Empty(t, cfg.Agents[0].Tasks[1].Summary)
	assert.Empty(t, cfg.Agents[0].Tasks[1].SummaryKey)
}
