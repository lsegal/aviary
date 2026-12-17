import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const callTool = vi.fn();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import { type Job, useJobsStore } from "./jobs";

function job(id: string, created_at: string, status: Job["status"]): Job {
	return {
		id,
		task_id: "bot/daily",
		agent_id: "bot",
		prompt: "run",
		status,
		attempts: 1,
		max_retries: 1,
		created_at,
		updated_at: created_at,
	};
}

// #2331: presets, the pickers, the requested range and the daily chart used
// UTC calendar dates while the viewer picks and reads local days.
describe("tasks overview dates are the viewer's local days", () => {
	const origTZ = process.env.TZ;

	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
		callTool.mockResolvedValue("[]");
		vi.useFakeTimers();
	});

	afterEach(() => {
		vi.useRealTimers();
		process.env.TZ = origTZ;
	});

	function lastArgs(tool: string) {
		const calls = callTool.mock.calls.filter(([name]) => name === tool);
		return calls[calls.length - 1]?.[1];
	}

	it("picks today's local date in the evening west of UTC", async () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		const store = useJobsStore();
		store.setAgent("bot");
		store.setPreset(0);
		await vi.runAllTimersAsync();
		expect(store.startDate).toBe("2026-12-04");
		expect(store.endDate).toBe("2026-12-04");
		const range = {
			start: "2026-12-04T00:00:00-08:00",
			end: "2026-12-05T00:00:00-08:00",
		};
		expect(lastArgs("job_query")).toEqual({ ...range, agent: "bot" });
		expect(lastArgs("task_compile_query")).toEqual({ ...range, agent: "bot" });
	});

	it("picks today's local date in the morning east of UTC", async () => {
		process.env.TZ = "Asia/Tokyo";
		vi.setSystemTime(new Date("2026-12-05T08:00:00+09:00"));
		const store = useJobsStore();
		store.setAgent("bot");
		store.setPreset(0);
		await vi.runAllTimersAsync();
		expect(store.startDate).toBe("2026-12-05");
		expect(store.endDate).toBe("2026-12-05");
		expect(lastArgs("job_query")).toEqual({
			start: "2026-12-05T00:00:00+09:00",
			end: "2026-12-06T00:00:00+09:00",
			agent: "bot",
		});
	});

	it("sends picked dates as local-day bounds", async () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		const store = useJobsStore();
		store.setAgent("bot");
		store.startDate = "2026-12-01";
		store.endDate = "2026-12-03";
		await store.fetch();
		expect(lastArgs("job_query")).toEqual({
			start: "2026-12-01T00:00:00-08:00",
			end: "2026-12-04T00:00:00-08:00",
			agent: "bot",
		});
	});

	it("covers exactly the last 7 and 30 days including today", () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		const store = useJobsStore();
		expect(store.startDate).toBe("2026-11-28");
		expect(store.endDate).toBe("2026-12-04");
		store.setPreset(7);
		expect(store.startDate).toBe("2026-11-28");
		expect(store.endDate).toBe("2026-12-04");
		expect(store.byDay).toHaveLength(7);
		store.setPreset(30);
		expect(store.startDate).toBe("2026-11-05");
		expect(store.byDay).toHaveLength(30);
	});

	it("charts every counted job under its local date", async () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		// Jobs are stamped in UTC: 01:00Z on Dec 5 is 17:00 on Dec 4 in Los
		// Angeles, and 04:00Z on Dec 4 is 20:00 on Dec 3.
		callTool.mockImplementation(async (name: string) =>
			name === "job_query"
				? JSON.stringify([
						job("j1", "2026-12-03T18:00:00Z", "completed"),
						job("j2", "2026-12-04T04:00:00Z", "failed"),
						job("j3", "2026-12-04T11:00:00Z", "completed"),
						job("j4", "2026-12-05T01:00:00Z", "in_progress"),
					])
				: "[]",
		);
		const store = useJobsStore();
		store.setAgent("bot");
		store.startDate = "2026-12-03";
		store.endDate = "2026-12-04";
		await store.fetch();
		expect(store.byDay).toEqual([
			{ date: "2026-12-03", completed: 1, failed: 1, running: 0 },
			{ date: "2026-12-04", completed: 1, failed: 0, running: 1 },
		]);
		const charted = store.byDay.reduce(
			(n, d) => n + d.completed + d.failed + d.running,
			0,
		);
		expect(charted).toBe(store.jobs.length);
	});
});

describe("jobs store agent switching and failures", () => {
	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
	});

	/** A callTool result the test resolves by hand. */
	function deferred() {
		let resolve!: (v: string) => void;
		const promise = new Promise<string>((r) => {
			resolve = r;
		});
		return { promise, resolve };
	}

	it("keeps the runs when the same agent is set again", async () => {
		callTool.mockResolvedValue(
			JSON.stringify([job("j1", "2026-12-04T11:00:00Z", "completed")]),
		);
		const store = useJobsStore();
		store.setAgent("bot");
		await store.fetch();
		expect(callTool).toHaveBeenCalledTimes(1);
		store.setAgent("bot");
		expect(store.agent).toBe("bot");
		expect(store.jobs.map((j) => j.id)).toEqual(["j1"]);
		expect(callTool).toHaveBeenCalledTimes(1);
	});

	it("drops a jobs response for an agent switched away from", async () => {
		const pending = deferred();
		callTool.mockReturnValueOnce(pending.promise);
		const store = useJobsStore();
		store.setAgent("bot");
		const done = store.fetch();
		store.setAgent("other");
		pending.resolve(
			JSON.stringify([job("j1", "2026-12-04T11:00:00Z", "completed")]),
		);
		await done;
		expect(store.agent).toBe("other");
		expect(store.jobs).toEqual([]);
		expect(store.loading).toBe(false);
	});

	it("keeps the agent's task compiles newest first", async () => {
		const compile = (id: string, agent_id: string, created_at: string) => ({
			id,
			agent_id,
			status: "succeeded",
			created_at,
			updated_at: created_at,
		});
		callTool.mockResolvedValueOnce(
			JSON.stringify([
				compile("c1", "bot", "2026-12-03T11:00:00Z"),
				compile("c2", "other", "2026-12-04T11:00:00Z"),
				compile("c3", "bot", "2026-12-05T11:00:00Z"),
			]),
		);
		const store = useJobsStore();
		store.setAgent("bot");
		await store.fetchTaskCompiles();
		expect(store.taskCompiles.map((c) => c.id)).toEqual(["c3", "c1"]);
	});

	it("drops a task compiles response for an agent switched away from", async () => {
		const pending = deferred();
		callTool.mockReturnValueOnce(pending.promise);
		const store = useJobsStore();
		store.setAgent("bot");
		const done = store.fetchTaskCompiles();
		store.setAgent("other");
		pending.resolve(
			JSON.stringify([
				{
					id: "c1",
					agent_id: "bot",
					status: "succeeded",
					created_at: "2026-12-04T11:00:00Z",
					updated_at: "2026-12-04T11:00:00Z",
				},
			]),
		);
		await done;
		expect(store.taskCompiles).toEqual([]);
		expect(store.compilesLoading).toBe(false);
	});

	it.each([
		["an Error", new Error("boom"), "boom"],
		["a string", "plain failure", "plain failure"],
	])("stores %s thrown by the jobs fetch", async (_, thrown, message) => {
		callTool.mockRejectedValueOnce(thrown);
		const store = useJobsStore();
		store.setAgent("bot");
		await store.fetch();
		expect(store.error).toBe(message);
		expect(store.loading).toBe(false);
	});

	it.each([
		["an Error", new Error("no logs"), "Error: no logs"],
		["a string", "gone", "Error: gone"],
	])(
		"returns an error string when job_logs throws %s",
		async (_, thrown, text) => {
			callTool.mockRejectedValueOnce(thrown);
			const store = useJobsStore();
			await expect(store.fetchLogs("j1")).resolves.toBe(text);
			expect(callTool).toHaveBeenCalledWith("job_logs", { id: "j1" });
		},
	);

	it.each([
		["an Error", new Error("no session"), "no session"],
		["a string", "unreachable", "unreachable"],
	])(
		"returns no session messages when the fetch throws %s",
		async (_, thrown, message) => {
			callTool.mockRejectedValueOnce(thrown);
			const store = useJobsStore();
			await expect(store.fetchSessionMessages("bot", "s1")).resolves.toEqual(
				[],
			);
			expect(store.error).toBe(message);
		},
	);
});
