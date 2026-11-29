// Shared fixtures for page-breadcrumb.component.test.ts and
// page-breadcrumb-nav-prefs.component.test.ts.
import { page } from "vitest/browser";
import { mockMCP } from "../component-test/server";

export const LONG_PROJECT = "lsegal/a-repository-with-a-very-long-name-indeed";

/** Mocks agent "Aviary" with channel "signal", a task and two projects. */
export function mockAviary(sessions: object[] = []) {
	mockMCP({
		agent_list: [{ id: "Aviary", name: "Aviary", model: "x/y", state: "idle" }],
		// The Skills panel's status, with no CLI found: unanswered, the panel
		// reads the empty default as a status and fails after the test.
		coding_skills_list: {
			version: "1.0.0",
			source: "bundled",
			release: true,
			clis: [],
			skills: [],
			outdated: 0,
		},
		config_get: {
			agents: [
				{
					name: "Aviary",
					model: "x/y",
					channels: [{ type: "signal", id: "signal", deliver_to: "+1" }],
					tasks: [{ name: "release-aviary", every: "1h", prompt: "release" }],
					projects: [{ target: "o/r" }, { target: LONG_PROJECT }],
				},
			],
		},
		config_validate: [],
		auth_list: [],
		tool_list: [],
		job_list: [],
		job_query: [],
		task_list: [],
		session_list: sessions,
		session_messages: [],
		channel_sessions: [],
		project_status: {
			states: { starting: 0, paused: 0, running: 0, done: 0, failed: 0 },
			targets: ["o/r", LONG_PROJECT],
		},
		project_job_list: { jobs: [], total: 0, offset: 0, limit: 50 },
	});
}

export function breadcrumb() {
	return page.getByTestId("settings-breadcrumb");
}
