/**
 * Shared harness for tests of the composables that sync a preference
 * between localStorage and `/api/preferences/*` through
 * `lib/preferencesApi.ts` (#2446): useDisplayPrefs, useNavPrefs and
 * useSidebarOrder.
 *
 * The auth store is mocked with the shared `auth` state. `vi.mock` is
 * hoisted above imports, so refer to `auth` inside the factory, where it is
 * read only once the composable first imports the store:
 *
 *   import { auth, usePreferencesHarness } from "../test/preferencesHarness";
 *   vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));
 *   usePreferencesHarness();
 */
import { afterEach, beforeEach, vi } from "vitest";

/** The mocked auth store: signed out by default, with a fixed token. */
export const auth = {
	isLoggedIn: false,
	getToken: (): string | null => "tok",
};

/** The stubbed global `fetch`. */
export const fetchMock = vi.fn();

/** A fetch response with the given JSON body. */
export function reply(body: unknown, ok = true) {
	return Promise.resolve({ ok, json: () => Promise.resolve(body) });
}

/**
 * Makes GET requests wait until the returned function is called with the
 * server's copy, like a slow server; other requests reply with saved, the
 * server's copy once a change is merged into it (#2974).
 */
export function delayGet(saved: unknown = {}): (body: unknown) => void {
	let release: (body: unknown) => void = () => {};
	const pending = new Promise<unknown>((resolve) => {
		release = resolve;
	});
	fetchMock.mockImplementation((_url, init) =>
		init.method === "GET" ? pending.then((body) => reply(body)) : reply(saved),
	);
	return release;
}

/** This browser's stored copy under key, parsed, or null. */
export function stored(key: string): unknown {
	const raw = localStorage.getItem(key);
	return raw === null ? null : JSON.parse(raw);
}

/** The fetch calls made to endpoint with method, as [url, init]. */
export function requests(endpoint: string, method: string) {
	return fetchMock.mock.calls.filter(
		([url, init]) => url === endpoint && init.method === method,
	);
}

/** The parsed bodies of the requests made to endpoint with method. */
export function requestBodies(endpoint: string, method: string): unknown[] {
	return requests(endpoint, method).map(([, init]) =>
		init.body ? JSON.parse(init.body) : undefined,
	);
}

/** Lets a GET request and its handler settle. */
export async function settle() {
	for (let i = 0; i < 5; i++) await Promise.resolve();
}

/**
 * Registers the beforeEach and afterEach that every preferences test needs:
 * a clean localStorage, a signed-out user, and a fresh fetch stub that
 * replies with an empty object.
 */
export function usePreferencesHarness() {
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
}
