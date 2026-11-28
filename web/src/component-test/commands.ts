import type {} from "@vitest/browser-playwright";
import type { CDPSession } from "@playwright/test";
import type { BrowserCommand } from "vitest/node";

// Playwright's page input and emulation, for component tests (#1636) that
// need real keyboard and pointer events or media emulation. Coordinates are
// client coordinates inside the test iframe; these offset them by the
// iframe's position on the runner page.

type MouseButton = "left" | "right" | "middle";
type Context = Parameters<BrowserCommand>[0];

async function frameOffset(context: Context) {
	const frame = await context.frame();
	const box = await (await frame.frameElement()).boundingBox();
	return { x: box?.x ?? 0, y: box?.y ?? 0 };
}

export const mouseMove: BrowserCommand<
	[x: number, y: number, steps?: number]
> = async (context, x, y, steps = 1) => {
	const offset = await frameOffset(context);
	await context.page.mouse.move(offset.x + x, offset.y + y, { steps });
};

export const mouseDown: BrowserCommand<
	[button?: MouseButton, clickCount?: number]
> = async (context, button = "left", clickCount = 1) => {
	await context.page.mouse.down({ button, clickCount });
};

export const mouseUp: BrowserCommand<
	[button?: MouseButton, clickCount?: number]
> = async (context, button = "left", clickCount = 1) => {
	await context.page.mouse.up({ button, clickCount });
};

export const mouseWheel: BrowserCommand<[dx: number, dy: number]> = async (
	context,
	dx,
	dy,
) => {
	await context.page.mouse.wheel(dx, dy);
};

/** page.keyboard.press: Playwright key names such as "Escape",
 * "Control+k" or "ArrowDown". */
export const keyPress: BrowserCommand<[key: string]> = async (context, key) => {
	await context.page.keyboard.press(key);
};

/** page.keyboard.type into the focused element. */
export const keyType: BrowserCommand<[text: string]> = async (
	context,
	text,
) => {
	await context.page.keyboard.type(text);
};

/** page.emulateMedia, e.g. { colorScheme: "dark" } or
 * { reducedMotion: "reduce" }. */
export const emulateMedia: BrowserCommand<
	[options: Record<string, string | null>]
> = async (context, options) => {
	await context.page.emulateMedia(options as never);
};

// Touch (#1717): CDP touch emulation and touch input on the test page, for
// tests that need a touch screen, where `(hover: none)` and
// `(pointer: coarse)` match and taps, long presses and swipes are real touch
// events. The setup turns emulation off after every test.

const sessions = new WeakMap<object, Promise<CDPSession>>();

/** The page's CDP session, opened once per page. */
function cdp(context: Context): Promise<CDPSession> {
	let session = sessions.get(context.page);
	if (!session) {
		session = context.page.context().newCDPSession(context.page);
		sessions.set(context.page, session);
	}
	return session;
}

/** Turns touch emulation on or off: a touch screen with no hovering pointer,
 * as a Playwright context with hasTouch and isMobile. While it is on, mouse
 * input is delivered as touch too. */
export const setTouch: BrowserCommand<[enabled: boolean]> = async (
	context,
	enabled,
) => {
	const session = await cdp(context);
	await session.send("Emulation.setTouchEmulationEnabled", {
		enabled,
		maxTouchPoints: enabled ? 5 : undefined,
	});
	await session.send("Emulation.setEmitTouchEventsForMouse", {
		enabled,
		configuration: enabled ? "mobile" : undefined,
	});
};

type TouchType = "touchStart" | "touchMove" | "touchEnd" | "touchCancel";

/** Input.dispatchTouchEvent with one touch point at client (x, y) in the
 * test iframe, or none for touchEnd and touchCancel. */
export const touch: BrowserCommand<[type: TouchType, x?: number, y?: number]> =
	async (context, type, x, y) => {
		const session = await cdp(context);
		const offset = await frameOffset(context);
		await session.send("Input.dispatchTouchEvent", {
			type,
			touchPoints:
				x === undefined
					? []
					: [{ x: offset.x + x, y: offset.y + (y ?? 0) }],
		});
	};

/** A tap at client (x, y): touch down and up, as page.tap. */
export const tap: BrowserCommand<[x: number, y: number]> = async (
	context,
	x,
	y,
) => {
	await touch(context, "touchStart", x, y);
	await touch(context, "touchEnd");
};

/** Holds a touch at client (x, y) for `ms`, then lifts it unless `hold`
 * keeps it down for a following swipe. */
export const longPress: BrowserCommand<
	[x: number, y: number, ms?: number, hold?: boolean]
> = async (context, x, y, ms = 600, hold = false) => {
	await touch(context, "touchStart", x, y);
	await new Promise((resolve) => setTimeout(resolve, ms));
	if (!hold) await touch(context, "touchEnd");
};

/** Swipes from (x1, y1) to (x2, y2) in `steps` moves. With `started`, the
 * touch is already down (after longPress with `hold`). */
export const swipe: BrowserCommand<
	[x1: number, y1: number, x2: number, y2: number, steps?: number, started?: boolean]
> = async (context, x1, y1, x2, y2, steps = 6, started = false) => {
	if (!started) await touch(context, "touchStart", x1, y1);
	for (let i = 1; i <= steps; i++) {
		await touch(
			context,
			"touchMove",
			x1 + ((x2 - x1) * i) / steps,
			y1 + ((y2 - y1) * i) / steps,
		);
	}
	await touch(context, "touchEnd");
};

declare module "vitest/browser" {
	interface BrowserCommands {
		mouseMove(x: number, y: number, steps?: number): Promise<void>;
		mouseDown(button?: MouseButton, clickCount?: number): Promise<void>;
		mouseUp(button?: MouseButton, clickCount?: number): Promise<void>;
		mouseWheel(dx: number, dy: number): Promise<void>;
		keyPress(key: string): Promise<void>;
		keyType(text: string): Promise<void>;
		emulateMedia(options: Record<string, string | null>): Promise<void>;
		setTouch(enabled: boolean): Promise<void>;
		touch(type: TouchType, x?: number, y?: number): Promise<void>;
		tap(x: number, y: number): Promise<void>;
		longPress(x: number, y: number, ms?: number, hold?: boolean): Promise<void>;
		swipe(
			x1: number,
			y1: number,
			x2: number,
			y2: number,
			steps?: number,
			started?: boolean,
		): Promise<void>;
	}
}
