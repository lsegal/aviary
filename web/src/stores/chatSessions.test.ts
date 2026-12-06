// @vitest-environment happy-dom
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { callTool } = vi.hoisted(() => ({ callTool: vi.fn() }));

vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import {
	type ChatSession,
	chatDisplayName,
	useChatSessionsStore,
} from "./chatSessions";

function chat(id: string, over: Partial<ChatSession> = {}): ChatSession {
	return {
		id,
		agent_id: "ada",
		name: id,
		created_at: "2026-01-01T00:00:00Z",
		...over,
	};
}

beforeEach(() => {
	setActivePinia(createPinia());
	callTool.mockReset().mockResolvedValue("");
});

describe("chatDisplayName", () => {
	it.each([
		["a title over the name", { name: "main", title: "Plans" }, "Plans"],
		["the default chat", { name: "main" }, "Main Chat"],
		["a task's name", { name: "nightly", type: "task" }, "nightly"],
		// Unlike other chats, a task keeps a name that matches its ID.
		["a task named by its ID", { name: "s1", type: "task" }, "s1"],
		["a named chat", { name: "support" }, "support"],
		["a chat named by its ID", { name: "s1" }, "New chat"],
		["a chat without a name", { name: "" }, "New chat"],
	])("shows %s", (_label, over, want) => {
		expect(chatDisplayName(chat("s1", over))).toBe(want);
	});
});

describe("useChatSessionsStore", () => {
	it("renames only the given chat, with the name trimmed", async () => {
		const store = useChatSessionsStore();
		store.byAgent = {
			ada: [chat("s1"), chat("s2", { title: "Other" })],
			bob: [chat("s1", { agent_id: "bob" })],
		};

		await store.rename("ada", "s1", "  Plans ");

		expect(callTool.mock.calls).toEqual([
			["session_rename", { agent: "ada", session_id: "s1", name: "Plans" }],
		]);
		expect(store.byAgent).toEqual({
			ada: [chat("s1", { title: "Plans" }), chat("s2", { title: "Other" })],
			bob: [chat("s1", { agent_id: "bob" })],
		});
	});

	it("ignores a blank name", async () => {
		const store = useChatSessionsStore();
		store.byAgent = { ada: [chat("s1", { title: "Plans" })] };

		await store.rename("ada", "s1", "   ");

		expect(callTool).not.toHaveBeenCalled();
		expect(store.sessions("ada")).toEqual([chat("s1", { title: "Plans" })]);
	});

	it("removes only the given chat", async () => {
		const store = useChatSessionsStore();
		store.byAgent = {
			ada: [chat("s1"), chat("s2")],
			bob: [chat("s1", { agent_id: "bob" })],
		};

		await store.remove("ada", "s1");

		expect(callTool.mock.calls).toEqual([
			["session_remove", { agent: "ada", session_id: "s1" }],
		]);
		expect(store.byAgent).toEqual({
			ada: [chat("s2")],
			bob: [chat("s1", { agent_id: "bob" })],
		});
	});

	it.each([
		["rename", () => useChatSessionsStore().rename("ada", "s1", "Plans")],
		["remove", () => useChatSessionsStore().remove("ada", "s1")],
	])("keeps the list when %s fails", async (_name, act) => {
		const store = useChatSessionsStore();
		store.byAgent = { ada: [chat("s1")] };
		callTool.mockRejectedValue(new Error("offline"));

		await expect(act()).rejects.toThrow("offline");

		expect(store.sessions("ada")).toEqual([chat("s1")]);
	});
});
