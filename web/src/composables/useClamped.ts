// Whether a line-clamped element cuts its text off, kept current as the
// element resizes or its text changes, so a card shows "more" only when
// there is more to see (#1823).

import { onBeforeUnmount, type Ref, ref, watch } from "vue";

/** Whether content of scrollHeight overflows a box clientHeight tall. */
export function isClamped(scrollHeight: number, clientHeight: number): boolean {
	return scrollHeight > clientHeight + 1;
}

type Target = HTMLElement | { $el: HTMLElement } | null | undefined;

function node(target: Target): HTMLElement | undefined {
	if (!target) return undefined;
	return target instanceof HTMLElement ? target : target.$el;
}

/**
 * Whether target's text overflows its clamp, measured when it mounts,
 * resizes, or text changes.
 */
export function useClamped(
	target: Ref<Target>,
	text: () => string,
): Ref<boolean> {
	const clamped = ref(false);
	let observer: ResizeObserver | null = null;

	function measure() {
		const el = node(target.value);
		clamped.value = !!el && isClamped(el.scrollHeight, el.clientHeight);
	}

	watch(
		() => node(target.value),
		(el) => {
			observer?.disconnect();
			observer = null;
			if (el && typeof ResizeObserver !== "undefined") {
				// Measure on the next frame: showing "more" from inside the
				// observer's callback would change layout mid-delivery.
				observer = new ResizeObserver(() => requestAnimationFrame(measure));
				observer.observe(el);
			}
			measure();
		},
		{ flush: "post" },
	);
	watch(text, measure, { flush: "post" });
	onBeforeUnmount(() => observer?.disconnect());
	return clamped;
}
