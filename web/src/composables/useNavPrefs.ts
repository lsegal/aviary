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

// The user's navigation order and visibility (#1003). The server keeps them
// per user so they follow the user across devices; this browser keeps a
// copy, read before the first render and used whenever the server's can't
// be read or saved. A change sends the server only the list it changed, so
// a tab or device left open doesn't undo a change made elsewhere; open
// pages reload them when another saves them (#2974).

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

/** Some lists of the navigation preferences, as the server merges them. */
interface NavChange {
	order?: Record<string, string[]>;
	hidden?: Record<string, string[]>;
}

function show(next: NavPrefs) {
	prefs.value = next;
	storePreferencesLocally(STORAGE_KEY, next);
}

/**
 * Shows the change here and sends it to the server, which merges it into
 * what it has and replies with the result, carrying changes made
 * elsewhere.
 */
async function save(change: NavChange) {
	const seq = ++changes;
	show(
		normalizeNavPrefs({
			order: { ...prefs.value.order, ...change.order },
			hidden: { ...prefs.value.hidden, ...change.hidden },
		}),
	);
	const reply = await requestPreferences(ENDPOINT, "PUT", change);
	if (reply && seq === changes) show(normalizeNavPrefs(reply));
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
	if (!remote || seen !== changes) return;
	show(normalizeNavPrefs(remote));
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
			void save({ order: { [list]: order } });
		},
		isHidden(list: NavList, key: string): boolean {
			return prefs.value.hidden[list]?.includes(key) ?? false;
		},
		setHidden(list: NavList, key: string, hide: boolean) {
			const rest = (prefs.value.hidden[list] ?? []).filter((k) => k !== key);
			const hidden = hide ? [...rest, key] : rest;
			void save({ hidden: { [list]: hidden } });
		},
		/** Restores the built-in order and visibility, here and on the server. */
		reset() {
			changes++;
			prefs.value = emptyNavPrefs();
			clearPreferencesLocally(STORAGE_KEY);
			void requestPreferences(ENDPOINT, "DELETE");
		},
	};
}
