// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import type { AgentChannel } from "../stores/settings";

const callTool = vi.fn();
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

interface FakeSettings {
	config: { agents: { name: string; channels: AgentChannel[] }[] } | null;
	fetchConfig: ReturnType<typeof vi.fn>;
}
const settings = reactive<FakeSettings>({
	config: null,
	fetchConfig: vi.fn(() => Promise.resolve()),
});
vi.mock("../stores/settings", () => ({ useSettingsStore: () => settings }));

import { useChannelEnabled } from "./useChannelEnabled";
import { useToasts } from "./useToasts";

const { toasts, dismiss } = useToasts();

function channel(c: Partial<AgentChannel>): AgentChannel {
	return { type: "slack", ...c } as AgentChannel;
}

function findChannel(agent: string, name: string) {
	return settings.config?.agents
		.find((a) => a.name === agent)
		?.channels.find((c) => (c.name ?? c.id ?? c.type) === name);
}

beforeEach(() => {
	callTool.mockReset();
	callTool.mockResolvedValue("{}");
	settings.fetchConfig = vi.fn(() => Promise.resolve());
	settings.config = {
		agents: [
			{
				name: "bot",
				channels: [
					channel({ name: "ops", enabled: false }),
					channel({ id: "alerts" }),
				],
			},
		],
	};
});

afterEach(() => {
	for (const t of [...toasts.value]) dismiss(t.id);
});

describe("useChannelEnabled", () => {
	it("enables a channel, calls channel_update and refetches config", async () => {
		const { setChannelEnabled } = useChannelEnabled();

		await expect(setChannelEnabled("bot", "ops", true)).resolves.toBe(true);

		expect(callTool).toHaveBeenCalledWith("channel_update", {
			agent: "bot",
			channel: "ops",
			enabled: true,
		});
		expect(settings.fetchConfig).toHaveBeenCalledTimes(1);
		expect(findChannel("bot", "ops")?.enabled).toBe(true);
		expect(toasts.value).toEqual([]);
	});

	it("flips the store optimistically and reports pending while in flight", async () => {
		let finish!: () => void;
		callTool.mockImplementation(
			() => new Promise<string>((r) => (finish = () => r("{}"))),
		);
		const { setChannelEnabled, isPending } = useChannelEnabled();

		const result = setChannelEnabled("bot", "ops", true);

		expect(findChannel("bot", "ops")?.enabled).toBe(true);
		expect(isPending("bot", "ops")).toBe(true);
		expect(isPending("bot", "alerts")).toBe(false);
		// A second toggle while the first is in flight is refused.
		await expect(setChannelEnabled("bot", "ops", false)).resolves.toBe(false);
		expect(callTool).toHaveBeenCalledTimes(1);

		finish();
		await expect(result).resolves.toBe(true);
		expect(isPending("bot", "ops")).toBe(false);
	});

	it("restores the previous state and shows an error toast on failure", async () => {
		callTool.mockRejectedValue(new Error("server down"));
		const { setChannelEnabled, isPending } = useChannelEnabled();

		await expect(setChannelEnabled("bot", "ops", true)).resolves.toBe(false);

		expect(findChannel("bot", "ops")?.enabled).toBe(false);
		expect(settings.fetchConfig).not.toHaveBeenCalled();
		expect(isPending("bot", "ops")).toBe(false);
		expect(toasts.value.map((t) => [t.message, t.tone])).toEqual([
			["Couldn't enable ops: server down", "error"],
		]);
	});

	it("removes an enabled flag the channel never had when disabling fails", async () => {
		callTool.mockRejectedValue("nope");
		const { setChannelEnabled } = useChannelEnabled();

		await expect(setChannelEnabled("bot", "alerts", false)).resolves.toBe(
			false,
		);

		expect(findChannel("bot", "alerts")).not.toHaveProperty("enabled");
		expect(toasts.value.map((t) => t.message)).toEqual([
			"Couldn't disable alerts: nope",
		]);
	});

	it("still calls the server when the channel is not in the loaded config", async () => {
		settings.config = null;
		const { setChannelEnabled } = useChannelEnabled();

		await expect(setChannelEnabled("bot", "ghost", false)).resolves.toBe(true);
		expect(callTool).toHaveBeenCalledWith("channel_update", {
			agent: "bot",
			channel: "ghost",
			enabled: false,
		});

		callTool.mockRejectedValue(new Error("unknown channel"));
		await expect(setChannelEnabled("other", "ghost", true)).resolves.toBe(
			false,
		);
		expect(toasts.value.map((t) => t.message)).toEqual([
			"Couldn't enable ghost: unknown channel",
		]);
	});
});
