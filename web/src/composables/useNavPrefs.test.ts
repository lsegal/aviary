// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const auth = { isLoggedIn: false, getToken: () => "tok" as string | null };
vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));

type Module = typeof import("./useNavPrefs");

const STORAGE_KEY = "aviary.nav.prefs";
const ENDPOINT = "/api/preferences/navigation";

const fetchMock = vi.fn();

/** Imports a fresh copy so the module-level preferences start clean. */
async function load(): Promise<Module> {
	vi.resetModules();
	return import("./useNavPrefs");
}

function reply(body: unknown, ok = true) {
	return Promise.resolve({ ok, json: () => Promise.resolve(body) });
}

function stored() {
	const raw = localStorage.getItem(STORAGE_KEY);
	return raw === null ? null : JSON.parse(raw);
}

function requests(method: string) {
	return fetchMock.mock.calls.filter(
		([url, init]) => url === ENDPOINT && init.method === method,
	);
}

/** Lets the GET request and its handler settle. */
async function settle() {
	for (let i = 0; i < 5; i++) await Promise.resolve();
}

beforeEach(() => {
	localStorage.clear();
	auth.isLoggedIn = false;
	fetchMock.mockReset();
	fetchMock.mockImplementation(() => reply({}));
	vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("stored preferences", () => {
	it("starts empty when nothing is stored", async () => {
		const { useNavPrefs } = await load();
		expect(useNavPrefs().prefs.value).toEqual({ order: {}, hidden: {} });
	});

	it("reads this browser's copy before the first render", async () => {
		const saved = {
			order: { agentPages: ["chat", "jobs"] },
			hidden: { systemPages: ["logs"] },
		};
		localStorage.setItem(STORAGE_KEY, JSON.stringify(saved));
		const { useNavPrefs } = await load();
		expect(useNavPrefs().prefs.value).toEqual(saved);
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
		expect(stored()).toEqual(expected);
	});

	it("leaves a current stored copy untouched", async () => {
		const raw = JSON.stringify({ order: { agentPages: ["x"] }, hidden: {} });
		localStorage.setItem(STORAGE_KEY, raw);
		const setItem = vi.spyOn(Storage.prototype, "setItem");
		await load();
		expect(setItem).not.toHaveBeenCalled();
		expect(localStorage.getItem(STORAGE_KEY)).toBe(raw);
	});

	it("falls back to empty preferences when the stored copy is corrupt", async () => {
		localStorage.setItem(STORAGE_KEY, "{not json");
		const { useNavPrefs } = await load();
		expect(useNavPrefs().prefs.value).toEqual({ order: {}, hidden: {} });
	});
});

describe("server preferences", () => {
	it("does not ask the server when signed out", async () => {
		const { useNavPrefs } = await load();
		useNavPrefs();
		await settle();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("loads the server's copy once and mirrors it locally", async () => {
		auth.isLoggedIn = true;
		const remote = { order: { systemPages: ["logs", "jobs"] }, hidden: {} };
		fetchMock.mockImplementation(() => reply(remote));
		const { useNavPrefs } = await load();
		const { prefs } = useNavPrefs();
		useNavPrefs();
		await settle();
		expect(requests("GET")).toHaveLength(1);
		expect(requests("GET")[0][1].headers.Authorization).toBe("Bearer tok");
		expect(prefs.value).toEqual(remote);
		expect(stored()).toEqual(remote);
		expect(requests("PUT")).toHaveLength(0);
	});

	it("keeps this browser's copy when the server can't be read", async () => {
		auth.isLoggedIn = true;
		const local = { order: { agentPages: ["a"] }, hidden: {} };
		localStorage.setItem(STORAGE_KEY, JSON.stringify(local));
		fetchMock.mockImplementation(() => reply(null, false));
		const { useNavPrefs } = await load();
		const { prefs } = useNavPrefs();
		await settle();
		expect(prefs.value).toEqual(local);
		expect(stored()).toEqual(local);
	});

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
		expect(stored()).toEqual(expected);
		const puts = requests("PUT");
		expect(puts).toHaveLength(1);
		expect(JSON.parse(puts[0][1].body)).toEqual(expected);
	});
});

describe("editing preferences", () => {
	it("saves a list's order locally and on the server", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setOrder("agentPages", ["jobs", "chat"]);
		nav.setOrder("agentPages", ["chat"]);
		const expected = { order: { agentPages: ["chat", "jobs"] }, hidden: {} };
		expect(nav.prefs.value).toEqual(expected);
		expect(stored()).toEqual(expected);
		const puts = requests("PUT");
		expect(puts).toHaveLength(2);
		expect(JSON.parse(puts[1][1].body)).toEqual(expected);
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
		expect(stored()).toEqual({ order: {}, hidden: { systemPages: ["jobs"] } });
		expect(requests("PUT")).toHaveLength(4);
	});

	it("resets to the built-in order here and on the server", async () => {
		const { useNavPrefs } = await load();
		const nav = useNavPrefs();
		nav.setOrder("agentPages", ["jobs"]);
		nav.setHidden("agentPages", "chat", true);
		nav.reset();
		expect(nav.prefs.value).toEqual({ order: {}, hidden: {} });
		expect(stored()).toBeNull();
		expect(requests("DELETE")).toHaveLength(1);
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
