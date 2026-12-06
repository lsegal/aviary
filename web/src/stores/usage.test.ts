import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const callTool = vi.fn();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import { localDayBounds } from "../lib/localDates";
import {
	CODE_LOOP_BOOKKEEPING_LABEL,
	SESSIONS_PAGE_SIZE,
	UNKNOWN_LABEL,
	type UsageRecord,
	type UsageSession,
	usageModel,
	usageProvider,
	useUsageStore,
} from "./usage";

function rec(over: Partial<UsageRecord>): UsageRecord {
	return {
		timestamp: "2026-11-20T10:00:00Z",
		session_id: "s1",
		agent_id: "Aviary",
		model: "",
		provider: "",
		input_tokens: 0,
		output_tokens: 0,
		...over,
	};
}

async function load(records: UsageRecord[]) {
	callTool.mockResolvedValueOnce(JSON.stringify(records));
	const store = useUsageStore();
	await store.fetch();
	return store;
}

// #1470: the Usage page's Top Models and Top Providers cards showed nameless
// "0" rows and split one model into "opus" and "claude/opus".
describe("usage breakdowns", () => {
	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
	});

	it("names a model provider/model and its provider from either form", () => {
		expect(usageModel({ model: "opus", provider: "claude" })).toBe(
			"claude/opus",
		);
		expect(usageModel({ model: "claude/opus", provider: "claude" })).toBe(
			"claude/opus",
		);
		expect(usageModel({ model: "claude", provider: "claude" })).toBe("claude");
		expect(usageProvider({ model: "codex/gpt-5", provider: "" })).toBe("codex");
	});

	it("merges bare and provider/model names into one row", async () => {
		const store = await load([
			rec({
				agent_id: "projects",
				model: "opus",
				provider: "claude",
				input_tokens: 600,
				output_tokens: 100,
				cost_usd: 1,
			}),
			rec({
				model: "claude/opus",
				provider: "claude",
				input_tokens: 200,
				output_tokens: 100,
				cost_usd: 0.5,
			}),
			rec({
				model: "codex/gpt-5",
				provider: "codex",
				input_tokens: 50,
				output_tokens: 50,
			}),
		]);
		expect(store.topModels).toEqual([
			{ name: "claude/opus", tokens: 1000, cost: 1.5 },
			{ name: "codex/gpt-5", tokens: 100, cost: null },
		]);
		// Each provider's model rows add up to its provider row.
		expect(store.topProviders).toEqual([
			{ name: "claude", tokens: 1000, cost: 1.5 },
			{ name: "codex", tokens: 100, cost: null },
		]);
	});

	it("gives no row to records that spent no tokens", async () => {
		const store = await load([
			rec({ model: "claude/opus", provider: "claude", input_tokens: 10 }),
			// A failed task editor analysis, Code Loop bookkeeping, and a
			// delivery log name no model and spend no tokens.
			rec({ has_error: true }),
			rec({ agent_id: "projects", project: { issue: "o/r#1" } }),
			rec({
				agent_id: "worker",
				delivery: { target: "slack", status: "ok", message: "" },
			}),
		]);
		expect(store.topModels.map((m) => m.name)).toEqual(["claude/opus"]);
		expect(store.topProviders.map((m) => m.name)).toEqual(["claude"]);
		expect(store.topAgents.map((m) => m.name)).toEqual(["Aviary"]);
		for (const list of [store.topModels, store.topProviders]) {
			expect(list.every((m) => m.name && m.tokens > 0)).toBe(true);
		}
	});

	it("labels token use with a blank model instead of a nameless row", async () => {
		const store = await load([
			rec({ agent_id: "projects", input_tokens: 5 }),
			rec({ session_id: "s2", input_tokens: 3 }),
		]);
		expect(store.topModels.map((m) => m.name)).toEqual([
			CODE_LOOP_BOOKKEEPING_LABEL,
			UNKNOWN_LABEL,
		]);
		expect(store.topProviders.map((m) => m.name)).toEqual([
			CODE_LOOP_BOOKKEEPING_LABEL,
			UNKNOWN_LABEL,
		]);
	});

	it("has no rows when no record in range spent tokens", async () => {
		const store = await load([rec({ has_error: true })]);
		expect(store.topModels).toEqual([]);
		expect(store.topProviders).toEqual([]);
		expect(store.topAgents).toEqual([]);
	});
});

// #2323: presets, the pickers, the requested range and the daily chart used
// UTC calendar dates while records are stamped in local time.
describe("usage dates are the viewer's local days", () => {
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

	const issueRecords = [
		rec({ timestamp: "2026-12-03T10:00:00-08:00", input_tokens: 100 }),
		rec({ timestamp: "2026-12-03T20:00:00-08:00", input_tokens: 200 }),
		rec({ timestamp: "2026-12-04T03:00:00-08:00", input_tokens: 300 }),
		rec({ timestamp: "2026-12-04T17:00:00-08:00", input_tokens: 400 }),
	];

	it("picks today's local date in the evening west of UTC", async () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		const store = useUsageStore();
		store.setPreset(0);
		expect(store.startDate).toBe("2026-12-04");
		expect(store.endDate).toBe("2026-12-04");
		expect(callTool).toHaveBeenCalledWith(
			"usage_query",
			expect.objectContaining({
				start: "2026-12-04T00:00:00-08:00",
				end: "2026-12-05T00:00:00-08:00",
			}),
		);
	});

	it("picks today's local date in the morning east of UTC", () => {
		process.env.TZ = "Asia/Tokyo";
		vi.setSystemTime(new Date("2026-12-05T08:00:00+09:00"));
		const store = useUsageStore();
		store.setPreset(0);
		expect(store.startDate).toBe("2026-12-05");
		expect(callTool).toHaveBeenCalledWith(
			"usage_query",
			expect.objectContaining({
				start: "2026-12-05T00:00:00+09:00",
				end: "2026-12-06T00:00:00+09:00",
			}),
		);
	});

	it("covers exactly the last 7 and 30 days including today", () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		const store = useUsageStore();
		expect(store.startDate).toBe("2026-11-28");
		store.setPreset(7);
		expect(store.startDate).toBe("2026-11-28");
		expect(store.endDate).toBe("2026-12-04");
		store.setPreset(30);
		expect(store.startDate).toBe("2026-11-05");
	});

	it("charts every counted record under its local date", async () => {
		process.env.TZ = "America/Los_Angeles";
		vi.setSystemTime(new Date("2026-12-04T17:30:00-08:00"));
		// A record stamped in another offset still charts under the viewer's
		// date: 01:00Z on Dec 5 is 17:00 on Dec 4 in Los Angeles.
		const store = await load([
			...issueRecords,
			rec({ timestamp: "2026-12-05T01:00:00Z", input_tokens: 50 }),
		]);
		store.startDate = "2026-12-03";
		store.endDate = "2026-12-04";
		expect(store.byDay.map((d) => [d.date, d.input])).toEqual([
			["2026-12-03", 300],
			["2026-12-04", 750],
		]);
		const charted = store.byDay.reduce((n, d) => n + d.input, 0);
		expect(charted).toBe(store.totalInput);
	});

	it("passes values that are not dates through", () => {
		expect(localDayBounds("", "")).toEqual({ start: "", end: "" });
	});
});

function session(over: Partial<UsageSession>): UsageSession {
	return {
		session_id: "s1",
		agent_id: "Aviary",
		model: "claude/opus",
		provider: "claude",
		input: 0,
		output: 0,
		cache_read: 0,
		cache_write: 0,
		tool_calls: 0,
		messages: 1,
		has_error: false,
		has_throttle: false,
		first_ts: "2026-11-20T10:00:00Z",
		last_ts: "2026-11-20T10:00:00Z",
		name: "Chat",
		kind: "chat",
		...over,
	};
}

// Answers each MCP tool with its own payload, so fetch() sees both the
// records and the Sessions page.
function serve(
	records: UsageRecord[],
	page: Partial<{
		sessions: UsageSession[];
		total: number;
		agents: string[];
		models: string[];
	}> = {},
) {
	callTool.mockImplementation(async (name: string) =>
		name === "usage_sessions"
			? JSON.stringify({ offset: 0, limit: SESSIONS_PAGE_SIZE, ...page })
			: JSON.stringify(records),
	);
}

function lastArgs(tool: string): Record<string, unknown> {
	const calls = callTool.mock.calls.filter(([name]) => name === tool);
	return calls[calls.length - 1]?.[1];
}

describe("usage sessions list", () => {
	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
	});

	it("loads a page of sessions and the filter options", async () => {
		serve([], {
			sessions: [session({ session_id: "a" }), session({ session_id: "b" })],
			total: 120,
			agents: ["Aviary", "worker"],
			models: ["claude/opus"],
		});
		const store = useUsageStore();
		await store.fetch();
		expect(store.sessions.map((s) => s.session_id)).toEqual(["a", "b"]);
		expect(store.sessionTotal).toBe(120);
		expect(store.sessionCount).toBe(120);
		expect(store.agentOptions).toEqual(["Aviary", "worker"]);
		expect(store.modelOptions).toEqual(["claude/opus"]);
		expect(store.sessionsLoading).toBe(false);
		expect(lastArgs("usage_sessions")).toMatchObject({
			sort: "last",
			order: "desc",
			limit: SESSIONS_PAGE_SIZE,
			offset: 0,
		});
	});

	it("treats missing page fields as empty", async () => {
		serve([]);
		const store = useUsageStore();
		await store.fetchSessions();
		expect(store.sessions).toEqual([]);
		expect(store.sessionTotal).toBe(0);
		expect(store.agentOptions).toEqual([]);
		expect(store.modelOptions).toEqual([]);
	});

	it("reports a failed sessions request and stops loading", async () => {
		callTool.mockRejectedValueOnce(new Error("sessions down"));
		const store = useUsageStore();
		await store.fetchSessions();
		expect(store.error).toBe("sessions down");
		expect(store.sessionsLoading).toBe(false);
		callTool.mockRejectedValueOnce("plain failure");
		await store.fetchSessions();
		expect(store.error).toBe("plain failure");
	});

	it("sends only the filters that narrow the range", async () => {
		serve([]);
		const store = useUsageStore();
		await store.fetch();
		const plain = lastArgs("usage_query");
		expect(Object.keys(plain).sort()).toEqual(["end", "start"]);

		store.agentFilter = "worker";
		store.modelFilter = "claude/opus";
		store.statusFilter = "error";
		store.deletedFilter = "only";
		store.offset = 100;
		await store.applyFilters();
		expect(store.offset).toBe(0);
		for (const tool of ["usage_query", "usage_sessions"]) {
			expect(lastArgs(tool)).toMatchObject({
				agent: "worker",
				model: "claude/opus",
				status: "error",
				deleted: "only",
			});
		}
		expect(lastArgs("usage_sessions")).toMatchObject({ offset: 0 });
	});

	it("sorts text columns ascending, numbers descending, and flips on repeat", async () => {
		serve([]);
		const store = useUsageStore();
		store.offset = 50;
		await store.sortBy("name");
		expect([store.sort, store.order, store.offset]).toEqual(["name", "asc", 0]);
		await store.sortBy("name");
		expect(store.order).toBe("desc");
		await store.sortBy("name");
		expect(store.order).toBe("asc");
		for (const col of ["agent", "model"] as const) {
			await store.sortBy(col);
			expect([store.sort, store.order]).toEqual([col, "asc"]);
		}
		for (const col of ["tokens", "tools", "last"] as const) {
			await store.sortBy(col);
			expect([store.sort, store.order]).toEqual([col, "desc"]);
		}
		expect(lastArgs("usage_sessions")).toMatchObject({
			sort: "last",
			order: "desc",
		});
	});

	it("clamps paging to the pages that exist", async () => {
		serve([], { total: 120 });
		const store = useUsageStore();
		await store.fetchSessions();
		await store.goToPage(1);
		expect(store.offset).toBe(SESSIONS_PAGE_SIZE);
		expect(lastArgs("usage_sessions")).toMatchObject({
			offset: SESSIONS_PAGE_SIZE,
		});
		await store.goToPage(9);
		expect(store.offset).toBe(2 * SESSIONS_PAGE_SIZE);
		await store.goToPage(-3);
		expect(store.offset).toBe(0);
	});

	it("stays on the first page when there are no sessions", async () => {
		serve([], { total: 0 });
		const store = useUsageStore();
		await store.fetchSessions();
		await store.goToPage(4);
		expect(store.offset).toBe(0);
	});
});

describe("usage totals", () => {
	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
	});

	it("is all zero with no cost before anything loads", () => {
		const store = useUsageStore();
		expect(store.totalTokens).toBe(0);
		expect(store.totalCost).toBeNull();
		expect(store.avgTokensPerMsg).toBe(0);
		expect(store.errorRate).toBe(0);
		expect(store.throttleRate).toBe(0);
		expect(store.cacheHitRate).toBe(0);
		expect(store.byDayOfWeek).toEqual(Array(7).fill(0));
		expect(store.byHour).toEqual(Array(24).fill(0));
	});

	it("totals tokens, cost, tool calls, errors and throttles", async () => {
		serve([
			rec({
				input_tokens: 100,
				output_tokens: 50,
				cache_read_tokens: 300,
				cache_write_tokens: 20,
				tool_calls: 2,
				cost_usd: 0.25,
			}),
			rec({
				input_tokens: 200,
				output_tokens: 25,
				tool_calls: 1,
				has_error: true,
				cost_usd: 0.5,
			}),
			rec({ input_tokens: 0, output_tokens: 0, has_throttle: true }),
			rec({ has_error: true, has_throttle: true }),
			// Project and delivery records are not messages.
			rec({ project: { issue: "o/r#1", duration_ms: 5 } }),
			rec({ delivery: { target: "slack", status: "ok", message: "" } }),
		]);
		const store = useUsageStore();
		await store.fetch();
		expect(store.records).toHaveLength(4);
		expect(store.projectRecords).toHaveLength(1);
		expect(store.totalInput).toBe(300);
		expect(store.totalOutput).toBe(75);
		expect(store.totalTokens).toBe(375);
		expect(store.totalCacheRead).toBe(300);
		expect(store.totalCacheWrite).toBe(20);
		expect(store.totalCost).toBeCloseTo(0.75);
		expect(store.totalMessages).toBe(4);
		expect(store.totalToolCalls).toBe(3);
		expect(store.totalErrors).toBe(2);
		expect(store.totalThrottles).toBe(2);
		expect(store.avgTokensPerMsg).toBe(94);
		expect(store.errorRate).toBe(50);
		expect(store.throttleRate).toBe(50);
		expect(store.cacheHitRate).toBe(50);
	});

	it("keeps the cost null when no record carries one", async () => {
		serve([rec({ input_tokens: 10 }), rec({ cost_usd: 0 })]);
		const store = useUsageStore();
		await store.fetch();
		expect(store.totalCost).toBeNull();
	});

	it("reports a failed query and clears the loading state", async () => {
		callTool.mockImplementation(async (name: string) => {
			if (name === "usage_query") throw new Error("query failed");
			return "{}";
		});
		const store = useUsageStore();
		await store.fetch();
		expect(store.error).toBe("query failed");
		expect(store.loading).toBe(false);
		expect(store.records).toEqual([]);
	});

	it("clears an earlier error on the next successful load", async () => {
		callTool.mockRejectedValue("offline");
		const store = useUsageStore();
		await store.fetch();
		expect(store.error).toBe("offline");
		serve([rec({ input_tokens: 1 })]);
		await store.fetch();
		expect(store.error).toBeNull();
		expect(store.totalInput).toBe(1);
	});

	it("tallies only the five biggest rows", async () => {
		serve(
			[1, 2, 3, 4, 5, 6].map((n) =>
				rec({ agent_id: `agent${n}`, input_tokens: n * 10 }),
			),
		);
		const store = useUsageStore();
		await store.fetch();
		expect(store.topAgents.map((a) => a.name)).toEqual([
			"agent6",
			"agent5",
			"agent4",
			"agent3",
			"agent2",
		]);
	});
});

describe("usage activity by time", () => {
	const origTZ = process.env.TZ;

	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
		process.env.TZ = "UTC";
	});

	afterEach(() => {
		process.env.TZ = origTZ;
	});

	it("buckets tokens by local weekday and hour", async () => {
		serve([
			// 2026-11-16 is a Monday.
			rec({
				timestamp: "2026-11-16T09:15:00Z",
				input_tokens: 10,
				output_tokens: 5,
			}),
			rec({ timestamp: "2026-11-16T09:45:00Z", input_tokens: 20 }),
			rec({ timestamp: "2026-11-22T23:00:00Z", output_tokens: 7 }),
		]);
		const store = useUsageStore();
		await store.fetch();
		const week = Array(7).fill(0);
		week[1] = 35;
		week[0] = 7;
		expect(store.byDayOfWeek).toEqual(week);
		const hours = Array(24).fill(0);
		hours[9] = 35;
		hours[23] = 7;
		expect(store.byHour).toEqual(hours);
	});
});

describe("usage projects summary", () => {
	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
	});

	function project(
		issue: string,
		timestamp: string,
		over: Partial<NonNullable<UsageRecord["project"]>> = {},
	) {
		return rec({
			agent_id: "projects",
			timestamp,
			project: { issue, ...over },
		});
	}

	it("counts issues, merges, failures, wall time and diff size", async () => {
		serve([
			project("o/a#1", "2026-11-20T01:00:00Z", { duration_ms: 1000 }),
			project("o/a#1", "2026-11-20T02:00:00Z", {
				outcome: "merged",
				additions: 10,
				deletions: 4,
			}),
			// A later failure does not undo a merge in range.
			project("o/a#1", "2026-11-20T03:00:00Z", { outcome: "failed" }),
			project("o/a#2", "2026-11-20T01:00:00Z", {
				outcome: "failed",
				duration_ms: 500,
			}),
			// Out-of-order records: the latest outcome is the merge.
			project("o/b#3", "2026-11-20T05:00:00Z", { outcome: "merged" }),
			project("o/b#3", "2026-11-20T04:00:00Z", { outcome: "failed" }),
			// A failure followed by a later success-free run still fails.
			project("o/b#4", "2026-11-20T01:00:00Z", { outcome: "failed" }),
			project("o/b#4", "2026-11-20T02:00:00Z", { duration_ms: 250 }),
			rec({ input_tokens: 99 }),
		]);
		const store = useUsageStore();
		await store.fetch();
		expect(store.projectSummary).toEqual({
			issues: 4,
			merged: 2,
			failed: 2,
			wallMs: 1750,
			additions: 10,
			deletions: 4,
		});
		expect(store.projectBreakdown).toEqual([
			{
				name: "o/a",
				issues: 2,
				merged: 1,
				failed: 1,
				wallMs: 1500,
				additions: 10,
				deletions: 4,
			},
			{
				name: "o/b",
				issues: 2,
				merged: 1,
				failed: 1,
				wallMs: 250,
				additions: 0,
				deletions: 0,
			},
		]);
	});

	it("does not fail an issue whose latest outcome merged", async () => {
		serve([
			project("o/a#1", "2026-11-20T01:00:00Z", { outcome: "failed" }),
			project("o/a#1", "2026-11-20T02:00:00Z", { outcome: "merged" }),
		]);
		const store = useUsageStore();
		await store.fetch();
		expect(store.projectSummary).toMatchObject({
			issues: 1,
			merged: 1,
			failed: 0,
		});
	});

	it("is empty without project records", async () => {
		serve([rec({ input_tokens: 5 })]);
		const store = useUsageStore();
		await store.fetch();
		expect(store.projectSummary).toEqual({
			issues: 0,
			merged: 0,
			failed: 0,
			wallMs: 0,
			additions: 0,
			deletions: 0,
		});
		expect(store.projectBreakdown).toEqual([]);
	});
});
