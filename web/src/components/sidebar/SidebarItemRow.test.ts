// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import SidebarItemRow from "./SidebarItemRow.vue";

// #2527: one sidebar row with its real "…" menu. The menu's content portals to
// document.body, so its items are queried there.

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
});

async function mountRow(props: { editing?: boolean } = {}) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: { render: () => null } }],
	});
	await router.push("/");
	const row = mount(SidebarItemRow, {
		props: {
			to: "/files/notes.md",
			label: "notes.md",
			active: false,
			actions: [
				{ key: "rename", label: "Rename" },
				{ key: "delete", label: "Delete", danger: true },
			],
			menuTestid: "file-menu",
			...props,
		},
		slots: { editor: '<input data-testid="rename-input" />' },
		attachTo: document.body,
		global: { plugins: [router] },
	});
	wrapper = row;
	await flushPromises();
	return row;
}

function menuItems() {
	return Array.from(
		document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'),
	);
}

async function toggleMenu(row: VueWrapper) {
	await row
		.get('[data-testid="file-menu"]')
		.trigger("click", { button: 0, ctrlKey: false });
	await flushPromises();
}

describe("SidebarItemRow", () => {
	it("updates the menuOpen model as its menu opens and closes", async () => {
		const row = await mountRow();
		expect(menuItems()).toHaveLength(0);

		await toggleMenu(row);
		expect(row.emitted("update:menuOpen")).toEqual([[true]]);
		expect(menuItems().map((el) => el.textContent?.trim())).toEqual([
			"Rename",
			"Delete",
		]);

		await toggleMenu(row);
		expect(row.emitted("update:menuOpen")).toEqual([[true], [false]]);
		expect(menuItems()).toHaveLength(0);
	});

	it("emits select with the chosen action's key", async () => {
		const row = await mountRow();
		await toggleMenu(row);
		menuItems()
			.find((el) => el.textContent?.trim() === "Delete")
			?.click();
		await flushPromises();
		expect(row.emitted("select")).toEqual([["delete"]]);
	});

	it("emits dblclick when its link is double-clicked", async () => {
		const row = await mountRow();
		await row.get('[data-testid="sidebar-item-link"]').trigger("dblclick");
		expect(row.emitted("dblclick")).toEqual([[]]);
	});

	it("shows the editor slot in place of the link and menu while editing", async () => {
		const row = await mountRow({ editing: true });
		const link = '[data-testid="sidebar-item-link"]';
		const menu = '[data-testid="file-menu"]';
		const editor = '[data-testid="rename-input"]';
		expect(row.find(editor).exists()).toBe(true);
		expect(row.find(link).exists()).toBe(false);
		expect(row.find(menu).exists()).toBe(false);

		await row.setProps({ editing: false });
		expect(row.find(editor).exists()).toBe(false);
		expect(row.get(link).text()).toBe("notes.md");
		expect(row.find(menu).exists()).toBe(true);
	});
});
