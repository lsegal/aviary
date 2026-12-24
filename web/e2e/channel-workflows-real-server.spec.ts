import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { channelURL, seedConversation } from "./helpers/channels";
import { MCPClient } from "./helpers/mcpClient";
import { chooseOption } from "./helpers/select";

// A channel's Workflows tab (ChannelWorkflows.vue) against a real server
// (#3309): each test clicks through the tab and reads the task files it left
// in bot's tasks directory. workflows.spec.ts covers the editor on a mocked
// MCP, and workflows-real-server.spec.ts the MCP tools on their own.

test.use({
	viewport: { width: 1280, height: 1000 },
	// bot's Slack channels Team and Ops. Precompiling is off so no background
	// compile rewrites a task file under a test; the compile test turns it on.
	aviaryYaml: `    channels:
      - {type: slack, id: T0TEAM, name: Team, token: xoxb-fake, url: xapp-fake, enabled: false}
      - {type: slack, id: T0OPS, name: Ops, token: xoxb-fake, url: xapp-fake, enabled: false}
scheduler:
  precompute_tasks: false
`,
});

/** A task file in bot's tasks directory. */
interface TaskFile {
	file: string;
	name: string;
	/** The top-level frontmatter fields, as strings. */
	fields: Record<string, string>;
	prompt: string;
}

/** A frontmatter scalar without its quotes. */
function unquote(value: string): string {
	const v = value.trim();
	// YAML's double quotes escape characters past U+FFFF as \UXXXXXXXX,
	// which JSON lacks.
	if (v.startsWith('"'))
		return JSON.parse(
			v.replace(/\\U([0-9A-Fa-f]{8})/g, (_, hex: string) =>
				String.fromCodePoint(Number.parseInt(hex, 16)),
			),
		) as string;
	if (v.startsWith("'")) return v.slice(1, -1).replaceAll("''", "'");
	return v;
}

/** bot's task files as they are on disk. */
async function taskFiles(aviary: AviaryServer): Promise<TaskFile[]> {
	const dir = path.join(aviary.agentDir, "tasks");
	const names = await readdir(dir).catch(() => [] as string[]);
	const files: TaskFile[] = [];
	for (const file of names.filter((n) => n.endsWith(".md")).sort()) {
		const text = await readFile(path.join(dir, file), "utf8");
		const m = /^---\n([\s\S]*?)\n---\n?([\s\S]*)$/.exec(text);
		const fields: Record<string, string> = {};
		for (const line of (m?.[1] ?? "").split("\n")) {
			const kv = /^([a-z_]+):(.*)$/.exec(line);
			if (kv?.[1]) fields[kv[1]] = unquote(kv[2] ?? "");
		}
		files.push({
			file,
			name: fields.name || file.slice(0, -3),
			fields,
			prompt: (m?.[2] ?? text).trim(),
		});
	}
	return files;
}

/** The task called name on disk, or undefined. */
async function taskFile(
	aviary: AviaryServer,
	name: string,
): Promise<TaskFile | undefined> {
	return (await taskFiles(aviary)).find((t) => t.name === name);
}

/** Expects the task called name on disk with prompt, and returns it. */
async function expectTask(
	aviary: AviaryServer,
	name: string,
	prompt: string,
): Promise<TaskFile> {
	const found = await taskFile(aviary, name);
	expect(
		found,
		`task ${name} in ${JSON.stringify(await taskFiles(aviary))}`,
	).toBeDefined();
	expect(found?.prompt).toBe(prompt);
	return found as TaskFile;
}

const call = (aviary: AviaryServer, tool: string, args: object = {}) =>
	new MCPClient(aviary).callTool(tool, args);

/** Creates a workflow on channel through task_schedule. */
const seedWorkflow = (
	aviary: AviaryServer,
	name: string,
	channel: string,
	content: string,
	args: Record<string, unknown> = {},
) =>
	call(aviary, "task_schedule", {
		agent: "bot",
		name,
		trigger: "message",
		channel,
		content,
		precompile: false,
		...args,
	});

/** Opens the Workflows tab of bot's channel called name. */
async function openWorkflows(page: Page, aviary: AviaryServer, name: string) {
	await page.goto(`${channelURL(aviary, name)}/settings?tab=workflows`);
	await expect(page.getByTestId("channel-workflows")).toBeVisible();
	await expect(page.getByTestId("workflow-add")).toBeVisible();
}

/** The Workflows tab's row for the workflow called name. */
const row = (page: Page, name: string): Locator =>
	page.locator(
		`[data-testid="workflow-row"][data-workflow=${JSON.stringify(name)}]`,
	);

const form = (page: Page) => page.getByTestId("workflow-form");
const formError = (page: Page) => form(page).getByRole("alert");
const saveButton = (page: Page) => page.getByTestId("workflow-save");

/** Opens Add workflow and fills in its name and prompt. */
async function startNew(page: Page, name: string, prompt: string) {
	await page.getByTestId("workflow-add").click();
	await expect(form(page)).toBeVisible();
	await page.getByTestId("workflow-name").fill(name);
	await page.getByTestId("workflow-content").fill(prompt);
}

/** Opens the row's Edit form for the workflow called name. */
async function startEdit(page: Page, name: string) {
	await row(page, name).getByTestId("workflow-edit").click();
	await expect(form(page)).toBeVisible();
	await expect(
		form(page).getByRole("heading", { name: `Edit ${name}`, exact: true }),
	).toBeVisible();
}

/** Saves the form and expects it to close with no error. */
async function saveSucceeds(page: Page) {
	await saveButton(page).click();
	await expect(form(page)).toHaveCount(0);
}

/** Saves the form and expects it to stay open with an error matching text. */
async function saveFails(page: Page, text: string | RegExp) {
	await saveButton(page).click();
	await expect(formError(page)).toContainText(text);
	await expect(form(page)).toBeVisible();
}

const sendVia = (page: Page) => form(page).getByLabel("Send Via");

test.describe("name collisions never overwrite another task's file", () => {
	test.fail(true, "#3304");

	test("creating Report X keeps scheduled task report-x", async ({
		page,
		aviary,
	}) => {
		await call(aviary, "task_schedule", {
			agent: "bot",
			name: "report-x",
			schedule: "0 4 * * *",
			content: "Scheduled report.",
			precompile: false,
		});
		await openWorkflows(page, aviary, "Team");
		await startNew(page, "Report X", "Workflow report.");
		await saveSucceeds(page).catch(() => {});

		await expectTask(aviary, "report-x", "Scheduled report.");
		await expectTask(aviary, "Report X", "Workflow report.");
	});

	test("renaming spaced name to TRIAGE keeps triage", async ({
		page,
		aviary,
	}) => {
		await seedWorkflow(aviary, "triage", "Team", "Triage prompt.");
		await seedWorkflow(aviary, "spaced name", "Team", "Spaced prompt.");
		await openWorkflows(page, aviary, "Team");
		await startEdit(page, "spaced name");
		await page.getByTestId("workflow-name").fill("TRIAGE");
		await saveSucceeds(page).catch(() => {});

		await expectTask(aviary, "triage", "Triage prompt.");
		await expectTask(aviary, "TRIAGE", "Spaced prompt.");
		expect(await taskFile(aviary, "spaced name")).toBeUndefined();
	});

	test("creating deploy staging keeps deploy-staging", async ({
		page,
		aviary,
	}) => {
		await seedWorkflow(aviary, "deploy-staging", "Team", "First deploy.");
		await openWorkflows(page, aviary, "Team");
		await startNew(page, "deploy staging", "Second deploy.");
		await saveSucceeds(page).catch(() => {});

		await expectTask(aviary, "deploy-staging", "First deploy.");
		await expectTask(aviary, "deploy staging", "Second deploy.");
	});
});

test("Add workflow refuses a workflow name another channel has", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#3305");
	await seedWorkflow(aviary, "triage", "Team", "Team triage prompt.", {
		match: "*crash*",
	});
	await openWorkflows(page, aviary, "Ops");
	await startNew(page, "triage", "Ops new prompt.");
	await saveFails(page, "triage");

	const team = await expectTask(aviary, "triage", "Team triage prompt.");
	expect(team.fields).toMatchObject({ channel: "Team", match: "*crash*" });
	await openWorkflows(page, aviary, "Team");
	await expect(row(page, "triage")).toBeVisible();
});

test("Save works again after a rename whose update failed", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#3306");
	await seedWorkflow(aviary, "sess-none", "Team", "Rename me.");
	await openWorkflows(page, aviary, "Team");
	await startEdit(page, "sess-none");
	await chooseOption(sendVia(page), "channel: Ops");
	// Ops goes away while the form is open, so the update after the rename
	// is refused.
	await call(aviary, "channel_remove", { agent: "bot", channel: "Ops" });
	await page.getByTestId("workflow-name").fill("renamed");
	await saveFails(page, /Ops/);

	await chooseOption(sendVia(page), "silent");
	await saveSucceeds(page);
	const saved = await expectTask(aviary, "renamed", "Rename me.");
	expect(saved.fields.target ?? "").toBe("");
	expect(await taskFile(aviary, "sess-none")).toBeUndefined();
	await expect(row(page, "renamed")).toBeVisible();
});

test.describe("Send Via needs a pick", () => {
	test.fail(true, "#3306");

	for (const via of ["a session", "a Code Loop job"]) {
		test(`for ${via}`, async ({ page, aviary }) => {
			await openWorkflows(page, aviary, "Team");
			await startNew(page, "no-target", "Send it somewhere.");
			await chooseOption(sendVia(page), via);
			if (await saveButton(page).isEnabled()) {
				await saveButton(page).click();
				// Settles as an error in the form, or the form closing.
				await expect(
					formError(page).or(page.getByTestId("workflow-add")),
				).toBeVisible();
				await expect(formError(page)).toBeVisible();
			}
			await expect(form(page)).toBeVisible();
			expect(await taskFile(aviary, "no-target")).toBeUndefined();
		});
	}
});

test("Compile failed shows in the row and the channel card", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#3307");
	await openWorkflows(page, aviary, "Team");
	await startNew(page, "compiles", "Reply with the word ok.");
	// bot's model, vllm/test, has no server, so the compile fails.
	await form(page).getByLabel("Try to precompile").check();
	await saveSucceeds(page);
	expect((await taskFile(aviary, "compiles"))?.fields.precompile).toBe("true");

	await expect
		.poll(
			() =>
				call(aviary, "task_compile_query", { agent: "bot", task: "compiles" }),
			{ timeout: 30_000 },
		)
		.toContain('"failed"');
	// The task's own page loads its compile attempts.
	await page.goto(`${aviary.url}/agents/bot/tasks/compiles`);
	await expect(
		page
			.getByTestId("compiled-status-chip")
			.filter({ hasText: "Compile failed" })
			.first(),
	).toBeVisible();

	await openWorkflows(page, aviary, "Team");
	await expect(
		row(page, "compiles").getByTestId("compiled-status-chip"),
	).toHaveText("Compile failed");
	await page.goto(channelURL(aviary, "Team"));
	const card = page.locator(
		'[data-testid="workflow-card"][data-workflow="compiles"]',
	);
	await expect(card.getByTestId("compiled-status-chip")).toHaveText(
		"Compile failed",
	);
});

test("create, edit, pause and delete a workflow from the tab", async ({
	page,
	aviary,
}) => {
	await seedConversation(aviary, "C1", ["prod crash", "all good"]);
	await openWorkflows(page, aviary, "Team");
	await expect(page.getByTestId("workflows-empty")).toBeVisible();

	await startNew(page, "crashes", "Triage the crash.");
	await chooseOption(form(page).getByLabel("Source entry"), /C1/);
	await page.getByTestId("workflow-match").fill("*crash*");
	await expect(
		page.locator(
			'[data-testid="workflow-preview-message"][data-matches="true"]',
		),
	).toHaveCount(1);
	await chooseOption(form(page).getByLabel("Overlap"), "Skip the new run");
	await chooseOption(sendVia(page), "channel: Ops");
	await saveSucceeds(page);

	let saved = await expectTask(aviary, "crashes", "Triage the crash.");
	expect(saved.fields).toMatchObject({
		trigger: "message",
		channel: "Team",
		entry: "C1",
		match: "*crash*",
		overlap: "skip",
		target: "channel:Ops",
	});
	await expect(row(page, "crashes")).toContainText(
		"messages matching *crash* on C1 · sends to Ops",
	);

	await startEdit(page, "crashes");
	await page.getByTestId("workflow-match").fill("*deploy*");
	await page.getByTestId("workflow-content").fill("Triage the deploy.");
	await chooseOption(sendVia(page), "reply to the source conversation");
	await saveSucceeds(page);
	saved = await expectTask(aviary, "crashes", "Triage the deploy.");
	expect(saved.fields).toMatchObject({
		match: "*deploy*",
		entry: "C1",
		target: "reply",
	});

	await row(page, "crashes")
		.getByRole("switch", { name: "crashes enabled" })
		.click();
	await expect(row(page, "crashes").getByText("Paused")).toBeVisible();
	await expect
		.poll(async () => (await taskFile(aviary, "crashes"))?.fields.enabled)
		.toBe("false");

	await row(page, "crashes").getByTestId("workflow-delete").click();
	await page
		.getByTestId("workflow-delete-dialog")
		.getByRole("button", { name: "Delete", exact: true })
		.click();
	await expect(row(page, "crashes")).toHaveCount(0);
	await expect.poll(() => taskFile(aviary, "crashes")).toBeUndefined();
});

test("delete a workflow from the edit form's Danger Zone", async ({
	page,
	aviary,
}) => {
	await seedWorkflow(aviary, "keep", "Team", "Keep me.");
	await seedWorkflow(aviary, "drop", "Team", "Drop me.");
	await openWorkflows(page, aviary, "Team");
	await startEdit(page, "drop");
	await page.getByTestId("workflow-danger-delete").click();
	await page
		.getByTestId("workflow-delete-dialog")
		.getByRole("button", { name: "Delete", exact: true })
		.click();
	await expect(form(page)).toHaveCount(0);
	await expect(row(page, "drop")).toHaveCount(0);
	await expect.poll(() => taskFile(aviary, "drop")).toBeUndefined();
	await expectTask(aviary, "keep", "Keep me.");
});

for (const name of ["nightly triage", "🚀 deploys"]) {
	test(`the row link opens workflow ${name}'s page`, async ({
		page,
		aviary,
	}) => {
		await openWorkflows(page, aviary, "Team");
		await startNew(page, name, "Handle it.");
		await saveSucceeds(page);
		await expectTask(aviary, name, "Handle it.");

		await row(page, name).getByTestId("workflow-open").click();
		await expect(page).toHaveURL(
			`${aviary.url}/agents/bot/tasks/${encodeURIComponent(name)}`,
		);
		await expect(page.getByText(name, { exact: true }).first()).toBeVisible();
	});
}

test("a name with / is refused and nothing is written", async ({
	page,
	aviary,
}) => {
	await openWorkflows(page, aviary, "Team");
	await startNew(page, "a/b", "Never saved.");
	await saveFails(page, 'cannot contain "/"');
	expect(await taskFiles(aviary)).toEqual([]);
});
