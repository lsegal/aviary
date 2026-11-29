// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import type { WorkflowStatus } from "../../composables/useWorkflowStatus";
import type { AgentChannel, AgentTask } from "../../stores/settings";
import ChannelsOverview from "./ChannelsOverview.vue";
import type { ChannelActivity, ChannelMessage } from "./channelActivity";

const callTool =
	vi.fn<(name: string, args: Record<string, unknown>) => Promise<string>>();
const open = vi.fn();

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));
vi.mock("../../composables/useChannelDialogs", () => ({
	useChannelDialogs: () => ({ open }),
}));

// Stubs that render the props the overview passes, so tests can read them.
const StatCard = defineComponent({
	props: ["label", "value", "caption", "tone", "pulse"],
	setup: (p) => () =>
		h("div", { "data-pulse": String(Boolean(p.pulse)) }, [
			h("span", { class: "value" }, String(p.value)),
			h("span", { class: "caption" }, p.caption),
		]),
});
const ChannelCard = defineComponent({
	props: ["agent", "channel", "activity", "workflowCount", "now"],
	setup: (p) => () =>
		h("div", {
			"data-testid": "channel-card",
			"data-workflows": p.workflowCount,
			"data-now": p.now,
			"data-loaded": String(Boolean(p.activity)),
		}),
});
const ChannelMessagesCard = defineComponent({
	props: ["agent", "channel", "messages", "loading", "filtered", "now"],
	setup: (p) => () =>
		h(
			"div",
			{
				"data-testid": "messages-card",
				"data-loading": String(p.loading),
				"data-filtered": String(p.filtered),
			},
			(p.messages as ChannelMessage[]).map((m) => h("p", m.text)),
		),
});
const WorkflowCard = defineComponent({
	props: ["agent", "workflow", "status", "wide"],
	setup: (p) => () =>
		h(
			"div",
			{ "data-testid": "workflow-card", "data-activity": p.status.activity },
			(p.workflow as AgentTask).name,
		),
});
const AddWorkflowMenu = defineComponent({
	props: { agent: String, channels: Array, primary: Boolean },
	setup: (p) => () =>
		h("div", {
			"data-testid": "add-workflow",
			"data-primary": String(Boolean(p.primary)),
		}),
});

const wrappers: VueWrapper[] = [];

function mountOverview(props: {
	channels: AgentChannel[];
	workflows?: AgentTask[];
	statusOf?: (name: string) => WorkflowStatus;
	agent?: string;
}) {
	const w = mount(ChannelsOverview, {
		props: {
			agent: props.agent ?? "bot",
			channels: props.channels,
			workflows: props.workflows ?? [],
			statusOf:
				props.statusOf ?? (() => ({ activity: "idle" }) as WorkflowStatus),
		},
		global: {
			stubs: {
				StatCard,
				ChannelCard,
				ChannelMessagesCard,
				WorkflowCard,
				AddWorkflowMenu,
			},
		},
	});
	wrappers.push(w);
	return w;
}

function activity(over: Partial<ChannelActivity> = {}): string {
	return JSON.stringify({ messages_24h: 0, messages: [], ...over });
}

function msg(text: string, over: Partial<ChannelMessage> = {}): ChannelMessage {
	return { entry: "e", text, timestamp: "2026-11-29T10:00:00Z", ...over };
}

const stat = (w: VueWrapper, id: string) => ({
	value: w.find(`[data-testid="${id}"] .value`).text(),
	caption: w.find(`[data-testid="${id}"] .caption`).text(),
});

beforeEach(() => {
	callTool.mockReset();
	open.mockReset();
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
});

describe("ChannelsOverview", () => {
	it("shows empty states and opens the create dialog with no channels or workflows", async () => {
		const w = mountOverview({ channels: [] });
		await flushPromises();

		expect(callTool).not.toHaveBeenCalled();
		expect(w.text()).toContain("Channels connect bot to Slack");
		expect(w.find('[data-testid="channels-empty"]').exists()).toBe(true);
		expect(w.find('[data-testid="workflows-empty"]').exists()).toBe(true);
		expect(
			w.find('[data-testid="add-workflow"]').attributes("data-primary"),
		).toBe("true");
		expect(w.find('[data-testid="channels-overview-recent"]').exists()).toBe(
			false,
		);
		expect(stat(w, "stat-channels")).toEqual({
			value: "0",
			caption: "0 enabled",
		});
		expect(stat(w, "stat-messages")).toEqual({
			value: "0",
			caption: "no messages yet",
		});

		await w.find('[data-testid="channels-empty-add"]').trigger("click");
		expect(open).toHaveBeenCalledWith({ mode: "create", agent: "bot" });
	});

	it("loads each channel's activity in turn and summarizes it", async () => {
		vi.useFakeTimers({ toFake: ["Date"] });
		vi.setSystemTime(new Date("2026-11-29T12:00:00Z"));
		callTool.mockImplementation(async (_n, args) =>
			args.channel === "slack-main"
				? activity({
						messages_24h: 3,
						last_activity: "2026-11-29T11:55:00Z",
						messages: [msg("first"), msg("second")],
					})
				: activity({ messages_24h: 2, last_activity: "2026-11-29T10:00:00Z" }),
		);
		const w = mountOverview({
			channels: [
				{ type: "slack", name: "slack-main" },
				{ type: "discord", id: "disc", enabled: false },
			],
			workflows: [{ name: "w", channel: "slack-main" }],
		});
		expect(stat(w, "stat-messages").value).toBe("…");
		await flushPromises();

		expect(callTool.mock.calls).toEqual([
			["channel_activity", { agent: "bot", channel: "slack-main", limit: 5 }],
			["channel_activity", { agent: "bot", channel: "disc", limit: 5 }],
		]);
		expect(stat(w, "stat-channels")).toEqual({
			value: "2",
			caption: "1 enabled",
		});
		expect(stat(w, "stat-messages")).toEqual({
			value: "5",
			caption: "last 5m ago",
		});
		const cards = w.findAll('[data-testid="channel-card"]');
		expect(cards.map((c) => c.attributes("data-workflows"))).toEqual([
			"1",
			"0",
		]);
		expect(cards.every((c) => c.attributes("data-loaded") === "true")).toBe(
			true,
		);
		const lists = w.findAll('[data-testid="messages-card"]');
		// Newest first.
		expect(lists[0].findAll("p").map((p) => p.text())).toEqual([
			"second",
			"first",
		]);
		expect(lists[0].attributes("data-loading")).toBe("false");

		await w.find('[data-testid="channel-card-add"]').trigger("click");
		expect(open).toHaveBeenCalledWith({ mode: "create", agent: "bot" });
	});

	it("treats a failed or malformed load as a channel with no traffic", async () => {
		callTool
			.mockRejectedValueOnce(new Error("offline"))
			.mockResolvedValueOnce(JSON.stringify({ messages: "nope" }));
		const w = mountOverview({
			channels: [
				{ type: "slack", name: "a" },
				{ type: "signal", name: "b" },
			],
		});
		await flushPromises();

		expect(stat(w, "stat-messages")).toEqual({
			value: "0",
			caption: "no messages yet",
		});
		const lists = w.findAll('[data-testid="messages-card"]');
		expect(lists).toHaveLength(2);
		for (const l of lists) {
			expect(l.attributes("data-loading")).toBe("false");
			expect(l.findAll("p")).toHaveLength(0);
		}
	});

	it("filters recent messages by text, sender, conversation and workflow", async () => {
		callTool.mockResolvedValue(
			activity({
				messages: [
					msg("Deploy done", { sender: "Ann" }),
					msg("hello", { sender: "Bob", conversation: "Ops Room" }),
					msg("ping", { workflows: ["Triage"] }),
				],
			}),
		);
		const w = mountOverview({ channels: [{ type: "slack", name: "s" }] });
		await flushPromises();
		const list = () => w.find('[data-testid="messages-card"]');
		const texts = () =>
			list()
				.findAll("p")
				.map((p) => p.text());
		const input = w.find('[data-testid="channels-overview-search"]');

		expect(texts()).toEqual(["ping", "hello", "Deploy done"]);
		expect(list().attributes("data-filtered")).toBe("false");

		await input.setValue("  DEPLOY ");
		expect(texts()).toEqual(["Deploy done"]);
		expect(list().attributes("data-filtered")).toBe("true");
		await input.setValue("bob");
		expect(texts()).toEqual(["hello"]);
		await input.setValue("ops");
		expect(texts()).toEqual(["hello"]);
		await input.setValue("triage");
		expect(texts()).toEqual(["ping"]);
		await input.setValue("zzz");
		expect(texts()).toEqual([]);
		await input.setValue("   ");
		expect(texts()).toHaveLength(3);
		expect(list().attributes("data-filtered")).toBe("false");
	});

	it("sorts workflows enabled first by name and counts running ones", async () => {
		const running = new Set(["beta", "alpha"]);
		const w = mountOverview({
			channels: [],
			workflows: [
				{ name: "gamma", enabled: false },
				{ name: "beta" },
				{ name: "alpha" },
			],
			statusOf: (n) =>
				({ activity: running.has(n) ? "running" : "idle" }) as WorkflowStatus,
		});
		await flushPromises();

		expect(
			w.findAll('[data-testid="workflow-card"]').map((c) => c.text()),
		).toEqual(["alpha", "beta", "gamma"]);
		expect(w.find('[data-testid="workflows-empty"]').exists()).toBe(false);
		expect(
			w.find('[data-testid="add-workflow"]').attributes("data-primary"),
		).toBe("false");
		expect(stat(w, "stat-workflows")).toEqual({
			value: "3",
			caption: "2 active",
		});
		expect(stat(w, "stat-running")).toEqual({
			value: "2",
			caption: "workflows running",
		});
		expect(
			w.find('[data-testid="stat-running"]').attributes("data-pulse"),
		).toBe("true");

		running.delete("beta");
		await w.setProps({ workflows: [{ name: "alpha" }] });
		expect(stat(w, "stat-running")).toEqual({
			value: "1",
			caption: "workflow running",
		});
		running.clear();
		await w.setProps({ workflows: [{ name: "alpha" }, { name: "beta" }] });
		expect(stat(w, "stat-running").value).toBe("0");
		expect(
			w.find('[data-testid="stat-running"]').attributes("data-pulse"),
		).toBe("false");
	});

	it("reloads activity when the agent or channel list changes", async () => {
		callTool.mockResolvedValue(activity({ messages_24h: 1 }));
		const w = mountOverview({ channels: [{ type: "slack", name: "a" }] });
		await flushPromises();
		expect(callTool).toHaveBeenCalledTimes(1);

		await w.setProps({ agent: "other" });
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith("channel_activity", {
			agent: "other",
			channel: "a",
			limit: 5,
		});
		expect(w.text()).toContain("Channels connect other to");

		callTool.mockReturnValue(new Promise(() => {}));
		await w.setProps({ channels: [{ type: "slack", name: "b" }] });
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith("channel_activity", {
			agent: "other",
			channel: "b",
			limit: 5,
		});
		// Old activity is cleared while the new channel loads.
		expect(stat(w, "stat-messages").value).toBe("…");
		expect(
			w.find('[data-testid="messages-card"]').attributes("data-loading"),
		).toBe("true");
		expect(
			w.find('[data-testid="channel-card"]').attributes("data-loaded"),
		).toBe("false");
	});

	it("ticks the relative-time clock every 30 seconds and stops on unmount", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-11-29T12:00:00Z"));
		callTool.mockResolvedValue(
			activity({ last_activity: "2026-11-29T11:59:00Z" }),
		);
		const clear = vi.spyOn(globalThis, "clearInterval");
		const w = mountOverview({ channels: [{ type: "slack", name: "a" }] });
		await flushPromises();
		const now = () =>
			Number(w.find('[data-testid="channel-card"]').attributes("data-now"));
		const start = now();
		expect(stat(w, "stat-messages").caption).toBe("last 1m ago");

		await vi.advanceTimersByTimeAsync(29_999);
		expect(now()).toBe(start);
		await vi.advanceTimersByTimeAsync(1);
		expect(now()).toBe(start + 30_000);
		await vi.advanceTimersByTimeAsync(90_000);
		expect(now()).toBe(start + 120_000);
		expect(stat(w, "stat-messages").caption).toBe("last 3m ago");

		expect(vi.getTimerCount()).toBe(1);
		w.unmount();
		wrappers.splice(wrappers.indexOf(w), 1);
		expect(clear).toHaveBeenCalled();
		expect(vi.getTimerCount()).toBe(0);
		clear.mockRestore();
	});
});
