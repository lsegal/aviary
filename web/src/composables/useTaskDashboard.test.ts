// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, type Ref, ref } from "vue";
import type { ScheduledTaskInfo } from "../lib/taskRuns";
import type { Job } from "../stores/jobs";
import { type TaskDashboard, useTaskDashboard } from "./useTaskDashboard";

const mocks = vi.hoisted(() => ({
	callTool: vi.fn<(name: string, args: Record<string, unknown>) => unknown>(),
}));

vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool: mocks.callTool }) }));

function job(id: string, status: Job["status"], created_at: string): Job {
	return {
		id,
		task_id: "bot/daily",
		agent_id: "bot",
		prompt: "p",
		status,
		attempts: 1,
		max_retries: 0,
		created_at,
		updated_at: created_at,
	};
}

function info(id: string, extra: Partial<ScheduledTaskInfo> = {}) {
	const [agent_name, name] = id.split("/");
	return { id, agent_name, name, enabled: true, ...extra };
}

let jobs: Job[] | null;
let tasks: ScheduledTaskInfo[] | null;

function respond(name: string): unknown {
	switch (name) {
		case "job_list":
			return JSON.stringify(jobs);
		case "task_list":
			return JSON.stringify(tasks);
		case "job_logs":
			return "log text";
		default:
			return "";
	}
}

let wrapper: VueWrapper | undefined;
let dash: TaskDashboard;
let agent: Ref<string>;
let task: Ref<string>;

async function mountDashboard(a = "bot", t = "daily") {
	agent = ref(a);
	task = ref(t);
	wrapper = mount(
		defineComponent({
			setup() {
				dash = useTaskDashboard(agent, task);
				return () => null;
			},
		}),
	);
	await flushPromises();
}

function calls(name: string) {
	return mocks.callTool.mock.calls.filter(([n]) => n === name);
}

function setVisibility(state: DocumentVisibilityState) {
	Object.defineProperty(document, "visibilityState", {
		configurable: true,
		get: () => state,
	});
}

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(new Date("2026-11-29T12:00:00Z"));
	setVisibility("visible");
	jobs = [];
	tasks = [];
	mocks.callTool.mockReset();
	mocks.callTool.mockImplementation(async (name) => respond(name));
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
});

describe("useTaskDashboard refresh", () => {
	it("loads the task's jobs and schedule on mount", async () => {
		jobs = [job("j1", "completed", "2026-11-29T10:00:00Z")];
		tasks = [
			info("other/task"),
			info("bot/daily", {
				history: [
					{
						fire_time: "2026-11-29T11:00:00Z",
						reason: "schedule",
						status: "skipped",
					},
				],
			}),
		];
		await mountDashboard();

		expect(calls("job_list")).toEqual([["job_list", { task: "bot/daily" }]]);
		expect(calls("task_list")).toEqual([["task_list", {}]]);
		expect(dash.loaded.value).toBe(true);
		expect(dash.error.value).toBe("");
		expect(dash.jobs.value.map((j) => j.id)).toEqual(["j1"]);
		expect(dash.info.value?.id).toBe("bot/daily");
		expect(dash.entries.value.map((e) => [e.id, e.result])).toEqual([
			["fire-2026-11-29T11:00:00Z", "skipped"],
			["j1", "succeeded"],
		]);
		expect(dash.stats.value.succeeded).toBe(1);
		expect(dash.current.value).toBeUndefined();
	});

	it("treats null lists as empty and a missing task as no schedule", async () => {
		jobs = null;
		tasks = null;
		await mountDashboard();
		expect(dash.jobs.value).toEqual([]);
		expect(dash.info.value).toBeNull();
		expect(dash.loaded.value).toBe(true);

		tasks = [info("other/task")];
		await dash.refresh();
		expect(dash.info.value).toBeNull();
	});

	it("records an error and still marks the dashboard loaded", async () => {
		mocks.callTool.mockRejectedValueOnce(new Error("server down"));
		await mountDashboard();
		expect(dash.error.value).toBe("server down");
		expect(dash.loaded.value).toBe(true);

		mocks.callTool.mockRejectedValueOnce("plain failure");
		await dash.refresh();
		expect(dash.error.value).toBe("plain failure");

		await dash.refresh();
		expect(dash.error.value).toBe("");
	});

	it("updates now after every refresh", async () => {
		await mountDashboard();
		const before = dash.now.value;
		vi.setSystemTime(new Date("2026-11-29T12:05:00Z"));
		await dash.refresh();
		expect(dash.now.value).toBeGreaterThan(before);
	});

	it("drops a response that arrives after the task changed", async () => {
		await mountDashboard();
		let release: (v: string) => void = () => {};
		mocks.callTool.mockImplementationOnce(
			() => new Promise<string>((r) => (release = r)),
		);
		const stale = dash.refresh();

		jobs = [job("new", "completed", "2026-11-29T09:00:00Z")];
		tasks = [info("bot/weekly")];
		task.value = "weekly";
		await flushPromises();
		expect(dash.info.value?.id).toBe("bot/weekly");

		mocks.callTool.mockRejectedValueOnce(new Error("stale error"));
		release(JSON.stringify([job("old", "failed", "2026-11-29T08:00:00Z")]));
		await stale;
		expect(dash.jobs.value.map((j) => j.id)).toEqual(["new"]);
		expect(dash.info.value?.id).toBe("bot/weekly");
		expect(dash.error.value).toBe("");
	});

	it("resets and reloads when the agent or task changes", async () => {
		jobs = [job("j1", "completed", "2026-11-29T10:00:00Z")];
		tasks = [info("bot/daily")];
		await mountDashboard();

		jobs = [];
		tasks = [info("other/daily")];
		let release: () => void = () => {};
		mocks.callTool.mockImplementationOnce(
			(name) =>
				new Promise((r) => {
					release = () => r(respond(name));
				}),
		);
		agent.value = "other";
		await flushPromises();
		expect(dash.jobs.value).toEqual([]);
		expect(dash.info.value).toBeNull();
		expect(dash.loaded.value).toBe(false);

		release();
		await flushPromises();
		expect(calls("job_list").at(-1)).toEqual([
			"job_list",
			{ task: "other/daily" },
		]);
		expect(dash.info.value?.id).toBe("other/daily");
		expect(dash.loaded.value).toBe(true);
	});
});

describe("useTaskDashboard current", () => {
	it("prefers the oldest running run over queued ones", async () => {
		jobs = [
			job("q1", "pending", "2026-11-29T11:30:00Z"),
			job("r2", "in_progress", "2026-11-29T11:20:00Z"),
			job("r1", "in_progress", "2026-11-29T11:10:00Z"),
			job("q0", "pending", "2026-11-29T11:00:00Z"),
		];
		await mountDashboard();
		expect(dash.current.value?.id).toBe("r1");
	});

	it("falls back to the oldest queued run", async () => {
		jobs = [
			job("q2", "pending", "2026-11-29T11:30:00Z"),
			job("q1", "pending", "2026-11-29T11:00:00Z"),
			job("done", "completed", "2026-11-29T10:00:00Z"),
		];
		await mountDashboard();
		expect(dash.current.value?.id).toBe("q1");
	});
});

describe("useTaskDashboard actions", () => {
	it("runs the task now and refreshes", async () => {
		await mountDashboard();
		jobs = [job("j1", "pending", "2026-11-29T12:00:00Z")];
		await dash.runNow();
		expect(calls("task_run")).toEqual([["task_run", { name: "bot/daily" }]]);
		expect(dash.error.value).toBe("");
		expect(dash.current.value?.id).toBe("j1");
	});

	it("stops a job", async () => {
		await mountDashboard();
		await dash.stop("j9");
		expect(calls("job_stop")).toEqual([["job_stop", { id: "j9" }]]);
		expect(calls("job_list")).toHaveLength(2);
	});

	it("enables and disables the task", async () => {
		await mountDashboard();
		await dash.setEnabled(false);
		await dash.setEnabled(true);
		expect(calls("task_update")).toEqual([
			["task_update", { name: "bot/daily", enabled: false }],
			["task_update", { name: "bot/daily", enabled: true }],
		]);
	});

	it("keeps an action's error after the refresh that follows it", async () => {
		await mountDashboard();
		mocks.callTool.mockImplementation(async (name) => {
			if (name === "task_run") throw new Error('task "bot/daily" not found');
			return respond(name);
		});
		await dash.runNow();
		expect(calls("job_list")).toHaveLength(2);
		expect(dash.error.value).toBe('task "bot/daily" not found');

		await vi.advanceTimersByTimeAsync(15_000);
		expect(calls("job_list")).toHaveLength(3);
		expect(dash.error.value).toBe('task "bot/daily" not found');

		mocks.callTool.mockImplementation(async (name) => {
			if (name === "job_stop") throw "nope";
			return respond(name);
		});
		await dash.stop("j1");
		expect(dash.error.value).toBe("nope");

		await dash.setEnabled(false);
		expect(dash.error.value).toBe("");
	});

	it("shows a failed refresh after a successful action", async () => {
		await mountDashboard();
		mocks.callTool.mockImplementation(async (name) => {
			if (name === "job_list") throw new Error("list failed");
			return respond(name);
		});
		await dash.runNow();
		expect(dash.error.value).toBe("list failed");

		mocks.callTool.mockImplementation(async (name) => {
			if (name === "task_run") throw new Error("already running");
			if (name === "job_list") throw new Error("list failed");
			return respond(name);
		});
		await dash.runNow();
		expect(dash.error.value).toBe("already running");
	});

	it("clears an action's error when the task changes", async () => {
		await mountDashboard();
		mocks.callTool.mockImplementation(async (name) => {
			if (name === "task_run") throw new Error("boom");
			return respond(name);
		});
		await dash.runNow();
		expect(dash.error.value).toBe("boom");
		task.value = "weekly";
		await flushPromises();
		expect(dash.error.value).toBe("");
	});

	it("fetches a job's logs", async () => {
		await mountDashboard();
		await expect(dash.fetchLogs("j1")).resolves.toBe("log text");
		expect(calls("job_logs")).toEqual([["job_logs", { id: "j1" }]]);
	});
});

describe("useTaskDashboard polling", () => {
	it("polls every 15 seconds while idle", async () => {
		jobs = [job("j1", "completed", "2026-11-29T10:00:00Z")];
		await mountDashboard();
		expect(calls("job_list")).toHaveLength(1);

		await vi.advanceTimersByTimeAsync(14_999);
		expect(calls("job_list")).toHaveLength(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(calls("job_list")).toHaveLength(2);
		await vi.advanceTimersByTimeAsync(15_000);
		expect(calls("job_list")).toHaveLength(3);
	});

	it("polls every 3 seconds while a run is active", async () => {
		jobs = [job("j1", "in_progress", "2026-11-29T11:59:00Z")];
		await mountDashboard();

		await vi.advanceTimersByTimeAsync(3_000);
		expect(calls("job_list")).toHaveLength(2);

		jobs = [job("j1", "completed", "2026-11-29T11:59:00Z")];
		await vi.advanceTimersByTimeAsync(3_000);
		expect(calls("job_list")).toHaveLength(3);
		// The run finished, so the next poll waits the idle interval.
		await vi.advanceTimersByTimeAsync(3_000);
		expect(calls("job_list")).toHaveLength(3);
		await vi.advanceTimersByTimeAsync(12_000);
		expect(calls("job_list")).toHaveLength(4);
	});

	it("only updates the clock while the page is hidden", async () => {
		await mountDashboard();
		setVisibility("hidden");
		const before = dash.now.value;

		await vi.advanceTimersByTimeAsync(15_000);
		expect(calls("job_list")).toHaveLength(1);
		expect(dash.now.value).toBe(before + 15_000);

		setVisibility("visible");
		await vi.advanceTimersByTimeAsync(15_000);
		expect(calls("job_list")).toHaveLength(2);
	});

	it("restarts the poll timer after an action", async () => {
		await mountDashboard();
		await vi.advanceTimersByTimeAsync(10_000);
		await dash.stop("j1");
		expect(calls("job_list")).toHaveLength(2);

		await vi.advanceTimersByTimeAsync(5_000);
		expect(calls("job_list")).toHaveLength(2);
		await vi.advanceTimersByTimeAsync(10_000);
		expect(calls("job_list")).toHaveLength(3);
	});

	it("stops polling on unmount", async () => {
		await mountDashboard();
		wrapper?.unmount();
		wrapper = undefined;
		await vi.advanceTimersByTimeAsync(60_000);
		expect(calls("job_list")).toHaveLength(1);
	});
});
