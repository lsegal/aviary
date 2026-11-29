// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	type ComputedRef,
	computed,
	defineComponent,
	h,
	reactive,
	ref,
} from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { useCompiledPanelOpen } from "../composables/useTaskCompiles";
import type { TaskRunEntry, TaskRunStats } from "../lib/taskRuns";
import type { AgentTask, AppConfig } from "../stores/settings";
import TaskView from "./TaskView.vue";

// #1794: TaskView is one task's dashboard. Its composables are replaced by
// fakes and its heavy children by stubs, so the tests drive the header
// actions, the compile attempts, the Code Loop link and route changes.

type ToolHandler = (args: Record<string, unknown>) => unknown;

const m = vi.hoisted(() => ({
	tools: {} as Record<string, ToolHandler>,
	callTool: null as unknown as (
		name: string,
		args: Record<string, unknown>,
	) => Promise<string>,
	dash: null as unknown as Record<string, unknown>,
	dashArgs: [] as unknown[],
	setTaskEnabled: null as unknown as (
		agent: string,
		name: string,
		enabled: boolean,
	) => Promise<boolean>,
	openItemDialog: null as unknown as (arg: unknown) => void,
	chat: null as unknown as Record<string, unknown>,
	settings: null as unknown as {
		config: AppConfig | null;
		fetchConfig: () => Promise<void>;
	},
}));

vi.mock("../composables/useMCP", () => ({
	useMCP: () => ({ callTool: m.callTool }),
}));
vi.mock("../composables/useTaskDashboard", () => ({
	useTaskDashboard: (...args: unknown[]) => {
		m.dashArgs = args;
		return m.dash;
	},
}));
vi.mock("../composables/useTaskPause", () => ({
	useTaskPause: () => ({ setTaskEnabled: m.setTaskEnabled }),
}));
vi.mock("../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: m.openItemDialog }),
}));
vi.mock("../composables/useTaskChatPanel", () => ({
	TASK_CHAT_MIN_HEIGHT: 160,
	useTaskChatPanel: () => m.chat,
}));
vi.mock("../stores/settings", async (orig) => ({
	...(await orig<typeof import("../stores/settings")>()),
	useSettingsStore: () => m.settings,
}));

function makeTask(over: Partial<AgentTask> = {}): AgentTask {
	return { name: "daily", prompt: "Say hi", ...over } as AgentTask;
}

function setTasks(...tasks: AgentTask[]) {
	m.settings.config = {
		agents: [{ name: "bot", tasks }],
	} as unknown as AppConfig;
}

function emptyStats(over: Partial<TaskRunStats> = {}): TaskRunStats {
	return {
		queued: 0,
		running: 0,
		succeeded: 0,
		fallback: 0,
		failed: 0,
		scriptFailures: 0,
		successRate: null,
		avgDurationMs: null,
		...over,
	};
}

function makeEntry(over: Partial<TaskRunEntry> = {}): TaskRunEntry {
	return {
		id: "job-1",
		job: { id: "job-1" } as TaskRunEntry["job"],
		result: "succeeded",
		trigger: "schedule",
		startedAt: new Date(NOW - 60_000).toISOString(),
		durationMs: 1500,
		...over,
	};
}

const NOW = Date.parse("2026-11-29T12:00:00Z");

let dash: {
	info: ReturnType<typeof ref>;
	entries: ReturnType<typeof ref>;
	stats: ReturnType<typeof ref<TaskRunStats>>;
	current: ReturnType<typeof ref<TaskRunEntry | undefined>>;
	loaded: ReturnType<typeof ref<boolean>>;
	error: ReturnType<typeof ref<string>>;
	now: ReturnType<typeof ref<number>>;
	refresh: ReturnType<typeof vi.fn>;
	runNow: ReturnType<typeof vi.fn>;
	stop: ReturnType<typeof vi.fn>;
	fetchLogs: ReturnType<typeof vi.fn>;
};
let chat: {
	open: ReturnType<typeof ref<boolean>>;
	desktop: ReturnType<typeof ref<boolean>>;
	height: ReturnType<typeof ref<number>>;
	maxHeight: ComputedRef<number>;
	startResize: ReturnType<typeof vi.fn>;
	resizeByKey: ReturnType<typeof vi.fn>;
};

beforeEach(() => {
	m.tools = {
		task_session: (args) => JSON.stringify({ id: `sess-${args.name}` }),
		task_compile_query: () => "[]",
		config_task_convert_to_script: () => "ok",
	};
	m.callTool = vi.fn(async (name: string, args: Record<string, unknown>) => {
		const handler = m.tools[name];
		if (!handler) throw new Error(`unexpected tool ${name}`);
		return String(await handler(args));
	});
	dash = {
		info: ref(null),
		entries: ref([]),
		stats: ref(emptyStats()),
		current: ref(undefined),
		loaded: ref(true),
		error: ref(""),
		now: ref(NOW),
		refresh: vi.fn(async () => {}),
		runNow: vi.fn(async () => {}),
		stop: vi.fn(async () => {}),
		fetchLogs: vi.fn(async () => ""),
	};
	m.dash = dash as unknown as Record<string, unknown>;
	m.setTaskEnabled = vi.fn(async () => true);
	m.openItemDialog = vi.fn();
	chat = {
		open: ref(true),
		desktop: ref(true),
		height: ref(320),
		maxHeight: computed(() => 600),
		startResize: vi.fn(),
		resizeByKey: vi.fn(),
	};
	m.chat = chat as unknown as Record<string, unknown>;
	m.settings = reactive({
		config: null as AppConfig | null,
		fetchConfig: vi.fn(async () => {}),
	});
	setTasks(makeTask());
	useCompiledPanelOpen().value = false;
});

let wrapper: VueWrapper | null = null;
afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
});

const AppLayoutStub = defineComponent({
	setup:
		(_, { slots }) =>
		() =>
			h("div", [
				h("span", { "data-testid": "icon-slot" }, slots["header-icon"]?.()),
				h("header", { "data-testid": "status-slot" }, [
					slots["header-status"]?.(),
					slots.header?.(),
				]),
				h(
					"nav",
					{ "data-testid": "actions-slot" },
					slots["header-actions"]?.(),
				),
				h("main", slots.default?.()),
			]),
});
const CompiledStatusChipStub = defineComponent({
	name: "CompiledStatusChip",
	props: { task: Object, attempts: Array, detail: Boolean, to: Object },
	emits: ["click"],
	setup:
		(props, { emit }) =>
		() =>
			h(
				"button",
				{
					"data-testid": "compiled-chip",
					"data-attempts": String(props.attempts?.length ?? 0),
					onClick: () => emit("click"),
				},
				"chip",
			),
});
const StatChipRowStub = defineComponent({
	name: "StatChipRow",
	props: { cards: Array },
	emits: ["select"],
	setup:
		(props, { emit }) =>
		() =>
			h(
				"div",
				{ "data-testid": "stat-chips" },
				(props.cards as { label: string; chip: string; filter?: string }[]).map(
					(c) =>
						h(
							"button",
							{
								"data-testid": `chip-${c.label}`,
								onClick: () => emit("select", c.filter),
							},
							`${c.label}: ${c.chip}`,
						),
				),
			),
});
const TaskRunLogStub = defineComponent({
	name: "TaskRunLog",
	props: { entry: Object, title: String },
	emits: ["stop"],
	setup:
		(props, { emit }) =>
		() =>
			h(
				"div",
				{ "data-testid": "run-log", "data-title": props.title },
				h(
					"button",
					{
						"data-testid": "run-log-stop",
						onClick: () => emit("stop", (props.entry as TaskRunEntry).id),
					},
					"stop",
				),
			),
});
const TaskRunHistoryStub = defineComponent({
	name: "TaskRunHistory",
	props: { filter: String, entries: Array, agent: String, task: String },
	setup: (props) => () =>
		h("div", { "data-testid": "run-history", "data-filter": props.filter }),
});
const ChatViewStub = defineComponent({
	name: "ChatView",
	props: { agent: String, session: String },
	setup: (props) => () =>
		h("div", { "data-testid": "chat-view", "data-session": props.session }),
});
const CodeLoopTargetLinkStub = defineComponent({
	name: "CodeLoopTargetLink",
	props: { target: String },
	setup: (props) => () =>
		h("a", { "data-testid": "codeloop-link" }, props.target),
});
const TriggerContextPanelStub = defineComponent({
	name: "TriggerContextPanel",
	props: { context: Object },
	setup: () => () => h("div", { "data-testid": "trigger-context" }),
});
const PausedChipStub = defineComponent({
	name: "PausedChip",
	setup: () => () => h("span", "Paused"),
});
const TaskPromptSummaryStub = defineComponent({
	name: "TaskPromptSummary",
	setup: () => () => h("div", { "data-testid": "prompt-summary" }),
});
const RunPage = defineComponent({
	props: { dashboard: Object },
	setup: (props) => () =>
		h("div", {
			"data-testid": "run-page",
			"data-has-dashboard": String(!!props.dashboard),
		}),
});

function makeRouter(): Router {
	const Empty = { render: () => null };
	return createRouter({
		history: createMemoryHistory(),
		routes: [
			// TaskView is mounted directly, so its router-view is the top one.
			{ path: "/agents/:agent/tasks/:task", component: Empty },
			{ path: "/agents/:agent/tasks/:task/runs/:run", component: RunPage },
			{ path: "/:rest(.*)*", component: Empty },
		],
	});
}

let router: Router;
async function render(path = "/agents/bot/tasks/daily") {
	router = makeRouter();
	await router.push(path);
	await router.isReady();
	wrapper = mount(TaskView, {
		global: {
			plugins: [router],
			stubs: {
				AppLayout: AppLayoutStub,
				CompiledStatusChip: CompiledStatusChipStub,
				StatChipRow: StatChipRowStub,
				TaskRunLog: TaskRunLogStub,
				TaskRunHistory: TaskRunHistoryStub,
				ChatView: ChatViewStub,
				CodeLoopTargetLink: CodeLoopTargetLinkStub,
				TriggerContextPanel: TriggerContextPanelStub,
				PausedChip: PausedChipStub,
				TaskPromptSummary: TaskPromptSummaryStub,
			},
		},
	});
	await flushPromises();
	return wrapper;
}

function view(): VueWrapper {
	if (!wrapper) throw new Error("render() first");
	return wrapper;
}
const find = (id: string) => view().find(`[data-testid="${id}"]`);
const chip = (label: string) => find(`chip-${label}`).text();

describe("TaskView", () => {
	it("shows a missing-task message with a link back to the task list", async () => {
		await render("/agents/bot/tasks/nope");
		expect(find("task-missing").text()).toContain("No task named nope.");
		expect(find("task-missing").find("a").attributes("href")).toBe(
			"/agents/bot/tasks",
		);
		expect(find("task-run-now").exists()).toBe(false);
		expect(m.callTool).not.toHaveBeenCalledWith(
			"task_session",
			expect.anything(),
		);
	});

	it("shows the missing message before the config loads", async () => {
		m.settings.config = null;
		await render("/agents/bot/tasks/daily");
		expect(find("task-missing").exists()).toBe(true);
	});

	it("renders an enabled prompt task with its schedule, stats and session", async () => {
		dash.info.value = {
			description: "every day at 9:00",
			next_run: new Date(NOW + 3_600_000).toISOString(),
		};
		await render();
		expect(m.dashArgs.map((a) => (a as { value: string }).value)).toEqual([
			"bot",
			"daily",
		]);
		expect(find("task-state").attributes("data-enabled")).toBe("true");
		expect(find("task-schedule").text()).toMatch(
			/^Prompt task · every day at 9:00 · next /,
		);
		expect(find("icon-slot").text()).toBe("");
		expect(find("task-recompile").exists()).toBe(false);
		expect(find("task-duplicate").exists()).toBe(true);
		expect(find("task-stop").exists()).toBe(false);
		expect(find("task-settings-link").attributes("href")).toBe(
			"/agents/bot/tasks?task=daily",
		);
		expect(find("task-settings-link").attributes("aria-label")).toBe(
			"Task settings",
		);
		expect(find("task-chat").attributes("data-session")).toBe("sess-daily");
		expect(chip("Success rate")).toBe("Success rate: —");
		expect(chip("Last run")).toBe("Last run: —");
		expect(chip("Average duration")).toBe("Average duration: —");
		expect(chip("Next run")).not.toBe("Next run: —");
		expect(find("chip-Compile attempts").exists()).toBe(false);
		expect(find("task-run-log-empty").text()).toContain(
			"This task hasn't run yet.",
		);
		expect(find("run-log").exists()).toBe(false);
	});

	it("labels script and project tasks and falls back on watch text", async () => {
		setTasks(makeTask({ type: "script", watch: "notes.md" }));
		await render();
		expect(find("task-schedule").text()).toBe(
			"Script task · when notes.md changes",
		);
		setTasks(makeTask({ type: "project" }));
		await flushPromises();
		expect(find("task-schedule").text()).toBe("Project task · manual only");
		dash.loaded.value = false;
		await flushPromises();
		expect(find("task-schedule").text()).toBe("Project task · …");
		expect(find("task-run-log-empty").exists()).toBe(false);
	});

	it("shows a paused task and resumes it, refreshing the dashboard", async () => {
		dash.info.value = { next_run: new Date(NOW + 60_000).toISOString() };
		setTasks(makeTask({ enabled: false }));
		await render();
		expect(find("task-state").attributes("data-enabled")).toBe("false");
		expect(find("task-schedule").text()).toBe(
			"Prompt task · manual only · paused",
		);
		expect(chip("Next run")).toBe("Next run: —");
		const toggle = find("task-toggle-enabled");
		expect(toggle.text()).toBe("Resume");
		await toggle.trigger("click");
		await flushPromises();
		expect(m.setTaskEnabled).toHaveBeenCalledWith("bot", "daily", true);
		expect(dash.refresh).toHaveBeenCalledTimes(1);
	});

	it("pauses an enabled task and skips the refresh when that fails", async () => {
		m.setTaskEnabled = vi.fn(async () => false);
		await render();
		const toggle = find("task-toggle-enabled");
		expect(toggle.text()).toBe("Pause");
		await toggle.trigger("click");
		await flushPromises();
		expect(m.setTaskEnabled).toHaveBeenCalledWith("bot", "daily", false);
		expect(dash.refresh).not.toHaveBeenCalled();
	});

	it("disables the actions while one runs, then re-enables them", async () => {
		let release!: () => void;
		dash.runNow.mockImplementation(
			() =>
				new Promise<void>((resolve) => {
					release = resolve;
				}),
		);
		await render();
		await find("task-run-now").trigger("click");
		expect(dash.runNow).toHaveBeenCalledTimes(1);
		expect(find("task-run-now").attributes("disabled")).toBeDefined();
		expect(find("task-toggle-enabled").attributes("disabled")).toBeDefined();
		release();
		await flushPromises();
		expect(find("task-run-now").attributes("disabled")).toBeUndefined();
	});

	it("re-enables the actions when the action throws", async () => {
		const errors: unknown[] = [];
		const onError = (e: unknown) => errors.push(e);
		dash.runNow.mockRejectedValue(new Error("boom"));
		await render();
		view().vm.$.appContext.config.errorHandler = onError;
		await find("task-run-now").trigger("click");
		await flushPromises();
		expect(errors).toHaveLength(1);
		expect(find("task-run-now").attributes("disabled")).toBeUndefined();
	});

	it("opens the create form prefilled from the task on Duplicate", async () => {
		await render();
		await find("task-duplicate").trigger("click");
		expect(m.openItemDialog).toHaveBeenCalledWith({
			kind: "task",
			agent: "bot",
			mode: "create",
			duplicate: "daily",
		});
	});

	it("shows the current run with Stop in the header and in its log", async () => {
		dash.current.value = makeEntry({
			id: "job-7",
			result: "running",
			durationMs: undefined,
			job: {
				id: "job-7",
				trigger_context: { channel: "slack" },
			} as unknown as TaskRunEntry["job"],
		});
		await render();
		expect(find("run-log").attributes("data-title")).toBe("Current run");
		expect(find("trigger-context").exists()).toBe(true);
		expect(find("task-run-log-empty").exists()).toBe(false);
		await find("task-stop").trigger("click");
		await flushPromises();
		expect(dash.stop).toHaveBeenCalledWith("job-7");
		await find("run-log-stop").trigger("click");
		await flushPromises();
		expect(dash.stop).toHaveBeenCalledTimes(2);
	});

	it("shows the last run and its stats when nothing is running", async () => {
		const last = makeEntry({ result: "failed" });
		dash.stats.value = emptyStats({
			succeeded: 3,
			failed: 1,
			successRate: 75,
			avgDurationMs: 1500,
			last,
		});
		await render();
		expect(find("run-log").attributes("data-title")).toBe("Last run");
		expect(find("trigger-context").exists()).toBe(false);
		expect(chip("Success rate")).toBe("Success rate: 75%");
		expect(chip("Last run")).toBe("Last run: 1m ago · failed");
		expect(chip("Average duration")).toMatch(/^Average duration: \S+/);
		expect(chip("Average duration")).not.toBe("Average duration: —");
		expect(chip("Succeeded")).toBe("Succeeded: 3");
	});

	it("filters the run history from a stat chip and resets on task change", async () => {
		setTasks(makeTask(), makeTask({ name: "weekly" }));
		dash.stats.value = emptyStats({ last: makeEntry({ result: "failed" }) });
		await render();
		expect(find("run-history").attributes("data-filter")).toBe("all");
		await find("chip-Failed").trigger("click");
		expect(find("run-history").attributes("data-filter")).toBe("failed");
		await find("chip-Last run").trigger("click");
		expect(find("run-history").attributes("data-filter")).toBe("failed");
		await find("chip-Running").trigger("click");
		expect(find("run-history").attributes("data-filter")).toBe("running");
		await router.push("/agents/bot/tasks/weekly");
		await flushPromises();
		expect(find("run-history").attributes("data-filter")).toBe("all");
		expect(find("task-chat").attributes("data-session")).toBe("sess-weekly");
		expect(find("task-settings-link").attributes("href")).toBe(
			"/agents/bot/tasks?task=weekly",
		);
	});

	it("renders the run page for a run route and passes it the dashboard", async () => {
		await render("/agents/bot/tasks/daily/runs/job-1");
		expect(find("run-page").attributes("data-has-dashboard")).toBe("true");
		expect(find("stat-chips").exists()).toBe(false);
	});

	it("shows the dashboard error", async () => {
		dash.error.value = "job_list failed";
		await render();
		expect(find("task-dashboard-error").text()).toBe("job_list failed");
	});

	it("links a Code Loop target from the schedule line", async () => {
		setTasks(makeTask({ target: "codeloop:o/r#12" }));
		await render();
		expect(find("codeloop-link").text()).toBe("codeloop:o/r#12");
		expect(find("task-schedule").text()).toContain("sends to");
	});

	it("omits the link for a non-Code Loop target", async () => {
		setTasks(makeTask({ target: "slack:general" }));
		await render();
		expect(find("codeloop-link").exists()).toBe(false);
		expect(find("task-schedule").text()).not.toContain("sends to");
	});

	describe("workflow", () => {
		it("links to the channel's workflow settings and hides Duplicate", async () => {
			setTasks(makeTask({ trigger: "message", channel: "chan-1" }));
			await render();
			expect(find("icon-slot").find("svg").exists()).toBe(true);
			expect(find("task-schedule").text()).toBe("Workflow · manual only");
			expect(find("task-duplicate").exists()).toBe(false);
			const link = find("task-settings-link");
			expect(link.attributes("aria-label")).toBe("Workflow settings");
			expect(link.attributes("href")).toContain("tab=workflows");
			expect(link.attributes("href")).toContain("workflow=daily");
			expect(find("task-run-log-empty").text()).toContain(
				"This workflow hasn't run yet.",
			);
		});

		it("falls back to the task settings link without a channel", async () => {
			setTasks(makeTask({ trigger: "message" }));
			await render();
			expect(find("task-settings-link").attributes("href")).toBe(
				"/agents/bot/tasks?task=daily",
			);
		});
	});

	describe("compile attempts", () => {
		const attempts = [
			{ id: "a", status: "failed", created_at: "2026-11-01T00:00:00Z" },
			{ id: "b", status: "succeeded", created_at: "2026-11-03T00:00:00Z" },
			{ id: "c", status: "skipped", created_at: "2026-11-02T00:00:00Z" },
		];

		it("loads them newest first for a precompiling task", async () => {
			m.tools.task_compile_query = () => JSON.stringify(attempts);
			setTasks(makeTask({ type: "project", precompile: true }));
			dash.stats.value = emptyStats({ scriptFailures: 2, fallback: 1 });
			await render();
			expect(m.callTool).toHaveBeenCalledWith("task_compile_query", {
				agent: "bot",
				task: "daily",
			});
			expect(find("compiled-chip").attributes("data-attempts")).toBe("3");
			expect(find("chip-Compile attempts").text()).toBe("Compile attempts: 3");
			const vm = view().findComponent(StatChipRowStub);
			const cards = vm.props("cards") as {
				label: string;
				chipLabel: string;
				cls: string;
			}[];
			const compile = cards.find((c) => c.label === "Compile attempts");
			expect(compile?.chipLabel).toBe("compile attempts · last succeeded");
			const failures = cards.find((c) => c.label === "Script failures");
			expect(failures?.cls).toContain("amber");
			expect(chip("Succeeded via fallback")).toBe("Succeeded via fallback: 1");
			expect(find("task-recompile").exists()).toBe(true);
		});

		it("labels an empty attempt list and a neutral failure count", async () => {
			m.tools.task_compile_query = () => "null";
			setTasks(makeTask({ precompile: true }));
			await render();
			const cards = view().findComponent(StatChipRowStub).props("cards") as {
				label: string;
				chipLabel: string;
				cls: string;
			}[];
			expect(cards.find((c) => c.label === "Compile attempts")?.chipLabel).toBe(
				"compile attempts",
			);
			expect(
				cards.find((c) => c.label === "Script failures")?.cls,
			).not.toContain("amber");
		});

		it("clears them when the query fails", async () => {
			m.tools.task_compile_query = () => {
				throw new Error("nope");
			};
			setTasks(makeTask({ precompile: true }));
			await render();
			expect(find("compiled-chip").attributes("data-attempts")).toBe("0");
		});

		it("clears them when precompile is turned off", async () => {
			m.tools.task_compile_query = () => JSON.stringify(attempts);
			setTasks(makeTask({ precompile: true }));
			await render();
			expect(find("compiled-chip").attributes("data-attempts")).toBe("3");
			setTasks(makeTask({ precompile: false }));
			await flushPromises();
			expect(find("compiled-chip").attributes("data-attempts")).toBe("0");
			expect(find("chip-Compile attempts").exists()).toBe(false);
		});

		it("drops a stale answer after the route moved to another task", async () => {
			let release!: (v: string) => void;
			m.tools.task_compile_query = (args) =>
				args.task === "daily"
					? new Promise<string>((resolve) => {
							release = resolve;
						})
					: "[]";
			setTasks(
				makeTask({ precompile: true }),
				makeTask({ name: "weekly", precompile: true }),
			);
			await render();
			await router.push("/agents/bot/tasks/weekly");
			await flushPromises();
			release(JSON.stringify(attempts));
			await flushPromises();
			expect(find("compiled-chip").attributes("data-attempts")).toBe("0");
		});

		it("opens the compiled panel from the header chip", async () => {
			await render();
			expect(useCompiledPanelOpen().value).toBe(false);
			await find("compiled-chip").trigger("click");
			expect(useCompiledPanelOpen().value).toBe(true);
		});
	});

	describe("recompile", () => {
		it("converts the task, reloads the config and polls while compiling", async () => {
			vi.useFakeTimers();
			setTasks(makeTask({ precompile: true }));
			let fetches = 0;
			m.settings.fetchConfig = vi.fn(async () => {
				fetches++;
				// The third reload lands the compile.
				if (fetches >= 3)
					setTasks(makeTask({ precompile: true, compiled_key: "k" }));
			});
			await render();
			await find("task-recompile").trigger("click");
			await flushPromises();
			expect(m.callTool).toHaveBeenCalledWith("config_task_convert_to_script", {
				agent: "bot",
				task: "daily",
			});
			expect(fetches).toBe(1);
			expect(find("task-recompile").attributes("disabled")).toBeUndefined();
			await vi.advanceTimersByTimeAsync(2000);
			expect(fetches).toBe(2);
			await vi.advanceTimersByTimeAsync(2000);
			expect(fetches).toBe(3);
			await vi.advanceTimersByTimeAsync(10_000);
			expect(fetches).toBe(3);
		});

		it("stops polling after 60 reloads", async () => {
			vi.useFakeTimers();
			setTasks(makeTask({ precompile: true }));
			await render();
			await find("task-recompile").trigger("click");
			await flushPromises();
			await vi.advanceTimersByTimeAsync(2000 * 70);
			expect(m.settings.fetchConfig).toHaveBeenCalledTimes(61);
		});

		it("does not poll when the task is already compiled", async () => {
			vi.useFakeTimers();
			setTasks(makeTask({ precompile: true, compiled_key: "k" }));
			await render();
			await find("task-recompile").trigger("click");
			await flushPromises();
			await vi.advanceTimersByTimeAsync(10_000);
			expect(m.settings.fetchConfig).toHaveBeenCalledTimes(1);
		});

		it("shows the error when the conversion fails", async () => {
			setTasks(makeTask({ precompile: true }));
			m.tools.config_task_convert_to_script = () => {
				throw new Error("convert failed");
			};
			await render();
			await find("task-recompile").trigger("click");
			await flushPromises();
			expect(find("task-recompile-error").text()).toBe("convert failed");
			expect(m.settings.fetchConfig).not.toHaveBeenCalled();
		});

		it("stringifies a non-Error failure", async () => {
			setTasks(makeTask({ precompile: true }));
			m.callTool = vi.fn(async (name: string) => {
				if (name === "config_task_convert_to_script") throw "plain";
				if (name === "task_session") return JSON.stringify({ id: "s" });
				return "[]";
			});
			await render();
			await find("task-recompile").trigger("click");
			await flushPromises();
			expect(find("task-recompile-error").text()).toBe("plain");
		});

		it("stops polling on unmount", async () => {
			vi.useFakeTimers();
			setTasks(makeTask({ precompile: true }));
			await render();
			await find("task-recompile").trigger("click");
			await flushPromises();
			view().unmount();
			wrapper = null;
			await vi.advanceTimersByTimeAsync(10_000);
			expect(m.settings.fetchConfig).toHaveBeenCalledTimes(1);
		});
	});

	describe("script failing", () => {
		it("explains the failures and recompiles from the banner", async () => {
			setTasks(
				makeTask({
					type: "project",
					precompile: true,
					compiled: "return 1",
					compiled_key: "k",
					script_failures: 3,
					script_last_error: "<string>:4: bad",
				}),
			);
			await render();
			const banner = find("task-script-failing");
			expect(banner.text()).toContain("failed its last 3 runs");
			expect(find("task-script-last-error").text()).toBe("<string>:4: bad");
			await find("task-script-failing-recompile").trigger("click");
			await flushPromises();
			expect(m.callTool).toHaveBeenCalledWith("config_task_convert_to_script", {
				agent: "bot",
				task: "daily",
			});
		});

		it("says run for a single failure without an error", async () => {
			setTasks(
				makeTask({
					precompile: true,
					compiled: "return 1",
					compiled_key: "k",
					script_failures: 1,
				}),
			);
			await render();
			expect(find("task-script-failing").text()).toContain(
				"failed its last run,",
			);
			expect(find("task-script-last-error").exists()).toBe(false);
		});
	});

	describe("chat", () => {
		it("toggles the panel from the header", async () => {
			await render();
			const toggle = find("task-chat-toggle");
			expect(toggle.attributes("aria-pressed")).toBe("true");
			expect(toggle.attributes("aria-label")).toBe("Hide chat");
			expect(find("task-chat-panel").attributes("data-layout")).toBe("panel");
			expect(find("task-chat-panel").attributes("style")).toContain(
				"height: 320px",
			);
			await toggle.trigger("click");
			expect(chat.open.value).toBe(false);
			expect(find("task-chat-panel").exists()).toBe(false);
			expect(find("task-chat-toggle").attributes("aria-label")).toBe(
				"Show chat",
			);
		});

		it("forwards resize gestures from the desktop handle", async () => {
			await render();
			const handle = find("task-chat-resize");
			expect(handle.attributes("aria-valuemin")).toBe("160");
			expect(handle.attributes("aria-valuemax")).toBe("600");
			await handle.trigger("pointerdown");
			await handle.trigger("keydown", { key: "ArrowUp" });
			expect(chat.startResize).toHaveBeenCalledTimes(1);
			expect(chat.resizeByKey).toHaveBeenCalledTimes(1);
		});

		it("opens as a bottom sheet on narrow screens and closes from it", async () => {
			chat.desktop.value = false;
			await render();
			expect(find("task-chat-panel").attributes("data-layout")).toBe("sheet");
			expect(find("task-chat-resize").exists()).toBe(false);
			await find("task-chat-close").trigger("click");
			expect(find("task-chat-panel").exists()).toBe(false);
			chat.open.value = true;
			await flushPromises();
			await find("task-chat-backdrop").trigger("click");
			expect(chat.open.value).toBe(false);
		});

		it("shows the session error", async () => {
			m.tools.task_session = () => {
				throw new Error("no session");
			};
			await render();
			expect(find("task-chat").exists()).toBe(false);
			expect(find("task-chat-panel").find('[role="alert"]').text()).toBe(
				"no session",
			);
		});

		it("stringifies a non-Error session failure", async () => {
			m.callTool = vi.fn(async (name: string) => {
				if (name === "task_session") throw "down";
				return "[]";
			});
			await render();
			expect(find("task-chat-panel").find('[role="alert"]').text()).toBe(
				"down",
			);
		});
	});
});
