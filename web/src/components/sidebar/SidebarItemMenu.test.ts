// @vitest-environment happy-dom
import BackspaceIcon from "@heroicons/vue/24/outline/BackspaceIcon";
import PencilIcon from "@heroicons/vue/24/outline/PencilIcon";
import StarIcon from "@heroicons/vue/24/outline/StarIcon";
import TrashIcon from "@heroicons/vue/24/outline/TrashIcon";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { Component } from "vue";
import SidebarItemMenu from "./SidebarItemMenu.vue";
import type { SidebarItemAction } from "./types";

// #1971: the sidebar row's "…" menu, rendered with the real radix-vue
// dropdown. Its content portals to document.body, so items are queried there.

const actions: SidebarItemAction[] = [
	{ key: "pin", label: "Pin", icon: StarIcon },
	{ key: "clear", label: "Clear", danger: true },
	{ key: "delete", label: "Delete", danger: true },
	{ key: "rename", label: "Rename" },
	{ key: "locked", label: "Locked", disabled: true, title: "Read-only" },
];

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
});

async function mountMenu(open = false) {
	wrapper = mount(SidebarItemMenu, {
		props: {
			label: "notes.md",
			actions,
			testid: "file-menu",
			open,
			"onUpdate:open": (v: boolean | undefined) =>
				wrapper?.setProps({ open: v }),
		},
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

function menuItems() {
	return Array.from(
		document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'),
	);
}

function item(label: string) {
	const found = menuItems().find((el) => el.textContent?.trim() === label);
	if (!found) throw new Error(`no menu item ${label}`);
	return found;
}

/** The inner SVG markup of a heroicon, to tell icons apart. */
function iconMarkup(icon: Component) {
	const w = mount(icon);
	const markup = w.element.innerHTML;
	w.unmount();
	return markup;
}

function iconOf(label: string) {
	return item(label).querySelector("svg")?.innerHTML;
}

describe("SidebarItemMenu", () => {
	it("renders a collapsed trigger labelled for the item, with no menu", async () => {
		const w = await mountMenu();
		const trigger = w.get('[data-testid="file-menu"]');
		expect(trigger.attributes("aria-label")).toBe("More options for notes.md");
		expect(trigger.classes()).toContain("w-0");
		expect(trigger.classes()).toContain("opacity-0");
		expect(menuItems()).toHaveLength(0);
	});

	it("shows every action with its icon when opened through the model", async () => {
		const w = await mountMenu(true);
		const trigger = w.get('[data-testid="file-menu"]');
		expect(trigger.classes()).toContain("w-6");
		expect(trigger.classes()).toContain("opacity-100");
		expect(menuItems().map((el) => el.textContent?.trim())).toEqual([
			"Pin",
			"Clear",
			"Delete",
			"Rename",
			"Locked",
		]);

		expect(iconOf("Pin")).toBe(iconMarkup(StarIcon));
		expect(iconOf("Clear")).toBe(iconMarkup(BackspaceIcon));
		expect(iconOf("Delete")).toBe(iconMarkup(TrashIcon));
		expect(iconOf("Rename")).toBe(iconMarkup(PencilIcon));
		// The disabled entry has no icon of its own either.
		expect(iconOf("Locked")).toBe(iconMarkup(PencilIcon));
	});

	it("styles danger actions red and marks disabled ones", async () => {
		await mountMenu(true);
		expect(item("Delete").className).toContain("text-red-600");
		expect(item("Clear").className).toContain("text-red-600");
		expect(item("Rename").className).toContain("text-gray-700");
		expect(item("Rename").className).not.toContain("text-red-600");
		const locked = item("Locked");
		expect(locked.hasAttribute("data-disabled")).toBe(true);
		expect(locked.getAttribute("title")).toBe("Read-only");
	});

	it("emits select with the action's key and closes", async () => {
		const w = await mountMenu(true);
		item("Rename").click();
		await flushPromises();
		expect(w.emitted("select")).toEqual([["rename"]]);
		expect(w.emitted("update:open")?.at(-1)).toEqual([false]);
		expect(menuItems()).toHaveLength(0);
	});

	it("does not emit select for a disabled action", async () => {
		const w = await mountMenu(true);
		item("Locked").click();
		await flushPromises();
		expect(w.emitted("select")).toBeUndefined();
	});

	it("opens from the trigger and updates the open model", async () => {
		const w = await mountMenu();
		const trigger = w.get('[data-testid="file-menu"]');
		await trigger.trigger("keydown", { key: "Enter" });
		await flushPromises();
		expect(w.emitted("update:open")?.[0]).toEqual([true]);
		expect(menuItems()).toHaveLength(5);
	});
});
