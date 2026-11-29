import { expect, test } from "vitest";
import { page } from "vitest/browser";
import {
	expectCount,
	expectHidden,
	expectTexts,
	isElementVisible,
	isVisible,
} from "./assertions";

// The shared Playwright-style assertions (#1761) mean the same thing in
// every scenario, so their visibility rules are pinned here.
test("isVisible follows Playwright: a box, and not visibility: hidden", () => {
	document.body.innerHTML = `
		<p data-testid="shown">shown</p>
		<p data-testid="none" style="display: none">none</p>
		<p data-testid="invisible" style="visibility: hidden">invisible</p>
		<p data-testid="transparent" style="opacity: 0">transparent</p>
		<div style="display: none"><p data-testid="nested">nested</p></div>
		<span data-testid="empty"></span>`;
	expect(isVisible(page.getByTestId("shown"))).toBe(true);
	expect(isVisible(page.getByTestId("transparent"))).toBe(true);
	expect(isVisible(page.getByTestId("none"))).toBe(false);
	expect(isVisible(page.getByTestId("invisible"))).toBe(false);
	expect(isVisible(page.getByTestId("nested"))).toBe(false);
	expect(isVisible(page.getByTestId("empty"))).toBe(false);
	expect(isVisible(page.getByTestId("absent"))).toBe(false);
	const detached = document.createElement("p");
	detached.textContent = "detached";
	expect(isElementVisible(detached)).toBe(false);
});

test("isVisible and expectHidden look at every match, not just the first", async () => {
	document.body.innerHTML = `
		<p class="item" style="display: none">one</p>
		<p class="item">two</p>`;
	const items = page.locator(".item");
	expect(isVisible(items)).toBe(true);
	await expect(expectHidden(items)).rejects.toThrow();
	(items.nth(1).element() as HTMLElement).style.visibility = "hidden";
	await expectHidden(items);
});

test("expectHidden passes for absent, display: none and visibility: hidden", async () => {
	document.body.innerHTML = `
		<p data-testid="none" style="display: none">none</p>
		<p data-testid="invisible" style="visibility: hidden">invisible</p>`;
	await expectHidden(page.getByTestId("absent"));
	await expectHidden(page.getByTestId("none"));
	await expectHidden(page.getByTestId("invisible"));
	document.body.innerHTML = `<p data-testid="shown">shown</p>`;
	await expect(expectHidden(page.getByTestId("shown"))).rejects.toThrow();
});

test("expectTexts compares one normalized entry per match, in order", async () => {
	document.body.innerHTML = `
		<li>  First
			item </li>
		<li>Second <b>item</b></li>
		<li>Job #42</li>`;
	const items = page.locator("li");
	await expectTexts(items, ["First item", "Second  item", /^Job #\d+$/]);
	// A string is the whole text, not a substring.
	await expect(
		expectTexts(items, ["First", "Second item", /Job/]),
	).rejects.toThrow();
	// Order and count matter.
	await expect(
		expectTexts(items, ["Second item", "First item", /Job/]),
	).rejects.toThrow();
	await expect(expectTexts(items, ["First item"])).rejects.toThrow();
});

test("expectCount waits for the number of matches", async () => {
	document.body.innerHTML = "<ul><li>one</li></ul>";
	const items = page.locator("li");
	await expectCount(items, 1);
	setTimeout(() => {
		document
			.querySelector("ul")
			?.insertAdjacentHTML("beforeend", "<li>two</li>");
	}, 50);
	await expectCount(items, 2);
	await expectCount(page.locator("ol"), 0);
	await expect(expectCount(items, 3)).rejects.toThrow();
});
