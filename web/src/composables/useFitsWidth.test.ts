// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type Ref, ref } from "vue";
import { fitsWidth, useFitsWidth } from "./useFitsWidth";

// #1584: the CLI providers show inline only when their one-line width fits
// in the board's content box.
it("fits content no wider than the container's content box", () => {
	expect(fitsWidth(600, 648, 48)).toBe(true);
	expect(fitsWidth(600.4, 648, 48)).toBe(true);
	expect(fitsWidth(601, 648, 48)).toBe(false);
});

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

// A container with a client width and inline horizontal padding.
function box(width: number, padding = "") {
	const el = document.createElement("div");
	if (padding) el.style.padding = padding;
	Object.defineProperty(el, "clientWidth", {
		configurable: true,
		get: () => width,
	});
	document.body.append(el);
	return {
		el,
		resize(next: number) {
			width = next;
		},
	};
}

// Content whose bounding box reports the given width.
function content(width: number) {
	const el = document.createElement("span");
	el.getBoundingClientRect = () => ({ width }) as DOMRect;
	document.body.append(el);
	return {
		el,
		resize(next: number) {
			width = next;
		},
	};
}

const wrappers: VueWrapper[] = [];

function harness() {
	const container = ref<HTMLElement | null>(null);
	const inner = ref<HTMLElement | null>(null);
	let fits!: Ref<boolean>;
	const Host = defineComponent({
		setup() {
			fits = useFitsWidth(container, inner);
			return () => h("div");
		},
	});
	const wrapper = mount(Host, { attachTo: document.body });
	wrappers.push(wrapper);
	return { wrapper, fits, container, inner };
}

describe("useFitsWidth", () => {
	beforeEach(() => {
		vi.stubGlobal("ResizeObserver", FakeObserver);
	});

	afterEach(() => {
		for (const w of wrappers.splice(0)) w.unmount();
		observers.length = 0;
		document.body.innerHTML = "";
		vi.unstubAllGlobals();
	});

	it("reports fitting until both elements exist", async () => {
		const { fits, container } = harness();
		expect(fits.value).toBe(true);
		container.value = box(100).el;
		await nextTick();
		expect(fits.value).toBe(true);
		expect(observers).toHaveLength(0);
	});

	it("measures content against the container's padded content box", async () => {
		const { fits, container, inner } = harness();
		container.value = box(648, "0 24px").el;
		inner.value = content(601).el;
		await nextTick();
		expect(fits.value).toBe(false);
	});

	it("treats missing padding as zero", async () => {
		const { fits, container, inner } = harness();
		container.value = box(300).el;
		inner.value = content(300).el;
		await nextTick();
		expect(fits.value).toBe(true);
	});

	it("re-measures when either element resizes", async () => {
		const { fits, container, inner } = harness();
		const b = box(400);
		const c = content(350);
		container.value = b.el;
		inner.value = c.el;
		await nextTick();
		expect(fits.value).toBe(true);
		expect(observers).toHaveLength(1);
		expect(observers[0].els).toEqual([b.el, c.el]);

		b.resize(300);
		observers[0].cb();
		expect(fits.value).toBe(false);

		c.resize(250);
		observers[0].cb();
		expect(fits.value).toBe(true);
	});

	it("ignores a resize after an element goes away", async () => {
		const { fits, container, inner } = harness();
		const b = box(400);
		container.value = b.el;
		inner.value = content(500).el;
		await nextTick();
		expect(fits.value).toBe(false);
		const first = observers[0];

		inner.value = null;
		await nextTick();
		expect(first.off).toBe(true);
		expect(observers).toHaveLength(1);
		b.resize(1000);
		first.cb();
		expect(fits.value).toBe(false);
	});

	it("observes the new elements when they change", async () => {
		const { fits, container, inner } = harness();
		container.value = box(400).el;
		inner.value = content(500).el;
		await nextTick();
		expect(fits.value).toBe(false);

		const wide = box(800);
		container.value = wide.el;
		await nextTick();
		expect(observers[0].off).toBe(true);
		expect(observers).toHaveLength(2);
		expect(observers[1].els[0]).toBe(wide.el);
		expect(fits.value).toBe(true);
	});

	it("measures once without ResizeObserver", async () => {
		vi.stubGlobal("ResizeObserver", undefined);
		const { fits, container, inner } = harness();
		container.value = box(200).el;
		inner.value = content(250).el;
		await nextTick();
		expect(fits.value).toBe(false);
		expect(observers).toHaveLength(0);
	});

	it("stops observing on unmount", async () => {
		const { wrapper, container, inner } = harness();
		container.value = box(400).el;
		inner.value = content(100).el;
		await nextTick();
		expect(observers[0].off).toBe(false);
		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		expect(observers[0].off).toBe(true);
	});
});
