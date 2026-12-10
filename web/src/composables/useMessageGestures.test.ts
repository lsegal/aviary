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
	const gestures = useMessageGestures({ onSwipeReply, onLongPress });
	return { ...gestures, onSwipeReply, onLongPress };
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
			expect(g.onLongPress).toHaveBeenCalledExactlyOnceWith("a");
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
			expect(g.onLongPress).toHaveBeenCalledExactlyOnceWith("a");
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
});
