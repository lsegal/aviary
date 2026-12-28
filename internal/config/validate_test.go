package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/cliagent"
)

// authStore returns an authGet that finds only the given keys.
func authStore(keys map[string]string) func(string) (string, error) {
	return func(key string) (string, error) {
		if v, ok := keys[key]; ok {
			return v, nil
		}
		return "", errors.New("not found")
	}
}

func TestValidate_TranscriptionLanguageCase(t *testing.T) {
	issues := Validate(&Config{Transcription: TranscriptionConfig{Language: "EN"}}, nil)
	assert.Equal(t, []string{`language "EN" must be "auto" or an ISO 639-1 code such as "en"`}, issueMessages(issues, "transcription.language"))
	assert.Empty(t, issueMessages(Validate(&Config{Transcription: TranscriptionConfig{Language: "en"}}, nil), "transcription.language"))
}

func TestValidate_ChatAckEmoji(t *testing.T) {
	family := "\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466"
	for _, ok := range []string{"", "👍", "✅", "❤️", "🫡", "👍🏽", family, "🇨🇦", "1️⃣", "‼️"} {
		assert.Empty(t, issueMessages(Validate(&Config{Chat: ChatConfig{AckEmoji: ok}}, nil), "chat.ack_emoji"), "%q", ok)
	}
	for _, bad := range []string{"hello", "a", "👍👍", family + family, family + "\U0001F468\u200d\U0001F469", ":thumbsup:", "1"} {
		msgs := issueMessages(Validate(&Config{Chat: ChatConfig{AckEmoji: bad}}, nil), "chat.ack_emoji")
		assert.Len(t, msgs, 1, "%q", bad)
		assert.True(t, anyContains(msgs, "must be a single emoji"), "%q: %q", bad, msgs)
	}
}

func TestValidate_AgentUsesDefaultModel(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{Defaults: &ModelDefaults{Model: Models("bogus")}},
		Agents: []AgentConfig{{Name: "bot"}},
	}
	msgs := issueMessages(Validate(cfg, nil), "agents[0].model")
	assert.Len(t, msgs, 1, "the default model is checked, not reported as missing")
	assert.True(t, anyContains(msgs, `invalid model "bogus"`), "got %q", msgs)
}

// anyContains reports whether any message contains sub.
func anyContains(msgs []string, sub string) bool {
	for _, m := range msgs {
		if strings.Contains(m, sub) {
			return true
		}
	}
	return false
}

func TestValidate_TaskErrors(t *testing.T) {
	agent := func(tasks ...TaskConfig) *Config {
		return &Config{Agents: []AgentConfig{{
			Name:     "bot",
			Model:    Models("ollama/llama"),
			Channels: []ChannelConfig{{Type: "slack", ID: "team", Name: "Team", AllowFrom: []AllowFromEntry{{From: "*"}}}},
			Tasks:    tasks,
		}}}
	}
	tests := []struct {
		name  string
		task  TaskConfig
		field string
		want  string
	}{
		{"missing name", TaskConfig{Schedule: "* * * * *", Prompt: "p"}, "agents[0].tasks[0].name", "task name is required"},
		{"workflow without channel", TaskConfig{Name: "w", Trigger: TriggerMessage, Prompt: "p"}, "agents[0].tasks[0].channel", "workflows require the channel whose messages trigger them"},
		{"invalid type", TaskConfig{Name: "t", Type: "shell", Schedule: "* * * * *", Prompt: "p"}, "agents[0].tasks[0].type", `invalid task type "shell"; must be "prompt", "script" or "project"`},
		{"empty script", TaskConfig{Name: "t", Type: "script", Schedule: "* * * * *"}, "agents[0].tasks[0].prompt", "script tasks require non-empty prompt content"},
		{"project workflow", TaskConfig{Name: "w", Type: "project", Project: "lsegal/aviary", Trigger: TriggerMessage, Channel: "Team", Prompt: "p"}, "agents[0].tasks[0].type", "workflows run prompt or script content, not project tasks"},
		{"workflow model", TaskConfig{Name: "w", Trigger: TriggerMessage, Channel: "Team", Prompt: "p", Model: Models("nope")}, "agents[0].tasks[0].model", `invalid model "nope"`},
		{"project task model without provider", TaskConfig{Name: "t", Type: "project", Project: "lsegal/aviary", Schedule: "* * * * *", Prompt: "p", Model: Models("/x")}, "agents[0].tasks[0].model", `invalid model "/x"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msgs := issueMessages(Validate(agent(tt.task), nil), tt.field)
			assert.True(t, anyContains(msgs, tt.want), "got %q", msgs)
		})
	}
}

func TestValidate_ModelCredentials(t *testing.T) {
	agent := func(model string) *Config {
		return &Config{Agents: []AgentConfig{{Name: "bot", Model: Models(model)}}}
	}
	t.Run("google needs a gemini key", func(t *testing.T) {
		msgs := issueMessages(Validate(agent("google/gemini-3"), authStore(nil)), "agents[0].model")
		assert.Equal(t, []string{`credential "gemini:default" not found in auth store — run 'aviary auth set gemini:default <your-api-key>'`}, msgs)
		assert.Empty(t, issueMessages(Validate(agent("google/gemini-3"), authStore(map[string]string{"gemini:default": "k"})), "agents[0].model"))
	})
	t.Run("github copilot accepts either credential", func(t *testing.T) {
		msgs := issueMessages(Validate(agent("github-copilot/gpt-5"), authStore(nil)), "agents[0].model")
		assert.Equal(t, []string{`credential "github-copilot:default" not found in auth store — run 'aviary auth login github-copilot' or set GH_TOKEN/GITHUB_TOKEN`}, msgs)
		assert.Empty(t, issueMessages(Validate(agent("github-copilot/gpt-5"), authStore(map[string]string{"github-copilot:default": "k"})), "agents[0].model"))
	})
	t.Run("anthropic api key without oauth", func(t *testing.T) {
		assert.Empty(t, issueMessages(Validate(agent("anthropic/claude"), authStore(map[string]string{"anthropic:default": "k"})), "agents[0].model"))
	})
}

func TestCLIBackends_DefaultsAndFallbacks(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{Defaults: &ModelDefaults{
			Model:     Models("claude/opus"),
			Fallbacks: []string{"codex/gpt-5", "claude/sonnet", "openai/gpt-5"},
		}},
		Agents: []AgentConfig{{Name: "bot", Model: Models("anthropic/claude"), Fallbacks: []string{"cli/gemini/pro"}}},
	}
	assert.Equal(t, []cliagent.Backend{"claude", "codex", "gemini"}, CLIBackends(cfg))
}

func TestValidate_ChannelChecks(t *testing.T) {
	disabled := false
	typing := true
	cfg := &Config{Agents: []AgentConfig{{
		Name:  "bot",
		Model: Models("ollama/llama"),
		Channels: []ChannelConfig{{
			Type:       "discord",
			ID:         "d1",
			URL:        "auth:  ",
			ShowTyping: &typing,
			AllowFrom:  []AllowFromEntry{{From: "*", Enabled: &disabled}, {From: " "}},
		}},
	}}}
	issues := Validate(cfg, nil)
	assert.Equal(t, []string{"show_typing is only supported for signal and Slack; discord apps cannot send typing indicators, including in direct messages"}, issueMessages(issues, "agents[0].channels[0].show_typing"))
	assert.Empty(t, issueMessages(issues, "agents[0].channels[0].allowFrom[0].from"), "disabled entries are skipped")
	assert.Equal(t, []string{`allowFrom entry must have a non-empty "from" field`}, issueMessages(issues, "agents[0].channels[0].allowFrom[1].from"))
	assert.Empty(t, issueMessages(issues, "agents[0].channels[0].allowFrom"), "one entry is enabled")
	assert.Equal(t, []string{`malformed auth reference "auth:  "; expected format auth:<key>`}, issueMessages(issues, "agents[0].channels[0].url"))
}

func TestValidate_ProviderAuth(t *testing.T) {
	cfg := &Config{Models: ModelsConfig{Providers: map[string]ProviderConfig{
		"literal": {Auth: "sk-literal"},
		"missing": {Auth: "auth:missing:key"},
		"present": {Auth: "auth:present:key"},
	}}}
	issues := Validate(cfg, authStore(map[string]string{"present:key": "v"}))
	assert.Empty(t, issueMessages(issues, `models.providers["literal"].auth`))
	assert.Empty(t, issueMessages(issues, `models.providers["present"].auth`))
	assert.Equal(t, []string{`auth reference "auth:missing:key" not found in credential store — run 'aviary auth set missing:key <api-key>'`}, issueMessages(issues, `models.providers["missing"].auth`))
}

func TestValidate_SchedulerConcurrencyType(t *testing.T) {
	issues := Validate(&Config{Scheduler: SchedulerConfig{Concurrency: true}}, nil)
	assert.Equal(t, []string{`unexpected type bool (value true); must be "auto" or a positive integer`}, issueMessages(issues, "scheduler.concurrency"))
}

func TestValidAuthRef(t *testing.T) {
	assert.True(t, validAuthRef("auth:key"))
	assert.False(t, validAuthRef("auth: "))
	assert.False(t, validAuthRef("key"))
}

func TestUniqueProviderModels_SkipsMalformed(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{Defaults: &ModelDefaults{Fallbacks: []string{"", "noslash"}}},
		Agents: []AgentConfig{{Name: "bot", Fallbacks: []string{"openai/gpt-5", "claude/opus"}}},
	}
	assert.Equal(t, map[string]string{"openai": "openai/gpt-5"}, UniqueProviderModels(cfg))
}

func TestValidate_ProjectsSettings(t *testing.T) {
	cfg := &Config{Projects: ProjectsConfig{Fallbacks: []string{"openai/gpt-5"}, QuotaLowWater: 101}}
	issues := Validate(cfg, nil)
	assert.Equal(t, []string{"fallbacks apply only with projects.model set"}, issueMessages(issues, "projects.fallbacks"))
	assert.Equal(t, []string{`model "openai/gpt-5" is not a model of a provider reached through a CLI; project jobs run on CLI providers, such as claude/opus`}, issueMessages(issues, "projects.fallbacks[0]"))
	assert.Equal(t, []string{"must be a percent from 0 to 100, got 101"}, issueMessages(issues, "projects.quota_low_water"))
	assert.Empty(t, issueMessages(Validate(&Config{Projects: ProjectsConfig{QuotaLowWater: 100}}, nil), "projects.quota_low_water"))
}

func TestValidate_ProjectTargetMustParse(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Projects: []ProjectConfig{{Target: "not a valid target!!"}, {Target: "https://example.com/acme/one"}}}}}
	issues := Validate(cfg, nil)
	assert.Equal(t, []string{`"not a valid target!!": target must be OWNER/REPO or a GitHub repository/project URL`}, issueMessages(issues, "agents[0].projects[0].target"))
	assert.Equal(t, []string{`"https://example.com/acme/one": target must be OWNER/REPO or a GitHub repository/project URL`}, issueMessages(issues, "agents[0].projects[1].target"))
}

func TestValidate_ProjectTargetSpellingsAreOneProject(t *testing.T) {
	spellings := []ProjectConfig{{Target: "acme/one"}, {Target: "https://github.com/acme/one"}, {Target: "ACME/ONE/"}, {Target: "https://github.com/Acme/One.git"}}
	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Projects: spellings}}}
	issues := Validate(cfg, nil)
	assert.Empty(t, issueMessages(issues, "agents[0].projects[0].target"))
	assert.Equal(t, []string{`https://github.com/acme/one is listed more than once for agent "bot" (as acme/one)`}, issueMessages(issues, "agents[0].projects[1].target"))
	assert.Equal(t, []string{`ACME/ONE/ is listed more than once for agent "bot" (as acme/one)`}, issueMessages(issues, "agents[0].projects[2].target"))
	assert.Equal(t, []string{`https://github.com/Acme/One.git is listed more than once for agent "bot" (as acme/one)`}, issueMessages(issues, "agents[0].projects[3].target"))

	for _, spelling := range spellings[1:] {
		cfg := &Config{Agents: []AgentConfig{
			{Name: "bot", Projects: []ProjectConfig{{Target: "acme/one"}}},
			{Name: "other", Projects: []ProjectConfig{spelling}},
		}}
		assert.Equal(t, []string{spelling.Target + ` is already owned by agent "bot"; a project belongs to exactly one agent`}, issueMessages(Validate(cfg, nil), "agents[1].projects[0]"), spelling.Target)
	}

	// Distinct projects of one repository are not duplicates.
	cfg = &Config{Agents: []AgentConfig{{Name: "bot", Projects: []ProjectConfig{{Target: "acme/one"}, {Target: "https://github.com/acme/one/discussions"}, {Target: "https://github.com/orgs/acme/projects/1"}}}}}
	for _, issue := range Validate(cfg, nil) {
		assert.NotContains(t, issue.Field, "projects[", issue.Message)
	}
}

func TestValidate_ProjectTaskOwnerMatchesSpellings(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{
		{Name: "bot", Projects: []ProjectConfig{{Target: "acme/one"}}},
		{Name: "other", Tasks: []TaskConfig{{Name: "t", Project: "https://github.com/ACME/one"}, {Name: "u", Project: "not valid!"}}},
	}}
	issues := Validate(cfg, nil)
	assert.Equal(t, []string{`https://github.com/ACME/one belongs to agent "bot", not "other"; its runs use "bot"'s models`}, issueMessages(issues, "agents[1].tasks[0].project"))
	assert.Empty(t, issueMessages(issues, "agents[1].tasks[1].project"))
}

func TestValidate_ProjectNeedsTarget(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Projects: []ProjectConfig{{Target: "  "}}}}}
	assert.Equal(t, []string{"a project needs a target"}, issueMessages(Validate(cfg, nil), "agents[0].projects[0].target"))
}

func TestValidate_ModelListEmptyEntry(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: ModelList{{Model: "ollama/a"}, {Model: " "}}}}}
	issues := Validate(cfg, nil)
	assert.Equal(t, []string{"empty model in model list"}, issueMessages(issues, "agents[0].model[1]"))
	assert.Empty(t, issueMessages(issues, "agents[0].model[0]"))
}

func TestValidateWorkflowOverlap(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{
		Name:     "bot",
		Channels: []ChannelConfig{{Type: "slack", ID: "team", Name: "Team"}},
		Tasks:    []TaskConfig{{Name: "w", Prompt: "hi", Trigger: TriggerMessage, Channel: "Team", Overlap: "bogus"}},
	}}}
	taskErrors := func() []Issue {
		var out []Issue
		for _, issue := range Validate(cfg, nil) {
			if issue.Level == LevelError {
				out = append(out, issue)
			}
		}
		return out
	}
	issues := taskErrors()
	require.Len(t, issues, 1)
	assert.Equal(t, "agents[0].tasks[0].overlap", issues[0].Field)
	assert.Contains(t, issues[0].Message, `invalid overlap "bogus"`)

	cfg.Agents[0].Tasks[0].Overlap = "skip"
	assert.Empty(t, taskErrors())
}

func TestValidateTask(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{
		Name:     "bot",
		Channels: []ChannelConfig{{Type: "slack", ID: "team", Name: "Team"}},
		Tasks:    []TaskConfig{{Name: "broken", Prompt: "hi", Every: "1h", Target: "channel:Gone"}},
	}}}
	ok := TaskConfig{Name: "new", Prompt: "hi", Every: "1h", Target: "channel:Team"}
	assert.NoError(t, ValidateTask(cfg, "bot", ok), "errors in other tasks are not this task's")
	assert.Len(t, cfg.Agents[0].Tasks, 1, "cfg is left unchanged")

	bad := ok
	bad.Target = "channel:Nope"
	assert.EqualError(t, ValidateTask(cfg, "bot", bad), `target: agent "bot" has no channel named "Nope"`)

	fixed := cfg.Agents[0].Tasks[0]
	fixed.Target = "channel:Team"
	assert.NoError(t, ValidateTask(cfg, "bot", fixed), "a task with the same name is replaced")

	bad.Overlap = "bogus"
	bad.Target = ""
	assert.ErrorContains(t, ValidateTask(cfg, "bot", bad), `invalid overlap "bogus"`)

	taskLevel := ok
	taskLevel.Match = "deploy"
	assert.EqualError(t, ValidateTask(cfg, "bot", taskLevel),
		"channel, entry and match are only supported for workflows (trigger: message)",
		"an error on the task itself is returned without a field prefix")

	assert.ErrorContains(t, ValidateTask(cfg, "nobody", ok), `agent "nobody" not found`)
}

func TestValidate_SignalChannelFields(t *testing.T) {
	signal := func(id, url, token string) []Issue {
		return Validate(&Config{Agents: []AgentConfig{{
			Name:     "bot",
			Model:    Models("ollama/llama"),
			Channels: []ChannelConfig{{Type: "signal", ID: id, URL: url, Token: token, AllowFrom: []AllowFromEntry{{From: "*"}}}},
		}}}, nil)
	}
	levels := func(issues []Issue, field string) []IssueLevel {
		var out []IssueLevel
		for _, iss := range issues {
			if iss.Field == field {
				out = append(out, iss.Level)
			}
		}
		return out
	}
	const f = "agents[0].channels[0]"

	ok := signal("+15551234567", "127.0.0.1:7583", "")
	assert.Empty(t, levels(ok, f+".id"))
	assert.Empty(t, levels(ok, f+".url"))
	assert.Empty(t, levels(ok, f+".token"))
	assert.Empty(t, levels(signal("+15551234567", "auth:signal_addr", ""), f+".url"), "auth refs are not parsed")

	// A Slack channel switched to Signal keeps its ID, xapp- token and bot token.
	switched := signal("ws-bot", "xapp-fake", "xoxb-fake-one")
	assert.Equal(t, []IssueLevel{LevelWarning}, levels(switched, f+".id"))
	assert.Equal(t, []string{"signal daemon address looks like a Slack token; expected host:port (e.g. 127.0.0.1:7583)"}, issueMessages(switched, f+".url"))
	assert.Equal(t, []IssueLevel{LevelError}, levels(switched, f+".url"))
	assert.Equal(t, []IssueLevel{LevelWarning}, levels(switched, f+".token"))

	for _, bad := range []string{"localhost", "127.0.0.1:0", "127.0.0.1:99999", ":7583", "http://localhost:8080"} {
		assert.Equal(t, []IssueLevel{LevelWarning}, levels(signal("+15551234567", bad, ""), f+".url"), bad)
	}
	assert.Equal(t, []IssueLevel{LevelWarning}, levels(signal("+1555", "", ""), f+".id"), "too short for E.164")
}

func TestValidate_GroupChatHistory(t *testing.T) {
	for v, wantErr := range map[int]bool{-7: true, -2: true, -1: false, 0: false, 100: false} {
		cfg := &Config{Agents: []AgentConfig{{
			Name:     "bot",
			Model:    Models("ollama/llama"),
			Channels: []ChannelConfig{{Type: "discord", ID: "d1", GroupChatHistory: v, AllowFrom: []AllowFromEntry{{From: "*"}}}},
		}}}
		msgs := issueMessages(Validate(cfg, nil), "agents[0].channels[0].group_chat_history")
		if wantErr {
			assert.Len(t, msgs, 1, "value %d", v)
			assert.Contains(t, msgs[0], "whole number of at least -1")
		} else {
			assert.Empty(t, msgs, "value %d", v)
		}
	}
}
