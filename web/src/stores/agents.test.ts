import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const callTool = vi.fn();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import { type Agent, useAgentsStore } from "./agents";

const bot: Agent = {
	id: "a1",
	name: "bot",
	model: "anthropic/claude",
	fallbacks: [],
	state: "idle",
};

function toolCalls(tool: string) {
	return callTool.mock.calls.filter(([name]) => name === tool);
}

describe("agents store", () => {
	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
	});

	it("fetchAgents loads the agent list and clears loading", async () => {
		callTool.mockResolvedValue(JSON.stringify([bot]));
		const store = useAgentsStore();
		const pending = store.fetchAgents();
		expect(store.loading).toBe(true);
		await pending;
		expect(callTool).toHaveBeenCalledWith("agent_list");
		expect(store.agents).toEqual([bot]);
		expect(store.error).toBeNull();
		expect(store.loading).toBe(false);
	});

	it("fetchAgents treats a null list as empty", async () => {
		callTool.mockResolvedValue("null");
		const store = useAgentsStore();
		await store.fetchAgents();
		expect(store.agents).toEqual([]);
		expect(store.error).toBeNull();
	});

	it("fetchAgents clears agents and records an Error message", async () => {
		callTool.mockResolvedValueOnce(JSON.stringify([bot]));
		const store = useAgentsStore();
		await store.fetchAgents();
		callTool.mockRejectedValueOnce(new Error("server down"));
		await store.fetchAgents();
		expect(store.agents).toEqual([]);
		expect(store.error).toBe("server down");
		expect(store.loading).toBe(false);
	});

	it("fetchAgents stringifies a non-Error rejection", async () => {
		callTool.mockRejectedValue("boom");
		const store = useAgentsStore();
		await store.fetchAgents();
		expect(store.error).toBe("boom");
	});

	it("fetchAgents clears a previous error on success", async () => {
		callTool.mockRejectedValueOnce(new Error("first"));
		callTool.mockResolvedValueOnce("[]");
		const store = useAgentsStore();
		await store.fetchAgents();
		expect(store.error).toBe("first");
		await store.fetchAgents();
		expect(store.error).toBeNull();
	});

	it("getAgent returns the parsed agent config", async () => {
		const config = {
			name: "bot",
			model: "anthropic/claude",
			fallbacks: ["openai/gpt"],
			channels: [{ type: "slack" }],
			tasks: [],
		};
		callTool.mockResolvedValue(JSON.stringify(config));
		const store = useAgentsStore();
		await expect(store.getAgent("bot")).resolves.toEqual(config);
		expect(callTool).toHaveBeenCalledWith("agent_get", { name: "bot" });
	});

	it("getAgent propagates tool errors", async () => {
		callTool.mockRejectedValue(new Error("not found"));
		const store = useAgentsStore();
		await expect(store.getAgent("ghost")).rejects.toThrow("not found");
	});

	it("addAgent defaults fallbacks and refreshes the list", async () => {
		callTool.mockImplementation(async (name: string) =>
			name === "agent_list" ? JSON.stringify([bot]) : "",
		);
		const store = useAgentsStore();
		await store.addAgent({ name: "bot", model: "anthropic/claude" });
		expect(toolCalls("agent_add")).toEqual([
			["agent_add", { name: "bot", model: "anthropic/claude", fallbacks: [] }],
		]);
		expect(callTool.mock.calls.map(([name]) => name)).toEqual([
			"agent_add",
			"agent_list",
		]);
		expect(store.agents).toEqual([bot]);
	});

	it("addAgent keeps given fallbacks", async () => {
		callTool.mockResolvedValue("[]");
		const store = useAgentsStore();
		await store.addAgent({ name: "bot", fallbacks: ["openai/gpt"] });
		expect(toolCalls("agent_add")[0][1]).toEqual({
			name: "bot",
			fallbacks: ["openai/gpt"],
		});
	});

	it("addAgent does not refresh when the add fails", async () => {
		callTool.mockRejectedValue(new Error("duplicate"));
		const store = useAgentsStore();
		await expect(store.addAgent({ name: "bot" })).rejects.toThrow("duplicate");
		expect(toolCalls("agent_list")).toHaveLength(0);
	});

	it("updateAgent defaults fallbacks and refreshes the list", async () => {
		const updated = { ...bot, model: "openai/gpt" };
		callTool.mockImplementation(async (name: string) =>
			name === "agent_list" ? JSON.stringify([updated]) : "",
		);
		const store = useAgentsStore();
		await store.updateAgent({ name: "bot", model: "openai/gpt" });
		expect(toolCalls("agent_update")).toEqual([
			["agent_update", { name: "bot", model: "openai/gpt", fallbacks: [] }],
		]);
		expect(callTool.mock.calls.map(([name]) => name)).toEqual([
			"agent_update",
			"agent_list",
		]);
		expect(store.agents).toEqual([updated]);
	});

	it("updateAgent keeps given fallbacks", async () => {
		callTool.mockResolvedValue("[]");
		const store = useAgentsStore();
		await store.updateAgent({ name: "bot", fallbacks: ["a", "b"] });
		expect(toolCalls("agent_update")[0][1]).toEqual({
			name: "bot",
			fallbacks: ["a", "b"],
		});
	});

	it("deleteAgent removes the agent and refreshes the list", async () => {
		callTool.mockImplementation(async (name: string) =>
			name === "agent_list" ? "[]" : "",
		);
		const store = useAgentsStore();
		store.agents = [bot];
		await store.deleteAgent("bot");
		expect(callTool.mock.calls).toEqual([
			["agent_delete", { name: "bot" }],
			["agent_list"],
		]);
		expect(store.agents).toEqual([]);
	});

	it("deleteAgent does not refresh when the delete fails", async () => {
		callTool.mockRejectedValue(new Error("in use"));
		const store = useAgentsStore();
		store.agents = [bot];
		await expect(store.deleteAgent("bot")).rejects.toThrow("in use");
		expect(toolCalls("agent_list")).toHaveLength(0);
		expect(store.agents).toEqual([bot]);
	});
});
