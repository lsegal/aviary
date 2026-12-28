// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive, type ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { useSidebarOrder } from "../../composables/useSidebarOrder";
import { sidebarSection } from "../../lib/sidebarOrder";
import type { AgentEntry } from "../../stores/settings";
import SettingsAgentProjects from "./SettingsAgentProjects.vue";

// ── External boundaries ────────────────────────────────────────────────────

type ToolHandler = (args: Record<string, unknown>) => unknown;
const tools: Record<string, ToolHandler> = {};
const callTool = vi.fn(async (name: string, args: Record<string, unknown>) => {
	const handler = tools[name];
	if (!handler) throw new Error(`unexpected tool ${name}`);
	const result = await handler(args);
	return typeof result === "string" ? result : JSON.stringify(result);
});
vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));

// The CLI providers, as useProviderStatus caches them.
const providers = vi.hoisted(() => ({
	clis: null as unknown,
	refresh: null as unknown,
}));
vi.mock("../../composables/useProviderAuth", async () => {
	const { ref: vref } = await import("vue");
	const clis = vref<unknown>(null);
	providers.clis = clis;
	providers.refresh = vi.fn(async () => {});
	return {
		useProviderStatus: () => ({
			clis,
			refresh: providers.refresh,
		}),
	};
});

// The saved config, as the settings store holds it.
const settings = vi.hoisted(() => ({
	store: null as unknown,
}));
vi.mock("../../stores/settings", async () => {
	const { reactive: vreactive } = await import("vue");
	const store = vreactive({
		config: null as { agents: { name: string; projects?: unknown }[] } | null,
		fetchConfig: vi.fn(async () => {}),
	});
	settings.store = store;
	return { useSettingsStore: () => store };
});

// radix-vue's switch becomes a plain checkbox-like button.
vi.mock("radix-vue", async () => {
	const { defineComponent: dc, h: hh } = await import("vue");
	return {
		SwitchRoot: dc({
			name: "SwitchRoot",
			inheritAttrs: false,
			props: { checked: Boolean },
			emits: ["update:checked"],
			setup(props, { slots, emit, attrs }) {
				return () =>
					hh(
						"button",
						{
							type: "button",
							role: "switch",
							"aria-checked": String(props.checked),
							"aria-label": attrs["aria-label"],
							onClick: () => emit("update:checked", !props.checked),
						},
						slots.default?.(),
					);
			},
		}),
		SwitchThumb: dc({ name: "SwitchThumb", setup: () => () => hh("span") }),
	};
});

// Child pickers are replaced with plain inputs that emit update:modelValue.
const stubs = vi.hoisted(() => ({
	select: (vue: typeof import("vue"), name: string) => {
		const { defineComponent, h } = vue;
		return defineComponent({
			name,
			inheritAttrs: false,
			props: {
				modelValue: { type: [String, Array], default: "" },
				options: { type: Array, default: () => [] },
				placeholder: { type: String, default: "" },
				multiple: Boolean,
				agent: { type: String, default: "" },
			},
			emits: ["update:modelValue"],
			setup(props, { attrs, emit }) {
				return () =>
					h("input", {
						"data-stub": name,
						"data-field": attrs["data-field"],
						"aria-label": attrs["aria-label"],
						"data-placeholder": props.placeholder,
						"data-options": JSON.stringify(props.options),
						"data-agent": props.agent,
						value: Array.isArray(props.modelValue)
							? props.modelValue.join(",")
							: props.modelValue,
						onChange: (e: Event) => {
							const v = (e.target as HTMLInputElement).value;
							emit(
								"update:modelValue",
								props.multiple
									? v
										? v.split(",")
										: null
									: v || (name === "ModelSelector" ? null : ""),
							);
						},
					});
			},
		});
	},
}));
vi.mock("../ModelSelector.vue", async () => ({
	default: stubs.select(await import("vue"), "ModelSelector"),
}));
vi.mock("../SessionSelect.vue", async () => ({
	default: stubs.select(await import("vue"), "SessionSelect"),
}));
vi.mock("../ui/select", async () => ({
	AppSelect: stubs.select(await import("vue"), "AppSelect"),
}));
vi.mock("../projects/DeleteProjectDialog.vue", async () => {
	const { defineComponent: dc, h: hh } = await import("vue");
	return {
		default: dc({
			name: "DeleteProjectDialog",
			props: { target: { type: String, default: "" } },
			emits: ["close", "deleted"],
			setup(props, { emit }) {
				return () =>
					props.target
						? hh("div", { "data-testid": "delete-dialog" }, [
								hh("span", props.target),
								hh(
									"button",
									{
										"data-testid": "delete-confirm",
										onClick: () => emit("deleted", props.target, []),
									},
									"Delete",
								),
								hh(
									"button",
									{
										"data-testid": "delete-cancel",
										onClick: () => emit("close"),
									},
									"Cancel",
								),
							])
						: null;
			},
		}),
	};
});

// ── Helpers ────────────────────────────────────────────────────────────────

type Config = {
	agents: AgentEntry[];
	models?: { defaults?: { model?: string; fallbacks?: string[] } };
	projects?: Record<string, unknown>;
};

function agentEntry(over: Partial<AgentEntry> = {}): AgentEntry {
	return {
		name: "bot",
		model: "claude/opus",
		fallbacks: ["codex/gpt-5"],
		channels: [],
		tasks: [],
		...over,
	};
}

let wrapper: VueWrapper | undefined;
let router: Router;

async function mountView(
	agent: AgentEntry,
	config: Config,
	query: Record<string, string> = {},
) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/settings", component: { render: () => null } },
			{ path: "/:rest(.*)*", component: { render: () => null } },
		],
	});
	await router.push({ path: "/settings", query });
	await router.isReady();
	const reactiveAgent = reactive(agent) as AgentEntry;
	const reactiveConfig = reactive({ ...config }) as Config;
	// The draft config holds this same agent, as the settings page does.
	reactiveConfig.agents = reactiveConfig.agents.map((a) =>
		a.name === agent.name ? reactiveAgent : a,
	);
	wrapper = mount(SettingsAgentProjects, {
		props: { agent: reactiveAgent, config: reactiveConfig as never },
		global: { plugins: [router] },
		attachTo: document.body,
	});
	await flushPromises();
	return { agent: reactiveAgent, config: reactiveConfig };
}

const store = () =>
	settings.store as {
		config: { agents: { name: string; projects?: unknown }[] } | null;
		fetchConfig: ReturnType<typeof vi.fn>;
	};
const clis = () => providers.clis as ReturnType<typeof ref<unknown>>;

function w() {
	if (!wrapper) throw new Error("not mounted");
	return wrapper;
}
const byTestId = (id: string) => w().find(`[data-testid="${id}"]`);
const field = (name: string) => w().find(`[data-field="${name}"]`);

async function setField(name: string, value: string) {
	const el = field(name);
	(el.element as HTMLInputElement).value = value;
	await el.trigger("change");
	await flushPromises();
}

async function typeTarget(value: string) {
	await field("new_project").setValue(value);
	await vi.advanceTimersByTimeAsync(500);
	await flushPromises();
}

beforeEach(() => {
	vi.useFakeTimers();
	localStorage.clear();
	for (const k of Object.keys(tools)) delete tools[k];
	callTool.mockClear();
	clis().value = [
		{
			name: "claude",
			installed: true,
			auth: "signed in",
			models: ["claude/opus", "claude/sonnet"],
		},
		{
			name: "codex",
			installed: true,
			auth: "signed in",
			models: ["codex/gpt-5"],
		},
		{
			name: "gemini",
			installed: false,
			auth: "signed out",
			models: ["gemini/pro"],
		},
	];
	(providers.refresh as ReturnType<typeof vi.fn>).mockClear();
	store().config = null;
	store().fetchConfig.mockClear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
});

// ── Tests ──────────────────────────────────────────────────────────────────

describe("SettingsAgentProjects", () => {
	it("explains an agent with no projects and no model", async () => {
		clis().value = null;
		await mountView(agentEntry({ name: "", model: "", fallbacks: [] }), {
			agents: [],
		});
		expect(providers.refresh).toHaveBeenCalled();
		expect(w().text()).toContain("This agent owns no projects yet.");
		expect(byTestId("agent-problem").text()).toContain(
			"This agent has no model a job can run on.",
		);
		expect(byTestId("project-scope-panel").exists()).toBe(false);
		expect(byTestId("agent-project-yaml").text()).toContain(
			"# Every setting is a default",
		);
	});

	it("lists projects, marks unsaved ones and switches the selected project", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one" }, { target: "acme/two" }],
		});
		store().config = {
			agents: [{ name: "bot", projects: [{ target: "acme/one" }] }],
		};
		await mountView(agent, { agents: [agent] });
		expect(providers.refresh).not.toHaveBeenCalled();

		const rows = w().findAll('[data-testid="agent-project"]');
		expect(rows.map((r) => r.attributes("data-target"))).toEqual([
			"acme/one",
			"acme/two",
		]);
		expect(rows[0].find("button").attributes("aria-pressed")).toBe("true");
		expect(w().find('[aria-label="Delete acme/one"]').exists()).toBe(true);
		expect(w().find('[aria-label="Remove acme/two"]').exists()).toBe(true);
		expect(byTestId("agent-board-link").attributes("href")).toBe(
			"/agents/bot/projects",
		);

		await rows[1].find("button").trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.query.project).toBe("acme/two");
		expect(byTestId("project-scope-panel").attributes("data-target")).toBe(
			"acme/two",
		);
		expect(byTestId("project-scope-line").text()).toContain(
			"Changes on this tab apply to acme/two only.",
		);
	});

	it("selects the ?project= target and follows the list when it goes away", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one" }, { target: "acme/two" }],
		});
		await mountView(agent, { agents: [agent] }, { project: " acme/two " });
		expect(byTestId("project-scope-panel").attributes("data-target")).toBe(
			"acme/two",
		);

		// Removing an unsaved project drops it from the draft and moves on.
		await w().find('[aria-label="Remove acme/two"]').trigger("click");
		await flushPromises();
		expect(agent.projects).toEqual([{ target: "acme/one" }]);
		expect(byTestId("project-scope-panel").attributes("data-target")).toBe(
			"acme/one",
		);

		await w().find('[aria-label="Remove acme/one"]').trigger("click");
		await flushPromises();
		expect(agent.projects).toBeUndefined();
		expect(byTestId("project-scope-panel").exists()).toBe(false);
	});

	it("deletes a saved project through the confirmation dialog", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one" }, { target: "acme/two" }],
		});
		store().config = {
			agents: [
				{
					name: "bot",
					projects: [{ target: "acme/one" }, { target: "acme/two" }],
				},
			],
		};
		await mountView(agent, { agents: [agent] });

		await w().find('[aria-label="Delete acme/one"]').trigger("click");
		expect(byTestId("delete-dialog").text()).toContain("acme/one");
		await byTestId("delete-cancel").trigger("click");
		expect(byTestId("delete-dialog").exists()).toBe(false);

		await w().find('[aria-label="Delete acme/two"]').trigger("click");
		await byTestId("delete-confirm").trigger("click");
		await flushPromises();
		expect(byTestId("delete-dialog").exists()).toBe(false);
		expect(agent.projects).toEqual([{ target: "acme/one" }]);
		expect(store().fetchConfig).toHaveBeenCalledTimes(1);
	});

	it("focuses the add input when opened with ?new", async () => {
		const agent = agentEntry();
		await mountView(agent, { agents: [agent] }, { new: "" });
		expect(document.activeElement).toBe(field("new_project").element);
	});

	it("checks a new target and adds it once the check passes", async () => {
		tools.project_check = (args) => ({
			target: String(args.target).replace("https://github.com/", ""),
			kind: "repo",
			ok: true,
			checks: [{ name: "repo", status: "ok", message: "fine" }],
		});
		const agent = agentEntry();
		await mountView(agent, { agents: [agent] });

		const add = () => w().find('button[type="submit"]');
		expect(add().attributes("disabled")).toBeDefined();
		expect(byTestId("new-project-check").exists()).toBe(false);

		await field("new_project").setValue("https://github.com/acme/new");
		expect(byTestId("new-project-check").text()).toBe("Checking…");
		await vi.advanceTimersByTimeAsync(500);
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith("project_check", {
			target: "https://github.com/acme/new",
			agent: "bot",
			models: ["claude/opus", "codex/gpt-5"],
		});
		expect(byTestId("new-project-check").text()).toBe("Ready to go.");
		expect(add().attributes("disabled")).toBeUndefined();

		await w().find("form").trigger("submit");
		await flushPromises();
		expect(agent.projects).toEqual([{ target: "acme/new" }]);
		expect((field("new_project").element as HTMLInputElement).value).toBe("");
		expect(byTestId("project-scope-panel").attributes("data-target")).toBe(
			"acme/new",
		);
		expect(byTestId("agent-project-yaml").text()).toContain("acme/new");
	});

	it("explains why a target can't be added", async () => {
		let reply: unknown = {
			target: "acme/one",
			ok: false,
			checks: [
				{ name: "a", status: "warn", message: "No issues yet." },
				{ name: "b", status: "fail", message: "No access." },
				{ name: "c", status: "info", message: "ignored" },
			],
		};
		tools.project_check = () => {
			if (reply instanceof Error) throw reply;
			return reply;
		};
		const other = agentEntry({
			name: "other",
			projects: [{ target: "acme/theirs" }],
		});
		const agent = agentEntry({ projects: [{ target: "acme/mine" }] });
		await mountView(agent, { agents: [agent, other] });
		const note = () => byTestId("new-project-check");
		const add = () => w().find('button[type="submit"]');

		await typeTarget("acme/one");
		expect(note().text()).toBe("No issues yet. No access.");
		expect(note().classes()).toContain("text-amber-700");

		reply = new Error("not found");
		await typeTarget("acme/two");
		expect(note().text()).toBe("Can't watch this: not found");
		expect(add().attributes("disabled")).toBeDefined();

		reply = { target: "acme/theirs", ok: true, checks: [] };
		await typeTarget("acme/theirs");
		expect(note().text()).toBe(
			"acme/theirs already belongs to agent other. A project has exactly one agent.",
		);
		expect(add().attributes("disabled")).toBeDefined();

		reply = { target: "acme/mine", ok: true, checks: [] };
		await typeTarget("acme/mine");
		expect(note().text()).toBe("bot already owns acme/mine.");
		await w().find("form").trigger("submit");
		expect(agent.projects).toEqual([{ target: "acme/mine" }]);
	});

	it("lists a project handed over with ?add once the Add form's check passes", async () => {
		tools.project_check = (args) => ({
			target: String(args.target).replace("https://github.com/", ""),
			kind: "repo",
			ok: true,
			checks: [],
		});
		const agent = agentEntry();
		await mountView(
			agent,
			{ agents: [agent] },
			{ add: "https://github.com/acme/handed" },
		);
		expect(agent.projects).toBeUndefined();
		expect(byTestId("new-project-check").text()).toBe("Checking…");
		await vi.advanceTimersByTimeAsync(500);
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith(
			"project_check",
			expect.objectContaining({ target: "https://github.com/acme/handed" }),
		);
		expect(agent.projects).toEqual([{ target: "acme/handed" }]);
		expect(byTestId("project-scope-panel").attributes("data-target")).toBe(
			"acme/handed",
		);
		expect((field("new_project").element as HTMLInputElement).value).toBe("");
	});

	it("explains why a target handed over with ?add is not listed", async () => {
		tools.project_check = (args) => {
			const target = String(args.target);
			if (target.includes(" "))
				throw new Error(
					"target must be OWNER/REPO or a GitHub repository/project URL",
				);
			return {
				target: target.replace("https://github.com/", ""),
				kind: "repo",
				ok: true,
				checks: [],
			};
		};
		const handOver = async (
			add: string,
			agent: AgentEntry,
			agents: AgentEntry[],
		) => {
			wrapper?.unmount();
			await mountView(agent, { agents }, { add });
			await vi.advanceTimersByTimeAsync(500);
			await flushPromises();
			return byTestId("new-project-check").text();
		};

		let agent = agentEntry();
		expect(await handOver("not a valid target!!", agent, [agent])).toBe(
			"Can't watch this: target must be OWNER/REPO or a GitHub repository/project URL",
		);
		expect(agent.projects).toBeUndefined();
		expect((field("new_project").element as HTMLInputElement).value).toBe(
			"not a valid target!!",
		);

		for (const spelling of ["https://github.com/acme/one", "ACME/ONE/"]) {
			agent = agentEntry({ projects: [{ target: "acme/one" }] });
			expect(await handOver(spelling, agent, [agent])).toBe(
				`bot already owns ${spelling.replace("https://github.com/", "")}.`,
			);
			expect(agent.projects).toEqual([{ target: "acme/one" }]);
		}

		const other = agentEntry({
			name: "other",
			projects: [{ target: "acme/taken" }],
		});
		agent = agentEntry();
		expect(await handOver("ACME/Taken/", agent, [agent, other])).toBe(
			"ACME/Taken/ already belongs to agent other. A project has exactly one agent.",
		);
		expect(agent.projects).toBeUndefined();
	});

	it("shows the agent's job models and overrides them per project", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, { agents: [agent] });

		expect(byTestId("job-models-source").text()).toContain("bot's model");
		const specs = w()
			.findAll('[data-testid="job-models"] li')
			.map((li) => li.attributes("data-spec"));
		expect(specs).toEqual(["claude/opus", "codex/gpt-5"]);
		expect(byTestId("project-models-source").text()).toContain(
			"Inherited from bot: claude/opus",
		);
		expect(
			JSON.parse(field("project_model").attributes("data-options") ?? ""),
		).toEqual(["claude/opus", "claude/sonnet", "codex/gpt-5"]);
		expect(field("project_model").attributes("data-placeholder")).toBe(
			"claude/opus",
		);
		expect(field("project_fallbacks").attributes("data-placeholder")).toBe(
			"Pick a model first",
		);

		await byTestId("project-models-override").trigger("click");
		expect(agent.projects?.[0]).toMatchObject({
			target: "acme/one",
			model: "claude/opus",
			fallbacks: ["codex/gpt-5"],
		});
		expect(byTestId("project-models-scope").attributes("data-overridden")).toBe(
			"true",
		);
		expect(byTestId("job-models-source").text()).toContain(
			"acme/one's own model in place of bot's",
		);

		await setField("project_model", "claude/sonnet");
		expect(agent.projects?.[0].model).toBe("claude/sonnet");
		await setField("project_fallbacks", "claude/opus");
		expect(agent.projects?.[0].fallbacks).toEqual(["claude/opus"]);
		await setField("project_fallbacks", "");
		expect(agent.projects?.[0].fallbacks).toBeUndefined();
		expect(field("project_fallbacks").attributes("data-placeholder")).toBe(
			"Add fallbacks…",
		);

		await byTestId("project-models-reset").trigger("click");
		expect(agent.projects).toEqual([{ target: "acme/one" }]);
		await setField("project_model", "");
		expect(agent.projects).toEqual([{ target: "acme/one" }]);
	});

	it("follows the shared job model and names it as the inherited source", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, {
			agents: [agent],
			projects: {
				model: "codex/gpt-5",
				unblock_agent: "claude",
				unblock_model: "sonnet",
			},
		});
		expect(byTestId("job-models-source").text()).toContain(
			"The shared job model (project override) in place of bot's",
		);
		expect(byTestId("project-models-source").text()).toContain(
			"Inherited from the shared job model: codex/gpt-5",
		);
		expect(byTestId("project-unblock-models-source").text()).toContain(
			"Inherited from the shared unblock setting: claude/sonnet",
		);
	});

	it("overrides and resets the merge, discuss and unblock models", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, { agents: [agent] });

		expect(byTestId("project-merge-models-source").text()).toContain(
			"Inherited from bot: claude/opus",
		);
		expect(byTestId("project-unblock-models-source").text()).toContain(
			"Inherited from the coding agent",
		);
		expect(field("project_unblock_model").attributes("data-placeholder")).toBe(
			"The coding agent",
		);
		expect(field("project_unblock_fallbacks").exists()).toBe(false);
		expect(byTestId("project-unblock-models-override").exists()).toBe(false);

		await byTestId("project-merge-models-override").trigger("click");
		expect(agent.projects?.[0].merge_model).toBe("claude/opus");
		expect(byTestId("project-merge-models-source").text()).toContain(
			"Overridden for these jobs.",
		);
		await setField("project_merge_fallbacks", "codex/gpt-5");
		expect(agent.projects?.[0].merge_fallbacks).toEqual(["codex/gpt-5"]);
		await setField("project_merge_fallbacks", "");
		await byTestId("project-merge-models-reset").trigger("click");
		expect(agent.projects?.[0].merge_model).toBeUndefined();

		await setField("project_discuss_model", "codex/gpt-5");
		expect(agent.projects?.[0].discuss_model).toBe("codex/gpt-5");
		await setField("project_unblock_model", "claude/sonnet");
		expect(agent.projects?.[0].unblock_model).toBe("claude/sonnet");
		await setField("project_unblock_model", "");
		expect(agent.projects?.[0].unblock_model).toBeUndefined();

		// With the project's own job model, the kinds inherit that instead.
		await setField("project_model", "claude/sonnet");
		expect(byTestId("project-discuss-models-source").text()).toContain(
			"Overridden for these jobs.",
		);
		expect(byTestId("project-merge-models-source").text()).toContain(
			"Inherited from this project's model: claude/sonnet",
		);
	});

	it("overrides the issue discovery mode and resets it", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, { agents: [agent] });
		const source = () => byTestId("project-mode-source");
		expect(source().text()).toContain(
			"Follows the shared setting: Watch issues",
		);

		await w()
			.find('[data-testid="project-mode-option-manual"] input')
			.trigger("change");
		expect(agent.projects?.[0].mode).toBe("manual");
		expect(source().text()).toContain(
			"Set for this project (shared: Watch issues)",
		);

		await byTestId("project-mode-reset").trigger("click");
		expect(agent.projects?.[0].mode).toBeUndefined();
		expect(source().text()).toContain("Follows the shared setting");

		await w()
			.find('[data-testid="project-mode-option-watch"] input')
			.trigger("change");
		expect(agent.projects?.[0].mode).toBeUndefined();
	});

	it("labels an unknown shared mode by its value", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one", mode: "watch" }],
		});
		await mountView(agent, { agents: [agent], projects: { mode: "manual" } });
		expect(byTestId("project-mode-source").text()).toContain(
			"Set for this project (shared: Manual: only what I queue)",
		);
	});

	it("overrides the finished jobs TTL and resets it", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, {
			agents: [agent],
			projects: { finished_ttl: "48h" },
		});
		const source = () => byTestId("project-finished-ttl-source");
		expect(source().text()).toContain("Inherited from the global setting: 48h");

		await byTestId("project-finished-ttl-override").trigger("click");
		expect(agent.projects?.[0].finished_ttl).toBe("48h");
		expect(source().text()).toContain(
			"Overridden for this project: 48h (global: 48h)",
		);

		await setField("finished_ttl", "2w");
		expect(agent.projects?.[0].finished_ttl).toBe("2w");

		await byTestId("project-finished-ttl-reset").trigger("click");
		expect(agent.projects?.[0].finished_ttl).toBeUndefined();
	});

	it("sets the project's max running jobs and resets it (#2696)", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, { agents: [agent], projects: { concurrency: 6 } });
		const source = () => byTestId("project-concurrency-source");
		expect(source().text()).toContain("Uses the shared limit: 6");
		expect(field("project_concurrency").attributes("placeholder")).toBe(
			"Inherit (shared: 6)",
		);
		expect(byTestId("agent-project-concurrency").text()).toContain(
			"Fix, merge, discuss and scheduled-task runs all count.",
		);

		await setField("project_concurrency", "2");
		expect(agent.projects?.[0].concurrency).toBe(2);
		expect(source().text()).toContain(
			"Limited for this project: 2 (shared: 6)",
		);

		for (const bad of ["0", "1.5", "-3"]) {
			await setField("project_concurrency", bad);
			expect(byTestId("project-concurrency-error").text()).toContain(
				"whole number of at least 1",
			);
			expect(agent.projects?.[0].concurrency).toBe(2);
		}

		await setField("project_concurrency", "");
		expect(agent.projects?.[0].concurrency).toBeUndefined();
		expect(byTestId("project-concurrency-error").exists()).toBe(false);

		await setField("project_concurrency", "3");
		await byTestId("project-concurrency-reset").trigger("click");
		expect(agent.projects?.[0].concurrency).toBeUndefined();
		expect(source().text()).toContain("Uses the shared limit: 6");
	});

	it("sets the project's reserved slots within the limits (#2698)", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one" }, { target: "acme/two", reserve: 2 }],
		});
		const other = agentEntry({
			name: "other",
			projects: [{ target: "acme/three", reserve: 1 }],
		});
		await mountView(agent, {
			agents: [agent, other],
			projects: { concurrency: 4 },
		});
		expect(field("project_reserve").attributes("placeholder")).toBe("None");
		expect(byTestId("agent-project-concurrency").text()).toContain(
			"3 reserved by other projects",
		);

		await setField("project_reserve", "2");
		expect(byTestId("project-reserve-error").text()).toContain(
			"Projects would reserve 5 slots in total, above the shared Concurrency of 4.",
		);
		expect(agent.projects?.[0].reserve).toBeUndefined();

		await setField("project_reserve", "1");
		expect(agent.projects?.[0].reserve).toBe(1);
		expect(byTestId("project-reserve-error").exists()).toBe(false);

		await setField("project_reserve", "0");
		expect(byTestId("project-reserve-error").text()).toContain(
			"whole number of at least 1",
		);
		expect(agent.projects?.[0].reserve).toBe(1);

		await setField("project_reserve", "");
		expect(agent.projects?.[0].reserve).toBeUndefined();
	});

	it("keeps reserved slots within the project's max running jobs (#2698)", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one", concurrency: 1 }],
		});
		await mountView(agent, { agents: [agent], projects: { concurrency: 6 } });
		await setField("project_reserve", "2");
		expect(byTestId("project-reserve-error").text()).toContain(
			"at most this project's Max running jobs (1)",
		);
		expect(agent.projects?.[0].reserve).toBeUndefined();
	});

	it("keeps max running jobs at or above the reserved slots in either order (#3574)", async () => {
		const agent = agentEntry({ projects: [{ target: "acme/one" }] });
		await mountView(agent, { agents: [agent], projects: { concurrency: 4 } });

		// Reserve first, then lower Max running jobs below it.
		await setField("project_reserve", "3");
		expect(agent.projects?.[0].reserve).toBe(3);
		await setField("project_concurrency", "2");
		expect(byTestId("project-concurrency-error").text()).toContain(
			"at least this project's Reserved slots (3)",
		);
		expect(agent.projects?.[0].concurrency).toBeUndefined();
		await setField("project_concurrency", "3");
		expect(byTestId("project-concurrency-error").exists()).toBe(false);
		expect(agent.projects?.[0].concurrency).toBe(3);

		// Max running jobs first, then a reserve above it.
		await setField("project_reserve", "");
		await setField("project_concurrency", "2");
		expect(agent.projects?.[0].concurrency).toBe(2);
		await setField("project_reserve", "3");
		expect(byTestId("project-reserve-error").text()).toContain(
			"at most this project's Max running jobs (2)",
		);
		expect(agent.projects?.[0].reserve).toBeUndefined();
	});

	it("edits job reports and saves them only while valid", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one" }],
			channels: [
				{ type: "slack", id: "C1", name: "alerts" } as never,
				{ type: "", id: "" } as never,
			],
		});
		const helper = agentEntry({ name: "helper", channels: [] });
		await mountView(agent, { agents: [agent, helper] });
		const toggle = () => w().find('[aria-label="Send job reports"]');
		expect(toggle().attributes("aria-checked")).toBe("false");
		expect(field("reports_agent").exists()).toBe(false);

		await toggle().trigger("click");
		await flushPromises();
		expect(field("reports_agent").element).toHaveProperty("value", "bot");
		expect(
			JSON.parse(field("reports_agent").attributes("data-options") ?? ""),
		).toEqual([
			{ value: "bot", label: "bot" },
			{ value: "helper", label: "helper" },
		]);
		expect(w().findAll('[data-testid="report-target"]')).toHaveLength(1);
		expect(byTestId("reports-error").text()).toContain(
			"Reports need at least one target.",
		);
		expect(agent.projects?.[0].reports).toBeUndefined();

		const channel = () => w().find('[aria-label="Target 1 channel"]');
		expect(JSON.parse(channel().attributes("data-options") ?? "")).toEqual([
			{ value: "session", label: "Session" },
			{ value: "channel:alerts", label: "Channel: alerts" },
		]);

		// A session row with no session stays as "session:" and isn't saved.
		await channel().setValue("session");
		await channel().trigger("change");
		await flushPromises();
		const session = w().find('[aria-label="Target 1 session"]');
		expect(session.attributes("data-agent")).toBe("bot");
		expect(agent.projects?.[0].reports).toBeUndefined();
		(session.element as HTMLInputElement).value = "main";
		await session.trigger("change");
		await flushPromises();
		expect(agent.projects?.[0].reports).toEqual({
			agent: "bot",
			targets: ["session:main"],
		});

		// A second target on a channel.
		await w()
			.findAll("button")
			.find((b) => b.text() === "Add a target")
			?.trigger("click");
		await flushPromises();
		const second = w().find('[aria-label="Target 2 channel"]');
		(second.element as HTMLInputElement).value = "channel:alerts";
		await second.trigger("change");
		await flushPromises();
		expect(agent.projects?.[0].reports).toMatchObject({
			targets: ["session:main", "channel:alerts"],
		});

		// An unknown saved target value is kept as a choice.
		(second.element as HTMLInputElement).value = "";
		await second.trigger("change");
		await flushPromises();
		expect(byTestId("reports-error").exists()).toBe(false);
		await w().find('[aria-label="Remove target 2"]').trigger("click");
		await flushPromises();
		expect(w().findAll('[data-testid="report-target"]')).toHaveLength(1);

		// Events: unchecking one saves a filter, unchecking all is an error.
		await field("report_failed").trigger("change");
		await flushPromises();
		expect(agent.projects?.[0].reports).toMatchObject({
			events: ["merged", "waiting"],
		});
		await field("report_failed").trigger("change");
		await flushPromises();
		expect(agent.projects?.[0].reports).not.toHaveProperty("events");
		for (const e of ["merged", "failed", "waiting"]) {
			await field(`report_${e}`).trigger("change");
		}
		await flushPromises();
		expect(byTestId("reports-error").text()).toContain(
			"Choose at least one event to report.",
		);

		// Switching agents to one without channels.
		for (const e of ["merged", "failed", "waiting"]) {
			await field(`report_${e}`).trigger("change");
		}
		await setField("reports_agent", "helper");
		expect(agent.projects?.[0].reports).toMatchObject({ agent: "helper" });
		expect(JSON.parse(channel().attributes("data-options") ?? "")).toEqual([
			{ value: "session", label: "Session" },
		]);

		// Turning reports off drops them from the section.
		await toggle().trigger("click");
		await flushPromises();
		expect(agent.projects?.[0].reports).toBeUndefined();
	});

	it("keeps a saved reports agent that is no longer configured selectable", async () => {
		const agent = agentEntry({
			projects: [
				{
					target: "acme/one",
					reports: {
						agent: "gone",
						targets: ["channel:old"],
						events: ["failed"],
					},
				},
				{ target: "acme/two" },
			],
		});
		await mountView(agent, { agents: [agent] });
		expect(
			JSON.parse(field("reports_agent").attributes("data-options") ?? ""),
		).toEqual([
			{ value: "bot", label: "bot" },
			{ value: "gone", label: "gone" },
		]);
		expect(byTestId("reports-error").text()).toContain(
			'Reports agent "gone" is not configured.',
		);
		expect(
			JSON.parse(
				w()
					.find('[aria-label="Target 1 channel"]')
					.attributes("data-options") ?? "",
			),
		).toContainEqual({ value: "channel:old", label: "channel:old" });
		expect((field("report_failed").element as HTMLInputElement).checked).toBe(
			true,
		);
		expect((field("report_merged").element as HTMLInputElement).checked).toBe(
			false,
		);

		// The reports form follows the selected project.
		await w()
			.findAll('[data-testid="agent-project"] button')[2]
			.trigger("click");
		await flushPromises();
		expect(field("reports_agent").exists()).toBe(false);
	});

	it("notes models that run on the agent itself", async () => {
		const agent = agentEntry({
			model: "aviary/local",
			fallbacks: [],
			projects: [{ target: "acme/one" }],
		});
		await mountView(agent, { agents: [agent] });
		expect(w().find('[data-testid="job-models"] li').text()).toContain(
			"runs on the agent itself",
		);
	});

	it("orders the project tabs as the sidebar does (#2102)", async () => {
		const { order } = useSidebarOrder();
		const saved = order.value;
		order.value = {
			...saved,
			[sidebarSection("projects", "bot")]: ["acme/two", "acme/one"],
		};
		try {
			const agent = agentEntry({
				projects: [{ target: "acme/one" }, { target: "acme/two" }],
			});
			await mountView(agent, { agents: [agent] });
			const rows = w().findAll('[data-testid="agent-project"]');
			expect(rows.map((r) => r.attributes("data-target"))).toEqual([
				"acme/two",
				"acme/one",
			]);
			expect(byTestId("project-scope-panel").attributes("data-target")).toBe(
				"acme/two",
			);
		} finally {
			order.value = saved;
		}
	});

	it("balances the selected project's models and resets to round robin (#2718)", async () => {
		const agent = agentEntry({
			projects: [{ target: "acme/one" }, { target: "acme/two" }],
		});
		await mountView(agent, { agents: [agent] });
		expect(byTestId("model-balance").exists()).toBe(false);

		await setField("project_model", "claude/opus,codex/gpt-5");
		const balance = () =>
			byTestId("model-balance").find('[aria-label="Model balance"]');
		expect(balance().attributes("value")).toBe("round_robin");

		(balance().element as HTMLInputElement).value = "random";
		await balance().trigger("change");
		await flushPromises();
		expect(agent.projects?.[0].model_balance).toBe("random");
		expect(agent.projects?.[1]).toEqual({ target: "acme/two" });
		expect(balance().attributes("value")).toBe("random");

		(balance().element as HTMLInputElement).value = "round_robin";
		await balance().trigger("change");
		await flushPromises();
		expect(agent.projects?.[0]).not.toHaveProperty("model_balance");
		expect(agent.projects?.[1]).toEqual({ target: "acme/two" });
		expect(balance().attributes("value")).toBe("round_robin");
	});
});
