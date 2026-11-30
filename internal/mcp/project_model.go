package mcp

import (
	"context"
	"fmt"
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
func validateProjectModelOverride(ctx context.Context, cfg *config.Config, model string, fallbacks []string) ([]string, error) {
	if err := config.ValidateModelOverride(cfg.Models, "", model, fallbacks); err != nil {
		return nil, err
	}
	providers := config.ModelOverrideProviders(cfg.Models, append([]string{model}, fallbacks...))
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
