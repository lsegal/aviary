// Chat fixture data shared by web/src/scenarios/chat.component.test.ts and
// the Playwright spec web/e2e/chat.spec.ts. It imports no test runner, so
// both runners load it.

/** The agent every chat scenario talks to. */
export const CHAT_AGENT = {
	id: "a1",
	name: "assistant",
	model: "anthropic/claude-sonnet-4-5",
	fallbacks: [],
	state: "idle",
};

/** The agent's main chat. */
export const MAIN_SESSION = {
	id: "s1",
	agent_id: "a1",
	name: "main",
	created_at: "2026-03-12T12:00:00Z",
};

/** A stored message in the main chat. */
export function chatMessage(
	id: string,
	role: "user" | "assistant",
	content: string,
	timestamp: string,
) {
	return { id, session_id: "s1", role, content, timestamp };
}
