// @vitest-environment happy-dom
import ArrowDownIcon from "@heroicons/vue/24/outline/ArrowDownIcon";
import ArrowUpIcon from "@heroicons/vue/24/outline/ArrowUpIcon";
import Cog6ToothIcon from "@heroicons/vue/24/outline/Cog6ToothIcon";
import DocumentDuplicateIcon from "@heroicons/vue/24/outline/DocumentDuplicateIcon";
import PauseCircleIcon from "@heroicons/vue/24/outline/PauseCircleIcon";
import PlayCircleIcon from "@heroicons/vue/24/outline/PlayCircleIcon";
import { flushPromises, type VueWrapper } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import type { Router } from "vue-router";
import type { AgentTask, AppConfig } from "../../stores/settings";
import AgentTaskList from "./AgentTaskList.vue";
import { mountSidebarList, sidebarRows } from "./testSupport";

// #1876: the sidebar's task list under an agent. The settings store, task
// pause and item dialogs are faked; the "…" menu is stubbed to one button per
// action so each test picks an action directly.

const fakes = vi.hoisted(() => ({
	open: vi.fn(),
	setTaskEnabled: vi.fn(),
	isPending: vi.fn((_agent: string, _task: string) => false),
	settings: null as unknown as { config: AppConfig | null },
}));

vi.mock("../../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: fakes.open }),
}));
vi.mock("../../composables/useTaskPause", () => ({
	useTaskPause: () => ({
		setTaskEnabled: fakes.setTaskEnabled,
		isPending: fakes.isPending,
	}),
}));
vi.mock("../../stores/settings", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../stores/settings")>()),
	useSettingsStore: () => fakes.settings,
}));

function config(tasks: Partial<AgentTask>[]): AppConfig {
	return {
		agents: [
			{ name: "other", tasks: [{ name: "elsewhere" }] },
			{ name: "bot", tasks },
		],
	} as unknown as AppConfig;
}

let router: Router;

const { rows, row, pick, actions } = sidebarRows("task");

async function mountTasks(path?: string, agent?: string) {
	let wrapper: VueWrapper;
	({ wrapper, router } = await mountSidebarList(AgentTaskList, {
		path,
		agent,
	}));
	return wrapper;
}

beforeEach(() => {
	vi.clearAllMocks();
	fakes.isPending.mockReturnValue(false);
	fakes.setTaskEnabled.mockResolvedValue(undefined);
	fakes.settings = reactive({
		config: config([
			{ name: "alpha", enabled: false },
			{ name: "beta" },
			{ name: "" },
			{ name: "inbox", trigger: " Message " },
			{ name: "gamma id", enabled: true },
			{ name: "delta", enabled: false },
		]),
	});
});

describe("AgentTaskList", () => {
	it("lists named, non-workflow tasks with paused ones last in config order", async () => {
		const w = await mountTasks();
		expect(rows(w).map((r) => r.attributes("data-task"))).toEqual([
			"beta",
			"gamma id",
			"alpha",
			"delta",
		]);
		const links = w.findAll('[data-testid="sidebar-item-link"]');
		expect(links.map((l) => l.attributes("href"))).toEqual([
			"/agents/bot/tasks/beta",
			"/agents/bot/tasks/gamma%20id",
			"/agents/bot/tasks/alpha",
			"/agents/bot/tasks/delta",
		]);
		expect(w.text()).not.toContain("inbox");
		expect(w.text()).not.toContain("elsewhere");
	});

	it("marks paused tasks with an icon, tooltip and muted label", async () => {
		const w = await mountTasks();
		const alpha = row(w, "alpha");
		expect(alpha.attributes("data-paused")).toBe("true");
		expect(alpha.find('[data-testid="task-row-paused"]').exists()).toBe(true);
		expect(alpha.get("a").attributes("title")).toBe("Paused");
		expect(alpha.get("a").classes()).toContain("italic");
		const beta = row(w, "beta");
		expect(beta.attributes("data-paused")).toBe("false");
		expect(beta.find('[data-testid="task-row-paused"]').exists()).toBe(false);
		expect(beta.get("a").attributes("title")).toBe("beta");
		expect(beta.get("a").classes()).not.toContain("italic");
	});

	it.each([
		["no config", null],
		["an agent missing from the config", config([]).agents.slice(0, 1)],
	])("shows the empty state for %s", async (_label, agents) => {
		fakes.settings.config =
			agents === null ? null : ({ agents } as unknown as AppConfig);
		const w = await mountTasks();
		expect(rows(w)).toHaveLength(0);
		expect(w.text()).toContain("No tasks yet");
	});

	it.each([
		["dashboard", "/agents/bot/tasks/gamma%20id"],
		["run", "/agents/bot/tasks/gamma%20id/runs/r1"],
		["settings", "/agents/bot/tasks?task=gamma%20id"],
	])("highlights the task whose %s is showing", async (_label, path) => {
		const w = await mountTasks(path);
		expect(row(w, "gamma id").get("a").classes()).toContain("font-semibold");
		expect(row(w, "beta").get("a").classes()).not.toContain("font-semibold");

		await router.push("/agents/bot");
		await flushPromises();
		expect(w.findAll("a.font-semibold")).toHaveLength(0);
	});

	it("offers Pause or Resume by state and disables it while pending", async () => {
		fakes.isPending.mockImplementation((_a, t) => t === "beta");
		const w = await mountTasks();
		const toggle = (name: string) =>
			row(w, name).get('button[data-action="toggle"]');
		expect(toggle("alpha").text()).toBe("Resume");
		expect(toggle("alpha").attributes("disabled")).toBeUndefined();
		expect(toggle("beta").text()).toBe("Pause");
		expect(toggle("beta").attributes("disabled")).toBeDefined();
		expect(fakes.isPending).toHaveBeenCalledWith("bot", "beta");

		expect(actions(w, "alpha")[0].icon).toBe(PlayCircleIcon);
		expect(actions(w, "beta")).toEqual([
			{
				key: "toggle",
				label: "Pause",
				icon: PauseCircleIcon,
				disabled: true,
			},
			{ key: "settings", label: "Settings", icon: Cog6ToothIcon },
			{ key: "duplicate", label: "Duplicate…", icon: DocumentDuplicateIcon },
			// The order actions (#2102) sit ahead of Delete.
			{
				key: "move-up",
				label: "Move up",
				icon: ArrowUpIcon,
				disabled: true,
				title: "Alt+↑",
			},
			{
				key: "move-down",
				label: "Move down",
				icon: ArrowDownIcon,
				disabled: false,
				title: "Alt+↓",
			},
			{ key: "delete", label: "Delete", danger: true },
		]);
		expect(
			row(w, "beta")
				.get('button[data-action="delete"]')
				.attributes("data-danger"),
		).toBe("true");
	});

	it("toggles a task to the opposite state", async () => {
		const w = await mountTasks();
		await pick(w, "alpha", "toggle");
		expect(fakes.setTaskEnabled).toHaveBeenLastCalledWith("bot", "alpha", true);
		await pick(w, "beta", "toggle");
		expect(fakes.setTaskEnabled).toHaveBeenLastCalledWith("bot", "beta", false);
		expect(fakes.open).not.toHaveBeenCalled();
	});

	it("opens the task's settings", async () => {
		const w = await mountTasks();
		await pick(w, "gamma id", "settings");
		expect(router.currentRoute.value.path).toBe("/agents/bot/tasks");
		expect(router.currentRoute.value.query).toEqual({ task: "gamma id" });
		expect(row(w, "gamma id").get("a").classes()).toContain("font-semibold");
	});

	it("opens the create dialog to duplicate a task", async () => {
		const w = await mountTasks();
		await pick(w, "beta", "duplicate");
		expect(fakes.open).toHaveBeenCalledWith({
			kind: "task",
			agent: "bot",
			mode: "create",
			duplicate: "beta",
		});
		expect(fakes.setTaskEnabled).not.toHaveBeenCalled();
	});

	it("opens the delete dialog", async () => {
		const w = await mountTasks();
		await pick(w, "delta", "delete");
		expect(fakes.open).toHaveBeenCalledWith({
			kind: "task",
			agent: "bot",
			mode: "delete",
			name: "delta",
		});
	});
});
