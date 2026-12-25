import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test as serverTest } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";
import {
	FAIL_MARKER,
	replyTo,
	SLOW_MARKER,
	type StandInModel,
	startStandInModel,
} from "./helpers/standInModel";

// A scheduled task's page (/agents/<agent>/tasks/<task>) and its run pages
// against a real server: the scheduler and job store run, and bot's model,
// vllm/test, is a local stand-in that replies "reply to <prompt>" (#3394).
// TaskView.test.ts and the task dashboard component scenario cover the page
// with mocked data.
//
// Tests marked test.fail reproduce open bugs, so they fail on purpose until
// the fix lands. The fix's PR removes the marker.

const test = serverTest.extend<{ model: StandInModel }>({
	// biome-ignore lint/correctness/noEmptyPattern: Playwright needs the destructuring.
	model: async ({}, use) => {
		const model = await startStandInModel();
		await use(model);
		await model.close();
	},
	aviaryYaml: async ({ model }, use) => {
		// No precompiling: analysis requests would reach the stand-in too.
		await use(`models:
  providers:
    vllm:
      base_uri: ${model.url}
scheduler:
  precompute_tasks: false
`);
	},
});

/** Adds a prompt task to bot that fires hourly, so it only runs on demand. */
async function addTask(
	aviary: AviaryServer,
	name: string,
	prompt: string,
	...flags: string[]
) {
	await aviary.cli(
		"task",
		"add",
		"bot",
		name,
		prompt,
		"--every",
		"1h",
		...flags,
	);
}

interface Job {
	id: string;
	status: string;
}

/** bot's jobs for task, as job_list returns them. */
async function jobs(mcp: MCPClient, task: string): Promise<Job[]> {
	const text = await mcp.callTool("job_list", { task: `bot/${task}` });
	return (JSON.parse(text || "[]") as Job[] | null) ?? [];
}

/** Waits until task has count jobs and none is still pending or running. */
async function waitForRuns(mcp: MCPClient, task: string, count: number) {
	await expect
		.poll(
			async () => {
				const list = await jobs(mcp, task);
				return (
					list.length === count &&
					list.every((j) => !["pending", "in_progress"].includes(j.status))
				);
			},
			{ timeout: 30_000 },
		)
		.toBe(true);
}

/** Runs task now through the CLI and waits for that run to finish. */
async function runAndWait(
	aviary: AviaryServer,
	mcp: MCPClient,
	task: string,
	before: number,
) {
	await aviary.cli("task", "run", `bot/${task}`);
	await waitForRuns(mcp, task, before + 1);
}

const taskURL = (aviary: AviaryServer, task: string) =>
	`${aviary.url}/agents/bot/tasks/${encodeURIComponent(task)}`;

const chip = (page: Page, text: RegExp) =>
	page.getByTestId("stat-chip").filter({ hasText: text });

const runRows = (page: Page) => page.getByTestId("task-run-row");

const runLog = (scope: Page | Locator) =>
	scope.getByTestId("task-run-log-output");

/** Expects a run's log to show prompt and its reply, and none of others. */
async function expectOnlyRun(log: Locator, prompt: string, others: string[]) {
	await expect(log).toContainText(prompt);
	await expect(log).toContainText(replyTo(prompt));
	for (const other of others) await expect(log).not.toContainText(other);
}

test.fail(
	// #3392: a run's log is only that run's turn, not the whole session.
	"a run's page shows only its own prompt and reply",
	async ({ page, aviary }) => {
		const mcp = new MCPClient(aviary);
		await addTask(aviary, "echo", "first prompt");
		await runAndWait(aviary, mcp, "echo", 0);
		await aviary.cli("task", "update", "bot/echo", "--prompt", "second prompt");
		await runAndWait(aviary, mcp, "echo", 1);

		const [newest, oldest] = await jobs(mcp, "echo").then((list) =>
			[...list].sort((a, b) => b.id.localeCompare(a.id)),
		);
		await page.goto(`${taskURL(aviary, "echo")}/runs/${oldest.id}`);
		const runPage = page.getByTestId("task-run-page");
		await expect(runPage.getByTestId("task-run-log-title")).toHaveText(
			`Run ${oldest.id}`,
		);
		await expectOnlyRun(runLog(runPage), "first prompt", ["second prompt"]);

		await page.goto(`${taskURL(aviary, "echo")}/runs/${newest.id}`);
		await expectOnlyRun(runLog(runPage), "second prompt", ["first prompt"]);
	},
);

test.fail(
	// #3392: overlapping runs each show only their own turn.
	"three overlapping Run now runs each show only their own turn",
	async ({ page, aviary, model }) => {
		const mcp = new MCPClient(aviary);
		await addTask(aviary, "slow", `${SLOW_MARKER} wait`);
		await page.goto(taskURL(aviary, "slow"));
		const runNow = page.getByTestId("task-run-now");
		for (let i = 0; i < 3; i += 1) {
			await runNow.click();
			await expect(runNow).toBeEnabled();
		}
		await expect(runRows(page).filter({ hasText: "Running" })).toHaveCount(3);
		model.release();
		await waitForRuns(mcp, "slow", 3);

		const list = await jobs(mcp, "slow");
		const runPage = page.getByTestId("task-run-page");
		for (const job of list) {
			await page.goto(`${taskURL(aviary, "slow")}/runs/${job.id}`);
			const log = runLog(runPage);
			await expect(log).toContainText(replyTo(`${SLOW_MARKER} wait`));
			// One prompt and one reply: the other two runs' turns are not here.
			expect(
				((await log.textContent()) ?? "").split(replyTo("")).length - 1,
			).toBe(1);
		}
	},
);

test.fail(
	// #3393: renaming a task moves its run history to the new name.
	"a renamed task keeps its run history",
	async ({ page, aviary }) => {
		const mcp = new MCPClient(aviary);
		await addTask(aviary, "hello", "say hi");
		await runAndWait(aviary, mcp, "hello", 0);

		await page.goto(`${aviary.url}/agents/bot/tasks?task=hello`);
		const name = page
			.locator("main")
			.locator('input[placeholder="daily-briefing"]');
		await expect(name).toHaveValue("hello");
		await name.fill("greet");
		await name.blur();
		// The settings page follows the rename.
		await expect(page).toHaveURL(/\/agents\/bot\/tasks\?task=greet$/);

		await page.goto(taskURL(aviary, "greet"));
		await expect(chip(page, /^1\s*succeeded$/)).toHaveCount(1);
		await expect(page.getByTestId("task-run-log-empty")).toHaveCount(0);
		const last = page.getByRole("region", { name: "Last run" });
		await expect(runLog(last)).toContainText(replyTo("say hi"));
		await expect(runRows(page)).toHaveCount(1);

		await runRows(page).getByTestId("task-run-open").click();
		await expect(page).toHaveURL(/\/agents\/bot\/tasks\/greet\/runs\/[^/]+$/);
		const runPage = page.getByTestId("task-run-page");
		await expect(runPage.getByTestId("task-run-missing")).toHaveCount(0);
		await expect(runLog(runPage)).toContainText(replyTo("say hi"));
	},
);

test.fail(
	// #3393: a new task under a deleted task's name starts empty.
	"a task recreated under a deleted task's name starts with no runs",
	async ({ page, aviary }) => {
		const mcp = new MCPClient(aviary);
		await addTask(aviary, "failer", `${FAIL_MARKER} old prompt`);
		await runAndWait(aviary, mcp, "failer", 0);
		expect((await jobs(mcp, "failer"))[0].status).toBe("failed");

		await mcp.callTool("task_delete", { name: "bot/failer" });
		await aviary.cli(
			"task",
			"add",
			"bot",
			"failer",
			"brand new prompt",
			"--every",
			"2h",
		);

		await page.goto(taskURL(aviary, "failer"));
		await expect(page.getByTestId("task-run-log-empty")).toBeVisible();
		await expect(page.getByTestId("task-run-history-empty")).toBeVisible();
		await expect(runRows(page)).toHaveCount(0);
		await expect(chip(page, /^0\s*failed$/)).toHaveCount(1);
		await expect(page.getByText("old prompt")).toHaveCount(0);
	},
);

test("a task named with URL characters opens its run and returns", async ({
	page,
	aviary,
}) => {
	const task = "Report #1? 50%";
	const mcp = new MCPClient(aviary);
	await addTask(aviary, task, "special prompt");
	await runAndWait(aviary, mcp, task, 0);
	const [job] = await jobs(mcp, task);

	await page.goto(taskURL(aviary, task));
	await expect(page.getByTestId("task-dashboard")).toBeVisible();
	await expect(page.getByTestId("task-missing")).toHaveCount(0);
	await expect(runRows(page)).toHaveCount(1);

	await runRows(page).getByTestId("task-run-open").click();
	await expect(page).toHaveURL(
		`${taskURL(aviary, task)}/runs/${encodeURIComponent(job.id)}`,
	);
	const runPage = page.getByTestId("task-run-page");
	await expect(runPage.getByTestId("task-run-log-title")).toHaveText(
		`Run ${job.id}`,
	);
	await expect(runPage.getByTestId("task-run-missing")).toHaveCount(0);
	await expect(runLog(runPage)).toContainText(replyTo("special prompt"));

	await page.getByTestId("settings-back").click();
	await expect(page).toHaveURL(taskURL(aviary, task));
	await expect(page.getByTestId("task-run-history")).toBeVisible();
	await expect(runRows(page)).toHaveCount(1);
});

test("Run now ignores overlap: skip and runs every click", async ({
	page,
	aviary,
	model,
}) => {
	const mcp = new MCPClient(aviary);
	await addTask(aviary, "busy", `${SLOW_MARKER} busy`, "--overlap", "skip");
	await page.goto(taskURL(aviary, "busy"));
	const runNow = page.getByTestId("task-run-now");
	for (let i = 0; i < 3; i += 1) {
		await runNow.click();
		await expect(runNow).toBeEnabled();
	}
	await expect(runRows(page).filter({ hasText: "Running" })).toHaveCount(3);
	await expect(chip(page, /^3\s*running$/)).toHaveCount(1);
	expect(
		(await jobs(mcp, "busy")).filter((j) => j.status === "in_progress"),
	).toHaveLength(3);

	model.release();
	await waitForRuns(mcp, "busy", 3);
	await expect(runRows(page).filter({ hasText: "Succeeded" })).toHaveCount(3);
});
