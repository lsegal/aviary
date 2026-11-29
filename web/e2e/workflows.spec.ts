import { expect, type Page, test } from "@playwright/test";
import {
	type Task,
	TRIAGE,
	workflowAnalysis,
	workflowsServer,
} from "../src/scenarios/data/workflows";
import {
	analysisCache,
	sawChecking,
	watchForChecking,
} from "./helpers/analysisCache";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";

// The other workflow scenarios are component tests now
// (web/src/scenarios/workflows-*.component.test.ts). This one stays here
// because it needs real page reloads and a second browser: the editor keeps
// analyses in a module-level cache that only a new page drops, and the
// scenario checks that reopening after a reload, in another browser, and
// after the server's cache is invalidated goes to the server's cache.

/**
 * Mocks one agent with the Slack channel "Team Slack" and `tasks`, answering
 * task_analyze with `analyze`.
 */
async function mockWorkflows(
	page: Page,
	tasks: Task[],
	analyze: (args: Record<string, unknown>) => unknown = workflowAnalysis,
) {
	await setAuthToken(page);
	await mockMCP(page, workflowsServer(tasks, [], analyze).tools);
}

test("the workflow editor shows a cached analysis on open and re-analyzes only on change or Re-check", async ({
	page,
	browser,
}) => {
	const cache = analysisCache(workflowAnalysis);
	const openTriage = async (p: Page) => {
		await p.goto(
			"/agents/assistant/channels/Team%20Slack/settings?tab=workflows",
		);
		await p
			.locator("[data-testid=workflow-row][data-workflow=triage]")
			.getByTestId("workflow-edit")
			.click();
		return p.getByTestId("workflow-form").getByTestId("task-cost-feedback");
	};
	// Only the workflow's own analyses count; the agent settings page
	// behind the tab analyzes its own selected task.
	const triageAnalyses = () =>
		cache.analyses.filter((a) => a.trigger === "message").length;

	// The first open has nothing cached and analyzes once.
	await mockWorkflows(page, [TRIAGE], (a) => cache.handler(a));
	let feedback = await openTriage(page);
	await expect(feedback.getByTestId("task-cost-verdict")).toHaveText(
		"Not deterministic",
	);
	expect(triageAnalyses()).toBe(1);

	// Reopening after a reload, or in another browser, uses the cache.
	await watchForChecking(
		page,
		"[data-testid=workflow-form] [data-testid=task-cost-feedback]",
	);
	await page.reload();
	feedback = await openTriage(page);
	await expect(feedback.getByTestId("task-cost-cached")).toHaveText(
		/^Cached · checked (just now|\d+s ago)$/,
	);
	await expect(feedback.getByTestId("task-cost-estimate")).toHaveText(
		"≈ 5k–9k tokens/run ($0.010–$0.030)",
	);
	expect(triageAnalyses()).toBe(1);
	expect(await sawChecking(page)).toBe(false);

	const other = await browser.newContext();
	try {
		const otherPage = await other.newPage();
		await mockWorkflows(otherPage, [TRIAGE], (a) => cache.handler(a));
		await expect(
			(await openTriage(otherPage)).getByTestId("task-cost-cached"),
		).toBeVisible();
		expect(triageAnalyses()).toBe(1);
	} finally {
		await other.close();
	}

	// Editing analyzes once; reverting shows the cached result again.
	const content = page.getByTestId("workflow-content");
	await content.fill("Reply with the crash ID");
	await expect(feedback.getByTestId("task-cost-verdict")).toHaveText(
		"This task can run deterministically",
	);
	expect(triageAnalyses()).toBe(2);
	await content.fill("Triage the crash.");
	await expect(feedback.getByTestId("task-cost-verdict")).toHaveText(
		"Not deterministic",
	);
	await expect(feedback.getByTestId("task-cost-cached")).toBeVisible();
	await page.waitForTimeout(1500);
	expect(triageAnalyses()).toBe(2);

	// Re-check bypasses the cache.
	await feedback.getByTestId("task-cost-recheck").click();
	await expect.poll(triageAnalyses).toBe(3);
	expect(cache.analyses.at(-1)).toMatchObject({ force: true });
	await expect(feedback.getByTestId("task-cost-cached")).toHaveCount(0);

	// A compiler version bump invalidates the cache, so reopening analyzes.
	cache.invalidate();
	await page.reload();
	feedback = await openTriage(page);
	await expect(feedback.getByTestId("task-cost-verdict")).toHaveText(
		"Not deterministic",
	);
	expect(triageAnalyses()).toBe(4);
});
