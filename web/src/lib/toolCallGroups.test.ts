import { describe, expect, it } from "vitest";
import {
	formatClock,
	formatDuration,
	groupToolCalls,
	type ToolCallEntry,
	timeMs,
	toolActivityLabel,
	toolCallsStatus,
	toolRuns,
} from "./toolCallGroups";

// #2720: grouping tool calls for display.

function call(
	key: string,
	name: string,
	extra: Partial<ToolCallEntry> = {},
): ToolCallEntry {
	return { key, name, pending: false, ...extra };
}

describe("toolRuns", () => {
	it("joins consecutive calls to one tool and splits on anything else", () => {
		const items = ["a:Read", "b:Read", "c:Bash", "text", "d:Bash", "e:Bash"];
		const runs = toolRuns(items, (i) => i.split(":")[1]);
		expect(runs).toEqual([
			{ kind: "tools", name: "Read", items: ["a:Read", "b:Read"] },
			{ kind: "tools", name: "Bash", items: ["c:Bash"] },
			{ kind: "item", item: "text" },
			{ kind: "tools", name: "Bash", items: ["d:Bash", "e:Bash"] },
		]);
	});

	it("groups calls by consecutive tool", () => {
		const groups = groupToolCalls([
			call("1", "a"),
			call("2", "a"),
			call("3", "b"),
			call("4", "a"),
		]);
		expect(groups.map((g) => g.map((c) => c.key))).toEqual([
			["1", "2"],
			["3"],
			["4"],
		]);
	});
});

describe("toolCallsStatus", () => {
	it("is succeeded when every call succeeded", () => {
		expect(toolCallsStatus([call("1", "a"), call("2", "a")])).toEqual({
			state: "succeeded",
			total: 2,
			running: 0,
			failed: 0,
		});
	});

	it("is failed with a count when a call failed and none run", () => {
		expect(
			toolCallsStatus([
				call("1", "a"),
				call("2", "a", { error: "x" }),
				call("3", "a", { error: "y" }),
			]),
		).toEqual({ state: "failed", total: 3, running: 0, failed: 2 });
	});

	it("is running when any call runs, even beside a failure", () => {
		expect(
			toolCallsStatus([
				call("1", "a", { error: "x" }),
				call("2", "a", { pending: true }),
			]),
		).toEqual({ state: "running", total: 2, running: 1, failed: 1 });
	});
});

describe("toolActivityLabel", () => {
	it.each([
		["mcp__aviary__project_github_read", "Reading GitHub…"],
		["mcp__aviary__project_pr_checks", "Checking jobs…"],
		["project_job_list", "Checking jobs…"],
		["Grep", "Searching…"],
		["WebFetch", "Browsing…"],
		["Bash", "Running commands…"],
		["Edit", "Editing…"],
		["Read", "Reading…"],
		["frobnicate", "Using frobnicate…"],
		["", "Thinking…"],
	])("labels %s as %s", (name, label) => {
		expect(toolActivityLabel(name)).toBe(label);
	});
});

describe("formatting", () => {
	it("formats a running clock", () => {
		expect(formatClock(0)).toBe("0:00");
		expect(formatClock(14.9)).toBe("0:14");
		expect(formatClock(125)).toBe("2:05");
		expect(formatClock(-3)).toBe("0:00");
	});

	it("formats a finished duration", () => {
		expect(formatDuration(42.2)).toBe("42s");
		expect(formatDuration(120)).toBe("2m");
		expect(formatDuration(125)).toBe("2m 5s");
	});

	it("parses times", () => {
		expect(timeMs(undefined)).toBeUndefined();
		expect(timeMs("nope")).toBeUndefined();
		expect(timeMs("2026-12-05T10:00:00Z")).toBe(
			Date.parse("2026-12-05T10:00:00Z"),
		);
	});
});
