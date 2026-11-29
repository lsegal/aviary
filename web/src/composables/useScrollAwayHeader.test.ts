// @vitest-environment happy-dom
import { enableAutoUnmount, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type Ref, ref } from "vue";
import { useScrollAwayHeader } from "./useScrollAwayHeader";

enableAutoUnmount(afterEach);

// The title row is 40px tall, so it can slide at most 40px.
const ROW = 40;

// happy-dom lays nothing out, so give elements the sizes a browser would.
function size(
	el: Element,
	sizes: {
		offsetHeight?: number;
		clientHeight?: number;
		scrollHeight?: number;
	},
) {
	for (const [key, value] of Object.entries(sizes))
		Object.defineProperty(el, key, { configurable: true, value });
}

let now = 1_000_000;

type Api = ReturnType<typeof useScrollAwayHeader>;

function mountHost(
	opts: { enabled?: Ref<boolean>; withMain?: boolean; areaFits?: boolean } = {},
) {
	const enabled = opts.enabled ?? ref(true);
	const withMain = opts.withMain ?? true;
	let api!: Api;
	const Host = defineComponent({
		setup() {
			const main = ref<HTMLElement | null>(null);
			api = useScrollAwayHeader(main, enabled);
			return () =>
				withMain
					? h("main", { ref: main, "data-testid": "main" }, [
							h("div", { "data-testid": "settings-title-row" }, [
								h("button", { "data-testid": "title-action" }, "Act"),
							]),
							h("div", { "data-testid": "area", style: "overflow-y: auto" }, [
								h("p", { "data-testid": "line" }, "content"),
							]),
							h("div", { "data-testid": "plain" }, "no scroll"),
						])
					: h("div", "no main");
		},
	});
	const wrapper = mount(Host, { attachTo: document.body });
	const find = (id: string) =>
		wrapper.element.querySelector(`[data-testid="${id}"]`) ??
		(wrapper.element.matches?.(`[data-testid="${id}"]`)
			? wrapper.element
			: null);
	const main = find("main") as HTMLElement | null;
	const area = find("area") as HTMLElement | null;
	if (main) {
		size(find("settings-title-row") as Element, { offsetHeight: ROW });
		size(main, { clientHeight: 500 });
	}
	if (area)
		size(area, {
			clientHeight: 200,
			scrollHeight: opts.areaFits ? 200 : 1000,
		});
	return { wrapper, api, enabled, main, area, find };
}

function wheel(
	target: Element,
	deltaY: number,
	init: WheelEventInit = {},
): WheelEvent {
	const e = new WheelEvent("wheel", {
		deltaY,
		bubbles: true,
		cancelable: true,
		...init,
	});
	// happy-dom's WheelEvent drops modifier keys from its init.
	for (const key of ["ctrlKey", "shiftKey"] as const)
		if (init[key]) Object.defineProperty(e, key, { value: true });
	target.dispatchEvent(e);
	return e;
}

function touch(
	type: string,
	target: Element,
	ys: number[],
	cancelable = true,
): Event {
	const e = new Event(type, { bubbles: true, cancelable });
	Object.defineProperty(e, "touches", {
		value: ys.map((clientY) => ({ clientY })),
	});
	target.dispatchEvent(e);
	return e;
}

function scrollTo(area: HTMLElement, top: number) {
	area.scrollTop = top;
	area.dispatchEvent(new Event("scroll"));
}

beforeEach(() => {
	now = 1_000_000;
	vi.spyOn(Date, "now").mockImplementation(() => now);
});

afterEach(() => {
	vi.restoreAllMocks();
});

describe("useScrollAwayHeader (#1437)", () => {
	it("starts with the title row shown", () => {
		const { api } = mountHost();
		expect(api.offset.value).toBe(0);
	});

	it("slides the row away on a downward wheel where nothing scrolls", () => {
		const { api, find } = mountHost();
		const e = wheel(find("plain") as Element, 25);
		expect(api.offset.value).toBe(25);
		expect(e.defaultPrevented).toBe(true);

		// It stops at the row's height and leaves further wheels alone.
		wheel(find("plain") as Element, 100);
		expect(api.offset.value).toBe(ROW);
		const extra = wheel(find("plain") as Element, 10);
		expect(api.offset.value).toBe(ROW);
		expect(extra.defaultPrevented).toBe(false);

		// Wheeling up brings it back.
		const up = wheel(find("plain") as Element, -15);
		expect(api.offset.value).toBe(ROW - 15);
		expect(up.defaultPrevented).toBe(true);
	});

	it("converts line and page wheel deltas to pixels", () => {
		const { api, find } = mountHost();
		wheel(find("plain") as Element, 1, { deltaMode: 1 });
		expect(api.offset.value).toBe(16);
		api.reset();
		// A page delta is the main column's height, clamped to the row.
		wheel(find("plain") as Element, 0.01, { deltaMode: 2 });
		expect(api.offset.value).toBe(5);
	});

	it("ignores zoom and horizontal wheels", () => {
		const { api, find } = mountHost();
		const zoom = wheel(find("plain") as Element, 30, { ctrlKey: true });
		const side = wheel(find("plain") as Element, 30, { shiftKey: true });
		expect(api.offset.value).toBe(0);
		expect(zoom.defaultPrevented).toBe(false);
		expect(side.defaultPrevented).toBe(false);
	});

	it("lets a scroll area take the wheel until it reaches its end", () => {
		const { api, find, area } = mountHost();
		const line = find("line") as Element;
		// The area has room to scroll down, so the wheel scrolls it.
		const e = wheel(line, 30);
		expect(e.defaultPrevented).toBe(false);
		expect(api.offset.value).toBe(0);

		// At the area's bottom the row takes the wheel.
		(area as HTMLElement).scrollTop = 800;
		const atEnd = wheel(line, 30);
		expect(atEnd.defaultPrevented).toBe(true);
		expect(api.offset.value).toBe(30);
	});

	it("does not treat a scroll area whose content fits as scrollable", () => {
		const { api, find } = mountHost({ areaFits: true });
		const e = wheel(find("line") as Element, 20);
		expect(e.defaultPrevented).toBe(true);
		expect(api.offset.value).toBe(20);
	});

	it("hides the row first when the user scrolls an area down", () => {
		const { api, area, find } = mountHost();
		const a = area as HTMLElement;
		// The wheel marks a user gesture and records the area's position.
		wheel(find("line") as Element, 30);
		scrollTo(a, 30);
		expect(api.offset.value).toBe(30);
		// The area gives back what the row took, so the content stays put.
		expect(a.scrollTop).toBe(0);

		scrollTo(a, 50);
		expect(api.offset.value).toBe(ROW);
		expect(a.scrollTop).toBe(40);
	});

	it("leaves the row alone for scrolls the page makes itself", () => {
		const { api, area } = mountHost();
		const a = area as HTMLElement;
		scrollTo(a, 0);
		scrollTo(a, 300);
		expect(api.offset.value).toBe(0);
		expect(a.scrollTop).toBe(300);
	});

	it("leaves the row alone once the user's gesture is stale", () => {
		const { api, area, find } = mountHost();
		const a = area as HTMLElement;
		wheel(find("line") as Element, 30);
		now += 1000;
		scrollTo(a, 30);
		expect(api.offset.value).toBe(0);
	});

	it("ignores scrolls of the main column itself", () => {
		const { api, main, find } = mountHost();
		wheel(find("line") as Element, 30);
		const m = main as HTMLElement;
		m.scrollTop = 0;
		m.dispatchEvent(new Event("scroll"));
		m.scrollTop = 30;
		m.dispatchEvent(new Event("scroll"));
		expect(api.offset.value).toBe(0);
	});

	it("moves the row with a one-finger drag where nothing scrolls", () => {
		const { api, find } = mountHost();
		const plain = find("plain") as Element;
		touch("touchstart", plain, [300]);
		const move = touch("touchmove", plain, [280]);
		expect(api.offset.value).toBe(20);
		expect(move.defaultPrevented).toBe(true);

		touch("touchmove", plain, [290]);
		expect(api.offset.value).toBe(10);

		touch("touchend", plain, []);
		touch("touchmove", plain, [200]);
		expect(api.offset.value).toBe(10);
	});

	it("does not cancel a touch move the browser can't cancel", () => {
		const { api, find } = mountHost();
		const plain = find("plain") as Element;
		touch("touchstart", plain, [300]);
		const move = touch("touchmove", plain, [280], false);
		expect(api.offset.value).toBe(20);
		expect(move.defaultPrevented).toBe(false);
	});

	it("ignores multi-finger touches and cancelled touches", () => {
		const { api, find } = mountHost();
		const plain = find("plain") as Element;
		touch("touchstart", plain, [300, 310]);
		touch("touchmove", plain, [200, 210]);
		expect(api.offset.value).toBe(0);

		touch("touchstart", plain, [300]);
		touch("touchcancel", plain, []);
		touch("touchmove", plain, [200]);
		expect(api.offset.value).toBe(0);
	});

	it("brings the row back when focus moves into it", () => {
		const { api, find } = mountHost();
		wheel(find("plain") as Element, 100);
		expect(api.offset.value).toBe(ROW);

		// Focus elsewhere leaves the row hidden.
		(find("plain") as HTMLElement).dispatchEvent(
			new FocusEvent("focusin", { bubbles: true }),
		);
		expect(api.offset.value).toBe(ROW);

		(find("title-action") as HTMLElement).dispatchEvent(
			new FocusEvent("focusin", { bubbles: true }),
		);
		expect(api.offset.value).toBe(0);
	});

	it("does nothing while disabled", () => {
		const enabled = ref(false);
		const { api, area, find } = mountHost({ enabled });
		const plain = find("plain") as Element;
		const e = wheel(plain, 30);
		expect(e.defaultPrevented).toBe(false);
		touch("touchstart", plain, [300]);
		const move = touch("touchmove", plain, [250]);
		expect(move.defaultPrevented).toBe(false);
		scrollTo(area as HTMLElement, 0);
		scrollTo(area as HTMLElement, 30);
		expect(api.offset.value).toBe(0);
	});

	it("shows the row again when enabled changes", async () => {
		const enabled = ref(true);
		const { api, find } = mountHost({ enabled });
		wheel(find("plain") as Element, 30);
		expect(api.offset.value).toBe(30);
		enabled.value = false;
		await nextTick();
		expect(api.offset.value).toBe(0);
	});

	it("reset() shows the whole row", () => {
		const { api, find } = mountHost();
		wheel(find("plain") as Element, 30);
		api.reset();
		expect(api.offset.value).toBe(0);
	});

	it("works without a main element", () => {
		const { api, wrapper } = mountHost({ withMain: false });
		expect(api.offset.value).toBe(0);
		api.reset();
		expect(api.offset.value).toBe(0);
		expect(() => wrapper.unmount()).not.toThrow();
	});

	it("removes its listeners on unmount", () => {
		const { api, main, wrapper } = mountHost();
		const m = main as HTMLElement;
		const remove = vi.spyOn(m, "removeEventListener");
		wrapper.unmount();
		// happy-dom also removes its own listeners as the element leaves;
		// the composable's calls are the ones passing a capture option.
		const ours = remove.mock.calls.filter(
			([, , opts]) => typeof opts === "object" && opts && "capture" in opts,
		);
		expect(ours.map(([type]) => type)).toEqual([
			"scroll",
			"wheel",
			"touchstart",
			"touchmove",
			"touchend",
			"touchcancel",
			"focusin",
		]);
		// The capturing scroll listener is removed with its capture flag.
		expect(ours[0][2]).toEqual({ capture: true });
		expect(ours[1][2]).toEqual({ capture: undefined });
		wheel(m, 30);
		expect(api.offset.value).toBe(0);
	});
});
