// @vitest-environment happy-dom

import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, shallowRef } from "vue";
import { useAutoFollow } from "./useAutoFollow";

const VIEW_HEIGHT = 200;

// happy-dom does no layout, so the element gets a content height the test can
// change and a scrollTop that clamps to it as a browser's does.
function scroller(contentHeight: number) {
	const el = document.createElement("div");
	const layout = { contentHeight };
	let top = 0;
	Object.defineProperties(el, {
		clientHeight: { get: () => VIEW_HEIGHT },
		scrollHeight: { get: () => layout.contentHeight },
		scrollTop: {
			get: () => top,
			set: (value: number) => {
				top = Math.max(0, Math.min(value, layout.contentHeight - VIEW_HEIGHT));
			},
		},
	});
	return { el, layout };
}

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function follow(initial: HTMLElement | null) {
	const el = shallowRef(initial);
	let follower!: ReturnType<typeof useAutoFollow>;
	wrapper = mount(
		defineComponent({
			setup() {
				follower = useAutoFollow(el);
				return () => null;
			},
		}),
	);
	await nextTick();
	return { el, follower };
}

describe("useAutoFollow keepPosition", () => {
	it("keeps the distance from the bottom while scrolled up", async () => {
		const { el, layout } = scroller(1000);
		const { follower } = await follow(el);
		expect(el.scrollTop).toBe(800);
		el.scrollTop = 100;
		follower.onScroll();
		expect(follower.following.value).toBe(false);

		await follower.keepPosition(async () => {
			await Promise.resolve();
			layout.contentHeight = 1500;
		});

		expect(el.scrollTop).toBe(600);
		expect(follower.following.value).toBe(false);
		expect(follower.showMore.value).toBe(true);
	});

	it("leaves the scroll position alone while following", async () => {
		const { el, layout } = scroller(1000);
		const { follower } = await follow(el);
		const add = vi.fn(() => {
			layout.contentHeight = 1500;
		});

		await follower.keepPosition(add);

		expect(add).toHaveBeenCalledOnce();
		expect(follower.following.value).toBe(true);
		expect(el.scrollTop).toBe(800);
	});

	it("runs the callback without an element", async () => {
		const { follower } = await follow(null);
		const add = vi.fn();

		await follower.keepPosition(add);

		expect(add).toHaveBeenCalledOnce();
	});

	it("does not move an element that replaced the original", async () => {
		const first = scroller(1000);
		const second = scroller(2000);
		const { el, follower } = await follow(first.el);
		first.el.scrollTop = 100;
		follower.onScroll();

		// The user scrolls up in the new element too, so only the replacement
		// itself can stop the position from being restored.
		const add = vi.fn(async () => {
			el.value = second.el;
			await nextTick();
			second.el.scrollTop = 300;
			follower.onScroll();
		});
		await follower.keepPosition(add);

		expect(add).toHaveBeenCalledOnce();
		expect(follower.following.value).toBe(false);
		expect(first.el.scrollTop).toBe(100);
		expect(second.el.scrollTop).toBe(300);
	});
});
