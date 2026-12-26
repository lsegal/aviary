import { expect, type Page } from "@playwright/test";
import type { AviaryServer } from "./helpers/aviaryServer";
import { dashboardRefresh, failTool } from "./helpers/mcpTools";
import { SLOW_MARKER } from "./helpers/standInModel";
import { addTask, test } from "./helpers/taskPage";

// A task page's header actions against a real server: resuming a task after
// a paused Run now, and a failed Run now or Stop whose error stays shown after
// the dashboard's follow-up refresh. bot's model is the stand-in from
// helpers/taskPage.ts. useTaskDashboard.test.ts covers the composable with
// fakes.

const TASK = "tokyo";

/** Adds TASK with prompt and opens its page, scheduled and enabled. */
async function openTask(page: Page, aviary: AviaryServer, prompt = "hi") {
	await addTask(aviary, TASK, prompt);
	await page.goto(`${aviary.url}/agents/bot/tasks/${TASK}`);
	await expect(page.getByTestId("task-state")).toHaveAttribute(
		"data-enabled",
		"true",
	);
	await expect(page.getByTestId("task-schedule")).toContainText("· next ");
}

const manualRuns = (page: Page) =>
	page
		.getByTestId("task-run-row")
		.filter({ has: page.getByTestId("task-run-trigger").getByText("manual") });

test("Resume after a paused Run now re-arms the schedule and keeps the manual run", async ({
	page,
	aviary,
}) => {
	await openTask(page, aviary);
	const state = page.getByTestId("task-state");
	const toggle = page.getByTestId("task-toggle-enabled");

	await toggle.click();
	await expect(state).toHaveAttribute("data-enabled", "false");
	await expect(toggle).toHaveText(/Resume/);
	await expect(page.getByTestId("task-schedule")).toContainText("· paused");
	await expect(manualRuns(page)).toHaveCount(0);

	await page.getByTestId("task-run-now").click();
	await expect(manualRuns(page)).toHaveCount(1);
	await expect(page.getByTestId("task-dashboard-error")).toHaveCount(0);
	await expect(state).toHaveAttribute("data-enabled", "false");
	await expect(page.getByTestId("task-schedule")).toContainText("· paused");

	// Still paused on the server, not only on the page.
	await page.reload();
	await expect(state).toHaveAttribute("data-enabled", "false");
	await expect(manualRuns(page)).toHaveCount(1);

	// Resuming brings the schedule back and keeps the manual run.
	await toggle.click();
	await expect(state).toHaveAttribute("data-enabled", "true");
	await expect(page.getByTestId("task-schedule")).toContainText("· next ");
	await expect(manualRuns(page)).toHaveCount(1);
});

test("a failed Run now keeps its error after the dashboard refreshes", async ({
	page,
	aviary,
}) => {
	await openTask(page, aviary);
	await failTool(page, aviary, "task_run", "run refused for the test");

	const refreshed = dashboardRefresh(page, aviary);
	await page.getByTestId("task-run-now").click();
	await refreshed;
	const error = page.getByTestId("task-dashboard-error");
	await expect(error).toHaveText("run refused for the test");
	await expect(page.getByTestId("task-run-now")).toBeEnabled();
	await expect(page.getByTestId("task-run-row")).toHaveCount(0);
});

test("a failed Stop stays shown after the dashboard refreshes", async ({
	page,
	aviary,
}) => {
	// The stand-in holds a SLOW_MARKER reply, so the run stays running.
	await openTask(page, aviary, `hi ${SLOW_MARKER}`);
	await page.getByTestId("task-run-now").click();
	const stop = page.getByTestId("task-stop");
	await expect(stop).toBeVisible();

	await failTool(page, aviary, "job_stop", "stop refused for the test");
	const refreshed = dashboardRefresh(page, aviary);
	await stop.click();
	await refreshed;

	const error = page.getByTestId("task-dashboard-error");
	await expect(error).toHaveText("stop refused for the test");
	// The run was not stopped, and the error outlives the next poll.
	await dashboardRefresh(page, aviary);
	await expect(error).toHaveText("stop refused for the test");
	await expect(stop).toBeVisible();
});
