// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DISPLAY_STORAGE_KEY } from "../lib/displayPrefs";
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
// the display preferences do.

const ENDPOINT = "/api/preferences/display";

// The composable keeps module-level state (the shared prefs and whether the
// server's copy was loaded), so each test imports a fresh module.
async function loadModule() {
	vi.resetModules();
	return import("./useDisplayPrefs");
}

async function load() {
	return (await loadModule()).useDisplayPrefs;
}

function root() {
	return document.documentElement.dataset;
}

usePreferencesHarness();

beforeEach(() => {
	delete document.documentElement.dataset.theme;
	delete document.documentElement.dataset.textSize;
});

describe("useDisplayPrefs", () => {
	it("applies this browser's stored copy to the page", async () => {
		localStorage.setItem(
			DISPLAY_STORAGE_KEY,
			JSON.stringify({
				theme: "dark",
				textSize: "large",
				toolCalls: "verbose",
			}),
		);
		(await load())();
		expect(root().theme).toBe("dark");
		expect(root().textSize).toBe("large");
	});

	it("applies the server's copy to the page", async () => {
		auth.isLoggedIn = true;
		fetchMock.mockImplementation(() =>
			reply({ theme: "light", textSize: "xlarge", toolCalls: "verbose" }),
		);
		(await load())();
		await vi.waitFor(() => expect(root().textSize).toBe("xlarge"));
		expect(root().theme).toBe("light");
	});

	it("defaults unknown values the server sends", async () => {
		auth.isLoggedIn = true;
		fetchMock.mockImplementation(() =>
			reply({ theme: "neon", textSize: "small", toolCalls: "verbose" }),
		);
		const { prefs } = (await load())();
		await vi.waitFor(() =>
			expect(prefs.value).toEqual({
				theme: "system",
				textSize: "small",
				toolCalls: "verbose",
			}),
		);
	});

	it("keeps a change made before the server's copy arrives (#2975)", async () => {
		auth.isLoggedIn = true;
		// The server merges the change into its copy and replies with it.
		const expected = { theme: "dark", textSize: "small", toolCalls: "verbose" };
		const release = delayGet(expected);
		const { prefs, set } = (await load())();
		set({ theme: "dark" });
		expect(root().theme).toBe("dark");
		release({ theme: "light", textSize: "small", toolCalls: "verbose" });
		await settle();
		expect(prefs.value).toEqual(expected);
		expect(root().theme).toBe("dark");
		expect(root().textSize).toBe("small");
		expect(stored(DISPLAY_STORAGE_KEY)).toEqual(expected);
		// Only the change is sent, so the server's other fields are kept.
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([{ theme: "dark" }]);
	});

	it("keeps a reset made before the server's copy arrives", async () => {
		auth.isLoggedIn = true;
		const release = delayGet();
		const { prefs, reset } = (await load())();
		reset();
		release({ theme: "light", textSize: "small", toolCalls: "verbose" });
		await settle();
		expect(prefs.value).toEqual({
			theme: "system",
			textSize: "default",
			toolCalls: "verbose",
		});
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([]);
	});

	it("saves nothing back when the server's copy arrives unchanged", async () => {
		auth.isLoggedIn = true;
		const release = delayGet();
		const { prefs } = (await load())();
		release({ theme: "light", textSize: "small", toolCalls: "verbose" });
		await settle();
		expect(prefs.value.textSize).toBe("small");
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([]);
	});

	it("set merges a partial change and applies it at once", async () => {
		const { prefs, set } = (await load())();
		set({ theme: "dark" });
		expect(prefs.value).toEqual({
			theme: "dark",
			textSize: "default",
			toolCalls: "verbose",
		});
		expect(root().theme).toBe("dark");
		set({ textSize: "large", toolCalls: "verbose" });
		expect(prefs.value).toEqual({
			theme: "dark",
			textSize: "large",
			toolCalls: "verbose",
		});
		expect(root().textSize).toBe("large");
		// Only the change goes to the server, so a stale copy here can't undo
		// a change made elsewhere (#2974). The first save isn't confirmed
		// yet, so the second carries it too.
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ theme: "dark" },
			{ theme: "dark", textSize: "large", toolCalls: "verbose" },
		]);
	});

	it("sends only the change once earlier saves are confirmed", async () => {
		fetchMock.mockImplementation(() =>
			reply({ theme: "dark", textSize: "default", toolCalls: "verbose" }),
		);
		const { set } = (await load())();
		await set({ theme: "dark" });
		await set({ toolCalls: "compact" });
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ theme: "dark" },
			{ toolCalls: "compact" },
		]);
	});

	it("shows the server's merged reply, keeping changes made elsewhere", async () => {
		// Another tab set Dark since this page loaded (#2974).
		fetchMock.mockImplementation(() =>
			reply({ theme: "dark", textSize: "large", toolCalls: "verbose" }),
		);
		const { prefs, set } = (await load())();
		const saved = set({ textSize: "large" });
		expect(prefs.value.theme).toBe("system");
		await expect(saved).resolves.toBe(true);
		expect(prefs.value).toEqual({
			theme: "dark",
			textSize: "large",
			toolCalls: "verbose",
		});
		expect(root().theme).toBe("dark");
		expect(stored(DISPLAY_STORAGE_KEY)).toEqual(prefs.value);
	});

	it("ignores a save's reply that a newer change has overtaken", async () => {
		fetchMock.mockImplementation(() =>
			reply({ theme: "dark", textSize: "default", toolCalls: "verbose" }),
		);
		const { prefs, set, reset } = (await load())();
		const first = set({ theme: "dark" });
		void reset();
		await first;
		expect(prefs.value.theme).toBe("system");
	});

	it("reloads changes saved elsewhere once loaded", async () => {
		const { reloadDisplayPrefs, useDisplayPrefs } = await loadModule();
		await reloadDisplayPrefs();
		expect(fetchMock).not.toHaveBeenCalled();

		auth.isLoggedIn = true;
		const { prefs } = useDisplayPrefs();
		await settle();
		fetchMock.mockImplementation(() =>
			reply({ theme: "dark", textSize: "default", toolCalls: "verbose" }),
		);
		await reloadDisplayPrefs();
		expect(prefs.value.theme).toBe("dark");
		expect(root().theme).toBe("dark");
	});

	it("drops a reload that a local change has overtaken", async () => {
		auth.isLoggedIn = true;
		const mod = await loadModule();
		const { prefs, set } = mod.useDisplayPrefs();
		await settle();
		fetchMock.mockImplementation((_url, init) =>
			reply(
				init.method === "GET"
					? { theme: "light", textSize: "default", toolCalls: "verbose" }
					: { theme: "dark", textSize: "default", toolCalls: "verbose" },
			),
		);
		const reload = mod.reloadDisplayPrefs();
		void set({ theme: "dark" });
		await reload;
		expect(prefs.value.theme).toBe("dark");
	});

	it("reloads the server's copy when the page is shown again", async () => {
		auth.isLoggedIn = true;
		const add = vi.spyOn(document, "addEventListener");
		const { prefs } = (await load())();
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

		fetchMock.mockImplementation(() =>
			reply({ theme: "system", textSize: "xlarge", toolCalls: "verbose" }),
		);
		visibility.mockReturnValue("visible");
		onVisible();
		await settle();
		expect(gets()).toBe(2);
		expect(prefs.value.textSize).toBe("xlarge");
		document.removeEventListener("visibilitychange", onVisible);
	});

	it("reset restores the defaults, forgets the local copy and clears the server's", async () => {
		localStorage.setItem(
			DISPLAY_STORAGE_KEY,
			JSON.stringify({
				theme: "dark",
				textSize: "xlarge",
				toolCalls: "verbose",
			}),
		);
		const { prefs, reset } = (await load())();
		reset();
		expect(prefs.value).toEqual({
			theme: "system",
			textSize: "default",
			toolCalls: "verbose",
		});
		expect(root().textSize).toBe("default");
		expect(localStorage.getItem(DISPLAY_STORAGE_KEY)).toBeNull();
		expect(requestBodies(ENDPOINT, "DELETE")).toEqual([undefined]);
	});

	it("puts the display back and shows an error when a save fails", async () => {
		const { prefs, set } = (await load())();
		const { useToasts } = await import("./useToasts");
		fetchMock.mockImplementation(() => reply(undefined, false));
		await expect(set({ theme: "dark" })).resolves.toBe(false);
		expect(prefs.value.theme).toBe("system");
		expect(useToasts().toasts.value).toEqual([
			expect.objectContaining({
				message: "Couldn't save display settings; the change was undone.",
				tone: "error",
				testId: "display-save-error",
			}),
		]);
	});

	it("puts the display back when a reset fails", async () => {
		localStorage.setItem(
			DISPLAY_STORAGE_KEY,
			JSON.stringify({
				theme: "dark",
				textSize: "large",
				toolCalls: "verbose",
			}),
		);
		const { prefs, reset } = (await load())();
		fetchMock.mockImplementation(() => Promise.reject(new Error("offline")));
		await expect(reset()).resolves.toBe(false);
		expect(prefs.value.textSize).toBe("large");
		expect(stored(DISPLAY_STORAGE_KEY)).toEqual({
			theme: "dark",
			textSize: "large",
			toolCalls: "verbose",
		});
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
		(await load())();
		expect(root().theme).toBe("light");
		media.matches = true;
		for (const fn of listeners) fn();
		expect(root().theme).toBe("dark");
	});
});
