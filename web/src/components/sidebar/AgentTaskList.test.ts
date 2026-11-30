// @vitest-environment happy-dom
import Cog6ToothIcon from "@heroicons/vue/24/outline/Cog6ToothIcon";
import DocumentDuplicateIcon from "@heroicons/vue/24/outline/DocumentDuplicateIcon";
import PauseCircleIcon from "@heroicons/vue/24/outline/PauseCircleIcon";
import PlayCircleIcon from "@heroicons/vue/24/outline/PlayCircleIcon";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AgentTask, AppConfig } from "../../stores/settings";
import AgentTaskList from "./AgentTaskList.vue";
import type { SidebarItemAction } from "./types";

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

const MenuStub = defineComponent({
	name: "SidebarItemMenu",
	props: {
		label: { type: String, required: true },
		actions: { type: Array as () => SidebarItemAction[], required: true },
		testid: { type: String, required: true },
	},
	emits: ["select"],
	setup(props, { emit }) {
		return () =>
			h(
				"div",
				{ "data-testid": props.testid },
				props.actions.map((a) =>
					h(
						"button",
						{
							type: "button",
							"data-action": a.key,
							"data-danger": a.danger ? "true" : undefined,
							disabled: a.disabled,
							onClick: () => emit("select", a.key),
						},
						a.label,
					),
				),
			);
	},
});

function config(tasks: Partial<AgentTask>[]): AppConfig {
	return {
		agents: [
			{ name: "other", tasks: [{ name: "elsewhere" }] },
			{ name: "bot", tasks },
		],
	} as unknown as AppConfig;
}

let wrapper: VueWrapper | undefined;
let router: Router;

async function mountList(path = "/", agent = "bot") {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: { render: () => null } }],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(AgentTaskList, {
		props: { agent },
		attachTo: document.body,
		global: { plugins: [router], stubs: { SidebarItemMenu: MenuStub } },
	});
	await flushPromises();
	return wrapper;
}

function rows(w: VueWrapper) {
	return w.findAll('[data-testid="task-row"]');
}
function row(w: VueWrapper, name: string) {
	return w.get(`[data-testid="task-row"][data-task="${name}"]`);
}
function actions(w: VueWrapper, name: string): SidebarItemAction[] {
	const menu = w
		.findAllComponents(MenuStub)
		.find((m) => m.props("label") === name);
	return menu?.props("actions") as SidebarItemAction[];
}
async function pick(w: VueWrapper, name: string, key: string) {
	await row(w, name).get(`button[data-action="${key}"]`).trigger("click");
	await flushPromises();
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

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.restoreAllMocks();
});

describe("AgentTaskList", () => {
	it("lists named, non-workflow tasks with paused ones last in config order", async () => {
		const w = await mountList();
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
		const w = await mountList();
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
		const w = await mountList();
		expect(rows(w)).toHaveLength(0);
		expect(w.text()).toContain("No tasks yet");
	});

	it.each([
		["dashboard", "/agents/bot/tasks/gamma%20id"],
		["run", "/agents/bot/tasks/gamma%20id/runs/r1"],
		["settings", "/agents/bot/tasks?task=gamma%20id"],
	])("highlights the task whose %s is showing", async (_label, path) => {
		const w = await mountList(path);
		expect(row(w, "gamma id").get("a").classes()).toContain("font-semibold");
		expect(row(w, "beta").get("a").classes()).not.toContain("font-semibold");

		await router.push("/agents/bot");
		await flushPromises();
		expect(w.findAll("a.font-semibold")).toHaveLength(0);
	});

	it("offers Pause or Resume by state and disables it while pending", async () => {
		fakes.isPending.mockImplementation((_a, t) => t === "beta");
		const w = await mountList();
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
			{ key: "delete", label: "Delete", danger: true },
		]);
		expect(
			row(w, "beta")
				.get('button[data-action="delete"]')
				.attributes("data-danger"),
		).toBe("true");
	});

	it("toggles a task to the opposite state", async () => {
		const w = await mountList();
		await pick(w, "alpha", "toggle");
		expect(fakes.setTaskEnabled).toHaveBeenLastCalledWith(
			"bot",
			"alpha",
			true,
		);
		await pick(w, "beta", "toggle");
		expect(fakes.setTaskEnabled).toHaveBeenLastCalledWith(
			"bot",
			"beta",
			false,
		);
		expect(fakes.open).not.toHaveBeenCalled();
	});

	it("opens the task's settings", async () => {
		const w = await mountList();
		await pick(w, "gamma id", "settings");
		expect(router.currentRoute.value.path).toBe("/agents/bot/tasks");
		expect(router.currentRoute.value.query).toEqual({ task: "gamma id" });
		expect(row(w, "gamma id").get("a").classes()).toContain("font-semibold");
	});

	it("opens the create dialog to duplicate a task", async () => {
		const w = await mountList();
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
		const w = await mountList();
		await pick(w, "delta", "delete");
		expect(fakes.open).toHaveBeenCalledWith({
			kind: "task",
			agent: "bot",
			mode: "delete",
			name: "delta",
		});
	});
});
