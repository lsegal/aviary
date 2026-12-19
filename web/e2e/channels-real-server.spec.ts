import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import {
	type AviaryServer,
	readAviaryYaml,
	test,
} from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";

// The Channels page against a real server (#3055): adding channels whose
// derived IDs differ from another's only in case (#3053), channel changes
// made at the same time (#3054), quick Enable toggles on the overview,
// names with URL characters, and overlong names (#3060). The page has mocked tests in
// scenarios/channels*.component.test.ts, and internal/mcp/channel_tools_test.go
// covers the tools, on case-insensitive filesystems too.

test.use({ viewport: { width: 1280, height: 900 } });

interface Channel {
	type: string;
	id: string;
	name?: string;
	enabled?: boolean;
}

interface ChannelSession {
	id: string;
	name?: string;
	own: boolean;
}

/** bot's channels as aviary.yaml holds them, through config_get. */
async function savedChannels(aviary: AviaryServer): Promise<Channel[]> {
	const cfg = JSON.parse(
		await new MCPClient(aviary).callTool("config_get"),
	) as {
		agents?: { name: string; channels?: Channel[] }[];
	};
	return cfg.agents?.find((a) => a.name === "bot")?.channels ?? [];
}

const nameOf = (ch: Channel) => ch.name || ch.id || ch.type;

const savedNames = async (aviary: AviaryServer) =>
	(await savedChannels(aviary)).map(nameOf).sort();

async function channelSessions(
	aviary: AviaryServer,
	channel: string,
): Promise<ChannelSession[]> {
	return JSON.parse(
		await new MCPClient(aviary).callTool("channel_sessions", {
			agent: "bot",
			channel,
		}),
	) as ChannelSession[];
}

/**
 * The configured channel ID each of bot's channel sessions delivers through,
 * from the sessions' .channels.json files.
 */
async function sessionChannelIDs(aviary: AviaryServer): Promise<string[]> {
	const dir = path.join(aviary.agentDir, "sessions");
	const files = (await readdir(dir)).filter((f) =>
		f.endsWith(".channels.json"),
	);
	const ids = await Promise.all(
		files.map(async (f) => {
			const data = JSON.parse(await readFile(path.join(dir, f), "utf8")) as {
				channels?: { configured_id?: string }[];
			};
			return data.channels?.[0]?.configured_id ?? "";
		}),
	);
	return ids.sort();
}

const channelYaml = (channels: string[]) =>
	`    channels:\n${channels.map((c) => `      - ${c}\n`).join("")}`;

async function openOverview(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/agents/bot/channels`);
	await expect(page.getByTestId("channels-overview")).toBeVisible();
}

/** Adds a Slack channel from Channels → Add channel. */
async function addChannel(page: Page, aviary: AviaryServer, name: string) {
	await openOverview(page, aviary);
	await page.getByTestId("channels-add").click();
	const dialog = page.getByTestId("channel-dialog");
	await dialog.getByLabel("Channel name").fill(name);
	await dialog.getByRole("button", { name: "Create" }).click();
	await expect(dialog).toHaveCount(0);
	await expect(page).toHaveURL(
		`${aviary.url}/agents/bot/channels/${encodeURIComponent(name)}/settings`,
	);
}

const card = (page: Page, name: string) =>
	page.locator(`[data-testid="channel-card"][data-channel="${name}"]`);

test.describe("a channel whose derived ID differs from another's only in case", () => {
	test.use({
		aviaryYaml: channelYaml([
			`{type: slack, id: Alerts, token: xoxb-fake, url: xapp-fake, enabled: false}`,
		]),
	});

	test("gets its own ID and session", async ({ page, aviary }) => {
		const [original] = await channelSessions(aviary, "Alerts");
		expect(original?.own).toBe(true);

		await addChannel(page, aviary, "alerts!");

		const added = (await savedChannels(aviary)).find(
			(c) => c.name === "alerts!",
		);
		expect(added).toBeDefined();
		expect(added?.id.toLowerCase()).not.toBe("alerts");

		// Each channel lists its own session, and the original one still
		// delivers through the original channel.
		const addedSessions = await channelSessions(aviary, "alerts!");
		expect(addedSessions).toHaveLength(1);
		expect(addedSessions[0]?.own).toBe(true);
		expect(addedSessions[0]?.id).not.toBe(original?.id);
		const kept = await channelSessions(aviary, "Alerts");
		expect(kept.map((s) => [s.id, s.own])).toEqual([[original?.id, true]]);
		expect(await sessionChannelIDs(aviary)).toEqual(
			["Alerts", added?.id ?? ""].sort(),
		);
	});
});

test("channel changes made at the same time all persist", async ({
	page,
	aviary,
}) => {
	const names = Array.from({ length: 8 }, (_, i) => `par${i + 1}`);
	// Each call on its own MCP session, like separate clients.
	await Promise.all(
		names.map((name) =>
			new MCPClient(aviary).callTool("channel_create", {
				agent: "bot",
				name,
				type: "discord",
			}),
		),
	);
	expect(await savedNames(aviary)).toEqual([...names].sort());

	await Promise.all([
		new MCPClient(aviary).callTool("channel_update", {
			agent: "bot",
			channel: "par1",
			enabled: true,
		}),
		new MCPClient(aviary).callTool("channel_rename", {
			agent: "bot",
			channel: "par2",
			new_name: "par2b",
		}),
	]);
	const saved = await savedChannels(aviary);
	const expected = names.map((n) => (n === "par2" ? "par2b" : n));
	expect(saved.map(nameOf).sort()).toEqual([...expected].sort());
	expect(saved.find((c) => c.name === "par1")?.enabled).toBe(true);

	// No session is left for a channel that was not saved.
	expect(await sessionChannelIDs(aviary)).toEqual(
		saved.map((c) => c.id).sort(),
	);

	await openOverview(page, aviary);
	await expect(page.getByTestId("channel-card")).toHaveCount(expected.length);
	for (const name of expected) await expect(card(page, name)).toBeVisible();
	await expect(
		card(page, "par1").getByTestId("channel-card-status"),
	).toHaveText("Enabled");
	await expect(page.getByTestId("stat-channels")).toContainText("1 enabled");
});

test.describe("overview toggles", () => {
	test.use({
		aviaryYaml: channelYaml(
			["c1", "c2", "c3", "c4"].map(
				(id) => `{type: discord, id: ${id}, token: fake, enabled: false}`,
			),
		),
	});

	test("enabling several cards quickly saves every change", async ({
		page,
		aviary,
	}) => {
		await openOverview(page, aviary);
		await expect(page.getByTestId("channel-card")).toHaveCount(4);
		// One click after another, without waiting for the saves.
		for (const name of ["c1", "c2", "c3"])
			await card(page, name).getByTestId("channel-card-enabled").click();

		const enabled = async () =>
			(await savedChannels(aviary))
				.filter((c) => c.enabled !== false)
				.map(nameOf)
				.sort();
		await expect.poll(enabled).toEqual(["c1", "c2", "c3"]);

		await page.reload();
		await expect(page.getByTestId("channel-card")).toHaveCount(4);
		await expect(page.getByTestId("stat-channels")).toContainText("3 enabled");
		for (const ch of await savedChannels(aviary)) {
			const on = ch.enabled !== false;
			await expect(
				card(page, nameOf(ch)).getByTestId("channel-card-status"),
			).toHaveText(on ? "Enabled" : "Disabled");
			await expect(
				card(page, nameOf(ch)).getByTestId("channel-card-enabled"),
			).toHaveAttribute("aria-checked", String(on));
		}
	});
});

/** Expects the settings page of the channel at chatURL to be open. */
async function expectChannelSettings(page: Page, chatURL: string) {
	await expect(page).toHaveURL(`${chatURL}/settings`);
	await expect(page.getByTestId("channel-settings-tabs")).toBeVisible();
	await expect(page.getByTestId("channel-open-conversation")).toHaveAttribute(
		"href",
		new URL(chatURL).pathname,
	);
}

/** Expects the conversation of the channel name at chatURL to be open. */
async function expectChannelChat(page: Page, chatURL: string, name: string) {
	await expect(page).toHaveURL(chatURL);
	await expect(page.getByTestId("settings-title")).toHaveText(name);
	await expect(page.getByTestId("channel-chat")).toBeVisible();
	await expect(page.getByTestId("channel-missing")).toHaveCount(0);
}

test("a channel named with URL characters opens from the sidebar, chat and settings", async ({
	page,
	aviary,
}) => {
	const name = "a/b #1?";
	const chatURL = `${aviary.url}/agents/bot/channels/${encodeURIComponent(name)}`;
	await addChannel(page, aviary, name);
	await expectChannelSettings(page, chatURL);

	await page
		.locator(`[data-testid="channel-row"][data-channel="${name}"]`)
		.getByTestId("sidebar-item-link")
		.click();
	await expectChannelChat(page, chatURL, name);

	await page.getByTestId("channel-settings-link").click();
	await expectChannelSettings(page, chatURL);

	// Both routes open the channel when loaded directly.
	await page.goto(chatURL);
	await expectChannelChat(page, chatURL, name);
	await page.goto(`${chatURL}/settings`);
	await expectChannelSettings(page, chatURL);
});

test("an overlong channel name still creates a channel whose chat opens (#3060)", async ({
	page,
	aviary,
}) => {
	// The session file name is derived from the channel ID; a 300-character
	// name used to exceed the file name limit and leave a broken channel.
	const name = "L".repeat(300);
	await addChannel(page, aviary, name);

	// The channel's chat lists its own session.
	const sessions = await channelSessions(aviary, name);
	expect(sessions.some((s) => s.own)).toBe(true);
	// The ID it was saved with is capped well below the file name limit.
	expect(await readAviaryYaml(aviary)).toContain(`id: ${"l".repeat(64)}\n`);
});
