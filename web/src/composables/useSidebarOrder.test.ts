// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const auth = { isLoggedIn: false, getToken: () => "tok" as string | null };
vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));

type Module = typeof import("./useSidebarOrder");

const STORAGE_KEY = "aviary.sidebar.order";
const ENDPOINT = "/api/preferences/sidebar-order";

const fetchMock = vi.fn();

/**
 * Imports a fresh copy so the module-level order starts clean, with an
 * active Pinia when withPinia is set (as inside the app).
 */
async function load(withPinia = true): Promise<Module> {
	vi.resetModules();
	const pinia = await import("pinia");
	pinia.setActivePinia(withPinia ? pinia.createPinia() : undefined);
	return import("./useSidebarOrder");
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

function putBodies() {
	return requests("PUT").map(([, init]) => JSON.parse(init.body));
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

describe("stored order", () => {
	it("starts empty when nothing is stored", async () => {
		const { useSidebarOrder } = await load();
		expect(useSidebarOrder().order.value).toEqual({});
	});

	it("reads this browser's copy before the first render", async () => {
		localStorage.setItem(
			STORAGE_KEY,
			JSON.stringify({ "chats:main": ["b", "a"], bad: "x" }),
		);
		const { useSidebarOrder } = await load();
		expect(useSidebarOrder().order.value).toEqual({ "chats:main": ["b", "a"] });
	});

	it("falls back to no order when the stored copy is not JSON", async () => {
		localStorage.setItem(STORAGE_KEY, "{not json");
		const { useSidebarOrder } = await load();
		expect(useSidebarOrder().order.value).toEqual({});
	});
});

describe("server order", () => {
	it("does not ask the server when signed out", async () => {
		const { useSidebarOrder } = await load();
		useSidebarOrder();
		await settle();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("does not ask the server without an active Pinia", async () => {
		auth.isLoggedIn = true;
		const { useSidebarOrder } = await load(false);
		useSidebarOrder();
		await settle();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("shows and stores the server's order once, when signed in", async () => {
		auth.isLoggedIn = true;
		fetchMock.mockImplementation(() =>
			reply({ "tasks:main": ["t2", "t1"], empty: [] }),
		);
		const { useSidebarOrder } = await load();
		const { order } = useSidebarOrder();
		useSidebarOrder();
		await settle();
		expect(requests("GET")).toHaveLength(1);
		expect(order.value).toEqual({ "tasks:main": ["t2", "t1"] });
		expect(stored()).toEqual({ "tasks:main": ["t2", "t1"] });
	});

	it("keeps this browser's copy when the server can't be read", async () => {
		auth.isLoggedIn = true;
		localStorage.setItem(STORAGE_KEY, JSON.stringify({ "chats:main": ["a"] }));
		fetchMock.mockImplementation(() => reply({ error: "nope" }, false));
		const { useSidebarOrder } = await load();
		const { order } = useSidebarOrder();
		await settle();
		expect(requests("GET")).toHaveLength(1);
		expect(order.value).toEqual({ "chats:main": ["a"] });
		expect(stored()).toEqual({ "chats:main": ["a"] });
	});
});

describe("arranging and saving", () => {
	const items = [{ id: "a" }, { id: "b" }, { id: "c" }];
	const ids = (list: { id: string }[]) => list.map((i) => i.id);

	it("keeps the default order for a section without a saved order", async () => {
		const { useSidebarOrder } = await load();
		const sidebar = useSidebarOrder();
		expect(ids(sidebar.arrange("chats:main", items, (i) => i.id))).toEqual([
			"a",
			"b",
			"c",
		]);
		expect(sidebar.isCustomized("chats:main")).toBe(false);
	});

	it("saves a section's order here and on the server", async () => {
		const { useSidebarOrder } = await load();
		const sidebar = useSidebarOrder();
		sidebar.save("chats:main", ["c", "a", "b"]);
		await settle();
		expect(ids(sidebar.arrange("chats:main", items, (i) => i.id))).toEqual([
			"c",
			"a",
			"b",
		]);
		expect(sidebar.isCustomized("chats:main")).toBe(true);
		expect(sidebar.isCustomized("tasks:main")).toBe(false);
		expect(stored()).toEqual({ "chats:main": ["c", "a", "b"] });
		expect(putBodies()).toEqual([
			{ section: "chats:main", order: ["c", "a", "b"] },
		]);
	});

	it("resets one section, keeping the others", async () => {
		localStorage.setItem(
			STORAGE_KEY,
			JSON.stringify({ "chats:main": ["b", "a"], "tasks:main": ["t2", "t1"] }),
		);
		const { useSidebarOrder } = await load();
		const sidebar = useSidebarOrder();
		sidebar.reset("chats:main");
		await settle();
		expect(sidebar.order.value).toEqual({ "tasks:main": ["t2", "t1"] });
		expect(sidebar.isCustomized("chats:main")).toBe(false);
		expect(ids(sidebar.arrange("chats:main", items, (i) => i.id))).toEqual([
			"a",
			"b",
			"c",
		]);
		expect(stored()).toEqual({ "tasks:main": ["t2", "t1"] });
		expect(putBodies()).toEqual([{ section: "chats:main", order: [] }]);
	});
});
