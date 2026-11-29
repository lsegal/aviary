// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, type Ref, ref } from "vue";
import type { Job } from "../stores/jobs";
import { useWorkflowStatus, workflowStatuses } from "./useWorkflowStatus";

const mocks = vi.hoisted(() => ({
	callTool: vi.fn<(name: string, args: unknown) => Promise<string>>(),
}));
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool: mocks.callTool }) }));

function job(over: Partial<Job>): Job {
	return {
		id: over.id ?? "j",
		task_id: "a/t",
		agent_id: "a",
		prompt: "",
		status: "pending",
		attempts: 0,
		max_retries: 0,
		created_at: "2026-11-01T00:00:00Z",
		updated_at: "2026-11-01T00:00:00Z",
		...over,
	};
}

describe("workflowStatuses", () => {
	it("returns an empty map for no jobs", () => {
		expect(workflowStatuses([]).size).toBe(0);
	});

	it("marks a workflow running while a run is in progress", () => {
		const s = workflowStatuses([job({ status: "in_progress" })]);
		expect(s.get("a/t")).toEqual({ activity: "running" });
	});

	it("marks a queued run as triggering", () => {
		const s = workflowStatuses([job({ status: "pending" })]);
		expect(s.get("a/t")?.activity).toBe("triggering");
	});

	it("does not let a later queued run override running", () => {
		const s = workflowStatuses([
			job({ status: "pending", created_at: "2026-11-01T00:00:02Z" }),
			job({ status: "in_progress", created_at: "2026-11-01T00:00:01Z" }),
		]);
		expect(s.get("a/t")?.activity).toBe("running");
	});

	it("records a succeeded run", () => {
		const s = workflowStatuses([
			job({ status: "completed", updated_at: "2026-11-02T00:00:00Z" }),
		]);
		expect(s.get("a/t")).toEqual({
			activity: "idle",
			last: "succeeded",
			lastAt: "2026-11-02T00:00:00Z",
			lastSkipReason: undefined,
		});
	});

	it("records a failed run, ignoring any skipped delivery", () => {
		const s = workflowStatuses([
			job({
				status: "failed",
				delivery: { status: "skipped", message: "nope" } as Job["delivery"],
			}),
		]);
		expect(s.get("a/t")?.last).toBe("failed");
		expect(s.get("a/t")?.lastSkipReason).toBeUndefined();
	});

	it("records a run whose script failed as fallback", () => {
		const s = workflowStatuses([
			job({ status: "completed", script_error: "boom" }),
		]);
		expect(s.get("a/t")?.last).toBe("fallback");
	});

	it("records a run that chose not to reply with its reason", () => {
		const s = workflowStatuses([
			job({
				status: "completed",
				delivery: {
					status: "skipped",
					message: "nothing new",
				} as Job["delivery"],
			}),
		]);
		expect(s.get("a/t")).toMatchObject({
			last: "no_reply",
			lastSkipReason: "nothing new",
		});
	});

	it("orders runs by created_at so the newest finished run wins", () => {
		const s = workflowStatuses([
			job({
				status: "completed",
				created_at: "2026-11-01T00:00:03Z",
				updated_at: "late",
			}),
			job({
				status: "failed",
				created_at: "2026-11-01T00:00:01Z",
				updated_at: "early",
			}),
		]);
		expect(s.get("a/t")).toMatchObject({ last: "succeeded", lastAt: "late" });
	});

	it("keys statuses by task and ignores canceled runs", () => {
		const s = workflowStatuses([
			job({ task_id: "a/x", status: "canceled" }),
			job({ task_id: "a/y", status: "in_progress" }),
		]);
		expect(s.get("a/x")).toEqual({ activity: "idle" });
		expect(s.get("a/y")?.activity).toBe("running");
	});
});

type Api = ReturnType<typeof useWorkflowStatus>;

describe("useWorkflowStatus", () => {
	let wrapper: VueWrapper | undefined;
	let visibility: DocumentVisibilityState;

	function host(agent: Ref<string>): Api {
		let api: Api | undefined;
		wrapper = mount(
			defineComponent({
				setup() {
					api = useWorkflowStatus(agent);
					return () => h("div");
				},
			}),
		);
		if (!api) throw new Error("composable not set up");
		return api;
	}

	function reply(jobs: Job[] | null | string) {
		return typeof jobs === "string" ? jobs : JSON.stringify(jobs);
	}

	beforeEach(() => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-11-29T12:00:00"));
		mocks.callTool.mockReset();
		mocks.callTool.mockResolvedValue(reply([]));
		visibility = "visible";
		vi.spyOn(document, "visibilityState", "get").mockImplementation(
			() => visibility,
		);
	});

	afterEach(() => {
		wrapper?.unmount();
		wrapper = undefined;
		vi.useRealTimers();
		vi.restoreAllMocks();
	});

	it("defaults to idle before any runs load", () => {
		mocks.callTool.mockReturnValue(new Promise(() => {}));
		const api = host(ref("a"));
		expect(api.statusOf("t")).toEqual({ activity: "idle" });
	});

	it("queries the last 7 days of jobs for the agent on mount", async () => {
		mocks.callTool.mockResolvedValue(reply([job({ status: "in_progress" })]));
		const api = host(ref("a"));
		await flushPromises();
		expect(mocks.callTool).toHaveBeenCalledWith("job_query", {
			agent: "a",
			start: "2026-11-22",
			end: "2026-11-29",
		});
		expect(api.statusOf("t").activity).toBe("running");
		expect(api.statusOf("other")).toEqual({ activity: "idle" });
	});

	it("skips the call when no agent is set", async () => {
		const api = host(ref(""));
		await api.refresh();
		await flushPromises();
		expect(mocks.callTool).not.toHaveBeenCalled();
	});

	it("treats an empty or unparsable reply as no jobs", async () => {
		mocks.callTool.mockResolvedValue(reply([job({ status: "pending" })]));
		const api = host(ref("a"));
		await flushPromises();
		expect(api.statusOf("t").activity).toBe("triggering");
		mocks.callTool.mockResolvedValue("");
		await api.refresh();
		expect(api.statusOf("t")).toEqual({ activity: "idle" });
	});

	it("keeps the previous state when a refresh fails", async () => {
		mocks.callTool.mockResolvedValue(reply([job({ status: "completed" })]));
		const api = host(ref("a"));
		await flushPromises();
		mocks.callTool.mockRejectedValue(new Error("offline"));
		await expect(api.refresh()).resolves.toBeUndefined();
		expect(api.statusOf("t").last).toBe("succeeded");
	});

	it("clears runs and refetches when the agent changes", async () => {
		mocks.callTool.mockResolvedValue(reply([job({ status: "in_progress" })]));
		const agent = ref("a");
		const api = host(agent);
		await flushPromises();
		mocks.callTool.mockResolvedValue(
			reply([job({ task_id: "b/t", agent_id: "b", status: "completed" })]),
		);
		agent.value = "b";
		await flushPromises();
		expect(mocks.callTool).toHaveBeenLastCalledWith(
			"job_query",
			expect.objectContaining({ agent: "b" }),
		);
		expect(api.statusOf("t").last).toBe("succeeded");
	});

	it("drops a stale response that arrives after the agent changed", async () => {
		let resolveA: (v: string) => void = () => {};
		mocks.callTool.mockReturnValueOnce(
			new Promise<string>((r) => {
				resolveA = r;
			}),
		);
		const agent = ref("a");
		const api = host(agent);
		mocks.callTool.mockResolvedValue(reply([]));
		agent.value = "b";
		await flushPromises();
		resolveA(
			reply([job({ task_id: "b/t", agent_id: "a", status: "in_progress" })]),
		);
		await flushPromises();
		expect(api.statusOf("t")).toEqual({ activity: "idle" });
	});

	it("polls every 2 s while a run is active", async () => {
		mocks.callTool.mockResolvedValue(reply([job({ status: "in_progress" })]));
		host(ref("a"));
		await flushPromises();
		expect(mocks.callTool).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1_999);
		expect(mocks.callTool).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(mocks.callTool).toHaveBeenCalledTimes(2);
		await vi.advanceTimersByTimeAsync(2_000);
		expect(mocks.callTool).toHaveBeenCalledTimes(3);
	});

	it("polls every 10 s when idle", async () => {
		host(ref("a"));
		await flushPromises();
		await vi.advanceTimersByTimeAsync(9_999);
		expect(mocks.callTool).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(mocks.callTool).toHaveBeenCalledTimes(2);
	});

	it("skips refreshing while the document is hidden but keeps polling", async () => {
		host(ref("a"));
		await flushPromises();
		visibility = "hidden";
		await vi.advanceTimersByTimeAsync(20_000);
		expect(mocks.callTool).toHaveBeenCalledTimes(1);
		visibility = "visible";
		await vi.advanceTimersByTimeAsync(10_000);
		expect(mocks.callTool).toHaveBeenCalledTimes(2);
	});

	it("stops polling on unmount", async () => {
		host(ref("a"));
		await flushPromises();
		wrapper?.unmount();
		wrapper = undefined;
		await vi.advanceTimersByTimeAsync(60_000);
		expect(mocks.callTool).toHaveBeenCalledTimes(1);
	});
});
