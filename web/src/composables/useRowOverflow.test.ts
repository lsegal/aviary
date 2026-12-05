// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type Ref, ref } from "vue";
import { rowCollapsed, useRowOverflow } from "./useRowOverflow";

describe("rowCollapsed", () => {
	it("keeps a row that fits open", () => {
		expect(rowCollapsed(false, 300, 0, 343)).toBe(false);
		expect(rowCollapsed(false, 343, 0, 343)).toBe(false);
	});

	it("collapses a row wider than its room", () => {
		expect(rowCollapsed(false, 360, 0, 343)).toBe(true);
	});

	it("opens a collapsed row only once its open width fits again", () => {
		expect(rowCollapsed(true, 180, 360, 343)).toBe(true);
		expect(rowCollapsed(true, 180, 360, 360)).toBe(false);
	});
});

// Fakes for ResizeObserver and MutationObserver that record what they
// observe and let a test fire their callbacks synchronously.
type Entry = { cb: () => void; els: Element[]; off: boolean };
const resizes: Entry[] = [];
const mutations: Entry[] = [];
function fakeObserver(list: Entry[]) {
	return class {
		entry: Entry;
		constructor(cb: () => void) {
			this.entry = { cb, els: [], off: false };
			list.push(this.entry);
		}
		observe(el: Element) {
			this.entry.els.push(el);
		}
		disconnect() {
			this.entry.els = [];
			this.entry.off = true;
		}
	};
}

// An element whose bounding box reports a width that a test can change.
function sized<T extends HTMLElement>(el: T, width: number) {
	let w = width;
	el.getBoundingClientRect = () => ({ width: w }) as DOMRect;
	return {
		el,
		resize(next: number) {
			w = next;
		},
	};
}

// A header box holding a settings-actions row of items with the given
// widths; the first item is the anchor.
function header(
	boxWidth: number,
	items: number[],
	{ gap = "", padding = "", attach = true } = {},
) {
	let width = boxWidth;
	const box = document.createElement("div");
	if (padding) box.style.padding = padding;
	Object.defineProperty(box, "clientWidth", {
		configurable: true,
		get: () => width,
	});
	const row = document.createElement("div");
	row.dataset.testid = "settings-actions";
	if (gap) row.style.columnGap = gap;
	const sizedItems = items.map((w) => sized(document.createElement("span"), w));
	for (const item of sizedItems) row.append(item.el);
	if (attach) {
		box.append(row);
		document.body.append(box);
	}
	return {
		box,
		row,
		items: sizedItems,
		anchor: sizedItems[0],
		resize(next: number) {
			width = next;
		},
	};
}

const wrappers: VueWrapper[] = [];

function harness(initial: HTMLElement | null = null) {
	const anchor = ref<HTMLElement | null>(initial);
	let collapsed!: Ref<boolean>;
	const Host = defineComponent({
		setup() {
			collapsed = useRowOverflow(anchor);
			return () => h("div");
		},
	});
	const wrapper = mount(Host, { attachTo: document.body });
	wrappers.push(wrapper);
	return { wrapper, anchor, collapsed };
}

describe("useRowOverflow", () => {
	beforeEach(() => {
		vi.stubGlobal("ResizeObserver", fakeObserver(resizes));
		vi.stubGlobal("MutationObserver", fakeObserver(mutations));
	});

	afterEach(() => {
		for (const w of wrappers.splice(0)) w.unmount();
		resizes.length = 0;
		mutations.length = 0;
		document.body.innerHTML = "";
		vi.unstubAllGlobals();
	});

	it("stays open without an anchor", async () => {
		const { collapsed } = harness();
		await nextTick();
		expect(collapsed.value).toBe(false);
		expect(resizes).toHaveLength(0);
	});

	it("ignores an anchor outside a settings-actions row", async () => {
		const loose = sized(document.createElement("span"), 400).el;
		document.body.append(loose);
		const { collapsed } = harness(loose);
		await nextTick();
		expect(collapsed.value).toBe(false);
		expect(resizes).toHaveLength(0);
	});

	it("ignores a row with no header box", async () => {
		const h = header(100, [400], { attach: false });
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(false);
		expect(resizes).toHaveLength(0);
	});

	it("keeps a row open when its items and gaps fit the padded box", async () => {
		// 100 + 120 + 2 gaps of 10 = 240; the hidden 0-wide item adds no gap.
		const h = header(264, [100, 0, 120], { gap: "10px", padding: "0 12px" });
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(false);
	});

	it("collapses a row wider than the padded box", async () => {
		const h = header(263, [100, 0, 120], { gap: "20px", padding: "0 12px" });
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(true);
	});

	it("observes the box, the row and each item", async () => {
		const h = header(500, [100, 100]);
		harness(h.anchor.el);
		await nextTick();
		expect(resizes).toHaveLength(1);
		expect(resizes[0].els).toEqual([h.box, h.row, ...h.items.map((i) => i.el)]);
		expect(mutations).toHaveLength(1);
		expect(mutations[0].els).toEqual([h.row]);
	});

	it("reopens only once the box holds the width the row had open", async () => {
		const h = header(300, [150, 150]);
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(false);

		h.resize(250);
		resizes[0].cb();
		expect(collapsed.value).toBe(true);

		// Collapsed, the row is narrower, but the remembered width still
		// does not fit.
		h.items[1].resize(40);
		h.resize(299);
		resizes[0].cb();
		expect(collapsed.value).toBe(true);

		h.resize(300);
		resizes[0].cb();
		expect(collapsed.value).toBe(false);
	});

	it("scales the remembered width with the anchor's text size", async () => {
		const h = header(200, [100, 100]);
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(false);

		h.resize(150);
		resizes[0].cb();
		expect(collapsed.value).toBe(true);

		// A 1.5x text size makes the open row 300 wide.
		h.anchor.resize(150);
		h.resize(299);
		resizes[0].cb();
		expect(collapsed.value).toBe(true);
		h.resize(300);
		resizes[0].cb();
		expect(collapsed.value).toBe(false);
	});

	it("does not scale while the anchor has no width", async () => {
		const h = header(200, [100, 100]);
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		h.resize(150);
		resizes[0].cb();
		expect(collapsed.value).toBe(true);

		h.anchor.resize(0);
		h.resize(200);
		resizes[0].cb();
		expect(collapsed.value).toBe(false);
	});

	it("observes and re-measures as items come and go", async () => {
		const h = header(300, [100, 100]);
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(false);

		const added = sized(document.createElement("span"), 150).el;
		h.row.append(added);
		mutations[0].cb();
		expect(resizes[0].off).toBe(true);
		expect(resizes[0].els).toEqual([
			h.box,
			h.row,
			...h.items.map((i) => i.el),
			added,
		]);
		expect(collapsed.value).toBe(true);
	});

	it("disconnects the old row's observers when the anchor changes", async () => {
		const first = header(300, [100]);
		const { anchor, collapsed } = harness(first.anchor.el);
		await nextTick();
		const [resize, mutation] = [resizes[0], mutations[0]];

		const second = header(100, [200]);
		anchor.value = second.anchor.el;
		await nextTick();
		expect(resize.off).toBe(true);
		expect(mutation.off).toBe(true);
		expect(resizes).toHaveLength(2);
		expect(resizes[1].els[0]).toBe(second.box);
		expect(collapsed.value).toBe(true);

		anchor.value = null;
		await nextTick();
		expect(resizes[1].off).toBe(true);
		expect(mutations[1].off).toBe(true);
	});

	it("measures once without ResizeObserver", async () => {
		vi.stubGlobal("ResizeObserver", undefined);
		const h = header(100, [200]);
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(true);
		expect(mutations).toHaveLength(0);
	});

	it("observes sizes without MutationObserver", async () => {
		vi.stubGlobal("MutationObserver", undefined);
		const h = header(100, [200]);
		const { collapsed } = harness(h.anchor.el);
		await nextTick();
		expect(collapsed.value).toBe(true);
		expect(resizes).toHaveLength(1);
		expect(mutations).toHaveLength(0);
	});

	it("stops observing on unmount", async () => {
		const h = header(300, [100]);
		const { wrapper } = harness(h.anchor.el);
		await nextTick();
		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		expect(resizes[0].off).toBe(true);
		expect(mutations[0].off).toBe(true);
	});
});
