// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import type { Ref } from "vue";
import { DISPLAY_STORAGE_KEY } from "../lib/displayPrefs";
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

// The sync contract every preferencesApi-backed composable shares (#2446):
// this browser's copy first, the server's copy once when signed in, and
// every change saved both here and on the server.

interface SyncCase {
	name: string;
	storageKey: string;
	endpoint: string;
	/**
	 * Imports a fresh copy of the composable (its state is module-level) and
	 * returns a function that calls it, exposing its state and a change that
	 * makes the state equal `sample`.
	 */
	load: () => Promise<() => { value: Ref<unknown>; change: () => void }>;
	/** A stored or server copy, already normalized. */
	sample: unknown;
	/** The state with nothing (or nothing readable) stored. */
	empty: unknown;
	/** The PUT body `change` sends. */
	putBody: unknown;
}

const cases: SyncCase[] = [
	{
		name: "useDisplayPrefs",
		storageKey: DISPLAY_STORAGE_KEY,
		endpoint: "/api/preferences/display",
		async load() {
			vi.resetModules();
			const { useDisplayPrefs } = await import("./useDisplayPrefs");
			return () => {
				const { prefs, set } = useDisplayPrefs();
				return {
					value: prefs,
					change: () =>
						set({ theme: "dark", textSize: "large", toolCalls: "verbose" }),
				};
			};
		},
		sample: { theme: "dark", textSize: "large", toolCalls: "verbose" },
		empty: { theme: "system", textSize: "default", toolCalls: "verbose" },
		putBody: { theme: "dark", textSize: "large", toolCalls: "verbose" },
	},
	{
		name: "useNavPrefs",
		storageKey: "aviary.nav.prefs",
		endpoint: "/api/preferences/navigation",
		async load() {
			vi.resetModules();
			const { useNavPrefs } = await import("./useNavPrefs");
			return () => {
				const { prefs, setOrder } = useNavPrefs();
				return {
					value: prefs,
					change: () => setOrder("agentPages", ["chat", "jobs"]),
				};
			};
		},
		sample: { order: { agentPages: ["chat", "jobs"] }, hidden: {} },
		empty: { order: {}, hidden: {} },
		putBody: { order: { agentPages: ["chat", "jobs"] }, hidden: {} },
	},
	{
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
	},
];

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
