// @vitest-environment happy-dom
// Unit tests for the chat message reaction bar (#2639, #2653).

import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { REACTION_EMOJIS } from "../../lib/chatReactions";
import ChatReactionBar from "./ChatReactionBar.vue";

type Props = InstanceType<typeof ChatReactionBar>["$props"];

const wrappers: VueWrapper[] = [];

function render(props: Partial<Props> = {}) {
	const wrapper = mount(ChatReactionBar, { props, attachTo: document.body });
	wrappers.push(wrapper);
	return wrapper;
}

function pointerDown(target: EventTarget) {
	target.dispatchEvent(
		new PointerEvent("pointerdown", { bubbles: true, cancelable: true }),
	);
}

function keyDown(key: string) {
	document.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
}

beforeEach(() => {
	vi.useFakeTimers();
});

afterEach(() => {
	for (const wrapper of wrappers.splice(0)) wrapper.unmount();
	vi.useRealTimers();
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("ChatReactionBar", () => {
	it("renders one option per reaction emoji, none pressed by default", () => {
		const wrapper = render();
		const options = wrapper.findAll('[data-testid="chat-reaction-option"]');
		expect(options.map((o) => o.attributes("data-emoji"))).toEqual(
			REACTION_EMOJIS,
		);
		for (const option of options) {
			expect(option.attributes("aria-pressed")).toBe("false");
			expect(option.classes()).not.toContain("bg-blue-100");
		}
	});

	it("shows the selected emoji as pressed", () => {
		const wrapper = render({ selected: ["❤️", "🎉"] });
		const pressed = wrapper
			.findAll('[data-testid="chat-reaction-option"]')
			.filter((o) => o.attributes("aria-pressed") === "true");
		expect(pressed.map((o) => o.attributes("data-emoji"))).toEqual(["❤️", "🎉"]);
		for (const option of pressed)
			expect(option.classes()).toContain("bg-blue-100");
	});

	it("emits react with the picked emoji", async () => {
		const wrapper = render();
		await wrapper.get('[data-emoji="😂"]').trigger("click");
		expect(wrapper.emitted("react")).toEqual([["😂"]]);
	});

	it("offers Reply only when showReply is set", async () => {
		expect(
			render().find('[data-testid="chat-reaction-bar-reply"]').exists(),
		).toBe(false);

		const wrapper = render({ showReply: true });
		const reply = wrapper.get('[data-testid="chat-reaction-bar-reply"]');
		expect(reply.text()).toBe("Reply");
		await reply.trigger("click");
		expect(wrapper.emitted("reply")).toEqual([[]]);
	});

	it("closes on a pointerdown outside the bar once the listener is registered", () => {
		const wrapper = render();
		const outside = document.createElement("div");
		document.body.appendChild(outside);

		pointerDown(outside);
		expect(wrapper.emitted("close")).toBeUndefined();

		vi.runAllTimers();
		pointerDown(outside);
		expect(wrapper.emitted("close")).toEqual([[]]);
	});

	it("stays open on a pointerdown inside the bar", () => {
		const wrapper = render({ showReply: true });
		vi.runAllTimers();

		pointerDown(wrapper.element);
		pointerDown(wrapper.get('[data-emoji="👍"]').element);
		pointerDown(wrapper.get('[data-testid="chat-reaction-bar-reply"]').element);
		expect(wrapper.emitted("close")).toBeUndefined();
	});

	it("closes on Escape but not on other keys", () => {
		const wrapper = render();
		keyDown("Enter");
		keyDown("a");
		expect(wrapper.emitted("close")).toBeUndefined();

		keyDown("Escape");
		expect(wrapper.emitted("close")).toEqual([[]]);
	});

	it("removes its document listeners on unmount", () => {
		const add = vi.spyOn(document, "addEventListener");
		const remove = vi.spyOn(document, "removeEventListener");
		const wrapper = render();
		vi.runAllTimers();

		const pointer = add.mock.calls.find(([type]) => type === "pointerdown");
		const key = add.mock.calls.find(([type]) => type === "keydown");
		expect(pointer?.[2]).toBe(true);
		expect(key).toBeDefined();

		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		expect(remove).toHaveBeenCalledWith("pointerdown", pointer?.[1], true);
		expect(remove).toHaveBeenCalledWith("keydown", key?.[1]);
	});
});
