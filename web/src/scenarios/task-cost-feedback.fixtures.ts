// Component-test wiring shared by task-cost-feedback.component.test.ts and
// task-cost-feedback-errors.component.test.ts, over the fixture data in
// data/task-cost-feedback.ts.
import { afterEach, expect } from "vitest";
import { type Locator, page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { mockMCP } from "../component-test/server";
import { useAgentItemDialogs } from "../composables/useAgentItemDialogs";
import {
	type Analysis,
	analyzerServer,
	type Task,
} from "./data/task-cost-feedback";

/**
 * The Add task dialog's open state is module state, which outlives a test's
 * app; close it after each test, as a new page would start with it closed.
 */
export function closeAddTaskAfterEach() {
	afterEach(() => {
		useAgentItemDialogs().close();
	});
}

export const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Mocks one agent with `tasks` and an analyzer answering through `analyze`,
 * recording every task_analyze call that analyzes. Cache lookups
 * (cached_only) are a miss.
 */
export function mockAnalyzer(
	analyze: (args: Record<string, unknown>) => Analysis | Promise<Analysis>,
	tasks: Task[] = [],
) {
	const { calls, tools } = analyzerServer(analyze, tasks);
	mockMCP(tools);
	return calls;
}

export async function openAddTask(): Promise<Locator> {
	await renderApp("/agents/assistant/tasks");
	const row = page
		.getByTestId("sidebar-sole-agent")
		.getByTestId("sidebar-row-tasks");
	await row.hover();
	await row.getByRole("button", { name: "Add task" }).click();
	const dialog = page.getByRole("dialog", { name: "Add task" });
	await expect.element(dialog).toBeVisible();
	return dialog;
}
