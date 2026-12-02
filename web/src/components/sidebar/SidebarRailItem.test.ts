// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import SidebarRailItem, { type RailFlyoutItem } from "./SidebarRailItem.vue";

// #2113: one icon of the collapsed sidebar rail, mounted on an in-memory
// router. Its plain tooltip teleports to document.body, so tooltips are
// queried there.

const Blank = defineComponent({ render: () => h("div") });

const wrappers: VueWrapper[] = [];

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
	document.body.innerHTML = "";
});

async function mountItem(
	props: Record<string, unknown>,
	attrs: Record<string, unknown> = {},
): Promise<VueWrapper> {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: Blank }],
	});
	await router.push("/");
	await router.isReady();
	const wrapper = mount(SidebarRailItem, {
		props: { label: "Agents", ...props },
		attrs,
		slots: { default: () => h("svg", { "data-testid": "icon" }) },
		attachTo: document.body,
		global: { plugins: [router] },
	});
	wrappers.push(wrapper);
	return wrapper;
}

function trigger(): HTMLElement {
	const el = document.querySelector<HTMLElement>("[aria-label='Agents']");
	if (!el) throw new Error("rail item not rendered");
	return el;
}

function tooltip(): HTMLElement | null {
	return document.querySelector("[data-testid='sidebar-rail-tooltip']");
}

function flyout(): HTMLElement | null {
	return document.querySelector("[data-testid='sidebar-rail-flyout']");
}

const items: RailFlyoutItem[] = [
	{ key: "a", label: "Alpha", to: "/agents/alpha", active: false, badge: 1 },
	{ key: "b", label: "Beta", to: "/agents/beta", active: true },
	{
		key: "c",
		label: "Gamma",
		to: "/agents/gamma",
		active: false,
		dimmed: true,
	},
	{ key: "d", label: "Delta", to: "/agents/delta", active: false, badge: 3 },
];

describe("SidebarRailItem", () => {
	it("renders a button that emits click and passes attributes through", async () => {
		const wrapper = await mountItem({}, { "data-testid": "rail-agents" });
		const el = trigger();
		expect(el.tagName).toBe("BUTTON");
		expect(el.getAttribute("type")).toBe("button");
		expect(el.getAttribute("data-testid")).toBe("rail-agents");
		expect(el.querySelector("[data-testid='icon']")).not.toBeNull();
		expect(el.className).toContain("hover:bg-gray-200");
		el.click();
		expect(wrapper.emitted("click")).toHaveLength(1);
	});

	it("does not emit click while disabled", async () => {
		const wrapper = await mountItem({ disabled: true });
		const el = trigger() as HTMLButtonElement;
		expect(el.disabled).toBe(true);
		await wrapper.find("button").trigger("click");
		expect(wrapper.emitted("click")).toBeUndefined();
	});

	it("renders a router link without emitting click", async () => {
		const wrapper = await mountItem({ to: "/agents", active: true });
		const el = trigger();
		expect(el.tagName).toBe("A");
		expect(el.getAttribute("href")).toBe("/agents");
		expect(el.hasAttribute("type")).toBe(false);
		expect(el.className).toContain("shadow-sm");
		await wrapper.find("a").trigger("click");
		expect(wrapper.emitted("click")).toBeUndefined();
	});

	it("styles a danger tone", async () => {
		await mountItem({ tone: "danger" });
		expect(trigger().className).toContain("hover:text-red-500");
	});

	it("shows a running-job badge in place of a status dot", async () => {
		await mountItem({ badge: 2, dot: "bg-red-500" });
		const badge = document.querySelector("[data-testid='sidebar-rail-badge']");
		expect(badge?.textContent).toBe("2");
		expect(badge?.getAttribute("aria-label")).toBe("2 running jobs");
		expect(document.querySelector("[data-testid='sidebar-rail-dot']")).toBe(
			null,
		);
	});

	it("shows a status dot when there is no badge", async () => {
		await mountItem({ dot: "bg-red-500" });
		const dot = document.querySelector("[data-testid='sidebar-rail-dot']");
		expect(dot?.className).toContain("bg-red-500");
		expect(document.querySelector("[data-testid='sidebar-rail-badge']")).toBe(
			null,
		);
	});

	it("shows a tooltip beside the icon on hover and hides it on leave", async () => {
		const wrapper = await mountItem({ badge: 1 });
		vi.spyOn(trigger(), "getBoundingClientRect").mockReturnValue({
			left: 0,
			right: 40,
			top: 100,
			bottom: 140,
			width: 40,
			height: 40,
			x: 0,
			y: 100,
			toJSON: () => ({}),
		});
		await wrapper.find("button").trigger("mouseenter");
		const tip = tooltip();
		expect(tip?.textContent?.replace(/\s+/g, " ").trim()).toBe(
			"Agents · 1 running job",
		);
		expect(tip?.parentElement).toBe(document.body);
		expect(tip?.style.left).toBe("48px");
		expect(tip?.style.top).toBe("120px");
		await wrapper.find("button").trigger("mouseleave");
		expect(tooltip()).toBeNull();
	});

	it("shows the tooltip on focus and hides it on Escape, blur and click", async () => {
		const wrapper = await mountItem({});
		const button = wrapper.find("button");
		await button.trigger("focus");
		expect(tooltip()).not.toBeNull();
		await button.trigger("keydown", { key: "Escape" });
		expect(tooltip()).toBeNull();

		await button.trigger("focus");
		await button.trigger("blur");
		expect(tooltip()).toBeNull();

		await button.trigger("mouseenter");
		await button.trigger("click");
		expect(tooltip()).toBeNull();
	});

	it("shows only one icon's tooltip at a time", async () => {
		const first = await mountItem({ label: "First" });
		const second = await mountItem({ label: "Second" });
		await first.find("button").trigger("mouseenter");
		await second.find("button").trigger("mouseenter");
		const tips = document.querySelectorAll(
			"[data-testid='sidebar-rail-tooltip']",
		);
		expect(tips).toHaveLength(1);
		expect(tips[0]?.textContent?.trim()).toBe("Second");
		// Re-entering the open icon keeps its tooltip.
		await second.find("button").trigger("mouseenter");
		expect(
			document.querySelectorAll("[data-testid='sidebar-rail-tooltip']"),
		).toHaveLength(1);
	});

	it("hides the open tooltip when unmounted", async () => {
		const wrapper = await mountItem({});
		await wrapper.find("button").trigger("mouseenter");
		expect(tooltip()).not.toBeNull();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		wrapper.unmount();
		expect(tooltip()).toBeNull();
		// A later icon still opens after the unmounted one released the slot.
		const next = await mountItem({ label: "Next" });
		await next.find("button").trigger("mouseenter");
		expect(tooltip()?.textContent?.trim()).toBe("Next");
	});

	it("lists sub-items in a flyout and marks the icon while one is open", async () => {
		const wrapper = await mountItem({ to: "/agents", items, badge: 4 });
		const el = trigger();
		expect(el.getAttribute("data-active-child")).toBe("true");
		expect(
			document.querySelector("[data-testid='sidebar-rail-active-child']"),
		).not.toBeNull();
		expect(flyout()).toBeNull();

		await wrapper.find("a").trigger("mouseenter");
		const panel = flyout();
		expect(panel).not.toBeNull();
		expect(panel?.style.top).toBe("8px");
		expect(
			panel
				?.querySelector("[role='tooltip']")
				?.textContent?.replace(/\s+/g, " ")
				.trim(),
		).toBe("Agents · 4 running jobs");
		expect(panel?.querySelector("ul")?.getAttribute("aria-label")).toBe(
			"Agents",
		);

		const links = [
			...document.querySelectorAll<HTMLAnchorElement>(
				"[data-testid='sidebar-rail-flyout-item']",
			),
		];
		expect(links.map((a) => a.getAttribute("href"))).toEqual([
			"/agents/alpha",
			"/agents/beta",
			"/agents/gamma",
			"/agents/delta",
		]);
		const [alpha, beta, gamma, delta] = links;
		expect(beta?.getAttribute("aria-current")).toBe("page");
		expect(beta?.className).toContain("bg-gray-100");
		expect(alpha?.hasAttribute("aria-current")).toBe(false);
		expect(gamma?.className).toContain("text-gray-400");
		expect(alpha?.className).toContain("text-gray-600");
		expect(alpha?.getAttribute("data-running")).toBe("1");
		expect(gamma?.hasAttribute("data-running")).toBe(false);
		const counts = [
			...document.querySelectorAll("[data-testid='sidebar-rail-flyout-count']"),
		];
		expect(counts.map((c) => c.getAttribute("aria-label"))).toEqual([
			"1 running job",
			"3 running jobs",
		]);
		expect(delta?.textContent).toContain("Delta");

		// Picking an item closes the flyout.
		await wrapper
			.findAll("[data-testid='sidebar-rail-flyout-item']")[0]
			?.trigger("click");
		expect(flyout()).toBeNull();
	});

	it("does not mark the icon when no sub-item is open", async () => {
		await mountItem({ items: [{ ...items[0], active: false }] });
		expect(trigger().hasAttribute("data-active-child")).toBe(false);
		expect(
			document.querySelector("[data-testid='sidebar-rail-active-child']"),
		).toBeNull();
	});

	it("keeps the flyout open while the pointer crosses onto it", async () => {
		vi.useFakeTimers();
		const wrapper = await mountItem({ items });
		const button = wrapper.find("button");
		await button.trigger("mouseenter");
		await button.trigger("mouseleave");
		expect(flyout()).not.toBeNull();

		const panel = wrapper.find("[data-testid='sidebar-rail-flyout']");
		await panel.trigger("mouseenter");
		vi.advanceTimersByTime(500);
		await flushPromises();
		expect(flyout()).not.toBeNull();

		await panel.trigger("mouseleave");
		vi.advanceTimersByTime(149);
		await flushPromises();
		expect(flyout()).not.toBeNull();
		vi.advanceTimersByTime(1);
		await flushPromises();
		expect(flyout()).toBeNull();
	});

	it("keeps the flyout open while focus moves between the icon and its items", async () => {
		const wrapper = await mountItem({ items });
		const button = wrapper.find("button");
		await button.trigger("focus");
		const firstItem = document.querySelector<HTMLElement>(
			"[data-testid='sidebar-rail-flyout-item']",
		);
		await button.trigger("blur", { relatedTarget: firstItem });
		expect(flyout()).not.toBeNull();

		const panel = wrapper.find("[data-testid='sidebar-rail-flyout']");
		await panel.trigger("focusout", { relatedTarget: trigger() });
		expect(flyout()).not.toBeNull();

		await panel.trigger("focusout", { relatedTarget: document.body });
		expect(flyout()).toBeNull();
	});

	it("closes the flyout on Escape inside it", async () => {
		const wrapper = await mountItem({ items });
		await wrapper.find("button").trigger("mouseenter");
		await wrapper
			.find("[data-testid='sidebar-rail-flyout']")
			.trigger("keydown", { key: "Escape" });
		expect(flyout()).toBeNull();
	});
});
