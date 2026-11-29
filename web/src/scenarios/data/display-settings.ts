// Settings → Display fixture data shared by
// web/src/scenarios/display-settings.component.test.ts and the Playwright spec
// web/e2e/display-settings.spec.ts. It imports no test runner, so both
// runners load it.

/** The MCP tools for an app with one idle agent and nothing else. */
export const DISPLAY_TOOLS = {
	agent_list: [],
	job_list: [],
	config_validate: [],
	session_list: [],
	auth_list: [],
	config_get: {
		agents: [{ name: "assistant", model: "x/y", fallbacks: [] }],
	},
};
