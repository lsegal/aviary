// Touch input on an element, for the touch-screen scenarios (#1717). Turn
// touch emulation on first with commands.setTouch(true).
import { commands, type Locator } from "vitest/browser";
import { boundingBoxOf } from "./box";

/** Taps the element's center, as Playwright's locator.tap. */
export async function tapOn(locator: Locator): Promise<void> {
	const box = await boundingBoxOf(locator);
	await commands.tap(box.x + box.width / 2, box.y + box.height / 2);
}
