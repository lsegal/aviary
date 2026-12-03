package config

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// misspelledConfig is the reproduction from #1937, with typos the misspell
// linter does not flag.
const misspelledConfig = `server:
  port: 47391
  disable_token_auth: true
agents:
  - name: bot
    modell: openai/gpt-5
    permisssions:
      preset: minimal
    task:
      - name: nightly
        schedule: "0 3 * * *"
modelz:
  defaults: []
`

func TestUnknownFieldsReportsMisspelledKeys(t *testing.T) {
	assert.Equal(t, []Issue{
		{LevelWarning, "agents[0].modell", `unknown field (did you mean "model"?)`},
		{LevelWarning, "agents[0].permisssions", `unknown field (did you mean "permissions"?)`},
		{LevelWarning, "agents[0].task", `unknown field (did you mean "tasks"?)`},
		{LevelWarning, "modelz", `unknown field (did you mean "models"?)`},
	}, UnknownFields([]byte(misspelledConfig)))
}

func TestUnknownFieldsNestedPathsAndNoSuggestion(t *testing.T) {
	data := `models:
  providers:
    anthropic:
      auth: auth:anthropic:default
      colour: red
agents:
  - name: bot
    channels:
      - type: slack
        allow_from:
          - "*"
          - from: U123
            restrict_toolz: [web_search]
    tasks:
      - name: nightly
        schedule: "0 3 * * *"
        promt: hi
completely_unrelated: true
`
	assert.Equal(t, []Issue{
		{LevelWarning, "models.providers.anthropic.colour", "unknown field"},
		{LevelWarning, "agents[0].channels[0].allow_from[1].restrict_toolz", `unknown field (did you mean "restrict_tools"?)`},
		{LevelWarning, "agents[0].tasks[0].promt", `unknown field (did you mean "prompt"?)`},
		{LevelWarning, "completely_unrelated", "unknown field"},
	}, UnknownFields([]byte(data)))
}

func TestUnknownFieldsAcceptsValidConfig(t *testing.T) {
	data := `server:
  port: 16677
models:
  defaults:
    model: anthropic/claude-sonnet-5
  cli_definitions:
    robo:
      anything: goes
agents:
  - &base
    name: bot
    model: openai/gpt-5
    permissions:
      preset: minimal
    tasks:
      - name: legacy
        run_agent: claude
        schedule: "0 3 * * *"
  - <<: *base
    name: other
skills:
  web:
    enabled: true
    settings:
      free: form
`
	assert.Empty(t, UnknownFields([]byte(data)))
	assert.Empty(t, UnknownFields([]byte("not: [valid")))
}

func TestValidateIncludesUnknownFieldsFromLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte(misspelledConfig), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Nil(t, cfg.Agents[0].Permissions, "the misspelled block is not applied")

	issues := Validate(cfg, nil)
	assert.Contains(t, issues, Issue{LevelWarning, "agents[0].permisssions", `unknown field (did you mean "permissions"?)`})
	assert.Contains(t, issues, Issue{LevelWarning, "modelz", `unknown field (did you mean "models"?)`})
}

type unknownFieldsInner struct {
	Depth int `yaml:"depth"`
}

type unknownFieldsPtrInline struct {
	Color string `yaml:"color"`
}

type unknownFieldsSample struct {
	Name     string `yaml:"name"`
	Skipped  string `yaml:"-"`
	Untagged int
	hidden   string `yaml:"hidden"` //nolint:unused // exercises the unexported-field skip.
	Opts     string `yaml:",omitempty"`

	unknownFieldsInner      `yaml:",inline"`
	*unknownFieldsPtrInline `yaml:",inline"`
	Scalar                  string `yaml:",inline"`

	Tags  map[string]unknownFieldsInner `yaml:"tags"`
	Items []unknownFieldsInner          `yaml:"items"`
}

func TestCollectYAMLFieldsMatchesYAMLNaming(t *testing.T) {
	fields := map[string]reflect.Type{}
	collectYAMLFields(reflect.TypeFor[unknownFieldsSample](), fields)

	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assert.Equal(t, []string{"color", "depth", "items", "name", "opts", "tags", "untagged"}, keys)
	assert.Equal(t, reflect.TypeFor[int](), fields["untagged"])
	assert.Equal(t, reflect.TypeFor[int](), fields["depth"])
	assert.Equal(t, reflect.TypeFor[string](), fields["color"])
}

func TestWalkUnknownFieldsOnCustomStruct(t *testing.T) {
	data := `name: a
Skipped: x
skipped: y
untagged: 1
Untagged: 2
hidden: z
scalar: s
opts: o
depth: 3
color: red
tags:
  one:
    depth: 1
    dept: 2
  two: notamapping
items: notasequence
`
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(data), &doc))
	var issues []Issue
	walkUnknownFields(&doc, reflect.TypeFor[*unknownFieldsSample](), "", &issues)

	fieldsOf := func(issues []Issue) []string {
		out := make([]string, 0, len(issues))
		for _, issue := range issues {
			out = append(out, issue.Field)
		}
		return out
	}
	assert.Equal(t, []string{"Skipped", "skipped", "Untagged", "hidden", "scalar", "tags.one.dept"}, fieldsOf(issues))
	assert.Equal(t, `unknown field (did you mean "depth"?)`, issues[len(issues)-1].Message)

	issues = nil
	var seq yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("tags: [1, 2]\nitems:\n  - depth: 1\n  - deep: 2\n"), &seq))
	walkUnknownFields(&seq, reflect.TypeFor[unknownFieldsSample](), "", &issues)
	assert.Equal(t, []string{"items[1].deep"}, fieldsOf(issues))
}

func TestWalkUnknownFieldsNilNode(t *testing.T) {
	var issues []Issue
	walkUnknownFields(nil, reflect.TypeFor[Config](), "", &issues)
	assert.Empty(t, issues)
}
