import { appendFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";
import { chooseValue } from "./helpers/select";

// A channel's Settings form against a real server (#3248): Allow From
// entries (Restrict tools, prefixes, toggles), Type and ID edits, and Browse
// Channels. Each test saves with Save Changes and reads back what landed in
// aviary.yaml (config_get) and in the channel's sessions (channel_sessions).
// The form has mocked tests in components/settings/SettingsAgentsTab.test.ts.
// Tests for bugs that are still open are marked test.fail with the issue.

test.use({ viewport: { width: 1280, height: 900 } });

interface AllowFrom {
	enabled?: boolean;
	from: string;
	mention_prefixes?: string[];
	exclude_prefixes?: string[];
	respond_to_mentions?: boolean;
	mention_prefix_group_only?: boolean;
	restrict_tools?: string[];
}

interface Channel {
	type: string;
	id: string;
	name?: string;
	url?: string;
	token?: string;
	allow_from?: AllowFrom[];
}

interface ChannelSession {
	id: string;
	own: boolean;
}

/** bot's channels as aviary.yaml holds them, through config_get. */
async function savedChannels(aviary: AviaryServer): Promise<Channel[]> {
	const cfg = JSON.parse(
		await new MCPClient(aviary).callTool("config_get"),
	) as { agents?: { name: string; channels?: Channel[] }[] };
	return cfg.agents?.find((a) => a.name === "bot")?.channels ?? [];
}

/** The saved channel called name. */
async function savedChannel(aviary: AviaryServer, name: string) {
	return (await savedChannels(aviary)).find((c) => c.name === name);
}

/** The channel's sessions, once the server has started its channels. */
async function channelSessions(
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

/** Appends a user message with text to the channel's own session. */
async function seedMessage(
	aviary: AviaryServer,
	channel: string,
	text: string,
) {
	const own = (await channelSessions(aviary, channel)).find((s) => s.own);
	expect(own, `${channel} has its own session`).toBeDefined();
	const file = path.join(
		aviary.agentDir,
		"sessions",
		`${(own?.id ?? "").replace(/[^A-Za-z0-9._-]/g, "_")}.jsonl`,
	);
	await appendFile(
		file,
		`${JSON.stringify({
			id: "msg-seeded",
			role: "user",
			sender: { id: "U1", name: "Alice", participant: true },
			content: text,
			timestamp: new Date().toISOString(),
		})}\n`,
	);
}

const channelYaml = (channels: string[]) =>
	`    channels:\n${channels.map((c) => `      - ${c}\n`).join("")}`;

/** A disabled Slack channel called name, with one Allow From entry. */
const slackChannel = (name: string, id: string, entry = "{from: '*'}") =>
	`{type: slack, name: ${name}, id: ${id}, url: xapp-fake, token: xoxb-fake, enabled: false, allow_from: [${entry}]}`;

const chatURL = (aviary: AviaryServer, name: string) =>
	`${aviary.url}/agents/bot/channels/${encodeURIComponent(name)}`;

/** Opens the settings of the channel called name. */
async function openSettings(page: Page, aviary: AviaryServer, name: string) {
	await page.goto(`${chatURL(aviary, name)}/settings`);
	await expect(page.getByTestId("channel-settings-tabs")).toBeVisible();
	await expect(
		page.getByRole("button", { name: "Save Changes" }),
	).toBeEnabled();
}

/** Clicks Save Changes and waits for the save to finish. */
async function save(page: Page) {
	const button = page.getByRole("button", { name: "Save Changes" });
	await button.click();
	await expect(button).toBeEnabled();
}

/** The text input under the field label text. */
function field(page: Page, text: string): Locator {
	return page
		.locator("div")
		.filter({
			has: page.locator(":scope > label.field-label", { hasText: text }),
		})
		.locator(":scope > input")
		.first();
}

/** The checkbox labelled text in the open channel's Allow From entry. */
const entryCheckbox = (page: Page, text: string) =>
	page
		.getByTestId("channel-settings")
		.locator("label")
		.filter({ hasText: text })
		.locator('input[type="checkbox"]');

const toolCheckbox = (page: Page, tool: string) =>
	page.getByTestId(`entry-tool-checkbox-bot-0-0-${tool}`);

/** Expects the channel's chat to open and show text. */
async function expectChatShows(
	page: Page,
	aviary: AviaryServer,
	name: string,
	text: string,
) {
	await page.goto(chatURL(aviary, name));
	await expect(page.getByTestId("channel-missing")).toHaveCount(0);
	await expect(page.getByTestId("channel-chat")).toBeVisible();
	await expect(page.getByTestId("channel-chat").getByText(text)).toBeVisible();
}

// Three tools every agent has; the restricted entry keeps two of them.
const SEED_TOOL = "session_list";
const KEPT_TOOLS = ["session_messages", "session_history"];

test.describe("Restrict tools", () => {
	test.use({
		aviaryYaml: channelYaml([
			slackChannel(
				"Team",
				"T0TEAM",
				`{from: '*', respond_to_mentions: true, restrict_tools: [${SEED_TOOL}]}`,
			),
		]),
	});

	test.fail(true, "#3240: unchecking every tool turns the restriction off");
	test("with nothing checked stays restricted or is refused (#3240)", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "Team");
		await expect(entryCheckbox(page, "Restrict tools")).toBeChecked();
		await expect(toolCheckbox(page, SEED_TOOL)).toBeChecked();
		// Not uncheck(): the tool list goes away with the restriction.
		await toolCheckbox(page, SEED_TOOL).click();
		await save(page);

		// Refused or saved, the entry must not fall back to every tool.
		await expect(entryCheckbox(page, "Restrict tools")).toBeChecked();
		const entry = (await savedChannel(aviary, "Team"))?.allow_from?.[0];
		expect(entry?.restrict_tools ?? []).not.toEqual([]);
		await page.reload();
		await expect(entryCheckbox(page, "Restrict tools")).toBeChecked();
	});
});

test.describe("Restrict tools subset", () => {
	test.use({
		aviaryYaml: channelYaml([
			slackChannel(
				"Team",
				"T0TEAM",
				`{from: '*', respond_to_mentions: true, restrict_tools: [${SEED_TOOL}]}`,
			),
		]),
	});

	test("saves exactly the checked tools and Inspect lists only them", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "Team");
		for (const tool of KEPT_TOOLS) await toolCheckbox(page, tool).check();
		await toolCheckbox(page, SEED_TOOL).uncheck();
		await save(page);

		await expect
			.poll(async () =>
				[
					...((await savedChannel(aviary, "Team"))?.allow_from?.[0]
						?.restrict_tools ?? []),
				].sort(),
			)
			.toEqual([...KEPT_TOOLS].sort());

		await page.reload();
		await expect(entryCheckbox(page, "Restrict tools")).toBeChecked();
		for (const tool of KEPT_TOOLS)
			await expect(toolCheckbox(page, tool)).toBeChecked();
		await expect(toolCheckbox(page, SEED_TOOL)).not.toBeChecked();

		await page.getByTestId("entry-tool-permissions-inspect-bot-0-0").click();
		const output = page.getByTestId("tool-permissions-inspector-output");
		await expect(output).toBeVisible();
		const resolution = JSON.parse((await output.textContent()) ?? "{}") as {
			finalTools?: string[];
		};
		expect([...(resolution.finalTools ?? [])].sort()).toEqual(
			[...KEPT_TOOLS].sort(),
		);
	});
});

test.describe("changing Type", () => {
	test.use({
		aviaryYaml: channelYaml([slackChannel("Team", "T0TEAM")]),
	});

	test("drops the old type's secrets and keeps the session (#3242)", async ({
		page,
		aviary,
	}) => {
		await seedMessage(aviary, "Team", "hello before the switch");
		await openSettings(page, aviary, "Team");
		await chooseValue(page.getByLabel("Type", { exact: true }), "signal");
		// The switch clears Slack's connection fields; Signal needs its number.
		await expect(field(page, "Channel ID (E.164)")).toHaveValue("");
		await field(page, "Channel ID (E.164)").fill("+15551234567");
		await save(page);

		await expect
			.poll(async () => (await savedChannel(aviary, "Team"))?.type)
			.toBe("signal");
		const saved = await savedChannel(aviary, "Team");
		expect(JSON.stringify(saved)).not.toMatch(/xapp-|xoxb-/);

		await page.reload();
		await expect(page.getByTestId("channel-settings-tabs")).toBeVisible();
		const plain = await page
			.locator('input[type="text"]')
			.evaluateAll((els) => els.map((el) => (el as HTMLInputElement).value));
		expect(plain.filter((v) => /xapp-|xoxb-/.test(v))).toEqual([]);

		await expectChatShows(page, aviary, "Team", "hello before the switch");
	});
});

test.describe("changing the ID", () => {
	test.use({
		aviaryYaml: channelYaml([slackChannel("Team", "T0OLD")]),
	});

	test("keeps the channel's messages in its chat", async ({ page, aviary }) => {
		await seedMessage(aviary, "Team", "hello before the new ID");
		await openSettings(page, aviary, "Team");
		await field(page, "Integration ID").fill("T0NEW");
		await save(page);

		await expect
			.poll(async () => (await savedChannel(aviary, "Team"))?.id)
			.toBe("T0NEW");
		await expectChatShows(page, aviary, "Team", "hello before the new ID");
	});
});

test.describe("clearing the ID", () => {
	test.use({
		aviaryYaml: channelYaml([slackChannel("Team", "T0TEAM")]),
	});

	test.fail(true, "#3244: an empty ID saves and breaks the channel's chat");
	test("is refused or leaves a working chat (#3244)", async ({
		page,
		aviary,
	}) => {
		await seedMessage(aviary, "Team", "hello before clearing");
		await openSettings(page, aviary, "Team");
		await field(page, "Integration ID").fill("");
		await save(page);

		if ((await savedChannel(aviary, "Team"))?.id === "T0TEAM") {
			// Refused: the form says why.
			await expect(
				page.getByText(/\bID\b.*required|required.*\bID\b/i),
			).toBeVisible();
			return;
		}
		await expectChatShows(page, aviary, "Team", "hello before clearing");
	});
});

test.describe("Allow From entries", () => {
	test.use({
		aviaryYaml: channelYaml([
			slackChannel("Team", "T0TEAM", "{from: '*', respond_to_mentions: true}"),
		]),
	});

	test("save trimmed, non-empty prefix lists that show again after a reload", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "Team");
		const mention = field(page, "Mention Prefixes");
		const exclude = field(page, "Exclude Prefixes");
		await mention.fill(" @Bot , , !Help ");
		await mention.press("Tab");
		await exclude.fill("!, /, !");
		await exclude.press("Tab");
		await save(page);

		await expect
			.poll(async () => (await savedChannel(aviary, "Team"))?.allow_from?.[0])
			.toMatchObject({
				mention_prefixes: ["@Bot", "!Help"],
				exclude_prefixes: ["!", "/", "!"],
			});

		await page.reload();
		await expect(field(page, "Mention Prefixes")).toHaveValue("@Bot, !Help");
		await expect(field(page, "Exclude Prefixes")).toHaveValue("!, /, !");
	});

	test("save their enabled and group-only toggles", async ({
		page,
		aviary,
	}) => {
		const entry = async () =>
			(await savedChannel(aviary, "Team"))?.allow_from?.[0];
		const groupOnly = () => entryCheckbox(page, "Group chats only");
		const dmPrefix = () => entryCheckbox(page, "Require mention prefix in DMs");

		await openSettings(page, aviary, "Team");
		await expect(groupOnly()).toBeChecked();
		await expect(dmPrefix()).not.toBeChecked();

		// Off, and requiring the prefix in DMs too.
		await page
			.getByRole("switch", { name: "Toggle allow-from entry enabled" })
			.click();
		await dmPrefix().check();
		await expect(groupOnly()).not.toBeChecked();
		await save(page);
		await expect.poll(entry).toMatchObject({
			enabled: false,
			mention_prefix_group_only: false,
		});

		await page.reload();
		await expect(
			page.getByRole("switch", { name: "Toggle allow-from entry enabled" }),
		).toHaveAttribute("aria-checked", "false");
		await expect(groupOnly()).not.toBeChecked();
		await expect(dmPrefix()).toBeChecked();

		// Back to group chats only, which is the default and saves unset.
		await groupOnly().check();
		await expect(dmPrefix()).not.toBeChecked();
		await save(page);
		await expect
			.poll(async () => (await entry())?.mention_prefix_group_only)
			.toBeUndefined();
		expect((await entry())?.enabled).toBe(false);

		await page.reload();
		await expect(groupOnly()).toBeChecked();
		await expect(dmPrefix()).not.toBeChecked();
	});
});

test.describe("Browse Channels", () => {
	test.use({
		aviaryYaml: channelYaml([
			slackChannel("Team", "T0TEAM"),
			"{type: slack, name: NoToken, id: T0NOTOKEN, enabled: false, allow_from: [{from: '*'}]}",
		]),
	});

	const browse = (page: Page) =>
		page.getByRole("button", { name: "Browse Channels" });

	test("reports Slack's error for a fake bot token", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "Team");
		await browse(page).click();
		await expect(
			page.getByText("slack auth.test failed: invalid_auth"),
		).toBeVisible({ timeout: 20_000 });
		await expect(page.getByText(/Connected to/)).toHaveCount(0);
	});

	test("is disabled without a bot token", async ({ page, aviary }) => {
		await openSettings(page, aviary, "NoToken");
		await expect(browse(page)).toBeDisabled();
	});
});
