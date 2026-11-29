// Chat-sidebar fixture data shared by
// web/src/scenarios/chat-sidebar.component.test.ts and the Playwright spec
// web/e2e/chat-sidebar.spec.ts. It imports no test runner, so both runners
// load it; each wires chatsServer's tools into its own mockMCP.

export interface Sess {
	id: string;
	agent_id: string;
	name: string;
	title?: string;
	created_at: string;
	updated_at?: string;
	last_message_at?: string;
}

export const hoursAgo = (h: number) =>
	new Date(Date.now() - h * 3_600_000).toISOString();

export interface Msg {
	id: string;
	role: "user" | "assistant";
	content: string;
	timestamp: string;
}

/** The server's rule: Main Chat can only be cleared, never deleted. */
export const deletable = (s: Sess) => s.name !== "main";

/**
 * The MCP tools for one agent whose chats live in `sessions`, and their
 * messages in `messages` by session ID, recording tool calls into `calls`.
 * Pass `tools` to the runner's mockMCP.
 */
export function chatsServer(
	sessions: Sess[],
	messages: Record<string, Msg[]> = {},
) {
	const calls: Array<{ tool: string; args: Record<string, unknown> }> = [];
	const record = (tool: string) => (args?: Record<string, unknown>) => {
		calls.push({ tool, args: args ?? {} });
	};
	const tools = {
		agent_list: [
			{ id: "assistant", name: "assistant", model: "x/y", state: "idle" },
		],
		config_get: { agents: [{ name: "assistant", model: "x/y" }] },
		config_validate: [],
		job_list: [],
		session_list: () =>
			sessions.map((s) => ({ ...s, deletable: deletable(s) })),
		session_messages: (args?: Record<string, unknown>) =>
			messages[String(args?.session_id)] ?? [],
		session_clear: (args?: Record<string, unknown>) => {
			record("session_clear")(args);
			const s = sessions.find((x) => x.id === args?.session_id);
			if (!s) throw new Error(`session ${args?.session_id} not found`);
			delete messages[s.id];
			delete s.last_message_at;
			return "cleared";
		},
		session_create: () => {
			const sess = {
				id: "sess_new",
				agent_id: "assistant",
				name: "sess_new",
				created_at: new Date().toISOString(),
			};
			sessions.push(sess);
			return sess;
		},
		session_rename: (args?: Record<string, unknown>) => {
			record("session_rename")(args);
			const s = sessions.find((x) => x.id === args?.session_id);
			if (s) s.title = String(args?.name);
			return "renamed";
		},
		session_remove: (args?: Record<string, unknown>) => {
			record("session_remove")(args);
			const i = sessions.findIndex((x) => x.id === args?.session_id);
			if (i >= 0 && !deletable(sessions[i]))
				throw new Error(
					`session "${args?.session_id}" cannot be deleted; clear it instead`,
				);
			if (i >= 0) sessions.splice(i, 1);
			return "removed";
		},
		agent_run: (args?: Record<string, unknown>) => {
			record("agent_run")(args);
			// The server titles a new chat from its first prompt.
			const s = sessions.find((x) => x.id === args?.session_id);
			if (args?.session_id && !s)
				throw new Error(
					`session "${args.session_id}" not found for agent "assistant"`,
				);
			if (s && !s.title) s.title = "Weekend trip plans";
			return "Sure!";
		},
	};
	return { calls, tools };
}

/** Main Chat and "Groceries", with fresh timestamps on every call. */
export function twoChats(): Sess[] {
	return [
		{
			id: "main",
			agent_id: "assistant",
			name: "main",
			created_at: hoursAgo(48),
			last_message_at: hoursAgo(3),
		},
		{
			id: "sess_1",
			agent_id: "assistant",
			name: "sess_1",
			title: "Groceries",
			created_at: hoursAgo(5),
			last_message_at: hoursAgo(1),
		},
	];
}
