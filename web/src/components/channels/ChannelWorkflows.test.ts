// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AgentChannel, AgentTask, AppConfig } from "../../stores/settings";
import { AppSelectStub } from "../../test/uiStubs";
import ChannelWorkflows from "./ChannelWorkflows.vue";

type Tool = (args: Record<string, unknown>) => unknown;

const tools: Record<string, Tool> = {};
const callTool = vi.fn(
	async (name: string, args: Record<string, unknown>): Promise<string> => {
		const handler = tools[name];
		if (!handler) return "";
		const out = await handler(args);
		return typeof out === "string" ? out : JSON.stringify(out);
	},
);
const show = vi.fn();
const pause = {
	isPending: vi.fn(() => false),
	setTaskEnabled: vi.fn(),
};
const settings = reactive({
	config: null as AppConfig | null,
	fetchConfig: vi.fn(async () => {}),
	renameTask: vi.fn(async () => {}),
});

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));
vi.mock("../../composables/useToasts", () => ({
	useToasts: () => ({ show }),
}));
vi.mock("../../composables/useTaskPause", () => ({
	useTaskPause: () => pause,
}));
vi.mock("../../stores/settings", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../stores/settings")>()),
	useSettingsStore: () => settings,
}));

// Stubs that render the props the component passes and let tests drive them.
const TaskEnabledSwitch = defineComponent({
	props: ["task", "enabled", "busy"],
	emits: ["update"],
	setup:
		(p, { emit }) =>
		() =>
			h("button", {
				type: "button",
				"data-testid": `switch-${p.task}`,
				"data-enabled": String(p.enabled),
				"data-busy": String(p.busy),
				onClick: () => emit("update", !p.enabled),
			}),
});
const AppCombobox = defineComponent({
	props: ["modelValue", "options"],
	emits: ["update:modelValue"],
	setup:
		(p, { emit }) =>
		() =>
			h(
				"div",
				{ "data-testid": "entry-combobox", "data-value": p.modelValue },
				[
					...(p.options as { value: string; label: string }[]).map((o) =>
						h(
							"button",
							{
								type: "button",
								class: "entry-option",
								"data-value": o.value,
								onClick: () => emit("update:modelValue", o.value),
							},
							o.label,
						),
					),
				],
			),
});
const SessionSelect = defineComponent({
	props: ["modelValue", "agent"],
	emits: ["update:modelValue"],
	setup:
		(p, { emit }) =>
		() =>
			h("input", {
				"data-testid": "session-select",
				value: p.modelValue,
				onInput: (e: Event) =>
					emit("update:modelValue", (e.target as HTMLInputElement).value),
			}),
});
const CodeLoopJobSelect = defineComponent({
	props: ["modelValue"],
	emits: ["update:modelValue"],
	setup:
		(p, { emit }) =>
		() =>
			h("input", {
				"data-testid": "job-select",
				value: p.modelValue,
				onInput: (e: Event) =>
					emit("update:modelValue", (e.target as HTMLInputElement).value),
			}),
});
const TaskPromptSection = defineComponent({
	props: [
		"prompt",
		"precompile",
		"model",
		"type",
		"target",
		"precompileHelp",
		"savedTask",
	],
	emits: ["update:prompt", "update:precompile", "update:model"],
	setup:
		(p, { emit, slots }) =>
		() =>
			h(
				"div",
				{
					"data-testid": "prompt-section",
					"data-target": p.target,
					"data-type": p.type,
					"data-precompile": String(p.precompile),
					"data-help": p.precompileHelp,
					"data-saved": (p.savedTask as AgentTask | undefined)?.name ?? "",
				},
				[
					h("textarea", {
						"data-testid": "workflow-content",
						value: p.prompt,
						onInput: (e: Event) =>
							emit("update:prompt", (e.target as HTMLTextAreaElement).value),
					}),
					h("button", {
						type: "button",
						"data-testid": "toggle-precompile",
						onClick: () => emit("update:precompile", !p.precompile),
					}),
					h("p", { "data-testid": "prompt-hint" }, slots.hint?.()),
				],
			),
});
const CompiledStatusChip = defineComponent({
	props: ["task", "attempts"],
	setup: (p) => () =>
		h("span", {
			"data-testid": "compiled-chip",
			"data-attempts": (p.attempts as { id: string }[] | undefined)
				?.map((a) => a.id)
				.join(","),
		}),
});
const PausedChip = defineComponent({
	setup: () => () => h("span", { "data-testid": "paused-chip" }),
});
const WorkflowDeleteDialog = defineComponent({
	props: ["agent", "workflow"],
	emits: ["close", "deleted"],
	setup:
		(p, { emit }) =>
		() =>
			h(
				"div",
				{ "data-testid": "delete-dialog", "data-workflow": p.workflow },
				[
					h("button", {
						type: "button",
						"data-testid": "dialog-close",
						onClick: () => emit("close"),
					}),
					h("button", {
						type: "button",
						"data-testid": "dialog-deleted",
						onClick: () => emit("deleted", p.workflow),
					}),
				],
			),
});

const channel: AgentChannel = {
	type: "slack",
	name: "Crashes",
	id: "C123",
} as AgentChannel;

function task(over: Partial<AgentTask>): AgentTask {
	return {
		name: "t",
		trigger: "message",
		channel: "crashes",
		prompt: "do it",
		...over,
	} as AgentTask;
}

function config(
	tasks: AgentTask[],
	over: Partial<AppConfig> = {},
	channels: AgentChannel[] = [
		channel,
		{ type: "signal", name: "Ops" } as AgentChannel,
	],
): AppConfig {
	return {
		agents: [
			{ name: "bot", tasks, channels },
			{ name: "other", tasks: [task({ name: "elsewhere" })], channels: [] },
		],
		...over,
	} as unknown as AppConfig;
}

let wrapper: VueWrapper | undefined;
let router: Router;

async function mountWorkflows(query: Record<string, string> = {}) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/", component: { render: () => null } },
			{ path: "/agents/:agent/tasks/:task", component: { render: () => null } },
		],
	});
	await router.push({ path: "/", query });
	await router.isReady();
	wrapper = mount(ChannelWorkflows, {
		props: { agent: "bot", channel },
		global: {
			plugins: [router],
			stubs: {
				TaskEnabledSwitch,
				AppSelect: AppSelectStub,
				AppCombobox,
				SessionSelect,
				CodeLoopJobSelect,
				TaskPromptSection,
				CompiledStatusChip,
				PausedChip,
				WorkflowDeleteDialog,
			},
		},
	});
	await flushPromises();
	return wrapper;
}

const rows = (w: VueWrapper) => w.findAll('[data-testid="workflow-row"]');
const select = (w: VueWrapper, label: string) =>
	w.find(`select[aria-label="${label}"]`);
const lastCall = (name: string) =>
	callTool.mock.calls.filter(([n]) => n === name).at(-1)?.[1];

beforeEach(() => {
	vi.useFakeTimers({ shouldAdvanceTime: true });
	for (const k of Object.keys(tools)) delete tools[k];
	tools.workflow_entries = () => [];
	tools.workflow_preview = () => [];
	callTool.mockClear();
	show.mockReset();
	pause.isPending.mockReset().mockReturnValue(false);
	pause.setTaskEnabled.mockReset();
	settings.config = null;
	settings.fetchConfig.mockReset().mockResolvedValue(undefined);
	settings.renameTask.mockReset().mockResolvedValue(undefined);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
});

describe("ChannelWorkflows list", () => {
	it("passes a compiling workflow's attempts to its chip, so a failed compile shows (#3307)", async () => {
		tools.task_compile_query = () => [
			{
				id: "c1",
				task_name: "alpha",
				status: "failed",
				prompt: "do it",
				created_at: "2026-12-24T10:00:00Z",
			},
		];
		settings.config = config([
			task({ name: "alpha", precompile: true }),
			task({ name: "beta" }),
		]);
		const w = await mountWorkflows();
		expect(lastCall("task_compile_query")).toEqual({ agent: "bot" });
		const chips = w.findAll('[data-testid="compiled-chip"]');
		expect(chips[0].attributes("data-attempts")).toBe("c1");
		expect(chips[1].attributes("data-attempts")).toBeUndefined();
	});

	it("shows the empty state without a config", async () => {
		const w = await mountWorkflows();
		expect(w.find('[data-testid="workflows-empty"]').exists()).toBe(true);
		expect(rows(w)).toHaveLength(0);
	});

	it("lists only this channel's workflows, sorted, with descriptions", async () => {
		settings.config = config([
			task({ name: "zeta", channel: "C123", target: "silent" }),
			task({
				name: "alpha",
				match: "*crash*",
				entry: "#bugs",
				target: "reply",
			}),
			task({ name: "notify", target: "notify" }),
			task({ name: "notify-fail", target: "notify?failures" }),
			task({ name: "loop", target: "codeloop:owner/repo#12" }),
			task({ name: "sess", target: "session:main", enabled: false }),
			task({ name: "star", match: "*", target: "" }),
			task({ name: "scheduled", trigger: "cron" }),
			task({ name: "foreign", channel: "Ops" }),
			task({ name: "nochannel", channel: undefined }),
		]);
		const w = await mountWorkflows();
		const names = rows(w).map((r) => r.attributes("data-workflow"));
		expect(names).toEqual([
			"alpha",
			"loop",
			"notify",
			"notify-fail",
			"sess",
			"star",
			"zeta",
		]);
		const text = (n: string) =>
			w.find(`[data-workflow="${n}"] p.truncate`).text();
		expect(text("alpha")).toBe(
			"messages matching *crash* on #bugs · replies in the conversation",
		);
		expect(text("loop")).toBe(
			"every message · sends to Code Loop owner/repo#12",
		);
		expect(text("notify")).toBe("every message · notifies");
		expect(text("notify-fail")).toBe("every message · notifies on failure");
		expect(text("sess")).toBe("every message · sends to main");
		expect(text("star")).toBe("every message · silent");
		expect(text("zeta")).toBe("every message · silent");
		// A paused workflow shows its chip and an off switch.
		expect(
			w.find('[data-workflow="sess"] [data-testid="paused-chip"]').exists(),
		).toBe(true);
		expect(
			w
				.find('[data-workflow="sess"] [data-testid="switch-sess"]')
				.attributes("data-enabled"),
		).toBe("false");
		expect(
			w
				.find('[data-workflow="alpha"] [data-testid="workflow-open"]')
				.attributes("href"),
		).toBe("/agents/bot/tasks/alpha");
	});

	it("toggles a workflow through the task pause composable", async () => {
		settings.config = config([task({ name: "alpha" })]);
		pause.isPending.mockReturnValue(true);
		const w = await mountWorkflows();
		const sw = w.find('[data-testid="switch-alpha"]');
		expect(sw.attributes("data-busy")).toBe("true");
		await sw.trigger("click");
		expect(pause.setTaskEnabled).toHaveBeenCalledWith("bot", "alpha", false);
	});

	it("opens and closes the delete dialog from a row", async () => {
		settings.config = config([task({ name: "alpha" })]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-delete"]').trigger("click");
		expect(
			w.find('[data-testid="delete-dialog"]').attributes("data-workflow"),
		).toBe("alpha");
		await w.find('[data-testid="dialog-close"]').trigger("click");
		expect(
			w.find('[data-testid="delete-dialog"]').attributes("data-workflow"),
		).toBe("");
	});

	it("toasts and refetches after a delete, reporting a refetch failure", async () => {
		settings.config = config([task({ name: "alpha" })]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-delete"]').trigger("click");
		await w.find('[data-testid="dialog-deleted"]').trigger("click");
		await flushPromises();
		expect(show).toHaveBeenCalledWith("Deleted workflow alpha");
		expect(settings.fetchConfig).toHaveBeenCalledTimes(1);

		settings.fetchConfig.mockRejectedValueOnce(new Error("offline"));
		await w.find('[data-testid="workflow-delete"]').trigger("click");
		await w.find('[data-testid="dialog-deleted"]').trigger("click");
		await flushPromises();
		expect(show).toHaveBeenLastCalledWith("offline", "error");

		settings.fetchConfig.mockRejectedValueOnce("down");
		await w.find('[data-testid="workflow-delete"]').trigger("click");
		await w.find('[data-testid="dialog-deleted"]').trigger("click");
		await flushPromises();
		expect(show).toHaveBeenLastCalledWith("down", "error");
	});
});

describe("ChannelWorkflows new workflow form", () => {
	it("creates a workflow with defaults and the channel's name", async () => {
		settings.config = config([]);
		tools.workflow_entries = () => [
			{ entry: "#bugs", title: "Bugs" },
			{ entry: "#ops", title: "#ops" },
			{ entry: "#misc" },
		];
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		await flushPromises();
		expect(w.find("h4").text()).toBe("New workflow");
		expect(lastCall("workflow_entries")).toEqual({
			agent: "bot",
			channel: "Crashes",
		});
		expect(w.findAll(".entry-option").map((b) => b.text())).toEqual([
			"Bugs (#bugs)",
			"#ops",
			"#misc",
		]);
		// A new workflow follows precompute_tasks (unset means on).
		const section = w.find('[data-testid="prompt-section"]');
		expect(section.attributes("data-precompile")).toBe("true");
		expect(section.attributes("data-target")).toBe("reply");
		expect(w.find('[data-testid="prompt-hint"]').text()).toContain(
			"triggering message",
		);
		expect(w.find('[data-testid="workflow-danger-zone"]').exists()).toBe(false);
		// Save is disabled until a name and prompt are given.
		expect(
			w.find('[data-testid="workflow-save"]').attributes("disabled"),
		).toBeDefined();

		await w.find('[data-testid="workflow-name"]').setValue(" triage ");
		await w.find('[data-testid="workflow-content"]').setValue("Triage it");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();

		expect(lastCall("task_schedule")).toEqual({
			agent: "bot",
			name: "triage",
			type: "prompt",
			content: "Triage it",
			trigger: "message",
			channel: "Crashes",
			entry: "",
			match: "",
			model: "",
			target: "reply",
			overlap: "queue",
			precompile: true,
		});
		expect(lastCall("task_update")).toBeUndefined();
		expect(settings.fetchConfig).toHaveBeenCalled();
		expect(w.find('[data-testid="workflow-form"]').exists()).toBe(false);
	});

	it("creates a disabled script workflow and updates it to disabled", async () => {
		settings.config = config([], {
			scheduler: { precompute_tasks: false },
		} as Partial<AppConfig>);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		expect(
			w.find('[data-testid="prompt-section"]').attributes("data-precompile"),
		).toBe("false");
		await w.find('[data-testid="switch-workflow"]').trigger("click");
		await select(w, "Type").setValue("script");
		expect(w.find('[data-testid="prompt-hint"]').text()).toBe("");
		await select(w, "Overlap").setValue("skip");
		await w.find('[data-testid="workflow-name"]').setValue("s");
		await w.find('[data-testid="workflow-content"]').setValue("echo");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		const scheduled = lastCall("task_schedule");
		expect(scheduled).toMatchObject({ type: "script", overlap: "skip" });
		expect(scheduled).not.toHaveProperty("precompile");
		expect(lastCall("task_update")).toEqual({ name: "bot/s", enabled: false });
	});

	it("builds session, Code Loop, and channel targets from Send Via", async () => {
		settings.config = config([]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		const section = () => w.find('[data-testid="prompt-section"]');
		const options = select(w, "Send Via")
			.findAll("option")
			.map((o) => o.attributes("value"));
		expect(options).toEqual([
			"",
			"reply",
			"session",
			"codeloop",
			"notify",
			"notify?failures",
			"channel:Crashes",
			"channel:Ops",
		]);

		await select(w, "Send Via").setValue("session");
		expect(section().attributes("data-target")).toBe("");
		await w.find('[data-testid="session-select"]').setValue("main");
		expect(section().attributes("data-target")).toBe("session:main");

		await select(w, "Send Via").setValue("codeloop");
		await w.find('[data-testid="job-select"]').setValue("codeloop:o/r#3");
		expect(section().attributes("data-target")).toBe("codeloop:o/r#3");

		await select(w, "Send Via").setValue("channel:Ops");
		expect(section().attributes("data-target")).toBe("channel:Ops");
	});

	it("requires a session or Code Loop job before saving", async () => {
		settings.config = config([]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		await w.find('[data-testid="workflow-name"]').setValue("sess-none");
		await w.find('[data-testid="workflow-content"]').setValue("y");
		const saveBtn = () => w.find('[data-testid="workflow-save"]');
		const hint = () => w.find('[data-testid="workflow-target-missing"]');
		expect(saveBtn().attributes("disabled")).toBeUndefined();

		await select(w, "Send Via").setValue("session");
		expect(hint().text()).toBe("Pick a session");
		expect(saveBtn().attributes("disabled")).toBeDefined();
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(lastCall("task_schedule")).toBeUndefined();
		expect(w.find('[role="alert"]').text()).toBe("Pick a session");

		await select(w, "Send Via").setValue("codeloop");
		expect(hint().text()).toBe("Pick a Code Loop job");
		expect(saveBtn().attributes("disabled")).toBeDefined();
		await w.find('[data-testid="job-select"]').setValue("codeloop:o/r#3");
		expect(hint().exists()).toBe(false);
		expect(saveBtn().attributes("disabled")).toBeUndefined();
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(lastCall("task_schedule")).toMatchObject({
			name: "sess-none",
			target: "codeloop:o/r#3",
		});
	});

	it("updates a created workflow on retry when disabling it failed", async () => {
		settings.config = config([]);
		let fail = true;
		tools.task_update = () => {
			if (fail) throw new Error("boom");
			return "";
		};
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		await w.find('[data-testid="switch-workflow"]').trigger("click");
		await w.find('[data-testid="workflow-name"]').setValue("x");
		await w.find('[data-testid="workflow-content"]').setValue("y");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(w.find('[role="alert"]').text()).toBe("boom");
		expect(w.find("h4").text()).toBe("Edit x");

		fail = false;
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(
			callTool.mock.calls.filter(([n]) => n === "task_schedule"),
		).toHaveLength(1);
		expect(lastCall("task_update")).toMatchObject({
			name: "bot/x",
			enabled: false,
		});
		expect(w.find('[data-testid="workflow-form"]').exists()).toBe(false);
	});

	it("shows the takeover hint only for match-everything patterns", async () => {
		settings.config = config([]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		const hint = () => w.find('[data-testid="workflow-takeover-hint"]');
		expect(hint().text()).toContain("this channel");
		await w.find('[data-testid="workflow-match"]').setValue("**");
		expect(hint().exists()).toBe(true);
		await w.find('[data-testid="workflow-match"]').setValue("*crash*");
		expect(hint().exists()).toBe(false);
	});

	it("previews recent messages after a debounce and survives errors", async () => {
		settings.config = config([]);
		tools.workflow_preview = (args) => [
			{
				entry: "#bugs",
				sender: "ann",
				text: `crash ${args.match}`,
				timestamp: "t",
				matches: true,
			},
			{ entry: "#bugs", text: "hello", timestamp: "t", matches: false },
		];
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		expect(w.find('[data-testid="workflow-preview"]').text()).toContain(
			"No recent messages",
		);
		await w.find('[data-testid="workflow-match"]').setValue("*crash*");
		await vi.advanceTimersByTimeAsync(300);
		await flushPromises();
		expect(lastCall("workflow_preview")).toEqual({
			agent: "bot",
			channel: "Crashes",
			entry: "",
			match: "*crash*",
			limit: 15,
		});
		expect(w.find('[data-testid="workflow-preview-count"]').text()).toBe(
			"1 of 2 recent messages",
		);
		const msgs = w.findAll('[data-testid="workflow-preview-message"]');
		expect(msgs[0].attributes("data-matches")).toBe("true");
		expect(msgs[0].text()).toContain("ann: crash *crash*");
		expect(msgs[1].text()).toContain("Unknown sender: hello");

		// A failing preview clears the list.
		tools.workflow_preview = () => {
			throw new Error("boom");
		};
		await w.find('[data-testid="workflow-match"]').setValue("*boom*");
		await vi.advanceTimersByTimeAsync(300);
		await flushPromises();
		expect(w.findAll('[data-testid="workflow-preview-message"]')).toHaveLength(
			0,
		);

		// Closing the form stops further previews.
		const calls = callTool.mock.calls.length;
		await w.find("button.rounded-lg.border").trigger("click");
		await vi.advanceTimersByTimeAsync(300);
		expect(callTool.mock.calls.length).toBe(calls);
	});

	it("falls back to no entries when listing them fails", async () => {
		settings.config = config([]);
		tools.workflow_entries = () => {
			throw new Error("nope");
		};
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		await flushPromises();
		expect(w.findAll(".entry-option")).toHaveLength(0);
	});

	it("shows a save error and stays open", async () => {
		settings.config = config([]);
		tools.task_schedule = () => {
			throw new Error("name taken");
		};
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-add"]').trigger("click");
		await w.find('[data-testid="workflow-name"]').setValue("x");
		await w.find('[data-testid="workflow-content"]').setValue("y");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(w.find('[role="alert"]').text()).toBe("name taken");
		expect(w.find('[data-testid="workflow-form"]').exists()).toBe(true);

		tools.task_schedule = () => Promise.reject("plain");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(w.find('[role="alert"]').text()).toBe("plain");
	});
});

describe("ChannelWorkflows edit form", () => {
	const existing = () =>
		task({
			name: "alpha",
			type: "prompt",
			entry: "#gone",
			match: "*crash*",
			model: "m1",
			overlap: "skip",
			prompt: "Fix it",
			target: "session:main",
			precompile: true,
			compiled: "async function run() {}",
		} as Partial<AgentTask>);

	it("fills the form from the saved workflow and updates it", async () => {
		settings.config = config([existing()]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-edit"]').trigger("click");
		await flushPromises();
		expect(w.find("h4").text()).toBe("Edit alpha");
		expect(select(w, "Type").attributes("disabled")).toBeDefined();
		expect((select(w, "Send Via").element as HTMLSelectElement).value).toBe(
			"session",
		);
		expect(
			(w.find('[data-testid="session-select"]').element as HTMLInputElement)
				.value,
		).toBe("main");
		// The saved entry is offered even though no conversation lists it.
		expect(w.findAll(".entry-option").map((b) => b.text())).toEqual(["#gone"]);
		const section = w.find('[data-testid="prompt-section"]');
		expect(section.attributes("data-saved")).toBe("alpha");
		expect(section.attributes("data-help")).toContain("Precompiled");
		expect(w.find('[data-testid="workflow-danger-zone"]').exists()).toBe(true);

		await w.find('[data-testid="workflow-content"]').setValue("Fix it now");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(settings.renameTask).not.toHaveBeenCalled();
		expect(lastCall("task_update")).toEqual({
			name: "bot/alpha",
			enabled: true,
			content: "Fix it now",
			entry: "#gone",
			match: "*crash*",
			model: "m1",
			target: "session:main",
			overlap: "skip",
		});
	});

	it("renames and sends a changed precompile choice", async () => {
		settings.config = config([existing()]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-edit"]').trigger("click");
		await w.find('[data-testid="toggle-precompile"]').trigger("click");
		expect(
			w.find('[data-testid="prompt-section"]').attributes("data-help"),
		).toBe("");
		await w.find('[data-testid="workflow-name"]').setValue("beta");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(settings.renameTask).toHaveBeenCalledWith("bot", "alpha", "beta");
		expect(lastCall("task_update")).toMatchObject({
			name: "bot/beta",
			precompile: false,
		});
	});

	it("tracks the new name when the update fails after a rename", async () => {
		settings.config = config([existing()]);
		let fail = true;
		tools.task_update = () => {
			if (fail)
				throw new Error('target: agent "bot" has no channel named "Ops"');
			return "";
		};
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-edit"]').trigger("click");
		await w.find('[data-testid="workflow-name"]').setValue("renamed");
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(w.find('[role="alert"]').text()).toBe(
			'Renamed alpha to renamed, but saving the other changes failed: target: agent "bot" has no channel named "Ops"',
		);
		expect(w.find("h4").text()).toBe("Edit renamed");

		fail = false;
		await w.find('[data-testid="workflow-form"]').trigger("submit");
		await flushPromises();
		expect(settings.renameTask).toHaveBeenCalledTimes(1);
		expect(lastCall("task_update")).toMatchObject({ name: "bot/renamed" });
		expect(w.find('[data-testid="workflow-form"]').exists()).toBe(false);
	});

	it("describes a failing compiled script and a Code Loop target", async () => {
		settings.config = config([
			task({
				name: "alpha",
				target: "codeloop:o/r#4",
				precompile: true,
				compiled: "async function run() {}",
				script_failures: 2,
			} as Partial<AgentTask>),
			task({ name: "beta", type: "script", target: undefined }),
		]);
		const w = await mountWorkflows();
		await w.findAll('[data-testid="workflow-edit"]')[0].trigger("click");
		expect((select(w, "Send Via").element as HTMLSelectElement).value).toBe(
			"codeloop",
		);
		expect(
			(w.find('[data-testid="job-select"]').element as HTMLInputElement).value,
		).toBe("codeloop:o/r#4");
		expect(
			w.find('[data-testid="prompt-section"]').attributes("data-help"),
		).toContain("failed its last 2 runs");

		// Cancel, then edit the uncompiled script workflow.
		await w.find("button.rounded-lg.border").trigger("click");
		await w.findAll('[data-testid="workflow-edit"]')[1].trigger("click");
		expect((select(w, "Type").element as HTMLSelectElement).value).toBe(
			"script",
		);
		expect((select(w, "Send Via").element as HTMLSelectElement).value).toBe("");
		expect(
			w.find('[data-testid="prompt-section"]').attributes("data-help"),
		).toBe("");
	});

	it("closes the form when its workflow is deleted from the Danger Zone", async () => {
		settings.config = config([existing()]);
		const w = await mountWorkflows();
		await w.find('[data-testid="workflow-edit"]').trigger("click");
		await w.find('[data-testid="workflow-danger-delete"]').trigger("click");
		expect(
			w.find('[data-testid="delete-dialog"]').attributes("data-workflow"),
		).toBe("alpha");
		await w.find('[data-testid="dialog-deleted"]').trigger("click");
		await flushPromises();
		expect(w.find('[data-testid="workflow-form"]').exists()).toBe(false);
		expect(show).toHaveBeenCalledWith("Deleted workflow alpha");
	});
});

describe("ChannelWorkflows ?workflow query", () => {
	it("opens the named workflow and clears the query", async () => {
		settings.config = config([task({ name: "alpha" })]);
		const w = await mountWorkflows({ workflow: "alpha", tab: "x" });
		await flushPromises();
		expect(w.find("h4").text()).toBe("Edit alpha");
		expect(router.currentRoute.value.query).toEqual({ tab: "x" });
	});

	it("clears an unknown workflow and opens one once the config loads", async () => {
		const w = await mountWorkflows({ workflow: "missing" });
		await flushPromises();
		expect(w.find('[data-testid="workflow-form"]').exists()).toBe(false);
		expect(router.currentRoute.value.query).toEqual({});

		await router.replace({ query: { workflow: "alpha" } });
		settings.config = config([task({ name: "alpha" })]);
		await flushPromises();
		expect(w.find("h4").text()).toBe("Edit alpha");
	});
});
