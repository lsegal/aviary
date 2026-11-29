import { onBeforeUnmount, onMounted, type Ref, ref } from "vue";
import {
	canStartPull,
	PullGesture,
	type PullPhase,
} from "../lib/pullToRefresh";

/**
 * A custom pull-to-refresh on the app's main pane (#1821): with whatever is
 * under the finger scrolled to its top, dragging down pulls an indicator
 * that, released past the threshold, runs refresh. Touch-only, so mouse and
 * trackpad input on desktop never starts one.
 */
export function usePullToRefresh(
	pane: Ref<HTMLElement | null | undefined>,
	canPull: () => boolean,
	refresh: () => Promise<void>,
) {
	const gesture = new PullGesture();
	const phase = ref<PullPhase>("idle");
	const distance = ref(0);

	function sync() {
		phase.value = gesture.phase;
		distance.value = gesture.distance;
	}

	function onTouchStart(e: TouchEvent) {
		const root = pane.value;
		const touch = e.touches.length === 1 ? e.touches[0] : null;
		if (!root || !touch) {
			if (gesture.phase !== "refreshing") gesture.end(true);
			sync();
			return;
		}
		gesture.start(
			touch.clientX,
			touch.clientY,
			canPull() &&
				canStartPull(e.target instanceof Element ? e.target : null, root),
		);
		sync();
	}

	function onTouchMove(e: TouchEvent) {
		const touch = e.touches.length === 1 ? e.touches[0] : null;
		if (!touch) return;
		// The pull owns the move, so neither the page nor the browser's own
		// pull-to-refresh scrolls with it.
		if (gesture.move(touch.clientX, touch.clientY) && e.cancelable)
			e.preventDefault();
		sync();
	}

	function onTouchEnd(e: Event) {
		void release(e.type === "touchcancel");
	}

	async function release(cancelled: boolean) {
		const go = gesture.end(cancelled);
		sync();
		if (!go) return;
		try {
			await refresh();
		} finally {
			gesture.done();
			sync();
		}
	}

	const listeners: [string, EventListener, AddEventListenerOptions][] = [
		["touchstart", onTouchStart as EventListener, { passive: true }],
		["touchmove", onTouchMove as EventListener, { passive: false }],
		["touchend", onTouchEnd, { passive: true }],
		["touchcancel", onTouchEnd, { passive: true }],
	];

	onMounted(() => {
		for (const [type, fn, opts] of listeners)
			pane.value?.addEventListener(type, fn, opts);
	});
	onBeforeUnmount(() => {
		for (const [type, fn] of listeners)
			pane.value?.removeEventListener(type, fn);
	});

	return { phase, distance };
}
