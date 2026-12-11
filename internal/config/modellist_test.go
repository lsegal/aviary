package config

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// A model setting reads a single model or a list with optional weights
// (issue #2718), and writes a single model back as a plain string.
func TestModelListYAMLAcceptsAStringOrAList(t *testing.T) {
	var single struct {
		Model ModelList `yaml:"model"`
	}
	require.NoError(t, yaml.Unmarshal([]byte("model: claude/opus\n"), &single))
	assert.Equal(t, Models("claude/opus"), single.Model)
	out, err := yaml.Marshal(single)
	require.NoError(t, err)
	assert.Equal(t, "model: claude/opus\n", string(out))

	var list struct {
		Model ModelList `yaml:"model"`
	}
	require.NoError(t, yaml.Unmarshal([]byte("model:\n  - claude/opus\n  - {model: codex/gpt-5, weight: 2}\n"), &list))
	assert.Equal(t, ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5", Weight: 2}}, list.Model)
	assert.Equal(t, []int{1, 2}, list.Model.Weights())
	out, err = yaml.Marshal(list)
	require.NoError(t, err)
	assert.Equal(t, "model:\n    - claude/opus\n    - model: codex/gpt-5\n      weight: 2\n", string(out))

	var bad struct {
		Model ModelList `yaml:"model"`
	}
	assert.Error(t, yaml.Unmarshal([]byte("model: {a: b}\n"), &bad))
}

func TestModelListJSONAcceptsAStringOrAList(t *testing.T) {
	var list ModelList
	require.NoError(t, json.Unmarshal([]byte(`"claude/opus"`), &list))
	assert.Equal(t, Models("claude/opus"), list)
	data, err := json.Marshal(list)
	require.NoError(t, err)
	assert.JSONEq(t, `"claude/opus"`, string(data))

	require.NoError(t, json.Unmarshal([]byte(`["claude/opus", {"model": "codex/gpt-5", "weight": 3}]`), &list))
	assert.Equal(t, ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5", Weight: 3}}, list)
	data, err = json.Marshal(list)
	require.NoError(t, err)
	assert.JSONEq(t, `["claude/opus", {"model": "codex/gpt-5", "weight": 3}]`, string(data))

	require.NoError(t, json.Unmarshal([]byte(`""`), &list))
	assert.True(t, list.Empty())
	assert.Error(t, json.Unmarshal([]byte(`42`), &list))
}

func TestParseModelList(t *testing.T) {
	list, err := ParseModelList(" claude/opus , codex/gpt-5*2 ,")
	require.NoError(t, err)
	assert.Equal(t, ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5", Weight: 2}}, list)
	assert.Equal(t, "claude/opus,codex/gpt-5*2", list.String())
	assert.Equal(t, []string{"claude/opus", "codex/gpt-5"}, list.Names())
	assert.True(t, list.Multiple())

	_, err = ParseModelList("claude/opus*0")
	assert.ErrorContains(t, err, "weight")
	_, err = ParseModelList("*2")
	assert.ErrorContains(t, err, "missing model")
}

func TestModelBalanceDefaultsToRoundRobin(t *testing.T) {
	for in, want := range map[string]string{"": ModelBalanceRoundRobin, " Random ": ModelBalanceRandom, "round_robin": ModelBalanceRoundRobin} {
		got, err := NormalizeModelBalance(in)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err := NormalizeModelBalance("fastest")
	assert.ErrorContains(t, err, "round_robin, random")
	assert.Equal(t, ModelBalanceRoundRobin, EffectiveModelBalance("fastest"))
}

// Every entry of a list is validated as a single model is, with its index
// in the field name.
func TestValidateChecksEveryModelOfAList(t *testing.T) {
	fakeCLIOnPath(t, "claude")
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:         "coder",
			Model:        ModelList{{Model: "anthropic/claude-opus-5-5"}, {Model: "nope/x"}},
			ModelBalance: "fastest",
		}},
		Projects: ProjectsConfig{Model: ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5"}, {Model: "claude/sonnet", Weight: -1}}},
	}
	errors := map[string]string{}
	for _, issue := range Validate(cfg, nil) {
		errors[issue.Field] += issue.Message
	}
	assert.Contains(t, errors, "agents[0].model[1]")
	assert.NotContains(t, errors, "agents[0].model[0]")
	assert.Contains(t, errors["agents[0].model_balance"], "must be one of")
	assert.Contains(t, errors["projects.model[1]"], "the codex CLI is not installed")
	assert.NotContains(t, errors, "projects.model[0]")
	assert.Contains(t, errors["projects.model[2].weight"], "positive")

	assert.ErrorContains(t, ValidateModelOverride(ModelsConfig{}, "projects.", ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5"}}, nil), "projects.model[1]:")
}

// A project's primaries come before its fallbacks, as specs with their
// weights, and a spec listed as a primary is not repeated as a fallback.
func TestProjectJobSpecsKeepPrimariesAndBalance(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{Name: "coder", Model: Models("claude/sonnet")}}}
	project := NewModelChoice(ModelList{{Model: "claude:opus"}, {Model: "codex/gpt-5", Weight: 2}}, "random", []string{"codex/gpt-5", "gemini/flash"})
	specs := ProjectJobSpecs(cfg, "coder", project)
	assert.Equal(t, ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5", Weight: 2}}, specs.Model)
	assert.Equal(t, []string{"gemini/flash"}, specs.Fallbacks)
	assert.Equal(t, ModelBalanceRandom, specs.Balance)
	assert.True(t, specs.Balanced())

	agent := &Config{Agents: []AgentConfig{{Name: "coder", Model: Models("claude/opus", "codex/gpt-5"), ModelBalance: "random", Fallbacks: []string{"gemini/flash"}}}}
	specs = ProjectJobSpecs(agent, "coder", ModelChoice{})
	assert.Equal(t, []string{"claude/opus", "codex/gpt-5", "gemini/flash"}, specs.Chain())
	assert.Equal(t, ModelBalanceRandom, specs.Balance)
	assert.Equal(t, "from agent coder", ProjectModelSource(agent, "coder", ModelChoice{}))
}
