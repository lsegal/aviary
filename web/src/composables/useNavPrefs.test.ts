// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import {
	auth,
	delayGet,
	fetchMock,
	reply,
	requestBodies,
	settle,
	stored,
	usePreferencesHarness,
} from "../test/preferencesHarness";

vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));

// The sync with this browser's copy and the server's is covered for every
// preferences composable in preferencesSync.test.ts; these cover what only
// the navigation preferences do.

type Module = typeof import("./useNavPrefs");

const STORAGE_KEY = "aviary.nav.prefs";
const ENDPOINT = "/api/preferences/navigation";

/** Imports a fresh copy so the module-level preferences start clean. */
async function load(): Promise<Module> {
	vi.resetModules();
	return import("./useNavPrefs");
}

usePreferencesHarness();

describe("stored preferences", () => {
	it("starts empty when nothing is stored", async () => {
		const { useNavPrefs } = await load();
		expect(useNavPrefs().prefs.value).toEqual({ order: {}, hidden: {} });
	});

	it("drops a stale top-row order and rewrites the stored copy", async () => {
		localStorage.setItem(
			STORAGE_KEY,
			JSON.stringify({
				order: { agentPages: ["chat"], topRow: ["a", "b"] },
				hidden: {},
			}),
		);
		const { useNavPrefs } = await load();
		const expected = { order: { agentPages: ["chat"] }, hidden: {} };
		expect(useNavPrefs().prefs.value).toEqual(expected);
		expect(stored(STORAGE_KEY)).toEqual(expected);
	});

	it("leaves a current stored copy untouched", async () => {
		const raw = JSON.stringify({ order: { agentPages: ["x"] }, hidden: {} });
		localStorage.setItem(STORAGE_KEY, raw);
		const setItem = vi.spyOn(Storage.prototype, "setItem");
		await load();
		expect(setItem).not.toHaveBeenCalled();
		expect(localStorage.getItem(STORAGE_KEY)).toBe(raw);
	});
});

describe("server preferences", () => {
	it("drops a stale list from the server's copy and saves it back", async () => {
		auth.isLoggedIn = true;
		fetchMock.mockImplementation((_url, init) =>
			init.method === "GET"
				? reply({ order: { topRow: ["x"], agentPages: ["b"] }, hidden: {} })
				: reply({}),
		);
		const { useNavPrefs } = await load();
		const { prefs } = useNavPrefs();
		await settle();
		const expected = { order: { agentPages: ["b"] }, hidden: {} };
		expect(prefs.value).toEqual(expected);
		expect(stored(STORAGE_KEY)).toEqual(expected);
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([expected]);
	});
});

describe("changes made before the server's copy arrives (#2975)", () => {
	it("replays them onto the server's copy and saves the result", async () => {
		auth.isLoggedIn = true;
		const release = delayGet();
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setHidden("systemPages", "logs", true);
		nav.setOrder("agentPages", ["chat", "jobs"]);
		release({
			order: { agentPages: ["jobs", "chat", "files"] },
			hidden: { agentPages: ["files"] },
		});
		await settle();
		const expected = {
			order: { agentPages: ["chat", "jobs", "files"] },
			hidden: { agentPages: ["files"], systemPages: ["logs"] },
		};
		expect(nav.prefs.value).toEqual(expected);
		expect(stored(STORAGE_KEY)).toEqual(expected);
		expect(requestBodies(ENDPOINT, "PUT").at(-1)).toEqual(expected);
	});

	it("ignores the server's copy after a reset", async () => {
		auth.isLoggedIn = true;
		const release = delayGet();
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.reset();
		nav.setHidden("systemPages", "logs", true);
		release({ order: { agentPages: ["jobs"] }, hidden: {} });
		await settle();
		const expected = { order: {}, hidden: { systemPages: ["logs"] } };
		expect(nav.prefs.value).toEqual(expected);
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([expected]);
	});
});

describe("editing preferences", () => {
	it("keeps a list's earlier order for keys it no longer shows", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setOrder("agentPages", ["jobs", "chat"]);
		nav.setOrder("agentPages", ["chat"]);
		const expected = { order: { agentPages: ["chat", "jobs"] }, hidden: {} };
		expect(nav.prefs.value).toEqual(expected);
		expect(stored(STORAGE_KEY)).toEqual(expected);
		const puts = requestBodies(ENDPOINT, "PUT");
		expect(puts).toHaveLength(2);
		expect(puts[1]).toEqual(expected);
	});

	it("hides and shows items without duplicating them", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		expect(nav.isHidden("systemPages", "logs")).toBe(false);
		nav.setHidden("systemPages", "logs", true);
		nav.setHidden("systemPages", "logs", true);
		nav.setHidden("systemPages", "jobs", true);
		expect(nav.isHidden("systemPages", "logs")).toBe(true);
		expect(nav.prefs.value.hidden.systemPages).toEqual(["logs", "jobs"]);
		nav.setHidden("systemPages", "logs", false);
		expect(nav.isHidden("systemPages", "logs")).toBe(false);
		expect(nav.isHidden("agentPages", "logs")).toBe(false);
		expect(stored(STORAGE_KEY)).toEqual({
			order: {},
			hidden: { systemPages: ["jobs"] },
		});
		expect(requestBodies(ENDPOINT, "PUT")).toHaveLength(4);
	});

	it("resets to the built-in order here and on the server", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setOrder("agentPages", ["jobs"]);
		nav.setHidden("agentPages", "chat", true);
		nav.reset();
		expect(nav.prefs.value).toEqual({ order: {}, hidden: {} });
		expect(stored(STORAGE_KEY)).toBeNull();
		expect(requestBodies(ENDPOINT, "DELETE")).toHaveLength(1);
	});

	it("shares state between callers, including showHidden", async () => {
		const { useNavPrefs } = await load();
		const a = useNavPrefs();
		const b = useNavPrefs();
		a.showHidden.value = true;
		a.setHidden("agentPages", "chat", true);
		expect(b.showHidden.value).toBe(true);
		expect(b.isHidden("agentPages", "chat")).toBe(true);
	});
});
