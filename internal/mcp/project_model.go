package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/lsegal/aviary/internal/clidoctor"
	"github.com/lsegal/aviary/internal/codingskills"
	"github.com/lsegal/aviary/internal/config"
)

// projectProviderAuth reports a CLI provider's sign-in state, as
// clidoctor.SignedIn, clidoctor.SignedOut or clidoctor.Unknown.
var projectProviderAuth = func(ctx context.Context, models config.ModelsConfig, provider string) string {
	return clidoctor.New(config.CLIRegistry(models)).ProbeAuth(ctx, provider)
}

// validateProjectModelOverride checks a saved project's model override and
// its fallbacks before they are saved: each must be a model of a known CLI
// provider that is installed and not signed out. It returns a warning for
// each of those providers that lacks a skill project jobs run, such as
// gh-fix, since the project's jobs would fail on it.
// prefix names the fields in errors, such as "merge_" for merge_model.
// model may list several primaries separated by commas, as
// config.ParseModelList reads them (issue #2718).
func validateProjectModelOverride(ctx context.Context, cfg *config.Config, prefix, model string, fallbacks []string) ([]string, error) {
	list, err := config.ParseModelList(model)
	if err != nil {
		return nil, fmt.Errorf("%smodel: %w", prefix, err)
	}
	if err := config.ValidateModelOverride(cfg.Models, prefix, list, fallbacks); err != nil {
		return nil, err
	}
	providers := config.ModelOverrideProviders(cfg.Models, config.NewModelChoice(list, "", fallbacks))
	for _, provider := range providers {
		if projectProviderAuth(ctx, cfg.Models, provider) == clidoctor.SignedOut {
			return nil, fmt.Errorf("the %s CLI is not signed in; sign in to it before running project jobs on it", provider)
		}
	}
	home, _ := projectHomeDir()
	env := codingskills.Env{Home: home}
	clis := map[string]codingskills.CLI{}
	for _, cli := range projectCLIProviders() {
		clis[cli.ID] = cli
	}
	var warnings []string
	for _, provider := range providers {
		cli, ok := clis[provider]
		if !ok {
			continue
		}
		var missing []string
		for _, skill := range projectSkills {
			if _, ok := findInstalledSkill(env.SkillsDirs(cli.Target), skill); !ok {
				missing = append(missing, skill)
			}
		}
		if len(missing) > 0 {
			warnings = append(warnings, fmt.Sprintf("%s is not installed for %s, so this project's jobs fail on it; install it with coding_skills_install", strings.Join(missing, ", "), provider))
		}
	}
	return warnings, nil
}

// projectKindModel is one change to a saved project's merge, discuss or
// unblock model (issue #1909): set Model and Fallbacks, or Clear both.
type projectKindModel struct {
	Kind      string
	Model     string
	Fallbacks []string
	Clear     bool
}

// projectKindModelArgs holds the per-kind model arguments that project_add
// and project_update share.
type projectKindModelArgs struct {
	MergeModel       string
	MergeFallbacks   []string
	DiscussModel     string
	DiscussFallbacks []string
	UnblockModel     string
}

// projectKindModelArg is one kind's model and fallbacks as passed.
type projectKindModelArg struct {
	kind      string
	model     string
	fallbacks []string
}

// perKind lists the merge, discuss and unblock arguments in that order.
func (a projectKindModelArgs) perKind() []projectKindModelArg {
	return []projectKindModelArg{
		{config.ProjectJobKindMerge, a.MergeModel, a.MergeFallbacks},
		{config.ProjectJobKindDiscuss, a.DiscussModel, a.DiscussFallbacks},
		{"unblock", a.UnblockModel, nil},
	}
}

// passed reports whether any per-kind model or fallback was passed.
func (a projectKindModelArgs) passed() bool {
	for _, arg := range a.perKind() {
		if strings.TrimSpace(arg.model) != "" || len(trimModels(arg.fallbacks)) > 0 {
			return true
		}
	}
	return false
}

// projectKindModelChanges reads the per-kind model arguments of project_add
// and project_update. A model of inherit clears that kind's model and
// fallbacks when allowInherit is set; fallbacks need their model.
func projectKindModelChanges(allowInherit bool, args projectKindModelArgs) ([]projectKindModel, error) {
	var changes []projectKindModel
	for _, arg := range args.perKind() {
		model, fallbacks := strings.TrimSpace(arg.model), trimModels(arg.fallbacks)
		switch {
		case allowInherit && strings.EqualFold(model, "inherit"):
			if len(fallbacks) > 0 {
				return nil, fmt.Errorf("pass %s_model inherit without %s_fallbacks", arg.kind, arg.kind)
			}
			changes = append(changes, projectKindModel{Kind: arg.kind, Clear: true})
		case model == "" && len(fallbacks) > 0:
			return nil, fmt.Errorf("%s_fallbacks apply only with %s_model set", arg.kind, arg.kind)
		case model != "":
			changes = append(changes, projectKindModel{Kind: arg.kind, Model: model, Fallbacks: fallbacks})
		}
	}
	return changes, nil
}

// validateProjectKindModels checks every change that sets a model as
// validateProjectModelOverride does, returning their warnings.
func validateProjectKindModels(ctx context.Context, cfg *config.Config, changes []projectKindModel) ([]string, error) {
	var warnings []string
	for _, change := range changes {
		if change.Clear {
			continue
		}
		found, err := validateProjectModelOverride(ctx, cfg, change.Kind+"_", change.Model, change.Fallbacks)
		if err != nil {
			return nil, err
		}
		for _, warning := range found {
			if !slices.Contains(warnings, warning) {
				warnings = append(warnings, warning)
			}
		}
	}
	return warnings, nil
}

// applyProjectKindModel writes one change to a saved project's entry.
func applyProjectKindModel(project *config.ProjectConfig, change projectKindModel) {
	model, _ := config.ParseModelList(change.Model)
	fallbacks := change.Fallbacks
	if change.Clear {
		model, fallbacks = nil, nil
	}
	switch change.Kind {
	case config.ProjectJobKindMerge:
		project.MergeModel, project.MergeFallbacks = model, fallbacks
	case config.ProjectJobKindDiscuss:
		project.DiscussModel, project.DiscussFallbacks = model, fallbacks
	default:
		project.UnblockModel = model
	}
}
