import { existsSync } from "node:fs";
import { readdir } from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import {
	type AviaryServer,
	enter,
	readAviaryYaml,
	saveSucceeds,
	test,
} from "./helpers/aviaryServer";
import { type AgentConfig, agent, agents } from "./helpers/config";
import { MCPClient } from "./helpers/mcpClient";

// Agent Settings → General renames and Danger Zone → Remove Agent against a
// real server (#3622). Whether an agent's data directory moves or goes away
// is decided by config_save comparing the saved config with the page's
// draft, which component tests mock out, so these read the result back
// through config_get, the agent's MCP tools, and the data directory on disk.
// Guards #3619 (a rename saved with another edit dropped the agent's data)
// and #3620 (Remove Agent after an unsaved name edit was a silent no-op).

test.use({ viewport: { width: 1280, height: 1000 } });

const MEMORY = "# Memory\n\nThe seeded memory for #3622.\n";

interface Seeded {
	mcp: MCPClient;
	session: string;
}

/** Gives bot a custom MEMORY.md and a session, both in its data directory. */
async function seed(aviary: AviaryServer): Promise<Seeded> {
	const mcp = new MCPClient(aviary);
	await mcp.callTool("agent_file_write", {
		agent: "bot",
		file: "MEMORY.md",
		content: MEMORY,
	});
	const { id } = JSON.parse(
		await mcp.callTool("session_create", { agent: "bot" }),
	) as { id: string };
	return { mcp, session: id };
}

/** The session IDs session_list shows for name. */
async function sessionIds(mcp: MCPClient, name: string): Promise<string[]> {
	const list = JSON.parse(
		await mcp.callTool("session_list", { agent: name }),
	) as { id: string }[] | null;
	return (list ?? []).map((s) => s.id);
}

/** Expects name to be configured and to hold everything seed gave bot. */
async function expectData(aviary: AviaryServer, seeded: Seeded, name: string) {
	const { mcp, session } = seeded;
	expect(await agent(mcp, name), `${name} is configured`).toBeDefined();
	expect(await readAviaryYaml(aviary)).toContain(`name: ${name}`);
	expect(
		await mcp.callTool("agent_file_read", { agent: name, file: "MEMORY.md" }),
	).toBe(MEMORY);
	expect(await sessionIds(mcp, name)).toContain(session);
}

/** The directories under the config dir's agents/. */
async function agentDirs(aviary: AviaryServer): Promise<string[]> {
	const entries = await readdir(path.join(aviary.dataDir, "agents"), {
		withFileTypes: true,
	});
	return entries
		.filter((e) => e.isDirectory())
		.map((e) => e.name)
		.sort();
}

const agentDir = (aviary: AviaryServer, name: string) =>
	path.join(aviary.dataDir, "agents", name);

const general = (page: Page) => page.locator("#agent-settings-general");
const nameField = (page: Page) => general(page).getByPlaceholder("assistant");
const workingDir = (page: Page) =>
	general(page).getByPlaceholder(/^Default: process working directory/);

async function openGeneral(page: Page, aviary: AviaryServer, name = "bot") {
	await page.goto(`${aviary.url}/agents/${name}/settings`);
	await expect(nameField(page)).toHaveValue(name);
}

/**
 * Opens pathname in the running app, as its own links do, so the unsaved
 * settings draft survives; page.goto would reload the app and drop it.
 */
async function navigate(page: Page, pathname: string) {
	await page.evaluate((to) => {
		history.pushState({}, "", to);
		dispatchEvent(new PopStateEvent("popstate"));
	}, pathname);
	await expect(page).toHaveURL(new RegExp(`${pathname}$`));
}

/** Renames the open agent in General and saves. */
async function rename(page: Page, to: string) {
	await enter(nameField(page), to);
	await saveSucceeds(page);
	await expect(page).toHaveURL(new RegExp(`/agents/${to}/settings`));
}

/** Clicks Remove Agent and confirms, with Delete agent data set to deleteData. */
async function removeAgent(page: Page, deleteData: boolean) {
	await page
		.getByTestId("agent-danger-zone")
		.getByRole("button", { name: "Remove Agent", exact: true })
		.click();
	const dialog = page.getByRole("alertdialog");
	await expect(dialog).toContainText("Remove agent?");
	await page.getByTestId("remove-agent-data-checkbox").setChecked(deleteData);
	await dialog.getByRole("button", { name: "Remove", exact: true }).click();
	await expect(dialog).toHaveCount(0);
}

test.describe("renaming in General", () => {
	test("a name-only rename keeps the agent's data", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary);
		await rename(page, "helper");

		expect((await agents(seeded.mcp)).map((a) => a.name)).toEqual(["helper"]);
		await expectData(aviary, seeded, "helper");
		expect(await agentDirs(aviary)).toEqual(["helper"]);
	});

	test("a rename saved with a Working directory change keeps the agent's data", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary);
		await enter(workingDir(page), aviary.home);
		await rename(page, "helper");

		const saved = await agent<AgentConfig & { working_dir?: string }>(
			seeded.mcp,
			"helper",
		);
		expect(saved?.working_dir).toBe(aviary.home);
		expect(await agent(seeded.mcp, "bot")).toBeUndefined();
		await expectData(aviary, seeded, "helper");
		expect(await agentDirs(aviary)).toEqual(["helper"]);
	});

	test("renaming back and forth carries the data each time", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary);

		await rename(page, "helper");
		await expectData(aviary, seeded, "helper");
		expect(await agentDirs(aviary)).toEqual(["helper"]);

		await rename(page, "bot");
		await expectData(aviary, seeded, "bot");
		expect((await agents(seeded.mcp)).map((a) => a.name)).toEqual(["bot"]);
		expect(await agentDirs(aviary)).toEqual(["bot"]);
	});
});

test.describe("Remove Agent", () => {
	test.use({
		aviaryYaml: "  - name: other\n    model: vllm/test\n",
	});

	test("with Delete agent data checked, removes the agent and its directory", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary);
		await removeAgent(page, true);

		await expect
			.poll(async () => (await agents(seeded.mcp)).map((a) => a.name))
			.toEqual(["other"]);
		expect(await readAviaryYaml(aviary)).not.toContain("name: bot");
		await expect.poll(() => existsSync(agentDir(aviary, "bot"))).toBe(false);
	});

	test("with Delete agent data unchecked, keeps the agent's directory", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary);
		await removeAgent(page, false);

		await expect
			.poll(async () => (await agents(seeded.mcp)).map((a) => a.name))
			.toEqual(["other"]);
		expect(await readAviaryYaml(aviary)).not.toContain("name: bot");
		expect(existsSync(path.join(agentDir(aviary, "bot"), "MEMORY.md"))).toBe(
			true,
		);
	});

	test("after an unsaved name edit, removes the saved agent or changes nothing", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary);
		const before = await readAviaryYaml(aviary);
		await enter(nameField(page), "renamed");
		await removeAgent(page, true);

		const names = async () => (await agents(seeded.mcp)).map((a) => a.name);
		const failed = page.getByTestId("remove-agent-dialog").getByRole("alert");
		// Either fix #3620 might choose: the saved agent goes, or the removal
		// is refused with a visible error and the config stays as it was.
		if (await failed.isVisible()) {
			expect(await readAviaryYaml(aviary)).toBe(before);
			expect(await names()).toEqual(["bot", "other"]);
			return;
		}
		await expect.poll(names).toEqual(["other"]);
		expect(await readAviaryYaml(aviary)).not.toMatch(/name: (bot|renamed)\b/);
		await expect.poll(() => existsSync(agentDir(aviary, "bot"))).toBe(false);
		expect(existsSync(agentDir(aviary, "renamed"))).toBe(false);

		// The page agrees with the server: the removed agent is not offered.
		await page.reload();
		await expect(page.getByRole("link", { name: "renamed" })).toHaveCount(0);
	});

	test("saves only the removal, leaving other unsaved edits in the draft", async ({
		page,
		aviary,
	}) => {
		const seeded = await seed(aviary);
		await openGeneral(page, aviary, "other");
		await enter(workingDir(page), aviary.home);

		await navigate(page, "/agents/bot/settings");
		await expect(nameField(page)).toHaveValue("bot");
		await removeAgent(page, false);

		await expect
			.poll(async () => (await agents(seeded.mcp)).map((a) => a.name))
			.toEqual(["other"]);
		const other = await agent<AgentConfig & { working_dir?: string }>(
			seeded.mcp,
			"other",
		);
		expect(other?.working_dir ?? "").toBe("");
		expect(await readAviaryYaml(aviary)).not.toContain("working_dir");

		// The edit is still in the draft, unsaved, until Save Changes.
		await navigate(page, "/agents/other/settings");
		await expect(workingDir(page)).toHaveValue(aviary.home);
		await saveSucceeds(page);
		expect(
			(
				await agent<AgentConfig & { working_dir?: string }>(
					seeded.mcp,
					"other",
				)
			)?.working_dir,
		).toBe(aviary.home);
	});
});
