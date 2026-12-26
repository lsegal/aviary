// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import SidebarGearMenu from "./SidebarGearMenu.vue";

// #2075: the sidebar's gear menu, rendered with the real radix-vue dropdown
// on an in-memory router. Its content portals to document.body, so items are
// queried there.

const { prefetchSettingsView, logout } = vi.hoisted(() => ({
	prefetchSettingsView: vi.fn(),
	logout: vi.fn(),
}));

vi.mock("../../router/settingsView", () => ({ prefetchSettingsView }));
vi.mock("../../stores/auth", () => ({ useAuthStore: () => ({ logout }) }));

const Blank = defineComponent({ render: () => h("div") });

let wrapper: VueWrapper | undefined;
let router: Router;
const reload = vi.fn();
const originalLocation = window.location;

beforeEach(() => {
	prefetchSettingsView.mockReset();
	logout.mockReset();
	reload.mockReset();
	Object.defineProperty(window, "location", {
		configurable: true,
		value: { ...originalLocation, reload },
	});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
	Object.defineProperty(window, "location", {
		configurable: true,
		value: originalLocation,
	});
});

async function mountMenu(
	props: Record<string, unknown> = {},
	path = "/",
): Promise<VueWrapper> {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: Blank }],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(SidebarGearMenu, {
		props,
		attachTo: document.body,
		global: { plugins: [router] },
	});
	await flushPromises();
	return wrapper;
}

function trigger() {
	if (!wrapper) throw new Error("not mounted");
	return wrapper.get('[data-testid="gear-menu-button"]');
}

async function openMenu() {
	await trigger().trigger("keydown", { key: "Enter" });
	await flushPromises();
}

function menuItems() {
	return Array.from(
		document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'),
	);
}

function item(testid: string) {
	const found = document.body.querySelector<HTMLElement>(
		`[data-testid="${testid}"]`,
	);
	if (!found) throw new Error(`no menu item ${testid}`);
	return found;
}

async function choose(testid: string) {
	item(testid).click();
	await flushPromises();
}

describe("SidebarGearMenu", () => {
	it("renders a closed, inactive trigger with no menu", async () => {
		await mountMenu();
		const button = trigger();
		expect(button.attributes("aria-label")).toBe("Settings menu");
		expect(button.classes()).toContain("h-8");
		expect(button.classes()).toContain("text-gray-500");
		expect(button.classes()).not.toContain("bg-white");
		expect(button.get("svg").classes()).toContain("h-4");
		expect(menuItems()).toHaveLength(0);
		expect(prefetchSettingsView).not.toHaveBeenCalled();
	});

	it("sizes the trigger as a rail icon", async () => {
		await mountMenu({ rail: true });
		expect(trigger().classes()).toContain("h-10");
		expect(trigger().classes()).toContain("rounded-xl");
		expect(trigger().get("svg").classes()).toContain("h-5");
	});

	it("highlights the trigger on a Settings page", async () => {
		await mountMenu({}, "/system/settings");
		expect(trigger().classes()).toContain("bg-white");
		expect(trigger().classes()).not.toContain("text-gray-500");
	});

	it("prefetches the Settings chunk on hover and focus", async () => {
		await mountMenu();
		await trigger().trigger("pointerenter");
		await trigger().trigger("focus");
		expect(prefetchSettingsView).toHaveBeenCalledTimes(2);
	});

	it("prefetches and highlights when opened, listing the full menu", async () => {
		await mountMenu();
		await openMenu();
		expect(prefetchSettingsView).toHaveBeenCalled();
		expect(trigger().classes()).toContain("bg-white");
		expect(menuItems().map((el) => el.textContent?.trim())).toEqual([
			"Settings",
			"Edit sidebar",
			"Reload app",
			"Restart",
			"Logout",
		]);
		expect(item("gear-menu-logout").className).toContain("text-red-600");
		expect(item("gear-menu-settings").className).toContain("text-gray-700");
	});

	it("offers only Display, Notifications and Reload app when minimal", async () => {
		await mountMenu({ minimal: true });
		await openMenu();
		expect(menuItems().map((el) => el.textContent?.trim())).toEqual([
			"Display",
			"Notifications",
			"Reload app",
		]);
		expect(document.body.querySelector('[data-testid="restart-button"]')).toBe(
			null,
		);
	});

	it("routes minimal Display to Settings → Display", async () => {
		await mountMenu({ minimal: true });
		await openMenu();
		await choose("gear-menu-display");
		expect(router.currentRoute.value.path).toBe("/system/display");
		expect(menuItems()).toHaveLength(0);
	});

	it("routes minimal Notifications to Settings → Notifications", async () => {
		await mountMenu({ minimal: true });
		await openMenu();
		await choose("gear-menu-notifications");
		expect(router.currentRoute.value.path).toBe("/system/notifications");
	});

	it("reloads the page from the minimal menu", async () => {
		await mountMenu({ minimal: true });
		await openMenu();
		await choose("gear-menu-reload");
		expect(reload).toHaveBeenCalledTimes(1);
	});

	it("routes Settings to /system/settings", async () => {
		await mountMenu();
		await openMenu();
		await choose("gear-menu-settings");
		expect(router.currentRoute.value.path).toBe("/system/settings");
	});

	it("routes Edit sidebar to the Display tab's Sidebar section", async () => {
		await mountMenu();
		await openMenu();
		await choose("gear-menu-edit-nav");
		expect(router.currentRoute.value.path).toBe("/system/display");
		expect(router.currentRoute.value.hash).toBe("#sidebar");
	});

	it("reloads the page from the full menu", async () => {
		await mountMenu();
		await openMenu();
		await choose("gear-menu-reload");
		expect(reload).toHaveBeenCalledTimes(1);
	});

	it("emits restart", async () => {
		const w = await mountMenu();
		await openMenu();
		const icon = item("restart-button").querySelector("svg");
		expect(icon?.classList.contains("animate-spin")).toBe(false);
		await choose("restart-button");
		expect(w.emitted("restart")).toEqual([[]]);
	});

	it("disables Restart and spins its icon while a restart is pending", async () => {
		const w = await mountMenu({ restartDisabled: true, restartPending: true });
		await openMenu();
		const restart = item("restart-button");
		expect(restart.hasAttribute("data-disabled")).toBe(true);
		expect(
			restart.querySelector("svg")?.classList.contains("animate-spin"),
		).toBe(true);
		await choose("restart-button");
		expect(w.emitted("restart")).toBeUndefined();
	});

	it("logs out and routes to /login", async () => {
		await mountMenu({}, "/agents");
		await openMenu();
		await choose("gear-menu-logout");
		expect(logout).toHaveBeenCalledTimes(1);
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/login");
	});

	it("waits for the server logout before routing to /login", async () => {
		let finish = () => {};
		logout.mockReturnValueOnce(
			new Promise<void>((resolve) => {
				finish = resolve;
			}),
		);
		await mountMenu({}, "/agents");
		await openMenu();
		await choose("gear-menu-logout");
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/agents");

		finish();
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/login");
	});
});
