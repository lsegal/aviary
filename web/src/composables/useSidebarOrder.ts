import { getActivePinia } from "pinia";
import { ref } from "vue";
import {
	requestPreferences,
	storePreferencesLocally,
} from "../lib/preferencesApi";
import {
	arrangeByOrder,
	normalizeSidebarOrder,
	type SidebarOrder,
} from "../lib/sidebarOrder";
import { useAuthStore } from "../stores/auth";

// The user's order of the items inside each sidebar section (#2102). As
// with the navigation preferences, the server keeps it per user so it
// follows the user across devices and the mobile app, and this browser
// keeps a copy, read before the first render and used whenever the server's
// can't be read or saved. The sidebar, the narrow-screen rows, the rail's
// flyouts, the Code Loop board, the Channels page and the Tasks page all
// arrange their items through it.

const STORAGE_KEY = "aviary.sidebar.order";
const ENDPOINT = "/api/preferences/sidebar-order";

function storedOrder(): SidebarOrder {
	try {
		return normalizeSidebarOrder(
			JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "null"),
		);
	} catch {
		return {};
	}
}

const order = ref<SidebarOrder>(storedOrder());
let loaded = false;

function show(next: SidebarOrder) {
	order.value = next;
	storePreferencesLocally(STORAGE_KEY, next);
}

export function useSidebarOrder() {
	// Without Pinia, as in a list mounted on its own, the saved copy applies.
	if (!loaded && getActivePinia() && useAuthStore().isLoggedIn) {
		loaded = true;
		void requestPreferences(ENDPOINT, "GET").then((remote) => {
			if (remote) show(normalizeSidebarOrder(remote));
		});
	}
	return {
		order,
		/** items, given in the section's default order, in the user's order. */
		arrange<T>(section: string, items: readonly T[], key: (item: T) => string) {
			return arrangeByOrder(items, key, order.value[section]);
		},
		/** Whether the section has an order of the user's own. */
		isCustomized(section: string): boolean {
			return (order.value[section]?.length ?? 0) > 0;
		},
		/** Saves the section's order, given every item key it shows now. */
		save(section: string, keys: string[]) {
			show({ ...order.value, [section]: keys });
			void requestPreferences(ENDPOINT, "PUT", { section, order: keys });
		},
		/** Restores the section's default order, here and on the server. */
		reset(section: string) {
			const { [section]: _, ...rest } = order.value;
			show(rest);
			void requestPreferences(ENDPOINT, "PUT", { section, order: [] });
		},
	};
}
