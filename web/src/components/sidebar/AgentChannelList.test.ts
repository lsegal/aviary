// @vitest-environment happy-dom
import { flushPromises, type VueWrapper } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick, reactive } from "vue";
import type { Router } from "vue-router";
import type { AgentChannel, AppConfig } from "../../stores/settings";
import AgentChannelList from "./AgentChannelList.vue";
import { mountSidebarList, sidebarRows } from "./testSupport";

// #1833: the sidebar's channel list under an agent. Stores, MCP calls and
// the channel composables are faked; the "…" menu is stubbed to one button
// per action so each test picks an action directly.

const fakes = vi.hoisted(() => ({
	callTool: vi.fn(),
	open: vi.fn(),
	setChannelEnabled: vi.fn(),
	isPending: vi.fn((_agent: string, _channel: string) => false),
	fetchConfig: vi.fn(),
	settings: null as unknown as { config: AppConfig | null },
}));

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool: fakes.callTool }),
}));
vi.mock("../../composables/useChannelDialogs", () => ({
	useChannelDialogs: () => ({ open: fakes.open }),
}));
vi.mock("../../composables/useChannelEnabled", () => ({
	useChannelEnabled: () => ({
		setChannelEnabled: fakes.setChannelEnabled,
		isPending: fakes.isPending,
	}),
}));
vi.mock("../../stores/settings", () => ({
	useSettingsStore: () => fakes.settings,
}));

function config(channels: AgentChannel[]): AppConfig {
	return {
		agents: [
			{ name: "other", channels: [{ type: "slack", name: "elsewhere" }] },
			{ name: "bot", channels },
		],
	} as unknown as AppConfig;
}

let router: Router;

const { rows, row, pick } = sidebarRows("channel");

async function mountChannels(path?: string) {
	let wrapper: VueWrapper;
	({ wrapper, router } = await mountSidebarList(AgentChannelList, { path }));
	return wrapper;
}

beforeEach(() => {
	vi.clearAllMocks();
	fakes.isPending.mockReturnValue(false);
	fakes.callTool.mockResolvedValue("ok");
	fakes.fetchConfig.mockResolvedValue(undefined);
	fakes.settings = reactive({
		config: config([
			{ type: "slack", name: "alpha", enabled: false },
			{ type: "slack", name: "beta" },
			{ type: "signal", id: "gamma id" },
		] as AgentChannel[]),
		fetchConfig: fakes.fetchConfig,
	});
});

describe("AgentChannelList", () => {
	it("lists the agent's channels with disabled ones last", async () => {
		const w = await mountChannels();
		expect(rows(w).map((r) => r.attributes("data-channel"))).toEqual([
			"beta",
			"gamma id",
			"alpha",
		]);
		const links = w.findAll('[data-testid="sidebar-item-link"]');
		expect(links.map((l) => l.attributes("href"))).toEqual([
			"/agents/bot/channels/beta",
			"/agents/bot/channels/gamma%20id",
			"/agents/bot/channels/alpha",
		]);
	});

	it("marks disabled channels and their tooltip", async () => {
		const w = await mountChannels();
		const alpha = row(w, "alpha");
		expect(alpha.attributes("data-disabled")).toBe("true");
		expect(alpha.find('[data-testid="channel-row-disabled"]').exists()).toBe(
			true,
		);
		expect(alpha.get("a").attributes("title")).toBe("Disabled");
		const beta = row(w, "beta");
		expect(beta.attributes("data-disabled")).toBe("false");
		expect(beta.find('[data-testid="channel-row-disabled"]').exists()).toBe(
			false,
		);
		expect(beta.get("a").attributes("title")).toBe("beta");
	});

	it("shows the empty state for an agent without channels", async () => {
		fakes.settings.config = null;
		const w = await mountChannels();
		expect(rows(w)).toHaveLength(0);
		expect(w.text()).toContain("No channels yet");
	});

	it("highlights the channel named in the route, URL-decoded", async () => {
		const w = await mountChannels("/agents/bot/channels/gamma%20id/settings");
		expect(row(w, "gamma id").get("a").classes()).toContain("font-semibold");
		expect(row(w, "beta").get("a").classes()).not.toContain("font-semibold");

		await router.push("/agents/bot");
		await flushPromises();
		expect(w.findAll("a.font-semibold")).toHaveLength(0);
	});

	it("offers Enable or Disable by state and disables it while pending", async () => {
		fakes.isPending.mockImplementation((_a, c) => c === "beta");
		const w = await mountChannels();
		const toggle = (name: string) =>
			row(w, name).get('button[data-action="toggle"]');
		expect(toggle("alpha").text()).toBe("Enable");
		expect(toggle("alpha").attributes("disabled")).toBeUndefined();
		expect(toggle("beta").text()).toBe("Disable");
		expect(toggle("beta").attributes("disabled")).toBeDefined();
		expect(
			row(w, "beta")
				.findAll("button[data-action]")
				.map((b) => b.attributes("data-action")),
		).toEqual([
			"toggle",
			"rename",
			"settings",
			"move-up",
			"move-down",
			"delete",
		]);
		expect(
			row(w, "beta")
				.get('button[data-action="delete"]')
				.attributes("data-danger"),
		).toBe("true");
		expect(fakes.isPending).toHaveBeenCalledWith("bot", "beta");
	});

	it("toggles a channel to the opposite state", async () => {
		const w = await mountChannels();
		await pick(w, "alpha", "toggle");
		expect(fakes.setChannelEnabled).toHaveBeenLastCalledWith(
			"bot",
			"alpha",
			true,
		);
		await pick(w, "beta", "toggle");
		expect(fakes.setChannelEnabled).toHaveBeenLastCalledWith(
			"bot",
			"beta",
			false,
		);
	});

	it("opens the channel's settings", async () => {
		const w = await mountChannels();
		await pick(w, "gamma id", "settings");
		expect(router.currentRoute.value.fullPath).toBe(
			"/agents/bot/channels/gamma%20id/settings",
		);
	});

	it("opens the delete dialog", async () => {
		const w = await mountChannels();
		await pick(w, "beta", "delete");
		expect(fakes.open).toHaveBeenCalledWith({
			mode: "remove",
			agent: "bot",
			channel: "beta",
		});
	});

	describe("inline rename", () => {
		async function startRename(w: VueWrapper, name: string) {
			await pick(w, name, "rename");
			return w.get('[data-testid="channel-rename-input"]');
		}

		it("focuses and selects the name after the menu closes", async () => {
			vi.useFakeTimers();
			const w = await mountChannels();
			await pick(w, "beta", "rename");
			const input = w.get<HTMLInputElement>(
				'[data-testid="channel-rename-input"]',
			);
			expect(input.element.value).toBe("beta");
			expect(input.attributes("aria-label")).toBe("Rename beta");
			const focus = vi.spyOn(input.element, "focus");
			const select = vi.spyOn(input.element, "select");
			expect(focus).not.toHaveBeenCalled();
			vi.runAllTimers();
			expect(focus).toHaveBeenCalled();
			expect(select).toHaveBeenCalled();
		});

		it("starts on double-click of the link", async () => {
			const w = await mountChannels();
			await row(w, "beta").get("a").trigger("dblclick");
			await nextTick();
			expect(
				w.get<HTMLInputElement>('[data-testid="channel-rename-input"]').element
					.value,
			).toBe("beta");
		});

		it("saves on Enter and refreshes the config", async () => {
			const w = await mountChannels("/agents/bot/channels/alpha");
			const input = await startRename(w, "beta");
			await input.setValue("  delta  ");
			await input.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(fakes.callTool).toHaveBeenCalledWith("channel_rename", {
				agent: "bot",
				channel: "beta",
				new_name: "delta",
			});
			expect(fakes.fetchConfig).toHaveBeenCalledTimes(1);
			expect(w.find('[data-testid="channel-rename-input"]').exists()).toBe(
				false,
			);
			// A channel that isn't showing leaves the route alone.
			expect(router.currentRoute.value.fullPath).toBe(
				"/agents/bot/channels/alpha",
			);
		});

		it("cancels on Escape without saving", async () => {
			const w = await mountChannels();
			const input = await startRename(w, "beta");
			await input.setValue("delta");
			await input.trigger("keydown", { key: "Escape" });
			await flushPromises();
			expect(w.find('[data-testid="channel-rename-input"]').exists()).toBe(
				false,
			);
			expect(fakes.callTool).not.toHaveBeenCalled();
		});

		it.each([
			["blank", "   "],
			["unchanged", " beta "],
		])("does nothing for a %s name", async (_label, value) => {
			const w = await mountChannels();
			const input = await startRename(w, "beta");
			await input.setValue(value);
			await input.trigger("blur");
			await flushPromises();
			expect(w.find('[data-testid="channel-rename-input"]').exists()).toBe(
				false,
			);
			expect(fakes.callTool).not.toHaveBeenCalled();
			expect(fakes.fetchConfig).not.toHaveBeenCalled();
		});

		it("saves only once when Enter is followed by blur", async () => {
			const w = await mountChannels();
			const input = await startRename(w, "beta");
			await input.setValue("delta");
			await input.trigger("keydown", { key: "Enter" });
			await input.trigger("blur");
			await flushPromises();
			expect(fakes.callTool).toHaveBeenCalledTimes(1);
		});

		it.each([
			[
				"conversation",
				"/agents/bot/channels/gamma%20id",
				"/agents/bot/channels/new%20name",
			],
			[
				"settings",
				"/agents/bot/channels/gamma%20id/settings",
				"/agents/bot/channels/new%20name/settings",
			],
		])("follows the renamed channel's %s", async (_label, from, to) => {
			const w = await mountChannels(from);
			const input = await startRename(w, "gamma id");
			await input.setValue("new name");
			await input.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(fakes.fetchConfig).toHaveBeenCalled();
			expect(router.currentRoute.value.fullPath).toBe(to);
		});

		it("logs a failed rename and keeps the route", async () => {
			const error = vi.spyOn(console, "error").mockImplementation(() => {});
			const failure = new Error("nope");
			fakes.callTool.mockRejectedValue(failure);
			const w = await mountChannels("/agents/bot/channels/beta");
			const input = await startRename(w, "beta");
			await input.setValue("delta");
			await input.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(error).toHaveBeenCalledWith("Failed to rename channel", failure);
			expect(fakes.fetchConfig).not.toHaveBeenCalled();
			expect(router.currentRoute.value.fullPath).toBe(
				"/agents/bot/channels/beta",
			);
		});
	});
});
