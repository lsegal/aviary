import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const callTool = vi.fn();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import {
	type AgentTask,
	type AppConfig,
	activeTaskName,
	agentTaskPath,
	agentTaskType,
	isWorkflow,
	precompilesBesidePrompt,
	taskRunPath,
	taskSessionPath,
	useSettingsStore,
} from "./settings";

function savedConfig(store: ReturnType<typeof useSettingsStore>): AppConfig {
	if (!store.config) throw new Error("config not loaded");
	return store.config;
}

function configCalls(tool: string) {
	return callTool.mock.calls.filter(([name]) => name === tool);
}

beforeEach(() => {
	setActivePinia(createPinia());
	callTool.mockReset();
});

describe("task path helpers", () => {
	it("builds the Tasks page path, with the task as a query when given", () => {
		expect(agentTaskPath("my bot")).toEqual({ path: "/agents/my%20bot/tasks" });
		expect(agentTaskPath("bot", "daily")).toEqual({
			path: "/agents/bot/tasks",
			query: { task: "daily" },
		});
	});

	it("encodes task session and run paths", () => {
		expect(taskSessionPath("a/b", "t 1")).toBe("/agents/a%2Fb/tasks/t%201");
		expect(taskRunPath("bot", "daily", "r/1")).toBe(
			"/agents/bot/tasks/daily/runs/r%2F1",
		);
	});

	it("finds the active task from the Tasks page query, dashboard or run", () => {
		const at = (path: string, query: Record<string, unknown> = {}) =>
			activeTaskName({ path, query } as never, "my bot");
		expect(at("/agents/my%20bot/tasks", { task: "daily" })).toBe("daily");
		expect(at("/agents/my%20bot/tasks/", { task: ["a", "b"] })).toBe("");
		expect(at("/agents/my%20bot/tasks/night%20job")).toBe("night job");
		expect(at("/agents/my%20bot/tasks/daily/runs/r1/")).toBe("daily");
		expect(at("/agents/my%20bot/tasks/daily/other")).toBe("");
		expect(at("/agents/other/tasks/daily")).toBe("");
	});

	it("classifies task types and workflows", () => {
		expect(agentTaskType(undefined)).toBe("prompt");
		expect(agentTaskType("bogus")).toBe("prompt");
		expect(agentTaskType("script")).toBe("script");
		expect(agentTaskType("project")).toBe("project");
		expect(isWorkflow({ trigger: " Message " })).toBe(true);
		expect(isWorkflow({})).toBe(false);
		expect(precompilesBesidePrompt({ type: "script" })).toBe(false);
		expect(precompilesBesidePrompt({})).toBe(true);
	});
});

describe("fetchConfig", () => {
	it("fills every section with defaults for an empty response", async () => {
		callTool.mockResolvedValue("   ");
		const store = useSettingsStore();
		await store.fetchConfig();
		expect(callTool).toHaveBeenCalledWith("config_get");
		expect(store.error).toBeNull();
		expect(store.loading).toBe(false);
		expect(store.config).toEqual({
			server: {
				port: 0,
				tls: { cert: "", key: "" },
				external_access: false,
				no_tls: false,
			},
			agents: [],
			models: { providers: {}, defaults: { model: "", fallbacks: [] } },
			browser: { binary: "", cdp_port: 0, reuse_tabs: true },
			search: { web: { brave_api_key: "" } },
			scheduler: { concurrency: "", precompute_tasks: true },
			skills: {},
			approval: undefined,
			projects: undefined,
		});
	});

	it("treats null and truncated JSON as an empty config", async () => {
		const store = useSettingsStore();
		callTool.mockResolvedValueOnce("null");
		await store.fetchConfig();
		expect(savedConfig(store).agents).toEqual([]);
		callTool.mockResolvedValueOnce('{"server": {"port": 1');
		await store.fetchConfig();
		expect(store.error).toBeNull();
		expect(savedConfig(store).server.port).toBe(0);
	});

	it("merges stored values and defaults absent channel and task flags", async () => {
		callTool.mockResolvedValue(
			JSON.stringify({
				server: { port: 16677, tls: { cert: "c.pem" } },
				agents: [
					{
						name: "bot",
						model: "m",
						fallbacks: [],
						channels: [
							{
								type: "slack",
								allow_from: [
									{ from: "*" },
									{ from: "u1", enabled: false, respond_to_mentions: false },
									{
										from: "u2",
										allowed_groups: "*",
										respond_to_mentions: true,
									},
								],
							},
							{
								type: "signal",
								enabled: false,
								show_typing: false,
								reply_to_replies: false,
								react_to_emoji: false,
								send_read_receipts: false,
							},
						],
						tasks: [
							{ name: "daily" },
							{ name: "s", type: "script", enabled: false, prompt: "p" },
						],
					},
					{ name: "bare", model: "", fallbacks: [] },
				],
				models: {
					defaults: { model: "x" },
					cli_definitions: { foo: 1 },
				},
				browser: { binary: "chrome", reuse_tabs: false },
				search: { web: { brave_api_key: "k" } },
				scheduler: { concurrency: 3 },
				skills: { s: { enabled: true } },
				approval: { mode: "auto" },
				projects: { foo: "bar" },
			}),
		);
		const store = useSettingsStore();
		await store.fetchConfig();
		const cfg = savedConfig(store);
		expect(cfg.server).toEqual({
			port: 16677,
			tls: { cert: "c.pem", key: "" },
			external_access: false,
			no_tls: false,
		});
		const [bot, bare] = cfg.agents;
		expect(bot.channels[0]).toMatchObject({
			enabled: true,
			show_typing: true,
			reply_to_replies: true,
			react_to_emoji: true,
			send_read_receipts: true,
			allow_from: [
				{ from: "*", enabled: true, respond_to_mentions: false },
				{ from: "u1", enabled: false, respond_to_mentions: false },
				{ from: "u2", enabled: true, respond_to_mentions: true },
			],
		});
		expect(bot.channels[1]).toMatchObject({
			enabled: false,
			show_typing: false,
			reply_to_replies: false,
			react_to_emoji: false,
			send_read_receipts: false,
			allow_from: [],
		});
		expect(bot.tasks).toEqual([
			{ name: "daily", enabled: true, type: "prompt", prompt: "" },
			{ name: "s", enabled: false, type: "script", prompt: "p" },
		]);
		expect(bare.channels).toEqual([]);
		expect(bare.tasks).toEqual([]);
		expect(cfg.models).toEqual({
			providers: {},
			defaults: { model: "x", fallbacks: [] },
			cli_definitions: { foo: 1 },
		});
		expect(cfg.browser).toEqual({
			binary: "chrome",
			cdp_port: 0,
			reuse_tabs: false,
		});
		expect(cfg.search).toEqual({ web: { brave_api_key: "k" } });
		expect(cfg.scheduler).toEqual({ concurrency: 3, precompute_tasks: true });
		expect(cfg.skills).toEqual({ s: { enabled: true } });
		expect(cfg.approval).toEqual({ mode: "auto" });
		expect(cfg.projects).toEqual({ foo: "bar" });
	});

	it("records the error message when the call fails", async () => {
		const store = useSettingsStore();
		callTool.mockRejectedValueOnce(new Error("offline"));
		await store.fetchConfig();
		expect(store.error).toBe("offline");
		expect(store.loading).toBe(false);
		expect(store.config).toBeNull();
		callTool.mockRejectedValueOnce("boom");
		await store.fetchConfig();
		expect(store.error).toBe("boom");
	});

	it("clears a previous error on the next fetch", async () => {
		const store = useSettingsStore();
		callTool.mockRejectedValueOnce(new Error("offline"));
		await store.fetchConfig();
		callTool.mockResolvedValueOnce("{}");
		await store.fetchConfig();
		expect(store.error).toBeNull();
		expect(store.config).not.toBeNull();
	});
});

describe("saveConfig", () => {
	async function loaded() {
		callTool.mockResolvedValueOnce("{}");
		const store = useSettingsStore();
		await store.fetchConfig();
		return store;
	}

	it("saves the config as JSON and adopts it", async () => {
		const store = await loaded();
		const next = { ...savedConfig(store), skills: { s: {} } };
		callTool.mockResolvedValueOnce("");
		await store.saveConfig(next);
		expect(callTool).toHaveBeenLastCalledWith("config_save", {
			config: JSON.stringify(next),
		});
		expect(store.config).toEqual(next);
		expect(store.saving).toBe(false);
	});

	it("passes the data to delete when given", async () => {
		const store = await loaded();
		const deleteData = [{ agent: "bot", task: "daily" }] as never[];
		callTool.mockResolvedValueOnce("");
		await store.saveConfig(savedConfig(store), deleteData);
		expect(configCalls("config_save")[0][1]).toMatchObject({
			delete_data: deleteData,
		});
	});

	it("records the error, rethrows and keeps the old config on failure", async () => {
		const store = await loaded();
		const before = savedConfig(store);
		callTool.mockRejectedValueOnce(new Error("disk full"));
		await expect(
			store.saveConfig({ ...before, skills: { x: {} } }),
		).rejects.toThrow("disk full");
		expect(store.error).toBe("disk full");
		expect(store.saving).toBe(false);
		expect(store.config).toBe(before);
		callTool.mockRejectedValueOnce("nope");
		await expect(store.saveConfig(before)).rejects.toBe("nope");
		expect(store.error).toBe("nope");
	});
});

describe("saveChat", () => {
	it("keeps the stored chat settings and saves the change into them", async () => {
		callTool.mockImplementation(async (name: string) =>
			name === "config_get"
				? JSON.stringify({ chat: { ack_emoji: "✅" }, agents: [] })
				: "",
		);
		const store = useSettingsStore();
		await store.fetchConfig();
		expect(store.config?.chat).toEqual({ ack_emoji: "✅" });
		await store.saveChat({ show_reactions: false });
		const saved = JSON.parse(
			configCalls("config_save")[0][1].config,
		) as AppConfig;
		expect(saved.chat).toEqual({ ack_emoji: "✅", show_reactions: false });
		expect(store.config?.chat).toEqual({
			ack_emoji: "✅",
			show_reactions: false,
		});
	});

	it("saves into the server's current config, keeping a change made elsewhere since it loaded", async () => {
		let stored = { chat: { ack_emoji: "✅" }, agents: [], skills: {} };
		callTool.mockImplementation(async (name: string) =>
			name === "config_get" ? JSON.stringify(stored) : "",
		);
		const store = useSettingsStore();
		await store.fetchConfig();
		// Another client (aviary config) changes the file afterwards.
		stored = {
			chat: { ack_emoji: "✅", show_reply_quotes: false },
			agents: [],
			skills: { x: {} },
		} as typeof stored;
		await store.saveChat({ show_reactions: false });
		const saved = JSON.parse(
			configCalls("config_save")[0][1].config,
		) as AppConfig;
		expect(saved.chat).toEqual({
			ack_emoji: "✅",
			show_reply_quotes: false,
			show_reactions: false,
		});
		expect(saved.skills).toEqual({ x: {} });
		// Only the page's chat section follows the save.
		expect(store.config?.skills).toEqual({});
		expect(store.config?.chat).toEqual(saved.chat);
		expect(store.saving).toBe(false);
	});

	it("records the error, rethrows and keeps the old chat settings on failure", async () => {
		callTool.mockImplementation(async (name: string) => {
			if (name === "config_save") throw new Error("disk full");
			return JSON.stringify({ chat: { ack_emoji: "✅" }, agents: [] });
		});
		const store = useSettingsStore();
		await store.fetchConfig();
		await expect(store.saveChat({ show_reactions: false })).rejects.toThrow(
			"disk full",
		);
		expect(store.error).toBe("disk full");
		expect(store.saving).toBe(false);
		expect(store.config?.chat).toEqual({ ack_emoji: "✅" });
		callTool.mockRejectedValueOnce("nope");
		await expect(store.saveChat({})).rejects.toBe("nope");
		expect(store.error).toBe("nope");
	});

	it("fetches the config first when it is not loaded", async () => {
		callTool.mockImplementation(async (name: string) =>
			name === "config_get" ? "{}" : "",
		);
		const store = useSettingsStore();
		await store.saveChat({ ack_reactions: false });
		expect(configCalls("config_get")).toHaveLength(1);
		expect(
			(JSON.parse(configCalls("config_save")[0][1].config) as AppConfig).chat,
		).toEqual({ ack_reactions: false });
	});
});

describe("saveAgentTasks", () => {
	const stored = JSON.stringify({
		agents: [
			{ name: "bot", model: "m", fallbacks: [], tasks: [{ name: "daily" }] },
			{ name: "other", model: "m", fallbacks: [] },
		],
	});

	it("fetches the config first when it is not loaded, then saves the agent's tasks", async () => {
		callTool.mockImplementation(async (name: string) =>
			name === "config_get" ? stored : "",
		);
		const store = useSettingsStore();
		await store.saveAgentTasks("bot", (tasks: AgentTask[]) => [
			...tasks,
			{ name: "nightly" },
		]);
		expect(configCalls("config_get")).toHaveLength(1);
		const saved = JSON.parse(
			configCalls("config_save")[0][1].config,
		) as AppConfig;
		expect(saved.agents[0].tasks.map((t) => t.name)).toEqual([
			"daily",
			"nightly",
		]);
		expect(saved.agents[1].tasks).toEqual([]);
		expect(savedConfig(store).agents[0].tasks).toHaveLength(2);
	});

	it("does not change the loaded config until the save succeeds", async () => {
		callTool.mockResolvedValueOnce(stored);
		const store = useSettingsStore();
		await store.fetchConfig();
		const before = savedConfig(store);
		callTool.mockRejectedValueOnce(new Error("denied"));
		await expect(store.saveAgentTasks("bot", () => [])).rejects.toThrow(
			"denied",
		);
		expect(store.config).toBe(before);
		expect(before.agents[0].tasks).toHaveLength(1);
		expect(configCalls("config_get")).toHaveLength(1);
	});

	it("passes deleteData through to the save", async () => {
		callTool.mockResolvedValueOnce(stored);
		const store = useSettingsStore();
		await store.fetchConfig();
		const deleteData = [{ agent: "bot", task: "daily" }] as never[];
		callTool.mockResolvedValueOnce("");
		await store.saveAgentTasks("bot", () => [], deleteData);
		expect(configCalls("config_save")[0][1].delete_data).toEqual(deleteData);
	});

	it("rejects an unknown agent without saving", async () => {
		callTool.mockResolvedValueOnce(stored);
		const store = useSettingsStore();
		await store.fetchConfig();
		await expect(store.saveAgentTasks("ghost", (t) => t)).rejects.toThrow(
			"Agent ghost not found.",
		);
		expect(configCalls("config_save")).toHaveLength(0);
	});

	it("rejects when the settings cannot be loaded", async () => {
		callTool.mockRejectedValueOnce(new Error("offline"));
		const store = useSettingsStore();
		await expect(store.saveAgentTasks("bot", (t) => t)).rejects.toThrow(
			"Settings are not loaded.",
		);
		expect(store.error).toBe("offline");
		expect(configCalls("config_save")).toHaveLength(0);
	});
});

describe("renameTask", () => {
	it("renames the task then reloads the config", async () => {
		callTool.mockImplementation(async (name: string) =>
			name === "config_get"
				? JSON.stringify({
						agents: [
							{
								name: "bot",
								model: "",
								fallbacks: [],
								tasks: [{ name: "late" }],
							},
						],
					})
				: "",
		);
		const store = useSettingsStore();
		await store.renameTask("bot", "early", "late");
		expect(callTool.mock.calls.map(([name]) => name)).toEqual([
			"config_task_rename",
			"config_get",
		]);
		expect(callTool.mock.calls[0][1]).toEqual({
			agent: "bot",
			task: "early",
			new_name: "late",
		});
		expect(savedConfig(store).agents[0].tasks[0].name).toBe("late");
	});

	it("does not reload when the rename fails", async () => {
		callTool.mockRejectedValueOnce(new Error("exists"));
		const store = useSettingsStore();
		await expect(store.renameTask("bot", "a", "b")).rejects.toThrow("exists");
		expect(configCalls("config_get")).toHaveLength(0);
	});
});
