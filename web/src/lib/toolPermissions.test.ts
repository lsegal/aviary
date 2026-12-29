import { describe, expect, it } from "vitest";
import permissionsPresets from "../../../internal/config/permissions_presets.json";
import type { MCPToolInfo } from "../composables/useMCP";
import {
	groupTools,
	isToolAccessibleForPreset,
	isToolGroupAccessibleForPreset,
	normalizePermissionsPreset,
	PRESET_BLOCKED_TOOL_GROUPS,
	resolveToolPermissions,
	toolCategory,
	toolCategoryLabel,
} from "./toolPermissions";

describe("toolCategory", () => {
	it("groups tools by prefix", () => {
		expect(toolCategory("ping")).toBe("server");
		expect(toolCategory("config_get")).toBe("server");
		expect(toolCategory("web_search")).toBe("search");
		expect(toolCategory("skills_list")).toBe("skills");
		expect(toolCategory("exec")).toBe("exec");
		expect(toolCategory("file_read")).toBe("file");
		expect(toolCategory("browser_open")).toBe("browser");
	});

	it("labels unknown categories by capitalizing them", () => {
		expect(toolCategoryLabel("usage")).toBe("Usage");
		expect(toolCategoryLabel("widget")).toBe("Widget");
	});
});

describe("isToolAccessibleForPreset", () => {
	it("falls back to the default preset", () => {
		expect(normalizePermissionsPreset("bogus")).toBe(
			normalizePermissionsPreset(undefined),
		);
	});

	it("narrows access from full to minimal", () => {
		expect(isToolAccessibleForPreset("full", "exec")).toBe(true);
		expect(isToolAccessibleForPreset("standard", "exec")).toBe(false);
		expect(isToolAccessibleForPreset("standard", "browser_open")).toBe(true);
		expect(isToolAccessibleForPreset("minimal", "browser_open")).toBe(false);
		expect(isToolAccessibleForPreset("minimal", "web_search")).toBe(true);
	});
});

describe("isToolGroupAccessibleForPreset", () => {
	it("allows every group under the full preset", () => {
		expect(isToolGroupAccessibleForPreset("full", "exec")).toBe(true);
		expect(isToolGroupAccessibleForPreset("full", "browser")).toBe(true);
	});

	it("blocks privileged and browsing groups under the minimal preset", () => {
		for (const group of [
			"agent",
			"auth",
			"exec",
			"file",
			"server",
			"browser",
			"skills",
			"usage",
			"project",
		]) {
			expect(isToolGroupAccessibleForPreset("minimal", group)).toBe(false);
		}
		expect(isToolGroupAccessibleForPreset("minimal", "search")).toBe(true);
		expect(isToolGroupAccessibleForPreset("minimal", "memory")).toBe(true);
	});

	it("blocks only privileged groups under the standard and default presets", () => {
		expect(isToolGroupAccessibleForPreset("standard", "file")).toBe(false);
		expect(isToolGroupAccessibleForPreset("standard", "browser")).toBe(true);
		expect(isToolGroupAccessibleForPreset(undefined, "exec")).toBe(false);
		expect(isToolGroupAccessibleForPreset("bogus", "skills")).toBe(true);
	});
});

describe("preset table parity with the server", () => {
	// internal/config/permissions_preset.go enforces the same file; these
	// cases are the ones #3603 found disagreeing.
	it("reads the table the server enforces", () => {
		expect(PRESET_BLOCKED_TOOL_GROUPS).toEqual(
			permissionsPresets.blockedToolGroups,
		);
	});

	it("allows agent tools under standard and blocks project tools under minimal", () => {
		expect(isToolAccessibleForPreset("standard", "agent_run")).toBe(true);
		expect(isToolGroupAccessibleForPreset("standard", "agent")).toBe(true);
		expect(isToolAccessibleForPreset("minimal", "agent_run")).toBe(false);
		expect(isToolAccessibleForPreset("minimal", "project_status")).toBe(false);
		expect(isToolGroupAccessibleForPreset("minimal", "project")).toBe(false);
		expect(isToolAccessibleForPreset("standard", "project_status")).toBe(true);
	});

	it("blocks exactly the listed groups for every preset", () => {
		const groups = [
			"agent",
			"auth",
			"browser",
			"exec",
			"file",
			"memory",
			"project",
			"search",
			"server",
			"skills",
			"usage",
		];
		const table: Record<string, readonly string[]> =
			permissionsPresets.blockedToolGroups;
		for (const [preset, blocked] of Object.entries(table)) {
			for (const group of groups) {
				expect(isToolGroupAccessibleForPreset(preset, group)).toBe(
					!blocked.includes(group),
				);
			}
		}
	});
});

describe("resolveToolPermissions", () => {
	const availableTools = [
		"web_search",
		"memory_get",
		"browser_open",
		"exec",
		"web_search",
	];

	it("uses every preset-accessible tool when nothing restricts them", () => {
		const resolved = resolveToolPermissions({ availableTools });
		expect(resolved.preset).toBe("standard");
		expect(resolved.restrictionSource).toBe("all");
		expect(resolved.availableTools).toEqual([
			"web_search",
			"memory_get",
			"browser_open",
			"exec",
		]);
		expect(resolved.requestedRestrictTools).toEqual([]);
		expect(resolved.effectiveRestrictTools).toEqual([]);
		expect(resolved.finalTools).toEqual([
			"web_search",
			"memory_get",
			"browser_open",
		]);
	});

	it("prefers override restrictions over agent restrictions", () => {
		const resolved = resolveToolPermissions({
			preset: "minimal",
			availableTools,
			agentTools: ["memory_get"],
			overrideRestrictTools: ["web_search", "browser_open", "web_search"],
		});
		expect(resolved.restrictionSource).toBe("override");
		expect(resolved.requestedRestrictTools).toEqual([
			"web_search",
			"browser_open",
		]);
		expect(resolved.effectiveRestrictTools).toEqual(["web_search"]);
		expect(resolved.finalTools).toEqual(["web_search"]);
	});

	it("treats an empty override as a restriction to no tools", () => {
		const resolved = resolveToolPermissions({
			availableTools,
			agentTools: ["memory_get"],
			overrideRestrictTools: [],
		});
		expect(resolved.restrictionSource).toBe("override");
		expect(resolved.effectiveRestrictTools).toEqual([]);
		expect(resolved.finalTools).toEqual([]);
	});

	it("applies agent restrictions and merges disabled tools from both sources", () => {
		const resolved = resolveToolPermissions({
			preset: "full",
			availableTools,
			agentTools: ["web_search", "memory_get", "exec"],
			agentDisabledTools: ["exec", "exec"],
			overrideDisabledTools: ["memory_get", "exec"],
		});
		expect(resolved.restrictionSource).toBe("agent");
		expect(resolved.disabledSources).toEqual({
			agent: ["exec"],
			override: ["memory_get", "exec"],
		});
		expect(resolved.effectiveDisabledTools).toEqual(["exec", "memory_get"]);
		expect(resolved.finalTools).toEqual(["web_search"]);
	});
});

describe("groupTools", () => {
	it("buckets tools by category in first-seen order", () => {
		const tools: MCPToolInfo[] = [
			{ name: "web_search" },
			{ name: "file_read" },
			{ name: "web_fetch" },
		];
		expect(groupTools(tools)).toEqual([
			["search", [tools[0], tools[2]]],
			["file", [tools[1]]],
		]);
	});
});
