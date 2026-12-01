// Mouse drags for the component tests.
import { commands, type Locator } from "vitest/browser";

/**
 * Drags the element's center by (dx, dy) with the mouse: press at the
 * center, move there in `steps` steps, release.
 */
export async function dragBy(
	locator: Locator,
	dx: number,
	dy = 0,
	steps = 1,
): Promise<void> {
	const box = locator.element().getBoundingClientRect();
	const x = box.x + box.width / 2;
	const y = box.y + box.height / 2;
	await commands.mouseMove(x, y);
	await commands.mouseDown();
	await commands.mouseMove(x + dx, y + dy, steps);
	await commands.mouseUp();
}
