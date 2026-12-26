package config

import (
	"encoding/json"
	"errors"
	"strings"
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

// Equal compares trimmed, deduplicated models and effective weights in order.
func TestModelListEqual(t *testing.T) {
	tests := []struct {
		name string
		a, b ModelList
		want bool
	}{
		{"both empty", nil, ModelList{}, true},
		{"same models", Models("a", "b"), Models("a", "b"), true},
		{"trimmed and deduplicated", ModelList{{Model: " a "}, {Model: "a"}, {Model: ""}}, Models("a"), true},
		{"zero weight counts as one", ModelList{{Model: "a", Weight: 0}}, ModelList{{Model: "a", Weight: 1}}, true},
		{"different lengths", Models("a"), Models("a", "b"), false},
		{"different model", Models("a", "b"), Models("a", "c"), false},
		{"different order", Models("a", "b"), Models("b", "a"), false},
		{"different weight", ModelList{{Model: "a", Weight: 2}}, Models("a"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.a.Equal(tt.b))
			assert.Equal(t, tt.want, tt.b.Equal(tt.a))
		})
	}
}

// Normalized passes each trimmed model through normalize and drops the
// models it empties or makes duplicates of, keeping the first weight.
func TestModelListNormalizedAppliesNormalize(t *testing.T) {
	list := ModelList{{Model: " Claude/Opus ", Weight: 3}, {Model: "claude/opus"}, {Model: "drop"}, {Model: "codex/gpt-5"}}
	got := list.Normalized(func(model string) string {
		if model == "drop" {
			return ""
		}
		return strings.ToLower(model)
	})
	assert.Equal(t, ModelList{{Model: "claude/opus", Weight: 3}, {Model: "codex/gpt-5"}}, got)
}

// ValidateModelList reports a single model's error with a bare ": " prefix
// and a list entry's with its index.
func TestValidateModelList(t *testing.T) {
	errBad := errors.New("unknown model")
	validate := func(model string) error {
		if model == "bad" {
			return errBad
		}
		return nil
	}
	tests := []struct {
		name    string
		list    ModelList
		wantErr string
	}{
		{"empty list", nil, ""},
		{"single valid", Models("good"), ""},
		{"single invalid", Models("bad"), ": unknown model"},
		{"list valid", ModelList{{Model: "good"}, {Model: "other", Weight: 2}}, ""},
		{"list empty entry", ModelList{{Model: "good"}, {Model: "  "}}, "[1]: empty model"},
		{"list negative weight", ModelList{{Model: "good", Weight: -1}, {Model: "other"}}, "[0]: weight must be positive"},
		{"list invalid entry", ModelList{{Model: "good"}, {Model: "bad"}}, "[1]: unknown model"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateModelList(tt.list, validate)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.wantErr)
			if strings.Contains(tt.wantErr, "unknown model") {
				assert.ErrorIs(t, err, errBad)
			}
		})
	}
}

// Malformed YAML model settings fail to decode instead of being dropped.
func TestModelListYAMLRejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"non-integer weight", "model:\n  - {model: a, weight: lots}\n", "cannot unmarshal"},
		{"nested list entry", "model:\n  - a\n  - [b, c]\n", "line 3: a model list entry must be a model or {model, weight}"},
		{"mapping instead of model", "model: {model: a}\n", "line 1: model must be a model or a list of models"},
		{"undecodable model", "model: !!binary '@@@'\n", "invalid base64"},
		{"undecodable list entry", "model:\n  - a\n  - !!binary '@@@'\n", "invalid base64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out struct {
				Model ModelList `yaml:"model"`
			}
			err := yaml.Unmarshal([]byte(tt.input), &out)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// Malformed JSON model settings fail to decode; null clears the list.
func TestModelListJSONRejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"number", `{"model": 5}`, "model must be a model or a list of models"},
		{"numeric entry", `{"model": ["a", 5]}`, "a model list entry must be a model or {model, weight}"},
		{"non-integer weight", `{"model": [{"model": "a", "weight": "lots"}]}`, "a model list entry must be a model or {model, weight}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out struct {
				Model ModelList `json:"model"`
			}
			require.EqualError(t, json.Unmarshal([]byte(tt.input), &out), tt.wantErr)
		})
	}

	list := Models("a")
	require.NoError(t, list.UnmarshalJSON([]byte("null")))
	assert.Nil(t, list)

	var out struct {
		Model ModelList `json:"model"`
	}
	require.NoError(t, json.Unmarshal([]byte(`{"model": null}`), &out))
	assert.Nil(t, out.Model)
}

// An empty list marshals as an empty string in YAML and JSON.
func TestModelListMarshalsEmptyAsEmptyString(t *testing.T) {
	for _, list := range []ModelList{nil, {}} {
		y, err := list.MarshalYAML()
		require.NoError(t, err)
		assert.Equal(t, "", y)

		j, err := list.MarshalJSON()
		require.NoError(t, err)
		assert.JSONEq(t, `""`, string(j))
	}
}
