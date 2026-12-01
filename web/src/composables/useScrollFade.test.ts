// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";
import { useScrollFade } from "./useScrollFade";

// A fake ResizeObserver that records what it observes and lets a test fire
// its callback.
type Entry = { cb: () => void; els: Element[]; off: boolean };
const observers: Entry[] = [];
class FakeObserver {
	entry: Entry;
	constructor(cb: () => void) {
		this.entry = { cb, els: [], off: false };
		observers.push(this.entry);
	}
	observe(el: Element) {
		this.entry.els.push(el);
	}
	disconnect() {
		this.entry.off = true;
	}
}

function define(el: Element, key: string, value: number) {
	Object.defineProperty(el, key, { configurable: true, value });
}

// Gives the row a client width and scroll width, with a writable scrollLeft.
function size(el: HTMLElement, client: number, scroll: number, left = 0) {
	define(el, "clientWidth", client);
	define(el, "scrollWidth", scroll);
	let pos = left;
	Object.defineProperty(el, "scrollLeft", {
		configurable: true,
		get: () => pos,
		set: (v: number) => {
			pos = v;
		},
	});
}

function rect(el: Element, left: number, width: number) {
	el.getBoundingClientRect = () =>
		({ left, width, right: left + width }) as DOMRect;
}

type Fade = ReturnType<typeof useScrollFade>;

const wrappers: VueWrapper[] = [];

function harness(opts: { items?: number; noRow?: boolean } = {}) {
	let fade!: Fade;
	const row = ref<HTMLElement | null>(null);
	const Host = defineComponent({
		setup() {
			fade = useScrollFade(row);
			return () =>
				opts.noRow
					? h("div")
					: h(
							"div",
							{ ref: row, class: "row" },
							Array.from({ length: opts.items ?? 3 }, (_, i) =>
								h("span", { class: `item item-${i}` }, `Item ${i}`),
							),
						);
		},
	});
	const wrapper = mount(Host, { attachTo: document.body });
	wrappers.push(wrapper);
	return { wrapper, fade, row };
}

const FADE_START = "transparent, #000 1.5rem";
const FADE_END = "#000 calc(100% - 1.5rem), transparent";

describe("useScrollFade", () => {
	beforeEach(() => {
		vi.stubGlobal("ResizeObserver", FakeObserver);
	});

	afterEach(() => {
		for (const w of wrappers.splice(0)) w.unmount();
		vi.unstubAllGlobals();
		observers.length = 0;
	});

	it("has no fade when the row does not overflow", () => {
		const { fade, row } = harness();
		size(row.value as HTMLElement, 300, 300);
		fade.measure();
		expect(fade.before.value).toBe(false);
		expect(fade.after.value).toBe(false);
		expect(fade.fadeStyle.value).toBeUndefined();
	});

	it("fades only the trailing edge at the start of an overflowing row", () => {
		const { fade, row } = harness();
		size(row.value as HTMLElement, 300, 900, 0);
		fade.measure();
		expect(fade.before.value).toBe(false);
		expect(fade.after.value).toBe(true);
		const mask = `linear-gradient(to right, #000, ${FADE_END})`;
		expect(fade.fadeStyle.value).toEqual({
			maskImage: mask,
			WebkitMaskImage: mask,
		});
	});

	it("fades both edges in the middle of the row", () => {
		const { fade, row } = harness();
		size(row.value as HTMLElement, 300, 900, 300);
		fade.measure();
		expect(fade.before.value).toBe(true);
		expect(fade.after.value).toBe(true);
		const mask = `linear-gradient(to right, ${FADE_START}, ${FADE_END})`;
		expect(fade.fadeStyle.value).toEqual({
			maskImage: mask,
			WebkitMaskImage: mask,
		});
	});

	it("fades only the leading edge at the end of the row", () => {
		const { fade, row } = harness();
		size(row.value as HTMLElement, 300, 900, 600);
		fade.measure();
		expect(fade.before.value).toBe(true);
		expect(fade.after.value).toBe(false);
		const mask = `linear-gradient(to right, ${FADE_START}, #000)`;
		expect(fade.fadeStyle.value).toEqual({
			maskImage: mask,
			WebkitMaskImage: mask,
		});
	});

	it("ignores subpixel scroll offsets at either edge", () => {
		const { fade, row } = harness();
		size(row.value as HTMLElement, 300, 900, 1);
		fade.measure();
		expect(fade.before.value).toBe(false);
		(row.value as HTMLElement).scrollLeft = 599;
		fade.measure();
		expect(fade.after.value).toBe(false);
	});

	it("does nothing without a row element", () => {
		const { fade } = harness({ noRow: true });
		fade.measure();
		fade.revealActive();
		expect(fade.before.value).toBe(false);
		expect(fade.after.value).toBe(false);
		// The observer still exists but has nothing to watch.
		expect(observers).toHaveLength(1);
		expect(observers[0].els).toEqual([]);
	});

	it("observes the row and each item on mount and re-measures on resize", () => {
		const { fade, row, wrapper } = harness({ items: 2 });
		const el = row.value as HTMLElement;
		expect(observers).toHaveLength(1);
		expect(observers[0].els).toEqual([
			el,
			wrapper.find(".item-0").element,
			wrapper.find(".item-1").element,
		]);

		size(el, 300, 900);
		expect(fade.after.value).toBe(false);
		observers[0].cb();
		expect(fade.after.value).toBe(true);
	});

	it("replaces the previous observer when observing again", () => {
		const { fade, row } = harness({ items: 1 });
		size(row.value as HTMLElement, 300, 900, 300);
		fade.observe();
		expect(observers).toHaveLength(2);
		expect(observers[0].off).toBe(true);
		expect(observers[1].off).toBe(false);
		expect(observers[1].els).toHaveLength(2);
		// observe() measures straight away.
		expect(fade.before.value).toBe(true);
	});

	it("disconnects the observer on unmount", () => {
		const { wrapper } = harness();
		expect(observers[0].off).toBe(false);
		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		expect(observers[0].off).toBe(true);
	});

	describe("revealActive", () => {
		function setup(itemLeft: number, itemWidth: number, scrollLeft: number) {
			const h = harness();
			const el = h.row.value as HTMLElement;
			size(el, 300, 900, scrollLeft);
			rect(el, 50, 300);
			const item = h.wrapper.find(".item-1").element as HTMLElement;
			item.setAttribute("data-active", "");
			rect(item, itemLeft, itemWidth);
			return { ...h, el };
		}

		it("scrolls left to show an item cut off at the start", () => {
			// Item sits 40px before the visible start, at content offset 160.
			const { fade, el } = setup(10, 80, 200);
			fade.revealActive();
			expect(el.scrollLeft).toBe(160);
			expect(fade.before.value).toBe(true);
			expect(fade.after.value).toBe(true);
		});

		it("scrolls right to show an item cut off at the end", () => {
			// Content offset 0 + (320 - 50) = 270, right edge 370; view ends at 300.
			const { fade, el } = setup(320, 100, 0);
			fade.revealActive();
			expect(el.scrollLeft).toBe(370 - 300);
			expect(fade.before.value).toBe(true);
		});

		it("leaves the scroll alone when the item is already visible", () => {
			const { fade, el } = setup(100, 50, 120);
			fade.revealActive();
			expect(el.scrollLeft).toBe(120);
			expect(fade.before.value).toBe(true);
			expect(fade.after.value).toBe(true);
		});

		it("uses a custom selector", () => {
			const { fade, el, wrapper } = setup(100, 50, 0);
			rect(wrapper.find(".item-2").element, 400, 60);
			fade.revealActive(".item-2");
			// Offset 350, right edge 410, view width 300.
			expect(el.scrollLeft).toBe(110);
		});

		it("returns early when no item matches", () => {
			const { fade, el } = setup(10, 80, 200);
			fade.revealActive(".missing");
			expect(el.scrollLeft).toBe(200);
			// No measure ran, so the edges keep their mounted state.
			expect(fade.before.value).toBe(false);
			expect(fade.after.value).toBe(false);
		});
	});
});
