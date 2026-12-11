import { mkdir, readFile, rm, symlink, writeFile } from "node:fs/promises";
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
	content: string;
	error?: string;
	warnings?: string[];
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

async function skill(mcp: MCPClient, name: string): Promise<Skill | undefined> {
	return (await skillsList(mcp)).find((s) => s.name === name);
}

/**
 * Adds hot-tool, a skill with a runtime that aviary.yaml enables, and waits
 * for its tool: proof the watcher synced the MCP tools after the changes
 * made before it.
 */
async function waitForToolSync(mcp: MCPClient, aviary: AviaryServer) {
	await writeSkill(
		configSkills(aviary),
		"hot-tool",
		skillMd("hot-tool", "A skill with a runtime"),
		JSON.stringify({ runtime: { type: "command", binary: "true" } }),
	);
	await expect
		.poll(() => mcp.toolNames(), { timeout: 15_000 })
		.toContain("skill_hot-tool");
}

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

test("a broken aviary-skill.json affects only its own skill", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await writeSkill(
		agentsSkills(aviary),
		"notes",
		skillMd("notes", "Personal notes"),
	);
	await openSkills(page, aviary);

	const broken = await writeSkill(
		agentsSkills(aviary),
		"broken",
		skillMd("broken", "Has a bad manifest"),
		"{ not json",
	);
	await waitForToolSync(mcp, aviary);
	expect(await mcp.toolNames()).toContain("skill_himalaya");
	expect(await names(mcp)).toEqual(
		expect.arrayContaining(["himalaya", "notes", "hot-tool", "broken"]),
	);
	expect((await skill(mcp, "broken"))?.error).toContain("aviary-skill.json");
	expect((await skill(mcp, "himalaya"))?.enabled).toBe(true);

	await refresh(page);
	await expect(card(page, "notes")).toBeVisible();
	await expect(card(page, "himalaya")).toBeVisible();
	await expect(card(page, "broken").getByTestId("skill-error")).toContainText(
		"aviary-skill.json",
	);
	await expect(page.getByTestId("skill-error")).toHaveCount(1);

	await rm(broken, { recursive: true });
	await expect.poll(() => names(mcp)).not.toContain("broken");
	await refresh(page);
	await expect(card(page, "broken")).toHaveCount(0);
	await expect(page.getByTestId("skill-error")).toHaveCount(0);
	await expect(card(page, "notes")).toBeVisible();
	expect(await mcp.toolNames()).toEqual(
		expect.arrayContaining(["skill_himalaya", "skill_hot-tool"]),
	);
});

test("a symlinked skill dir and a symlinked skills root are listed", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	// A skill kept elsewhere, linked into Aviary's own skills dir.
	const linked = await writeSkill(
		path.join(aviary.home, "dev"),
		"linked-skill",
		skillMd("linked-skill", "Linked into the skills dir"),
	);
	await mkdir(configSkills(aviary), { recursive: true });
	await symlink(linked, path.join(configSkills(aviary), "linked-skill"));
	// ~/.agents/skills is itself a link to a dotfiles checkout.
	const dotfiles = path.join(aviary.home, "dotfiles", "skills");
	await writeSkill(
		dotfiles,
		"dotfiles-skill",
		skillMd("dotfiles-skill", "From the linked skills root"),
	);
	await mkdir(path.join(aviary.home, ".agents"), { recursive: true });
	await symlink(dotfiles, agentsSkills(aviary));

	await expect
		.poll(() => names(mcp))
		.toEqual(expect.arrayContaining(["linked-skill", "dotfiles-skill"]));
	expect(await skill(mcp, "linked-skill")).toMatchObject({
		description: "Linked into the skills dir",
		source: "disk",
	});
	expect(await skill(mcp, "dotfiles-skill")).toMatchObject({
		description: "From the linked skills root",
		source: "disk",
	});

	await openSkills(page, aviary);
	await expect(card(page, "linked-skill")).toContainText(
		"Linked into the skills dir",
	);
	await expect(card(page, "dotfiles-skill")).toContainText(
		"From the linked skills root",
	);
});

test("CRLF frontmatter parses, and invalid frontmatter is reported", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await writeSkill(
		agentsSkills(aviary),
		"crlf",
		"---\r\nname: crlf-skill\r\ndescription: CRLF skill\r\n---\r\nBody\r\n",
	);
	await writeSkill(
		agentsSkills(aviary),
		"bad-frontmatter",
		"---\nname: [oops\ndescription: never parsed\n---\nBody\n",
	);

	const crlf = await skill(mcp, "crlf-skill");
	expect(crlf).toMatchObject({ description: "CRLF skill", content: "Body" });
	expect(await names(mcp)).not.toContain("crlf");
	const bad = await skill(mcp, "bad-frontmatter");
	expect(bad?.error).toContain("invalid frontmatter");
	expect(bad?.enabled).toBe(false);

	await openSkills(page, aviary);
	await expect(card(page, "crlf-skill")).toContainText("CRLF skill");
	const badCard = card(page, "bad-frontmatter");
	await expect(badCard.getByTestId("skill-error")).toContainText(
		"invalid frontmatter",
	);
	await expect(
		badCard.getByRole("checkbox", { name: "Enabled" }),
	).toBeDisabled();
	await expect
		.poll(aviary.output)
		.toMatch(/skill failed to load.*bad-frontmatter/);
});

test("name collisions follow the documented precedence and warn", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	// Personal notes named like the builtin, with no aviary-skill.json.
	await writeSkill(
		agentsSkills(aviary),
		"my-himalaya",
		skillMd("himalaya", "My mail notes"),
	);
	// The same name in both disk dirs: Aviary's own dir wins.
	const shared = await writeSkill(
		agentsSkills(aviary),
		"b",
		skillMd("dup", "From the shared dir"),
	);
	const own = await writeSkill(
		configSkills(aviary),
		"a",
		skillMd("dup", "From Aviary's dir"),
	);
	await waitForToolSync(mcp, aviary);

	const himalaya = await skill(mcp, "himalaya");
	expect(himalaya).toMatchObject({
		source: "disk",
		description: "My mail notes",
		enabled: true,
	});
	expect(himalaya?.warnings).toEqual([
		"overrides builtin himalaya; keeps its runtime tool",
	]);
	// Overriding the instructions does not switch the builtin's tool off.
	expect(await mcp.toolNames()).toContain("skill_himalaya");

	const dup = await skill(mcp, "dup");
	expect(dup).toMatchObject({
		description: "From Aviary's dir",
		path: path.join(own, "SKILL.md"),
	});
	expect(dup?.warnings).toEqual([
		`shadows ${path.join(shared, "SKILL.md")}, which has the same name`,
	]);

	await openSkills(page, aviary);
	await expect(
		card(page, "himalaya").getByTestId("skill-warnings"),
	).toContainText("overrides builtin himalaya");
	await expect(card(page, "dup")).toContainText("From Aviary's dir");
	await expect(card(page, "dup").getByTestId("skill-warnings")).toContainText(
		`shadows ${path.join(shared, "SKILL.md")}`,
	);
	await expect.poll(aviary.output).toMatch(/overrides builtin himalaya/);
	await expect.poll(aviary.output).toMatch(/shadows .*which has the same name/);
});
