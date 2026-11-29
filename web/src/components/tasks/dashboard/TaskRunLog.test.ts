// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import type { TaskRunEntry } from "../../../lib/taskRuns";
import type { Job } from "../../../stores/jobs";
import TaskRunLog from "./TaskRunLog.vue";

const follow = vi.hoisted(() => ({
	scrollToBottom: vi.fn(),
	onScroll: vi.fn(),
	count: undefined as undefined | (() => number),
	showMore: undefined as undefined | { value: boolean },
}));

vi.mock("../../../composables/useAutoFollow", () => ({
	useAutoFollow: (_el: unknown, opts: { count: () => number }) => {
		follow.count = opts.count;
		const showMore = ref(false);
		follow.showMore = showMore;
		return {
			showMore,
			newCount: ref(3),
			onScroll: follow.onScroll,
			scrollToBottom: follow.scrollToBottom,
		};
	},
}));

function job(over: Partial<Job> = {}): Job {
	return {
		id: "job-1",
		task_id: "t",
		agent_id: "a",
		prompt: "p",
		status: "in_progress",
		attempts: 1,
		max_retries: 0,
		created_at: "2026-11-29T10:00:00Z",
		updated_at: "2026-11-29T10:00:00Z",
		...over,
	};
}

function entry(over: Partial<TaskRunEntry> = {}): TaskRunEntry {
	return {
		id: "job-1",
		job: job(),
		result: "running",
		trigger: "schedule",
		startedAt: "2026-11-29T10:00:00Z",
		...over,
	};
}

const RouterLink = {
	props: ["to"],
	template: '<a :href="to"><slot /></a>',
};

let wrapper: VueWrapper | undefined;

function mountLog(
	e: TaskRunEntry,
	fetchLogs: (id: string) => Promise<string> = () => Promise.resolve(""),
) {
	wrapper = mount(TaskRunLog, {
		props: {
			entry: e,
			title: "Run log",
			now: Date.parse("2026-11-29T10:01:05Z"),
			fetchLogs,
		},
		slots: { actions: '<button data-testid="extra-action">x</button>' },
		global: { stubs: { RouterLink } },
	});
	return wrapper;
}

const tid = (id: string) => `[data-testid="${id}"]`;

beforeEach(() => {
	vi.useFakeTimers();
	follow.scrollToBottom.mockClear();
	follow.onScroll.mockClear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

describe("TaskRunLog header", () => {
	it("renders title, result pill, elapsed time, trigger and actions slot", async () => {
		const w = mountLog(entry(), () => Promise.resolve("a\nb"));
		await flushPromises();
		expect(w.find(tid("task-run-log")).attributes("data-run")).toBe("job-1");
		expect(w.find(tid("task-run-log")).attributes("aria-label")).toBe(
			"Run log",
		);
		expect(w.find(tid("task-run-log-title")).text()).toBe("Run log");
		expect(w.find(tid("task-run-result")).attributes("data-result")).toBe(
			"running",
		);
		expect(w.find(tid("task-run-log-started")).text()).toContain(
			new Date("2026-11-29T10:00:00Z").toLocaleString(),
		);
		expect(w.find(tid("task-run-log-elapsed")).text()).toBe("elapsed 1m 5s");
		expect(w.text()).toContain("via ");
		expect(w.find(tid("extra-action")).exists()).toBe(true);
	});

	it("says took for a finished run and hides an empty trigger", async () => {
		const w = mountLog(
			entry({ result: "succeeded", durationMs: 2000, trigger: "" }),
		);
		await flushPromises();
		expect(w.find(tid("task-run-log-elapsed")).text()).toMatch(/^took /);
		expect(w.find(tid("task-run-result")).attributes("data-result")).toBe(
			"succeeded",
		);
		expect(w.text()).not.toContain("via ");
		expect(w.find(tid("task-run-log-stop")).exists()).toBe(false);
	});
});

describe("TaskRunLog logs", () => {
	it("shows loading, then the fetched logs, and counts their lines", async () => {
		let resolve!: (s: string) => void;
		const fetchLogs = vi.fn(
			() =>
				new Promise<string>((r) => {
					resolve = r;
				}),
		);
		const w = mountLog(entry(), fetchLogs);
		expect(fetchLogs).toHaveBeenCalledWith("job-1");
		expect(w.find(tid("task-run-log-output")).text()).toBe("Loading logs…");
		expect(follow.count?.()).toBe(0);
		resolve("line 1\nline 2");
		await flushPromises();
		expect(w.find(tid("task-run-log-output")).text()).toBe("line 1\nline 2");
		expect(follow.count?.()).toBe(2);
	});

	it("shows a fetch error in the output", async () => {
		const w = mountLog(entry({ result: "succeeded" }), () =>
			Promise.reject(new Error("boom")),
		);
		await flushPromises();
		expect(w.find(tid("task-run-log-output")).text()).toBe("Error: boom");
	});

	it("stringifies a non-Error rejection", async () => {
		const w = mountLog(entry({ result: "failed" }), () =>
			Promise.reject("nope"),
		);
		await flushPromises();
		expect(w.find(tid("task-run-log-output")).text()).toBe("Error: nope");
	});

	it("shows placeholders for empty output", async () => {
		const queued = mountLog(entry({ result: "queued" }));
		await flushPromises();
		expect(queued.find(tid("task-run-log-output")).text()).toBe(
			"Waiting for the run to start…",
		);
		queued.unmount();
		const done = mountLog(entry({ result: "succeeded" }));
		await flushPromises();
		expect(done.find(tid("task-run-log-output")).text()).toBe("No output yet.");
	});

	it("explains a fire with no job and never fetches", async () => {
		const fetchLogs = vi.fn(() => Promise.resolve("x"));
		const w = mountLog(
			entry({ id: "fire-1", job: undefined, result: "skipped" }),
			fetchLogs,
		);
		await flushPromises();
		expect(fetchLogs).not.toHaveBeenCalled();
		expect(w.find(tid("task-run-log-output")).text()).toBe(
			"This fire never started a run, so it has no logs.",
		);
		expect(w.find(tid("task-run-log-copy")).attributes()).toHaveProperty(
			"disabled",
		);
	});

	it("polls an active run and stops polling once it finishes", async () => {
		const fetchLogs = vi.fn(() => Promise.resolve("out"));
		const w = mountLog(entry(), fetchLogs);
		await flushPromises();
		expect(fetchLogs).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(2000);
		expect(fetchLogs).toHaveBeenCalledTimes(2);
		await w.setProps({ entry: entry({ result: "succeeded" }) });
		await flushPromises();
		// One last fetch picks up the final output, then polling stops.
		expect(fetchLogs).toHaveBeenCalledTimes(3);
		await vi.advanceTimersByTimeAsync(10_000);
		expect(fetchLogs).toHaveBeenCalledTimes(3);
	});

	it("reloads when the run changes, ignores the old run's reply, and scrolls to the bottom", async () => {
		const pending = new Map<string, (s: string) => void>();
		const fetchLogs = vi.fn(
			(id: string) =>
				new Promise<string>((r) => {
					pending.set(id, r);
				}),
		);
		const w = mountLog(entry({ result: "succeeded" }), fetchLogs);
		const other = entry({
			id: "job-2",
			job: job({ id: "job-2" }),
			result: "succeeded",
		});
		await w.setProps({ entry: other });
		expect(fetchLogs).toHaveBeenLastCalledWith("job-2");
		expect(follow.scrollToBottom).toHaveBeenCalledWith({ smooth: false });
		pending.get("job-1")?.("stale");
		await flushPromises();
		expect(w.find(tid("task-run-log-output")).text()).not.toContain("stale");
		pending.get("job-2")?.("fresh");
		await flushPromises();
		expect(w.find(tid("task-run-log-output")).text()).toBe("fresh");
	});

	it("ignores an error from a run that is no longer shown", async () => {
		let reject!: (e: Error) => void;
		const fetchLogs = vi
			.fn<(id: string) => Promise<string>>()
			.mockImplementationOnce(
				() =>
					new Promise<string>((_, rj) => {
						reject = rj;
					}),
			)
			.mockResolvedValue("second");
		const w = mountLog(entry(), fetchLogs);
		await w.setProps({
			entry: entry({ id: "job-2", job: job({ id: "job-2" }) }),
		});
		await flushPromises();
		reject(new Error("old"));
		await flushPromises();
		expect(w.find(tid("task-run-log-output")).text()).toBe("second");
	});

	it("forwards scroll events and shows the more-below pill", async () => {
		const w = mountLog(entry({ result: "succeeded" }), () =>
			Promise.resolve("x"),
		);
		await flushPromises();
		await w.find(tid("task-run-log-output")).trigger("scroll");
		expect(follow.onScroll).toHaveBeenCalled();
		expect(w.find(tid("task-run-log-follow")).exists()).toBe(false);
		if (follow.showMore) follow.showMore.value = true;
		await flushPromises();
		const pill = w.find(tid("task-run-log-follow"));
		expect(pill.text()).toContain("3");
		follow.scrollToBottom.mockClear();
		await pill.trigger("click");
		expect(follow.scrollToBottom).toHaveBeenCalled();
	});

	it("clears the poll timer on unmount", async () => {
		const fetchLogs = vi.fn(() => Promise.resolve("out"));
		const w = mountLog(entry(), fetchLogs);
		await flushPromises();
		w.unmount();
		wrapper = undefined;
		await vi.advanceTimersByTimeAsync(10_000);
		expect(fetchLogs).toHaveBeenCalledTimes(1);
	});
});

describe("TaskRunLog copy and stop", () => {
	it("copies the logs and resets the copied state", async () => {
		const writeText = vi.fn(() => Promise.resolve());
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		const w = mountLog(entry({ result: "succeeded" }), () =>
			Promise.resolve("copy me"),
		);
		await flushPromises();
		const btn = w.find(tid("task-run-log-copy"));
		expect(btn.attributes("aria-label")).toBe("Copy logs");
		await btn.trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalledWith("copy me");
		expect(btn.attributes("aria-label")).toBe("Copied");
		expect(btn.attributes("title")).toBe("Copied");
		await vi.advanceTimersByTimeAsync(1500);
		expect(btn.attributes("aria-label")).toBe("Copy logs");
	});

	it("emits stop with the job ID and re-enables when the result changes", async () => {
		const w = mountLog(entry());
		await flushPromises();
		const btn = w.find(tid("task-run-log-stop"));
		await btn.trigger("click");
		expect(w.emitted("stop")).toEqual([["job-1"]]);
		expect(btn.attributes()).toHaveProperty("disabled");
		await w.setProps({ entry: entry({ result: "queued" }) });
		await flushPromises();
		expect(
			w.find(tid("task-run-log-stop")).attributes("disabled"),
		).toBeUndefined();
	});

	it("hides stop for an active fire without a job", async () => {
		const w = mountLog(entry({ job: undefined, result: "running" }));
		await flushPromises();
		expect(w.find(tid("task-run-log-stop")).exists()).toBe(false);
	});
});

describe("TaskRunLog error and delivery", () => {
	it("shows the error, bug report link and last agent output", async () => {
		const w = mountLog(
			entry({
				result: "failed",
				error: "it broke",
				errorOutput: "trace",
				bugReportUrl: "https://example.test/bug",
			}),
		);
		await flushPromises();
		expect(w.find(tid("task-run-log-error")).attributes("role")).toBe("alert");
		expect(w.find(tid("task-run-log-error-message")).text()).toBe("it broke");
		expect(w.find(tid("task-run-log-error-message")).attributes("title")).toBe(
			"it broke",
		);
		expect(w.find(tid("task-run-log-report-bug")).attributes("href")).toBe(
			"https://example.test/bug",
		);
		expect(w.find(tid("task-run-log-error-output")).text()).toContain("trace");
	});

	it("omits optional error parts", async () => {
		const w = mountLog(entry({ result: "failed", error: "it broke" }));
		await flushPromises();
		expect(w.find(tid("task-run-log-report-bug")).exists()).toBe(false);
		expect(w.find(tid("task-run-log-error-output")).exists()).toBe(false);
		w.unmount();
		const ok = mountLog(entry({ result: "succeeded" }));
		await flushPromises();
		expect(ok.find(tid("task-run-log-error")).exists()).toBe(false);
		expect(ok.find(tid("task-run-log-delivery")).exists()).toBe(false);
	});

	it("shows a failed delivery as an alert with a job link", async () => {
		const w = mountLog(
			entry({
				result: "succeeded",
				job: job({
					status: "completed",
					delivery: {
						target: "codeloop",
						status: "failed",
						message: "could not post",
						project: "o/r",
						number: 12,
						owner: "bot",
						at: "2026-11-29T10:02:00Z",
					},
				}),
			}),
		);
		await flushPromises();
		const d = w.find(tid("task-run-log-delivery"));
		expect(d.attributes("data-status")).toBe("failed");
		expect(d.attributes("role")).toBe("alert");
		expect(d.text()).toContain("Delivery failed: could not post");
		const link = w.find(tid("task-run-log-delivery-link"));
		expect(link.attributes("href")).toMatch(
			/^\/agents\/bot\/projects\/.+\/jobs\/12$/,
		);
	});

	it("labels a skipped reply and links an owner-less job to its watch", async () => {
		const w = mountLog(
			entry({
				result: "succeeded",
				job: job({
					status: "completed",
					delivery: {
						target: "codeloop",
						status: "skipped",
						message: "nothing to say",
						project: "o/r",
						number: 3,
						at: "2026-11-29T10:02:00Z",
					},
				}),
			}),
		);
		await flushPromises();
		const d = w.find(tid("task-run-log-delivery"));
		expect(d.attributes("role")).toBeUndefined();
		expect(d.text()).toContain("Skipped reply: nothing to say");
		expect(
			w.find(tid("task-run-log-delivery-link")).attributes("href"),
		).toMatch(/^\/system\/watches\/.+\/jobs\/3$/);
	});

	it("omits the job link for a delivery without a project job", async () => {
		const w = mountLog(
			entry({
				result: "succeeded",
				job: job({
					status: "completed",
					delivery: {
						target: "slack",
						status: "delivered",
						message: "sent",
						at: "2026-11-29T10:02:00Z",
					},
				}),
			}),
		);
		await flushPromises();
		expect(w.find(tid("task-run-log-delivery")).text()).toContain(
			"Delivery delivered: sent",
		);
		expect(w.find(tid("task-run-log-delivery-link")).exists()).toBe(false);
	});
});
