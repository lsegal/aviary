import { ref } from "vue";
import {
	emptyNavPrefs,
	hasStaleNavLists,
	NAV_LISTS,
	type NavList,
	type NavPrefs,
	normalizeNavPrefs,
	withOrder,
} from "../lib/navPrefs";
import {
	clearPreferencesLocally,
	requestPreferences,
	storePreferencesLocally,
} from "../lib/preferencesApi";
import { useAuthStore } from "../stores/auth";
import { preferenceSaves } from "./preferenceSaves";

// The user's navigation order and visibility (#1003). The server keeps them
// per user so they follow the user across devices; this browser keeps a
// copy, read before the first render and used whenever the server's can't
// be read. A change sends the server only the list it changed, so a tab or
// device left open doesn't undo a change made elsewhere; open pages reload
// them when another saves them (#2974). A save the server refuses or never
// receives is undone and reported (#2976), as on the Display and
// Notifications settings (#2916).

const STORAGE_KEY = "aviary.nav.prefs";
const ENDPOINT = "/api/preferences/navigation";

function storedPrefs(): NavPrefs {
	try {
		const raw = localStorage.getItem(STORAGE_KEY);
		if (!raw) return emptyNavPrefs();
		const parsed = JSON.parse(raw);
		const prefs = normalizeNavPrefs(parsed);
		if (hasStaleNavLists(parsed)) storePreferencesLocally(STORAGE_KEY, prefs);
		return prefs;
	} catch {
		return emptyNavPrefs();
	}
}

const prefs = ref<NavPrefs>(storedPrefs());
/** Shows hidden items in the sidebar and top row for this visit. */
const showHidden = ref(false);
let loaded = false;
// Counts local changes, so a server reply that answers an older change
// does not undo a newer one still on its way.
let changes = 0;
// Lists changed but not yet confirmed by the latest save.
let unsaved: NavChange = {};

/** Some lists of the navigation preferences, as the server merges them. */
interface NavChange {
	order?: Record<string, string[]>;
	hidden?: Record<string, string[]>;
}

function show(next: NavPrefs) {
	prefs.value = next;
	storePreferencesLocally(STORAGE_KEY, next);
}

const saves = preferenceSaves(
	prefs.value,
	show,
	"sidebar settings",
	"nav-save-error",
);

/**
 * Shows the change here at once and sends it to the server, which merges
 * it into what it has and replies with the result, carrying changes made
 * elsewhere. A failed save puts the sidebar back and says so. Resolves
 * whether the save succeeded.
 */
async function save(change: NavChange): Promise<boolean> {
	const seq = ++changes;
	show(
		normalizeNavPrefs({
			order: { ...prefs.value.order, ...change.order },
			hidden: { ...prefs.value.hidden, ...change.hidden },
		}),
	);
	// Each save also carries the lists not yet confirmed, so a newer save
	// still lands an older one that failed while it was in flight.
	unsaved = mergeNavChange(unsaved, change);
	const reply = requestPreferences(ENDPOINT, "PUT", unsaved);
	const ok = await saves.track(reply, normalizeNavPrefs);
	if (seq !== changes) return ok;
	unsaved = {};
	if (ok) show(normalizeNavPrefs(await reply));
	return ok;
}

/** The lists of a and b, with b's where both name one. */
function mergeNavChange(a: NavChange, b: NavChange): NavChange {
	const out: NavChange = {};
	for (const field of ["order", "hidden"] as const)
		if (a[field] || b[field]) out[field] = { ...a[field], ...b[field] };
	return out;
}

/** Empties the lists value holds that this version doesn't arrange. */
function staleListsRemoval(value: unknown): NavChange {
	const v = (value ?? {}) as Record<string, Record<string, unknown>>;
	const known = new Set<string>(NAV_LISTS);
	const empty = (field?: Record<string, unknown>) =>
		Object.fromEntries(
			Object.keys(field ?? {})
				.filter((list) => !known.has(list))
				.map((list) => [list, []]),
		);
	return { order: empty(v.order), hidden: empty(v.hidden) };
}

async function load() {
	const seen = changes;
	const remote = await requestPreferences(ENDPOINT, "GET");
	if (!remote) return;
	const next = normalizeNavPrefs(remote);
	saves.confirm(next);
	if (seen !== changes) return;
	show(next);
	// Drop a saved top-row order (#1015) from the server's copy too.
	if (hasStaleNavLists(remote)) void save(staleListsRemoval(remote));
}

/**
 * Reloads the server's navigation preferences once this page has loaded
 * them, so a change saved in another tab or device shows here (#2974).
 */
export function reloadNavPrefs() {
	return loaded ? load() : Promise.resolve();
}

function reloadWhenShown() {
	if (document.visibilityState === "visible") void reloadNavPrefs();
}

export function useNavPrefs() {
	if (!loaded && useAuthStore().isLoggedIn) {
		loaded = true;
		void load();
		// A change made while this page was hidden shows when it comes back.
		document.addEventListener("visibilitychange", reloadWhenShown);
	}
	return {
		prefs,
		showHidden,
		/** Saves the list's order, given the keys it shows now in order. */
		setOrder(list: NavList, shown: string[]) {
			const order = withOrder(prefs.value.order[list], shown);
			return save({ order: { [list]: order } });
		},
		isHidden(list: NavList, key: string): boolean {
			return prefs.value.hidden[list]?.includes(key) ?? false;
		},
		setHidden(list: NavList, key: string, hide: boolean) {
			const rest = (prefs.value.hidden[list] ?? []).filter((k) => k !== key);
			const hidden = hide ? [...rest, key] : rest;
			return save({ hidden: { [list]: hidden } });
		},
		/**
		 * Restores the built-in order and visibility, here and on the server,
		 * as a save does. Resolves whether the reset succeeded.
		 */
		reset() {
			changes++;
			unsaved = {};
			prefs.value = emptyNavPrefs();
			clearPreferencesLocally(STORAGE_KEY);
			return saves.track(
				requestPreferences(ENDPOINT, "DELETE"),
				normalizeNavPrefs,
			);
		},
	};
}
