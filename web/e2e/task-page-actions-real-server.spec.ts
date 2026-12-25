import { createServer, type Server } from "node:http";
import type { AddressInfo, Socket } from "node:net";
import { expect, type Page, type Route } from "@playwright/test";
import { type AviaryServer, test as serverTest } from "./helpers/aviaryServer";

// A task page's header actions against a real server: Run now on a paused
// task (#3398), and action errors that stay shown after the dashboard's
// follow-up refresh. bot's vllm/test model fails fast unless a spec points it
// at a model that never answers.

/**
 * A model endpoint that accepts every request and never answers, so a run
 * stays running until it is stopped or the server goes away.
 */
async function hangingModel(): Promise<{ url: string; close: () => void }> {
	const sockets = new Set<Socket>();
	const server: Server = createServer(() => {});
	server.on("connection", (socket) => {
		sockets.add(socket);
		socket.on("close", () => sockets.delete(socket));
	});
	await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
	const { port } = server.address() as AddressInfo;
	return {
		url: `http://127.0.0.1:${port}/v1`,
		close: () => {
			for (const socket of sockets) socket.destroy();
			server.close();
		},
	};
}

const test = serverTest.extend<{ model: "fails" | "hangs" }>({
	model: ["fails", { option: true }],
	// A hanging model is wired into aviary.yaml before the server starts.
	aviaryYaml: async ({ model }, use) => {
		if (model === "fails") return use("");
		const hang = await hangingModel();
		await use(`models:
  providers:
    vllm:
      base_uri: ${hang.url}
`);
		hang.close();
	},
});

const TASK = "tokyo";

async function openTask(page: Page, aviary: AviaryServer) {
	await aviary.cli("task", "add", "bot", TASK, "hi", "--every", "1h");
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

/** Answers every call of tool with a tool error carrying message. */
async function failTool(
	page: Page,
	aviary: AviaryServer,
	tool: string,
	message: string,
) {
	await page.route(`${aviary.url}/mcp`, async (route: Route) => {
		const body = route.request().postData() ?? "";
		if (!body.includes(`"${tool}"`)) return route.fallback();
		const call = JSON.parse(body) as { id: number; params?: { name?: string } };
		if (call.params?.name !== tool) return route.fallback();
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				jsonrpc: "2.0",
				id: call.id,
				result: { isError: true, content: [{ type: "text", text: message }] },
			}),
		});
	});
}

/** Resolves once the dashboard has refreshed: a job_list, then a task_list. */
function dashboardRefresh(page: Page, aviary: AviaryServer) {
	const tool = (name: string) =>
		page.waitForResponse(
			(res) =>
				res.url() === `${aviary.url}/mcp` &&
				(res.request().postData() ?? "").includes(`"name":"${name}"`),
		);
	return tool("job_list").then(() => tool("task_list"));
}

test("Run now on a paused task starts a manual run and keeps it paused", async ({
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

test("a failed Run now stays shown after the dashboard refreshes", async ({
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
	await expect(manualRuns(page)).toHaveCount(0);
});

test.describe("with a model that never answers", () => {
	test.use({ model: "hangs" });

	test("a failed Stop stays shown after the dashboard refreshes", async ({
		page,
		aviary,
	}) => {
		await openTask(page, aviary);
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
});
