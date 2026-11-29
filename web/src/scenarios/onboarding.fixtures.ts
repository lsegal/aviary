// Shared fixtures for onboarding.component.test.ts and
// onboarding-skip.component.test.ts.
import { mockMCP } from "../component-test/server";

interface SavedConfig {
	agents?: { name: string }[];
}

/** A fresh install with a CLI already signed in: a provider, but no agent. */
export function mockFreshInstall() {
	const agents: object[] = [];
	let saved: SavedConfig | undefined;
	mockMCP({
		agent_list: () => agents,
		job_list: [],
		config_validate: [],
		session_list: [],
		auth_list: ["anthropic:default"],
		config_get: () => saved ?? { agents: [], models: { providers: {} } },
		config_save: (args?: { config?: string }) => {
			saved = JSON.parse(args?.config ?? "{}");
			for (const a of saved?.agents ?? [])
				agents.push({ id: a.name, name: a.name, state: "idle" });
			return {};
		},
	});
	return { saved: () => saved };
}
