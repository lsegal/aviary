import { describe, expect, it } from "vitest";
import {
	modelBalance,
	modelListArg,
	modelListLabel,
	modelListValue,
	modelNames,
	normalizedModelList,
	primaryModel,
} from "./modelList";

// #2718: a model setting is one model or a list of primaries, some weighted.
describe("model lists", () => {
	const list = ["claude/opus", { model: "codex/gpt-5", weight: 2 }];

	it("reads the models of a string or a list", () => {
		expect(modelNames(" claude/opus ")).toEqual(["claude/opus"]);
		expect(modelNames(list)).toEqual(["claude/opus", "codex/gpt-5"]);
		expect(modelNames(["a/x", "a/x", " ", 3])).toEqual(["a/x"]);
		expect(modelNames(undefined)).toEqual([]);
		expect(primaryModel(list)).toBe("claude/opus");
		expect(primaryModel("")).toBe("");
	});

	it("writes one unweighted model as a string and keeps weights", () => {
		expect(modelListValue([])).toBe("");
		expect(modelListValue(["claude/opus"])).toBe("claude/opus");
		expect(modelListValue(["codex/gpt-5", "gemini/flash"], list)).toEqual([
			{ model: "codex/gpt-5", weight: 2 },
			"gemini/flash",
		]);
		expect(modelListValue(["codex/gpt-5"], list)).toEqual([
			{ model: "codex/gpt-5", weight: 2 },
		]);
		expect(normalizedModelList([" a/x "])).toBe("a/x");
	});

	it("renders a list for labels and tool arguments", () => {
		expect(modelListLabel(list)).toBe("claude/opus, codex/gpt-5 ×2");
		expect(modelListArg(list)).toBe("claude/opus,codex/gpt-5*2");
		expect(modelListArg("claude/opus")).toBe("claude/opus");
	});

	it("skips entries that are neither names nor model objects", () => {
		const mixed = [
			"claude/opus",
			null,
			undefined,
			3,
			{ weight: 2 },
			{ model: "codex/gpt-5", weight: 2 },
		];
		expect(modelListLabel(mixed)).toBe("claude/opus, codex/gpt-5 ×2");
		expect(modelListArg(mixed)).toBe("claude/opus,codex/gpt-5*2");
		expect(modelListLabel(undefined)).toBe("");
		expect(modelListArg(42)).toBe("");
	});

	it("defaults the balance to round robin", () => {
		expect(modelBalance(undefined)).toBe("round_robin");
		expect(modelBalance("random")).toBe("random");
		expect(modelBalance("fastest")).toBe("round_robin");
	});
});
