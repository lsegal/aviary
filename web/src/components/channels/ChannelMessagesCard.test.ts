// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { defineComponent, h } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AgentChannel } from "../../stores/settings";
import ChannelMessagesCard from "./ChannelMessagesCard.vue";
import type { ChannelMessage } from "./channelActivity";

const NOW = Date.parse("2026-12-03T12:00:00Z");

const MessagingLogo = defineComponent({
	props: ["name", "disabled"],
	setup: (p) => () =>
		h("i", {
			"data-testid": "messaging-logo",
			"data-name": p.name,
			"data-disabled": String(p.disabled),
		}),
});

function msg(over: Partial<ChannelMessage> = {}): ChannelMessage {
	return {
		entry: "e1",
		sender: "Ada Lovelace",
		text: "hello there",
		timestamp: "2026-12-03T11:55:00Z",
		...over,
	};
}

let router: Router;
let wrapper: VueWrapper | undefined;

type Props = {
	agent?: string;
	channel?: AgentChannel;
	messages?: ChannelMessage[];
	loading?: boolean;
	filtered?: boolean;
	now?: number;
};

async function mountCard(props: Props = {}) {
	wrapper = mount(ChannelMessagesCard, {
		props: {
			agent: "bot one",
			channel: { type: "slack", name: "support" },
			messages: [],
			loading: false,
			filtered: false,
			now: NOW,
			...props,
		},
		global: { plugins: [router], stubs: { MessagingLogo } },
	});
	await router.isReady();
	return wrapper;
}

beforeEach(async () => {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:p(.*)*", component: { render: () => null } }],
	});
	await router.push("/");
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("ChannelMessagesCard", () => {
	it("links the heading to the channel's chat with its logo", async () => {
		const w = await mountCard({
			channel: { type: "slack", name: "support", enabled: false },
		});
		const link = w.get('[data-testid="channels-overview-channel-link"]');
		expect(link.attributes("href")).toBe("/agents/bot%20one/channels/support");
		expect(link.attributes("title")).toBe("Open the support chat");
		expect(link.text()).toContain("support");
		expect(link.text()).toContain("Open chat");
		const logo = w.get('[data-testid="messaging-logo"]');
		expect(logo.attributes("data-name")).toBe("slack");
		expect(logo.attributes("data-disabled")).toBe("true");
		expect(
			w
				.get('[data-testid="channels-overview-channel"]')
				.attributes("data-channel"),
		).toBe("support");
	});

	it("falls back to the channel ID and hides the logo for unknown types", async () => {
		const w = await mountCard({
			channel: { type: "carrier-pigeon", id: "coop" },
		});
		expect(w.find('[data-testid="messaging-logo"]').exists()).toBe(false);
		expect(
			w.get('[data-testid="channels-overview-channel-link"]').text(),
		).toContain("coop");
	});

	it.each([
		[{ loading: true, filtered: false }, "Loading…"],
		[{ loading: false, filtered: true }, "No messages match."],
		[{ loading: false, filtered: false }, "No messages yet."],
	])("shows an empty state for %o", async (state, text) => {
		const w = await mountCard(state);
		expect(w.get('[data-testid="channels-overview-no-messages"]').text()).toBe(
			text,
		);
		expect(w.find('[data-testid="channels-overview-message"]').exists()).toBe(
			false,
		);
	});

	it("renders each message's sender, initials, conversation and time", async () => {
		const w = await mountCard({
			messages: [
				msg({ conversation: "General" }),
				msg({ sender: "  cher ", entry: "e2" }),
			],
		});
		const rows = w.findAll('[data-testid="channels-overview-message"]');
		expect(rows).toHaveLength(2);
		expect(rows[0].get('[data-testid="message-sender"]').text()).toBe(
			"Ada Lovelace",
		);
		expect(rows[0].get('[data-testid="message-avatar"]').text()).toBe("AL");
		expect(rows[0].text()).toContain("in General");
		const time = rows[0].get('[data-testid="message-time"]');
		expect(time.text()).toBe("5m ago");
		expect(time.attributes("datetime")).toBe("2026-12-03T11:55:00Z");
		expect(time.attributes("title")).toBe(
			new Date("2026-12-03T11:55:00Z").toLocaleString(),
		);
		expect(rows[1].get('[data-testid="message-avatar"]').text()).toBe("C");
		expect(rows[1].text()).not.toContain(" in ");
	});

	it("gives a sender the same avatar color every time", async () => {
		const w = await mountCard({
			messages: [
				msg(),
				msg({ entry: "e2", sender: "Ada Lovelace" }),
				msg({ entry: "e3", sender: "Grace Hopper" }),
			],
		});
		const avatars = w.findAll('[data-testid="message-avatar"]');
		const colors = avatars.map((a) =>
			a.classes().filter((c) => /^bg-\w+-100$/.test(c)),
		);
		expect(colors[0]).toHaveLength(1);
		expect(colors[1]).toEqual(colors[0]);
		expect(colors[2]).toHaveLength(1);
	});

	it("marks a message without a sender as unknown", async () => {
		const w = await mountCard({ messages: [msg({ sender: undefined })] });
		const sender = w.get('[data-testid="message-sender"]');
		expect(sender.text()).toBe("Unknown sender");
		expect(sender.classes()).toContain("italic");
		const avatar = w.get('[data-testid="message-avatar"]');
		expect(avatar.text()).toBe("?");
		expect(avatar.classes()).toContain("bg-gray-100");
	});

	it("expands and collapses a message's text on click", async () => {
		const w = await mountCard({
			messages: [msg({ text: "a long message" }), msg({ entry: "e2" })],
		});
		const text = () => w.findAll('[data-testid="message-text"]')[0];
		expect(text().attributes("aria-expanded")).toBe("false");
		expect(text().attributes("title")).toBe("a long message");
		expect(text().classes()).toContain("truncate");

		await text().trigger("click");
		expect(text().attributes("aria-expanded")).toBe("true");
		expect(text().attributes("title")).toBeUndefined();
		expect(text().classes()).toContain("whitespace-pre-wrap");
		expect(
			w.findAll('[data-testid="message-text"]')[1].attributes("aria-expanded"),
		).toBe("false");

		await text().trigger("click");
		expect(text().attributes("aria-expanded")).toBe("false");
	});

	it("collapses expanded messages when new messages arrive", async () => {
		const w = await mountCard({ messages: [msg()] });
		await w.get('[data-testid="message-text"]').trigger("click");
		expect(
			w.get('[data-testid="message-text"]').attributes("aria-expanded"),
		).toBe("true");

		await w.setProps({ messages: [msg({ text: "newer" })] });
		expect(
			w.get('[data-testid="message-text"]').attributes("aria-expanded"),
		).toBe("false");
	});

	it("omits the text button when a message has no text", async () => {
		const w = await mountCard({ messages: [msg({ text: "" })] });
		expect(w.find('[data-testid="message-text"]').exists()).toBe(false);
	});

	it("summarizes attachments by kind and lists handling workflows", async () => {
		const w = await mountCard({
			messages: [
				msg({
					attachments: [
						"image",
						"image",
						"video",
						"audio",
						"audio",
						"sticker",
						"file",
					],
					workflows: ["triage", "reply"],
				}),
				msg({ entry: "e2", attachments: ["video"] }),
			],
		});
		const rows = w.findAll('[data-testid="channels-overview-message"]');
		expect(
			rows[0]
				.findAll('[data-testid="message-attachment"]')
				.map((a) => a.text()),
		).toEqual(["2 images", "Video", "2 audio clips", "2 files"]);
		const workflows = rows[0].findAll('[data-testid="message-workflow"]');
		expect(workflows.map((x) => x.text())).toEqual(["triage", "reply"]);
		expect(workflows[0].attributes("title")).toBe("Handled by workflow triage");
		expect(
			rows[1]
				.findAll('[data-testid="message-attachment"]')
				.map((a) => a.text()),
		).toEqual(["Video"]);
		expect(rows[1].find('[data-testid="message-workflow"]').exists()).toBe(
			false,
		);
	});

	it("shows single image, audio and file attachments by their singular names", async () => {
		const w = await mountCard({
			messages: [
				msg({ attachments: ["image", "audio", "file"], workflows: [] }),
			],
		});
		expect(
			w.findAll('[data-testid="message-attachment"]').map((a) => a.text()),
		).toEqual(["Image", "Audio", "File"]);
	});

	it("shows no chip row when a message has neither attachments nor workflows", async () => {
		const w = await mountCard({
			messages: [msg({ attachments: [], workflows: [] })],
		});
		expect(w.find('[data-testid="message-attachment"]').exists()).toBe(false);
		expect(w.find('[data-testid="message-workflow"]').exists()).toBe(false);
	});
});
