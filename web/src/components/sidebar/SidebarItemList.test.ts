// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { useSidebarOrder } from "../../composables/useSidebarOrder";
import SidebarItemList from "./SidebarItemList.vue";
import type { SidebarRowOrder } from "./types";

// #2426: a sidebar section's items, the first few then More, reordered from
// the keyboard, a row's menu actions, or a drop when the list has a section
// key. The preferences API is faked so a save stays local.

const fakes = vi.hoisted(() => ({ request: vi.fn() }));

vi.mock("../../lib/preferencesApi", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../../lib/preferencesApi")>();
	return { ...actual, requestPreferences: fakes.request };
});

type Item = { id: string; name: string };
const item = (id: string): Item => ({ id, name: id.toUpperCase() });
const ITEMS = ["a", "b", "c", "d", "e", "f", "g"].map(item);

let wrapper: VueWrapper | undefined;
/** Each row's order controls from its latest render, by item id. */
let orders: Record<string, SidebarRowOrder | undefined> = {};

/** Mounts the list with a row per item: its name, a button bound to the
 * row's handle and one button per menu action. */
function mountList(props: Record<string, unknown> = {}) {
	const Host = defineComponent({
		setup() {
			return () =>
				h(
					SidebarItemList as never,
					{
						items: ITEMS,
						itemKey: (i: Item) => i.id,
						moreTestid: "more",
						...props,
					},
					{
						default: ({
							item,
							order,
						}: {
							item: Item;
							order?: SidebarRowOrder;
						}) => {
							orders[item.id] = order;
							return h("div", { "data-testid": `row-${item.id}` }, [
								h("span", { class: "name" }, item.name),
								order
									? h("button", {
											type: "button",
											"data-testid": `handle-${item.id}`,
											...order.handle,
										})
									: null,
								...(order?.actions ?? []).map((a) =>
									h(
										"button",
										{
											type: "button",
											"data-action": a.key,
											"data-row": item.id,
											disabled: a.disabled,
											title: a.title,
											onClick: () => order?.select(a.key),
										},
										a.label,
									),
								),
							]);
						},
					},
				);
		},
	});
	wrapper = mount(Host, { attachTo: document.body });
	return wrapper;
}

const names = (w: VueWrapper) => w.findAll(".name").map((n) => n.text());
const status = (w: VueWrapper) =>
	w.get('[data-testid="sidebar-order-status"]').text();
const action = (w: VueWrapper, row: string, key: string) =>
	w.find(`[data-row="${row}"][data-action="${key}"]`);

beforeEach(() => {
	orders = {};
	fakes.request.mockReset();
	fakes.request.mockResolvedValue(null);
	useSidebarOrder().order.value = {};
	localStorage.clear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
});

describe("SidebarItemList without a section", () => {
	it("shows the first items, then all of them behind More", async () => {
		const w = mountList({ limit: 3 });
		expect(names(w)).toEqual(["A", "B", "C"]);
		const more = w.get('[data-testid="more"]');
		expect(more.text()).toBe("More");
		expect(more.attributes("aria-expanded")).toBe("false");

		await more.trigger("click");
		expect(names(w)).toEqual(ITEMS.map((i) => i.name));
		expect(more.text()).toBe("Less");
		expect(more.attributes("aria-expanded")).toBe("true");

		await more.trigger("click");
		expect(names(w)).toEqual(["A", "B", "C"]);
	});

	it("has no More, handles or order status for a short list", () => {
		const w = mountList({ items: ITEMS.slice(0, 2) });
		expect(names(w)).toEqual(["A", "B"]);
		expect(w.find('[data-testid="more"]').exists()).toBe(false);
		expect(w.find('[data-testid="handle-a"]').exists()).toBe(false);
		expect(w.find('[data-testid="sidebar-order-status"]').exists()).toBe(false);
	});

	it("shows the empty text only when there are no items", () => {
		const w = mountList({ items: [], empty: "No items yet" });
		expect(w.text()).toContain("No items yet");
		wrapper?.unmount();
		expect(mountList({ items: [] }).find("p").exists()).toBe(false);
	});
});

describe("SidebarItemList with a section", () => {
	it("arranges the items in the saved order", () => {
		useSidebarOrder().order.value = {
			agents: ["c", "a", "b", "d", "e", "f", "g"],
		};
		const w = mountList({ section: "agents", limit: 3 });
		expect(names(w)).toEqual(["C", "A", "B"]);
	});

	it("disables Move up on the first row and Move down on the last", async () => {
		const w = mountList({ section: "agents", limit: 10 });
		expect(action(w, "a", "move-up").attributes("disabled")).toBeDefined();
		expect(action(w, "a", "move-down").attributes("disabled")).toBeUndefined();
		expect(action(w, "a", "move-up").attributes("title")).toBe("Alt+↑");
		expect(action(w, "g", "move-down").attributes("disabled")).toBeDefined();
		expect(action(w, "g", "move-up").attributes("disabled")).toBeUndefined();
		expect(w.get('[data-testid="handle-a"]').attributes()).toMatchObject({
			"aria-keyshortcuts": "Alt+ArrowUp Alt+ArrowDown",
		});
		// Reset order appears only once the section has an order of its own.
		expect(action(w, "a", "reset-order").exists()).toBe(false);
	});

	it("moves a row down from its menu, saves, announces and refocuses it", async () => {
		vi.useFakeTimers();
		const w = mountList({
			section: "agents",
			limit: 10,
			itemLabel: (i: Item) => `Agent ${i.name}`,
		});
		await action(w, "a", "move-down").trigger("click");
		await flushPromises();

		expect(names(w)).toEqual(["B", "A", "C", "D", "E", "F", "G"]);
		expect(useSidebarOrder().order.value.agents).toEqual([
			"b",
			"a",
			"c",
			"d",
			"e",
			"f",
			"g",
		]);
		expect(fakes.request).toHaveBeenCalledWith(
			"/api/preferences/sidebar-order",
			"PUT",
			{ section: "agents", order: ["b", "a", "c", "d", "e", "f", "g"] },
		);
		expect(status(w)).toBe("Agent A moved to position 2 of 7");

		vi.runAllTimers();
		expect(document.activeElement).toBe(
			w.get('[data-testid="handle-a"]').element,
		);
	});

	it("moves a row up and names it by key without itemLabel", async () => {
		const w = mountList({ section: "agents", limit: 10 });
		await action(w, "c", "move-up").trigger("click");
		await flushPromises();
		expect(names(w).slice(0, 3)).toEqual(["A", "C", "B"]);
		expect(status(w)).toBe("c moved to position 2 of 7");
	});

	it("resets a customized order from a row's menu", async () => {
		useSidebarOrder().order.value = {
			agents: ["b", "a", "c", "d", "e", "f", "g"],
		};
		const w = mountList({ section: "agents", limit: 10 });
		expect(names(w).slice(0, 2)).toEqual(["B", "A"]);

		await action(w, "a", "reset-order").trigger("click");
		expect(names(w).slice(0, 2)).toEqual(["A", "B"]);
		expect(useSidebarOrder().order.value.agents).toBeUndefined();
		expect(fakes.request).toHaveBeenCalledWith(
			"/api/preferences/sidebar-order",
			"PUT",
			{ section: "agents", order: [] },
		);
		expect(status(w)).toBe("Order reset");
		expect(action(w, "a", "reset-order").exists()).toBe(false);
	});

	it("ignores an action it doesn't know", async () => {
		const w = mountList({ section: "agents", limit: 10 });
		expect(orders.a?.select("rename")).toBe(false);
		expect(fakes.request).not.toHaveBeenCalled();
		expect(orders.a?.select("move-down")).toBe(true);
		await flushPromises();
		expect(names(w).slice(0, 2)).toEqual(["B", "A"]);
	});

	it("shows every row when a row moves past More", async () => {
		const w = mountList({ section: "agents", limit: 3 });
		expect(names(w)).toEqual(["A", "B", "C"]);
		await action(w, "c", "move-down").trigger("click");
		await flushPromises();
		expect(w.get('[data-testid="more"]').text()).toBe("Less");
		expect(names(w)).toEqual(["A", "B", "D", "C", "E", "F", "G"]);
		expect(status(w)).toBe("c moved to position 4 of 7");
	});

	it("reorders the shown rows from the handle's Alt+arrow keys, keeping the rest", async () => {
		vi.useFakeTimers();
		useSidebarOrder().order.value = {
			agents: ["a", "b", "c", "d", "e", "f", "g"],
		};
		const w = mountList({ section: "agents", limit: 3 });
		const handle = w.get('[data-testid="handle-b"]');
		(handle.element as HTMLElement).focus();
		await handle.trigger("keydown", { key: "ArrowUp", altKey: true });
		await flushPromises();

		expect(useSidebarOrder().order.value.agents).toEqual([
			"b",
			"a",
			"c",
			"d",
			"e",
			"f",
			"g",
		]);
		expect(names(w)).toEqual(["B", "A", "C"]);
		expect(status(w)).toBe("b moved to position 1 of 7");

		// Focus was in the list, so it follows the moved row.
		(document.body as HTMLElement).focus();
		vi.runAllTimers();
		expect(document.activeElement).toBe(
			w.get('[data-testid="handle-b"]').element,
		);
	});

	it("doesn't refocus a row reordered while focus is outside the list", async () => {
		vi.useFakeTimers();
		const w = mountList({ section: "agents", limit: 3 });
		const list = w.findComponent({ name: "SortableList" });
		list.vm.$emit("reorder", ["b", "a", "c"], "b");
		await flushPromises();
		vi.runAllTimers();

		expect(names(w)).toEqual(["B", "A", "C"]);
		expect(status(w)).toBe("b moved to position 1 of 7");
		expect(document.activeElement).toBe(document.body);
	});
});
