import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { declarePages } from "../component-test/routes";
import { type Analysis, DETERMINISTIC } from "./data/task-cost-feedback";
import {
	closeAddTaskAfterEach,
	mockAnalyzer,
	openAddTask,
	sleep,
} from "./task-cost-feedback.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

// The error and in-flight scenarios of task-cost-feedback, which all type
// "Check https://example.com". TaskCostFeedback keeps analyses in a
// module-level cache that outlives a test, so they get their own page, and
// run in an order where no test sees an analysis an earlier one cached:
// only the last one ever answers that input successfully.

closeAddTaskAfterEach();

test("a superseded analysis does not show the error state", async () => {
	mockAnalyzer(async (args) => {
		if (args.content === "Check https://example.com") {
			await new Promise((resolve) => setTimeout(resolve, 1500));
			throw new Error("analysis superseded by a newer request");
		}
		return DETERMINISTIC;
	});
	const dialog = await openAddTask();
	await dialog.getByLabelText("Task name").fill("uptime");
	const prompt = dialog.getByLabelText("Prompt");
	await prompt.fill("Check https://example.com");
	const feedback = dialog.getByTestId("task-cost-feedback");
	await sleep(1400);
	await prompt.fill("Check https://example.com/status");
	await expect
		.element(feedback.getByTestId("task-cost-verdict"))
		.toHaveText("This task can run deterministically");
	await sleep(500);
	await expect.element(feedback).toHaveAttribute("data-state", "ready");
});

test("saving is not blocked by an analysis in flight", async () => {
	const calls = mockAnalyzer(() => new Promise<Analysis>(() => {}));
	const dialog = await openAddTask();
	await dialog.getByLabelText("Task name").fill("pending");
	await dialog.getByLabelText("Prompt").fill("Check https://example.com");
	await expect
		.element(dialog.getByTestId("task-cost-feedback"))
		.toHaveAttribute("data-state", "checking");
	await expect.poll(() => calls.length).toBe(1);
	await dialog.getByRole("button", { name: "Create" }).click();
	await expect.element(dialog).not.toBeInTheDocument();
});

test("an analyzer failure shows Couldn't analyze, and Retry re-runs the check", async () => {
	let fail = true;
	const calls = mockAnalyzer(() => {
		if (fail) throw new Error("provider unavailable");
		return DETERMINISTIC;
	});
	const dialog = await openAddTask();
	await dialog.getByLabelText("Task name").fill("uptime");
	await dialog.getByLabelText("Prompt").fill("Check https://example.com");
	const feedback = dialog.getByTestId("task-cost-feedback");
	await expect.element(feedback).toHaveAttribute("data-state", "error");
	await expect
		.element(feedback.getByTestId("task-cost-verdict"))
		.toHaveText("Couldn't analyze this task.");
	await expect
		.element(feedback.getByTestId("task-cost-error"))
		.toHaveText("provider unavailable");
	const retry = feedback.getByRole("button", { name: "Retry analysis" });
	await expect.element(retry).toBeVisible();
	// The message and the Retry control are separate, so they never read as
	// one phrase such as "Couldn't analyze Retry".
	await expect.element(feedback).not.toMatchTextContent(/analyze\s*Retry/i);
	const retryButton = page.getByRole("button", { name: "Retry analysis" });
	expect(
		feedback.locator("p").filter({ has: retryButton }).elements(),
	).toHaveLength(0);

	fail = false;
	await feedback.getByTestId("task-cost-retry").click();
	await expect
		.element(feedback.getByTestId("task-cost-verdict"))
		.toHaveText("This task can run deterministically");
	expect(calls).toHaveLength(2);
	expect(calls[1]).toMatchObject({ content: "Check https://example.com" });
});
