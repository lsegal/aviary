// Component-test wiring for the workflows fixtures in data/workflows.ts (#1636).
import { vi } from "vitest";
import { mockMCP } from "../component-test/server";
import { type Task, workflowAnalysis, workflowsServer } from "./data/workflows";

/**
 * Mocks one agent with the Slack channel "Team Slack" and `tasks`, answering
 * task_analyze with `analyze`.
 */
export function mockWorkflows(
	tasks: Task[],
	jobs: Record<string, unknown>[] = [],
	analyze: (args: Record<string, unknown>) => unknown = workflowAnalysis,
) {
	const { tools, ...server } = workflowsServer(tasks, jobs, analyze);
	mockMCP(tools);
	return server;
}

/**
 * Records every native alert, confirm or prompt, dismissing each, which the
 * caller expects to stay empty.
 */
export function nativeDialogs(): string[] {
	const seen: string[] = [];
	vi.spyOn(window, "alert").mockImplementation((m?: unknown) => {
		seen.push(`alert: ${String(m ?? "")}`);
	});
	vi.spyOn(window, "confirm").mockImplementation((m?: string) => {
		seen.push(`confirm: ${m ?? ""}`);
		return false;
	});
	vi.spyOn(window, "prompt").mockImplementation((m?: string) => {
		seen.push(`prompt: ${m ?? ""}`);
		return null;
	});
	return seen;
}
