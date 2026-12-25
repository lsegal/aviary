import { expect } from "@playwright/test";
import { test } from "./helpers/aviaryServer";

// Run now on a task page against a real server: a paused task runs once and
// stays paused, and a failed action's error stays shown after the refresh
// that follows it. useTaskDashboard.test.ts covers the composable with fakes.

test.use({
	// Appended to bot, the server's one agent.
	aviaryYaml: `    tasks:
      - name: tokyo
        prompt: hi
        schedule: "0 9 * * *"
`,
});

test("Run now on a paused task adds a manual run and keeps it paused", async ({
	page,
	aviary,
}) => {
	await page.goto(`${aviary.url}/agents/bot/tasks/tokyo`);
	const state = page.getByTestId("task-state");
	await expect(state).toHaveAttribute("data-enabled", "true");
	await page.getByTestId("task-toggle-enabled").click();
	await expect(state).toHaveAttribute("data-enabled", "false");

	await page.getByTestId("task-run-now").click();
	const row = page.getByTestId("task-run-row");
	await expect(row).toHaveCount(1);
	await expect(row.getByTestId("task-run-trigger")).toHaveText("manual");
	await expect(page.getByTestId("task-dashboard-error")).toHaveCount(0);
	await expect(state).toHaveAttribute("data-enabled", "false");
});

test("a failed Run now keeps its error after the page refreshes", async ({
	page,
	aviary,
}) => {
	await page.route(`${aviary.url}/mcp`, async (route) => {
		const body = route.request().postData() ?? "";
		if (!body.includes('"task_run"')) return route.continue();
		const call = JSON.parse(body) as { id: number };
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				jsonrpc: "2.0",
				id: call.id,
				result: {
					isError: true,
					content: [{ type: "text", text: "run refused for the test" }],
				},
			}),
		});
	});
	await page.goto(`${aviary.url}/agents/bot/tasks/tokyo`);
	await expect(page.getByTestId("task-state")).toBeVisible();

	// The refresh after the action ends with task_list.
	const refreshed = page.waitForResponse(
		(res) =>
			res.url() === `${aviary.url}/mcp` &&
			(res.request().postData() ?? "").includes('"task_list"'),
	);
	await page.getByTestId("task-run-now").click();
	await refreshed;
	const error = page.getByTestId("task-dashboard-error");
	await expect(error).toHaveText("run refused for the test");
	await expect(page.getByTestId("task-run-now")).toBeEnabled();
	await expect(page.getByTestId("task-run-row")).toHaveCount(0);
});
