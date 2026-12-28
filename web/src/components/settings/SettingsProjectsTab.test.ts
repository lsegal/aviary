// @vitest-environment happy-dom
import {
	type DOMWrapper,
	flushPromises,
	mount,
	type VueWrapper,
} from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AppConfig } from "../../stores/settings";
import { settingsViewContextKey } from "./context";

const mcp = vi.hoisted(() => ({
	callTool: vi.fn(),
}));
const cli = vi.hoisted(() => ({
	clis: null as unknown as import("vue").Ref<unknown[] | null>,
	refresh: vi.fn(),
}));

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool: mcp.callTool }),
}));
vi.mock("../../composables/useProviderAuth", () => ({
	useProviderStatus: () => cli,
}));

import ModelSelector from "../ModelSelector.vue";
import { AppSelect } from "../ui/select";
import SettingsAgentProjects from "./SettingsAgentProjects.vue";
import SettingsProjectsTab from "./SettingsProjectsTab.vue";

const Blank = defineComponent({ render: () => h("div") });

interface Clone {
	path: string;
	repository?: string;
	issue?: number;
	pullRequest?: number;
	inUse?: boolean;
	kept?: boolean;
	reason?: string;
	size?: number;
}

let wrapper: VueWrapper | null = null;
let router: Router;
let tools: Record<string, () => unknown>;

function text(value: unknown) {
	return JSON.stringify(value);
}

function cloneList(clones: Clone[], extra: Record<string, unknown> = {}) {
	const totalSize = clones.reduce((n, c) => n + (c.size ?? 0), 0);
	return { roots: ["/tmp"], clones, totalSize, ...extra };
}

beforeEach(() => {
	cli.clis = ref(null);
	cli.refresh.mockReset();
	cli.refresh.mockResolvedValue(undefined);
	tools = {
		project_status: () => text({ identity: "ABCD1234" }),
		project_clone_list: () => text(cloneList([])),
	};
	mcp.callTool.mockReset();
	mcp.callTool.mockImplementation(async (name: string) => {
		const tool = tools[name];
		if (!tool) throw new Error(`unexpected tool ${name}`);
		return tool();
	});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

function makeDraft(over: Partial<AppConfig> = {}): AppConfig {
	return reactive({
		agents: [
			{ name: "alpha", projects: [{ target: "o/a" }, { target: "o/b" }] },
			{ name: "beta", projects: [{ target: "o/c" }] },
			{ name: "  ", projects: [] },
		],
		...over,
	}) as unknown as AppConfig;
}

async function mountTab({
	draft = makeDraft(),
	activeTab = "projects",
	path = "/settings/projects",
}: {
	draft?: AppConfig;
	activeTab?: string;
	path?: string;
} = {}) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:any(.*)*", component: Blank }],
	});
	await router.push(path);
	await router.isReady();
	const context = reactive({ activeTab, draft });
	wrapper = mount(SettingsProjectsTab, {
		global: {
			plugins: [router],
			provide: { [settingsViewContextKey as symbol]: context },
			stubs: {
				SettingsAgentProjects: true,
				ModelSelector: true,
				AppSelect: true,
				RouterLink: false,
			},
		},
		attachTo: document.body,
	});
	for (let i = 0; i < 6; i++) await flushPromises();
	return { w: wrapper, context, draft: context.draft };
}

function field(w: VueWrapper, name: string) {
	return w.find(`[data-field="${name}"]`);
}

async function change(input: DOMWrapper<Element>, value: string) {
	(input.element as HTMLInputElement).value = value;
	await input.trigger("change");
	await flushPromises();
}

function select(w: VueWrapper, name: string) {
	const found = w
		.findAllComponents(AppSelect)
		.find((c) => c.attributes("data-field") === name);
	if (!found) throw new Error(`no select ${name}`);
	return found;
}

function modelSelector(w: VueWrapper, name: string) {
	const found = w
		.findAllComponents(ModelSelector)
		.find((c) => c.attributes("data-field") === name);
	if (!found) throw new Error(`no model selector ${name}`);
	return found;
}

function defaultTags(w: VueWrapper) {
	return w.findAll("span").filter((s) => s.text() === "default").length;
}

describe("SettingsProjectsTab", () => {
	it("throws without the settings view context", () => {
		const spy = vi.spyOn(console, "warn").mockImplementation(() => {});
		expect(() => mount(SettingsProjectsTab)).toThrow(
			"Settings view context is not available.",
		);
		spy.mockRestore();
	});

	it("shows the instance ID and lists named agents with their project counts", async () => {
		const { w } = await mountTab();
		expect(w.find('[data-testid="projects-instance-id"]').text()).toContain(
			"/aviary:ABCD1234",
		);
		const tabs = w.findAll('[data-testid="agent-projects-agent"]');
		expect(tabs.map((t) => t.text())).toEqual(["alpha 2", "beta 1"]);
		expect(tabs[0].attributes("aria-selected")).toBe("true");
		const projects = w.findComponent(SettingsAgentProjects);
		expect(projects.exists()).toBe(true);
		expect(projects.props("agent")).toMatchObject({ name: "alpha" });
	});

	it("hides the instance card when project status fails", async () => {
		tools.project_status = () => {
			throw new Error("projects off");
		};
		const { w } = await mountTab();
		expect(w.find('[data-testid="projects-instance-id"]').exists()).toBe(false);
	});

	it("selects the agent from ?agent and switches agents through the query", async () => {
		const { w } = await mountTab({ path: "/settings/projects?agent=beta" });
		const tabs = w.findAll('[data-testid="agent-projects-agent"]');
		expect(tabs[1].attributes("aria-selected")).toBe("true");
		expect(w.findComponent(SettingsAgentProjects).props("agent")).toMatchObject(
			{ name: "beta" },
		);

		await tabs[0].trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.query.agent).toBe("alpha");
		expect(w.findComponent(SettingsAgentProjects).props("agent")).toMatchObject(
			{ name: "alpha" },
		);
	});

	it("points to adding an agent when there are none", async () => {
		const { w } = await mountTab({ draft: makeDraft({ agents: [] }) });
		const settings = w.find('[data-testid="agent-projects-settings"]');
		expect(settings.text()).toContain("No agents yet.");
		expect(settings.find("a").attributes("href")).toBe("/agents?add=1");
		expect(w.findComponent(SettingsAgentProjects).exists()).toBe(false);
	});

	it("probes CLI providers only once the tab is open and nothing is cached", async () => {
		const { context } = await mountTab({ activeTab: "general" });
		expect(cli.refresh).not.toHaveBeenCalled();
		context.activeTab = "projects";
		await flushPromises();
		expect(cli.refresh).toHaveBeenCalledTimes(1);

		wrapper?.unmount();
		cli.refresh.mockClear();
		cli.clis.value = [];
		await mountTab();
		expect(cli.refresh).not.toHaveBeenCalled();
	});

	it("offers only installed CLI providers' models", async () => {
		cli.clis.value = [
			{ installed: true, models: [{ value: "claude/opus" }] },
			{ installed: false, models: [{ value: "codex/gpt" }] },
			{ installed: true, models: [{ value: "gemini/pro" }] },
		];
		const { w } = await mountTab();
		expect(
			(modelSelector(w, "model").props() as { options: unknown }).options,
		).toEqual([{ value: "claude/opus" }, { value: "gemini/pro" }]);
	});

	it("starts from defaults and writes nothing to the YAML", async () => {
		const { w, draft } = await mountTab();
		expect(draft.projects).toBeUndefined();
		expect(w.find('[data-testid="project-yaml"]').text()).toBe(
			"# Every setting is a default, so nothing is written.",
		);
		expect(defaultTags(w)).toBeGreaterThan(0);
		expect(w.find("details").attributes("open")).toBeUndefined();
		// Browser delivery is the default, so its switches show.
		expect(
			w.findAll('[role="switch"]').map((s) => s.attributes("data-field")),
		).toEqual(["merge", "changelog", "browserVision", "browserVisible"]);
	});

	it("stores edited fields in the draft and shows them as YAML", async () => {
		const { w, draft } = await mountTab();
		await field(w, "concurrency").setValue("5");
		await field(w, "finished_ttl").setValue("3d");
		await field(w, "allowed_commenters").setValue("@alice, bob");
		await field(w, "ready_state").setValue("Ready");
		await field(w, "interval").setValue("1m");
		await field(w, "unblock_interval").setValue("10m");
		await field(w, "filter").setValue("label:bug\n  \nlabel:help");
		await field(w, "temp_dirs").setValue("/a\n/b");
		await field(w, "all_issues").setValue(true);
		await flushPromises();

		expect(draft.projects).toMatchObject({
			concurrency: 5,
			finished_ttl: "3d",
			allowed_commenters: ["alice", "bob"],
			ready_state: "Ready",
			interval: "1m",
			unblock_interval: "10m",
			filter: ["label:bug", "label:help"],
			temp_dirs: ["/a", "/b"],
			all_issues: true,
		});
		const yaml = w.find('[data-testid="project-yaml"]').text();
		expect(yaml).toContain("projects:");
		expect(yaml).toContain("concurrency: 5");
		expect(w.find("details").attributes("open")).toBeDefined();
		expect(field(w, "filter").attributes("disabled")).toBeDefined();
	});

	it("updates delivery, mode, approval, and job models through their pickers", async () => {
		const { w, draft } = await mountTab();
		select(w, "delivery").vm.$emit("update:modelValue", "poll");
		select(w, "mode").vm.$emit("update:modelValue", "manual");
		select(w, "approval_mode").vm.$emit("update:modelValue", "full");
		await flushPromises();
		expect(modelSelector(w, "fallbacks").attributes("placeholder")).toBe(
			"Pick a job model first",
		);
		modelSelector(w, "model").vm.$emit("update:modelValue", "claude/opus");
		await flushPromises();
		modelSelector(w, "fallbacks").vm.$emit("update:modelValue", ["gemini/pro"]);
		await flushPromises();

		expect(draft.projects).toMatchObject({
			delivery: "poll",
			mode: "manual",
			approval_mode: "full",
			model: "claude/opus",
			fallbacks: ["gemini/pro"],
		});
		expect(modelSelector(w, "fallbacks").attributes("placeholder")).toBe(
			"Add fallbacks…",
		);
		// Browser-only switches disappear for other deliveries.
		expect(
			w.findAll('[role="switch"]').map((s) => s.attributes("data-field")),
		).toEqual(["merge", "changelog"]);
		expect(field(w, "interval").attributes("placeholder")).toBe("30s");
	});

	it("turns switches off and on", async () => {
		const { w, draft } = await mountTab();
		const merge = w.find('[role="switch"][data-field="merge"]');
		expect(merge.attributes("aria-checked")).toBe("true");
		expect(merge.classes()).toContain("bg-blue-600");
		await merge.trigger("click");
		await flushPromises();
		expect(draft.projects).toMatchObject({ no_merge: true });
		expect(merge.attributes("aria-checked")).toBe("false");

		await w
			.find('[role="switch"][data-field="browserVision"]')
			.trigger("click");
		await flushPromises();
		expect(draft.projects).toMatchObject({ browser_vision: true });

		await merge.trigger("click");
		await w
			.find('[role="switch"][data-field="browserVision"]')
			.trigger("click");
		await flushPromises();
		expect(draft.projects).toBeUndefined();
	});

	it("follows a replaced draft section and keeps untouched fields", async () => {
		const { w, draft } = await mountTab({
			draft: makeDraft({
				projects: { webhook: "x", concurrency: 2 },
			} as Partial<AppConfig>),
		});
		expect((field(w, "concurrency").element as HTMLInputElement).value).toBe(
			"2",
		);
		draft.projects = {
			allowed_commenters: ["carol"],
			filter: ["label:x"],
			temp_dirs: ["/c"],
		};
		await flushPromises();
		expect(
			(field(w, "allowed_commenters").element as HTMLInputElement).value,
		).toBe("carol");
		expect((field(w, "filter").element as HTMLTextAreaElement).value).toBe(
			"label:x",
		);
		expect((field(w, "temp_dirs").element as HTMLTextAreaElement).value).toBe(
			"/c",
		);
		expect((field(w, "concurrency").element as HTMLInputElement).value).toBe(
			"3",
		);

		// Editing keeps fields the page doesn't own.
		draft.projects = { webhook: "keep" };
		await flushPromises();
		await field(w, "concurrency").setValue("4");
		await flushPromises();
		expect(draft.projects).toEqual({ webhook: "keep", concurrency: 4 });
	});

	it("rejects a shared limit below every project's reserved slots", async () => {
		const { w, draft } = await mountTab({
			draft: makeDraft({
				agents: [
					{ name: "alpha", projects: [{ target: "acme/one", reserve: 3 }] },
					{ name: "beta", projects: [{ target: "acme/two", reserve: 1 }] },
				],
				projects: { concurrency: 4 },
			} as Partial<AppConfig>),
		});
		const input = field(w, "concurrency");

		// Below the 4 reserved across every agent: reported, not kept.
		await change(input, "2");
		expect(w.find('[data-testid="concurrency-error"]').text()).toBe(
			"Jobs at once can't be 2: projects reserve 4 slots in total. Lower their Reserved slots first.",
		);
		expect(draft.projects).toEqual({ concurrency: 4 });

		// Empty means the default of 3, still below the reserves.
		await change(input, "");
		expect(w.find('[data-testid="concurrency-error"]').text()).toContain(
			"Jobs at once can't be 3: projects reserve 4 slots",
		);
		expect(draft.projects).toEqual({ concurrency: 4 });

		await change(input, "0");
		expect(w.find('[data-testid="concurrency-error"]').text()).toBe(
			"Jobs at once must be a whole number of at least 1.",
		);
		expect(draft.projects).toEqual({ concurrency: 4 });

		// Exactly the reserves, or above them, is kept.
		await change(input, "4");
		expect(w.find('[data-testid="concurrency-error"]').exists()).toBe(false);
		await change(input, "6");
		expect(draft.projects).toEqual({ concurrency: 6 });
		expect(w.find('[data-testid="concurrency-error"]').exists()).toBe(false);
	});

	it("stores a valid shared limit while typing and reports an invalid one on leaving", async () => {
		const { w, draft } = await mountTab({
			draft: makeDraft({
				agents: [
					{ name: "alpha", projects: [{ target: "acme/one", reserve: 3 }] },
				],
				projects: { concurrency: 4 },
			} as Partial<AppConfig>),
		});
		const input = field(w, "concurrency");
		const el = input.element as HTMLInputElement;
		el.value = "5";
		await input.trigger("input");
		expect(draft.projects).toEqual({ concurrency: 5 });

		// Cleared or too low while typing: not stored, not reported yet.
		el.value = "";
		await input.trigger("input");
		expect(el.value).toBe("");
		el.value = "2";
		await input.trigger("input");
		expect(draft.projects).toEqual({ concurrency: 5 });
		expect(w.find('[data-testid="concurrency-error"]').exists()).toBe(false);

		await input.trigger("change");
		expect(w.find('[data-testid="concurrency-error"]').text()).toContain(
			"Jobs at once can't be 2: projects reserve 3 slots in total.",
		);
		expect(draft.projects).toEqual({ concurrency: 5 });
	});

	it("clears the shared limit to its default when nothing is reserved", async () => {
		const { w, draft } = await mountTab({
			draft: makeDraft({ projects: { concurrency: 5 } } as Partial<AppConfig>),
		});
		const input = field(w, "concurrency");
		await change(input, "1");
		expect(draft.projects).toEqual({ concurrency: 1 });
		await change(input, "");
		expect(w.find('[data-testid="concurrency-error"]').exists()).toBe(false);
		expect(draft.projects).toBeUndefined();
	});

	it("drops the shared limit error when the draft is replaced", async () => {
		const { w, draft } = await mountTab({
			draft: makeDraft({
				agents: [
					{ name: "alpha", projects: [{ target: "acme/one", reserve: 3 }] },
				],
				projects: { concurrency: 4 },
			} as Partial<AppConfig>),
		});
		await change(field(w, "concurrency"), "2");
		expect(w.find('[data-testid="concurrency-error"]').exists()).toBe(true);
		draft.projects = { concurrency: 5 };
		await flushPromises();
		expect(w.find('[data-testid="concurrency-error"]').exists()).toBe(false);
		expect((field(w, "concurrency").element as HTMLInputElement).value).toBe(
			"5",
		);
	});

	it("reports while clones load and when listing them fails", async () => {
		let resolve: (v: unknown) => void = () => {};
		tools.project_clone_list = () =>
			new Promise((r) => {
				resolve = r;
			});
		const { w } = await mountTab();
		expect(w.text()).toContain("Reading clones…");
		wrapper?.unmount();

		tools.project_clone_list = () => {
			throw new Error("disk gone");
		};
		const second = await mountTab();
		expect(second.w.text()).toContain("Couldn't list clones: disk gone");
		resolve(text(cloneList([])));
	});

	it("says when there are no clones", async () => {
		const { w } = await mountTab();
		expect(w.text()).toContain("No clones on disk.");
		expect(w.find('[data-testid="clone-total"]').exists()).toBe(false);
		expect(w.text()).not.toContain("Clear unused clones");
	});

	it("lists clones with their state, size, and total", async () => {
		tools.project_clone_list = () =>
			text(
				cloneList(
					[
						{
							path: "/tmp/a",
							repository: "o/a",
							issue: 7,
							pullRequest: 9,
							inUse: true,
							reason: "job 12",
							size: 2048,
						},
						{ path: "/tmp/b", repository: "o/b", kept: true },
					],
					{ unmeasured: 1 },
				),
			);
		const { w } = await mountTab();
		const rows = w.findAll('[data-testid="clone-row"]');
		expect(rows).toHaveLength(2);
		expect(rows[0].text()).toContain("o/a#7 · PR #9");
		expect(rows[0].find('[data-testid="clone-state"]').text()).toBe(
			"in use: job 12",
		);
		expect(rows[0].find('[data-testid="clone-state"]').classes()).toContain(
			"text-amber-700",
		);
		expect(rows[1].text()).toContain("o/b");
		expect(rows[1].find('[data-testid="clone-state"]').text()).toBe("kept");
		const size = rows[1].find('[data-testid="clone-size"]');
		expect(size.text()).toBe("size unknown");
		expect(size.attributes("title")).toBe("Not measured in time");
		const total = w.find('[data-testid="clone-total"]').text();
		expect(total).toContain("2 clones");
		expect(total).toContain("(1 not measured)");
		// Nothing is unused, so nothing can be cleared.
		expect(w.text()).not.toContain("Clear unused clones");
	});

	it("clears unused clones and reports what it reclaimed", async () => {
		const clones: Clone[] = [{ path: "/tmp/old", size: 1024 }];
		tools.project_clone_list = () => text(cloneList(clones));
		let finish: () => void = () => {};
		tools.project_clone_clear = () =>
			new Promise((r) => {
				finish = () => {
					clones.length = 0;
					clones.push({ path: "/tmp/live", inUse: true, size: 10 });
					r(text({ removed: ["/tmp/old"], kept: 1, reclaimed: 1024 }));
				};
			});
		const { w } = await mountTab();
		expect(w.find('[data-testid="clone-total"]').text()).toContain("1 clone,");
		const button = w
			.findAll("button")
			.find((b) => b.text() === "Clear unused clones");
		expect(button).toBeDefined();
		await button?.trigger("click");
		await flushPromises();
		const busy = w.findAll("button").find((b) => b.text() === "Clearing…");
		expect(busy?.attributes("disabled")).toBeDefined();

		finish();
		for (let i = 0; i < 4; i++) await flushPromises();
		expect(mcp.callTool).toHaveBeenCalledWith("project_clone_clear", {});
		const message = w.find('[data-testid="clone-message"]').text();
		expect(message).toContain("Removed 1 clone");
		expect(message).toContain("kept 1");
		expect(w.findAll('[data-testid="clone-row"]')).toHaveLength(1);
	});

	it("reports plural removals without kept clones", async () => {
		tools.project_clone_list = () =>
			text(cloneList([{ path: "/tmp/x" }, { path: "/tmp/y" }]));
		tools.project_clone_clear = () =>
			text({ removed: ["/tmp/x", "/tmp/y"], kept: 0, reclaimed: 0 });
		const { w } = await mountTab();
		await w
			.findAll("button")
			.find((b) => b.text() === "Clear unused clones")
			?.trigger("click");
		for (let i = 0; i < 4; i++) await flushPromises();
		const message = w.find('[data-testid="clone-message"]').text();
		expect(message).toContain("Removed 2 clones");
		expect(message).not.toContain("kept");
	});
});
