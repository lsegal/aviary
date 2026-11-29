// Code Loop board fixture data shared by the models and quota placement
// component tests (codeloop-model-quota-placement*.component.test.ts) and the
// Playwright spec web/e2e/codeloop-model-quota-placement.spec.ts. Payloads
// follow project_status and project_job_list. It imports no test runner, so
// both runners load it; each wires boardTools into its own mockMCP.

export const QUOTA = "week 65% left";
const TARGETS = ["lsegal/aviary", "lsegal/forgo"];

export type CLI = {
	name: string;
	models: string[];
	quota: string;
	signedIn?: boolean;
};
export const HEALTHY: CLI[] = [
	{ name: "claude", models: ["opus"], quota: QUOTA, signedIn: true },
];

/** The MCP tools for a board whose agent runs the given CLIs. */
export function boardTools(clis: CLI[]) {
	return {
		agent_list: [{ name: "coder" }],
		job_list: [],
		task_upcoming: [],
		config_validate: [],
		config_get: {
			agents: [
				{
					name: "coder",
					model: "cli/claude/opus",
					projects: TARGETS.map((target) => ({ target })),
				},
			],
		},
		project_status: {
			running: true,
			targets: TARGETS,
			issue_counts: { "lsegal/aviary": 3, "lsegal/forgo": 0 },
			delivery: "poll",
			instanceID: "AB12CD34",
			clis,
			states: { starting: 0, paused: 0, running: 0, done: 0, failed: 0 },
			recent_logs: "",
		},
		project_job_list: { jobs: [], total: 0, offset: 0, limit: 50 },
		task_list: [],
	};
}
