import { describe, expect, it } from "vitest";
import { changedProjectAreas, projectSaveNotice } from "./projectSaveNotice";

const cfg = (
	projects: Record<string, unknown>[],
	extra: Record<string, unknown> = {},
) => ({
	agents: [
		{ name: "coder", projects: projects as { target: string }[] },
		{ name: "atlas", projects: [{ target: "o/other" }] },
	],
	...extra,
});

describe("projectSaveNotice", () => {
	it("names the project whose job models changed", () => {
		expect(
			projectSaveNotice(
				cfg([{ target: "o/a" }, { target: "o/b" }]),
				cfg([{ target: "o/a" }, { target: "o/b", model: "claude/opus" }]),
			),
		).toBe("Saved job models for o/b");
	});

	it("lists every changed area of one project in page order", () => {
		expect(
			projectSaveNotice(
				cfg([{ target: "o/a", finished_ttl: "3d" }]),
				cfg([{ target: "o/a", mode: "manual", merge_model: "codex/x" }]),
			),
		).toBe("Saved job models, issue discovery and finished jobs for o/a");
	});

	it("names each project when several changed", () => {
		expect(
			projectSaveNotice(
				cfg([{ target: "o/a" }, { target: "o/b" }]),
				cfg([
					{ target: "o/a", mode: "manual" },
					{ target: "o/b", finished_ttl: "1d" },
				]),
			),
		).toBe("Saved settings for o/a and o/b");
	});

	it("says other settings were saved too", () => {
		expect(
			projectSaveNotice(
				cfg([{ target: "o/a" }]),
				cfg([{ target: "o/a", mode: "manual" }], { projects: { mode: "x" } }),
			),
		).toBe("Settings saved, with issue discovery for o/a");
	});

	it("falls back without a project change", () => {
		expect(projectSaveNotice(cfg([]), cfg([], { server: 1 }))).toBe(
			"Settings saved",
		);
		// A newly added project has no settings of its own to name.
		expect(projectSaveNotice(cfg([]), cfg([{ target: "o/new" }]))).toBe(
			"Settings saved",
		);
		expect(projectSaveNotice(null, cfg([{ target: "o/a" }]))).toBe(
			"Settings saved",
		);
	});
});

describe("changedProjectAreas", () => {
	it("calls unknown fields settings", () => {
		expect(
			changedProjectAreas(
				{ target: "o/a" },
				{ target: "o/a", reports: { agent: "x", targets: [] }, other: 1 },
			),
		).toEqual(["reports", "settings"]);
	});
});
