// Whether a page header's secondary actions move into its "…" menu: only
// when its action row has no room for them even as icons, such as a task's
// Revert, Reload and Duplicate on a narrow phone (#1576, #1692). The row's
// full width is measured while the actions show and remembered while they
// are in the menu, scaled with the text size, so they come back once the
// header is that wide again, at any window width or text size (#1093).

import { onBeforeUnmount, type Ref, ref, watch } from "vue";
import { fitsWidth } from "./useFitsWidth";

/**
 * Whether the actions stay collapsed: a shown row collapses when it is
 * wider than the room it has; a collapsed one opens again once the room
 * holds the width it had open.
 */
export function rowCollapsed(
	collapsed: boolean,
	row: number,
	openWidth: number,
	room: number,
): boolean {
	if (!collapsed) return !fitsWidth(row, room, 0);
	return !fitsWidth(openWidth, room, 0);
}

/**
 * The width row's items take on one line. The row is right-aligned, so it
 * overflows on the left, where scrollWidth does not count it.
 */
function contentWidth(row: HTMLElement): number {
	const widths = [...row.children]
		.map((el) => el.getBoundingClientRect().width)
		.filter((w) => w > 0);
	const gap = Number.parseFloat(getComputedStyle(row).columnGap) || 0;
	return (
		widths.reduce((sum, w) => sum + w, 0) + gap * Math.max(0, widths.length - 1)
	);
}

/**
 * Whether the header row holding anchor, its settings-actions row, should
 * collapse its secondary actions into "…".
 */
export function useRowOverflow(
	anchor: Ref<HTMLElement | null | undefined>,
): Ref<boolean> {
	const collapsed = ref(false);
	let openWidth = 0;
	/** The anchor's width when openWidth was measured. */
	let openAnchorWidth = 0;
	let observer: ResizeObserver | null = null;
	let mutations: MutationObserver | null = null;

	function elements() {
		const row = anchor.value?.closest<HTMLElement>(
			'[data-testid="settings-actions"]',
		);
		return { row, box: row?.parentElement };
	}

	function measure() {
		const { row, box } = elements();
		if (!row || !box) return;
		const style = getComputedStyle(box);
		const room =
			box.clientWidth -
			(Number.parseFloat(style.paddingLeft) || 0) -
			(Number.parseFloat(style.paddingRight) || 0);
		const width = contentWidth(row);
		const anchorWidth = anchor.value?.getBoundingClientRect().width ?? 0;
		if (!collapsed.value) {
			openWidth = width;
			openAnchorWidth = anchorWidth;
		}
		// The text size scales every action alike, so the remembered width
		// follows the anchor's change since it was measured.
		const scale =
			openAnchorWidth > 0 && anchorWidth > 0
				? anchorWidth / openAnchorWidth
				: 1;
		collapsed.value = rowCollapsed(
			collapsed.value,
			width,
			openWidth * scale,
			room,
		);
	}

	watch(
		anchor,
		() => {
			observer?.disconnect();
			mutations?.disconnect();
			observer = null;
			mutations = null;
			const { row, box } = elements();
			if (!row || !box) return;
			// The row's own box is clamped to the header, so it does not
			// resize when its actions grow, such as at a larger text size;
			// each action is observed, and actions coming and going re-measure.
			if (typeof ResizeObserver !== "undefined") {
				const resize = new ResizeObserver(() => measure());
				const observeAll = () => {
					resize.disconnect();
					resize.observe(box);
					resize.observe(row);
					for (const el of row.children) resize.observe(el);
				};
				observer = resize;
				observeAll();
				if (typeof MutationObserver !== "undefined") {
					mutations = new MutationObserver(() => {
						observeAll();
						measure();
					});
					mutations.observe(row, { childList: true });
				}
			}
			measure();
		},
		{ flush: "post", immediate: true },
	);
	onBeforeUnmount(() => {
		observer?.disconnect();
		mutations?.disconnect();
	});

	return collapsed;
}
