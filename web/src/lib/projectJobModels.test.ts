// A saved project's own job model and fallbacks (#1905), as the agent's
// Projects settings read, edit and resolve them.
import { describe, expect, it } from "vitest";
import {
	type JobModelsConfig,
	jobModels,
	jobModelsSource,
	projectJobModels,
	sharedUnblockModel,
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
			models: ["codex:gpt-5"],
			fallbacks: ["claude/opus"],
		});
		expect(projectJobModels(section, "o/inherits")).toEqual({
			model: "",
			models: [],
			fallbacks: [],
		});
		expect(
			projectJobModels([{ target: "o/x", fallbacks: ["claude/opus"] }], "o/x"),
		).toEqual({ model: "", models: [], fallbacks: [] });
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

// A saved project's own merge, discuss and unblock models (#1909).
describe("project per-kind job models", () => {
	const section = [
		{
			target: "o/own",
			model: "codex/gpt-5",
			merge_model: " claude/haiku ",
			merge_fallbacks: ["codex/gpt-5", " "],
			discuss_fallbacks: ["claude/opus"],
			unblock_model: "claude/opus",
		},
	];

	it("reads each kind's own model and fallbacks", () => {
		expect(projectJobModels(section, "o/own", "merge")).toEqual({
			model: "claude/haiku",
			models: ["claude/haiku"],
			fallbacks: ["codex/gpt-5"],
		});
		expect(projectJobModels(section, "o/own", "discuss")).toEqual({
			model: "",
			models: [],
			fallbacks: [],
		});
		expect(projectJobModels(section, "o/own", "unblock")).toEqual({
			model: "claude/opus",
			models: ["claude/opus"],
			fallbacks: [],
		});
		expect(projectJobModels(section, "o/own")).toEqual({
			model: "codex/gpt-5",
			models: ["codex/gpt-5"],
			fallbacks: [],
		});
	});

	it("sets and clears one kind without touching the others", () => {
		const set = withJobModels(
			section,
			"o/own",
			"gemini/flash",
			["claude/opus"],
			"discuss",
		);
		expect(set[0]).toMatchObject({
			model: "codex/gpt-5",
			merge_model: " claude/haiku ",
			discuss_model: "gemini/flash",
			discuss_fallbacks: ["claude/opus"],
		});
		const cleared = withJobModels(set, "o/own", "", ["x"], "merge");
		expect(cleared[0]).not.toHaveProperty("merge_model");
		expect(cleared[0]).not.toHaveProperty("merge_fallbacks");
		expect(cleared[0]).toHaveProperty("discuss_model", "gemini/flash");
		const unblock = withJobModels(
			cleared,
			"o/own",
			"codex/gpt-5",
			["claude/opus"],
			"unblock",
		);
		expect(unblock[0]).toHaveProperty("unblock_model", "codex/gpt-5");
		expect(unblock[0]).not.toHaveProperty("unblock_fallbacks");
	});

	it("describes the shared unblock model", () => {
		expect(sharedUnblockModel({})).toBe("");
		expect(sharedUnblockModel({ projects: { unblock_agent: "codex" } })).toBe(
			"codex",
		);
		expect(
			sharedUnblockModel({
				projects: { unblock_agent: "claude/sonnet", unblock_model: "opus" },
			}),
		).toBe("claude/opus");
		expect(sharedUnblockModel({ projects: { unblock_model: "opus" } })).toBe(
			"the coding agent with opus",
		);
	});
});
