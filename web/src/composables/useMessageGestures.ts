import { ref } from "vue";
import { LONG_PRESS_MS, SWIPE_REPLY_PX } from "../lib/chatReactions";

// Touch gestures on chat messages (#2639): swiping a message right starts a
// reply, and holding it still opens its reaction bar. Only horizontal drags
// that clearly lead a vertical one count as a swipe, so the chat still
// scrolls; messages set touch-action: pan-y, leaving horizontal moves to
// this code. Mouse input never reaches these handlers, so text selection on
// desktop is unaffected.

/** How far a finger may move before it is no longer holding still. */
const MOVE_SLOP_PX = 10;
/** How far a swiping message may slide. */
const MAX_SWIPE_PX = 90;

type Mode = "idle" | "pending" | "swipe" | "scroll";

export interface MessageGestureHandlers {
	onTouchstart: (e: TouchEvent) => void;
	onTouchmove: (e: TouchEvent) => void;
	onTouchend: () => void;
	onTouchcancel: () => void;
	onContextmenu: (e: Event) => void;
}

export function useMessageGestures(options: {
	onSwipeReply: (key: string) => void;
	onLongPress: (key: string) => void;
}) {
	/** The message being swiped and how far it has slid. */
	const swipeKey = ref("");
	const swipeOffset = ref(0);

	let mode: Mode = "idle";
	let activeKey = "";
	let startX = 0;
	let startY = 0;
	let timer: ReturnType<typeof setTimeout> | undefined;
	let longPressed = false;

	function clearTimer() {
		clearTimeout(timer);
		timer = undefined;
	}

	function reset() {
		clearTimer();
		mode = "idle";
		activeKey = "";
		swipeKey.value = "";
		swipeOffset.value = 0;
	}

	function bind(key: string): MessageGestureHandlers {
		return {
			onTouchstart(e) {
				if (e.touches.length !== 1) {
					reset();
					return;
				}
				const t = e.touches[0];
				mode = "pending";
				activeKey = key;
				startX = t.clientX;
				startY = t.clientY;
				longPressed = false;
				clearTimer();
				timer = setTimeout(() => {
					if (mode !== "pending" || activeKey !== key) return;
					longPressed = true;
					mode = "idle";
					options.onLongPress(key);
				}, LONG_PRESS_MS);
			},
			onTouchmove(e) {
				if (activeKey !== key || mode === "idle" || mode === "scroll") return;
				const t = e.touches[0];
				if (!t) return;
				const dx = t.clientX - startX;
				const dy = t.clientY - startY;
				if (Math.abs(dx) > MOVE_SLOP_PX || Math.abs(dy) > MOVE_SLOP_PX) {
					clearTimer();
				}
				if (mode === "pending") {
					if (dx > MOVE_SLOP_PX && dx > Math.abs(dy) * 1.5) {
						mode = "swipe";
						swipeKey.value = key;
					} else if (Math.abs(dy) > MOVE_SLOP_PX || dx < -MOVE_SLOP_PX) {
						mode = "scroll";
						return;
					} else {
						return;
					}
				}
				swipeOffset.value = Math.max(0, Math.min(MAX_SWIPE_PX, dx));
			},
			onTouchend() {
				if (activeKey !== key) return;
				const replied = mode === "swipe" && swipeOffset.value >= SWIPE_REPLY_PX;
				reset();
				if (replied) options.onSwipeReply(key);
			},
			onTouchcancel() {
				if (activeKey === key) reset();
			},
			// A hold opens the reaction bar, not the browser's own menu.
			onContextmenu(e) {
				if (longPressed || (activeKey === key && mode === "pending")) {
					e.preventDefault();
				}
			},
		};
	}

	/** How far message key has slid, in pixels. */
	function offset(key: string): number {
		return swipeKey.value === key ? swipeOffset.value : 0;
	}

	return { bind, offset, reset };
}
