// Whether a page header's secondary actions move into its "…" menu: only
// when its action row has no room for them even as icons, such as a task's
// Revert, Reload and Duplicate on a narrow phone (#1576, #1692). The row's
// full width is measured while the actions show and remembered while they
// are in the menu, so they come back once the header is that wide again,
// at any window width or text size (#1093).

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
 * Whether the header row holding anchor, its settings-actions row, should
 * collapse its secondary actions into "…".
 */
export function useRowOverflow(
	anchor: Ref<HTMLElement | null | undefined>,
): Ref<boolean> {
	const collapsed = ref(false);
	let openWidth = 0;
	let observer: ResizeObserver | null = null;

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
		if (!collapsed.value) openWidth = row.scrollWidth;
		collapsed.value = rowCollapsed(
			collapsed.value,
			row.scrollWidth,
			openWidth,
			room,
		);
	}

	watch(
		anchor,
		() => {
			observer?.disconnect();
			observer = null;
			const { row, box } = elements();
			if (!row || !box) return;
			if (typeof ResizeObserver !== "undefined") {
				observer = new ResizeObserver(() => measure());
				observer.observe(box);
				observer.observe(row);
			}
			measure();
		},
		{ flush: "post", immediate: true },
	);
	onBeforeUnmount(() => observer?.disconnect());

	return collapsed;
}
