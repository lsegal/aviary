import { describe, expect, it } from "vitest";
import { rowCollapsed } from "./useRowOverflow";

describe("rowCollapsed", () => {
	it("keeps a row that fits open", () => {
		expect(rowCollapsed(false, 300, 0, 343)).toBe(false);
		expect(rowCollapsed(false, 343, 0, 343)).toBe(false);
	});

	it("collapses a row wider than its room", () => {
		expect(rowCollapsed(false, 360, 0, 343)).toBe(true);
	});

	it("opens a collapsed row only once its open width fits again", () => {
		expect(rowCollapsed(true, 180, 360, 343)).toBe(true);
		expect(rowCollapsed(true, 180, 360, 360)).toBe(false);
	});
});
