// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import {
	auth,
	fetchMock,
	requestBodies,
	settle,
	stored,
	usePreferencesHarness,
} from "../test/preferencesHarness";

vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));

// The sync with this browser's copy and the server's is covered for every
// preferences composable in preferencesSync.test.ts; these cover what only
// the sidebar order does.

type Module = typeof import("./useSidebarOrder");

const STORAGE_KEY = "aviary.sidebar.order";
const ENDPOINT = "/api/preferences/sidebar-order";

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

usePreferencesHarness();

describe("stored order", () => {
	it("starts empty when nothing is stored", async () => {
		const { useSidebarOrder } = await load();
		expect(useSidebarOrder().order.value).toEqual({});
	});

	it("drops malformed sections from this browser's copy", async () => {
		localStorage.setItem(
			STORAGE_KEY,
			JSON.stringify({ "chats:main": ["b", "a"], bad: "x" }),
		);
		const { useSidebarOrder } = await load();
		expect(useSidebarOrder().order.value).toEqual({ "chats:main": ["b", "a"] });
	});
});

describe("server order", () => {
	it("does not ask the server without an active Pinia", async () => {
		auth.isLoggedIn = true;
		const { useSidebarOrder } = await load(false);
		useSidebarOrder();
		await settle();
		expect(fetchMock).not.toHaveBeenCalled();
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

	it("arranges a section by its saved order", async () => {
		const { useSidebarOrder } = await load();
		const sidebar = useSidebarOrder();
		sidebar.save("chats:main", ["c", "a", "b"]);
		expect(ids(sidebar.arrange("chats:main", items, (i) => i.id))).toEqual([
			"c",
			"a",
			"b",
		]);
		expect(sidebar.isCustomized("chats:main")).toBe(true);
		expect(sidebar.isCustomized("tasks:main")).toBe(false);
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
		expect(stored(STORAGE_KEY)).toEqual({ "tasks:main": ["t2", "t1"] });
		expect(requestBodies(ENDPOINT, "PUT")).toEqual([
			{ section: "chats:main", order: [] },
		]);
	});
});
