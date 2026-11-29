// Live-turn fixture data shared by
// web/src/scenarios/chat-live-turn.component.test.ts and the Playwright spec
// web/e2e/chat-live-turn.spec.ts. It imports no test runner, so both runners
// load it; each wires LiveTurnServer's tools into its own mockMCP.

export interface TurnTool {
	id: string;
	name: string;
	args?: Record<string, unknown>;
	result?: string;
	done?: boolean;
}

export interface Turn {
	agent_id: string;
	session_id: string;
	processing: boolean;
	items: Array<{ text?: string; tool?: TurnTool }>;
}

/** The mock server's state for a chat with a running turn. */
export class LiveTurnServer {
	messages: object[] = [
		{
			id: "m1",
			session_id: "s1",
			role: "user",
			content: "Check the build",
			timestamp: new Date().toISOString(),
		},
	];
	turn: Turn = {
		agent_id: "assistant",
		session_id: "s1",
		processing: true,
		items: [
			{ tool: { id: "call_1", name: "exec", args: { cmd: "ls" }, done: true } },
			{ text: "Looking at the logs" },
			{ tool: { id: "call_2", name: "web_search", args: { q: "ci" } } },
		],
	};
	sockets: Array<{ send: (m: string) => void }> = [];

	/** Pushes the current turn to every connected client. */
	broadcast() {
		const frame = JSON.stringify({
			type: "session_turn",
			agent_id: this.turn.agent_id,
			session_id: this.turn.session_id,
			turn: this.turn,
		});
		for (const ws of this.sockets) ws.send(frame);
	}

	/** Ends the turn as the server does: the reply and finished calls are
	 * stored, then every client hears the turn is over. */
	finish() {
		const ts = new Date().toISOString();
		this.messages.push(
			toolRecord("call_1", "exec", ts),
			toolRecord("call_2", "web_search", ts),
			toolRecord("call_3", "file_read", ts),
			{
				id: "m9",
				session_id: "s1",
				role: "assistant",
				content: "The build is green.",
				timestamp: ts,
			},
		);
		this.turn = { ...this.turn, processing: false, items: [] };
		this.broadcast();
		for (const ws of this.sockets) {
			ws.send(
				JSON.stringify({
					type: "session_processing",
					agent_id: "assistant",
					session_id: "s1",
					is_processing: false,
				}),
			);
		}
	}

	/** The MCP tools serving this state. Pass them to the runner's mockMCP. */
	tools() {
		return {
			agent_list: [
				{
					id: "assistant",
					name: "assistant",
					model: "anthropic/claude-sonnet-4-5",
					state: "idle",
				},
			],
			session_list: () => [
				{
					id: "s1",
					agent_id: "assistant",
					name: "main",
					created_at: new Date().toISOString(),
					is_processing: this.turn.processing,
				},
			],
			session_messages: () => this.messages,
			session_turn: () => this.turn,
			config_validate: [],
		};
	}
}

/** The stored message for a finished tool call. */
export function toolRecord(id: string, name: string, timestamp: string) {
	return {
		id: `rec_${id}`,
		session_id: "s1",
		role: "tool",
		content: JSON.stringify({ id, name, args: {}, result: "ok" }),
		timestamp,
	};
}
