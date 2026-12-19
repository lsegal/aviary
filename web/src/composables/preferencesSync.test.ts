// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import type { Ref } from "vue";
import { DISPLAY_STORAGE_KEY } from "../lib/displayPrefs";
import {
	defaultNotificationPrefs,
	normalizeNotificationPrefs,
} from "../lib/notifications";
import {
	auth,
	fetchMock,
	reply,
	requestBodies,
	requests,
	settle,
	stored,
	usePreferencesHarness,
} from "../test/preferencesHarness";

vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));
// useNotifications also opens notifications and pauses tasks, which these
// tests don't reach.
vi.mock("../router", () => ({ default: {} }));
vi.mock("./useTaskPause", () => ({ useTaskPause: () => ({}) }));

// The sync contract every preferencesApi-backed composable shares (#2446):
// this browser's copy first, the server's copy once when signed in, and
// every change saved both here and on the server.

interface SyncState {
	value: Ref<unknown>;
	/** Makes the state equal `sample`. */
	change: () => unknown;
}

interface SyncCase {
	name: string;
	storageKey: string;
	endpoint: string;
	/**
	 * Imports a fresh copy of the composable (its state is module-level) and
	 * returns a function that calls it, exposing its state and a change that
	 * makes the state equal `sample`.
	 */
	load: () => Promise<() => SyncState>;
	/** A stored or server copy, already normalized. */
	sample: unknown;
	/** The state with nothing (or nothing readable) stored. */
	empty: unknown;
	/** The PUT body `change` sends. */
	putBody: unknown;
}

// The composables whose saves go through preferenceSaves also show the
// server's merged reply to each change and reload the server's copy, so a
// change made in another tab or device shows (#2908, #2974).

interface MergingState extends SyncState {
	/** Restores the defaults, making the state equal `empty`. */
	reset: () => unknown;
	/** Reloads the server's copy. */
	reload: () => Promise<unknown>;
}

interface MergingCase extends SyncCase {
	load: () => Promise<() => MergingState>;
	/** The server's reply to `change`: `sample` plus a change made elsewhere. */
	merged: unknown;
	/** Whether reloading waits until the server's copy was first loaded. */
	reloadsOnceLoaded: boolean;
}

const displayPrefs: MergingCase = {
	name: "useDisplayPrefs",
	storageKey: DISPLAY_STORAGE_KEY,
	endpoint: "/api/preferences/display",
	async load() {
		vi.resetModules();
		const { reloadDisplayPrefs, useDisplayPrefs } = await import(
			"./useDisplayPrefs"
		);
		return () => {
			const { prefs, set, reset } = useDisplayPrefs();
			return {
				value: prefs,
				change: () => set({ textSize: "large" }),
				reset,
				reload: reloadDisplayPrefs,
			};
		};
	},
	sample: { theme: "system", textSize: "large", toolCalls: "verbose" },
	empty: { theme: "system", textSize: "default", toolCalls: "verbose" },
	putBody: { textSize: "large" },
	merged: { theme: "dark", textSize: "large", toolCalls: "verbose" },
	reloadsOnceLoaded: true,
};

const navPrefs: MergingCase = {
	name: "useNavPrefs",
	storageKey: "aviary.nav.prefs",
	endpoint: "/api/preferences/navigation",
	async load() {
		vi.resetModules();
		const { reloadNavPrefs, useNavPrefs } = await import("./useNavPrefs");
		return () => {
			const { prefs, setOrder, reset } = useNavPrefs();
			return {
				value: prefs,
				change: () => setOrder("agentPages", ["chat", "jobs"]),
				reset,
				reload: reloadNavPrefs,
			};
		};
	},
	sample: { order: { agentPages: ["chat", "jobs"] }, hidden: {} },
	empty: { order: {}, hidden: {} },
	putBody: { order: { agentPages: ["chat", "jobs"] } },
	merged: {
		order: { agentPages: ["chat", "jobs"] },
		hidden: { systemPages: ["logs"] },
	},
	reloadsOnceLoaded: true,
};

const notifications: MergingCase = {
	name: "useNotifications",
	storageKey: "aviary.notifications.prefs",
	endpoint: "/api/preferences/notifications",
	async load() {
		vi.resetModules();
		const { useNotifications } = await import("./useNotifications");
		return () => {
			const { prefs, set, reset, reloadPrefs } = useNotifications();
			return {
				value: prefs,
				change: () => set({ inApp: false }),
				reset,
				reload: reloadPrefs,
			};
		};
	},
	sample: normalizeNotificationPrefs({
		...defaultNotificationPrefs(),
		inApp: false,
	}),
	empty: defaultNotificationPrefs(),
	putBody: { inApp: false },
	merged: normalizeNotificationPrefs({
		...defaultNotificationPrefs(),
		inApp: false,
		system: false,
	}),
	reloadsOnceLoaded: false,
};

const sidebarOrder: SyncCase = {
	name: "useSidebarOrder",
	storageKey: "aviary.sidebar.order",
	endpoint: "/api/preferences/sidebar-order",
	async load() {
		vi.resetModules();
		// The server's copy is read only with an active Pinia, as in the app.
		const pinia = await import("pinia");
		pinia.setActivePinia(pinia.createPinia());
		const { useSidebarOrder } = await import("./useSidebarOrder");
		return () => {
			const { order, save } = useSidebarOrder();
			return {
				value: order,
				change: () => save("chats:main", ["b", "a"]),
			};
		};
	},
	sample: { "chats:main": ["b", "a"] },
	empty: {},
	putBody: { section: "chats:main", order: ["b", "a"] },
};

const mergingCases = [displayPrefs, navPrefs, notifications];
const cases: SyncCase[] = [...mergingCases, sidebarOrder];

describe.each(cases)("$name preferences sync", (c) => {
	usePreferencesHarness();

	it("reads this browser's stored copy first", async () => {
		localStorage.setItem(c.storageKey, JSON.stringify(c.sample));
		const use = await c.load();
		expect(use().value.value).toEqual(c.sample);
	});

	it("falls back when the stored copy is corrupt", async () => {
		localStorage.setItem(c.storageKey, "{not json");
		const use = await c.load();
		expect(use().value.value).toEqual(c.empty);
	});

	it("does not ask the server when signed out", async () => {
		const use = await c.load();
		use();
		await settle();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("loads the server's copy once and mirrors it locally", async () => {
		auth.isLoggedIn = true;
		fetchMock.mockImplementation(() => reply(c.sample));
		const use = await c.load();
		const { value } = use();
		use();
		await vi.waitFor(() => expect(value.value).toEqual(c.sample));
		const gets = requests(c.endpoint, "GET");
		expect(gets).toHaveLength(1);
		expect(gets[0][1].headers.Authorization).toBe("Bearer tok");
		expect(stored(c.storageKey)).toEqual(c.sample);
		expect(requests(c.endpoint, "PUT")).toHaveLength(0);
	});

	it("keeps the local copy when the server can't be read", async () => {
		auth.isLoggedIn = true;
		localStorage.setItem(c.storageKey, JSON.stringify(c.sample));
		fetchMock.mockImplementation(() => reply({ error: "nope" }, false));
		const use = await c.load();
		const { value } = use();
		await vi.waitFor(() => expect(fetchMock).toHaveBeenCalled());
		await settle();
		expect(requests(c.endpoint, "GET")).toHaveLength(1);
		expect(value.value).toEqual(c.sample);
		expect(stored(c.storageKey)).toEqual(c.sample);
	});

	it("saves a change locally and PUTs it to the server", async () => {
		const use = await c.load();
		const { value, change } = use();
		change();
		expect(value.value).toEqual(c.sample);
		expect(stored(c.storageKey)).toEqual(c.sample);
		expect(requestBodies(c.endpoint, "PUT")).toEqual([c.putBody]);
	});
});

describe.each(mergingCases)("$name merged saves and reloads", (c) => {
	usePreferencesHarness();

	it("shows the server's merged reply, keeping changes made elsewhere", async () => {
		fetchMock.mockImplementation(() => reply(c.merged));
		const use = await c.load();
		const { value, change } = use();
		const saved = change();
		expect(value.value).toEqual(c.sample);
		expect(requestBodies(c.endpoint, "PUT")).toEqual([c.putBody]);
		await saved;
		expect(value.value).toEqual(c.merged);
		expect(stored(c.storageKey)).toEqual(c.merged);
	});

	it("ignores a save's reply that a newer change has overtaken", async () => {
		fetchMock.mockImplementation(() => reply(c.merged));
		const use = await c.load();
		const { value, change, reset } = use();
		const saved = change();
		void reset();
		await saved;
		await settle();
		expect(value.value).toEqual(c.empty);
	});

	it("reloads changes saved elsewhere", async () => {
		auth.isLoggedIn = true;
		const use = await c.load();
		const { value, reload } = use();
		await settle();
		fetchMock.mockImplementation(() => reply(c.merged));
		await reload();
		expect(value.value).toEqual(c.merged);
		expect(stored(c.storageKey)).toEqual(c.merged);
	});

	it("drops a reload that a local change has overtaken", async () => {
		auth.isLoggedIn = true;
		const use = await c.load();
		const { value, change, reload } = use();
		await settle();
		fetchMock.mockImplementation((_url, init) =>
			reply(init.method === "GET" ? c.empty : c.sample),
		);
		const reloaded = reload();
		void change();
		await reloaded;
		await settle();
		expect(value.value).toEqual(c.sample);
	});

	it("reloads the server's copy when the page is shown again", async () => {
		auth.isLoggedIn = true;
		const add = vi.spyOn(document, "addEventListener");
		const use = await c.load();
		const { value } = use();
		await settle();
		const onVisible = add.mock.calls.find(
			([type]) => type === "visibilitychange",
		)?.[1] as () => void;
		const gets = () => requests(c.endpoint, "GET").length;
		expect(gets()).toBe(1);

		const visibility = vi.spyOn(document, "visibilityState", "get");
		visibility.mockReturnValue("hidden");
		onVisible();
		expect(gets()).toBe(1);

		fetchMock.mockImplementation(() => reply(c.merged));
		visibility.mockReturnValue("visible");
		onVisible();
		await vi.waitFor(() => expect(value.value).toEqual(c.merged));
		expect(gets()).toBe(2);
		document.removeEventListener("visibilitychange", onVisible);
	});
});

describe.each(mergingCases.filter((c) => c.reloadsOnceLoaded))(
	"$name reloads once loaded",
	(c) => {
		usePreferencesHarness();

		it("does not reload before the server's copy was first loaded", async () => {
			const use = await c.load();
			await use().reload();
			expect(fetchMock).not.toHaveBeenCalled();
		});
	},
);
