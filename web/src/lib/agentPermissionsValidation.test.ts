import { describe, expect, it } from "vitest";
import {
	firstAgentPermissionsError,
	toolRestrictionError,
} from "./agentPermissionsValidation";

describe("toolRestrictionError", () => {
	it.each([
		undefined,
		{},
		{ tools: undefined },
		{ tools: ["exec"] },
		{ tools: ["", "exec"] },
	])("accepts %j", (permissions) => {
		expect(toolRestrictionError(permissions)).toBeNull();
	});

	it.each([{ tools: [] }, { tools: [""] }])("rejects %j", (permissions) => {
		expect(toolRestrictionError(permissions)).toContain(
			"Select at least one tool",
		);
	});
});

describe("firstAgentPermissionsError", () => {
	it("returns null when every restriction selects a tool", () => {
		expect(
			firstAgentPermissionsError([
				{ name: "a" },
				{ name: "b", permissions: { tools: ["exec"] } },
			]),
		).toBeNull();
	});

	it("names the first agent whose restriction selects no tools", () => {
		expect(
			firstAgentPermissionsError([
				{ name: "a", permissions: { tools: ["exec"] } },
				{ name: "bot", permissions: { tools: [] } },
				{ permissions: { tools: [] } },
			]),
		).toMatch(/^bot \/ Restrict tools: Select at least one tool/);
		expect(firstAgentPermissionsError([{ permissions: { tools: [] } }])).toMatch(
			/^Agent \/ Restrict tools:/,
		);
	});
});
