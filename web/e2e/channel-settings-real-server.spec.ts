import { appendFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import {
	type AviaryServer,
	readAviaryYaml,
	saveRefused,
	saveSettles,
	saveSucceeds,
	test,
} from "./helpers/aviaryServer";
import {
	type AllowFrom,
	channelSessions,
	channelURL,
	channelYaml,
	openSettings,
	savedChannel,
} from "./helpers/channels";
import { MCPClient } from "./helpers/mcpClient";
import { chooseOption, chooseValue } from "./helpers/select";

// A channel's Settings form (/agents/:agent/channels/:channel/settings)
// against a real server (#3248, #3245): Allow From entries (Restrict tools,
// prefixes, toggles, respond_to_mentions (#3241), a blank From), Type and ID
// edits, group chat history validation, and Browse Channels. Each test saves
// with Save Changes and reads back what landed in aviary.yaml (config_get) and
// in the channel's sessions (channel_sessions). The allow_from
// exclude_prefixes ordering (#3243) is covered by
// TestCheckAllowed_ExcludePrefixes_AppliesRegardlessOfEntryOrder in
// internal/channels. The form has mocked tests in
// components/settings/SettingsAgentsTab.test.ts.

test.use({ viewport: { width: 1280, height: 1000 } });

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

/** A disabled Slack channel called name, with one Allow From entry. */
const slackChannel = (name: string, id: string, entry = "{from: '*'}") =>
	`{type: slack, name: ${name}, id: ${id}, url: xapp-fake, token: xoxb-fake, enabled: false, allow_from: [${entry}]}`;

/** A disabled Signal channel called sig, with extra flow-mapping fields. */
const signalChannel = (extra = "") =>
	channelYaml([
		`{type: signal, id: '+15550001111', name: sig, enabled: false${extra}}`,
	]);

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
	await page.goto(channelURL(aviary, name));
	await expect(page.getByTestId("channel-missing")).toHaveCount(0);
	await expect(page.getByTestId("channel-chat")).toBeVisible();
	await expect(page.getByTestId("channel-chat").getByText(text)).toBeVisible();
}

const respondToMentions = (page: Page) =>
	page.getByRole("checkbox", { name: /^Respond to @mentions/ });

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

	test("with nothing checked stays restricted to no tools (#3240)", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "Team");
		await expect(entryCheckbox(page, "Restrict tools")).toBeChecked();
		await toolCheckbox(page, SEED_TOOL).uncheck();
		await expect(
			page.getByText(
				"No tools selected: senders matching this entry get no tools.",
			),
		).toBeVisible();
		await saveSucceeds(page);

		// An empty restriction means no tools; it must not fall back to every
		// tool by dropping restrict_tools.
		await expect(entryCheckbox(page, "Restrict tools")).toBeChecked();
		await expect
			.poll(
				async () =>
					(await savedChannel(aviary, "Team"))?.allow_from?.[0]?.restrict_tools,
			)
			.toEqual([]);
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
		await saveSucceeds(page);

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

test.describe("Respond to @mentions", () => {
	test.use({
		aviaryYaml: signalChannel(
			", allow_from: [{from: '*', allowed_groups: '*'}]",
		),
	});

	test("an entry without it stays unchanged by other saves, and unchecking it persists", async ({
		page,
		aviary,
	}) => {
		const seeded: AllowFrom[] = [{ from: "*", allowed_groups: "*" }];
		await openSettings(page, aviary, "sig");
		// The form shows the server's default.
		await expect(respondToMentions(page)).not.toBeChecked();

		// Saving an unrelated change leaves the entry alone.
		await page.getByTestId("channel-deliver-to").fill("+15559998888");
		await saveSucceeds(page);
		let saved = await savedChannel(aviary, "sig");
		expect(saved?.deliver_to).toBe("+15559998888");
		expect(saved?.allow_from).toEqual(seeded);

		// Checking and then unchecking it saves it off, and it stays off.
		await respondToMentions(page).check();
		await saveSucceeds(page);
		saved = await savedChannel(aviary, "sig");
		expect(saved?.allow_from?.[0]?.respond_to_mentions).toBe(true);

		await page.reload();
		await expect(respondToMentions(page)).toBeChecked();
		await respondToMentions(page).uncheck();
		await saveSucceeds(page);
		await page.reload();
		await expect(respondToMentions(page)).not.toBeChecked();
		saved = await savedChannel(aviary, "sig");
		expect(saved?.allow_from).toEqual(seeded);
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
		await saveSucceeds(page);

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
		await saveSucceeds(page);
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
		await saveSucceeds(page);
		await expect
			.poll(async () => (await entry())?.mention_prefix_group_only)
			.toBeUndefined();
		expect((await entry())?.enabled).toBe(false);

		await page.reload();
		await expect(groupOnly()).toBeChecked();
		await expect(dmPrefix()).not.toBeChecked();
	});
});

test.describe("an allow-from entry with a blank From", () => {
	test.use({
		aviaryYaml: signalChannel(", allow_from: [{from: '+15552223333'}]"),
	});

	test("is kept or rejected visibly, never dropped by a successful save", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "sig");
		await page.getByRole("button", { name: "+ Add Entry" }).click();
		const exclude = page.getByPlaceholder("!, /").nth(1);
		await exclude.fill("!");
		await exclude.blur();

		const outcome = await saveSettles(page);

		const entries = (await savedChannel(aviary, "sig"))?.allow_from ?? [];
		if (outcome === "refused") {
			// The save was refused with an error, and nothing was saved.
			expect(entries).toEqual([{ from: "+15552223333" }]);
		} else {
			// The save kept the entry with its exclusion.
			expect(entries).toContainEqual(
				expect.objectContaining({ exclude_prefixes: ["!"] }),
			);
		}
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
		await saveSucceeds(page);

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

test.describe("switching a Signal channel to Slack", () => {
	test.use({ aviaryYaml: signalChannel(", url: '127.0.0.1:7583'") });

	test("doesn't save the Signal daemon address as the Slack app token", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "sig");
		await expect(page.getByPlaceholder("127.0.0.1:7583")).toHaveValue(
			"127.0.0.1:7583",
		);
		await chooseOption(page.getByRole("combobox", { name: "Type" }), "slack");
		await expect(
			page.getByText("App-Level Token (xapp-…)", { exact: true }),
		).toBeVisible();
		// The switch clears the Signal number, and a channel needs an ID.
		await page.getByPlaceholder("workspace-bot").fill("ws");
		await saveSucceeds(page);

		const saved = await savedChannel(aviary, "sig");
		expect(saved?.type).toBe("slack");
		expect(saved?.id).toBe("ws");
		expect(saved?.url).toBeUndefined();
		expect(await readAviaryYaml(aviary)).not.toContain("127.0.0.1:7583");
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
		await saveSucceeds(page);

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

	test("is refused or leaves a working chat (#3244)", async ({
		page,
		aviary,
	}) => {
		await seedMessage(aviary, "Team", "hello before clearing");
		await openSettings(page, aviary, "Team");
		await field(page, "Integration ID").fill("");
		const outcome = await saveSettles(page);

		if (outcome === "refused") {
			expect((await savedChannel(aviary, "Team"))?.id).toBe("T0TEAM");
			// Refused: the form says why.
			await expect(
				page.getByText(/\bID\b.*required|required.*\bID\b/i),
			).toBeVisible();
			return;
		}
		await expectChatShows(page, aviary, "Team", "hello before clearing");
	});
});

test.describe("Group chat history", () => {
	test.use({ aviaryYaml: signalChannel() });

	const history = (page: Page) => page.getByTestId("group-chat-history");

	async function expectInvalid(page: Page, aviary: AviaryServer, v: string) {
		await history(page).fill(v);
		await expect(page.getByTestId("group-chat-history-error")).toBeVisible();
		await expect(history(page)).toHaveAttribute("aria-invalid", "true");
		await saveRefused(page, aviary);
	}

	test("rejects fractions and values below -1 inline", async ({
		page,
		aviary,
	}) => {
		await openSettings(page, aviary, "sig");
		await expectInvalid(page, aviary, "2.5");
		await expectInvalid(page, aviary, "-7");
		expect((await savedChannel(aviary, "sig"))?.group_chat_history).toBe(
			undefined,
		);
	});

	test("saves -1, 0 and 100", async ({ page, aviary }) => {
		await openSettings(page, aviary, "sig");
		// 0 means the default, which aviary.yaml leaves unset.
		for (const [value, saved] of [
			["-1", -1],
			["100", 100],
			["0", undefined],
		] as const) {
			await history(page).fill(value);
			await expect(page.getByTestId("group-chat-history-error")).toHaveCount(0);
			await saveSucceeds(page);
			expect((await savedChannel(aviary, "sig"))?.group_chat_history).toBe(
				saved,
			);
			await page.reload();
			await expect(history(page)).toHaveValue(saved === undefined ? "" : value);
		}
	});
});

test.describe("Browse Channels", () => {
	test.use({
		aviaryYaml: channelYaml([
			// First, for the channel-secret-bot-0-token field.
			"{type: slack, id: ws, name: ws, enabled: false, token: 'auth:slack-a'}",
			slackChannel("Team", "T0TEAM"),
		]),
	});

	interface Pending {
		token: string;
		respond: (result: { text: string; isError?: boolean }) => Promise<void>;
	}

	/**
	 * Holds every slack_channels_list call until the test answers it, so no
	 * request reaches Slack. Returns the calls in order.
	 */
	async function routeBrowse(page: Page, aviary: AviaryServer) {
		const calls: Pending[] = [];
		await page.route(`${aviary.url}/mcp`, async (route) => {
			const body = route.request().postData() ?? "";
			if (!body.includes('"slack_channels_list"')) return route.continue();
			const call = JSON.parse(body) as {
				id: number;
				params: { arguments: { bot_token: string } };
			};
			await new Promise<void>((done) =>
				calls.push({
					token: call.params.arguments.bot_token,
					respond: async ({ text, isError }) => {
						await route.fulfill({
							status: 200,
							contentType: "application/json",
							body: JSON.stringify({
								jsonrpc: "2.0",
								id: call.id,
								result: { isError, content: [{ type: "text", text }] },
							}),
						});
						done();
					},
				}),
			);
		});
		return calls;
	}

	const workspace = JSON.stringify({
		team_name: "Acme",
		channels: [
			{ id: "C1", name: "general", is_member: true, num_members: 3 },
			{ id: "C2", name: "old-news", is_archived: true },
			{ id: "C3", name: "secret", is_private: true },
		],
	});

	const browse = (page: Page) =>
		page.getByRole("button", { name: /^(Browse Channels|Loading…)$/ });
	const tokenField = (page: Page) =>
		page.getByTestId("channel-secret-bot-0-token");

	async function setSecrets(aviary: AviaryServer) {
		const mcp = new MCPClient(aviary);
		for (const name of ["slack-a", "slack-b"])
			await mcp.callTool("auth_set", { name, value: `xoxb-${name}` });
	}

	async function nextCall(calls: Pending[], n: number): Promise<Pending> {
		await expect.poll(() => calls.length).toBeGreaterThanOrEqual(n);
		return calls[n - 1] as Pending;
	}

	async function expectNoResults(card: Locator) {
		await expect(card.getByText(/Connected to /)).toHaveCount(0);
		await expect(card.getByText("#general")).toHaveCount(0);
	}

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

	test("loads, filters archived channels, reports errors, and clears stale results", async ({
		page,
		aviary,
	}) => {
		await setSecrets(aviary);
		const calls = await routeBrowse(page, aviary);
		await openSettings(page, aviary, "ws");
		const card = page.getByTestId("channel-settings");

		// Loading, then the visible channels without the archived one.
		await browse(page).click();
		await expect(browse(page)).toHaveText("Loading…");
		await expect(browse(page)).toBeDisabled();
		const first = await nextCall(calls, 1);
		expect(first.token).toBe("auth:slack-a");
		await first.respond({ text: workspace });
		await expect(browse(page)).toHaveText("Browse Channels");
		await expect(
			card.getByText("Connected to Acme with 2 visible channels."),
		).toBeVisible();
		await expect(card.getByText("#general")).toBeVisible();
		await expect(card.getByText("#secret")).toBeVisible();
		await expect(card.getByText("#old-news")).toHaveCount(0);

		// Another token's workspace isn't shown as this one's.
		await chooseValue(tokenField(page), "auth:slack-b");
		await expectNoResults(card);

		// A failure shows the error text and no channels.
		await browse(page).click();
		const second = await nextCall(calls, 2);
		expect(second.token).toBe("auth:slack-b");
		await second.respond({
			text: "slack auth.test failed: invalid_auth",
			isError: true,
		});
		await expect(
			card.getByText("slack auth.test failed: invalid_auth"),
		).toBeVisible();
		await expectNoResults(card);

		// The error belongs to that token too.
		await chooseValue(tokenField(page), "auth:slack-a");
		await expect(
			card.getByText("slack auth.test failed: invalid_auth"),
		).toHaveCount(0);

		// A response for a token that has since changed isn't shown.
		await browse(page).click();
		const third = await nextCall(calls, 3);
		await chooseValue(tokenField(page), "auth:slack-b");
		await third.respond({ text: workspace });
		await expect(browse(page)).toHaveText("Browse Channels");
		await expectNoResults(card);

		// Without a token, the button stays disabled.
		await chooseValue(tokenField(page), "");
		await expect(browse(page)).toBeDisabled();
		expect(calls).toHaveLength(3);
	});
});
