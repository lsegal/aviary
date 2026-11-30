// A saved project's own job model and fallbacks (#1905), as the agent's
// Projects settings read, edit and resolve them.
import { describe, expect, it } from "vitest";
import {
	type JobModelsConfig,
	jobModels,
	jobModelsSource,
	projectJobModels,
	withJobModels,
} from "./projectSettings";

const CLIS = ["claude", "codex", "gemini"];

function config(projects: JobModelsConfig["projects"] = {}): JobModelsConfig {
	return {
		agents: [
			{
				name: "coder",
				model: "claude/sonnet",
				fallbacks: ["gemini/flash"],
				projects: [
					{
						target: "o/own",
						model: "codex:gpt-5",
						fallbacks: ["claude/opus", " "],
					},
					{ target: "o/inherits" },
				],
			},
		],
		projects,
	};
}

describe("project job models", () => {
	it("reads a project's own model and fallbacks", () => {
		const section = config().agents?.[0].projects;
		expect(projectJobModels(section, "o/own")).toEqual({
			model: "codex:gpt-5",
			fallbacks: ["claude/opus"],
		});
		expect(projectJobModels(section, "o/inherits")).toEqual({
			model: "",
			fallbacks: [],
		});
		expect(
			projectJobModels([{ target: "o/x", fallbacks: ["claude/opus"] }], "o/x"),
		).toEqual({ model: "", fallbacks: [] });
	});

	it("resolves the project's own models over the shared and agent ones", () => {
		const cfg = config({ model: "gemini/pro" });
		expect(jobModels("coder", cfg, CLIS, "o/own").map((m) => m.spec)).toEqual([
			"codex/gpt-5",
			"claude/opus",
		]);
		expect(jobModelsSource("coder", cfg, CLIS, "o/own")).toBe("project");
		expect(
			jobModels("coder", cfg, CLIS, "o/inherits").map((m) => m.spec),
		).toEqual(["gemini/pro"]);
		expect(jobModelsSource("coder", cfg, CLIS, "o/inherits")).toBe("shared");
		expect(
			jobModels("coder", config(), CLIS, "o/inherits").map((m) => m.spec),
		).toEqual(["claude/sonnet", "gemini/flash"]);
		expect(jobModelsSource("coder", config(), CLIS, "o/inherits")).toBe(
			"agent",
		);
		expect(jobModels("coder", config(), CLIS).map((m) => m.spec)).toEqual([
			"claude/sonnet",
			"gemini/flash",
		]);
	});

	it("sets and clears a project's own models", () => {
		const section = [
			{ target: "o/a", mode: "manual" as const },
			{ target: "o/b" },
		];
		const set = withJobModels(section, "o/a", " codex/gpt-5 ", [
			"claude/opus",
			"",
		]);
		expect(set).toEqual([
			{
				target: "o/a",
				mode: "manual",
				model: "codex/gpt-5",
				fallbacks: ["claude/opus"],
			},
			{ target: "o/b" },
		]);
		expect(withJobModels(set, "o/a", "codex/gpt-5", [])[0]).toEqual({
			target: "o/a",
			mode: "manual",
			model: "codex/gpt-5",
		});
		expect(withJobModels(set, "o/a", "", ["claude/opus"])[0]).toEqual({
			target: "o/a",
			mode: "manual",
		});
	});
});
