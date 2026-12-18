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
				: reply({ order: { agentPages: ["b"] }, hidden: {} }),
		);
		const { useNavPrefs } = await load();
		const { prefs } = useNavPrefs();
		await settle();
		const expected = { order: { agentPages: ["b"] }, hidden: {} };
		expect(prefs.value).toEqual(expected);
		expect(stored(STORAGE_KEY)).toEqual(expected);
		// Only the stale list is removed, so the save can't undo another
		// device's change (#2974).
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ order: { topRow: [] }, hidden: {} },
		]);
	});

	it("shows the server's merged reply, keeping changes made elsewhere", async () => {
		// Another device hid Logs since this page loaded (#2974).
		const merged = {
			order: { agentPages: ["chat", "jobs"] },
			hidden: { systemPages: ["logs"] },
		};
		fetchMock.mockImplementation(() => reply(merged));
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setOrder("agentPages", ["chat", "jobs"]);
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ order: { agentPages: ["chat", "jobs"] } },
		]);
		await settle();
		expect(nav.prefs.value).toEqual(merged);
		expect(stored(STORAGE_KEY)).toEqual(merged);
	});

	it("ignores a save's reply that a newer change has overtaken", async () => {
		fetchMock.mockImplementation(() =>
			reply({ order: { agentPages: ["jobs"] }, hidden: {} }),
		);
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setOrder("agentPages", ["jobs"]);
		nav.reset();
		await settle();
		expect(nav.prefs.value).toEqual({ order: {}, hidden: {} });
	});

	it("reloads changes saved elsewhere once loaded", async () => {
		const { reloadNavPrefs, useNavPrefs } = await load();
		await reloadNavPrefs();
		expect(fetchMock).not.toHaveBeenCalled();

		auth.isLoggedIn = true;
		const { prefs } = useNavPrefs();
		await settle();
		const elsewhere = { order: {}, hidden: { agentPages: ["files"] } };
		fetchMock.mockImplementation(() => reply(elsewhere));
		await reloadNavPrefs();
		expect(prefs.value).toEqual(elsewhere);
		expect(stored(STORAGE_KEY)).toEqual(elsewhere);
	});

	it("drops a reload that a local change has overtaken", async () => {
		auth.isLoggedIn = true;
		const { reloadNavPrefs, useNavPrefs } = await load();
		const nav = useNavPrefs();
		await settle();
		const local = { order: {}, hidden: { systemPages: ["logs"] } };
		fetchMock.mockImplementation((_url, init) =>
			reply(init.method === "GET" ? { order: {}, hidden: {} } : local),
		);
		const reload = reloadNavPrefs();
		nav.setHidden("systemPages", "logs", true);
		await reload;
		expect(nav.prefs.value).toEqual(local);
	});

	it("reloads the server's copy when the page is shown again", async () => {
		auth.isLoggedIn = true;
		const add = vi.spyOn(document, "addEventListener");
		const { useNavPrefs } = await load();
		const { prefs } = useNavPrefs();
		await settle();
		const onVisible = add.mock.calls.find(
			([type]) => type === "visibilitychange",
		)?.[1] as () => void;
		const gets = () => requestBodies(ENDPOINT, "GET").length;
		expect(gets()).toBe(1);

		const visibility = vi.spyOn(document, "visibilityState", "get");
		visibility.mockReturnValue("hidden");
		onVisible();
		expect(gets()).toBe(1);

		const elsewhere = { order: { systemPages: ["logs"] }, hidden: {} };
		fetchMock.mockImplementation(() => reply(elsewhere));
		visibility.mockReturnValue("visible");
		onVisible();
		await settle();
		expect(gets()).toBe(2);
		expect(prefs.value).toEqual(elsewhere);
		document.removeEventListener("visibilitychange", onVisible);
	});
});

describe("changes made before the server's copy arrives (#2975)", () => {
	it("keeps them and the server's other lists", async () => {
		auth.isLoggedIn = true;
		// The server merges each change into its copy and replies with it.
		const expected = {
			order: { agentPages: ["chat", "jobs"] },
			hidden: { agentPages: ["files"], systemPages: ["logs"] },
		};
		const release = delayGet(expected);
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setHidden("systemPages", "logs", true);
		nav.setOrder("agentPages", ["chat", "jobs"]);
		release({
			order: { agentPages: ["jobs", "chat", "files"] },
			hidden: { agentPages: ["files"] },
		});
		await settle();
		expect(nav.prefs.value).toEqual(expected);
		expect(stored(STORAGE_KEY)).toEqual(expected);
		// The second save also carries the first, not yet confirmed.
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ hidden: { systemPages: ["logs"] } },
			{
				hidden: { systemPages: ["logs"] },
				order: { agentPages: ["chat", "jobs"] },
			},
		]);
	});

	it("ignores the server's copy after a reset", async () => {
		auth.isLoggedIn = true;
		const expected = { order: {}, hidden: { systemPages: ["logs"] } };
		const release = delayGet(expected);
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.reset();
		nav.setHidden("systemPages", "logs", true);
		release({ order: { agentPages: ["jobs"] }, hidden: {} });
		await settle();
		expect(nav.prefs.value).toEqual(expected);
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ hidden: { systemPages: ["logs"] } },
		]);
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
		expect(puts[1]).toEqual({ order: { agentPages: ["chat", "jobs"] } });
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

	it("puts a hidden page back and shows an error when a save fails (#2976)", async () => {
		const { useNavPrefs } = await load();
		const { useToasts } = await import("./useToasts");
		const nav = useNavPrefs();
		fetchMock.mockImplementation(() => reply("disk full", false));
		await expect(nav.setHidden("agentPages", "chat", true)).resolves.toBe(
			false,
		);
		expect(nav.isHidden("agentPages", "chat")).toBe(false);
		expect(stored(STORAGE_KEY)).toEqual({ order: {}, hidden: {} });
		expect(useToasts().toasts.value).toEqual([
			expect.objectContaining({
				message: "Couldn't save sidebar settings; the change was undone.",
				tone: "error",
				testId: "nav-save-error",
			}),
		]);
	});

	it("puts a reorder back to the last saved order when a save fails", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		fetchMock.mockImplementation((_url, init) => reply(JSON.parse(init.body)));
		await expect(nav.setOrder("agentPages", ["jobs", "chat"])).resolves.toBe(
			true,
		);
		fetchMock.mockImplementation(() => Promise.reject(new Error("offline")));
		await expect(nav.setOrder("agentPages", ["chat", "jobs"])).resolves.toBe(
			false,
		);
		const saved = { order: { agentPages: ["jobs", "chat"] }, hidden: {} };
		expect(nav.prefs.value).toEqual(saved);
		expect(stored(STORAGE_KEY)).toEqual(saved);
	});

	it("puts the preferences back when a reset fails", async () => {
		const saved = { order: {}, hidden: { systemPages: ["logs"] } };
		localStorage.setItem(STORAGE_KEY, JSON.stringify(saved));
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		fetchMock.mockImplementation(() => reply(undefined, false));
		await expect(nav.reset()).resolves.toBe(false);
		expect(nav.prefs.value).toEqual(saved);
		expect(stored(STORAGE_KEY)).toEqual(saved);
	});

	it("lands an earlier change that failed in flight with the next save", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		fetchMock.mockImplementation(() => reply(undefined, false));
		const first = nav.setHidden("systemPages", "logs", true);
		const merged = {
			order: { agentPages: ["chat"] },
			hidden: { systemPages: ["logs"] },
		};
		fetchMock.mockImplementation(() => reply(merged));
		const second = nav.setOrder("agentPages", ["chat"]);
		expect(requestBodies(ENDPOINT, "PUT")[1]).toEqual({
			hidden: { systemPages: ["logs"] },
			order: { agentPages: ["chat"] },
		});
		await Promise.all([first, second]);
		expect(nav.prefs.value).toEqual(merged);
	});

	it("resolves true when a reset succeeds", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		fetchMock.mockImplementation(() => reply({ order: {}, hidden: {} }));
		await expect(nav.reset()).resolves.toBe(true);
		expect(stored(STORAGE_KEY)).toBeNull();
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
