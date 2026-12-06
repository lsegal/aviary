// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, reactive } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import type { AgentChannel } from "../../stores/settings";
import MessagingLogo from "../MessagingLogo.vue";
import TaskEnabledSwitch from "../tasks/TaskEnabledSwitch.vue";
import ChannelCard from "./ChannelCard.vue";
import type { ChannelActivity } from "./channelActivity";

// A channel card shows the channel's type, status, traffic and workflow
// count, links to its chat and settings, and flips it on and off.

const pending = reactive(new Set<string>());
const setChannelEnabled = vi.fn();

vi.mock("../../composables/useChannelEnabled", () => ({
	useChannelEnabled: () => ({
		setChannelEnabled,
		isPending: (agent: string, name: string) => pending.has(`${agent}/${name}`),
	}),
}));

const NOW = Date.parse("2026-12-05T12:00:00Z");

let wrapper: VueWrapper | undefined;

beforeEach(() => {
	pending.clear();
	setChannelEnabled.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function mountCard(
	channel: AgentChannel,
	extra: {
		agent?: string;
		activity?: ChannelActivity;
		workflowCount?: number;
	} = {},
) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/:rest(.*)*",
				component: defineComponent({ render: () => null }),
			},
		],
	});
	await router.push("/");
	await router.isReady();
	wrapper = mount(ChannelCard, {
		props: {
			agent: extra.agent ?? "bot",
			channel,
			activity: extra.activity,
			workflowCount: extra.workflowCount ?? 0,
			now: NOW,
		},
		global: { plugins: [router] },
	});
	await flushPromises();
	return { wrapper, router };
}

const testid = (w: VueWrapper, id: string) => w.get(`[data-testid="${id}"]`);

describe("ChannelCard", () => {
	it("names an enabled channel, its type and links to its chat and settings", async () => {
		const { wrapper } = await mountCard(
			{ type: "slack", name: "team chat", enabled: true },
			{ agent: "my bot", workflowCount: 3 },
		);
		const card = testid(wrapper, "channel-card");
		expect(card.attributes("data-channel")).toBe("team chat");
		expect(card.classes()).not.toContain("opacity-75");

		const link = testid(wrapper, "channel-card-link");
		expect(link.text()).toBe("team chat");
		expect(link.attributes("href")).toBe(
			"/agents/my%20bot/channels/team%20chat",
		);
		expect(wrapper.text()).toContain("Slack");

		const chat = testid(wrapper, "channel-card-chat");
		expect(chat.text()).toBe("Open chat");
		expect(chat.attributes("href")).toBe(
			"/agents/my%20bot/channels/team%20chat",
		);
		expect(chat.find("svg").exists()).toBe(true);

		const settings = testid(wrapper, "channel-card-settings");
		expect(settings.text()).toBe("Settings");
		expect(settings.attributes("href")).toBe(
			"/agents/my%20bot/channels/team%20chat/settings",
		);
		expect(settings.find("svg").exists()).toBe(true);

		const status = testid(wrapper, "channel-card-status");
		expect(status.text()).toBe("Enabled");
		expect(status.classes()).toContain("bg-green-50");
		expect(testid(wrapper, "channel-card-workflows").text()).toBe("3");

		const logo = wrapper.getComponent(MessagingLogo);
		expect(logo.props("name")).toBe("slack");
		expect(logo.props("disabled")).toBe(false);

		const toggle = wrapper.getComponent(TaskEnabledSwitch);
		expect(toggle.props("task")).toBe("team chat");
		expect(toggle.props("enabled")).toBe(true);
		expect(toggle.props("busy")).toBe(false);
	});

	it("treats a channel without an enabled flag as enabled and falls back to its ID", async () => {
		const { wrapper } = await mountCard({ type: "discord", id: " ops " });
		expect(testid(wrapper, "channel-card").attributes("data-channel")).toBe(
			"ops",
		);
		expect(testid(wrapper, "channel-card-status").text()).toBe("Enabled");
		expect(wrapper.getComponent(TaskEnabledSwitch).props("enabled")).toBe(true);
	});

	it("dims a disabled channel and marks it disabled", async () => {
		const { wrapper } = await mountCard({
			type: "slack",
			name: "quiet",
			enabled: false,
		});
		expect(testid(wrapper, "channel-card").classes()).toContain("opacity-75");
		const status = testid(wrapper, "channel-card-status");
		expect(status.text()).toBe("Disabled");
		expect(status.classes()).toContain("bg-gray-100");
		expect(wrapper.getComponent(MessagingLogo).props("disabled")).toBe(true);
		expect(wrapper.getComponent(TaskEnabledSwitch).props("enabled")).toBe(
			false,
		);
	});

	it("shows no logo and the raw type for an unknown channel type", async () => {
		const { wrapper } = await mountCard({ type: "carrier-pigeon" });
		expect(wrapper.findComponent(MessagingLogo).exists()).toBe(false);
		expect(testid(wrapper, "channel-card-link").text()).toBe("carrier-pigeon");
		expect(wrapper.text()).toContain("carrier-pigeon");
	});

	it("shows placeholders while the channel's activity loads", async () => {
		const { wrapper } = await mountCard({ type: "slack", name: "a" });
		const last = testid(wrapper, "channel-card-last-activity");
		expect(last.text()).toBe("…");
		expect(last.attributes("title")).toBeUndefined();
		expect(testid(wrapper, "channel-card-messages").text()).toBe("…");
	});

	it("shows the last activity's age, its full time and the 24h message count", async () => {
		const at = "2026-12-05T11:55:00Z";
		const { wrapper } = await mountCard(
			{ type: "slack", name: "a" },
			{ activity: { last_activity: at, messages_24h: 42, messages: [] } },
		);
		const last = testid(wrapper, "channel-card-last-activity");
		expect(last.text()).toBe("5m ago");
		expect(last.attributes("title")).toBe(new Date(at).toLocaleString());
		expect(testid(wrapper, "channel-card-messages").text()).toBe("42");
	});

	it("says None yet for a channel with no activity", async () => {
		const { wrapper } = await mountCard(
			{ type: "slack", name: "a" },
			{ activity: { messages_24h: 0, messages: [] } },
		);
		const last = testid(wrapper, "channel-card-last-activity");
		expect(last.text()).toBe("None yet");
		expect(last.attributes("title")).toBeUndefined();
		expect(testid(wrapper, "channel-card-messages").text()).toBe("0");
	});

	it("enables and disables the channel from its switch", async () => {
		const { wrapper } = await mountCard(
			{ type: "slack", name: "team", enabled: true },
			{ agent: "bot" },
		);
		const toggle = wrapper.getComponent(TaskEnabledSwitch);
		toggle.vm.$emit("update", false);
		expect(setChannelEnabled).toHaveBeenCalledWith("bot", "team", false);
		toggle.vm.$emit("update", true);
		expect(setChannelEnabled).toHaveBeenLastCalledWith("bot", "team", true);
	});

	it("marks the switch busy while the channel's change is in flight", async () => {
		const { wrapper } = await mountCard(
			{ type: "slack", name: "team" },
			{ agent: "bot" },
		);
		const toggle = wrapper.getComponent(TaskEnabledSwitch);
		pending.add("bot/other");
		await flushPromises();
		expect(toggle.props("busy")).toBe(false);
		pending.add("bot/team");
		await flushPromises();
		expect(toggle.props("busy")).toBe(true);
		pending.delete("bot/team");
		await flushPromises();
		expect(toggle.props("busy")).toBe(false);
	});
});
