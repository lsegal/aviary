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
// saved. Every change applies at once, with no Save button, and sends the
// server only what changed, so a tab or device left open doesn't undo a
// change made elsewhere; open pages reload them when another saves them
// (#2974).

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
// Counts local changes, so a server reply that answers an older change
// does not undo a newer one still on its way.
let changes = 0;
// Changes sent but not yet confirmed by the latest save.
let unsaved: Partial<DisplayPrefs> = {};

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

async function load() {
	const seen = changes;
	const remote = await requestPreferences(ENDPOINT, "GET");
	if (!remote) return;
	const next = normalizeDisplayPrefs(remote);
	saves.confirm(next);
	if (seen === changes) show(next);
}

/**
 * Reloads the server's display preferences once this page has loaded them,
 * so a change saved in another tab or device shows here (#2974).
 */
export function reloadDisplayPrefs() {
	return loaded ? load() : Promise.resolve();
}

function reloadWhenShown() {
	if (document.visibilityState === "visible") void reloadDisplayPrefs();
}

/**
 * Changes some preferences here at once, and on the server by sending only
 * what changed, which the server merges into what it has; its reply,
 * carrying changes made elsewhere, is then shown. A failed save puts them
 * back and says so. Resolves whether the save succeeded.
 */
async function set(change: Partial<DisplayPrefs>): Promise<boolean> {
	const seq = ++changes;
	show({ ...prefs.value, ...change });
	// Each save also carries the changes not yet confirmed, so a newer save
	// still lands an older one that failed while it was in flight.
	unsaved = { ...unsaved, ...change };
	const reply = requestPreferences(ENDPOINT, "PUT", unsaved);
	const ok = await saves.track(reply, normalizeDisplayPrefs);
	if (seq !== changes) return ok;
	unsaved = {};
	if (ok) show(normalizeDisplayPrefs(await reply));
	return ok;
}

export function useDisplayPrefs() {
	if (!loaded && useAuthStore().isLoggedIn) {
		loaded = true;
		void load();
		// A change made while this page was hidden shows when it comes back.
		document.addEventListener("visibilitychange", reloadWhenShown);
	}
	return {
		prefs,
		/** Changes some preferences, here and on the server. */
		set,
		/** Restores the default display, here and on the server, as set does. */
		reset() {
			changes++;
			unsaved = {};
			show(defaultDisplayPrefs());
			clearPreferencesLocally(DISPLAY_STORAGE_KEY);
			return saves.track(
				requestPreferences(ENDPOINT, "DELETE"),
				normalizeDisplayPrefs,
			);
		},
	};
}
