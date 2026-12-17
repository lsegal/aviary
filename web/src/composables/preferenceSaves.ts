import { useToasts } from "./useToasts";

// Settings pages that save every change at once (Display, Notifications)
// show the change before the server confirms it. A save the server refuses,
// or that never reaches it, must not look saved (#2909): the change is put
// back to what the server last confirmed and an error toast says so.

export interface PreferenceSaves<T> {
	/** Records prefs as what the server holds. */
	confirm(prefs: T): void;
	/**
	 * Waits for a save, whose reply is undefined when it failed. A failed
	 * save that is still the latest one puts back the last confirmed prefs
	 * and shows an error toast. Resolves whether the save succeeded.
	 */
	track(
		reply: Promise<unknown>,
		normalize: (reply: unknown) => T,
	): Promise<boolean>;
}

export function preferenceSaves<T>(
	initial: T,
	revert: (prefs: T) => void,
	what: string,
	testId: string,
): PreferenceSaves<T> {
	let saved = initial;
	let latest = 0;
	return {
		confirm(prefs) {
			saved = prefs;
		},
		async track(reply, normalize) {
			const seq = ++latest;
			const result = await reply;
			if (result !== undefined) {
				saved = normalize(result);
				return true;
			}
			// A newer save carries this change too and decides the outcome.
			if (seq !== latest) return false;
			revert(saved);
			useToasts().show(
				`Couldn't save ${what}; the change was undone.`,
				"error",
				{ testId },
			);
			return false;
		},
	};
}
