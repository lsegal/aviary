// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import type { AgentEntry } from "../../stores/settings";
import { settingsViewContextKey } from "./context";
import SettingsAgentList from "./SettingsAgentList.vue";

type ToolHandler = (args: Record<string, unknown>) => unknown;
const tools: Record<string, ToolHandler> = {};
const callTool = vi.fn(async (name: string, args: Record<string, unknown>) => {
	const handler = tools[name];
	if (!handler) throw new Error(`unexpected tool ${name}`);
	return handler(args);
});

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));

// radix-vue's menu and dialog parts are replaced with plain elements: menu
// items emit select on click, and dialog roots render only while open and
// let their close parts dismiss them through update:open, as radix-vue does.
vi.mock("radix-vue", async () => {
	const { defineComponent, h, inject, provide } = await import("vue");
	const dismissKey = Symbol("dismiss");
	const pass = (name: string, tag = "div") =>
		defineComponent({
			name,
			inheritAttrs: false,
			setup(_, { slots, attrs }) {
				return () => h(tag, attrs, slots.default?.());
			},
		});
	const root = (name: string) =>
		defineComponent({
			name,
			props: { open: Boolean },
			emits: ["update:open"],
			setup(props, { slots, emit }) {
				provide(dismissKey, () => emit("update:open", false));
				return () =>
					props.open
						? h("div", { "data-dialog-root": name }, slots.default?.())
						: null;
			},
		});
	const close = (name: string) =>
		defineComponent({
			name,
			setup(_, { slots }) {
				const dismiss = inject<() => void>(dismissKey);
				return () =>
					h(
						"span",
						{ "data-testid": `${name}-wrap`, onClick: () => dismiss?.() },
						slots.default?.(),
					);
			},
		});
	return {
		DropdownMenuRoot: pass("DropdownMenuRoot"),
		DropdownMenuTrigger: pass("DropdownMenuTrigger"),
		DropdownMenuContent: pass("DropdownMenuContent"),
		DropdownMenuItem: defineComponent({
			name: "DropdownMenuItem",
			inheritAttrs: false,
			props: { disabled: Boolean },
			emits: ["select"],
			setup(props, { slots, emit, attrs }) {
				return () =>
					h(
						"div",
						{
							...attrs,
							"data-disabled": props.disabled ? "" : undefined,
							onClick: () => {
								if (!props.disabled) emit("select");
							},
						},
						slots.default?.(),
					);
			},
		}),
		DialogRoot: root("DialogRoot"),
		DialogPortal: pass("DialogPortal"),
		DialogOverlay: pass("DialogOverlay"),
		DialogContent: pass("DialogContent"),
		DialogTitle: pass("DialogTitle", "h2"),
		DialogDescription: pass("DialogDescription", "p"),
		DialogClose: close("DialogClose"),
		AlertDialogRoot: root("AlertDialogRoot"),
		AlertDialogPortal: pass("AlertDialogPortal"),
		AlertDialogOverlay: pass("AlertDialogOverlay"),
		AlertDialogContent: pass("AlertDialogContent"),
		AlertDialogTitle: pass("AlertDialogTitle", "h2"),
		AlertDialogDescription: pass("AlertDialogDescription"),
		AlertDialogCancel: close("AlertDialogCancel"),
	};
});

function agent(name: string, extra: Partial<AgentEntry> = {}): AgentEntry {
	return {
		name,
		model: "",
		fallbacks: [],
		channels: [],
		tasks: [],
		...extra,
	};
}

const wrappers: VueWrapper[] = [];

async function setup(agents: AgentEntry[]) {
	const settings = reactive({
		draft: { agents },
		renameAgentEntry: vi.fn(async (i: number, name: string) => {
			settings.draft.agents[i].name = name;
		}),
		deleteAgentEntry: vi.fn(async (i: number) => {
			settings.draft.agents.splice(i, 1);
		}),
	});
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:p(.*)*", component: { render: () => null } }],
	});
	await router.push("/settings");
	const wrapper = mount(SettingsAgentList, {
		global: {
			plugins: [router],
			provide: { [settingsViewContextKey as symbol]: settings },
		},
	});
	wrappers.push(wrapper);
	await flushPromises();
	return { wrapper, settings };
}

const tid = (id: string) => `[data-testid="${id}"]`;
const rows = (w: VueWrapper) => w.findAll(tid("settings-agent-row"));

async function select(w: VueWrapper, row: number, action: string) {
	await rows(w)[row].get(tid(`settings-agent-${action}`)).trigger("click");
	await flushPromises();
}

async function rename(w: VueWrapper, value: string) {
	await w.get(tid("rename-agent-input")).setValue(value);
	await w.get("form").trigger("submit");
	await flushPromises();
}

beforeEach(() => {
	for (const key of Object.keys(tools)) delete tools[key];
	tools.delete_preview = () => "{}";
	tools.session_list = () => "[]";
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	callTool.mockClear();
});

describe("SettingsAgentList", () => {
	it("throws without the settings view context", () => {
		vi.spyOn(console, "warn").mockImplementation(() => {});
		expect(() => mount(SettingsAgentList)).toThrow(
			"Settings view context is not available.",
		);
		vi.restoreAllMocks();
	});

	it("shows an empty state without agents", async () => {
		const { wrapper } = await setup([]);
		expect(wrapper.text()).toContain("No agents configured.");
		expect(rows(wrapper)).toHaveLength(0);
		expect(wrapper.get(tid("settings-add-agent")).attributes("href")).toBe(
			"/agents?add=1",
		);
	});

	it("lists agents with settings links, models and unsaved entries", async () => {
		const { wrapper } = await setup([
			agent("a b", { model: "anthropic/claude" }),
			agent(""),
		]);
		const [named, unsaved] = rows(wrapper);
		expect(named.attributes("data-agent")).toBe("a b");
		expect(named.get(tid("settings-agent-name")).attributes("href")).toBe(
			"/agents/a%20b/settings",
		);
		expect(named.text()).toContain("anthropic/claude");
		expect(
			named.get(tid("settings-agent-menu")).attributes("aria-label"),
		).toBe("More actions for a b");
		expect(unsaved.find(tid("settings-agent-name")).exists()).toBe(false);
		expect(unsaved.text()).toContain("New agent (unsaved)");
		expect(
			unsaved.get(tid("settings-agent-menu")).attributes("aria-label"),
		).toBe("More actions for agent");
	});

	describe("rename", () => {
		it("opens prefilled and renames the agent", async () => {
			const { wrapper, settings } = await setup([
				agent("main"),
				agent("helper"),
			]);
			await select(wrapper, 1, "rename");
			const input = wrapper.get(tid("rename-agent-input"));
			expect((input.element as HTMLInputElement).value).toBe("helper");
			await rename(wrapper, "  assistant  ");
			expect(settings.renameAgentEntry).toHaveBeenCalledWith(1, "assistant");
			expect(wrapper.find(tid("rename-agent-dialog")).exists()).toBe(false);
			expect(rows(wrapper)[1].attributes("data-agent")).toBe("assistant");
		});

		it.each([
			["", "Enter a name."],
			["a/b", "The name can't contain '/'."],
			["MAIN", 'An agent named "MAIN" already exists.'],
		])("rejects %j", async (value, message) => {
			const { wrapper, settings } = await setup([
				agent("main"),
				agent("helper"),
			]);
			await select(wrapper, 1, "rename");
			await rename(wrapper, value);
			expect(wrapper.get(tid("rename-agent-error")).text()).toBe(message);
			expect(settings.renameAgentEntry).not.toHaveBeenCalled();
		});

		it("closes without saving when the name is unchanged", async () => {
			const { wrapper, settings } = await setup([agent("main")]);
			await select(wrapper, 0, "rename");
			await rename(wrapper, "main");
			expect(settings.renameAgentEntry).not.toHaveBeenCalled();
			expect(wrapper.find(tid("rename-agent-dialog")).exists()).toBe(false);
		});

		it("shows a failed rename and stays busy until it settles", async () => {
			const { wrapper, settings } = await setup([agent("main")]);
			let reject: (e: unknown) => void = () => {};
			settings.renameAgentEntry.mockImplementationOnce(
				() =>
					new Promise((_, r) => {
						reject = r;
					}),
			);
			await select(wrapper, 0, "rename");
			await wrapper.get(tid("rename-agent-input")).setValue("other");
			await wrapper.get("form").trigger("submit");
			const confirm = wrapper.get(tid("rename-agent-confirm"));
			expect(confirm.text()).toBe("Renaming…");
			expect(confirm.attributes("disabled")).toBeDefined();
			// Dismissing while busy keeps the dialog open.
			await wrapper.get(tid("DialogClose-wrap")).trigger("click");
			expect(wrapper.find(tid("rename-agent-dialog")).exists()).toBe(true);
			reject(new Error("name in use"));
			await flushPromises();
			expect(wrapper.get(tid("rename-agent-error")).text()).toBe(
				"name in use",
			);
			expect(confirm.text()).toBe("Rename");
		});

		it("shows a non-Error failure as text", async () => {
			const { wrapper, settings } = await setup([agent("main")]);
			settings.renameAgentEntry.mockRejectedValueOnce("boom");
			await select(wrapper, 0, "rename");
			await rename(wrapper, "other");
			expect(wrapper.get(tid("rename-agent-error")).text()).toBe("boom");
		});

		it("cancels without saving", async () => {
			const { wrapper, settings } = await setup([agent("main")]);
			await select(wrapper, 0, "rename");
			await wrapper.get(tid("DialogClose-wrap")).trigger("click");
			expect(wrapper.find(tid("rename-agent-dialog")).exists()).toBe(false);
			expect(settings.renameAgentEntry).not.toHaveBeenCalled();
		});
	});

	describe("delete", () => {
		it("blocks deleting the last agent", async () => {
			const { wrapper } = await setup([agent("main")]);
			const item = rows(wrapper)[0].get(tid("settings-agent-delete"));
			expect(item.attributes("data-disabled")).toBe("");
			expect(item.element.parentElement?.getAttribute("title")).toBe(
				"The last agent can't be deleted. Add another agent first.",
			);
			await item.trigger("click");
			expect(wrapper.find(tid("delete-agent-dialog")).exists()).toBe(false);
		});

		it("lists what depends on the agent and deletes it with its data", async () => {
			tools.session_list = () => JSON.stringify([{}, {}, {}]);
			const { wrapper, settings } = await setup([
				agent("main"),
				agent("helper", {
					projects: [{}] as AgentEntry["projects"],
					tasks: [{}, {}] as AgentEntry["tasks"],
				}),
			]);
			expect(
				rows(wrapper)[1]
					.get(tid("settings-agent-delete"))
					.element.parentElement?.getAttribute("title"),
			).toBe("");
			await select(wrapper, 1, "delete");
			expect(callTool).toHaveBeenCalledWith("session_list", {
				agent: "helper",
			});
			const dialog = wrapper.get(tid("delete-agent-dialog"));
			expect(dialog.text()).toContain("Delete helper?");
			expect(wrapper.get(tid("delete-agent-dependents")).text()).toBe(
				"It still has 1 owned project, 2 scheduled tasks, 3 sessions, which stop working with it.",
			);
			await wrapper.get(tid("delete-agent-dialog-confirm")).trigger("click");
			await flushPromises();
			expect(settings.deleteAgentEntry).toHaveBeenCalledWith(1, true);
			expect(wrapper.find(tid("delete-agent-dialog")).exists()).toBe(false);
			expect(rows(wrapper)).toHaveLength(1);
		});

		it("keeps data when unchecked and pluralizes counts", async () => {
			tools.session_list = () => JSON.stringify([{}]);
			const { wrapper, settings } = await setup([
				agent("main"),
				agent("helper", {
					projects: [{}, {}] as AgentEntry["projects"],
					tasks: [{}] as AgentEntry["tasks"],
				}),
			]);
			await select(wrapper, 1, "delete");
			expect(wrapper.get(tid("delete-agent-dependents")).text()).toBe(
				"It still has 2 owned projects, 1 scheduled task, 1 session, which stop working with it.",
			);
			await wrapper.get(tid("delete-agent-data-checkbox")).setValue(false);
			await wrapper.get(tid("delete-agent-dialog-confirm")).trigger("click");
			await flushPromises();
			expect(settings.deleteAgentEntry).toHaveBeenCalledWith(1, false);
		});

		it("omits dependents when there are none or the session count fails", async () => {
			tools.session_list = () => "not json";
			const { wrapper } = await setup([agent("main"), agent("helper")]);
			await select(wrapper, 1, "delete");
			expect(wrapper.find(tid("delete-agent-dependents")).exists()).toBe(
				false,
			);
		});

		it("ignores a session count that is not a list", async () => {
			tools.session_list = () => JSON.stringify({ count: 4 });
			const { wrapper } = await setup([agent("main"), agent("helper")]);
			await select(wrapper, 1, "delete");
			expect(wrapper.find(tid("delete-agent-dependents")).exists()).toBe(
				false,
			);
		});

		it("does not count sessions for an unsaved agent", async () => {
			const { wrapper } = await setup([agent("main"), agent("")]);
			await select(wrapper, 1, "delete");
			expect(callTool).not.toHaveBeenCalledWith(
				"session_list",
				expect.anything(),
			);
			expect(wrapper.get(tid("delete-agent-dialog")).text()).toContain(
				"Delete this agent?",
			);
		});

		it("drops a session count that arrives after the dialog moved on", async () => {
			let resolve: (v: string) => void = () => {};
			tools.session_list = () =>
				new Promise<string>((r) => {
					resolve = r;
				});
			const { wrapper } = await setup([agent("main"), agent("helper")]);
			await select(wrapper, 1, "delete");
			await wrapper.get(tid("AlertDialogCancel-wrap")).trigger("click");
			expect(wrapper.find(tid("delete-agent-dialog")).exists()).toBe(false);
			resolve(JSON.stringify([{}]));
			await flushPromises();
			await select(wrapper, 0, "delete");
			expect(wrapper.find(tid("delete-agent-dependents")).exists()).toBe(
				false,
			);
		});
	});
});
