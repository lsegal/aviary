// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type Ref, ref } from "vue";
import { PULL_SLOP, PULL_THRESHOLD } from "../lib/pullToRefresh";
import { usePullToRefresh } from "./usePullToRefresh";

type Pull = ReturnType<typeof usePullToRefresh>;
type Point = { clientX: number; clientY: number };

const wrappers: VueWrapper[] = [];

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	document.body.innerHTML = "";
});

function harness(
	opts: {
		canPull?: () => boolean;
		refresh?: () => Promise<void>;
		noPane?: boolean;
	} = {},
) {
	let pull!: Pull;
	const pane: Ref<HTMLElement | null> = ref(null);
	const canPull = opts.canPull ?? (() => true);
	const refresh = opts.refresh ?? vi.fn(async () => {});
	const Host = defineComponent({
		setup() {
			pull = usePullToRefresh(pane, canPull, refresh);
			return () =>
				opts.noPane
					? h("div")
					: h("main", { ref: pane }, [h("p", { class: "child" }, "content")]);
		},
	});
	const wrapper = mount(Host, { attachTo: document.body });
	wrappers.push(wrapper);
	const root = pane.value as HTMLElement;
	const child = root?.querySelector(".child") as HTMLElement;
	return { pull, pane, root, child, wrapper, refresh };
}

// Dispatches a touch event whose touches list is the given points.
function touch(
	el: Element,
	type: string,
	points: Point[],
	cancelable = true,
): Event {
	const e = new Event(type, { bubbles: true, cancelable });
	Object.defineProperty(e, "touches", { value: points });
	el.dispatchEvent(e);
	return e;
}

const at = (clientX: number, clientY: number): Point => ({ clientX, clientY });

// Drags from y=0 down by dy pixels on target, returning the last move event.
function drag(target: Element, dy: number) {
	touch(target, "touchstart", [at(0, 0)]);
	touch(target, "touchmove", [at(0, PULL_SLOP + 1)]);
	return touch(target, "touchmove", [at(0, dy)]);
}

const flush = () => new Promise((r) => setTimeout(r, 0));

describe("usePullToRefresh", () => {
	it("starts idle with no distance", () => {
		const { pull } = harness();
		expect(pull.phase.value).toBe("idle");
		expect(pull.distance.value).toBe(0);
	});

	it("goes pending on a single touch where the page can pull", () => {
		const { pull, child } = harness();
		touch(child, "touchstart", [at(5, 5)]);
		expect(pull.phase.value).toBe("pending");
	});

	it("stays idle when canPull says no", () => {
		const { pull, child } = harness({ canPull: () => false });
		touch(child, "touchstart", [at(5, 5)]);
		expect(pull.phase.value).toBe("idle");
	});

	it("stays idle when the touch starts inside a scrolled-away element", () => {
		const { pull, child } = harness();
		Object.defineProperty(child, "scrollTop", { value: 30 });
		touch(child, "touchstart", [at(5, 5)]);
		expect(pull.phase.value).toBe("idle");
	});

	it("ignores multi-touch starts and resets a pending gesture", () => {
		const { pull, child } = harness();
		touch(child, "touchstart", [at(0, 0)]);
		expect(pull.phase.value).toBe("pending");
		touch(child, "touchstart", [at(0, 0), at(10, 10)]);
		expect(pull.phase.value).toBe("idle");
		expect(pull.distance.value).toBe(0);
	});

	it("follows a downward drag and cancels the native scroll", () => {
		const { pull, child } = harness();
		const e = drag(child, 100);
		expect(pull.phase.value).toBe("pulling");
		expect(pull.distance.value).toBeGreaterThan(0);
		expect(e.defaultPrevented).toBe(true);
	});

	it("does not call preventDefault on a non-cancelable move", () => {
		const { pull, child } = harness();
		touch(child, "touchstart", [at(0, 0)]);
		const e = touch(child, "touchmove", [at(0, 100)], false);
		expect(pull.phase.value).toBe("pulling");
		expect(e.defaultPrevented).toBe(false);
	});

	it("leaves a sideways drag to the page", () => {
		const { pull, child } = harness();
		touch(child, "touchstart", [at(0, 0)]);
		const e = touch(child, "touchmove", [at(50, 5)]);
		expect(pull.phase.value).toBe("idle");
		expect(e.defaultPrevented).toBe(false);
	});

	it("ignores moves without exactly one touch", () => {
		const { pull, child } = harness();
		touch(child, "touchstart", [at(0, 0)]);
		const e = touch(child, "touchmove", [at(0, 100), at(5, 100)]);
		expect(pull.phase.value).toBe("pending");
		expect(pull.distance.value).toBe(0);
		expect(e.defaultPrevented).toBe(false);
	});

	it("snaps back without refreshing when released short of the threshold", async () => {
		const { pull, child, refresh } = harness();
		drag(child, PULL_SLOP + 20);
		touch(child, "touchend", []);
		await flush();
		expect(refresh).not.toHaveBeenCalled();
		expect(pull.phase.value).toBe("idle");
		expect(pull.distance.value).toBe(0);
	});

	it("refreshes when released past the threshold and resets after", async () => {
		let finish!: () => void;
		const refresh = vi.fn(
			() =>
				new Promise<void>((r) => {
					finish = r;
				}),
		);
		const { pull, child } = harness({ refresh });
		drag(child, 400);
		touch(child, "touchend", []);
		expect(refresh).toHaveBeenCalledTimes(1);
		expect(pull.phase.value).toBe("refreshing");
		expect(pull.distance.value).toBe(PULL_THRESHOLD);

		// A new touch while refreshing neither restarts nor cancels it.
		touch(child, "touchstart", [at(0, 0), at(1, 1)]);
		expect(pull.phase.value).toBe("refreshing");
		touch(child, "touchstart", [at(0, 0)]);
		expect(pull.phase.value).toBe("refreshing");

		finish();
		await flush();
		expect(pull.phase.value).toBe("idle");
		expect(pull.distance.value).toBe(0);
	});

	it("resets the indicator even when refresh rejects", async () => {
		const failure = new Error("boom");
		const refresh = vi.fn(async () => {
			throw failure;
		});
		const rejections: unknown[] = [];
		const onRejection = (reason: unknown) => rejections.push(reason);
		process.on("unhandledRejection", onRejection);
		try {
			const { pull, child } = harness({ refresh });
			drag(child, 400);
			touch(child, "touchend", []);
			expect(pull.phase.value).toBe("refreshing");
			await flush();
			await flush();
			expect(refresh).toHaveBeenCalledTimes(1);
			expect(pull.phase.value).toBe("idle");
			expect(pull.distance.value).toBe(0);
			expect(rejections).toContain(failure);
		} finally {
			process.off("unhandledRejection", onRejection);
		}
	});

	it("does not refresh when the touch is cancelled past the threshold", async () => {
		const { pull, child, refresh } = harness();
		drag(child, 400);
		touch(child, "touchcancel", []);
		await flush();
		expect(refresh).not.toHaveBeenCalled();
		expect(pull.phase.value).toBe("idle");
	});

	it("stops following touches once unmounted", async () => {
		const { child, wrapper, pull } = harness();
		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		touch(child, "touchstart", [at(0, 0)]);
		touch(child, "touchmove", [at(0, 200)]);
		await nextTick();
		expect(pull.phase.value).toBe("idle");
		expect(pull.distance.value).toBe(0);
	});

	it("mounts and unmounts safely with no pane element", () => {
		const { pull, wrapper } = harness({ noPane: true });
		expect(pull.phase.value).toBe("idle");
		expect(() => wrapper.unmount()).not.toThrow();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
	});

	it("resets when a touch starts after the pane is gone", () => {
		const { pull, pane, child } = harness();
		touch(child, "touchstart", [at(0, 0)]);
		expect(pull.phase.value).toBe("pending");
		const root = pane.value as HTMLElement;
		pane.value = null;
		touch(root, "touchstart", [at(0, 0)]);
		expect(pull.phase.value).toBe("idle");
	});
});
