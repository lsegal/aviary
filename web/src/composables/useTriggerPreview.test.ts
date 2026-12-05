import { beforeEach, describe, expect, it, vi } from "vitest";
import type { TriggerFields } from "../lib/trigger";

const callTool = vi.fn();
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

import { useTriggerPreview, useTriggerRuns } from "./useTriggerPreview";

function fields(f: Partial<TriggerFields>): TriggerFields {
	return {
		trigger: "",
		schedule: "",
		every: "",
		at: "",
		days: "",
		startAt: "",
		timezone: "",
		overlap: "queue",
		missed: "skip",
		...f,
	};
}

beforeEach(() => {
	callTool.mockReset();
});

describe("useTriggerPreview", () => {
	it("returns no fires without calling task_preview when there is no trigger", async () => {
		expect(await useTriggerPreview()(fields({}))).toEqual([]);
		expect(callTool).not.toHaveBeenCalled();
	});

	it("previews only the selected trigger's non-empty inputs", async () => {
		callTool.mockResolvedValue(
			JSON.stringify({ next: ["2026-12-06T09:00:00Z", 42] }),
		);
		const next = await useTriggerPreview()(
			fields({
				trigger: "weekly",
				at: " 09:00 ",
				days: "mon,fri",
				every: "5m",
				timezone: " UTC ",
			}),
		);
		expect(next).toEqual(["2026-12-06T09:00:00Z", "42"]);
		expect(callTool).toHaveBeenCalledWith("task_preview", {
			trigger: "weekly",
			at: "09:00",
			days: "mon,fri",
			timezone: "UTC",
			overlap: "queue",
			missed: "skip",
		});
	});

	it("sends a cron schedule without a trigger name", async () => {
		callTool.mockResolvedValue(JSON.stringify({ next: [] }));
		await useTriggerPreview()(
			fields({ trigger: "cron", schedule: "0 9 * * *" }),
		);
		expect(callTool).toHaveBeenCalledWith("task_preview", {
			schedule: "0 9 * * *",
			overlap: "queue",
			missed: "skip",
		});
	});

	it.each([
		["a non-array next", JSON.stringify({ next: "soon" })],
		["no next", JSON.stringify({})],
		["an empty reply", ""],
		["a non-JSON reply", "error: bad schedule"],
	])("returns no fires for %s", async (_, reply) => {
		callTool.mockResolvedValue(reply);
		expect(
			await useTriggerPreview()(fields({ trigger: "daily", at: "08:00" })),
		).toEqual([]);
	});

	it("propagates task_preview failures", async () => {
		callTool.mockRejectedValue(new Error("offline"));
		await expect(
			useTriggerPreview()(fields({ trigger: "interval", every: "1h" })),
		).rejects.toThrow("offline");
	});
});

describe("useTriggerRuns", () => {
	it.each([
		["no trigger", fields({})],
		["a one-time trigger", fields({ trigger: "once", startAt: "tomorrow" })],
	])("returns 0 without calling task_preview for %s", async (_, s) => {
		expect(await useTriggerRuns()(s)).toBe(0);
		expect(callTool).not.toHaveBeenCalled();
	});

	it("returns runs per 30 days for a recurring trigger", async () => {
		callTool.mockResolvedValue(JSON.stringify({ runs_per_30_days: 720 }));
		expect(
			await useTriggerRuns()(fields({ trigger: "interval", every: "1h" })),
		).toBe(720);
		expect(callTool).toHaveBeenCalledWith("task_preview", {
			trigger: "interval",
			every: "1h",
			overlap: "queue",
			missed: "skip",
		});
	});

	it.each([
		["zero runs", JSON.stringify({ runs_per_30_days: 0 })],
		["negative runs", JSON.stringify({ runs_per_30_days: -3 })],
		["non-numeric runs", JSON.stringify({ runs_per_30_days: "30" })],
		["no runs", JSON.stringify({})],
		["an empty reply", ""],
	])("returns 0 for %s", async (_, reply) => {
		callTool.mockResolvedValue(reply);
		expect(
			await useTriggerRuns()(fields({ trigger: "daily", at: "08:00" })),
		).toBe(0);
	});

	it("returns 0 when task_preview rejects the trigger", async () => {
		callTool.mockRejectedValue(new Error("invalid cron"));
		expect(
			await useTriggerRuns()(fields({ trigger: "cron", schedule: "nope" })),
		).toBe(0);
	});
});
