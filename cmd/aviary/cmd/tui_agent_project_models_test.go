package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// fakeClaudeOnPath puts a stand-in claude CLI on PATH so job models of the
// claude provider validate.
func fakeClaudeOnPath(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", bin)
}

// projectModelRowIdx is the field index of the job model row labelled label.
func projectModelRowIdx(t *testing.T, label string) int {
	t.Helper()
	for i, row := range projectModelRows() {
		if row.label() == label {
			return projFieldIdxModels + i
		}
	}
	t.Fatalf("no job model row %q", label)
	return -1
}

func setProjectModelRow(t *testing.T, m agentMgrModel, label, value string) agentMgrModel {
	t.Helper()
	m.fieldCursor = projectModelRowIdx(t, label)
	m, _ = pressAgent(t, m, "enter")
	m = typeAgentText(t, m, value)
	require.Equal(t, agentModeProjectEdit, m.mode)
	return m
}

func saveProjectAndAgent(t *testing.T, m agentMgrModel) *config.Config {
	t.Helper()
	m.fieldCursor = projFieldIdxSave
	m, _ = pressAgent(t, m, "enter")
	require.Equal(t, "", m.err)
	require.Equal(t, agentModeProjects, m.mode)
	m, _ = pressAgent(t, m, "esc")
	m.editCursor = editItemSave
	m, cmd := pressAgent(t, m, "enter")
	require.NotNil(t, cmd)
	require.Equal(t, savedMsg{}, cmd())
	loaded, err := config.Load(m.cfgPath)
	require.NoError(t, err)
	return loaded
}

func TestAgentProjectJobModelsRoundTrip(t *testing.T) {
	fakeClaudeOnPath(t)
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/r"}}}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "enter")
	require.Equal(t, agentModeProjectEdit, m.mode)

	// Empty rows name what they inherit.
	view := m.View()
	for _, want := range []string{"Job model", "Discuss fallbacks", "Unblock model", "agent's model", "coding agent", "inherited with merge model"} {
		assert.Contains(t, view, want)
	}

	m = setProjectModelRow(t, m, "Job model", "claude/opus")
	m = setProjectModelRow(t, m, "Merge model", "claude/sonnet")
	m = setProjectModelRow(t, m, "Merge fallbacks", "claude/haiku,  claude/opus")
	m = setProjectModelRow(t, m, "Unblock model", "claude/haiku")
	view = m.View()
	assert.Contains(t, view, "claude/haiku, claude/opus")
	assert.Contains(t, view, "project job model", "discuss inherits the project's job model")
	assert.Empty(t, cfg.Agents[0].Projects[0].Model, "nothing reaches the config before Save")

	loaded := saveProjectAndAgent(t, m)
	got := loaded.Agents[0].Projects[0]
	assert.Equal(t, "claude/opus", got.Model.String())
	assert.Equal(t, "claude/sonnet", got.MergeModel.String())
	assert.Equal(t, []string{"claude/haiku", "claude/opus"}, got.MergeFallbacks)
	assert.Equal(t, "claude/haiku", got.UnblockModel.String())
	assert.Empty(t, got.DiscussModel)
	data, err := os.ReadFile(m.cfgPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "merge_fallbacks:")
	assert.Contains(t, string(data), "unblock_model: claude/haiku")
}

func TestAgentProjectJobModelsClearToInherit(t *testing.T) {
	fakeClaudeOnPath(t)
	cfg := &config.Config{
		Projects: config.ProjectsConfig{Model: config.Models("claude/opus")},
		Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{
			Target: "o/r", Model: config.Models("claude/sonnet"), Fallbacks: []string{"claude/haiku"},
			DiscussModel: config.Models("claude/opus"), DiscussFallbacks: []string{"claude/sonnet"}, UnblockModel: config.Models("claude/haiku"),
		}}}},
	}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "enter")

	// Clearing a model clears its fallbacks too.
	m = setProjectModelRow(t, m, "Job model", "")
	m = setProjectModelRow(t, m, "Discuss model", "")
	m = setProjectModelRow(t, m, "Unblock model", "")
	assert.Nil(t, m.project.Fallbacks)
	assert.Nil(t, m.project.DiscussFallbacks)
	view := m.View()
	assert.Contains(t, view, "shared job model")
	assert.Contains(t, view, "inherited with job model")
	assert.Equal(t, []string{"claude/haiku"}, cfg.Agents[0].Projects[0].Fallbacks, "the saved config is untouched before Save")

	got := saveProjectAndAgent(t, m).Agents[0].Projects[0]
	assert.Equal(t, config.ProjectConfig{Target: "o/r"}, got)
	data, err := os.ReadFile(m.cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "fallbacks")
	assert.NotContains(t, string(data), "unblock_model")
}

func TestAgentProjectJobModelsCancelKeepsDraft(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{
		Target: "o/r", Model: config.Models("claude/opus"), Fallbacks: []string{"claude/haiku"}, MergeModel: config.Models("claude/opus"), MergeFallbacks: []string{"claude/sonnet"},
	}}}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "enter")
	m.project.Fallbacks[0] = "changed"
	m.project.MergeFallbacks[0] = "changed"
	m.fieldCursor = projFieldIdxBack
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, agentModeProjects, m.mode)
	assert.Equal(t, []string{"claude/haiku"}, m.draft.Projects[0].Fallbacks)
	assert.Equal(t, []string{"claude/sonnet"}, m.draft.Projects[0].MergeFallbacks)
}

func TestAgentProjectJobModelsSaveErrors(t *testing.T) {
	fakeClaudeOnPath(t)
	cases := []struct {
		name    string
		project config.ProjectConfig
		wantErr string
	}{
		{"fallbacks without model", config.ProjectConfig{Target: "o/r", MergeFallbacks: []string{"claude/opus"}}, "merge_fallbacks apply only with merge_model set"},
		{"job fallbacks without model", config.ProjectConfig{Target: "o/r", Fallbacks: []string{"claude/opus"}}, "fallbacks apply only with model set"},
		{"unknown provider", config.ProjectConfig{Target: "o/r", DiscussModel: config.Models("nope/x")}, `unknown provider "nope"`},
		{"bad fallback", config.ProjectConfig{Target: "o/r", Model: config.Models("claude/opus"), Fallbacks: []string{"nope/x"}}, "fallbacks[0]"},
		{"bad unblock model", config.ProjectConfig{Target: "o/r", UnblockModel: config.Models("nope/x")}, "unblock_model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/r"}}}}}
			m := openAgentProjects(t, cfg, 0)
			m, _ = pressAgent(t, m, "enter")
			m.project = tc.project
			m.fieldCursor = projFieldIdxSave
			m, _ = pressAgent(t, m, "enter")
			assert.Equal(t, agentModeProjectEdit, m.mode)
			assert.Contains(t, m.err, tc.wantErr)
			assert.Equal(t, config.ProjectConfig{Target: "o/r"}, m.draft.Projects[0], "nothing is saved")
		})
	}
}

func setProjectModelBalance(t *testing.T, m agentMgrModel, value string) agentMgrModel {
	t.Helper()
	m.fieldCursor = projFieldIdxModelBalance
	m, _ = pressAgent(t, m, "enter")
	m = typeAgentText(t, m, value)
	require.Equal(t, agentModeProjectEdit, m.mode)
	return m
}

func TestAgentProjectModelBalanceRoundTrip(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/r"}}}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "enter")
	assert.Contains(t, m.View(), "Model balance")
	assert.Equal(t, config.ModelBalanceRoundRobin, m.projectFieldValues()[projFieldIdxModelBalance], "round_robin is shown as the default")

	m = setProjectModelBalance(t, m, " Random ")
	assert.Equal(t, "Random", m.projectFieldValues()[projFieldIdxModelBalance])
	assert.Empty(t, cfg.Agents[0].Projects[0].ModelBalance, "nothing reaches the config before Save")

	loaded := saveProjectAndAgent(t, m)
	assert.Equal(t, config.ModelBalanceRandom, loaded.Agents[0].Projects[0].ModelBalance)
	data, err := os.ReadFile(m.cfgPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "model_balance: random")
}

func TestAgentProjectModelBalanceRoundRobinRemovesKey(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{
		Target: "o/r", ModelBalance: config.ModelBalanceRandom,
	}}}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, config.ModelBalanceRandom, m.projectFieldValues()[projFieldIdxModelBalance])

	m = setProjectModelBalance(t, m, "round_robin")
	got := saveProjectAndAgent(t, m).Agents[0].Projects[0]
	assert.Equal(t, config.ProjectConfig{Target: "o/r"}, got)
	data, err := os.ReadFile(m.cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "model_balance")
}

func TestAgentProjectModelBalanceInvalidRefused(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/r"}}}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "enter")
	m = setProjectModelBalance(t, m, "weighted")
	m.fieldCursor = projFieldIdxSave
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, agentModeProjectEdit, m.mode)
	assert.Contains(t, m.err, `model_balance "weighted" must be one of round_robin, random`)
	assert.Equal(t, config.ProjectConfig{Target: "o/r"}, m.draft.Projects[0], "nothing is saved")
}
