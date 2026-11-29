// Shared fixtures for task-cost-feedback.component.test.ts and
// task-cost-feedback-errors.component.test.ts. Fixtures follow
// task_analyze's result (internal/mcp/task_analyze.go).
import { afterEach, expect } from "vitest";
import { type Locator, page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { mockMCP } from "../component-test/server";
import { useAgentItemDialogs } from "../composables/useAgentItemDialogs";

/**
 * The Add task dialog's open state is module state, which outlives a test's
 * app; close it after each test, as a new page would start with it closed.
 */
export function closeAddTaskAfterEach() {
	afterEach(() => {
		useAgentItemDialogs().close();
	});
}

export type Analysis = Record<string, unknown>;

export const DETERMINISTIC: Analysis = {
	verdict: "deterministic",
	will_precompile: true,
	reason: "fixed URL check",
	estimate: { available: true, min_tokens: 0, max_tokens: 0 },
};

export interface Task {
	name: string;
	type?: string;
	prompt?: string;
	[key: string]: unknown;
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
	const config = {
		agents: [{ name: "assistant", model: "x/y", tasks }],
	};
	const calls: Record<string, unknown>[] = [];
	mockMCP({
		agent_list: [
			{ id: "assistant", name: "assistant", model: "x/y", state: "idle" },
		],
		config_get: () => config,
		config_save: () => "ok",
		config_validate: [],
		config_task_convert_to_script: () => "task_compile_1",
		task_preview: (args?: Record<string, unknown>) => taskPreview(args ?? {}),
		task_analyze: (args?: Record<string, unknown>) => {
			if (args?.cached_only) return { miss: true };
			calls.push(args ?? {});
			return analyze(args ?? {});
		},
		job_list: [],
		session_list: [],
		auth_list: [],
		tool_list: [],
		agent_file_list: [],
	});
	return calls;
}

/**
 * task_preview's answer for args, with runs_per_30_days as the server gives
 * it: hourly interval and cron triggers fire 720 times, daily ones 30 times,
 * and one-time triggers have no rate.
 */
export function taskPreview(args: Record<string, unknown>) {
	const out = { description: "preview", next: [] as string[] };
	if (args.every === "1h" || args.schedule === "0 * * * *")
		return { ...out, runs_per_30_days: 720 };
	if (args.trigger === "daily" && args.at)
		return { ...out, runs_per_30_days: 30 };
	return out;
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
