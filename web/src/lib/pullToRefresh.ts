// Pull-to-refresh for the installed app (#1821). A standalone PWA has no
// reload button, and the document never scrolls (#1656), so neither the
// browser's own pull-to-refresh nor iOS's is there to refresh it.

/** How far the indicator must be pulled, in pixels, to refresh on release. */
export const PULL_THRESHOLD = 70;
/** The farthest the indicator follows the finger, in pixels. */
export const PULL_MAX = 120;
/** How far a finger moves before the gesture counts as a pull or not. */
export const PULL_SLOP = 10;
/** The share of the finger's travel the indicator follows. */
const RESISTANCE = 0.5;

/** How far the indicator shows for a finger dragged dy pixels down. */
export function pullDistance(dy: number): number {
	if (dy <= 0) return 0;
	return Math.min(PULL_MAX, dy * RESISTANCE);
}

export type PullPhase = "idle" | "pending" | "pulling" | "refreshing";

/**
 * Follows one touch from start to release and decides whether it is a pull.
 * A touch that may pull starts pending; moving down past the slop makes it a
 * pull, and moving sideways or up first gives it back to the page's own
 * scrolling for the rest of the touch.
 */
export class PullGesture {
	phase: PullPhase = "idle";
	distance = 0;
	private x = 0;
	private y = 0;

	/** A touch starts at x, y; canPull says whether the page may pull here. */
	start(x: number, y: number, canPull: boolean) {
		if (this.phase === "refreshing") return;
		this.distance = 0;
		this.phase = canPull ? "pending" : "idle";
		this.x = x;
		this.y = y;
	}

	/** The touch moved to x, y. Returns whether the move belongs to the pull. */
	move(x: number, y: number): boolean {
		const dx = x - this.x;
		const dy = y - this.y;
		if (this.phase === "pending") {
			if (Math.abs(dx) < PULL_SLOP && Math.abs(dy) < PULL_SLOP) return false;
			if (dy <= 0 || Math.abs(dx) >= dy) {
				this.phase = "idle";
				return false;
			}
			this.phase = "pulling";
			this.y += PULL_SLOP;
		}
		if (this.phase !== "pulling") return false;
		this.distance = pullDistance(y - this.y);
		return true;
	}

	/** The touch ended or was cancelled. Returns whether to refresh now. */
	end(cancelled = false): boolean {
		if (this.phase === "refreshing") return false;
		const refresh =
			!cancelled && this.phase === "pulling" && this.distance >= PULL_THRESHOLD;
		this.phase = refresh ? "refreshing" : "idle";
		if (refresh) this.distance = PULL_THRESHOLD;
		else this.distance = 0;
		return refresh;
	}

	/** The refresh finished; the indicator goes away. */
	done() {
		this.phase = "idle";
		this.distance = 0;
	}
}

// Places a pull never starts from: dialogs, popovers and menus, and the
// fields a drag selects text or moves a caret in.
const NO_PULL = [
	"[role=dialog]",
	"[role=alertdialog]",
	"[role=menu]",
	"[role=listbox]",
	"[data-radix-popper-content-wrapper]",
	"[data-no-pull-refresh]",
	"input",
	"textarea",
	"select",
	"[contenteditable]:not([contenteditable=false])",
].join(",");

/** Whether el is a field that takes typing, so its focus blocks a pull. */
export function isTextField(el: Element | null): boolean {
	return !!el?.closest(
		"input, textarea, select, [contenteditable]:not([contenteditable=false])",
	);
}

/**
 * Whether a touch on target, inside the pane root, may start a pull: nothing
 * between them is scrolled away from its top, no field has focus, no text is
 * selected, and the touch is not in a dialog, popover or field.
 */
export function canStartPull(
	target: Element | null,
	root: Element,
	doc: Document = document,
): boolean {
	if (!target || !root.contains(target)) return false;
	if (target.closest(NO_PULL)) return false;
	if (isTextField(doc.activeElement)) return false;
	const selection = doc.getSelection();
	if (selection && !selection.isCollapsed && selection.toString()) return false;
	for (let el: Element | null = target; el; el = el.parentElement) {
		if (el.scrollTop > 0) return false;
		if (el === root) return true;
	}
	return false;
}
