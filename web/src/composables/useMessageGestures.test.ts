// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LONG_PRESS_MS, SWIPE_REPLY_PX } from "../lib/chatReactions";
import { useMessageGestures } from "./useMessageGestures";

type Point = { clientX: number; clientY: number };

// The handlers only read touches, so plain objects stand in for TouchEvents.
function touches(...points: Point[]): TouchEvent {
	return { touches: points } as unknown as TouchEvent;
}

function at(clientX: number, clientY: number): TouchEvent {
	return touches({ clientX, clientY });
}

function contextmenu() {
	const e = { preventDefault: vi.fn() };
	return { event: e as unknown as Event, preventDefault: e.preventDefault };
}

function setup() {
	const onSwipeReply = vi.fn();
	const onLongPress = vi.fn();
	const onClick = vi.fn();
	const gestures = useMessageGestures({ onSwipeReply, onLongPress, onClick });
	return { ...gestures, onSwipeReply, onLongPress, onClick };
}

/** A mouse event on target, with its currentTarget set as a listener sees it. */
function mouse(
	type: string,
	init: MouseEventInit & { target?: Element; currentTarget?: Element } = {},
): MouseEvent {
	const e = new MouseEvent(type, { bubbles: true, cancelable: true, ...init });
	if (init.target) Object.defineProperty(e, "target", { value: init.target });
	if (init.currentTarget) {
		Object.defineProperty(e, "currentTarget", { value: init.currentTarget });
	}
	return e;
}

function cancelable(type: string): Event {
	return new Event(type, { cancelable: true });
}

describe("useMessageGestures", () => {
	beforeEach(() => {
		vi.useFakeTimers();
	});

	afterEach(() => {
		expect(vi.getTimerCount()).toBe(0);
		vi.useRealTimers();
	});

	describe("long press", () => {
		it("calls onLongPress after LONG_PRESS_MS of holding still", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(100, 100));
			vi.advanceTimersByTime(LONG_PRESS_MS - 1);
			expect(g.onLongPress).not.toHaveBeenCalled();
			vi.advanceTimersByTime(1);
			expect(g.onLongPress).toHaveBeenCalledExactlyOnceWith("a", null);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
		});

		it("keeps the hold through a move within the slop", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(100, 100));
			a.onTouchmove(at(105, 104));
			expect(g.offset("a")).toBe(0);
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).toHaveBeenCalledExactlyOnceWith("a", null);
		});

		it("is cancelled by moving past the slop", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(100, 100));
			a.onTouchmove(at(100, 120));
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
			a.onTouchend();
		});

		it("ignores a timer that outlived its gesture", () => {
			// Every state change clears the timer, so its guard only matters if a
			// clear is missed; disable clearTimeout so the stale timers still fire.
			const spy = vi
				.spyOn(globalThis, "clearTimeout")
				.mockImplementation(() => {});
			try {
				const g = setup();
				const a = g.bind("a");
				const b = g.bind("b");
				a.onTouchstart(at(100, 100));
				b.onTouchstart(at(10, 10));
				a.onTouchcancel();
				b.onTouchmove(at(10, 40));
				vi.advanceTimersByTime(LONG_PRESS_MS);
				expect(g.onLongPress).not.toHaveBeenCalled();
			} finally {
				spy.mockRestore();
			}
		});
	});

	describe("swipe", () => {
		it("calls onSwipeReply on touchend after a rightward swipe past SWIPE_REPLY_PX", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(20, 102));
			expect(g.offset("a")).toBe(20);
			a.onTouchmove(at(SWIPE_REPLY_PX, 104));
			expect(g.offset("a")).toBe(SWIPE_REPLY_PX);
			a.onTouchend();
			expect(g.onSwipeReply).toHaveBeenCalledExactlyOnceWith("a");
			expect(g.offset("a")).toBe(0);
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
		});

		it("does not reply to a short swipe", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(SWIPE_REPLY_PX - 1, 100));
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
		});

		it("clamps the offset between 0 and 90 px and reports it only for the swiping key", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(20, 100));
			a.onTouchmove(at(500, 100));
			expect(g.offset("a")).toBe(90);
			expect(g.offset("b")).toBe(0);
			a.onTouchmove(at(-50, 100));
			expect(g.offset("a")).toBe(0);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
		});

		it("ignores a move with no touch point", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(30, 100));
			a.onTouchmove(touches());
			expect(g.offset("a")).toBe(30);
			a.onTouchend();
		});

		it("ignores moves from another message", () => {
			const g = setup();
			const a = g.bind("a");
			const b = g.bind("b");
			a.onTouchstart(at(0, 100));
			b.onTouchmove(at(80, 100));
			expect(g.offset("a")).toBe(0);
			expect(g.offset("b")).toBe(0);
			a.onTouchend();
		});
	});

	describe("scroll", () => {
		it("switches to scroll on a vertical move and stops tracking", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(5, 130));
			a.onTouchmove(at(80, 130));
			expect(g.offset("a")).toBe(0);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
		});

		it("switches to scroll on a leftward move", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(100, 100));
			a.onTouchmove(at(80, 100));
			a.onTouchmove(at(200, 100));
			expect(g.offset("a")).toBe(0);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
		});
	});

	describe("multi-touch and cancellation", () => {
		it("resets on a touchstart with more than one touch", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(70, 100));
			expect(g.offset("a")).toBe(70);
			a.onTouchstart(
				touches({ clientX: 70, clientY: 100 }, { clientX: 0, clientY: 0 }),
			);
			expect(g.offset("a")).toBe(0);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
		});

		it("ignores touchend and touchcancel for a message that is not active", () => {
			const g = setup();
			const a = g.bind("a");
			const b = g.bind("b");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(70, 100));
			b.onTouchend();
			b.onTouchcancel();
			expect(g.offset("a")).toBe(70);
			a.onTouchend();
			expect(g.onSwipeReply).toHaveBeenCalledExactlyOnceWith("a");
		});

		it("resets the active gesture on touchcancel", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(70, 100));
			a.onTouchcancel();
			expect(g.offset("a")).toBe(0);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
		});

		it("reset() clears the swipe and the pending hold", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(70, 100));
			g.reset();
			expect(g.offset("a")).toBe(0);
			a.onTouchmove(at(80, 100));
			expect(g.offset("a")).toBe(0);
			a.onTouchend();
			expect(g.onSwipeReply).not.toHaveBeenCalled();

			a.onTouchstart(at(0, 100));
			g.reset();
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
		});
	});

	describe("contextmenu", () => {
		it("prevents the browser menu while a hold is pending on the same message", () => {
			const g = setup();
			const a = g.bind("a");
			const b = g.bind("b");
			a.onTouchstart(at(0, 100));
			const same = contextmenu();
			a.onContextmenu(same.event);
			expect(same.preventDefault).toHaveBeenCalledOnce();
			const other = contextmenu();
			b.onContextmenu(other.event);
			expect(other.preventDefault).not.toHaveBeenCalled();
			a.onTouchcancel();
		});

		it("prevents the browser menu after a long press", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 100));
			vi.advanceTimersByTime(LONG_PRESS_MS);
			const e = contextmenu();
			a.onContextmenu(e.event);
			expect(e.preventDefault).toHaveBeenCalledOnce();
		});

		it("leaves the browser menu alone without a hold", () => {
			const g = setup();
			const a = g.bind("a");
			const idle = contextmenu();
			a.onContextmenu(idle.event);
			expect(idle.preventDefault).not.toHaveBeenCalled();

			a.onTouchstart(at(0, 100));
			a.onTouchmove(at(30, 100));
			const swiping = contextmenu();
			a.onContextmenu(swiping.event);
			expect(swiping.preventDefault).not.toHaveBeenCalled();
			a.onTouchend();
		});
	});

	describe("mouse", () => {
		it("opens the menu after holding the button still, passing the row", () => {
			const g = setup();
			const row = document.createElement("div");
			g.bind("a").onMousedown(
				mouse("mousedown", {
					button: 0,
					clientX: 5,
					clientY: 5,
					currentTarget: row,
				}),
			);
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).toHaveBeenCalledExactlyOnceWith("a", row);
			document.dispatchEvent(mouse("mouseup"));
		});

		it("blocks text selection after the hold until the button comes up, and swallows its click", () => {
			const g = setup();
			const a = g.bind("a");
			a.onMousedown(mouse("mousedown", { button: 0 }));
			vi.advanceTimersByTime(LONG_PRESS_MS);
			const select = cancelable("selectstart");
			document.dispatchEvent(select);
			expect(select.defaultPrevented).toBe(true);
			const own = cancelable("selectstart");
			a.onSelectstart(own);
			expect(own.defaultPrevented).toBe(true);
			document.dispatchEvent(mouse("mouseup"));
			const after = cancelable("selectstart");
			document.dispatchEvent(after);
			expect(after.defaultPrevented).toBe(false);

			const click = mouse("click");
			a.onClick(click);
			expect(click.defaultPrevented).toBe(true);
			expect(g.onClick).not.toHaveBeenCalled();
		});

		it("drops the hold when the mouse moves, leaving drag selection alone", () => {
			const g = setup();
			g.bind("a").onMousedown(
				mouse("mousedown", { button: 0, clientX: 0, clientY: 0 }),
			);
			document.dispatchEvent(mouse("mousemove", { clientX: 4, clientY: 4 }));
			document.dispatchEvent(mouse("mousemove", { clientX: 40, clientY: 0 }));
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).not.toHaveBeenCalled();
			document.dispatchEvent(mouse("mouseup"));
		});

		it("ignores other buttons, presses on controls, and emulated mouse after touch", () => {
			const g = setup();
			const a = g.bind("a");
			a.onMousedown(mouse("mousedown", { button: 2 }));
			const button = document.createElement("button");
			a.onMousedown(mouse("mousedown", { button: 0, target: button }));
			expect(vi.getTimerCount()).toBe(0);

			a.onTouchstart(at(0, 0));
			a.onTouchend();
			a.onMousedown(mouse("mousedown", { button: 0 }));
			expect(vi.getTimerCount()).toBe(0);
			a.onClick(mouse("click"));
			expect(g.onClick).not.toHaveBeenCalled();
			vi.setSystemTime(Date.now() + 1000);
		});

		it("reports a plain click, but not one on a control or ending a selection", () => {
			const g = setup();
			const a = g.bind("a");
			a.onClick(mouse("click", { target: document.createElement("a") }));
			expect(g.onClick).not.toHaveBeenCalled();

			const text = document.createElement("p");
			text.textContent = "hello";
			document.body.appendChild(text);
			const range = document.createRange();
			range.selectNodeContents(text);
			window.getSelection()?.addRange(range);
			a.onClick(mouse("click"));
			expect(g.onClick).not.toHaveBeenCalled();
			window.getSelection()?.removeAllRanges();
			text.remove();

			a.onClick(mouse("click", { target: document.createElement("div") }));
			expect(g.onClick).toHaveBeenCalledExactlyOnceWith("a");
		});
	});

	describe("touch drag selection (#2688)", () => {
		let row: HTMLElement;
		let text: Text;

		beforeEach(() => {
			row = document.createElement("div");
			text = document.createTextNode("0123456789abcdefghij");
			row.appendChild(text);
			document.body.appendChild(row);
			// One character per 10 px, from x = 0.
			Object.defineProperty(document, "caretPositionFromPoint", {
				configurable: true,
				value: (x: number) => ({
					offsetNode: text,
					offset: Math.max(0, Math.min(20, Math.round(x / 10))),
				}),
			});
		});

		afterEach(() => {
			Reflect.deleteProperty(document, "caretPositionFromPoint");
			window.getSelection()?.removeAllRanges();
			row.remove();
		});

		/** A touch on row's text, as its listener sees it. */
		function press(clientX: number, clientY: number, target: Node = text) {
			return {
				touches: [{ clientX, clientY }],
				target,
				currentTarget: row,
			} as unknown as TouchEvent;
		}

		function drag(clientX: number, clientY: number) {
			const preventDefault = vi.fn();
			const e = {
				touches: [{ clientX, clientY }],
				cancelable: true,
				preventDefault,
			} as unknown as TouchEvent;
			return { e, preventDefault };
		}

		it("selects from the press to the finger on a drag that moves before the hold, and never opens the menu", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(press(150, 10));
			expect(g.holding("a")).toBe(true);
			const first = drag(120, 12);
			a.onTouchmove(first.e);
			expect(first.preventDefault).toHaveBeenCalled();
			expect(g.holding("a")).toBe(false);
			expect(window.getSelection()?.toString()).toBe("cde");
			const next = drag(40, 14);
			a.onTouchmove(next.e);
			expect(next.preventDefault).toHaveBeenCalled();
			expect(window.getSelection()?.toString()).toBe("456789abcde");
			const selectstart = cancelable("selectstart");
			a.onSelectstart(selectstart);
			expect(selectstart.defaultPrevented).toBe(false);
			vi.advanceTimersByTime(LONG_PRESS_MS);
			a.onTouchend();
			expect(g.onLongPress).not.toHaveBeenCalled();
			expect(g.onSwipeReply).not.toHaveBeenCalled();
			expect(g.offset("a")).toBe(0);
			expect(window.getSelection()?.toString()).toBe("456789abcde");
		});

		it("opens the menu for a stationary hold, clearing any selection, and keeps the callout away until the press ends", () => {
			const g = setup();
			const a = g.bind("a");
			window.getSelection()?.setBaseAndExtent(text, 0, text, 5);
			a.onTouchstart(press(150, 10));
			a.onTouchmove(drag(154, 13).e);
			vi.advanceTimersByTime(LONG_PRESS_MS);
			expect(g.onLongPress).toHaveBeenCalledExactlyOnceWith("a", row);
			expect(window.getSelection()?.toString()).toBe("");
			expect(g.holding("a")).toBe(true);
			const menu = contextmenu();
			a.onContextmenu(menu.event);
			expect(menu.preventDefault).toHaveBeenCalled();
			a.onTouchend();
			expect(g.holding("a")).toBe(false);
		});

		it("leaves a vertical drag to scroll and a rightward drag to swipe", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(press(150, 10));
			const down = drag(140, 60);
			a.onTouchmove(down.e);
			expect(down.preventDefault).not.toHaveBeenCalled();
			a.onTouchend();
			a.onTouchstart(press(50, 10));
			a.onTouchmove(drag(130, 12).e);
			expect(g.offset("a")).toBe(80);
			a.onTouchend();
			expect(window.getSelection()?.toString() ?? "").toBe("");
			expect(g.onSwipeReply).toHaveBeenCalledExactlyOnceWith("a");
		});

		it("scrolls instead of selecting from a control or a sideways scroller", () => {
			const g = setup();
			const a = g.bind("a");
			const button = document.createElement("button");
			row.appendChild(button);
			a.onTouchstart(press(150, 10, button));
			const fromButton = drag(100, 10);
			a.onTouchmove(fromButton.e);
			expect(fromButton.preventDefault).not.toHaveBeenCalled();
			a.onTouchend();

			const pre = document.createElement("pre");
			pre.style.overflowX = "auto";
			Object.defineProperty(pre, "scrollWidth", { value: 500 });
			Object.defineProperty(pre, "clientWidth", { value: 100 });
			const code = document.createTextNode("code");
			pre.appendChild(code);
			row.appendChild(pre);
			a.onTouchstart(press(150, 10, pre));
			const fromCode = drag(100, 10);
			a.onTouchmove(fromCode.e);
			expect(fromCode.preventDefault).not.toHaveBeenCalled();
			a.onTouchend();
			expect(window.getSelection()?.toString() ?? "").toBe("");
		});
	});

	describe("selectstart", () => {
		it("blocks selection while a touch hold is pending or after it fires", () => {
			const g = setup();
			const a = g.bind("a");
			a.onTouchstart(at(0, 0));
			const pending = cancelable("selectstart");
			a.onSelectstart(pending);
			expect(pending.defaultPrevented).toBe(true);
			vi.advanceTimersByTime(LONG_PRESS_MS);
			const fired = cancelable("selectstart");
			a.onSelectstart(fired);
			expect(fired.defaultPrevented).toBe(true);
			const idle = cancelable("selectstart");
			g.bind("b").onSelectstart(idle);
			expect(idle.defaultPrevented).toBe(false);
		});
	});
});
