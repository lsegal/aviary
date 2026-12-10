// @vitest-environment happy-dom
// Unit tests for the chat message reaction bar (#2639, #2653, #2656).

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { ALL_REACTION_EMOJIS, REACTION_EMOJIS } from "../../lib/chatReactions";
import ChatReactionBar from "./ChatReactionBar.vue";

type Props = InstanceType<typeof ChatReactionBar>["$props"];

function render(props: Partial<Props> = {}) {
	return mount(ChatReactionBar, { props });
}

function emojis(wrapper: ReturnType<typeof render>) {
	return wrapper
		.findAll('[data-testid="chat-reaction-option"]')
		.map((o) => o.attributes("data-emoji"));
}

describe("ChatReactionBar", () => {
	it("renders one option per quick emoji, none pressed by default, and a +", () => {
		const wrapper = render();
		const options = wrapper.findAll('[data-testid="chat-reaction-option"]');
		expect(emojis(wrapper)).toEqual(REACTION_EMOJIS);
		for (const option of options) {
			expect(option.attributes("aria-pressed")).toBe("false");
			expect(option.classes()).not.toContain("bg-blue-100");
		}
		expect(
			wrapper
				.get('[data-testid="chat-reaction-more"]')
				.attributes("aria-label"),
		).toBe("More reactions");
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

	it("opens the full picker from +, asking to be placed again", async () => {
		const wrapper = render({ selected: ["🚀"] });
		expect(wrapper.find('[data-testid="chat-reaction-picker"]').exists()).toBe(
			false,
		);
		await wrapper.get('[data-testid="chat-reaction-more"]').trigger("click");
		expect(wrapper.emitted("resize")).toEqual([[]]);
		expect(wrapper.find('[data-testid="chat-reaction-more"]').exists()).toBe(
			false,
		);
		expect(emojis(wrapper)).toEqual(ALL_REACTION_EMOJIS);
		expect(wrapper.get('[data-emoji="🚀"]').attributes("aria-pressed")).toBe(
			"true",
		);
		await wrapper.get('[data-emoji="🚀"]').trigger("click");
		expect(wrapper.emitted("react")).toEqual([["🚀"]]);
	});

	it("starts the full picker with the quick emoji, with no repeats", () => {
		expect(ALL_REACTION_EMOJIS.slice(0, REACTION_EMOJIS.length)).toEqual(
			REACTION_EMOJIS,
		);
		expect(new Set(ALL_REACTION_EMOJIS).size).toBe(ALL_REACTION_EMOJIS.length);
	});
});
