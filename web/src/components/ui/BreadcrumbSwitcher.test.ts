// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { SwitcherItem } from "../../lib/switcher";
import BreadcrumbSwitcher from "./BreadcrumbSwitcher.vue";

const items: SwitcherItem[] = [
	{
		key: "a",
		label: "Alpha repo",
		to: "/p/alpha",
		icon: "repo",
		current: false,
	},
	{
		key: "b",
		label: "Beta board",
		to: "/p/beta",
		icon: "board",
		detail: "2 running",
		current: true,
	},
	{
		key: "c",
		label: "Gamma slack",
		to: { path: "/c/gamma", query: { tab: "x" } },
		icon: "slack",
		current: false,
	},
];

let wrapper: VueWrapper | undefined;
let router: Router;

beforeEach(async () => {
	Element.prototype.scrollIntoView = vi.fn();
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:any(.*)*", component: { template: "<div />" } }],
	});
	await router.push("/start");
	await router.isReady();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

async function mountSwitcher(list: SwitcherItem[] = items) {
	wrapper = mount(BreadcrumbSwitcher, {
		props: { label: "Beta board", title: "Switch project", items: list },
		global: { plugins: [router] },
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

const panel = () =>
	document.querySelector<HTMLElement>('[data-testid="crumb-switcher"]');
const searchBox = () =>
	document.querySelector<HTMLInputElement>(
		'[data-testid="crumb-switcher-search"]',
	);
const options = () =>
	Array.from(
		document.querySelectorAll<HTMLElement>(
			'[data-testid="crumb-switcher-option"]',
		),
	);
const selected = () =>
	options().findIndex((o) => o.getAttribute("aria-selected") === "true");

async function key(k: string) {
	panel()?.dispatchEvent(
		new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }),
	);
	await flushPromises();
}

async function typeQuery(q: string) {
	const input = searchBox() as HTMLInputElement;
	input.value = q;
	input.dispatchEvent(new Event("input", { bubbles: true }));
	await flushPromises();
}

describe("BreadcrumbSwitcher", () => {
	it("renders the leaf label and a closed trigger", async () => {
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		expect(trigger.text()).toBe("Beta board");
		expect(trigger.attributes("aria-expanded")).toBe("false");
		expect(trigger.attributes("aria-controls")).toBeUndefined();
		expect(trigger.attributes("title")).toMatch(
			/^Switch project \((Alt\+S|⌥S)\)$/,
		);
		expect(panel()).toBeNull();
	});

	it("labels the shortcut with ⌥ on a Mac", async () => {
		vi.spyOn(navigator, "platform", "get").mockReturnValue("MacIntel");
		const w = await mountSwitcher();
		expect(
			w.get('[data-testid="crumb-switcher-trigger"]').attributes("title"),
		).toBe("Switch project (⌥S)");
	});

	it("labels the shortcut with Alt elsewhere", async () => {
		vi.spyOn(navigator, "platform", "get").mockReturnValue("Linux x86_64");
		const w = await mountSwitcher();
		expect(
			w.get('[data-testid="crumb-switcher-trigger"]').attributes("title"),
		).toBe("Switch project (Alt+S)");
	});

	it("opens under the trigger with the current item selected and the search focused", async () => {
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		vi.spyOn(trigger.element, "getBoundingClientRect").mockReturnValue({
			left: 40,
			bottom: 30,
		} as DOMRect);
		await trigger.trigger("click");
		await flushPromises();

		const p = panel() as HTMLElement;
		expect(p).not.toBeNull();
		expect(p.getAttribute("aria-label")).toBe("Switch project");
		expect(p.style.left).toBe("40px");
		expect(p.style.top).toBe("34px");
		expect(trigger.attributes("aria-expanded")).toBe("true");
		expect(trigger.attributes("aria-controls")).toMatch(/^crumb-switcher-/);
		expect(
			document.querySelector('[data-testid="crumb-switcher-title"]')
				?.textContent,
		).toBe("Switch project");
		expect(searchBox()?.placeholder).toBe("Find a project…");
		expect(document.activeElement).toBe(searchBox());

		const opts = options();
		expect(opts.map((o) => o.textContent?.trim())).toEqual([
			"Alpha repo",
			"Beta board2 running",
			"Gamma slack",
		]);
		expect(selected()).toBe(1);
		expect(opts[1].dataset.current).toBe("true");
		expect(opts[1].querySelector('[aria-label="Current"]')).not.toBeNull();
		expect(opts[0].querySelector('[aria-label="Current"]')).toBeNull();
		expect(searchBox()?.getAttribute("aria-activedescendant")).toBe(opts[1].id);
		// Messaging icons use their logo; others use the heroicon.
		expect(opts[2].querySelector(".messaging-logo.slack")).not.toBeNull();
		expect(opts[0].querySelector(".messaging-logo")).toBeNull();
		expect(opts[0].querySelector("svg")).not.toBeNull();
	});

	it("selects the first item when none is current", async () => {
		const w = await mountSwitcher(items.map((i) => ({ ...i, current: false })));
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		expect(selected()).toBe(0);
	});

	it("keeps the popover on a narrow screen", async () => {
		vi.spyOn(window, "innerWidth", "get").mockReturnValue(200);
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		vi.spyOn(trigger.element, "getBoundingClientRect").mockReturnValue({
			left: 150,
			bottom: 20,
		} as DOMRect);
		await trigger.trigger("click");
		await flushPromises();
		const p = panel() as HTMLElement;
		expect(p.style.width).toBe("184px");
		expect(p.style.left).toBe("8px");
	});

	it("repositions on resize only while open", async () => {
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		const rect = vi
			.spyOn(trigger.element, "getBoundingClientRect")
			.mockReturnValue({ left: 10, bottom: 10 } as DOMRect);
		window.dispatchEvent(new Event("resize"));
		expect(rect).not.toHaveBeenCalled();

		await trigger.trigger("click");
		await flushPromises();
		rect.mockReturnValue({ left: 60, bottom: 50 } as DOMRect);
		window.dispatchEvent(new Event("resize"));
		await nextTick();
		expect(panel()?.style.left).toBe("60px");
		expect(panel()?.style.top).toBe("54px");
	});

	it("toggles closed from the trigger and refocuses it", async () => {
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		await trigger.trigger("click");
		await flushPromises();
		await trigger.trigger("click");
		await flushPromises();
		expect(panel()).toBeNull();
		expect(document.activeElement).toBe(trigger.element);
	});

	it("filters by the query, resets the selection, and shows an empty state", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();

		await typeQuery("gamma");
		expect(options().map((o) => o.title)).toEqual(["Gamma slack"]);
		expect(selected()).toBe(0);

		await typeQuery("nope");
		expect(options()).toHaveLength(0);
		expect(
			document.querySelector('[data-testid="crumb-switcher-empty"]')
				?.textContent,
		).toBe("No matching projects");
		expect(searchBox()?.hasAttribute("aria-activedescendant")).toBe(false);

		// Arrow and Enter keys do nothing with no matches.
		await key("ArrowDown");
		await key("ArrowUp");
		await key("Enter");
		expect(panel()).not.toBeNull();
		expect(router.currentRoute.value.fullPath).toBe("/start");
	});

	it("moves the selection with the arrow keys, wrapping and scrolling it into view", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		const scroll = vi.mocked(Element.prototype.scrollIntoView);
		scroll.mockClear();

		await key("ArrowDown");
		expect(selected()).toBe(2);
		expect(scroll).toHaveBeenCalledWith({ block: "nearest" });
		await key("ArrowDown");
		expect(selected()).toBe(0);
		await key("ArrowUp");
		expect(selected()).toBe(2);
		await key("ArrowUp");
		expect(selected()).toBe(1);
	});

	it("selects a row on hover", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		options()[0].dispatchEvent(new MouseEvent("mousemove", { bubbles: true }));
		await flushPromises();
		expect(selected()).toBe(0);
	});

	it("navigates to the selected item on Enter", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		await key("ArrowDown");
		await key("Enter");
		expect(router.currentRoute.value.fullPath).toBe("/c/gamma?tab=x");
		expect(panel()).toBeNull();
	});

	it("navigates to a clicked item", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		options()[0].click();
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe("/p/alpha");
		expect(panel()).toBeNull();
	});

	it("only closes when the current item is picked", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		const push = vi.spyOn(router, "push");
		await key("Enter");
		expect(push).not.toHaveBeenCalled();
		expect(panel()).toBeNull();
	});

	it("closes on Escape and refocuses the trigger", async () => {
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		await trigger.trigger("click");
		await flushPromises();
		const outer = vi.fn();
		document.body.addEventListener("keydown", outer);
		await key("Escape");
		document.body.removeEventListener("keydown", outer);
		expect(outer).not.toHaveBeenCalled();
		expect(panel()).toBeNull();
		expect(document.activeElement).toBe(trigger.element);
	});

	it("closes on Tab without stealing focus back", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		await key("Tab");
		expect(panel()).toBeNull();
		expect(document.activeElement).not.toBe(
			w.get('[data-testid="crumb-switcher-trigger"]').element,
		);
	});

	it("ignores other keys", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		await key("a");
		expect(panel()).not.toBeNull();
		expect(selected()).toBe(1);
	});

	function shortcut(init: KeyboardEventInit) {
		const e = new KeyboardEvent("keydown", {
			code: "KeyS",
			altKey: true,
			bubbles: true,
			cancelable: true,
			...init,
		});
		window.dispatchEvent(e);
		return e;
	}

	it("opens with Alt+S and refocuses the search when already open", async () => {
		await mountSwitcher();
		const e = shortcut({});
		await flushPromises();
		expect(e.defaultPrevented).toBe(true);
		expect(panel()).not.toBeNull();
		expect(document.activeElement).toBe(searchBox());

		(document.activeElement as HTMLElement).blur();
		shortcut({});
		await flushPromises();
		expect(panel()).not.toBeNull();
		expect(document.activeElement).toBe(searchBox());
	});

	it("ignores the shortcut with other modifiers, other keys, or when already handled", async () => {
		await mountSwitcher();
		shortcut({ altKey: false });
		shortcut({ ctrlKey: true });
		shortcut({ metaKey: true });
		shortcut({ code: "KeyX" });
		const handled = new KeyboardEvent("keydown", {
			code: "KeyS",
			altKey: true,
			cancelable: true,
		});
		handled.preventDefault();
		window.dispatchEvent(handled);
		await flushPromises();
		expect(panel()).toBeNull();
	});

	it("closes on a pointer down outside, but not inside the panel or trigger", async () => {
		const w = await mountSwitcher();
		const trigger = w.get('[data-testid="crumb-switcher-trigger"]');
		// Ignored while closed.
		document.body.dispatchEvent(new Event("pointerdown", { bubbles: true }));

		await trigger.trigger("click");
		await flushPromises();
		searchBox()?.dispatchEvent(new Event("pointerdown", { bubbles: true }));
		trigger.element.dispatchEvent(new Event("pointerdown", { bubbles: true }));
		await flushPromises();
		expect(panel()).not.toBeNull();

		const outside = document.createElement("div");
		document.body.appendChild(outside);
		outside.dispatchEvent(new Event("pointerdown", { bubbles: true }));
		await flushPromises();
		expect(panel()).toBeNull();
	});

	it("closes when the route changes", async () => {
		const w = await mountSwitcher();
		await w.get('[data-testid="crumb-switcher-trigger"]').trigger("click");
		await flushPromises();
		await router.push("/elsewhere");
		await flushPromises();
		expect(panel()).toBeNull();
	});

	it("stops listening after unmount", async () => {
		const w = await mountSwitcher();
		const remove = vi.spyOn(window, "removeEventListener");
		const removeDoc = vi.spyOn(document, "removeEventListener");
		w.unmount();
		wrapper = undefined;
		expect(remove).toHaveBeenCalledWith("keydown", expect.any(Function));
		expect(remove).toHaveBeenCalledWith("resize", expect.any(Function));
		expect(removeDoc).toHaveBeenCalledWith(
			"pointerdown",
			expect.any(Function),
			true,
		);
		shortcut({});
		await flushPromises();
		expect(panel()).toBeNull();
	});
});
