import { describe, expect, it } from "vitest";
import {
	formatEstimate,
	formatMonthlyEstimate,
	formatTokens,
	formatUSD,
	parseTaskAnalysis,
	type TaskRunEstimate,
} from "./taskAnalysis";

const estimate = (over: Partial<TaskRunEstimate> = {}): TaskRunEstimate => ({
	available: true,
	min_tokens: 2_300,
	max_tokens: 12_000,
	...over,
});

describe("parseTaskAnalysis", () => {
	it("returns the analysis for a result with a verdict and an estimate", () => {
		const analysis = {
			verdict: "partial",
			will_precompile: true,
			model_steps: ["summarize"],
			estimate: { available: true, min_tokens: 10, max_tokens: 20 },
			cached: true,
		};
		expect(parseTaskAnalysis(JSON.stringify(analysis))).toEqual(analysis);
	});

	it.each([
		["invalid JSON", "{not json"],
		["null", "null"],
		["a non-object", '"deterministic"'],
		["a missing verdict", '{"estimate":{"available":false}}'],
		["a non-string verdict", '{"verdict":3,"estimate":{"available":false}}'],
		["a missing estimate", '{"verdict":"script"}'],
		["a non-object estimate", '{"verdict":"script","estimate":"soon"}'],
	])("returns null for %s", (_name, text) => {
		expect(parseTaskAnalysis(text)).toBeNull();
	});
});

describe("formatTokens", () => {
	it.each([
		[0, "0"],
		[950, "950"],
		[999.4, "999"],
		[1_000, "1k"],
		[2_300, "2.3k"],
		[9_960, "10k"],
		[12_400, "12k"],
		[999_499, "999k"],
		[999_500, "1M"],
		[1_400_000, "1.4M"],
		[25_600_000, "26M"],
	])("formats %d as %s", (n, want) => {
		expect(formatTokens(n)).toBe(want);
	});
});

describe("formatUSD", () => {
	it.each([
		[12.5, "$12.50"],
		[1, "$1.00"],
		[0.0234, "$0.023"],
		[0.01, "$0.010"],
		[0.00456, "$0.0046"],
	])("formats %d as %s", (n, want) => {
		expect(formatUSD(n)).toBe(want);
	});
});

describe("formatEstimate", () => {
	it("explains an unavailable estimate with its reason", () => {
		expect(
			formatEstimate(estimate({ available: false, reason: "needs input" })),
		).toBe("Estimate unavailable: needs input");
	});

	it("falls back to a default reason for an unavailable estimate", () => {
		expect(formatEstimate(estimate({ available: false }))).toBe(
			"Estimate unavailable: depends on the task's input",
		);
	});

	it("shows zero tokens when runs need none", () => {
		expect(formatEstimate(estimate({ min_tokens: 0, max_tokens: 0 }))).toBe(
			"≈ 0 tokens/run",
		);
	});

	it("shows a token range without costs", () => {
		expect(formatEstimate(estimate())).toBe("≈ 2.3k–12k tokens/run");
	});

	it("shows a token and cost range", () => {
		expect(
			formatEstimate(estimate({ min_cost_usd: 0.0234, max_cost_usd: 0.12 })),
		).toBe("≈ 2.3k–12k tokens/run ($0.023–$0.120)");
	});

	it("collapses a range whose ends format the same", () => {
		expect(
			formatEstimate(
				estimate({
					min_tokens: 10_000,
					max_tokens: 10_200,
					min_cost_usd: 0.05,
					max_cost_usd: 0.05,
				}),
			),
		).toBe("≈ 10k tokens/run ($0.050)");
	});

	it("leaves out costs unless both ends are known", () => {
		expect(formatEstimate(estimate({ min_cost_usd: 0.05 }))).toBe(
			"≈ 2.3k–12k tokens/run",
		);
	});
});

describe("formatMonthlyEstimate", () => {
	it.each([
		["no runs", estimate(), 0],
		["negative runs", estimate(), -1],
		["an unavailable estimate", estimate({ available: false }), 30],
		["runs that need no tokens", estimate({ max_tokens: 0 }), 30],
	])("returns an empty string for %s", (_name, e, runs) => {
		expect(formatMonthlyEstimate(e, runs)).toBe("");
	});

	it("scales the token range by the number of runs", () => {
		expect(
			formatMonthlyEstimate(
				estimate({ min_tokens: 50_000, max_tokens: 120_000 }),
				30,
			),
		).toBe("≈ 1.5M–3.6M tokens/month");
	});

	it("scales costs by the number of runs", () => {
		expect(
			formatMonthlyEstimate(
				estimate({
					min_tokens: 50_000,
					max_tokens: 120_000,
					min_cost_usd: 0.05,
					max_cost_usd: 0.1,
				}),
				30,
			),
		).toBe("≈ 1.5M–3.6M tokens/month ($1.50–$3.00)");
	});
});
