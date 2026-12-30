import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect } from "@playwright/test";
import { saveSucceeds, test } from "./helpers/aviaryServer";

// Renaming an agent on Agent Settings → General together with another edit
// against a real server (#3619): the agent's data directory has to follow it
// to the new name, which only config_save's handling on disk can show.

test("renaming an agent with another edit keeps its memory", async ({
	page,
	aviary,
}) => {
	await writeFile(
		path.join(aviary.agentDir, "MEMORY.md"),
		"secret memory of bot",
	);

	await page.goto(`${aviary.url}/agents/bot/settings`);
	const name = page.getByPlaceholder("assistant", { exact: true });
	await expect(name).toHaveValue("bot");
	await name.fill("bot2");
	await page
		.getByPlaceholder("Default: process working directory", { exact: false })
		.fill(aviary.home);
	await saveSucceeds(page);

	const agentsDir = path.join(aviary.dataDir, "agents");
	await expect
		.poll(() =>
			readFile(path.join(agentsDir, "bot2", "MEMORY.md"), "utf8").catch(
				() => "",
			),
		)
		.toBe("secret memory of bot");
	await expect(
		readFile(path.join(agentsDir, "bot", "MEMORY.md"), "utf8"),
		"the old name holds nothing left behind",
	).rejects.toThrow();
});
