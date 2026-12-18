// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, type Pinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { LogEntry } from "../../composables/useLogs";

// The user's saved sidebar order is read once, when its module loads, so seed
// it first: the "Ordered" agent's tasks are arranged by it (#2102).
vi.hoisted(() => {
	localStorage.setItem(
		"aviary.sidebar.order",
		JSON.stringify({ "tasks:Ordered": ["third", "first", "second"] }),
	);
});

// Every store call goes through the MCP; route it by tool name.
const callTool = vi.fn();
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

// More analytics mounts the run analytics, which follows the live log feed.
vi.mock("../../composables/useLogs", () => ({
	useLogs: () => ({ entries: ref<LogEntry[]>([]) }),
}));

// The task settings and duplicate dialogs are opened elsewhere in the app.
const openItemDialog = vi.fn();
vi.mock("../../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: openItemDialog }),
}));

import { useToasts } from "../../composables/useToasts";
import type { Job } from "../../stores/jobs";
import { useJobsStore } from "../../stores/jobs";
import type { AgentTask, AppConfig } from "../../stores/settings";
import { useSettingsStore } from "../../stores/settings";
import TasksOverview from "./TasksOverview.vue";

const NOW = Date.parse("2026-11-20T12:00:00Z");
const HOUR = 3600 * 1000;
const iso = (ms: number) => new Date(ms).toISOString();

type Handler = (args: Record<string, unknown>) => unknown;
let tools: Record<string, Handler>;
let jobRows: Job[];
let router: Router;
let pinia: Pinia;
let wrapper: VueWrapper | null = null;

function job(over: Partial<Job>): Job {
	return {
		id: "job-000000000001",
		task_id: "Aviary/nightly",
		agent_id: "Aviary",
		prompt: "Summarize the day",
		status: "completed",
		attempts: 1,
		max_retries: 3,
		created_at: iso(NOW - 2 * HOUR),
		updated_at: iso(NOW - 2 * HOUR + 4000),
		...over,
	};
}

function config(tasks: AgentTask[], agent = "Aviary"): AppConfig {
	return { agents: [{ name: agent, tasks }] } as unknown as AppConfig;
}

const NIGHTLY: AgentTask = {
	name: "nightly",
	prompt: "Summarize the day's news",
	schedule: "0 0 * * *",
};

async function setup(
	opts: { tasks?: AgentTask[]; jobs?: Job[]; agent?: string } = {},
) {
	jobRows = opts.jobs ?? [];
	const settings = useSettingsStore();
	settings.config = config(opts.tasks ?? [NIGHTLY], opts.agent ?? "Aviary");
	const fetchConfig = vi
		.spyOn(settings, "fetchConfig")
		.mockResolvedValue(undefined);
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:pathMatch(.*)*", component: { template: "<div/>" } }],
	});
	await router.push("/agents/Aviary/tasks");
	wrapper = mount(TasksOverview, {
		props: { agent: opts.agent ?? "Aviary" },
		global: { plugins: [pinia, router] },
		attachTo: document.body,
	});
	await flushPromises();
	return { wrapper, settings, fetchConfig, jobs: useJobsStore() };
}

function byTestId(w: VueWrapper, id: string) {
	return w.find(`[data-testid="${id}"]`);
}

function card(w: VueWrapper, name: string) {
	const c = w.find(`[data-testid="task-card"][data-task="${name}"]`);
	if (!c.exists()) throw new Error(`no card ${name}`);
	return c;
}

function buttonByText(w: VueWrapper, text: string) {
	const b = w.findAll("button").find((x) => x.text().startsWith(text));
	if (!b) throw new Error(`no button "${text}"`);
	return b;
}

function calls(name: string) {
	return callTool.mock.calls.filter(([n]) => n === name);
}

beforeEach(() => {
	vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
	vi.setSystemTime(NOW);
	pinia = createPinia();
	setActivePinia(pinia);
	localStorage.clear();
	callTool.mockReset();
	openItemDialog.mockReset();
	useToasts().toasts.value = [];
	tools = {
		job_query: () => JSON.stringify(jobRows),
		task_compile_query: () => "[]",
		task_preview: () =>
			JSON.stringify({
				description: "every day at midnight",
				next: [iso(NOW - HOUR), iso(NOW + 3 * HOUR), iso(NOW + 30 * HOUR)],
			}),
		task_run: () => JSON.stringify(job({ id: "job-new" })),
		task_update: () => "{}",
		config_task_convert_to_script: () => "{}",
	};
	callTool.mockImplementation(
		async (name: string, args: Record<string, unknown>) => {
			const h = tools[name];
			if (!h) throw new Error(`unexpected tool ${name}`);
			return h(args);
		},
	);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("TasksOverview rows", () => {
	it("loads runs and previews, and shows each task's schedule, owner and last run", async () => {
		const { wrapper } = await setup({
			tasks: [
				NIGHTLY,
				{ name: "watcher", watch: "docs/**", prompt: "Rebuild the docs" },
				{ name: "manual", prompt: "Do it by hand", enabled: false },
				{
					name: "review",
					type: "project",
					project: "lsegal/aviary",
					prompt: "Review PRs",
				},
				{ name: "flow", trigger: "message", prompt: "Reply" },
			],
			jobs: [
				job({
					id: "j1",
					task_id: "Aviary/review",
					status: "in_progress",
					created_at: iso(NOW - 60_000),
				}),
				job({ id: "j2", task_id: "Aviary/nightly", status: "pending" }),
				job({
					id: "j3",
					task_id: "Aviary/nightly",
					status: "failed",
					created_at: iso(NOW - 3 * HOUR),
				}),
			],
		});
		tools.task_preview = () => "";

		expect(calls("job_query")[0][1]).toMatchObject({ agent: "Aviary" });
		expect(calls("task_preview").map(([, a]) => a)).toEqual([
			{ name: "Aviary/nightly", count: 20 },
			{ name: "Aviary/watcher", count: 20 },
			{ name: "Aviary/manual", count: 20 },
			{ name: "Aviary/review", count: 20 },
		]);

		// Workflows are not scheduled tasks.
		expect(
			wrapper
				.findAll('[data-testid="task-card"]')
				.map((c) => c.attributes("data-task")),
		).toEqual(["nightly", "watcher", "manual", "review"]);

		const nightly = card(wrapper, "nightly");
		expect(nightly.find('[data-testid="task-schedule"]').text()).toBe(
			"every day at midnight · next in 3h",
		);
		expect(nightly.find('[data-testid="task-owner"]').text()).toBe(
			"agent Aviary",
		);
		expect(nightly.find('[data-testid="task-summary"]').text()).toBe(
			"Summarize the day's news",
		);
		// The latest run that started, skipping the pending one.
		expect(nightly.find('[data-testid="task-last-run"]').text()).toBe(
			"Failed 3h ago",
		);

		const review = card(wrapper, "review");
		expect(review.find('[data-testid="task-owner"]').text()).toBe(
			"project lsegal/aviary",
		);
		expect(review.find('[data-testid="task-running"]').exists()).toBe(true);
		expect(
			review.find('[data-testid="task-running-link"]').attributes("href"),
		).toBe("/agents/Aviary/tasks/review");

		const manual = card(wrapper, "manual");
		expect(manual.find('[data-testid="task-schedule"]').text()).toBe(
			"every day at midnight · paused",
		);
		expect(manual.find('[data-testid="task-last-run"]').text()).toBe(
			"Never run",
		);
		expect(manual.classes()).toContain("opacity-75");
	});

	it("falls back to the watch path, manual only, or a placeholder for the schedule", async () => {
		const pending: Array<() => void> = [];
		tools.task_preview = (args) => {
			if (args.name === "Aviary/watcher") throw new Error("no schedule");
			if (args.name === "Aviary/manual") throw new Error("no schedule");
			return new Promise((resolve) => {
				pending.push(() => resolve(JSON.stringify({ next: "soon" })));
			});
		};
		const { wrapper } = await setup({
			tasks: [
				{ name: "slow", prompt: "x" },
				{ name: "watcher", watch: "docs/**", prompt: "y" },
				{ name: "manual", prompt: "z" },
			],
		});
		// Until its preview arrives a task's schedule is unknown.
		expect(
			card(wrapper, "slow").find('[data-testid="task-schedule"]').text(),
		).toBe("…");
		pending.forEach((r) => {
			r();
		});
		await flushPromises();

		expect(
			card(wrapper, "slow").find('[data-testid="task-schedule"]').text(),
		).toBe("manual only");
		expect(
			card(wrapper, "watcher").find('[data-testid="task-schedule"]').text(),
		).toBe("when docs/** changes");
		expect(
			card(wrapper, "manual").find('[data-testid="task-schedule"]').text(),
		).toBe("manual only");
	});

	it("says so when the agent has no tasks, or none match", async () => {
		const { wrapper, settings } = await setup({ tasks: [] });
		expect(wrapper.text()).toContain(
			"No scheduled tasks configured for this agent.",
		);

		settings.config = config([NIGHTLY]);
		await flushPromises();
		await wrapper
			.find('input[name="task-search"]')
			.setValue("nothing like this");
		expect(wrapper.text()).toContain("No tasks match.");
	});
});

describe("TasksOverview order", () => {
	it("arranges tasks in the user's saved sidebar order", async () => {
		const { wrapper } = await setup({
			agent: "Ordered",
			tasks: [
				{ name: "first", prompt: "One" },
				{ name: "second", prompt: "Two" },
				{ name: "third", prompt: "Three" },
			],
		});
		expect(
			wrapper
				.findAll('[data-testid="task-card"]')
				.map((c) => c.attributes("data-task")),
		).toEqual(["third", "first", "second"]);
	});
});

describe("TasksOverview filters and search", () => {
	const TASKS: AgentTask[] = [
		{ name: "alpha", prompt: "First one" },
		{ name: "beta", prompt: "Second", enabled: false },
		{ name: "gamma", prompt: "Third task about invoices" },
	];
	const JOBS = [
		job({ id: "a", task_id: "Aviary/alpha", status: "in_progress" }),
		job({ id: "g", task_id: "Aviary/gamma", status: "failed" }),
	];

	function names(w: VueWrapper) {
		return w
			.findAll('[data-testid="task-card"]')
			.map((c) => c.attributes("data-task"));
	}

	it("counts and filters tasks by state", async () => {
		const { wrapper } = await setup({ tasks: TASKS, jobs: JOBS });
		const group = wrapper.find('[aria-label="Task filter"]');
		expect(group.findAll("button").map((b) => b.text())).toEqual([
			"All3",
			"Enabled2",
			"Paused1",
			"Running1",
			"Failed1",
		]);

		const expected: Record<string, string[]> = {
			Enabled: ["alpha", "gamma"],
			Paused: ["beta"],
			Running: ["alpha"],
			Failed: ["gamma"],
			All: ["alpha", "beta", "gamma"],
		};
		for (const [label, want] of Object.entries(expected)) {
			const b = buttonByText(wrapper, label);
			await b.trigger("click");
			expect(b.attributes("aria-pressed")).toBe("true");
			expect(names(wrapper)).toEqual(want);
		}
	});

	it("searches names, owners, schedules, summaries and prompts", async () => {
		const { wrapper } = await setup({ tasks: TASKS, jobs: JOBS });
		const input = wrapper.find('input[name="task-search"]');
		await input.setValue("  INVOICES ");
		expect(names(wrapper)).toEqual(["gamma"]);
		await input.setValue("bet");
		expect(names(wrapper)).toEqual(["beta"]);
		await input.setValue("agent aviary");
		expect(names(wrapper)).toEqual(["alpha", "beta", "gamma"]);
	});
});

describe("TasksOverview summary", () => {
	it("summarizes the range's runs and upcoming fires", async () => {
		const { wrapper } = await setup({
			tasks: [NIGHTLY, { name: "off", prompt: "x", enabled: false }],
			jobs: [
				job({
					id: "c1",
					created_at: iso(NOW - HOUR),
					updated_at: iso(NOW - HOUR + 2000),
				}),
				job({
					id: "c2",
					created_at: iso(NOW - 25 * HOUR),
					updated_at: iso(NOW - 25 * HOUR + 4000),
				}),
				job({
					id: "f1",
					status: "failed",
					created_at: iso(NOW - 2 * HOUR),
					updated_at: iso(NOW - 2 * HOUR + 9000),
				}),
				job({ id: "r1", status: "in_progress", created_at: iso(NOW) }),
				job({ id: "p1", status: "pending", created_at: iso(NOW) }),
			],
		});

		const runs = byTestId(wrapper, "stat-runs");
		expect(runs.text()).toContain("2 ok");
		expect(runs.text()).toContain("1 failed");
		expect(runs.find("p.text-2xl").text()).toBe("5");
		const bars = byTestId(wrapper, "runs-sparkline").findAll("[style]");
		expect(bars.length).toBeGreaterThan(0);
		// The busiest day (1 ok, 1 failed) fills the bar; each part is half.
		expect(bars.map((b) => b.attributes("style"))).toContain("height: 16px;");

		expect(byTestId(wrapper, "stat-success-rate").text()).toContain("67%");
		expect(byTestId(wrapper, "stat-success-rate").text()).toContain(
			"3 finished",
		);
		// Odd count: the middle duration.
		expect(byTestId(wrapper, "stat-duration").text()).toContain("5.0s");
		expect(byTestId(wrapper, "stat-duration").text()).toContain("median 4.0s");
		// Only enabled tasks' fires within the next day count.
		expect(byTestId(wrapper, "stat-upcoming").text()).toContain("1");
		expect(byTestId(wrapper, "stat-running").text()).toContain("1");
		expect(byTestId(wrapper, "stat-running").text()).toContain("1 pending");
		expect(byTestId(wrapper, "stat-failures").text()).toContain(
			"last nightly 2h ago",
		);
	});

	it("averages the middle two durations and says when nothing ran", async () => {
		const { wrapper, jobs } = await setup({ tasks: [] });
		expect(byTestId(wrapper, "stat-success-rate").text()).toContain("—");
		expect(byTestId(wrapper, "stat-duration").text()).toContain("—");
		expect(byTestId(wrapper, "stat-failures").text()).toContain(
			"none in range",
		);

		jobs.jobs = [
			job({ id: "a", updated_at: iso(NOW - 2 * HOUR + 2000) }),
			job({ id: "b", updated_at: iso(NOW - 2 * HOUR + 6000) }),
		];
		await flushPromises();
		expect(byTestId(wrapper, "stat-duration").text()).toContain("median 4.0s");
		expect(byTestId(wrapper, "stat-success-rate").text()).toContain("100%");
	});

	it("refetches for a preset or custom date range", async () => {
		const { wrapper, jobs } = await setup();
		expect(buttonByText(wrapper, "7d").attributes("aria-pressed")).toBe("true");

		callTool.mockClear();
		await buttonByText(wrapper, "30d").trigger("click");
		await flushPromises();
		expect(buttonByText(wrapper, "30d").attributes("aria-pressed")).toBe(
			"true",
		);
		// 30 days including today, sent as local-day bounds (#2331).
		expect(jobs.startDate).toBe("2026-10-22");
		expect(calls("job_query")[0][1]).toMatchObject({
			start: expect.stringMatching(/^2026-10-22T00:00:00[+-]\d\d:\d\d$/),
		});
		expect(calls("task_compile_query")).toHaveLength(1);

		callTool.mockClear();
		const start = wrapper.find('input[aria-label="Start date"]');
		await start.setValue("2026-11-01");
		await start.trigger("change");
		await flushPromises();
		expect(
			wrapper
				.findAll('[aria-label="Date range"] button')
				.every((b) => b.attributes("aria-pressed") === "false"),
		).toBe(true);
		const custom = {
			start: expect.stringMatching(/^2026-11-01T00:00:00[+-]\d\d:\d\d$/),
		};
		expect(calls("job_query")[0][1]).toMatchObject(custom);
		expect(calls("task_compile_query")[0][1]).toMatchObject(custom);

		callTool.mockClear();
		const end = wrapper.find('input[aria-label="End date"]');
		await end.setValue("2026-11-10");
		await end.trigger("change");
		await flushPromises();
		expect(jobs.endDate).toBe("2026-11-10");
		expect(calls("job_query")[0][1]).toMatchObject({
			// The end day is inclusive: the bound is the next local midnight.
			end: expect.stringMatching(/^2026-11-11T00:00:00[+-]\d\d:\d\d$/),
		});
	});

	it("shows the jobs store's error and toggles more analytics", async () => {
		tools.task_compile_query = () => {
			throw new Error("job store offline");
		};
		const { wrapper } = await setup();
		expect(wrapper.text()).toContain("job store offline");

		const toggle = byTestId(wrapper, "more-analytics-toggle");
		expect(toggle.attributes("aria-expanded")).toBe("false");
		await toggle.trigger("click");
		expect(toggle.attributes("aria-expanded")).toBe("true");
		expect(byTestId(wrapper, "jobs-by-day").exists()).toBe(true);
		await toggle.trigger("click");
		expect(byTestId(wrapper, "jobs-by-day").exists()).toBe(false);
	});
});

describe("TasksOverview layout", () => {
	it("switches to a list, remembers it, and opens a task from its row", async () => {
		const { wrapper } = await setup({
			jobs: [job({ id: "c", status: "completed" })],
		});
		expect(byTestId(wrapper, "task-cards").exists()).toBe(true);

		await byTestId(wrapper, "layout-list").trigger("click");
		await flushPromises();
		expect(localStorage.getItem("aviary.tasks.layout")).toBe("list");
		expect(byTestId(wrapper, "layout-list").attributes("aria-pressed")).toBe(
			"true",
		);
		const row = wrapper.find(
			'[data-testid="task-row-item"][data-task="nightly"]',
		);
		expect(row.text()).toContain("Succeeded 2h ago");
		expect(row.text()).toContain("every day at midnight · next in 3h");

		await row.trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/agents/Aviary/tasks/nightly");

		await byTestId(wrapper, "layout-cards").trigger("click");
		expect(localStorage.getItem("aviary.tasks.layout")).toBe("cards");
	});

	it("starts in the remembered list layout and marks running and paused rows", async () => {
		localStorage.setItem("aviary.tasks.layout", "list");
		const { wrapper } = await setup({
			tasks: [NIGHTLY, { name: "off", prompt: "x", enabled: false }],
			jobs: [job({ id: "r", status: "in_progress" })],
		});
		expect(byTestId(wrapper, "task-list").exists()).toBe(true);
		const nightly = wrapper.find('[data-task="nightly"]');
		expect(nightly.find('[data-testid="task-running"]').exists()).toBe(true);
		expect(nightly.text()).toContain("Running now");
		const off = wrapper.find('[data-task="off"]');
		expect(off.text()).toContain("Never run");
		expect(off.text()).toContain("· paused");
	});
});

describe("TasksOverview actions", () => {
	async function action(w: VueWrapper, task: string, key: string) {
		await w
			.find(`[data-task="${task}"] [data-testid="task-${key}"]`)
			.trigger("click");
		await flushPromises();
	}

	it("runs a task now and reports a failure", async () => {
		const { wrapper } = await setup();
		callTool.mockClear();
		await action(wrapper, "nightly", "run");
		expect(calls("task_run")[0][1]).toEqual({ name: "Aviary/nightly" });
		expect(calls("job_query")).toHaveLength(1);

		tools.task_run = () => {
			throw new Error("scheduler busy");
		};
		await action(wrapper, "nightly", "run");
		expect(wrapper.text()).toContain("scheduler busy");

		tools.task_run = () => Promise.reject("plain failure");
		await action(wrapper, "nightly", "run");
		expect(wrapper.text()).toContain("plain failure");
		expect(wrapper.text()).not.toContain("scheduler busy");
	});

	it("recompiles a failing script and reloads the config", async () => {
		const { wrapper, fetchConfig } = await setup({
			tasks: [
				{
					...NIGHTLY,
					type: "project",
					project: "lsegal/aviary",
					precompile: true,
					compiled: "return 1",
					script_failures: 2,
				},
			],
		});
		await action(wrapper, "nightly", "recompile");
		expect(calls("config_task_convert_to_script")[0][1]).toEqual({
			agent: "Aviary",
			task: "nightly",
		});
		expect(fetchConfig).toHaveBeenCalled();
	});

	it("pauses a task from its actions and its switch", async () => {
		const { wrapper, settings } = await setup();
		await action(wrapper, "nightly", "toggle");
		expect(calls("task_update")[0][1]).toEqual({
			name: "Aviary/nightly",
			enabled: false,
		});
		expect(settings.config?.agents[0].tasks[0].enabled).toBe(false);
		expect(card(wrapper, "nightly").text()).toContain("paused");

		await wrapper
			.find('[data-task="nightly"] [data-testid="task-enabled"]')
			.trigger("click");
		await flushPromises();
		expect(calls("task_update")[1][1]).toEqual({
			name: "Aviary/nightly",
			enabled: true,
		});
	});

	it("opens the task's settings and duplicate dialogs", async () => {
		const { wrapper } = await setup();
		await action(wrapper, "nightly", "settings");
		expect(openItemDialog).toHaveBeenLastCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "edit",
			name: "nightly",
		});
		await action(wrapper, "nightly", "duplicate");
		expect(openItemDialog).toHaveBeenLastCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "create",
			duplicate: "nightly",
		});
	});

	it("opens more analytics on the task's runs", async () => {
		const { wrapper } = await setup();
		await action(wrapper, "nightly", "runs");
		expect(
			byTestId(wrapper, "more-analytics-toggle").attributes("aria-expanded"),
		).toBe("true");
		expect(byTestId(wrapper, "jobs-by-day").exists()).toBe(true);
		expect(byTestId(wrapper, "job-task-filter").text()).toContain(
			"Aviary/nightly",
		);

		await wrapper
			.find('button[aria-label="Show every task\'s runs"]')
			.trigger("click");
		expect(byTestId(wrapper, "job-task-filter").exists()).toBe(false);
	});

	it("acts on a task from its list row", async () => {
		localStorage.setItem("aviary.tasks.layout", "list");
		const { wrapper } = await setup();
		await action(wrapper, "nightly", "settings");
		expect(openItemDialog).toHaveBeenLastCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "edit",
			name: "nightly",
		});
		// The row's actions do not also open the task.
		expect(router.currentRoute.value.path).toBe("/agents/Aviary/tasks");
	});
});

describe("TasksOverview refreshing", () => {
	it("refetches runs every 15 seconds while visible, and stops when unmounted", async () => {
		const { wrapper } = await setup();
		callTool.mockClear();
		vi.advanceTimersByTime(15_000);
		await flushPromises();
		expect(calls("job_query")).toHaveLength(1);

		vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
		vi.advanceTimersByTime(15_000);
		await flushPromises();
		expect(calls("job_query")).toHaveLength(1);

		wrapper.unmount();
		callTool.mockClear();
		vi.advanceTimersByTime(30_000);
		expect(callTool).not.toHaveBeenCalled();
	});

	it("reloads for another agent and re-previews when a schedule changes", async () => {
		const { wrapper, settings } = await setup();
		callTool.mockClear();
		settings.config?.agents[0].tasks.push({ name: "extra", prompt: "x" });
		await flushPromises();
		expect(calls("task_preview").map(([, a]) => a.name)).toEqual([
			"Aviary/nightly",
			"Aviary/extra",
		]);

		settings.config = {
			agents: [
				...(settings.config?.agents ?? []),
				{ name: "Other", tasks: [{ name: "o1", prompt: "y" }] },
			],
		} as unknown as AppConfig;
		callTool.mockClear();
		await wrapper.setProps({ agent: "Other" });
		await flushPromises();
		expect(calls("job_query")[0][1]).toMatchObject({ agent: "Other" });
		expect(calls("task_preview").map(([, a]) => a.name)).toContain("Other/o1");
		expect(
			wrapper
				.findAll('[data-testid="task-card"]')
				.map((c) => c.attributes("data-task")),
		).toEqual(["o1"]);
	});
});
