package config

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/llm"
)

// aviarySpecPrefix marks a model spec that runs a job on an Aviary agent.
const aviarySpecPrefix = "aviary/"

// ProjectJobSpecs returns the model specs that jobs of a project owned by
// the named agent run on, as primaries balanced across new jobs followed by
// fallbacks: the project's own model override when project names a model
// (as AgentProjectsConfig.Models returns it), else
// projects.model and projects.fallbacks when model is set, else the agent's
// model and fallbacks, after models.defaults, each CLI provider model as its
// spec: cli/claude/opus and claude/opus are both the spec claude/opus. A
// model that is not a CLI runs the job on the agent itself, as
// aviary/<agent>. An empty name, a runtime watch no agent owns, takes the
// CLI models of models.defaults, as an agent without a model would. It
// returns an empty choice when the named agent is not configured.
func ProjectJobSpecs(cfg *Config, agentName string, project ModelChoice) ModelChoice {
	agentName = strings.TrimSpace(agentName)
	var agent AgentConfig
	if agentName != "" {
		index := slices.IndexFunc(cfg.Agents, func(a AgentConfig) bool { return a.Name == agentName })
		if index < 0 {
			return ModelChoice{}
		}
		agent = cfg.Agents[index]
	}
	registry := cliRegistry(cfg.Models)
	if models, _, ok := projectModelOverride(cfg, project); ok {
		// The override holds only CLI provider models; see
		// ValidateProjectModel.
		return choiceSpecs(models, func(model string) string {
			spec, _ := cliModelSpec(registry, model)
			return spec
		})
	}
	primaries, balance := EffectiveAgentModels(agent, cfg.Models)
	agentChoice := NewModelChoice(primaries, balance, EffectiveAgentFallbacks(agent, cfg.Models))
	return choiceSpecs(agentChoice, func(model string) string {
		if spec, isCLI := cliModelSpec(registry, model); isCLI {
			return spec
		}
		if strings.TrimSpace(model) != "" && agent.Name != "" {
			return aviarySpecPrefix + agent.Name
		}
		return ""
	})
}

// choiceSpecs maps every model of choice to its spec with spec, dropping
// models without one and specs already listed, so a spec appears once:
// among the primaries when any primary maps to it.
func choiceSpecs(choice ModelChoice, spec func(string) string) ModelChoice {
	out := ModelChoice{Balance: EffectiveModelBalance(choice.Balance)}
	seen := map[string]bool{}
	for _, entry := range choice.Model {
		if s := spec(entry.Model); s != "" && !seen[s] {
			seen[s] = true
			out.Model = append(out.Model, ModelEntry{Model: s, Weight: entry.Weight})
		}
	}
	for _, fallback := range choice.Fallbacks {
		if s := spec(fallback); s != "" && !seen[s] {
			seen[s] = true
			out.Fallbacks = append(out.Fallbacks, s)
		}
	}
	return out
}

// projectModelOverride returns the models, normalized, that override the
// owning agent's, and their source: the project's own model and fallbacks
// when project names a model, else projects.model and projects.fallbacks
// when model is set. It reports false when neither is set, so the agent's
// models apply.
func projectModelOverride(cfg *Config, project ModelChoice) (ModelChoice, string, bool) {
	if models := normalizeProjectModels(cfg.Models, project); !models.Empty() {
		return models, ProjectModelSourceProject, true
	}
	shared := NewModelChoice(cfg.Projects.Model, cfg.Projects.ModelBalance, cfg.Projects.Fallbacks)
	if models := normalizeProjectModels(cfg.Models, shared); !models.Empty() {
		return models, ProjectModelSourceOverride, true
	}
	return ModelChoice{}, "", false
}

// normalizeProjectModels normalizes a choice's primaries and fallbacks,
// dropping empty ones. It returns an empty choice when it has no primary.
func normalizeProjectModels(models ModelsConfig, choice ModelChoice) ModelChoice {
	normalize := func(model string) string { return NormalizeProjectModel(models, model) }
	primaries := choice.Model.Normalized(normalize)
	if primaries.Empty() {
		return ModelChoice{}
	}
	out := NewModelChoice(primaries, choice.Balance, nil)
	for _, fallback := range choice.Fallbacks {
		if fallback = normalize(fallback); fallback != "" {
			out.Fallbacks = append(out.Fallbacks, fallback)
		}
	}
	return out
}

// Sources of a project's job model, as ProjectModelSource reports them.
const (
	// ProjectModelSourceProject is the saved project entry's own model.
	ProjectModelSourceProject = "from project"
	// ProjectModelSourceOverride is the shared projects.model setting, or a
	// runtime watch's settings.model.
	ProjectModelSourceOverride = "project override"
	ProjectModelSourceDefaults = "from models.defaults"
)

// ProjectKindModelSource is the source of a saved project's own model for
// one job kind or for the watchdog, such as "from project merge_model".
func ProjectKindModelSource(kind string) string {
	return "from project " + kind + "_model"
}

// ProjectModelSource says where the models of ProjectJobSpecs come from:
// "from project" for the project's own override, "project override" for the
// shared projects.model, "from agent <name>", or "from models.defaults" for
// a runtime watch no agent owns.
func ProjectModelSource(cfg *Config, agentName string, project ModelChoice) string {
	if _, source, ok := projectModelOverride(cfg, project); ok {
		return source
	}
	if agentName = strings.TrimSpace(agentName); agentName != "" {
		return "from agent " + agentName
	}
	return ProjectModelSourceDefaults
}

// NormalizeProjectModel trims a projects.model or projects.fallbacks entry
// and turns the provider:model shorthand, such as claude:opus, into the
// claude/opus form models use everywhere else. A model that already names
// a provider with a slash, such as codex/gpt-6.1-terra:high, is left alone.
func NormalizeProjectModel(models ModelsConfig, model string) string {
	model = strings.TrimSpace(model)
	if strings.Contains(model, "/") {
		return model
	}
	if provider, name, ok := strings.Cut(model, ":"); ok && strings.TrimSpace(name) != "" {
		if _, known := cliRegistry(models).Lookup(strings.TrimSpace(provider)); known {
			return strings.TrimSpace(provider) + "/" + strings.TrimSpace(name)
		}
	}
	return model
}

// ValidateProjectModel checks one projects.model or projects.fallbacks
// entry: it must be a model of a provider reached through a CLI, which is
// what Code Loop jobs run on, and that CLI must be installed.
func ValidateProjectModel(models ModelsConfig, model string) error {
	model = NormalizeProjectModel(models, model)
	if model == "" {
		return nil
	}
	registry := cliRegistry(models)
	unknown := func(provider string) error {
		return fmt.Errorf("model %q names unknown provider %q; CLI providers are %s", model, provider, strings.Join(registry.Names(), ", "))
	}
	spec, isCLI := cliModelSpec(registry, model)
	if !isCLI {
		provider, _, _ := strings.Cut(model, "/")
		if !llm.IsAPIProvider(provider) {
			return unknown(provider)
		}
		return fmt.Errorf("model %q is not a model of a provider reached through a CLI; project jobs run on CLI providers, such as claude/opus", model)
	}
	provider, _, _ := strings.Cut(spec, "/")
	provider, _, _ = strings.Cut(provider, ":")
	definition, ok := registry.Lookup(provider)
	if !ok {
		return unknown(provider)
	}
	binary := definition.Binary
	if binary == "" {
		binary = provider
	}
	if _, err := exec.LookPath(binary); err != nil {
		return fmt.Errorf("model %q: the %s CLI is not installed (%s not found in PATH)", model, provider, binary)
	}
	return nil
}

// ValidateProjectModels checks projects.model and projects.fallbacks as
// ValidateProjectModel does, and that fallbacks come with a model.
func ValidateProjectModels(models ModelsConfig, p ProjectsConfig) error {
	if _, err := NormalizeModelBalance(p.ModelBalance); err != nil {
		return fmt.Errorf("projects.%w", err)
	}
	return ValidateModelOverride(models, "projects.", p.Model, p.Fallbacks)
}

// ValidateModelOverride checks every primary of a model override and its
// fallbacks as ValidateProjectModel does, and that fallbacks come with a
// model. prefix names the fields in errors, such as "projects.".
func ValidateModelOverride(models ModelsConfig, prefix string, model ModelList, fallbacks []string) error {
	if model.Empty() && slices.ContainsFunc(fallbacks, func(f string) bool { return strings.TrimSpace(f) != "" }) {
		return fmt.Errorf("%sfallbacks apply only with %smodel set", prefix, prefix)
	}
	if err := ValidateModelList(model, func(m string) error { return ValidateProjectModel(models, m) }); err != nil {
		return fmt.Errorf("%smodel%w", prefix, err)
	}
	for i, fallback := range fallbacks {
		if err := ValidateProjectModel(models, fallback); err != nil {
			return fmt.Errorf("%sfallbacks[%d]: %w", prefix, i, err)
		}
	}
	return nil
}

// ModelOverrideProviders returns the CLI providers, in order without
// duplicates, of a model override and its fallbacks, such as claude for
// claude/opus.
func ModelOverrideProviders(models ModelsConfig, choice ModelChoice) []string {
	registry := cliRegistry(models)
	var providers []string
	for _, model := range normalizeProjectModels(models, choice).Chain() {
		spec, isCLI := cliModelSpec(registry, model)
		if !isCLI {
			continue
		}
		provider, _, _ := strings.Cut(spec, "/")
		provider, _, _ = strings.Cut(provider, ":")
		if provider = strings.TrimSpace(provider); provider != "" && !slices.Contains(providers, provider) {
			providers = append(providers, provider)
		}
	}
	return providers
}

// ModelOverrideSpecs returns the job specs, without duplicates, of a model
// override's primaries and fallbacks, such as claude/opus for
// cli/claude/opus or claude:opus. Models that are not CLI provider models
// are dropped.
func ModelOverrideSpecs(models ModelsConfig, choice ModelChoice) ModelChoice {
	registry := cliRegistry(models)
	return choiceSpecs(normalizeProjectModels(models, choice), func(model string) string {
		spec, _ := cliModelSpec(registry, model)
		return spec
	})
}

// CLIRegistry returns the CLI providers models names: the built-in
// definitions overlaid with models.cli_definitions.
func CLIRegistry(models ModelsConfig) *clidefs.Registry { return cliRegistry(models) }

// cliModelSpec returns the job spec of a CLI provider model: cli/claude/opus
// and claude/opus are both the spec claude/opus. It reports false for any
// other model, which runs on an Aviary agent instead.
func cliModelSpec(registry *clidefs.Registry, model string) (string, bool) {
	model = strings.TrimSpace(model)
	if spec, ok := strings.CutPrefix(model, cliagent.ModelPrefix); ok {
		spec = strings.TrimSpace(spec)
		return spec, spec != ""
	}
	provider, _, _ := strings.Cut(model, "/")
	if _, ok := registry.Lookup(provider); ok && provider != "" && !llm.IsAPIProvider(provider) {
		return model, true
	}
	return "", false
}

// ProjectModelSpec returns the model spec that runs a job of a project
// owned by the named agent with model overriding the agent's own, as
// ProjectJobSpecs maps the agent's model: a CLI provider model runs as its
// spec, and any other model runs on the agent itself, as aviary/<agent>, with
// the model returned as override for that turn. It reports false for a model
// that is not a CLI when the project is owned by no agent to run it on.
func ProjectModelSpec(cfg *Config, agentName, model string) (spec, override string, ok bool) {
	if spec, isCLI := cliModelSpec(cliRegistry(cfg.Models), model); isCLI {
		return spec, "", true
	}
	model, agentName = strings.TrimSpace(model), strings.TrimSpace(agentName)
	if model == "" || agentName == "" {
		return "", "", false
	}
	return aviarySpecPrefix + agentName, model, true
}

// ProjectCLIProviders returns the CLI providers, sorted, that a project
// owned by the named agent uses, so its skills only need installing for
// those: the CLIs of the jobs' models (the project's own model and
// fallbacks when its entry sets a model, else projects.model and
// projects.fallbacks when model is set, else models, when non-nil, in place of the agent's
// saved model and fallbacks, as ProjectJobSpecs maps them), the Code
// Loop chat agent's model and fallbacks, the unblock agent, the project's
// own merge, discuss and unblock models, and the model of every scheduled
// task targeting the project.
func ProjectCLIProviders(cfg *Config, agentName, target string, models []string) []string {
	registry := cliRegistry(cfg.Models)
	var providers []string
	addSpec := func(spec string) {
		name, _, _ := strings.Cut(strings.TrimSpace(spec), "/")
		name, _, _ = strings.Cut(name, ":")
		name = strings.TrimSpace(name)
		if name != "" && !slices.Contains(providers, name) {
			providers = append(providers, name)
		}
	}
	addModels := func(models []string) {
		for _, model := range models {
			if spec, isCLI := cliModelSpec(registry, model); isCLI {
				addSpec(spec)
			}
		}
	}
	target = strings.TrimSpace(target)
	saved := AgentProjectsConfig(cfg.ProjectList())
	for _, kind := range ProjectJobKinds {
		addModels(normalizeProjectModels(cfg.Models, saved.KindModels(kind)[target]).Chain())
	}
	addModels(normalizeProjectModels(cfg.Models, saved.UnblockModels()[target]).Chain())
	project := saved.Models()[target]
	if override, _, ok := projectModelOverride(cfg, project); ok {
		addModels(override.Chain())
	} else if models != nil {
		addModels(models)
	} else {
		for _, spec := range ProjectJobSpecs(cfg, agentName, project).Chain() {
			if !strings.HasPrefix(spec, aviarySpecPrefix) {
				addSpec(spec)
			}
		}
	}
	for _, agent := range EffectiveAgents(cfg) {
		if agent.Name == ProjectsAgentName {
			primaries, _ := EffectiveAgentModels(agent, cfg.Models)
			addModels(append(primaries.Names(), EffectiveAgentFallbacks(agent, cfg.Models)...))
		}
	}
	if agent := strings.TrimSpace(cfg.Projects.UnblockAgent); agent != "" {
		addSpec(strings.TrimPrefix(agent, cliagent.ModelPrefix))
	}
	for _, agent := range cfg.Agents {
		for _, task := range agent.Tasks {
			if target == "" || !strings.EqualFold(strings.TrimSpace(task.Project), target) {
				continue
			}
			for _, model := range task.Model.Names() {
				if spec, _, ok := ProjectModelSpec(cfg, agentName, model); ok && !strings.HasPrefix(spec, aviarySpecPrefix) {
					addSpec(spec)
				}
			}
		}
	}
	slices.Sort(providers)
	return providers
}
