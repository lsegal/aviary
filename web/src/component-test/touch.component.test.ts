// The harness's touch emulation (#1717): a touch screen matches
// `(hover: none)` and `(pointer: coarse)` while it is on, delivers real touch
// events, and leaves the next test a hovering mouse.
import { expect, test } from "vitest";
import { commands } from "vitest/browser";

const matches = (query: string) => matchMedia(query).matches;

test("touch emulation makes the page a touch screen", async () => {
	await commands.setTouch(true);
	expect(matches("(hover: none)")).toBe(true);
	expect(matches("(pointer: coarse)")).toBe(true);
	expect(matches("(any-hover: hover)")).toBe(false);
});

test("taps, long presses and swipes arrive as touch events", async () => {
	await commands.setTouch(true);
	const target = document.createElement("div");
	target.style.cssText =
		"position:fixed;left:0;top:0;width:200px;height:200px;touch-action:none";
	document.body.appendChild(target);
	const events: string[] = [];
	for (const type of ["touchstart", "touchmove", "touchend"])
		target.addEventListener(type, (e) => {
			const t = (e as TouchEvent).changedTouches[0];
			events.push(`${type}@${Math.round(t.clientX)},${Math.round(t.clientY)}`);
		});

	await commands.tap(50, 60);
	expect(events).toEqual(["touchstart@50,60", "touchend@50,60"]);

	events.length = 0;
	const start = performance.now();
	await commands.longPress(20, 20, 300);
	expect(performance.now() - start).toBeGreaterThanOrEqual(300);
	expect(events).toEqual(["touchstart@20,20", "touchend@20,20"]);

	events.length = 0;
	await commands.swipe({ x: 10, y: 10 }, { x: 10, y: 110 }, { steps: 2 });
	expect(events).toEqual([
		"touchstart@10,10",
		"touchmove@10,60",
		"touchmove@10,110",
		"touchend@10,110",
	]);
});

// After the touch tests, as the setup's afterEach turns emulation off.
test("the next test has a hovering mouse again", () => {
	expect(matches("(hover: hover)")).toBe(true);
	expect(matches("(pointer: fine)")).toBe(true);
});
