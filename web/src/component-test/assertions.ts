// Playwright-style visibility and list assertions for component tests,
// shared by every scenario ported from Playwright (#1761). Each follows the
// Playwright assertion it is named after, so a scenario's checks mean the
// same thing in every file.
import { expect } from "vitest";
import type { Locator } from "vitest/browser";

/**
 * Whether one element is visible, as Playwright defines it: attached, with
 * a non-empty bounding box, and not `visibility: hidden` (nor inside a
 * `display: none` or `content-visibility: hidden` subtree). Opacity 0 still
 * counts as visible, as in Playwright.
 */
export function isElementVisible(el: Element): boolean {
	if (!el.isConnected) return false;
	const box = el.getBoundingClientRect();
	return (
		box.width > 0 &&
		box.height > 0 &&
		el.checkVisibility({ visibilityProperty: true })
	);
}

/**
 * Whether the locator shows anything, as Playwright's isVisible: at least
 * one match is visible per {@link isElementVisible}. No match is not visible.
 */
export function isVisible(loc: Locator): boolean {
	return loc.elements().some(isElementVisible);
}

/**
 * Polls until the locator is hidden, as Playwright's toBeHidden: no element
 * matches, or none of the matches is visible.
 */
export async function expectHidden(loc: Locator) {
	await expect.poll(() => isVisible(loc)).toBe(false);
}

/** Collapses runs of whitespace and trims, as Playwright's text matching. */
export const normalizeText = (s: string) => s.replace(/\s+/g, " ").trim();

/** Each match's whitespace-normalized text, in document order. */
export const textsOf = (loc: Locator) =>
	loc.elements().map((el) => normalizeText(el.textContent ?? ""));

/**
 * Polls until the matches' texts equal `expected`, as Playwright's toHaveText
 * with an array: one entry per element, in order, with whitespace normalized.
 * A string entry must equal the whole text; a RegExp entry must match it.
 */
export async function expectTexts(loc: Locator, expected: (string | RegExp)[]) {
	await expect
		.poll(() => textsOf(loc))
		.toEqual(
			expected.map((e) =>
				typeof e === "string" ? normalizeText(e) : expect.stringMatching(e),
			),
		);
}

/** Polls until the locator matches exactly n elements, as toHaveCount. */
export async function expectCount(loc: Locator, n: number) {
	await expect.poll(() => loc.elements().length).toBe(n);
}
