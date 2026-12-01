import { describe, expect, it } from "vitest";
import {
	arrangeByOrder,
	normalizeSidebarOrder,
	sidebarSection,
} from "./sidebarOrder";

const id = (s: string) => s;

describe("arrangeByOrder", () => {
	it("keeps the default order without a saved one", () => {
		expect(arrangeByOrder(["a", "b", "c"], id)).toEqual(["a", "b", "c"]);
		expect(arrangeByOrder(["a", "b", "c"], id, [])).toEqual(["a", "b", "c"]);
	});

	it("follows the saved order", () => {
		expect(arrangeByOrder(["a", "b", "c"], id, ["c", "a", "b"])).toEqual([
			"c",
			"a",
			"b",
		]);
	});

	it("puts a new item after its default predecessor and drops deleted ones", () => {
		expect(
			arrangeByOrder(["a", "b", "c", "d"], id, ["c", "gone", "a", "b"]),
		).toEqual(["c", "d", "a", "b"]);
		// With nothing before it by default, a new item leads.
		expect(arrangeByOrder(["new", "a", "b"], id, ["b", "a"])).toEqual([
			"new",
			"b",
			"a",
		]);
	});

	it("arranges objects by their key", () => {
		const items = [{ n: "x" }, { n: "y" }];
		expect(arrangeByOrder(items, (i) => i.n, ["y", "x"])).toEqual([
			{ n: "y" },
			{ n: "x" },
		]);
	});
});

describe("normalizeSidebarOrder", () => {
	it("keeps only non-empty lists of string keys", () => {
		expect(
			normalizeSidebarOrder({
				"tasks:a": ["x", 1, "", "y"],
				"chats:a": [],
				bad: "x",
			}),
		).toEqual({ "tasks:a": ["x", "y"] });
		expect(normalizeSidebarOrder(null)).toEqual({});
		expect(normalizeSidebarOrder(["x"])).toEqual({});
	});
});

it("names an agent's section", () => {
	expect(sidebarSection("projects", "bot")).toBe("projects:bot");
});
