import { expect, type Page } from "@playwright/test";
import type { AviaryServer } from "./aviaryServer";
import { MCPClient } from "./mcpClient";

// bot's channels against a real server (aviaryServer.ts): what aviary.yaml
// holds for them, their sessions, YAML to seed them with, and their pages.

/** An Allow From entry of a channel in aviary.yaml. */
export interface AllowFrom {
	enabled?: boolean;
	from?: string;
	allowed_groups?: string;
	mention_prefixes?: string[];
	exclude_prefixes?: string[];
	respond_to_mentions?: boolean;
	mention_prefix_group_only?: boolean;
	restrict_tools?: string[];
}

/** A channel in aviary.yaml. */
export interface Channel {
	type: string;
	id: string;
	name?: string;
	enabled?: boolean;
	url?: string;
	token?: string;
	deliver_to?: string;
	group_chat_history?: number;
	allow_from?: AllowFrom[];
}

/** One of a channel's sessions, from channel_sessions. */
export interface ChannelSession {
	id: string;
	name?: string;
	own: boolean;
}

/** bot's channels as aviary.yaml holds them, through config_get. */
export async function savedChannels(aviary: AviaryServer): Promise<Channel[]> {
	const cfg = JSON.parse(
		await new MCPClient(aviary).callTool("config_get"),
	) as { agents?: { name: string; channels?: Channel[] }[] };
	return cfg.agents?.find((a) => a.name === "bot")?.channels ?? [];
}

/** bot's saved channel called name, or with ID name when it has no name. */
export async function savedChannel(
	aviary: AviaryServer,
	name: string,
): Promise<Channel | undefined> {
	return (await savedChannels(aviary)).find((c) => (c.name || c.id) === name);
}

/** The channel's sessions, once the server has started its channels. */
export async function channelSessions(
	aviary: AviaryServer,
	channel: string,
): Promise<ChannelSession[]> {
	let sessions: ChannelSession[] = [];
	await expect(async () => {
		sessions = JSON.parse(
			await new MCPClient(aviary).callTool("channel_sessions", {
				agent: "bot",
				channel,
			}),
		) as ChannelSession[];
	}).toPass({ timeout: 15_000 });
	return sessions;
}

/** bot's channels for aviaryYaml, each a YAML flow mapping. */
export const channelYaml = (channels: string[]) =>
	`    channels:\n${channels.map((c) => `      - ${c}\n`).join("")}`;

/** The URL of the chat of bot's channel called name. */
export const channelURL = (aviary: AviaryServer, name: string) =>
	`${aviary.url}/agents/bot/channels/${encodeURIComponent(name)}`;

/** Opens the settings of bot's channel called name, ready to save. */
export async function openSettings(
	page: Page,
	aviary: AviaryServer,
	name: string,
) {
	await page.goto(`${channelURL(aviary, name)}/settings`);
	await expect(page.getByTestId("channel-settings-tabs")).toBeVisible();
	await expect(
		page.getByRole("button", { name: "Save Changes" }),
	).toBeEnabled();
}
