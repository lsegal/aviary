// Mirrors web/e2e/helpers/analysisCache.ts for component tests (#1636).

export { analysisCache } from "../../../e2e/helpers/analysisCache";

let observer: MutationObserver | null = null;
let sawCheckingState = false;

/**
 * Records whether the cost feedback matched by selector ever showed
 * Checking…, from now on. Call it before rendering the page. Unlike the
 * spec's init script, the record survives reload(): it covers every page
 * load since the call.
 */
export function watchForChecking(
	selector = "[data-testid=task-cost-feedback]",
) {
	observer?.disconnect();
	sawCheckingState = false;
	observer = new MutationObserver(() => {
		for (const el of document.querySelectorAll(selector))
			if (el.getAttribute("data-state") === "checking") sawCheckingState = true;
	});
	observer.observe(document, {
		subtree: true,
		childList: true,
		attributes: true,
	});
}

export function sawChecking(): boolean {
	return sawCheckingState;
}
