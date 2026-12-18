// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const callTool = vi.hoisted(() => vi.fn());
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import SettingsChatCard from "./SettingsChatCard.vue";

let saved: Record<string, unknown>[] = [];

/** Serves a config holding chat, keeping what is saved as a server does. */
function serve(chat?: Record<string, unknown>) {
	let stored = JSON.stringify(chat ? { chat } : {});
	callTool.mockImplementation(
		async (name: string, args?: { config?: string }) => {
			if (name === "config_get") return stored;
			if (name === "config_save") {
				stored = args?.config ?? "{}";
				saved.push(JSON.parse(stored));
				return "ok";
			}
			throw new Error(`unexpected ${name}`);
		},
	);
}

async function mountCard() {
	const w = mount(SettingsChatCard, { attachTo: document.body });
	await flushPromises();
	return w;
}

function switchOn(w: ReturnType<typeof mount>, testid: string) {
	return w.get(`[data-testid="${testid}"]`).attributes("aria-checked");
}

beforeEach(() => {
	setActivePinia(createPinia());
	callTool.mockReset();
	saved = [];
});

describe("SettingsChatCard", () => {
	it("shows every chat setting on, with the default emoji, when aviary.yaml leaves them unset", async () => {
		serve();
		const w = await mountCard();
		expect(switchOn(w, "chat-ack-reactions")).toBe("true");
		expect(switchOn(w, "chat-show-reactions")).toBe("true");
		expect(switchOn(w, "chat-show-reply-quotes")).toBe("true");
		const emoji = w.get('[data-testid="chat-ack-emoji"]');
		expect((emoji.element as HTMLInputElement).value).toBe("");
		expect(emoji.attributes("placeholder")).toBe("👍");
		expect(w.text()).toContain("aviary.yaml");
	});

	it("reads the saved chat settings", async () => {
		serve({
			ack_reactions: false,
			ack_emoji: "✅",
			show_reactions: false,
			show_reply_quotes: false,
		});
		const w = await mountCard();
		expect(switchOn(w, "chat-ack-reactions")).toBe("false");
		expect(switchOn(w, "chat-show-reactions")).toBe("false");
		expect(switchOn(w, "chat-show-reply-quotes")).toBe("false");
		expect(
			(w.get('[data-testid="chat-ack-emoji"]').element as HTMLInputElement)
				.value,
		).toBe("✅");
	});

	it("saves each switch to the config's chat section at once", async () => {
		serve();
		const w = await mountCard();
		await w.get('[data-testid="chat-show-reactions"]').trigger("click");
		await flushPromises();
		expect(saved.at(-1)?.chat).toEqual({ show_reactions: false });
		expect(switchOn(w, "chat-show-reactions")).toBe("false");

		await w.get('[data-testid="chat-ack-reactions"]').trigger("click");
		await flushPromises();
		expect(saved.at(-1)?.chat).toEqual({
			show_reactions: false,
			ack_reactions: false,
		});

		await w.get('[data-testid="chat-show-reply-quotes"]').trigger("click");
		await flushPromises();
		expect(saved.at(-1)?.chat).toMatchObject({ show_reply_quotes: false });
	});

	it("saves the acknowledgement emoji, and clears it back to the default", async () => {
		serve();
		const w = await mountCard();
		const input = w.get('[data-testid="chat-ack-emoji"]');
		await input.setValue("🫡");
		await input.trigger("change");
		await flushPromises();
		expect(saved.at(-1)?.chat).toEqual({ ack_emoji: "🫡" });

		await input.setValue("");
		await input.trigger("change");
		await flushPromises();
		expect(saved).toHaveLength(2);
		expect(saved.at(-1)?.chat).toEqual({});
	});

	it("keeps a whole ZWJ emoji and refuses values that are not a single emoji", async () => {
		serve();
		const w = await mountCard();
		const input = w.get('[data-testid="chat-ack-emoji"]');
		expect(input.attributes("maxlength")).toBeUndefined();
		const family = "\u{1F468}\u200D\u{1F469}\u200D\u{1F467}\u200D\u{1F466}";
		for (const bad of ["hello", family + family, "👍👍"]) {
			await input.setValue(bad);
			await input.trigger("change");
			await flushPromises();
			expect(saved).toHaveLength(0);
			expect(w.get('[data-testid="chat-settings-error"]').text()).toContain(
				"must be a single emoji",
			);
		}

		await input.setValue(family);
		await input.trigger("change");
		await flushPromises();
		expect(saved.at(-1)?.chat).toEqual({ ack_emoji: family });
		expect(w.find('[data-testid="chat-settings-error"]').exists()).toBe(false);
	});

	it("shows a save error", async () => {
		serve();
		const w = await mountCard();
		callTool.mockRejectedValueOnce(new Error("config is read-only"));
		await w.get('[data-testid="chat-show-reactions"]').trigger("click");
		await flushPromises();
		expect(w.get('[data-testid="chat-settings-error"]').text()).toContain(
			"config is read-only",
		);
	});
});
