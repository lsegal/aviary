import { describe, expect, it } from "vitest";
import { isAviaryTool, toolDisplayName } from "./aviaryTools";

describe("aviaryTools (#2637)", () => {
	it("recognizes Claude Code and Codex names for Aviary's MCP tools", () => {
		expect(isAviaryTool("mcp__aviary__project_pr_checks")).toBe(true);
		expect(isAviaryTool("aviary.project_pr_checks")).toBe(true);
		expect(toolDisplayName("mcp__aviary__project_pr_checks")).toBe(
			"project_pr_checks",
		);
		expect(toolDisplayName("aviary.project_pr_checks")).toBe(
			"project_pr_checks",
		);
	});

	it("leaves other tools, and a bare prefix, alone", () => {
		for (const name of [
			"Bash",
			"mcp__github__get_issue",
			"mcp__aviary__",
			"aviary",
		]) {
			expect(isAviaryTool(name)).toBe(false);
			expect(toolDisplayName(name)).toBe(name);
		}
	});
});
