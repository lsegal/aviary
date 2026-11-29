/**
 * The MCP responses behind an agent's chat page, shared by the e2e voice
 * helper and its component-test mirror. runs records each agent_run call.
 */
export function chatMocks(runs: unknown[]) {
	return {
		agent_list: [{ id: "a1", name: "assistant", model: "x/y", state: "idle" }],
		session_list: [
			{
				id: "s1",
				agent_id: "a1",
				name: "main",
				created_at: "2026-03-12T12:00:00Z",
			},
		],
		session_messages: [],
		config_validate: [],
		agent_run: (args?: Record<string, unknown>) => {
			runs.push(args);
			return { stream: ["ok"], result: "" };
		},
	};
}
