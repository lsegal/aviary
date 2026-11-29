import { describe, expect, it } from "vitest";
import { isClamped } from "./useClamped";

describe("isClamped", () => {
	it("is true only when the content is taller than the clamped box", () => {
		expect(isClamped(100, 100)).toBe(false);
		// Subpixel rounding is not a cut-off line.
		expect(isClamped(101, 100)).toBe(false);
		expect(isClamped(120, 100)).toBe(true);
	});
});
