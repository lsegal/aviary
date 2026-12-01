// Touch input on an element, for the touch-screen scenarios (#1717). Turn
// touch emulation on first with commands.setTouch(true).
import { expect } from "vitest";
import { commands, type Locator } from "vitest/browser";
import { boundingBoxOf } from "./box";

/** Taps the element's center, as Playwright's locator.tap. */
export async function tapOn(locator: Locator): Promise<void> {
	const box = await boundingBoxOf(locator);
	await commands.tap(box.x + box.width / 2, box.y + box.height / 2);
}

/**
 * A synthetic touch tap, as Playwright's locator.tap with hasTouch: touch
 * pointerdown and pointerup at the element's center, then the click a tap
 * fires. Unlike tapOn it needs no commands.setTouch(true), and hover
 * handlers that only answer the mouse stay out of it.
 */
export async function syntheticTap(locator: Locator): Promise<void> {
	await expect.element(locator).toBeVisible();
	const el = locator.element() as HTMLElement;
	const r = el.getBoundingClientRect();
	const init: PointerEventInit = {
		bubbles: true,
		cancelable: true,
		composed: true,
		pointerType: "touch",
		isPrimary: true,
		pointerId: 1,
		clientX: r.left + r.width / 2,
		clientY: r.top + r.height / 2,
	};
	el.dispatchEvent(new PointerEvent("pointerdown", init));
	el.dispatchEvent(new PointerEvent("pointerup", init));
	el.click();
}
