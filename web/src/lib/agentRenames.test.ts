import { describe, expect, it } from "vitest";
import { agentRenames } from "./agentRenames";

const named = (...names: string[]) => names.map((name) => ({ name }));

describe("agentRenames", () => {
	it("finds an agent renamed at its saved position", () => {
		expect(agentRenames(named("bot", "other"), named("bot2", "other"))).toEqual(
			[{ from: "bot", to: "bot2" }],
		);
	});

	it("finds several renames and ignores appended agents", () => {
		expect(
			agentRenames(named("a", "b"), named("a2", "b2", "new")),
		).toEqual([
			{ from: "a", to: "a2" },
			{ from: "b", to: "b2" },
		]);
	});

	it("is empty when nothing was renamed", () => {
		expect(agentRenames(named("a", "b"), named("a", "b", "c"))).toEqual([]);
	});

	it("skips names that collide or are blank", () => {
		// Swapped names: each old name is still present, so neither is a rename.
		expect(agentRenames(named("a", "b"), named("b", "a"))).toEqual([]);
		// A blank new name is not a rename.
		expect(agentRenames(named("a"), named(""))).toEqual([]);
		// A shorter list leaves the missing positions alone.
		expect(agentRenames(named("a", "b"), named("a"))).toEqual([]);
	});
});
