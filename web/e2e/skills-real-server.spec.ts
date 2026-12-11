import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";

// Skill discovery against a real server: the watcher, the registry, the MCP
// tool sync and System → Skills. The registry and watcher have unit tests in
// skills/, and the page has mocked tests in SettingsSkillsTab.test.ts.

test.use({
	aviaryYaml: `skills:
  himalaya:
    enabled: true
  hot-tool:
    enabled: true
`,
});

interface Skill {
	name: string;
	description: string;
	source: string;
	enabled: boolean;
	path: string;
}

/** ~/.agents/skills under the server's temp HOME. */
const agentsSkills = (aviary: AviaryServer) =>
	path.join(aviary.home, ".agents", "skills");

/** Aviary's own skills dir, under its temp config dir. */
const configSkills = (aviary: AviaryServer) =>
	path.join(aviary.dataDir, "skills");

/** Writes root/dir/SKILL.md, and aviary-skill.json when a manifest is given. */
async function writeSkill(
	root: string,
	dir: string,
	skill: string,
	manifest?: string,
): Promise<string> {
	const skillDir = path.join(root, dir);
	await mkdir(skillDir, { recursive: true });
	await writeFile(path.join(skillDir, "SKILL.md"), skill);
	if (manifest !== undefined)
		await writeFile(path.join(skillDir, "aviary-skill.json"), manifest);
	return skillDir;
}

const skillMd = (name: string, description: string) =>
	`---\nname: ${name}\ndescription: ${description}\n---\n\n# ${name}\n`;

async function skillsList(mcp: MCPClient): Promise<Skill[]> {
	return JSON.parse(await mcp.callTool("skills_list")) as Skill[];
}

const names = async (mcp: MCPClient) =>
	(await skillsList(mcp)).map((s) => s.name);

/** An installed skill's card on System → Skills. */
const card = (page: Page, name: string) =>
	page.getByTestId("installed-skill").filter({
		has: page.getByRole("heading", { level: 4, name, exact: true }),
	});

/** Reloads the page's skill list from the server, without a page reload. */
async function refresh(page: Page) {
	const button = page.getByRole("button", { name: "Refresh", exact: true });
	await button.click();
	await expect(button).toBeEnabled();
}

async function openSkills(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/skills`);
	await expect(card(page, "himalaya")).toBeVisible();
}

test("skills added to and removed from either disk dir show up without a restart", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await openSkills(page, aviary);
	expect(await mcp.toolNames()).toContain("skill_himalaya");
	expect(await mcp.toolNames()).not.toContain("skill_hot-tool");

	const shared = await writeSkill(
		agentsSkills(aviary),
		"shared-notes",
		skillMd("shared-notes", "Notes from the shared dir"),
	);
	const own = await writeSkill(
		configSkills(aviary),
		"own-notes",
		skillMd("own-notes", "Notes from Aviary's dir"),
	);
	// Enabled in aviary.yaml before it exists, so the watcher registers its
	// tool when it appears.
	const tool = await writeSkill(
		configSkills(aviary),
		"hot-tool",
		skillMd("hot-tool", "A skill with a runtime"),
		JSON.stringify({ runtime: { type: "command", binary: "true" } }),
	);

	await expect
		.poll(() => names(mcp))
		.toEqual(expect.arrayContaining(["shared-notes", "own-notes", "hot-tool"]));
	const listed = await skillsList(mcp);
	expect(listed.find((s) => s.name === "shared-notes")).toMatchObject({
		description: "Notes from the shared dir",
		source: "disk",
		path: path.join(shared, "SKILL.md"),
	});
	expect(listed.find((s) => s.name === "own-notes")).toMatchObject({
		description: "Notes from Aviary's dir",
		source: "disk",
		path: path.join(own, "SKILL.md"),
	});
	await expect
		.poll(() => mcp.toolNames(), { timeout: 15_000 })
		.toContain("skill_hot-tool");
	expect(await mcp.toolNames()).toContain("skill_himalaya");

	await refresh(page);
	await expect(card(page, "shared-notes")).toContainText(
		"Notes from the shared dir",
	);
	await expect(card(page, "own-notes")).toContainText(
		"Notes from Aviary's dir",
	);
	await expect(card(page, "hot-tool")).toBeVisible();

	await rm(shared, { recursive: true });
	await rm(own, { recursive: true });
	await rm(tool, { recursive: true });

	await expect
		.poll(() => names(mcp))
		.not.toEqual(expect.arrayContaining(["shared-notes"]));
	expect(await names(mcp)).not.toContain("own-notes");
	expect(await names(mcp)).not.toContain("hot-tool");
	await expect
		.poll(() => mcp.toolNames(), { timeout: 15_000 })
		.not.toContain("skill_hot-tool");
	expect(await mcp.toolNames()).toContain("skill_himalaya");

	await refresh(page);
	await expect(card(page, "shared-notes")).toHaveCount(0);
	await expect(card(page, "own-notes")).toHaveCount(0);
	await expect(card(page, "hot-tool")).toHaveCount(0);
	await expect(card(page, "himalaya")).toBeVisible();
});

test("enabling a disk skill on the page saves it to aviary.yaml", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await writeSkill(
		agentsSkills(aviary),
		"notes",
		skillMd("notes", "Personal notes"),
	);
	const configPath = path.join(aviary.dataDir, "aviary.yaml");
	const before = await readFile(configPath, "utf8");
	expect(before).not.toMatch(/^\s+notes:/m);

	await openSkills(page, aviary);
	const notes = card(page, "notes");
	await expect(notes).toContainText("disabled");
	await notes.getByRole("checkbox", { name: "Enabled" }).check();
	await expect(notes).toContainText("enabled");
	const save = page.getByRole("button", { name: "Save Changes" });
	await save.click();
	await expect(save).toBeEnabled();

	await expect
		.poll(async () => (await skillsList(mcp)).find((s) => s.name === "notes"))
		.toMatchObject({ enabled: true });
	const after = await readFile(configPath, "utf8");
	expect(after).toMatch(/^\s+notes:\n\s+enabled: true$/m);
	// The rest of the config is still there.
	expect(after).toMatch(/^\s+himalaya:\n\s+enabled: true$/m);
	expect(after).toMatch(/^\s+port: \d+$/m);
	expect(after).toMatch(/^\s+no_tls: true$/m);
	expect(after).toMatch(/^\s+- name: bot$/m);
	expect(after).toMatch(/^\s+model: vllm\/test$/m);
	expect(
		(await skillsList(mcp)).find((s) => s.name === "himalaya"),
	).toMatchObject({ enabled: true });

	await page.reload();
	await expect(card(page, "notes")).toContainText("enabled");
	await expect(
		card(page, "notes").getByRole("checkbox", { name: "Enabled" }),
	).toBeChecked();
});
