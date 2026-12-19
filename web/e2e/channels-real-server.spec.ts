import { expect } from "@playwright/test";
import { readAviaryYaml, test } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";

// Adding a channel against a real server, where its session file is created
// on disk. The dialog itself has mocked tests in ChannelDialogs.test.ts.

test("an overlong channel name still creates a channel whose chat opens (#3060)", async ({
	page,
	aviary,
}) => {
	// The session file name is derived from the channel ID; a 300-character
	// name used to exceed the file name limit and leave a broken channel.
	const name = "L".repeat(300);
	await page.goto(`${aviary.url}/agents/bot/channels`);
	await page.getByTestId("channels-empty-add").click();
	const dialog = page.getByTestId("channel-dialog");
	await dialog.getByLabel("Channel name").fill(name);
	await dialog.getByRole("button", { name: "Create" }).click();

	await expect(dialog).toBeHidden();
	await expect(page).toHaveURL(
		`${aviary.url}/agents/bot/channels/${name}/settings`,
	);

	// The channel's chat lists its own session.
	const mcp = new MCPClient(aviary);
	const sessions = JSON.parse(
		await mcp.callTool("channel_sessions", { agent: "bot", channel: name }),
	) as { own: boolean }[];
	expect(sessions.some((s) => s.own)).toBe(true);
	// The ID it was saved with is capped well below the file name limit.
	expect(await readAviaryYaml(aviary)).toContain(`id: ${"l".repeat(64)}\n`);
});
