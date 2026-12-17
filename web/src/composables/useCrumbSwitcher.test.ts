// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, type Pinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import { type ProjectSummary, projectPath } from "../lib/projects";
import type { CrumbSwitcher } from "../lib/switcher";
import { type AppConfig, useSettingsStore } from "../stores/settings";
import { useCrumbSwitcher } from "./useCrumbSwitcher";

const callTool = vi.hoisted(() => vi.fn());
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

const config = {
	agents: [
		{
			name: "bot",
			projects: [{ target: "acme/site" }, { target: "acme/api" }],
			tasks: [
				{ name: "daily" },
				{ name: "triage", trigger: "message", enabled: false },
			],
		},
		{ name: "other", projects: [{ target: "acme/docs" }] },
	],
} as unknown as AppConfig;

const projects: ProjectSummary[] = [
	{ name: "acme/site", running: 2, waiting: 0, issues: 3 },
	{ name: "acme/docs", running: 0, waiting: 0, issues: 1 },
	{ name: "acme/api", running: 0, waiting: 0, issues: 0 },
	{ name: "acme/unowned", running: 0, waiting: 0, issues: 0 },
];

describe("useCrumbSwitcher", () => {
	let pinia: Pinia;
	let wrapper: VueWrapper | undefined;

	beforeEach(() => {
		pinia = createPinia();
		setActivePinia(pinia);
		useSettingsStore().config = config;
		callTool.mockReset();
	});

	afterEach(() => {
		wrapper?.unmount();
		wrapper = undefined;
	});

	/** Runs the composable in a host component on the page at url. */
	async function run(initial: CrumbSwitcher | undefined, url = "/") {
		const router = createRouter({
			history: createMemoryHistory(),
			routes: [{ path: "/:any(.*)*", component: { render: () => null } }],
		});
		await router.push(url);
		const switcher = ref(initial);
		let result!: ReturnType<typeof useCrumbSwitcher>;
		const Host = defineComponent({
			setup() {
				result = useCrumbSwitcher(switcher, ref(projects));
				return () => h("div");
			},
		});
		wrapper = mount(Host, { global: { plugins: [pinia, router] } });
		return { switcher, result };
	}

	it("lists only the agent's own projects, keeping the board's view", async () => {
		const { result } = await run(
			{ kind: "project", agent: "bot", current: "acme/api" },
			"/?state=running&tab=a&tab=b",
		);

		expect(result.value?.title).toBe("Switch project");
		expect(result.value?.items).toEqual([
			{
				key: "acme/site",
				label: "acme/site",
				// A repeated parameter is not a view the sibling can keep.
				to: {
					path: projectPath("bot", "acme/site"),
					query: { state: "running" },
				},
				icon: "repo",
				detail: "2 running",
				current: false,
			},
			{
				key: "acme/api",
				label: "acme/api",
				to: {
					path: projectPath("bot", "acme/api"),
					query: { state: "running" },
				},
				icon: "repo",
				detail: undefined,
				current: true,
			},
		]);
	});

	it("lists the agent's configured tasks", async () => {
		const { result } = await run({
			kind: "task",
			agent: "bot",
			current: "daily",
		});

		expect(result.value).toEqual({
			title: "Switch task",
			items: [
				{
					key: "daily",
					label: "daily",
					to: "/agents/bot/tasks/daily",
					icon: "task",
					detail: undefined,
					current: true,
				},
				{
					key: "triage",
					label: "triage",
					to: "/agents/bot/tasks/triage",
					icon: "workflow",
					detail: "Paused",
					current: false,
				},
			],
		});
	});

	it.each([
		["has no tasks", "other"],
		["is not in the config", "missing"],
	])("is null for tasks when the agent %s", async (_, agent) => {
		const { result } = await run({ kind: "task", agent, current: "daily" });

		expect(result.value).toBeNull();
	});

	it("is null with no switcher open", async () => {
		const { result } = await run(undefined);

		expect(result.value).toBeNull();
	});

	it("is null for a switcher kind it does not know", async () => {
		const { result } = await run({
			kind: "unknown",
			agent: "bot",
			current: "daily",
		} as unknown as CrumbSwitcher);

		expect(result.value).toBeNull();
	});

	it("loads the agent's files once the leaf becomes a file", async () => {
		callTool.mockResolvedValue('["AGENTS.md","notes.md"]');
		const { switcher, result } = await run(undefined);
		expect(result.value).toBeNull();
		expect(callTool).not.toHaveBeenCalled();

		switcher.value = { kind: "file", agent: "bot", current: "notes.md" };
		await flushPromises();

		expect(callTool).toHaveBeenCalledWith("agent_file_list", { agent: "bot" });
		expect(result.value?.title).toBe("Switch file");
		expect(result.value?.items.map((i) => [i.key, i.current])).toEqual([
			["AGENTS.md", false],
			["notes.md", true],
		]);
	});
});
