import { ref } from "vue";
import {
	applyDisplayPrefs,
	DISPLAY_STORAGE_KEY,
	type DisplayPrefs,
	defaultDisplayPrefs,
	normalizeDisplayPrefs,
} from "../lib/displayPrefs";
import {
	clearPreferencesLocally,
	requestPreferences,
	storePreferencesLocally,
} from "../lib/preferencesApi";
import { useAuthStore } from "../stores/auth";
import { preferenceSaves } from "./preferenceSaves";

// The user's display preferences (#1093). As with the navigation
// preferences, the server keeps them per user so they follow the user
// across devices, and this browser keeps a copy, applied by index.html
// before the first paint and used whenever the server's can't be read or
// saved. Every change applies at once, with no Save button.

const ENDPOINT = "/api/preferences/display";

function storedPrefs(): DisplayPrefs {
	try {
		return normalizeDisplayPrefs(
			JSON.parse(localStorage.getItem(DISPLAY_STORAGE_KEY) ?? "null"),
		);
	} catch {
		return defaultDisplayPrefs();
	}
}

const prefs = ref<DisplayPrefs>(storedPrefs());
const systemDark = window.matchMedia("(prefers-color-scheme: dark)");
let loaded = false;
// Changes made while the server's copy is still loading (#2975): the
// fields set since, merged onto the server's copy when it arrives, or
// "reset" when the display was reset, which makes the server's copy stale.
// Null once it has arrived.
let early: Partial<DisplayPrefs> | "reset" | null = null;

function apply() {
	applyDisplayPrefs(prefs.value, systemDark.matches);
}

// The System theme follows the OS as it changes, without a reload.
systemDark.addEventListener("change", apply);
apply();

function show(next: DisplayPrefs) {
	prefs.value = next;
	storePreferencesLocally(DISPLAY_STORAGE_KEY, next);
	apply();
}

const saves = preferenceSaves(
	prefs.value,
	show,
	"display settings",
	"display-save-error",
);

export function useDisplayPrefs() {
	if (!loaded && useAuthStore().isLoggedIn) {
		loaded = true;
		early = {};
		void requestPreferences(ENDPOINT, "GET").then((remote) => {
			const changed = early;
			early = null;
			if (!remote || changed === "reset") return;
			const server = normalizeDisplayPrefs(remote);
			saves.confirm(server);
			show({ ...server, ...changed });
			// The saves made meanwhile sent the rest from this browser's
			// copy; send the server's with the changes on top instead.
			if (changed && Object.keys(changed).length > 0) {
				void saves.track(
					requestPreferences(ENDPOINT, "PUT", prefs.value),
					normalizeDisplayPrefs,
				);
			}
		});
	}
	return {
		prefs,
		/**
		 * Changes some preferences, here and on the server; a failed save
		 * puts them back and says so. Resolves whether the save succeeded.
		 */
		set(change: Partial<DisplayPrefs>) {
			const next = { ...prefs.value, ...change };
			if (early && early !== "reset") early = { ...early, ...change };
			show(next);
			return saves.track(
				requestPreferences(ENDPOINT, "PUT", next),
				normalizeDisplayPrefs,
			);
		},
		/** Restores the default display, here and on the server, as set does. */
		reset() {
			if (early) early = "reset";
			show(defaultDisplayPrefs());
			clearPreferencesLocally(DISPLAY_STORAGE_KEY);
			return saves.track(
				requestPreferences(ENDPOINT, "DELETE"),
				normalizeDisplayPrefs,
			);
		},
	};
}
