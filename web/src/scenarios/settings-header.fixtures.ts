// Shared fixtures for settings-header.component.test.ts and
// settings-header-nav-prefs.component.test.ts.
import { page } from "vitest/browser";
import { mockMCP } from "../component-test/server";

export const NOW = new Date().toISOString();

/** Mocks agent "Aviary" with channel "signal", task "release-aviary" and project o/r. */
export function mockSettings() {
	const config = {
		agents: [
			{
				name: "Aviary",
				model: "x/y",
				channels: [{ type: "signal", id: "signal", deliver_to: "+1" }],
				tasks: [{ name: "release-aviary", every: "1h", prompt: "release" }],
				projects: [{ target: "o/r" }],
			},
		],
	};
	const saves: unknown[] = [];
	mockMCP({
		agent_list: [{ id: "Aviary", name: "Aviary", model: "x/y", state: "idle" }],
		config_get: () => config,
		config_save: (args?: Record<string, unknown>) => {
			saves.push(args);
			Object.assign(config, JSON.parse(String(args?.config ?? "{}")));
			return "ok";
		},
		config_validate: [],
		auth_list: [],
		tool_list: [],
		job_list: [],
		job_query: [],
		session_list: [
			{ id: "main", agent_id: "Aviary", name: "main", created_at: NOW },
		],
		session_messages: [],
		channel_sessions: [
			{
				id: "channel:signal:signal",
				agent_id: "Aviary",
				name: "channel:signal:signal",
				created_at: NOW,
				own: true,
			},
		],
	});
	return { saves };
}

export function breadcrumb() {
	return page.getByRole("navigation", { name: "Breadcrumb" });
}

export function backLink() {
	return page.getByTestId("settings-back");
}
