package mcp

import (
	"context"
	"log/slog"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lsegal/aviary/internal/clidoctor"
	"github.com/lsegal/aviary/internal/config"
)

// cliStatuses runs the CLI doctor. It is a variable so tests can
// answer for a machine whose CLIs they do not control.
var cliStatuses = clidoctor.Statuses

// cliModelCache keeps each CLI's discovered model list between
// provider_cli_list calls, for the life of the server (issue #1914).
var cliModelCache = clidoctor.NewModelCache(clidoctor.DefaultModelCacheTTL)

// invalidateCLIModels drops every cached CLI model list. It is a variable so
// tests can see provider_cli_list's refresh_models ask for it.
var invalidateCLIModels = func() { cliModelCache.Invalidate() }

// providerCLIListArgs are provider_cli_list's arguments.
type providerCLIListArgs struct {
	RefreshModels bool `json:"refresh_models,omitempty" jsonschema:"ask every CLI for its models again instead of serving the cached lists, as Settings' Refresh models does"`
}

// registerProviderTools registers the tools that describe how Aviary reaches
// models beyond stored credentials. The CLI providers are core providers: the
// Providers settings and Code Loop both read them from here.
func registerProviderTools(s *sdkmcp.Server) {
	addTool(s, &sdkmcp.Tool{
		Name:        "provider_cli_list",
		Description: "The providers reached through a CLI (codex, claude, gemini, ... and any in models.cli_definitions): for each, whether it is installed and where, its version, sign-in, quota, and the models it reports, default first. Model lists are cached for hours and refreshed in the background; refresh_models asks every CLI again",
		Annotations: readOnlyTool,
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, args providerCLIListArgs) (*sdkmcp.CallToolResult, struct{}, error) {
		slog.Info("mcp: tool call", "component", "providers", "tool", "provider_cli_list", "refresh_models", args.RefreshModels)
		cfg, err := config.Load("")
		if err != nil {
			return nil, struct{}{}, err
		}
		if args.RefreshModels {
			invalidateCLIModels()
		}
		statuses, err := cliStatuses(ctx, cfg.Models.CLIDefinitions, cliModelCache)
		if err != nil {
			return nil, struct{}{}, err
		}
		if statuses == nil {
			statuses = []clidoctor.Status{}
		}
		return jsonResult(map[string]any{"clis": statuses})
	})
}
