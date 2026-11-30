package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
