// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AgentChannel, AgentTask, AppConfig } from "../stores/settings";
import ChannelView from "./ChannelView.vue";

// #1831: ChannelView shows an agent's channels overview, or one channel's
// conversation. Its composables and store are replaced by fakes and its
// heavy children by stubs, so the tests drive routing, session loading and
// the header actions.

const m = vi.hoisted(() => ({
	callTool: null as unknown as (
		name: string,
		args: Record<string, unknown>,
	) => Promise<string>,
	openChannelDialog: null as unknown as (arg: unknown) => void,
	statusOf: null as unknown as (name: string) => unknown,
	statusAgent: null as unknown as { value: string },
	settings: null as unknown as { config: AppConfig | null },
}));

vi.mock("../composables/useMCP", () => ({
	useMCP: () => ({ callTool: m.callTool }),
}));
vi.mock("../composables/useChannelDialogs", () => ({
	useChannelDialogs: () => ({ open: m.openChannelDialog }),
}));
vi.mock("../composables/useWorkflowStatus", () => ({
	useWorkflowStatus: (agent: { value: string }) => {
		m.statusAgent = agent;
		return { statusOf: m.statusOf };
	},
}));
vi.mock("../stores/settings", async (orig) => ({
	...(await orig<typeof import("../stores/settings")>()),
	useSettingsStore: () => m.settings,
}));

const AppLayoutStub = defineComponent({
	setup:
		(_, { slots }) =>
		() =>
			h("div", [
				h("span", { "data-testid": "icon-slot" }, slots["header-icon"]?.()),
				h("header", { "data-testid": "status-slot" }, [
					slots["header-status"]?.(),
					slots.header?.(),
				]),
				h(
					"nav",
					{ "data-testid": "actions-slot" },
					slots["header-actions"]?.(),
				),
				h("main", slots.default?.()),
			]),
});
const ChatViewStub = defineComponent({
	name: "ChatView",
	props: { agent: String, session: String },
	setup: (props) => () =>
		h(
			"div",
			{ "data-testid": "chat-stub-inner" },
			`${props.agent}:${props.session}`,
		),
});
const ChannelsOverviewStub = defineComponent({
	name: "ChannelsOverview",
	props: {
		agent: String,
		channels: Array,
		workflows: Array,
		statusOf: Function,
	},
	setup: () => () => h("div", { "data-testid": "overview-stub" }),
});
const WorkflowStripStub = defineComponent({
	name: "WorkflowStrip",
	props: { agent: String, workflows: Array, statusOf: Function },
	setup: () => () => h("div", { "data-testid": "strip-stub" }),
});
const AddWorkflowMenuStub = defineComponent({
	name: "AddWorkflowMenu",
	props: { agent: String, channels: Array },
	setup: () => () => h("div", { "data-testid": "add-workflow-stub" }),
});
const AppSelectStub = defineComponent({
	name: "AppSelect",
	props: { modelValue: String, options: Array },
	emits: ["update:modelValue"],
	setup: (props) => () =>
		h(
			"div",
			{ "data-testid": "select-stub", "data-value": props.modelValue },
			(props.options as { value: string; label: string }[]).map((o) =>
				h("span", { "data-option": o.value }, o.label),
			),
		),
});

function setConfig(channels: AgentChannel[], tasks: AgentTask[] = []) {
	m.settings.config = {
		agents: [{ name: "bot", channels, tasks }],
	} as unknown as AppConfig;
}

const slack: AgentChannel = {
	type: "slack",
	id: "s1",
	name: "Team",
	deliver_to: "#general",
};
const ownSession = {
	id: "own-1",
	agent_id: "bot",
	created_at: "2026-11-01T00:00:00Z",
	own: true,
};
const received = {
	id: "recv-1",
	agent_id: "bot",
	title: "Support thread",
	created_at: "2026-11-02T00:00:00Z",
	own: false,
};

let wrapper: VueWrapper | null = null;
let router: Router;
let sessionsResult: () => Promise<string>;

beforeEach(() => {
	sessionsResult = () => Promise.resolve(JSON.stringify([ownSession]));
	m.callTool = vi.fn((name: string) =>
		name === "channel_sessions"
			? sessionsResult()
			: Promise.reject(new Error(`unexpected tool ${name}`)),
	);
	m.openChannelDialog = vi.fn();
	m.statusOf = vi.fn(() => ({ activity: "idle" }));
	m.settings = reactive({ config: null as AppConfig | null });
	setConfig([slack]);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

async function render(path: string) {
	const Empty = { render: () => null };
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/agents/:agent/channels", component: Empty },
			{ path: "/agents/:agent/channels/:channel", component: Empty },
			{ path: "/:rest(.*)*", component: Empty },
		],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(ChannelView, {
		global: {
			plugins: [router],
			stubs: {
				AppLayout: AppLayoutStub,
				ChatView: ChatViewStub,
				ChannelsOverview: ChannelsOverviewStub,
				WorkflowStrip: WorkflowStripStub,
				AddWorkflowMenu: AddWorkflowMenuStub,
				AppSelect: AppSelectStub,
			},
		},
	});
	await flushPromises();
	return wrapper;
}

describe("ChannelView overview", () => {
	it("shows the agent's channels and workflows without loading sessions", async () => {
		const wf = { name: "wf", prompt: "p", trigger: "message" };
		const scheduled = { name: "daily", prompt: "p", schedule: "0 9 * * *" };
		setConfig([slack], [wf, scheduled] as unknown as AgentTask[]);
		const w = await render("/agents/bot/channels");

		const overview = w.findComponent(ChannelsOverviewStub);
		expect(overview.exists()).toBe(true);
		expect(overview.props("agent")).toBe("bot");
		expect(overview.props("channels")).toEqual([slack]);
		expect(
			(overview.props("workflows") as AgentTask[]).map((t) => t.name),
		).toEqual(["wf"]);
		expect(overview.props("statusOf")).toBe(m.statusOf);
		expect(m.statusAgent.value).toBe("bot");
		expect(w.find('[data-testid="channel-chat"]').exists()).toBe(false);
		expect(w.find('[data-testid="channel-missing"]').exists()).toBe(false);
		expect(m.callTool).not.toHaveBeenCalled();
	});

	it("offers adding a workflow and a channel", async () => {
		const w = await render("/agents/bot/channels");

		const menu = w.findComponent(AddWorkflowMenuStub);
		expect(menu.props("agent")).toBe("bot");
		expect(menu.props("channels")).toEqual([slack]);

		await w.get('[data-testid="channels-add"]').trigger("click");
		expect(m.openChannelDialog).toHaveBeenCalledWith({
			mode: "create",
			agent: "bot",
		});
	});

	it("treats a missing config or agent as having no channels", async () => {
		m.settings.config = null;
		const w = await render("/agents/bot/channels");
		expect(w.findComponent(ChannelsOverviewStub).props("channels")).toEqual([]);
		expect(w.findComponent(ChannelsOverviewStub).props("workflows")).toEqual(
			[],
		);

		w.unmount();
		setConfig([slack]);
		const other = await render("/agents/ghost/channels");
		expect(other.findComponent(ChannelsOverviewStub).props("channels")).toEqual(
			[],
		);
	});
});

describe("ChannelView channel", () => {
	it("matches the channel name case-insensitively and opens its first session", async () => {
		const w = await render("/agents/bot/channels/tEaM");

		expect(m.callTool).toHaveBeenCalledWith("channel_sessions", {
			agent: "bot",
			channel: "Team",
		});
		expect(w.get('[data-testid="channel-chat"]').text()).toBe("bot:own-1");
		expect(w.get('[data-testid="channel-state"]').text()).toBe("Enabled");
		expect(
			w.get('[data-testid="channel-state"]').attributes("data-enabled"),
		).toBe("true");
		expect(w.get('[data-testid="channel-detail"]').text()).toBe(
			"Slack · delivers to #general",
		);
		expect(w.get('[data-testid="icon-slot"]').find("svg, img").exists()).toBe(
			true,
		);
		expect(
			w.get('[data-testid="channel-settings-link"]').attributes("href"),
		).toBe("/agents/bot/channels/Team/settings");
		expect(w.findComponent(WorkflowStripStub).exists()).toBe(true);
		expect(w.findComponent(ChannelsOverviewStub).exists()).toBe(false);
		expect(w.find('[data-testid="channels-add"]').exists()).toBe(false);
		// One session needs no picker.
		expect(w.findComponent(AppSelectStub).exists()).toBe(false);
	});

	it("passes the channel's workflows to the strip", async () => {
		const watching = {
			name: "watch",
			prompt: "p",
			trigger: "message",
			channel: "Team",
		};
		const elsewhere = {
			name: "other",
			prompt: "p",
			trigger: "message",
			channel: "Elsewhere",
		};
		setConfig([slack], [watching, elsewhere] as unknown as AgentTask[]);
		const w = await render("/agents/bot/channels/team");
		const names = (
			w.findComponent(WorkflowStripStub).props("workflows") as AgentTask[]
		).map((t) => t.name);
		expect(names).toEqual(["watch"]);
	});

	it("shows a disabled channel of an unknown type without a logo", async () => {
		setConfig([{ type: "custom", id: "c1", enabled: false }]);
		const w = await render("/agents/bot/channels/C1");

		const state = w.get('[data-testid="channel-state"]');
		expect(state.text()).toBe("Disabled");
		expect(state.attributes("data-enabled")).toBe("false");
		expect(w.get('[data-testid="channel-detail"]').text()).toContain(
			"· disabled",
		);
		expect(w.get('[data-testid="channel-detail"]').text()).not.toContain(
			"delivers to",
		);
		expect(w.get('[data-testid="icon-slot"]').element.children).toHaveLength(0);
	});

	it("reports an unknown channel without loading sessions", async () => {
		const w = await render("/agents/bot/channels/nope");

		expect(w.get('[data-testid="channel-missing"]').text()).toBe(
			"No channel named nope.",
		);
		expect(w.findComponent(ChannelsOverviewStub).exists()).toBe(false);
		expect(w.find('[data-testid="channel-state"]').exists()).toBe(false);
		expect(m.callTool).not.toHaveBeenCalled();
	});

	it("labels own and received sessions and switches on selection", async () => {
		const untitled = { ...received, id: "recv-2", title: "", name: "dm" };
		const bare = { ...received, id: "recv-3", title: undefined };
		sessionsResult = () =>
			Promise.resolve(JSON.stringify([ownSession, received, untitled, bare]));
		const w = await render("/agents/bot/channels/team");

		const select = w.findComponent(AppSelectStub);
		expect(select.props("modelValue")).toBe("own-1");
		expect(select.props("options")).toEqual([
			{ value: "own-1", label: "Channel conversation" },
			{ value: "recv-1", label: "Support thread" },
			{ value: "recv-2", label: "dm" },
			{ value: "recv-3", label: "recv-3" },
		]);

		select.vm.$emit("update:modelValue", "recv-1");
		await flushPromises();
		expect(w.get('[data-testid="channel-chat"]').text()).toBe("bot:recv-1");
	});

	it("shows no conversation when the channel has no sessions", async () => {
		sessionsResult = () => Promise.resolve("null");
		const w = await render("/agents/bot/channels/team");

		expect(w.find('[data-testid="channel-chat"]').exists()).toBe(false);
		expect(w.find('[role="alert"]').exists()).toBe(false);
		expect(w.findComponent(AppSelectStub).exists()).toBe(false);
	});

	it("shows the error when loading sessions fails", async () => {
		sessionsResult = () => Promise.reject(new Error("boom"));
		const w = await render("/agents/bot/channels/team");

		expect(w.get('[role="alert"]').text()).toBe("boom");
		expect(w.find('[data-testid="channel-chat"]').exists()).toBe(false);
	});

	it("shows a non-Error failure as text", async () => {
		sessionsResult = () => Promise.reject("offline");
		const w = await render("/agents/bot/channels/team");

		expect(w.get('[role="alert"]').text()).toBe("offline");
	});

	it("reloads sessions when the route moves to another channel", async () => {
		setConfig([slack, { type: "discord", id: "d1", name: "Gamers" }]);
		const w = await render("/agents/bot/channels/team");
		expect(m.callTool).toHaveBeenCalledTimes(1);

		sessionsResult = () =>
			Promise.resolve(JSON.stringify([{ ...ownSession, id: "own-2" }]));
		await router.push("/agents/bot/channels/gamers");
		await flushPromises();

		expect(m.callTool).toHaveBeenCalledTimes(2);
		expect(m.callTool).toHaveBeenLastCalledWith("channel_sessions", {
			agent: "bot",
			channel: "Gamers",
		});
		expect(w.get('[data-testid="channel-chat"]').text()).toBe("bot:own-2");
	});

	it("reloads when the channel's ID or type changes", async () => {
		await render("/agents/bot/channels/team");
		expect(m.callTool).toHaveBeenCalledTimes(1);

		setConfig([{ ...slack, id: "s2" }]);
		await flushPromises();
		expect(m.callTool).toHaveBeenCalledTimes(2);

		setConfig([{ ...slack, id: "s2", type: "discord" }]);
		await flushPromises();
		expect(m.callTool).toHaveBeenCalledTimes(3);
		expect(m.callTool).toHaveBeenLastCalledWith("channel_sessions", {
			agent: "bot",
			channel: "Team",
		});
	});

	it("clears the conversation when the channel disappears", async () => {
		const w = await render("/agents/bot/channels/team");
		expect(w.find('[data-testid="channel-chat"]').exists()).toBe(true);

		setConfig([]);
		await flushPromises();
		expect(w.find('[data-testid="channel-chat"]').exists()).toBe(false);
		expect(w.find('[data-testid="channel-missing"]').exists()).toBe(true);
		expect(m.callTool).toHaveBeenCalledTimes(1);
	});
});
