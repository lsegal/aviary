import { describe, expect, it } from "vitest";
import type { UsageSession } from "../stores/usage";
import {
	barHeight,
	deletedTooltip,
	fmtCost,
	fmtCount,
	fmtDuration,
	fmtLines,
	fmtTokens,
	fmtTs,
	heatClass,
	kindLabel,
	nameClass,
	pct,
	sessionLink,
	sessionModel,
	sH,
	showLabel,
	statusDot,
	withSelected,
} from "./usageView";

// #1796: display helpers behind the Usage page.

function session(over: Partial<UsageSession> = {}): UsageSession {
	return {
		session_id: "s1",
		agent_id: "bot",
		model: "anthropic/claude",
		provider: "anthropic",
		input: 0,
		output: 0,
		cache_read: 0,
		cache_write: 0,
		tool_calls: 0,
		messages: 0,
		has_error: false,
		has_throttle: false,
		first_ts: "",
		last_ts: "",
		name: "Session",
		kind: "chat",
		...over,
	};
}

describe("withSelected", () => {
	it("keeps a selected value that is no longer listed", () => {
		expect(withSelected(["a", "b"], "z")).toEqual(["z", "a", "b"]);
	});
	it("leaves the list alone when the value is listed or blank", () => {
		const list = ["a", "b"];
		expect(withSelected(list, "a")).toBe(list);
		expect(withSelected(list, "")).toBe(list);
	});
});

describe("kindLabel", () => {
	it("labels each kind and appends the owner", () => {
		expect(kindLabel(session())).toBe("Chat");
		expect(kindLabel(session({ kind: "job", owner: "repo#1" }))).toBe(
			"Code Loop job · repo#1",
		);
		expect(kindLabel(session({ kind: "workflow" }))).toBe("Workflow");
	});
	it("omits a task's owner, which its name repeats", () => {
		expect(kindLabel(session({ kind: "task", owner: "bot/nightly" }))).toBe(
			"Task",
		);
	});
	it("falls back to the raw kind when unknown", () => {
		expect(kindLabel(session({ kind: "other" as UsageSession["kind"] }))).toBe(
			"other",
		);
	});
});

describe("statusDot and nameClass", () => {
	it("colors errors over throttles over ok", () => {
		expect(statusDot(session({ has_error: true, has_throttle: true }))).toBe(
			"bg-red-500",
		);
		expect(statusDot(session({ has_throttle: true }))).toBe("bg-amber-500");
		expect(statusDot(session())).toBe("bg-green-500");
	});
	it("strikes through deleted session names", () => {
		expect(nameClass(session({ deleted: true }))).toContain("line-through");
		expect(nameClass(session())).not.toContain("line-through");
	});
});

describe("deletedTooltip", () => {
	it("says when the session was deleted", () => {
		const at = "2026-03-04T05:06:00Z";
		const d = new Date(at);
		expect(deletedTooltip(session({ deleted: true, deleted_at: at }))).toBe(
			`Session deleted on ${d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" })} ${d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}`,
		);
	});
	it("falls back without a deletion time", () => {
		expect(deletedTooltip(session({ deleted: true }))).toBe("Session deleted");
	});
});

describe("sessionLink and sessionModel", () => {
	it("links live chats with encoded IDs", () => {
		expect(sessionLink(session({ agent_id: "a b", session_id: "x/y" }))).toBe(
			"/agents/a%20b/chat/x%2Fy",
		);
	});
	it("does not link deleted sessions or non-chats", () => {
		expect(sessionLink(session({ deleted: true }))).toBeNull();
		expect(sessionLink(session({ kind: "job" }))).toBeNull();
	});
	it("labels a blank model like the breakdowns do", () => {
		expect(sessionModel(session())).toBe("anthropic/claude");
		expect(sessionModel(session({ model: "" }))).toBe("Unknown");
		expect(sessionModel(session({ model: "", agent_id: "projects" }))).toBe(
			"Code Loop bookkeeping",
		);
	});
});

describe("number formatting", () => {
	it("formats counts, tokens, costs, and lines", () => {
		expect(fmtCount(12345)).toBe("12,345");
		expect(fmtLines(1000)).toBe("1,000");
		expect(fmtTokens(999)).toBe("999");
		expect(fmtTokens(1500)).toBe("1.5K");
		expect(fmtTokens(2_500_000)).toBe("2.5M");
		expect(fmtCost(1.234)).toBe("$1.23");
		expect(fmtCost(0.00123)).toBe("$0.0012");
	});
	it("formats durations in seconds, minutes, and hours", () => {
		expect(fmtDuration(42_000)).toBe("42s");
		expect(fmtDuration(5 * 60_000)).toBe("5m");
		expect(fmtDuration(125 * 60_000)).toBe("2h 5m");
	});
	it("formats timestamps and blanks", () => {
		expect(fmtTs("")).toBe("-");
		const ts = "2026-01-02T03:04:00Z";
		const d = new Date(ts);
		expect(fmtTs(ts)).toBe(
			`${d.toLocaleDateString(undefined, { month: "short", day: "numeric" })} ${d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}`,
		);
	});
	it("computes percentages, guarding a zero total", () => {
		expect(pct(1, 4)).toBe("25%");
		expect(pct(1, 0)).toBe("0%");
	});
});

describe("charts", () => {
	it("scales bar heights with a 2px floor", () => {
		expect(barHeight(10, [10, 5])).toBe("56px");
		expect(barHeight(5, [10, 5])).toBe("28px");
		expect(barHeight(0, [0, 0])).toBe("2px");
	});
	it("buckets heat by share of the busiest hour", () => {
		expect(heatClass(0, [0, 10])).toBe("bg-gray-100 dark:bg-gray-800");
		expect(heatClass(5, [5, 10])).toBe("bg-blue-400 dark:bg-blue-700");
		expect(heatClass(10, [10])).toBe("bg-red-500");
	});
	it("stacks daily segments that sum to the row height", () => {
		const rows = [
			{ input: 50, output: 25, cache: 25 },
			{ input: 10, output: 0, cache: 0 },
			{ input: 0, output: 0, cache: 0 },
		];
		expect(sH(rows[0], "input", rows)).toBe(40);
		expect(sH(rows[0], "output", rows)).toBe(20);
		expect(sH(rows[0], "cache", rows)).toBe(20);
		expect(sH(rows[1], "input", rows)).toBe(8);
		expect(sH(rows[2], "input", rows)).toBe(0);
	});
	it("thins axis labels on long ranges", () => {
		expect(showLabel(3, 8)).toBe(true);
		expect(showLabel(0, 30)).toBe(true);
		expect(showLabel(29, 30)).toBe(true);
		expect(showLabel(4, 30)).toBe(true);
		expect(showLabel(5, 30)).toBe(false);
	});
});
