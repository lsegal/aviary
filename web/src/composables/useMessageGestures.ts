import { ref } from "vue";
import { LONG_PRESS_MS, SWIPE_REPLY_PX } from "../lib/chatReactions";

// Gestures on chat messages (#2639, #2656): swiping a message right starts a
// reply, holding it still (a finger or the mouse button) opens its message
// menu, and a mouse click selects it so its actions show. Only horizontal
// drags that clearly lead a vertical one count as a swipe, so the chat
// still scrolls; messages set touch-action: pan-y, leaving horizontal moves
// to this code. A hold never selects text: the browser's own menu and
// selection are cancelled, and a mouse that moves before the hold fires is
// selecting text, so the hold is dropped.

/** How far a finger or mouse may move before it is no longer holding still. */
const MOVE_SLOP_PX = 10;
/** How far a swiping message may slide. */
const MAX_SWIPE_PX = 90;
/** Mouse events this soon after a touch are the browser's emulation of it. */
const TOUCH_MOUSE_GAP_MS = 800;

type Mode = "idle" | "pending" | "swipe" | "scroll";

export interface MessageGestureHandlers {
	onTouchstart: (e: TouchEvent) => void;
	onTouchmove: (e: TouchEvent) => void;
	onTouchend: () => void;
	onTouchcancel: () => void;
	onMousedown: (e: MouseEvent) => void;
	onClick: (e: MouseEvent) => void;
	onContextmenu: (e: Event) => void;
	onSelectstart: (e: Event) => void;
}

/** Elements inside a message that handle their own clicks. */
const INTERACTIVE =
	"a, button, input, textarea, select, summary, video, audio, [role='button']";

function isInteractive(target: EventTarget | null): boolean {
	return target instanceof Element && target.closest(INTERACTIVE) !== null;
}

function clearSelection() {
	globalThis.getSelection?.()?.removeAllRanges();
}

export function useMessageGestures(options: {
	onSwipeReply: (key: string) => void;
	/** The message was held; el is its row. */
	onLongPress: (key: string, el: HTMLElement | null) => void;
	/** A plain mouse click on the message, not on a link or button and not
	 * ending a text selection. */
	onClick?: (key: string) => void;
}) {
	/** The message being swiped and how far it has slid. */
	const swipeKey = ref("");
	const swipeOffset = ref(0);

	let mode: Mode = "idle";
	let activeKey = "";
	let startX = 0;
	let startY = 0;
	let timer: ReturnType<typeof setTimeout> | undefined;
	/** The hold fired for this message, and its press has not ended. */
	let longPressedKey = "";
	let lastTouch = 0;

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

	function startHold(
		key: string,
		el: HTMLElement | null,
		x: number,
		y: number,
	) {
		mode = "pending";
		activeKey = key;
		startX = x;
		startY = y;
		longPressedKey = "";
		clearTimer();
		timer = setTimeout(() => {
			if (mode !== "pending" || activeKey !== key) return;
			longPressedKey = key;
			mode = "idle";
			clearSelection();
			options.onLongPress(key, el);
		}, LONG_PRESS_MS);
	}

	/** Follows a mouse press on the document until the button comes up. */
	function trackMouse(key: string) {
		const blockSelect = (e: Event) => {
			if (longPressedKey === key) e.preventDefault();
		};
		const move = (e: MouseEvent) => {
			if (activeKey !== key || mode !== "pending") return;
			if (
				Math.abs(e.clientX - startX) > MOVE_SLOP_PX ||
				Math.abs(e.clientY - startY) > MOVE_SLOP_PX
			) {
				reset();
			}
		};
		const up = () => {
			document.removeEventListener("mousemove", move, true);
			document.removeEventListener("mouseup", up, true);
			document.removeEventListener("selectstart", blockSelect, true);
			if (longPressedKey === key) clearSelection();
			if (activeKey === key) reset();
		};
		document.addEventListener("mousemove", move, true);
		document.addEventListener("mouseup", up, true);
		document.addEventListener("selectstart", blockSelect, true);
	}

	function bind(key: string): MessageGestureHandlers {
		return {
			onTouchstart(e) {
				lastTouch = Date.now();
				if (e.touches.length !== 1) {
					reset();
					return;
				}
				const t = e.touches[0];
				startHold(
					key,
					(e.currentTarget as HTMLElement | null) ?? null,
					t.clientX,
					t.clientY,
				);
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
				lastTouch = Date.now();
				if (activeKey !== key) return;
				const replied = mode === "swipe" && swipeOffset.value >= SWIPE_REPLY_PX;
				reset();
				if (replied) options.onSwipeReply(key);
			},
			onTouchcancel() {
				if (activeKey === key) reset();
			},
			onMousedown(e) {
				if (e.button !== 0 || Date.now() - lastTouch < TOUCH_MOUSE_GAP_MS) {
					return;
				}
				if (isInteractive(e.target)) return;
				startHold(
					key,
					(e.currentTarget as HTMLElement | null) ?? null,
					e.clientX,
					e.clientY,
				);
				trackMouse(key);
			},
			onClick(e) {
				if (longPressedKey === key) {
					// The click that ends a hold belongs to the hold.
					longPressedKey = "";
					e.preventDefault();
					e.stopPropagation();
					return;
				}
				if (Date.now() - lastTouch < TOUCH_MOUSE_GAP_MS) return;
				if (isInteractive(e.target)) return;
				const selection = window.getSelection();
				if (selection && !selection.isCollapsed) return;
				options.onClick?.(key);
			},
			// A hold opens the message menu, not the browser's own menu.
			onContextmenu(e) {
				if (
					longPressedKey === key ||
					(activeKey === key && mode === "pending")
				) {
					e.preventDefault();
				}
			},
			// Nor does a hold start selecting text.
			onSelectstart(e) {
				if (
					longPressedKey === key ||
					(activeKey === key &&
						mode === "pending" &&
						Date.now() - lastTouch < TOUCH_MOUSE_GAP_MS)
				) {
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
