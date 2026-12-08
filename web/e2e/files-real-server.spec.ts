import { readdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";

// The Files page against a real server and a real agent directory. The page's
// own behavior is covered with a mocked server in
// web/src/scenarios/agent-files-page.component.test.ts.

async function openFile(page: Page, aviary: AviaryServer, file: string) {
	await page.goto(
		`${aviary.url}/agents/bot/files?file=${encodeURIComponent(file)}`,
	);
	await expect(page.getByTestId("settings-title")).toHaveText(file);
	return page.getByTestId("agent-file-editor");
}

async function save(page: Page) {
	const bar = page.getByTestId("agent-file-bar");
	await bar.getByRole("button", { name: "Save", exact: true }).click();
	await expect(bar.getByText("Saved", { exact: true })).toBeVisible();
}

test("saving a file writes exactly what was typed to disk", async ({
	page,
	aviary,
}) => {
	const onDisk = path.join(aviary.agentDir, "NOTES.md");
	const untouched = path.join(aviary.agentDir, "AGENTS.md");
	await writeFile(onDisk, "# Notes\n\nfirst line\n");
	await writeFile(untouched, "# Agents\n");

	const editor = await openFile(page, aviary, "NOTES.md");
	await expect(editor).toHaveValue("# Notes\n\nfirst line\n");

	// Trailing spaces, a tab, non-ASCII text and no final newline all survive.
	const typed =
		"# Notes\n\ntwo spaces  \n\tcafé 日本語 🐦\n\n<b>&amp;</b> \\n end";
	await editor.fill(typed);
	await save(page);

	expect(await readFile(onDisk)).toEqual(Buffer.from(typed, "utf8"));
	expect(await readFile(untouched, "utf8")).toBe("# Agents\n");

	await page.reload();
	await expect(editor).toHaveValue(typed);
});

test("a file name with spaces and URL characters opens and saves", async ({
	page,
	aviary,
}) => {
	const name = "a b#c?&.md";
	await writeFile(path.join(aviary.agentDir, "AGENTS.md"), "# Agents\n");
	await writeFile(path.join(aviary.agentDir, name), "odd name\n");

	// From the sidebar, which builds the link itself.
	await openFile(page, aviary, "AGENTS.md");
	await page
		.getByTestId("sidebar-files")
		.getByTestId("file-row")
		.filter({ hasText: name })
		.getByTestId("sidebar-item-link")
		.click();
	const editor = page.getByTestId("agent-file-editor");
	await expect(page.getByTestId("settings-title")).toHaveText(name);
	await expect(editor).toHaveValue("odd name\n");

	// And from its URL.
	await page.reload();
	await expect(editor).toHaveValue("odd name\n");
	await editor.fill("saved under an odd name\n");
	await save(page);

	expect(await readFile(path.join(aviary.agentDir, name), "utf8")).toBe(
		"saved under an odd name\n",
	);
	const markdown = (await readdir(aviary.agentDir)).filter((f) =>
		f.endsWith(".md"),
	);
	expect(markdown.sort()).toEqual(["AGENTS.md", name].sort());
});

test("a ?file that does not exist opens no other file and creates nothing", async ({
	page,
	aviary,
}) => {
	const agents = path.join(aviary.agentDir, "AGENTS.md");
	await writeFile(agents, "# Agents\n");

	const editor = await openFile(page, aviary, "missing.md");
	await expect(page.getByTestId("agent-file-missing")).toContainText(
		"missing.md does not exist",
	);
	await expect(editor).toHaveValue("");
	await expect(editor).toBeDisabled();
	await expect(page.getByTestId("agent-file-save")).toBeDisabled();

	expect(await readFile(agents, "utf8")).toBe("# Agents\n");
	expect(await readdir(aviary.agentDir)).not.toContain("missing.md");
});

test("saving a file that changed on disk asks before replacing it", async ({
	page,
	aviary,
}) => {
	const onDisk = path.join(aviary.agentDir, "NOTES.md");
	await writeFile(onDisk, "v1");
	const editor = await openFile(page, aviary, "NOTES.md");
	await expect(editor).toHaveValue("v1");

	await editor.fill("mine");
	await writeFile(onDisk, "agent saved memory");
	const saveButton = page.getByTestId("agent-file-save");
	const prompt = page.getByTestId("overwrite-file-dialog");
	await saveButton.click();
	await expect(prompt).toBeVisible();
	expect(await readFile(onDisk, "utf8")).toBe("agent saved memory");

	await prompt.getByRole("button", { name: "Discard and reload" }).click();
	await expect(prompt).toHaveCount(0);
	await expect(editor).toHaveValue("agent saved memory");

	// Overwriting is the user's choice.
	await editor.fill("mine");
	await writeFile(onDisk, "agent saved more");
	await saveButton.click();
	await prompt.getByRole("button", { name: "Overwrite" }).click();
	await expect(prompt).toHaveCount(0);
	expect(await readFile(onDisk, "utf8")).toBe("mine");
});
