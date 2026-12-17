import { describe, expect, it } from "vitest";
import type { AgentTask } from "../stores/settings";
import {
	applyTaskTrigger,
	type TriggerFields,
	taskTriggerFields,
	triggerArgs,
} from "./trigger";

function fields(over: Partial<TriggerFields> = {}): TriggerFields {
	return {
		trigger: "",
		schedule: " 0 * * * * ",
		every: " 5m ",
		at: " 10:00 ",
		days: " mon ",
		startAt: " 2026-01-02T03:04 ",
		timezone: " UTC ",
		overlap: "queue",
		missed: "skip",
		...over,
	};
}

describe("triggerArgs", () => {
	it("sets only the trimmed start_at for a once trigger", () => {
		expect(triggerArgs(fields({ trigger: "once" }))).toEqual({
			trigger: "once",
			schedule: "",
			every: "",
			at: "",
			days: "",
			start_at: "2026-01-02T03:04",
			timezone: "UTC",
			overlap: "queue",
			missed: "skip",
		});
	});

	it("sets only the inputs of each recurring trigger", () => {
		expect(triggerArgs(fields({ trigger: "interval" }))).toMatchObject({
			every: "5m",
			at: "",
			start_at: "",
		});
		expect(triggerArgs(fields({ trigger: "daily" }))).toMatchObject({
			at: "10:00",
			days: "",
		});
		expect(triggerArgs(fields({ trigger: "weekly" }))).toMatchObject({
			at: "10:00",
			days: "mon",
		});
		expect(triggerArgs(fields({ trigger: "cron" }))).toMatchObject({
			trigger: "",
			schedule: "0 * * * *",
			every: "",
		});
	});
});

describe("taskTriggerFields", () => {
	const task = (over: Partial<AgentTask>): AgentTask => ({
		name: "t",
		...over,
	});

	it("uses an explicit trigger case-insensitively", () => {
		expect(
			taskTriggerFields(task({ trigger: " Weekly ", every: "5m" })).trigger,
		).toBe("weekly");
	});

	it("infers the trigger from the fields a task sets", () => {
		expect(taskTriggerFields(task({ schedule: "* * * * *" })).trigger).toBe(
			"cron",
		);
		expect(taskTriggerFields(task({ every: "5m" })).trigger).toBe("interval");
		expect(taskTriggerFields(task({ days: "mon" })).trigger).toBe("weekly");
		expect(taskTriggerFields(task({ at: "08:00" })).trigger).toBe("daily");
		expect(taskTriggerFields(task({ start_at: "2026-01-02" })).trigger).toBe(
			"once",
		);
		expect(taskTriggerFields(task({})).trigger).toBe("");
	});

	it("defaults at to 09:00 only off the daily and weekly tabs", () => {
		expect(taskTriggerFields(task({})).at).toBe("09:00");
		expect(taskTriggerFields(task({ days: "mon" })).at).toBe("");
		expect(taskTriggerFields(task({ trigger: "daily" })).at).toBe("");
	});

	it("normalizes overlap and missed", () => {
		expect(taskTriggerFields(task({}))).toMatchObject({
			overlap: "queue",
			missed: "skip",
		});
		expect(
			taskTriggerFields(task({ overlap: "skip", missed: "run_once" })),
		).toMatchObject({ overlap: "skip", missed: "run_once" });
	});
});

describe("applyTaskTrigger", () => {
	it("clears a once start_at when switching to a recurring trigger", () => {
		const t: AgentTask = { name: "t", start_at: "2026-01-02" };
		applyTaskTrigger(t, fields({ trigger: "interval", startAt: "" }));
		expect(t).toEqual({
			name: "t",
			trigger: "interval",
			every: "5m",
			timezone: "UTC",
		});
	});

	it("clears every trigger field when the trigger is removed", () => {
		const t: AgentTask = {
			name: "t",
			trigger: "daily",
			at: "08:00",
			start_at: "2026-01-02",
			timezone: "UTC",
			overlap: "skip",
			missed: "run_once",
		};
		applyTaskTrigger(
			t,
			fields({ trigger: "", overlap: "skip", missed: "run_once" }),
		);
		expect(t).toEqual({ name: "t" });
	});

	it("writes non-default overlap and missed for a timed trigger", () => {
		const t: AgentTask = { name: "t" };
		applyTaskTrigger(
			t,
			fields({ trigger: "once", overlap: "skip", missed: "run_once" }),
		);
		expect(t).toMatchObject({
			trigger: "once",
			start_at: "2026-01-02T03:04",
			overlap: "skip",
			missed: "run_once",
		});
	});

	it("keeps a recurring trigger's start_at", () => {
		const t: AgentTask = { name: "t", every: "1h", start_at: "2026-01-02" };
		applyTaskTrigger(t, fields({ trigger: "daily", startAt: "" }));
		expect(t.start_at).toBe("2026-01-02");
		expect(t.every).toBeUndefined();
		expect(t.at).toBe("10:00");
	});
});
