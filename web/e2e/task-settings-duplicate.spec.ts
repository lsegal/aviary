import { expect, type Page, test } from "@playwright/test";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";
import { chooseValue } from "./helpers/select";

// The task settings page's Duplicate (#1692): the same copy the Scheduled
// Tasks list's Duplicate makes (#1465), for every task type, asking which
// version to copy while the page has unsaved edits.

type Task = Record<string, unknown> & { name: string };
interface Config {
	agents: (Record<string, unknown> & { name: string; tasks: Task[] })[];
}

/**
 * Mocks agent "assistant" with a prompt, script, project and workflow task,
 * and watched projects o/r and o/other; config_save keeps what it saves.
 */
async function mockTaskSettings(page: Page) {
	let config: Config = {
		agents: [
			{
				name: "assistant",
				model: "x/y",
				channels: [{ type: "signal", id: "signal", deliver_to: "+1" }],
				projects: [{ target: "o/r" }, { target: "o/other" }],
				tasks: [
					{
						name: "daily-report",
						trigger: "daily",
						at: "02:00",
						prompt: "write the report",
						target: "channel:signal",
						from_file: true,
						file: "tasks/daily-report.md",
					},
					{
						name: "disk-check",
						type: "script",
						every: "1h",
						prompt: "return 'ok'",
					},
					{
						name: "ci-watch",
						type: "project",
						project: "o/r",
						trigger: "daily",
						at: "03:00",
						model: "cli/claude/opus",
						prompt: "watch o/r ci",
						precompile: true,
						compiled: "return 'stale'",
					},
					{
						name: "triage",
						trigger: "message",
						channel: "signal",
						match: "bug*",
						prompt: "triage the report",
						compiled: "return 'stale'",
					},
				],
			},
		],
	};
	const saves: Config[] = [];
	await setAuthToken(page);
	await mockMCP(page, {
		agent_list: [
			{ id: "assistant", name: "assistant", model: "x/y", state: "idle" },
		],
		config_get: () => config,
		config_save: (args) => {
			config = JSON.parse(String(args?.config ?? "{}"));
			saves.push(config);
			return "ok";
		},
		config_validate: [],
		auth_list: [],
		tool_list: [],
		job_list: [],
		job_query: [],
		session_list: [],
		task_compile_query: [],
		task_preview: { description: "daily at 02:00 (UTC)", next: [] },
	});
	return saves;
}

/** The task named name in the last saved config. */
function savedTask(saves: Config[], name: string): Task | undefined {
	return saves.at(-1)?.agents[0].tasks.find((t) => t.name === name);
}

const duplicateButton = (page: Page) =>
	page.getByTestId("task-settings-duplicate");

for (const task of ["daily-report", "disk-check", "ci-watch", "triage"])
	test(`${task}'s settings header shows Duplicate`, async ({ page }) => {
		await mockTaskSettings(page);
		await page.goto(`/agents/assistant/tasks?task=${task}`);
		await expect(
			page.getByTestId("settings-breadcrumb").getByText(task),
		).toBeVisible();
		await expect(duplicateButton(page)).toBeVisible();
		await expect(duplicateButton(page)).toHaveAccessibleName("Duplicate");
	});

test("Duplicate copies a task through the create form and opens the copy", async ({
	page,
}) => {
	const saves = await mockTaskSettings(page);
	await page.goto("/agents/assistant/tasks?task=daily-report");
	await duplicateButton(page).click();

	const dialog = page.getByRole("dialog", { name: "Duplicate daily-report" });
	await expect(dialog.getByLabel("Task name")).toHaveValue("daily-report-2");
	await expect(dialog.getByLabel("Prompt")).toHaveValue("write the report");
	await dialog.getByRole("button", { name: "Create" }).click();
	await expect(dialog).toBeHidden();

	await expect(page).toHaveURL(
		/\/agents\/assistant\/tasks\?task=daily-report-2$/,
	);
	await expect(page.locator("#settings-task-prompt")).toHaveValue(
		"write the report",
	);
	const copy = savedTask(saves, "daily-report-2");
	expect(copy).toMatchObject({
		trigger: "daily",
		at: "02:00",
		prompt: "write the report",
		target: "channel:signal",
	});
	expect(copy).not.toHaveProperty("file");
});

test("a project task's Duplicate defaults to its project and can pick another", async ({
	page,
}) => {
	const saves = await mockTaskSettings(page);
	await page.goto("/agents/assistant/tasks?task=ci-watch");
	await duplicateButton(page).click();

	const dialog = page.getByRole("dialog", { name: "Duplicate ci-watch" });
	await expect(dialog.getByLabel("Task name")).toHaveValue("ci-watch-2");
	const project = dialog.getByLabel("Project", { exact: true });
	await expect(project).toHaveValue("o/r");
	await chooseValue(project, "o/other");
	await dialog.getByTestId("task-duplicate-replace").click();
	await dialog.getByRole("button", { name: "Create" }).click();
	await expect(dialog).toBeHidden();

	await expect(page).toHaveURL(/\/agents\/assistant\/tasks\?task=ci-watch-2$/);
	const copy = savedTask(saves, "ci-watch-2");
	expect(copy).toMatchObject({
		type: "project",
		project: "o/other",
		model: "cli/claude/opus",
		prompt: "watch o/other ci",
		precompile: true,
	});
	expect(copy).not.toHaveProperty("compiled");
});

test("a workflow's Duplicate copies it straight away and opens the copy", async ({
	page,
}) => {
	const saves = await mockTaskSettings(page);
	await page.goto("/agents/assistant/tasks?task=triage");
	await duplicateButton(page).click();

	await expect(page).toHaveURL(/\/agents\/assistant\/tasks\?task=triage-2$/);
	const copy = savedTask(saves, "triage-2");
	expect(copy).toMatchObject({
		trigger: "message",
		channel: "signal",
		match: "bug*",
		prompt: "triage the report",
		from_file: true,
	});
	expect(copy).not.toHaveProperty("compiled");
});

test("with unsaved edits Duplicate asks which version and keeps the edits", async ({
	page,
}) => {
	const saves = await mockTaskSettings(page);
	await page.goto("/agents/assistant/tasks?task=daily-report");
	const prompt = page.locator("#settings-task-prompt");
	await expect(prompt).toHaveValue("write the report");
	await prompt.fill("write the edited report");

	// The saved version copies the task as saved.
	await duplicateButton(page).click();
	const ask = page.getByTestId("task-duplicate-version-dialog");
	await expect(ask).toBeVisible();
	await ask.getByTestId("task-duplicate-saved").click();
	const dialog = page.getByRole("dialog", { name: "Duplicate daily-report" });
	await expect(dialog.getByLabel("Prompt")).toHaveValue("write the report");
	await dialog.getByRole("button", { name: "Cancel" }).click();
	await expect(dialog).toBeHidden();

	// Cancel copies nothing and keeps the edits.
	await duplicateButton(page).click();
	await ask.getByTestId("task-duplicate-version-cancel").click();
	await expect(ask).toBeHidden();
	await expect(prompt).toHaveValue("write the edited report");

	// With my edits copies the edited form.
	await duplicateButton(page).click();
	await ask.getByTestId("task-duplicate-edited").click();
	await expect(ask).toBeHidden();
	await expect(dialog.getByLabel("Prompt")).toHaveValue(
		"write the edited report",
	);
	await dialog.getByRole("button", { name: "Create" }).click();
	await expect(page).toHaveURL(
		/\/agents\/assistant\/tasks\?task=daily-report-2$/,
	);
	expect(savedTask(saves, "daily-report-2")?.prompt).toBe(
		"write the edited report",
	);
	// The source was not saved, and its edits are still on its page.
	expect(savedTask(saves, "daily-report")?.prompt).toBe("write the report");
	await page.goBack();
	await expect(page).toHaveURL(
		/\/agents\/assistant\/tasks\?task=daily-report$/,
	);
	await expect(prompt).toHaveValue("write the edited report");
});

test("on a narrow phone Duplicate moves into the header's … menu when it does not fit", async ({
	browser,
}) => {
	const context = await browser.newContext({
		viewport: { width: 320, height: 740 },
		hasTouch: false,
		isMobile: false,
		ignoreHTTPSErrors: true,
	});
	const page = await context.newPage();
	await mockTaskSettings(page);
	await page.goto("/agents/assistant/tasks?task=daily-report");
	const actions = page.getByTestId("settings-actions");
	const more = page.getByTestId("header-overflow");
	const oneLine = async () => {
		// The row is right-aligned, so an overflow would run off its left.
		const overflow = await actions.evaluate((el) => {
			const row = el.getBoundingClientRect();
			return [...el.children].some((child) => {
				const box = child.getBoundingClientRect();
				return (
					box.width > 0 &&
					(box.left < row.left - 0.5 || box.right > row.right + 0.5)
				);
			});
		});
		expect(overflow).toBe(false);
		await expect(
			actions.getByRole("button", { name: "Save Changes" }),
		).toBeInViewport();
	};

	// As icons the actions fit, so Duplicate stays in place.
	await expect(duplicateButton(page)).toBeInViewport();
	await expect(more).toHaveCount(0);
	await oneLine();

	// At a larger text size (#1093) they do not, so they move into "…".
	await page.evaluate(() => {
		document.documentElement.style.fontSize = "24px";
	});
	await expect(more).toBeVisible();
	await expect(duplicateButton(page)).toHaveCount(0);
	await oneLine();
	await more.click();
	await page
		.getByTestId("header-overflow-items")
		.getByTestId("task-settings-duplicate")
		.click();
	await expect(
		page.getByRole("dialog", { name: "Duplicate daily-report" }),
	).toBeVisible();
	await page.keyboard.press("Escape");

	// Back at the normal size they come back out of the menu.
	await page.evaluate(() => {
		document.documentElement.style.fontSize = "";
	});
	await expect(duplicateButton(page)).toBeInViewport();
	await expect(more).toHaveCount(0);
	await context.close();
});
