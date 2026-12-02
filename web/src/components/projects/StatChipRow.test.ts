// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import StatChipRow, { type StatChip } from "./StatChipRow.vue";

// ResizeObserver is the only browser boundary; record what each instance
// observes so the tests can see the row re-observe its chips.
const observers: { targets: Element[]; disconnected: boolean }[] = [];
class FakeResizeObserver {
	entry = { targets: [] as Element[], disconnected: false };
	constructor() {
		observers.push(this.entry);
	}
	observe(el: Element) {
		this.entry.targets.push(el);
	}
	disconnect() {
		this.entry.disconnected = true;
	}
	unobserve() {}
}

const wrappers: VueWrapper[] = [];
function mountRow(cards: StatChip[]) {
	const wrapper = mount(StatChipRow, { props: { cards } });
	wrappers.push(wrapper);
	return wrapper;
}

const running: StatChip = {
	label: "Running",
	value: 3,
	chip: "3",
	chipLabel: "running",
	cls: "bg-blue-50",
	filter: "running",
};
const cost: StatChip = {
	label: "Cost",
	value: "1.50",
	suffix: "USD",
	chip: "$1.50",
	chipLabel: "spent",
	cls: "bg-gray-50",
};

// Sets the scroll geometry happy-dom does not lay out itself.
function setGeometry(
	el: Element,
	{ scrollLeft, clientWidth, scrollWidth }: Record<string, number>,
) {
	Object.defineProperty(el, "scrollLeft", {
		configurable: true,
		value: scrollLeft,
	});
	Object.defineProperty(el, "clientWidth", {
		configurable: true,
		value: clientWidth,
	});
	Object.defineProperty(el, "scrollWidth", {
		configurable: true,
		value: scrollWidth,
	});
}

beforeEach(() => {
	observers.length = 0;
	vi.stubGlobal("ResizeObserver", FakeResizeObserver);
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.unstubAllGlobals();
});

describe("StatChipRow", () => {
	it("renders filter chips as buttons and plain stats as spans", () => {
		const wrapper = mountRow([running, cost]);
		const chips = wrapper.findAll('[data-testid="stat-chip"]');
		expect(chips).toHaveLength(2);

		const [button, span] = chips;
		expect(button.element.tagName).toBe("BUTTON");
		expect(button.attributes("type")).toBe("button");
		expect(button.attributes("aria-pressed")).toBe("false");
		expect(button.attributes("data-filter")).toBe("running");
		expect(button.attributes("title")).toBe("Running: 3");
		expect(button.text()).toBe("3running");
		expect(button.classes()).toContain("bg-blue-50");
		expect(button.classes()).not.toContain("ring-2");

		expect(span.element.tagName).toBe("SPAN");
		expect(span.attributes("type")).toBeUndefined();
		expect(span.attributes("aria-pressed")).toBeUndefined();
		expect(span.attributes("title")).toBe("Cost: 1.50 USD");
		expect(span.find("b").text()).toBe("$1.50");
	});

	it("marks the active filter chip as pressed", () => {
		const wrapper = mountRow([{ ...running, active: true }]);
		const chip = wrapper.get('[data-testid="stat-chip"]');
		expect(chip.attributes("aria-pressed")).toBe("true");
		expect(chip.classes()).toContain("ring-2");
	});

	it("emits select with the filter when a filter chip is clicked", async () => {
		const wrapper = mountRow([running, cost]);
		const [button, span] = wrapper.findAll('[data-testid="stat-chip"]');
		await button.trigger("click");
		await span.trigger("click");
		expect(wrapper.emitted("select")).toEqual([["running"]]);
	});

	it("fades the edges that have more chips past them on scroll", async () => {
		const wrapper = mountRow([running, cost]);
		const row = wrapper.get('[data-testid="stat-row"]');
		expect(row.attributes("style")).toBeUndefined();

		setGeometry(row.element, {
			scrollLeft: 0,
			clientWidth: 100,
			scrollWidth: 300,
		});
		await row.trigger("scroll");
		const style = row.attributes("style") ?? "";
		expect(style).toContain("mask-image");
		expect(style).toContain("calc(100% - 1.5rem), transparent");
		expect(style).not.toContain("transparent, #000");

		setGeometry(row.element, {
			scrollLeft: 200,
			clientWidth: 100,
			scrollWidth: 300,
		});
		await row.trigger("scroll");
		expect(row.attributes("style")).toContain("transparent, #000 1.5rem");
		expect(row.attributes("style")).not.toContain("calc(100%");

		setGeometry(row.element, {
			scrollLeft: 0,
			clientWidth: 300,
			scrollWidth: 300,
		});
		await row.trigger("scroll");
		expect(row.attributes("style")).toBeUndefined();
	});

	it("re-observes the row and its chips when the cards change", async () => {
		const wrapper = mountRow([running]);
		expect(observers).toHaveLength(1);
		expect(observers[0].targets).toHaveLength(2);

		await wrapper.setProps({ cards: [running, cost] });
		await flushPromises();
		expect(observers).toHaveLength(2);
		expect(observers[0].disconnected).toBe(true);
		const row = wrapper.get('[data-testid="stat-row"]').element;
		expect(observers[1].targets).toEqual([row, ...Array.from(row.children)]);
		expect(observers[1].targets).toHaveLength(3);

		await wrapper.setProps({ cards: [running, { ...cost, value: "2.00" }] });
		await flushPromises();
		expect(observers).toHaveLength(3);
	});
});
