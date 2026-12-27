package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The Code Loop agent is focused on the Code Loop, not restricted to it: its
// rules carry no blanket refusal, and it can read the watched repositories
// and their sites while keeping its write tools.
func TestProjectsAgentRulesFocusRatherThanRefuse(t *testing.T) {
	for _, want := range []string{"focused on the Code Loop", "project_github_read", "project_site_fetch", "never refuse a Code Loop question"} {
		assert.Contains(t, ProjectsAgentRules, want)
	}
	for _, gone := range []string{"Refuse anything outside this instance's Code Loop", "never offer to use gh or any other tool outside your own"} {
		assert.NotContains(t, ProjectsAgentRules, gone)
	}
	for _, tool := range []string{"project_github_read", "project_site_fetch", "project_issue_create", "project_issue_comment", "project_job_retry", "project_job_stop", "project_task_create", "project_task_delete"} {
		assert.Contains(t, ProjectsAgentTools, tool)
	}
	// Adding or removing projects and clearing clones stay with the user.
	for _, tool := range []string{"project_add", "project_remove", "project_clone_clear"} {
		assert.NotContains(t, ProjectsAgentTools, tool)
	}
}

// A user-defined agent named "projects" replaces the built-in Code Loop
// agent: the configured agents come back unchanged, as a clone.
func TestEffectiveAgentsKeepsUserDefinedProjectsAgent(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "assistant", Model: Models("anthropic/claude-sonnet-5")},
			{Name: ProjectsAgentName, Model: Models("custom"), Rules: "my rules"},
		},
		Projects: ProjectsConfig{ChatModel: Models("builtin-model")},
	}

	got := EffectiveAgents(cfg)

	assert.Len(t, got, 2)
	assert.Equal(t, cfg.Agents, got)
	assert.Equal(t, "custom", got[1].Model.String())
	assert.Equal(t, "my rules", got[1].Rules)
	assert.Nil(t, got[1].Permissions)
	assert.False(t, got[1].Builtin)

	got[1].Model = Models("changed")
	assert.Equal(t, "custom", cfg.Agents[1].Model.String())
}

// Without a user-defined projects agent, the built-in one is appended after
// the configured agents.
func TestEffectiveAgentsAppendsBuiltInProjectsAgent(t *testing.T) {
	cfg := &Config{
		Agents:   []AgentConfig{{Name: "assistant"}},
		Projects: ProjectsConfig{ChatModel: Models("builtin-model")},
	}

	got := EffectiveAgents(cfg)

	assert.Len(t, got, 2)
	assert.Equal(t, "assistant", got[0].Name)
	assert.Equal(t, ProjectsAgentName, got[1].Name)
	assert.Equal(t, "builtin-model", got[1].Model.String())
	assert.False(t, got[0].Builtin)
	assert.True(t, got[1].Builtin)
	assert.Len(t, cfg.Agents, 1)
}
