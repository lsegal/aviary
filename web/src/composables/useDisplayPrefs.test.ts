// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DISPLAY_STORAGE_KEY } from "../lib/displayPrefs";

const auth = { isLoggedIn: true, getToken: () => "tok" };
vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));

const fetchMock = vi.fn();

function reply(body: unknown, ok = true) {
	return Promise.resolve({ ok, json: () => Promise.resolve(body) });
}

// The composable keeps module-level state (the shared prefs and whether the
// server's copy was loaded), so each test imports a fresh module.
async function load() {
	vi.resetModules();
	return (await import("./useDisplayPrefs")).useDisplayPrefs;
}

function root() {
	return document.documentElement.dataset;
}

function stored() {
	return JSON.parse(localStorage.getItem(DISPLAY_STORAGE_KEY) ?? "null");
}

function requests() {
	return fetchMock.mock.calls.map(([url, init]) => ({
		url,
		method: init.method,
		body: init.body ? JSON.parse(init.body) : undefined,
	}));
}

beforeEach(() => {
	localStorage.clear();
	auth.isLoggedIn = true;
	fetchMock.mockReset();
	fetchMock.mockImplementation(() => reply(null));
	vi.stubGlobal("fetch", fetchMock);
	delete document.documentElement.dataset.theme;
	delete document.documentElement.dataset.textSize;
});

afterEach(() => {
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("useDisplayPrefs", () => {
	it("starts from this browser's stored copy and applies it", async () => {
		localStorage.setItem(
			DISPLAY_STORAGE_KEY,
			JSON.stringify({ theme: "dark", textSize: "large" }),
		);
		auth.isLoggedIn = false;
		const { prefs } = (await load())();
		expect(prefs.value).toEqual({ theme: "dark", textSize: "large" });
		expect(root().theme).toBe("dark");
		expect(root().textSize).toBe("large");
	});

	it("falls back to the defaults when the stored copy is corrupt", async () => {
		localStorage.setItem(DISPLAY_STORAGE_KEY, "{not json");
		auth.isLoggedIn = false;
		const { prefs } = (await load())();
		expect(prefs.value).toEqual({ theme: "system", textSize: "default" });
		expect(root().textSize).toBe("default");
	});

	it("does not ask the server when signed out", async () => {
		auth.isLoggedIn = false;
		(await load())();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("loads the server's copy once, then shows and stores it", async () => {
		fetchMock.mockImplementation(() =>
			reply({ theme: "light", textSize: "xlarge" }),
		);
		const useDisplayPrefs = await load();
		const { prefs } = useDisplayPrefs();
		useDisplayPrefs();
		await vi.waitFor(() =>
			expect(prefs.value).toEqual({ theme: "light", textSize: "xlarge" }),
		);
		expect(requests()).toEqual([
			{ url: "/api/preferences/display", method: "GET", body: undefined },
		]);
		expect(stored()).toEqual({ theme: "light", textSize: "xlarge" });
		expect(root().theme).toBe("light");
		expect(root().textSize).toBe("xlarge");
	});

	it("defaults unknown values the server sends", async () => {
		fetchMock.mockImplementation(() =>
			reply({ theme: "neon", textSize: "small" }),
		);
		const { prefs } = (await load())();
		await vi.waitFor(() =>
			expect(prefs.value).toEqual({ theme: "system", textSize: "small" }),
		);
	});

	it("keeps the local copy when the server's can't be read", async () => {
		localStorage.setItem(
			DISPLAY_STORAGE_KEY,
			JSON.stringify({ theme: "dark", textSize: "small" }),
		);
		fetchMock.mockImplementation(() => reply({ error: "nope" }, false));
		const { prefs } = (await load())();
		await vi.waitFor(() => expect(fetchMock).toHaveBeenCalled());
		await Promise.resolve();
		expect(prefs.value).toEqual({ theme: "dark", textSize: "small" });
		expect(stored()).toEqual({ theme: "dark", textSize: "small" });
	});

	it("set applies a change at once and saves it here and on the server", async () => {
		auth.isLoggedIn = false;
		const { prefs, set } = (await load())();
		set({ theme: "dark" });
		expect(prefs.value).toEqual({ theme: "dark", textSize: "default" });
		expect(root().theme).toBe("dark");
		expect(stored()).toEqual({ theme: "dark", textSize: "default" });
		set({ textSize: "large" });
		expect(prefs.value).toEqual({ theme: "dark", textSize: "large" });
		expect(root().textSize).toBe("large");
		expect(requests()).toEqual([
			{
				url: "/api/preferences/display",
				method: "PUT",
				body: { theme: "dark", textSize: "default" },
			},
			{
				url: "/api/preferences/display",
				method: "PUT",
				body: { theme: "dark", textSize: "large" },
			},
		]);
	});

	it("reset restores the defaults, forgets the local copy and clears the server's", async () => {
		localStorage.setItem(
			DISPLAY_STORAGE_KEY,
			JSON.stringify({ theme: "dark", textSize: "xlarge" }),
		);
		auth.isLoggedIn = false;
		const { prefs, reset } = (await load())();
		reset();
		expect(prefs.value).toEqual({ theme: "system", textSize: "default" });
		expect(root().textSize).toBe("default");
		expect(localStorage.getItem(DISPLAY_STORAGE_KEY)).toBeNull();
		expect(requests()).toEqual([
			{ url: "/api/preferences/display", method: "DELETE", body: undefined },
		]);
	});

	it("follows the OS theme while the theme is System", async () => {
		const listeners: (() => void)[] = [];
		const media = {
			matches: false,
			addEventListener: (_: string, fn: () => void) => listeners.push(fn),
		};
		vi.spyOn(window, "matchMedia").mockReturnValue(
			media as unknown as MediaQueryList,
		);
		auth.isLoggedIn = false;
		(await load())();
		expect(root().theme).toBe("light");
		media.matches = true;
		for (const fn of listeners) fn();
		expect(root().theme).toBe("dark");
	});
});
