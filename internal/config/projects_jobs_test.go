package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectJobSpecsComeFromTheOwningAgent(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "coder", Model: Models("cli/claude/opus"), Fallbacks: []string{"cli/codex/gpt-5.6-terra:high", "cli/claude/opus"},
				Projects: AgentProjectsConfig{{Target: "o/shared"}}},
			{Name: "api", Model: Models("anthropic/claude-sonnet-5-5"), Fallbacks: []string{"cli/gemini/gemini-3.5-flash"},
				Projects: AgentProjectsConfig{{Target: "o/own"}}},
			{Name: "plain"},
		},
		Models: ModelsConfig{Defaults: &ModelDefaults{Model: Models("anthropic/claude-sonnet-5-5"), Fallbacks: []string{"cli/codex/gpt-5.6-terra"}}},
	}
	assert.Equal(t, "coder", cfg.ProjectOwner("o/shared"))
	assert.Equal(t, "api", cfg.ProjectOwner(" o/own "))
	assert.Equal(t, "", cfg.ProjectOwner("o/unlisted"), "no agent owns an unlisted project")

	assert.Equal(t, []string{"claude/opus", "codex/gpt-5.6-terra:high"}, ProjectJobSpecs(cfg, "coder", ModelChoice{}).Chain(), "duplicates drop out")
	assert.Equal(t, []string{"aviary/api", "gemini/gemini-3.5-flash"}, ProjectJobSpecs(cfg, "api", ModelChoice{}).Chain(), "an API model runs the job on the agent")
	assert.Equal(t, []string{"aviary/plain", "codex/gpt-5.6-terra"}, ProjectJobSpecs(cfg, "plain", ModelChoice{}).Chain(), "no model takes models.defaults")
	assert.Equal(t, []string{"codex/gpt-5.6-terra"}, ProjectJobSpecs(cfg, "", ModelChoice{}).Chain(), "no agent takes the CLI models of models.defaults")
	assert.Empty(t, ProjectJobSpecs(cfg, "nobody", ModelChoice{}).Chain())
}

// A CLI provider model is a job spec whether or not it carries the cli/
// prefix, so claude/opus runs jobs on the claude CLI, not on the agent.
func TestProjectJobSpecsTakeCLIProviderModelsInBothForms(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "coder", Model: Models("claude/opus"), Fallbacks: []string{"cli/claude/opus", "gemini/gemini-3.5-flash", "anthropic/claude-sonnet-5-5"}},
		},
	}
	assert.Equal(t, []string{"claude/opus", "gemini/gemini-3.5-flash", "aviary/coder"}, ProjectJobSpecs(cfg, "coder", ModelChoice{}).Chain())
}

func TestCLIModelsWithoutSessionsOnlyWarn(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "cline", Model: Models("cli/cline/m")},
			{Name: "custom", Model: Models("cli/mytool/m1")},
			{Name: "bogus", Model: Models("cli/nosuchcli/x")},
		},
		Models: ModelsConfig{CLIDefinitions: map[string]any{"mytool": map[string]any{"binary": "mytool"}}},
	}
	issues := Validate(cfg, nil)
	level := func(field string) string {
		for _, issue := range issues {
			if issue.Field == field {
				return string(issue.Level)
			}
		}
		return ""
	}
	assert.Equal(t, string(LevelWarning), level("agents[0].model"), issues)
	assert.Equal(t, string(LevelWarning), level("agents[1].model"), issues)
	assert.Equal(t, string(LevelError), level("agents[2].model"), issues)
}

// A CLI whose definition resumes its sessions answers agent prompts, built in
// or from models.cli_definitions, so only its installation is checked (#826).
func TestResumableCLIModelsAnswerPrompts(t *testing.T) {
	fakeCLIOnPath(t, "gemini")
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "gem", Model: Models("gemini/gemini-3.5-flash")},
			{Name: "custom", Model: Models("cli/mytool/m1")},
		},
		Models: ModelsConfig{CLIDefinitions: map[string]any{"mytool": map[string]any{
			"binary":  "gemini",
			"session": map[string]any{"assign": "aviary"},
			"output":  map[string]any{"format": "gemini-json"},
			"args": map[string]any{
				"run":    []any{map[string]any{"args": []any{"--session-id", "{session}", "-p", "{prompt}"}}},
				"resume": []any{map[string]any{"args": []any{"--resume", "{session}", "-p", "{prompt}"}}},
			},
		}}},
	}
	assert.Empty(t, Validate(cfg, nil))
	assert.ElementsMatch(t, []string{"gemini", "mytool"}, []string{string(CLIBackends(cfg)[0]), string(CLIBackends(cfg)[1])})
}

func TestProjectCLIProvidersAreOnlyTheOnesTheProjectUses(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "coder", Model: Models("claude/opus"), Fallbacks: []string{"anthropic/claude-sonnet-5-5"},
				Projects: AgentProjectsConfig{{Target: "o/r"}}},
			{Name: "other", Model: Models("opencode/m")},
		},
	}
	assert.Equal(t, []string{"claude"}, ProjectCLIProviders(cfg, "coder", "o/r", nil), "an API fallback runs on the agent, not a CLI")
	assert.Equal(t, []string{"codex"}, ProjectCLIProviders(cfg, "coder", "o/r", []string{"cli/codex:high", "anthropic/claude-sonnet-5-5"}), "unsaved models replace the agent's")
	assert.Empty(t, ProjectCLIProviders(cfg, "coder", "o/r", []string{}))

	cfg.Agents[0].Fallbacks = []string{"cli/gemini/gemini-3.5-flash"}
	cfg.Projects = ProjectsConfig{ChatModel: Models("codex/gpt-5.6-terra"), ChatFallbacks: []string{"cline/m"}, UnblockAgent: "agy/m:high"}
	cfg.Agents[1].Tasks = []TaskConfig{
		{Name: "nightly", Project: "o/r", Model: Models("cli/muse/m")},
		{Name: "elsewhere", Project: "o/other", Model: Models("cli/qwen/m")},
		{Name: "default", Project: "o/r"},
	}
	assert.Equal(t, []string{"agy", "claude", "cline", "codex", "gemini", "muse"}, ProjectCLIProviders(cfg, "coder", "o/r", nil),
		"fallbacks, the chat agent, the unblock agent and tasks targeting the project count")
}

func TestProjectModelOverrideWinsOverTheAgent(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/sonnet"), Fallbacks: []string{"gemini/gemini-3.5-flash"},
			Projects: AgentProjectsConfig{{Target: "o/r"}}}},
	}
	assert.Equal(t, []string{"claude/sonnet", "gemini/gemini-3.5-flash"}, ProjectJobSpecs(cfg, "coder", ModelChoice{}).Chain(), "an empty override inherits the agent's")
	assert.Equal(t, "from agent coder", ProjectModelSource(cfg, "coder", ModelChoice{}))
	assert.Equal(t, "from models.defaults", ProjectModelSource(cfg, "", ModelChoice{}))

	cfg.Projects.Fallbacks = []string{"codex/gpt-5.6"}
	assert.Equal(t, []string{"claude/sonnet", "gemini/gemini-3.5-flash"}, ProjectJobSpecs(cfg, "coder", ModelChoice{}).Chain(), "fallbacks alone override nothing")

	cfg.Projects.Model = Models("claude:opus")
	assert.Equal(t, []string{"claude/opus", "codex/gpt-5.6"}, ProjectJobSpecs(cfg, "coder", ModelChoice{}).Chain(), "the override replaces the agent's model and fallbacks")
	assert.Equal(t, []string{"claude/opus", "codex/gpt-5.6"}, ProjectJobSpecs(cfg, "", ModelChoice{}).Chain(), "the override applies to a watch no agent owns")
	assert.Equal(t, "project override", ProjectModelSource(cfg, "coder", ModelChoice{}))
	assert.Equal(t, []string{"claude", "codex"}, ProjectCLIProviders(cfg, "coder", "o/r", []string{"gemini/gemini-3.5-flash"}),
		"the skills check follows the override, not the agent's models")
}

func TestNormalizeProjectModel(t *testing.T) {
	for in, want := range map[string]string{
		" claude:opus ":      "claude/opus",
		"claude/opus":        "claude/opus",
		"codex/gpt-5.6:high": "codex/gpt-5.6:high",
		"cli/claude/opus":    "cli/claude/opus",
		"nosuch:model":       "nosuch:model",
		"":                   "",
	} {
		assert.Equal(t, want, NormalizeProjectModel(ModelsConfig{}, in), in)
	}
}

func TestValidateProjectModel(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, exeName("claude")), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", bin)

	assert.NoError(t, ValidateProjectModel(ModelsConfig{}, ""))
	assert.NoError(t, ValidateProjectModel(ModelsConfig{}, "claude:opus"))
	assert.NoError(t, ValidateProjectModel(ModelsConfig{}, "cli/claude/opus"))
	assert.ErrorContains(t, ValidateProjectModel(ModelsConfig{}, "nosuch/model"), `unknown provider "nosuch"`)
	assert.ErrorContains(t, ValidateProjectModel(ModelsConfig{}, "cli/nosuch/model"), `unknown provider "nosuch"`)
	assert.ErrorContains(t, ValidateProjectModel(ModelsConfig{}, "anthropic/claude-sonnet-5-5"), "not a model of a provider reached through a CLI")
	assert.ErrorContains(t, ValidateProjectModel(ModelsConfig{}, "codex/gpt-5.6"), "the codex CLI is not installed")

	assert.ErrorContains(t, ValidateProjectModels(ModelsConfig{}, ProjectsConfig{Fallbacks: []string{"claude/opus"}}), "only with projects.model set")
	assert.ErrorContains(t, ValidateProjectModels(ModelsConfig{}, ProjectsConfig{Model: Models("claude/opus"), Fallbacks: []string{"codex/gpt-5.6"}}), "projects.fallbacks[0]")

	issues := Validate(&Config{Projects: ProjectsConfig{Model: Models("nosuch/model"), Fallbacks: []string{"claude/opus"}}}, nil)
	fields := []string{}
	for _, issue := range issues {
		if issue.Level == LevelError {
			fields = append(fields, issue.Field)
		}
	}
	assert.Equal(t, []string{"projects.model"}, fields, issues)
}

// exeName is name as an executable on PATH: Windows needs the .exe extension.
func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// A saved project's own model and fallbacks win over the shared
// projects.model and the owning agent's (#1905).
func TestSavedProjectModelWinsOverSharedAndAgent(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/sonnet"), Fallbacks: []string{"gemini/gemini-3.5-flash"},
			Projects: AgentProjectsConfig{
				{Target: "o/own", Model: Models("codex:gpt-5"), Fallbacks: []string{"claude/opus", " "}},
				{Target: "o/inherits"},
			}}},
	}
	saved := AgentProjectsConfig(cfg.ProjectList()).Models()
	assert.Equal(t, map[string]ModelChoice{"o/own": {Model: Models("codex:gpt-5"), Balance: ModelBalanceRoundRobin, Fallbacks: []string{"claude/opus", " "}}}, saved, "only projects with a model are listed")

	assert.Equal(t, []string{"codex/gpt-5", "claude/opus"}, ProjectJobSpecs(cfg, "coder", saved["o/own"]).Chain())
	assert.Equal(t, "from project", ProjectModelSource(cfg, "coder", saved["o/own"]))
	assert.Equal(t, []string{"claude/sonnet", "gemini/gemini-3.5-flash"}, ProjectJobSpecs(cfg, "coder", saved["o/inherits"]).Chain(), "a project without a model inherits the agent's")
	assert.Equal(t, "from agent coder", ProjectModelSource(cfg, "coder", saved["o/inherits"]))

	cfg.Projects.Model = Models("gemini/gemini-3.5-pro")
	assert.Equal(t, []string{"codex/gpt-5", "claude/opus"}, ProjectJobSpecs(cfg, "coder", saved["o/own"]).Chain(), "the project's own model wins over the shared one")
	assert.Equal(t, "from project", ProjectModelSource(cfg, "coder", saved["o/own"]))
	assert.Equal(t, []string{"gemini/gemini-3.5-pro"}, ProjectJobSpecs(cfg, "coder", saved["o/inherits"]).Chain(), "a project without a model takes the shared one")
	assert.Equal(t, "project override", ProjectModelSource(cfg, "coder", saved["o/inherits"]))

	assert.Equal(t, []string{"claude", "codex"}, ProjectCLIProviders(cfg, "coder", "o/own", []string{"gemini/gemini-3.5-flash"}),
		"the skills check follows the project's own models")
	assert.Equal(t, []string{"codex", "claude"}, ModelOverrideProviders(cfg.Models, saved["o/own"]))

	// Fallbacks without a model override nothing.
	assert.Equal(t, []string{"gemini/gemini-3.5-pro"}, ProjectJobSpecs(cfg, "coder", ModelChoice{Fallbacks: []string{"claude/opus"}}).Chain())
}

func TestValidateSavedProjectModel(t *testing.T) {
	fakeCLIOnPath(t, "claude")
	cfg := &Config{Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{
		{Target: "o/a", Model: Models("claude/opus"), Fallbacks: []string{"codex/gpt-5"}},
		{Target: "o/b", Fallbacks: []string{"claude/opus"}},
		{Target: "o/c", Model: Models("anthropic/claude-sonnet-5-5")},
		{Target: "o/d", Model: Models("claude:sonnet")},
	}}}}
	errors := map[string]string{}
	for _, issue := range Validate(cfg, nil) {
		if issue.Level == LevelError {
			errors[issue.Field] = issue.Message
		}
	}
	assert.Contains(t, errors["agents[0].projects[0].fallbacks[0]"], "the codex CLI is not installed")
	assert.Contains(t, errors["agents[0].projects[1].fallbacks"], "only with model set")
	assert.Contains(t, errors["agents[0].projects[2].model"], "not a model of a provider reached through a CLI")
	assert.NotContains(t, errors, "agents[0].projects[0].model")
	assert.NotContains(t, errors, "agents[0].projects[3].model")

	assert.ErrorContains(t, ValidateModelOverride(ModelsConfig{}, "", nil, []string{"claude/opus"}), "fallbacks apply only with model set")
	assert.NoError(t, ValidateModelOverride(ModelsConfig{}, "", Models("claude/opus"), nil))
}

// The override is saved in the project's entry under its agent and read
// back unchanged.
func TestSavedProjectModelRoundTripsThroughAviaryYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := &Config{Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{
		{Target: "o/r", Model: Models("codex/gpt-5"), Fallbacks: []string{"claude/opus"}},
		{Target: "o/inherits"},
	}}}}
	require.NoError(t, Save(path, cfg))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "model: codex/gpt-5")
	loaded, err := Load(path)
	require.NoError(t, err)
	require.Len(t, loaded.Agents, 1)
	assert.Equal(t, cfg.Agents[0].Projects, loaded.Agents[0].Projects)
}

// A saved project's merge_model, discuss_model and unblock_model are listed
// only for the projects that set them, and their providers count toward
// the project's skills (#1909).
func TestSavedProjectKindModels(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/sonnet"), Projects: AgentProjectsConfig{
			{Target: "o/own", Model: Models("codex/gpt-5"), MergeModel: Models("claude:haiku"), MergeFallbacks: []string{"codex/gpt-5"}, DiscussModel: Models("gemini/gemini-3.5-flash"), UnblockModel: Models("claude/opus")},
			{Target: "o/inherits", MergeFallbacks: nil},
		}}},
	}
	saved := AgentProjectsConfig(cfg.ProjectList())
	assert.Equal(t, []string{"claude:haiku", "codex/gpt-5"}, saved.KindModels(ProjectJobKindMerge)["o/own"].Chain())
	assert.Len(t, saved.KindModels(ProjectJobKindMerge), 1)
	assert.Equal(t, []string{"gemini/gemini-3.5-flash"}, saved.KindModels(ProjectJobKindDiscuss)["o/own"].Chain())
	assert.Len(t, saved.KindModels(ProjectJobKindDiscuss), 1)
	assert.Equal(t, []string{"claude/opus"}, saved.UnblockModels()["o/own"].Chain())
	assert.Len(t, saved.UnblockModels(), 1)
	assert.True(t, ProjectConfig{MergeFallbacks: []string{"claude/opus"}}.KindModels(ProjectJobKindMerge).Empty(), "fallbacks without a model inherit")
	assert.True(t, ProjectConfig{MergeModel: Models("claude/opus")}.KindModels("issue").Empty())

	assert.Equal(t, []string{"claude/haiku", "codex/gpt-5"}, ModelOverrideSpecs(cfg.Models, saved.KindModels(ProjectJobKindMerge)["o/own"]).Chain())
	assert.Equal(t, []string{"claude/opus"}, ModelOverrideSpecs(cfg.Models, ModelChoice{Model: Models("cli/claude/opus"), Fallbacks: []string{"claude/opus", "anthropic/claude-sonnet-5-5"}}).Chain(), "duplicates and API models drop out")
	assert.Equal(t, "from project merge_model", ProjectKindModelSource(ProjectJobKindMerge))

	assert.Equal(t, []string{"claude", "codex", "gemini"}, ProjectCLIProviders(cfg, "coder", "o/own", nil),
		"the skills check covers the per-kind models")
	assert.Equal(t, []string{"claude"}, ProjectCLIProviders(cfg, "coder", "o/inherits", nil))
}

func TestValidateSavedProjectKindModels(t *testing.T) {
	fakeCLIOnPath(t, "claude")
	cfg := &Config{Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{
		{Target: "o/a", MergeModel: Models("claude/haiku"), MergeFallbacks: []string{"codex/gpt-5"}, DiscussModel: Models("anthropic/claude-sonnet-5-5"), UnblockModel: Models("claude:opus")},
		{Target: "o/b", DiscussFallbacks: []string{"claude/opus"}, UnblockModel: Models("codex/gpt-5")},
	}}}}
	errors := map[string]string{}
	for _, issue := range Validate(cfg, nil) {
		if issue.Level == LevelError {
			errors[issue.Field] = issue.Message
		}
	}
	assert.Contains(t, errors["agents[0].projects[0].merge_fallbacks[0]"], "the codex CLI is not installed")
	assert.Contains(t, errors["agents[0].projects[0].discuss_model"], "not a model of a provider reached through a CLI")
	assert.Contains(t, errors["agents[0].projects[1].discuss_fallbacks"], "discuss_fallbacks apply only with discuss_model set")
	assert.Contains(t, errors["agents[0].projects[1].unblock_model"], "the codex CLI is not installed")
	assert.NotContains(t, errors, "agents[0].projects[0].merge_model")
	assert.NotContains(t, errors, "agents[0].projects[0].unblock_model")
}

func TestSavedProjectKindModelsRoundTripThroughAviaryYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := &Config{Agents: []AgentConfig{{Name: "coder", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{
		{Target: "o/r", MergeModel: Models("claude/haiku"), MergeFallbacks: []string{"codex/gpt-5"}, DiscussModel: Models("codex/gpt-5"), UnblockModel: Models("claude/opus")},
	}}}}
	require.NoError(t, Save(path, cfg))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	for _, line := range []string{"merge_model: claude/haiku", "merge_fallbacks:", "discuss_model: codex/gpt-5", "unblock_model: claude/opus"} {
		assert.Contains(t, string(data), line)
	}
	loaded, err := Load(path)
	require.NoError(t, err)
	require.Len(t, loaded.Agents, 1)
	assert.Equal(t, cfg.Agents[0].Projects, loaded.Agents[0].Projects)
}

func TestValidateProjectModelsRejectsAnInvalidModelBalance(t *testing.T) {
	err := ValidateProjectModels(ModelsConfig{}, ProjectsConfig{Model: Models("claude/opus"), ModelBalance: "sideways"})
	assert.EqualError(t, err, `projects.model_balance "sideways" must be one of round_robin, random`)
}

func TestModelOverrideProvidersSkipsModelsThatAreNotCLIModels(t *testing.T) {
	choice := ModelChoice{Model: Models("anthropic/claude-sonnet-5-5"), Fallbacks: []string{"codex/gpt-5.6", "openai/gpt-5.6", "cli/codex/gpt-5.6-terra"}}
	assert.Equal(t, []string{"codex"}, ModelOverrideProviders(ModelsConfig{}, choice), "API models drop out and codex appears once")
	assert.Empty(t, ModelOverrideProviders(ModelsConfig{}, ModelChoice{Model: Models("anthropic/claude-sonnet-5-5")}))
}

func TestCLIRegistryListsTheBuiltInCLIProviders(t *testing.T) {
	registry := CLIRegistry(ModelsConfig{})
	require.NotNil(t, registry)
	assert.Contains(t, registry.Names(), "claude")
	definition, ok := registry.Lookup("codex")
	require.True(t, ok)
	assert.NotEmpty(t, definition.Binary)
	_, ok = registry.Lookup("nosuch")
	assert.False(t, ok)
}
