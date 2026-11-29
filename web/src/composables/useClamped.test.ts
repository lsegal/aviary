// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";
import { isClamped, useClamped } from "./useClamped";

describe("isClamped", () => {
	it("is true only when the content is taller than the clamped box", () => {
		expect(isClamped(100, 100)).toBe(false);
		// Subpixel rounding is not a cut-off line.
		expect(isClamped(101, 100)).toBe(false);
		expect(isClamped(120, 100)).toBe(true);
	});
});

// A fake ResizeObserver that records what it observes and lets a test fire
// its callback, with animation frames run at once.
const observers: { cb: () => void; els: Element[]; off: boolean }[] = [];
class FakeObserver {
	entry: { cb: () => void; els: Element[]; off: boolean };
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

function sized(el: HTMLElement, scroll: number, client: number) {
	Object.defineProperty(el, "scrollHeight", {
		configurable: true,
		value: scroll,
	});
	Object.defineProperty(el, "clientHeight", {
		configurable: true,
		value: client,
	});
}

describe("useClamped", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
		observers.length = 0;
	});

	function harness(text: { value: string }, asComponent = false) {
		let clamped!: { value: boolean };
		const Inner = defineComponent({
			setup: (_, { expose }) => {
				const el = ref<HTMLElement | null>(null);
				expose({
					get $el() {
						return el.value;
					},
				});
				return () => h("p", { ref: el }, text.value);
			},
		});
		const wrapper = mount(
			defineComponent({
				setup() {
					const target = ref<HTMLElement | { $el: HTMLElement } | null>(null);
					clamped = useClamped(target, () => text.value);
					return () =>
						asComponent
							? h(Inner, { ref: target })
							: h("p", { ref: target }, text.value);
				},
			}),
		);
		return { wrapper, clamped: () => clamped.value };
	}

	it("measures on mount, on resize, and when the text changes", async () => {
		vi.stubGlobal("ResizeObserver", FakeObserver);
		vi.stubGlobal("requestAnimationFrame", (fn: () => void) => {
			fn();
			return 0;
		});
		const text = ref("short");
		const { wrapper, clamped } = harness(text);
		const el = wrapper.element as HTMLElement;
		await nextTick();
		expect(clamped()).toBe(false);
		expect(observers[0].els).toEqual([el]);

		// The box narrows: the observer fires and the text is cut off.
		sized(el, 120, 80);
		observers[0].cb();
		expect(clamped()).toBe(true);

		// Shorter text fits again.
		sized(el, 40, 80);
		text.value = "fits";
		await nextTick();
		await nextTick();
		expect(clamped()).toBe(false);

		wrapper.unmount();
		expect(observers[0].off).toBe(true);
	});

	it("measures a component's root element", async () => {
		vi.stubGlobal("ResizeObserver", FakeObserver);
		const text = ref("long");
		const { wrapper, clamped } = harness(text, true);
		await nextTick();
		const el = wrapper.element as HTMLElement;
		sized(el, 200, 80);
		text.value = "longer";
		await nextTick();
		await nextTick();
		expect(clamped()).toBe(true);
	});

	it("still measures without ResizeObserver", async () => {
		vi.stubGlobal("ResizeObserver", undefined);
		const text = ref("x");
		const { clamped } = harness(text);
		await nextTick();
		expect(clamped()).toBe(false);
		expect(observers).toHaveLength(0);
	});
});
