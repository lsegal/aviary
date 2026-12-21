import { expect, type Locator, type Page } from "@playwright/test";
import {
	type AviaryServer,
	readAviaryYaml,
	test,
} from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";
import { chooseOption, chooseValue } from "./helpers/select";

// What a channel's settings form (/agents/:agent/channels/:channel/settings)
// writes to aviary.yaml through a real server: allow-from entries'
// respond_to_mentions (#3241) and blank-From entries (#3245), a type switch
// (#3245), group chat history validation (#3245), and Browse Channels.
// The allow_from exclude_prefixes ordering (#3243) is covered by
// TestCheckAllowed_ExcludePrefixes_AppliesRegardlessOfEntryOrder in
// internal/channels. Other fields of this form are covered by
// channel-settings-real-server.spec.ts (#3248).

test.use({ viewport: { width: 1280, height: 1000 } });

interface AllowFrom {
	from?: string;
	allowed_groups?: string;
	respond_to_mentions?: boolean;
	exclude_prefixes?: string[];
}

interface Channel {
	type: string;
	id?: string;
	name?: string;
	url?: string;
	token?: string;
	deliver_to?: string;
	group_chat_history?: number;
	allow_from?: AllowFrom[];
}

/** bot's channel named name, as aviary.yaml holds it, through config_get. */
async function savedChannel(
	aviary: AviaryServer,
	name: string,
): Promise<Channel | undefined> {
	const cfg = JSON.parse(
		await new MCPClient(aviary).callTool("config_get"),
	) as { agents?: { name: string; channels?: Channel[] }[] };
	return cfg.agents
		?.find((a) => a.name === "bot")
		?.channels?.find((c) => (c.name || c.id) === name);
}

const channelYaml = (channel: string) => `    channels:\n${channel}`;

const signalChannel = (extra = "") =>
	channelYaml(
		`      - type: signal\n        id: "+15550001111"\n        name: sig\n        enabled: false\n${extra}`,
	);

async function openSettings(page: Page, aviary: AviaryServer, name: string) {
	await page.goto(
		`${aviary.url}/agents/bot/channels/${encodeURIComponent(name)}/settings`,
	);
	await expect(page.getByTestId("channel-settings-tabs")).toBeVisible();
}

const isConfigSave = (body: string) => body.includes('"config_save"');

/** Clicks Save Changes and expects the server to save the config. */
async function saveSucceeds(page: Page) {
	const saved = page.waitForResponse(
		(res) =>
			res.url().endsWith("/mcp") &&
			isConfigSave(res.request().postData() ?? ""),
	);
	await page.getByRole("button", { name: "Save Changes" }).click();
	expect(await (await saved).text()).toContain("config saved");
}

/** Clicks Save Changes and expects it refused before reaching the server. */
async function saveRefused(page: Page, aviary: AviaryServer) {
	const before = await readAviaryYaml(aviary);
	const sent: string[] = [];
	page.on("request", (req) => {
		if (isConfigSave(req.postData() ?? "")) sent.push(req.url());
	});
	await page.getByRole("button", { name: "Save Changes" }).click();
	await expect(page.getByText(/^Settings not saved\./)).toBeVisible();
	expect(sent).toEqual([]);
	expect(await readAviaryYaml(aviary)).toBe(before);
}

const respondToMentions = (page: Page) =>
	page.getByRole("checkbox", { name: /^Respond to @mentions/ });

test.describe("Respond to @mentions", () => {
	test.use({
		aviaryYaml: signalChannel(
			`        allow_from:\n          - from: '*'\n            allowed_groups: '*'\n`,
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

test.describe("an allow-from entry with a blank From", () => {
	test.use({
		aviaryYaml: signalChannel(`        allow_from:\n          - from: '+15552223333'\n`),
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

		const outcome = await Promise.race([
			page
				.waitForResponse(
					(res) =>
						res.url().endsWith("/mcp") &&
						isConfigSave(res.request().postData() ?? ""),
				)
				.then(() => "sent" as const),
			page
				.getByText(/^Settings not saved\./)
				.waitFor()
				.then(() => "refused" as const),
			page.getByRole("button", { name: "Save Changes" }).click().then(
				() => new Promise<never>(() => {}),
			),
		]);

		const entries = (await savedChannel(aviary, "sig"))?.allow_from ?? [];
		if (outcome === "refused") {
			// The entry is flagged where it is, and nothing was saved.
			await expect(page.getByText(/From is required/).first()).toBeVisible();
			expect(entries).toEqual([{ from: "+15552223333" }]);
		} else {
			// The save kept the entry with its exclusion.
			await expect
				.poll(async () => (await savedChannel(aviary, "sig"))?.allow_from)
				.toContainEqual(expect.objectContaining({ exclude_prefixes: ["!"] }));
		}
	});
});

test.describe("switching a Signal channel to Slack", () => {
	test.use({ aviaryYaml: signalChannel(`        url: 127.0.0.1:7583\n`) });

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
		await saveSucceeds(page);

		const saved = await savedChannel(aviary, "sig");
		expect(saved?.type).toBe("slack");
		expect(saved?.url).toBeUndefined();
		expect(await readAviaryYaml(aviary)).not.toContain("127.0.0.1:7583");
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
			await expect(page.getByTestId("group-chat-history-error")).toHaveCount(
				0,
			);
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
		aviaryYaml: channelYaml(
			`      - type: slack\n        id: ws\n        name: ws\n        enabled: false\n        token: auth:slack-a\n`,
		),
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
		await expect(card.getByText(/^Connected to /)).toHaveCount(0);
		await expect(card.getByText("#general")).toHaveCount(0);
	}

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
