package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidate_AgentFallbacks(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{
		{Name: "bot", Model: Models("ollama/llama3")},
		{Name: "creds", Model: Models("anthropic/claude-sonnet-4-5"), Fallbacks: []string{"noslash", "bogusprov/x", "openai/gpt-5"}},
		{Name: "fbagent", Model: Models("ollama/llama3"), Fallbacks: []string{"noslash"}},
	}}
	issues := Validate(cfg, authStore(nil))

	for _, field := range []string{"agents[1].fallbacks[0]", "agents[2].fallbacks[0]"} {
		msgs := issueMessages(issues, field)
		if assert.Len(t, msgs, 1, field) {
			assert.Contains(t, msgs[0], `invalid model "noslash": expected format <provider>/<model-name>`)
		}
	}
	if msgs := issueMessages(issues, "agents[1].fallbacks[1]"); assert.Len(t, msgs, 1) {
		assert.Contains(t, msgs[0], "bogusprov")
	}
	if msgs := issueMessages(issues, "agents[1].fallbacks[2]"); assert.Len(t, msgs, 1) {
		assert.Contains(t, msgs[0], `credential "openai:default" not found`)
	}
	for _, iss := range issues {
		if iss.Field == "agents[1].fallbacks[2]" {
			assert.Equal(t, LevelWarning, iss.Level)
		}
	}

	valid := &Config{Agents: []AgentConfig{{Name: "a", Model: Models("ollama/llama3"), Fallbacks: []string{"ollama/qwen3"}}}}
	assert.Empty(t, issueMessages(Validate(valid, nil), "agents[0].fallbacks[0]"))
}

func TestModelIssues(t *testing.T) {
	cfg := &Config{}
	assert.NotEmpty(t, ModelIssues(cfg, "noslash", nil))
	assert.NotEmpty(t, ModelIssues(cfg, "bogusprov/x", nil))
	assert.NotEmpty(t, ModelIssues(cfg, "openai/gpt-5", authStore(nil)))
	assert.Empty(t, ModelIssues(cfg, "openai/gpt-5", authStore(map[string]string{"openai:default": "k"})))
	assert.Empty(t, ModelIssues(cfg, "ollama/llama3", authStore(nil)))
}
