// @vitest-environment happy-dom
// Unit tests for a chat message's menu (#2656): its reaction bar and
// actions, how it is placed beside its anchor, and how it closes.

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import ChatMessageMenu from "./ChatMessageMenu.vue";

type Props = InstanceType<typeof ChatMessageMenu>["$props"];

const wrappers: VueWrapper[] = [];

function anchorAt(rect: Partial<DOMRect>): HTMLElement {
	const el = document.createElement("div");
	document.body.appendChild(el);
	el.getBoundingClientRect = () =>
		({
			top: 0,
			bottom: 0,
			left: 0,
			right: 0,
			width: 0,
			height: 0,
			...rect,
		}) as DOMRect;
	return el;
}

async function render(props: Partial<Props> = {}) {
	const wrapper = mount(ChatMessageMenu, {
		props: {
			anchor: anchorAt({ top: 300, bottom: 360, left: 100, right: 400 }),
			...props,
		},
		attachTo: document.body,
	});
	wrappers.push(wrapper);
	await flushPromises();
	return wrapper;
}

afterEach(() => {
	for (const wrapper of wrappers.splice(0)) wrapper.unmount();
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("ChatMessageMenu", () => {
	it("leads with Reply, then Copy, and focuses Reply", async () => {
		const wrapper = await render();
		const items = wrapper
			.get('[data-testid="chat-message-menu"]')
			.findAll('[role="menuitem"]');
		expect(items.map((i) => i.text())).toEqual(["Reply", "Copy"]);
		expect(document.activeElement).toBe(items[0].element);
	});

	it("emits the chosen action or reaction", async () => {
		const wrapper = await render();
		await wrapper
			.get('[data-testid="chat-message-menu-reply"]')
			.trigger("click");
		await wrapper
			.get('[data-testid="chat-message-menu-copy"]')
			.trigger("click");
		await wrapper.get('[data-emoji="👍"]').trigger("click");
		expect(wrapper.emitted("reply")).toEqual([[]]);
		expect(wrapper.emitted("copy")).toEqual([[]]);
		expect(wrapper.emitted("react")).toEqual([["👍"]]);
	});

	it("leaves out the reaction bar and Copy when they do not apply", async () => {
		const wrapper = await render({ canReact: false, canCopy: false });
		expect(wrapper.find('[data-testid="chat-reaction-bar"]').exists()).toBe(
			false,
		);
		expect(
			wrapper.find('[data-testid="chat-message-menu-copy"]').exists(),
		).toBe(false);
	});

	it("puts the bar above the anchor and the actions below it", async () => {
		vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(40);
		vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(200);
		const wrapper = await render();
		const bar = wrapper.get('[data-testid="chat-reaction-bar"]')
			.element as HTMLElement;
		const menu = wrapper.get('[data-testid="chat-message-menu"]')
			.element as HTMLElement;
		expect(bar.style.top).toBe("252px");
		expect(bar.style.left).toBe("100px");
		expect(menu.style.top).toBe("368px");
	});

	it("lines up with the anchor's end and stays on screen", async () => {
		vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(40);
		vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(200);
		const wrapper = await render({
			align: "end",
			anchor: anchorAt({
				top: 2,
				bottom: window.innerHeight - 2,
				left: 0,
				right: 150,
			}),
		});
		const bar = wrapper.get('[data-testid="chat-reaction-bar"]')
			.element as HTMLElement;
		const menu = wrapper.get('[data-testid="chat-message-menu"]')
			.element as HTMLElement;
		// Clamped to the left edge rather than hanging off it.
		expect(bar.style.left).toBe("8px");
		expect(bar.style.top).toBe("8px");
		expect(menu.style.top).toBe(`${window.innerHeight - 48}px`);
	});

	it("ignores a click on the backdrop whose press began elsewhere", async () => {
		const wrapper = await render();
		await wrapper
			.get('[data-testid="chat-message-menu-backdrop"]')
			.trigger("click");
		expect(wrapper.emitted("close")).toBeUndefined();
	});

	it("closes on Escape, a tap on the backdrop, an outside scroll, or a resize", async () => {
		const wrapper = await render();
		document.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
		expect(wrapper.emitted("close")).toBeUndefined();
		document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
		await wrapper
			.get('[data-testid="chat-message-menu-backdrop"]')
			.trigger("pointerdown");
		await wrapper
			.get('[data-testid="chat-message-menu-backdrop"]')
			.trigger("click");
		document.body.dispatchEvent(new Event("scroll"));
		window.dispatchEvent(new Event("resize"));
		expect(wrapper.emitted("close")).toHaveLength(4);
	});

	it("stays open when the emoji picker itself scrolls", async () => {
		const wrapper = await render();
		wrapper
			.get('[data-testid="chat-reaction-bar"]')
			.element.dispatchEvent(new Event("scroll"));
		expect(wrapper.emitted("close")).toBeUndefined();
	});

	it("removes its listeners on unmount", async () => {
		const removeDoc = vi.spyOn(document, "removeEventListener");
		const removeWin = vi.spyOn(window, "removeEventListener");
		const wrapper = await render();
		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		expect(removeDoc).toHaveBeenCalledWith("keydown", expect.any(Function));
		expect(removeWin).toHaveBeenCalledWith(
			"scroll",
			expect.any(Function),
			true,
		);
		expect(removeWin).toHaveBeenCalledWith("resize", expect.any(Function));
	});
});
