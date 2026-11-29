// Shared fixtures for providers.component.test.ts and its split files
// (providers-cache, providers-default-models), which need a fresh module
// because the CLI providers list is module state.
import { mockMCP, type ToolFixtures } from "../component-test/server";

export const CLI_DEFINITIONS = { acme: { binary: "acme-cli" } };

export const CLIS = {
	clis: [
		{
			name: "acme",
			installed: false,
			binary: "acme-cli",
			auth: "unknown",
			status: "missing",
		},
		{
			name: "codex",
			installed: true,
			binary: "codex",
			path: "/usr/local/bin/codex",
			version: "codex-cli 0.130.0",
			auth: "signed in",
			quota: "72% of weekly quota left",
			tracksQuota: true,
			models: ["codex/gpt-5.5", "codex/gpt-5.5-mini"],
			defaultModel: "gpt-5.5",
			skillsNote:
				"gh-fix stale for this aviary dev build; update them under System > Skills",
			status: "ok",
		},
		{
			name: "gemini",
			installed: true,
			binary: "gemini",
			path: "/opt/homebrew/bin/gemini",
			version: "0.40.1",
			auth: "signed out",
			status: "warn",
			statusNote: "signed out",
		},
		{
			name: "agy",
			installed: true,
			binary: "agy",
			path: "/usr/local/bin/agy",
			version: "1.0.0",
			auth: "unknown",
			status: "unknown",
			statusNote: "sign-in state unknown",
		},
		{
			name: "muse",
			installed: false,
			binary: "muse",
			auth: "unknown",
			modelNote: "any model the CLI accepts",
			status: "missing",
		},
	],
};

export function providersConfig(models: Record<string, unknown>) {
	return {
		server: { tls: { cert: "", key: "" } },
		agents: [],
		models,
		browser: { binary: "", reuse_tabs: true },
		scheduler: { concurrency: "" },
		skills: {},
	};
}

// Mocks the settings tools around the CLI providers list and returns the
// provider_cli_list calls the page makes.
export function setupProviders(
	onSave?: (config: Record<string, unknown>) => void,
	extra: ToolFixtures = {},
	clis: Array<Record<string, unknown>> = CLIS.clis,
) {
	const calls: string[] = [];
	mockMCP({
		config_get: providersConfig({
			providers: { anthropic: { auth: "auth:anthropic:default" } },
			defaults: { model: "", fallbacks: [] },
			cli_definitions: CLI_DEFINITIONS,
		}),
		config_save: (args?: { config?: unknown }) => {
			onSave?.(JSON.parse(String(args?.config ?? "{}")));
			return {};
		},
		auth_list: ["anthropic:default"],
		skills_list: [],
		tool_list: [],
		provider_cli_list: () => {
			calls.push("provider_cli_list");
			return { clis };
		},
		...extra,
	});
	return calls;
}
