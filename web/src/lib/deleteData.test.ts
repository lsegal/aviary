import { describe, expect, it } from "vitest";
import { type DataCounts, formatDataCounts } from "./deleteData";

const none: DataCounts = { sessions: 0, messages: 0, runs: 0, files: 0 };

describe("formatDataCounts", () => {
	it("returns an empty string when every count is zero", () => {
		expect(formatDataCounts(none)).toBe("");
	});

	it.each([
		["sessions", "1 session", "2 sessions"],
		["messages", "1 message", "5 messages"],
		["runs", "1 run", "12 runs"],
		["files", "1 file", "3 files"],
	] as const)("uses singular and plural for %s", (kind, one, many) => {
		expect(formatDataCounts({ ...none, [kind]: 1 })).toBe(one);
		expect(
			formatDataCounts({ ...none, [kind]: Number.parseInt(many, 10) }),
		).toBe(many);
	});

	it("skips zero counts in mixed input", () => {
		expect(
			formatDataCounts({ sessions: 0, messages: 4, runs: 0, files: 1 }),
		).toBe("4 messages, 1 file");
		expect(
			formatDataCounts({ sessions: 2, messages: 0, runs: 1, files: 0 }),
		).toBe("2 sessions, 1 run");
	});

	it("orders sessions, messages, runs, then files", () => {
		expect(
			formatDataCounts({ files: 3, runs: 12, messages: 34, sessions: 1 }),
		).toBe("1 session, 34 messages, 12 runs, 3 files");
	});
});
