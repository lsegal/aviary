// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import MobileSubNav from "./MobileSubNav.vue";

// The scroll fade measures real layout, which happy-dom does not have, so
// the composable is replaced and its calls recorded.
const fade = vi.hoisted(() => ({
	measure: vi.fn(),
	observe: vi.fn(),
	revealActive: vi.fn(),
	row: null as unknown,
}));

vi.mock("../composables/useScrollFade", () => ({
	useScrollFade: (row: unknown) => {
		fade.row = row;
		return {
			fadeStyle: ref({ maskImage: "linear-gradient(red, blue)" }),
			measure: fade.measure,
			observe: fade.observe,
			revealActive: fade.revealActive,
		};
	},
}));

let wrapper: VueWrapper | null = null;

function mountNav(
	props: { tabs: string; active?: string } = { tabs: "a,b", active: "a" },
	slots: Record<string, string> = {
		default: '<a data-testid="tab-a" data-active>A</a><a>B</a>',
	},
) {
	wrapper = mount(MobileSubNav, { props, slots });
	return wrapper;
}

describe("MobileSubNav", () => {
	beforeEach(() => {
		fade.measure.mockReset();
		fade.observe.mockReset();
		fade.revealActive.mockReset();
		fade.row = null;
	});

	afterEach(() => {
		wrapper?.unmount();
		wrapper = null;
	});

	it("renders the slot inside the scrolling strip with the fade style", () => {
		const w = mountNav();
		const nav = w.get('[data-testid="mobile-sub-nav"]');
		expect(nav.get('[data-testid="tab-a"]').text()).toBe("A");
		expect(nav.findAll("a")).toHaveLength(2);
		expect(nav.attributes("style")).toContain("linear-gradient(red, blue)");
		expect(
			w.get('[data-testid="mobile-sub-nav-row"]').element.contains(nav.element),
		).toBe(true);
	});

	it("hands the strip element to the scroll fade", () => {
		const w = mountNav();
		const row = fade.row as { value: HTMLElement | null };
		expect(row.value).toBe(w.get('[data-testid="mobile-sub-nav"]').element);
	});

	it("reveals the active tab on mount", () => {
		mountNav();
		expect(fade.revealActive).toHaveBeenCalledTimes(1);
		expect(fade.observe).not.toHaveBeenCalled();
	});

	it("re-measures when the strip scrolls", async () => {
		const w = mountNav();
		await w.get('[data-testid="mobile-sub-nav"]').trigger("scroll");
		expect(fade.measure).toHaveBeenCalledTimes(1);
	});

	it("observes and reveals again after the tab set changes", async () => {
		const w = mountNav();
		fade.revealActive.mockClear();
		await w.setProps({ tabs: "a,b,c" });
		await flushPromises();
		expect(fade.observe).toHaveBeenCalledTimes(1);
		expect(fade.revealActive).toHaveBeenCalledTimes(1);
		expect(fade.observe.mock.invocationCallOrder[0]).toBeLessThan(
			fade.revealActive.mock.invocationCallOrder[0],
		);
	});

	it("only reveals again when the active tab changes", async () => {
		const w = mountNav();
		fade.revealActive.mockClear();
		await w.setProps({ active: "b" });
		await flushPromises();
		expect(fade.revealActive).toHaveBeenCalledTimes(1);
		expect(fade.observe).not.toHaveBeenCalled();
	});

	it("pins the action slot outside the strip when given", () => {
		const w = mountNav(undefined, {
			default: "<a>A</a>",
			action: '<button data-testid="add">+</button>',
		});
		const nav = w.get('[data-testid="mobile-sub-nav"]');
		const add = w.get('[data-testid="add"]');
		expect(nav.element.contains(add.element)).toBe(false);
		expect(
			w.get('[data-testid="mobile-sub-nav-row"]').element.contains(add.element),
		).toBe(true);
	});

	it("renders no action container without an action slot", () => {
		const w = mountNav({ tabs: "a" }, { default: "<a>A</a>" });
		const row = w.get('[data-testid="mobile-sub-nav-row"]');
		expect(row.element.children).toHaveLength(1);
		expect(w.find("button").exists()).toBe(false);
	});
});
