import { describe, expect, it } from "vitest";
import {
	applyUserReaction,
	firstLine,
	groupReactions,
	hasUserReaction,
} from "./chatReactions";

describe("firstLine", () => {
	it("takes the first non-empty line, trimmed", () => {
		expect(firstLine("\n  Plan:  \n1. Do it")).toBe("Plan:");
		expect(firstLine(undefined)).toBe("");
	});

	it("cuts long lines with an ellipsis", () => {
		expect(firstLine("abcdefghij", 5)).toBe("abcd…");
	});
});

describe("groupReactions", () => {
	it("groups by emoji in first-placed order, naming who reacted", () => {
		const groups = groupReactions(
			[
				{ emoji: "👍", by: "agent" },
				{ emoji: "❤️", by: "user", name: "Sam" },
				{ emoji: "👍", by: "user" },
			],
			"bot",
		);
		expect(groups).toEqual([
			{
				emoji: "👍",
				count: 2,
				mine: true,
				byAgent: true,
				title: "Reacted by bot, You",
			},
			{
				emoji: "❤️",
				count: 1,
				mine: false,
				byAgent: false,
				title: "Reacted by Sam",
			},
		]);
	});

	it("returns no chips without reactions", () => {
		expect(groupReactions(undefined, "bot")).toEqual([]);
	});
});

describe("applyUserReaction", () => {
	it("adds the user's reaction once and removes it again", () => {
		const added = applyUserReaction(
			[{ emoji: "👍", by: "agent" }],
			"👍",
			false,
		);
		expect(added.map((r) => r.by)).toEqual(["agent", "user"]);
		expect(applyUserReaction(added, "👍", false)).toBe(added);
		expect(hasUserReaction(added, "👍")).toBe(true);
		const removed = applyUserReaction(added, "👍", true);
		expect(removed).toEqual([{ emoji: "👍", by: "agent" }]);
		expect(hasUserReaction(removed, "👍")).toBe(false);
		expect(applyUserReaction(removed, "🎉", true)).toBe(removed);
	});
});
