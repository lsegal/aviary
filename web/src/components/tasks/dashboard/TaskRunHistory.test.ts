// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { TaskRunEntry, TaskRunResult } from "../../../lib/taskRuns";
import type { Job } from "../../../stores/jobs";
import TaskRunHistory, { type TaskRunFilter } from "./TaskRunHistory.vue";

const NOW = Date.parse("2026-11-29T10:01:00Z");

function job(id: string): Job {
	return {
		id,
		task_id: "t",
		agent_id: "a",
		prompt: "p",
		status: "completed",
		attempts: 1,
		max_retries: 0,
		created_at: "2026-11-29T10:00:00Z",
		updated_at: "2026-11-29T10:00:00Z",
	};
}

function entry(over: Partial<TaskRunEntry> = {}): TaskRunEntry {
	return {
		id: "job-1",
		job: job(over.id ?? "job-1"),
		result: "succeeded",
		trigger: "schedule",
		startedAt: "2026-11-29T10:00:00Z",
		durationMs: 1500,
		...over,
	};
}

function many(n: number, result: TaskRunResult = "succeeded"): TaskRunEntry[] {
	return Array.from({ length: n }, (_, i) =>
		entry({ id: `${result}-${i}`, result }),
	);
}

const RouterLink = {
	props: ["to"],
	template: '<a :href="to"><slot /></a>',
};

let wrapper: VueWrapper | undefined;

function render(
	entries: TaskRunEntry[],
	extra: { filter?: TaskRunFilter } = {},
): VueWrapper {
	wrapper = mount(TaskRunHistory, {
		props: {
			entries,
			agent: "my agent",
			task: "daily",
			now: NOW,
			...extra,
			"onUpdate:filter": (f: TaskRunFilter) => wrapper?.setProps({ filter: f }),
		},
		global: { stubs: { RouterLink } },
	});
	return wrapper;
}

const rows = (w: VueWrapper) => w.findAll('[data-testid="task-run-row"]');
const filterButton = (w: VueWrapper, f: TaskRunFilter) =>
	w.get(`[data-testid="task-run-filter-${f}"]`);

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("TaskRunHistory", () => {
	it("shows the no-runs message and zero counts when there are no entries", () => {
		const w = render([]);
		expect(w.get('[data-testid="task-run-history-empty"]').text()).toContain(
			"No runs yet",
		);
		expect(rows(w)).toHaveLength(0);
		expect(filterButton(w, "all").text()).toBe("All0");
		expect(filterButton(w, "all").attributes("aria-pressed")).toBe("true");
		expect(filterButton(w, "fallback").text()).toBe(
			"Succeeded via fallback0",
		);
		expect(w.find('[data-testid="task-run-history-more"]').exists()).toBe(
			false,
		);
	});

	it("renders each run's duration, trigger, link, error and skipped reply", () => {
		const w = render([
			entry({ id: "job-1", trigger: "missed" }),
			entry({
				id: "job-2",
				result: "failed",
				trigger: "manual",
				error: "boom",
				bugReportUrl: "https://example.test/bug",
			}),
			entry({
				id: "fire-1",
				job: undefined,
				result: "skipped",
				trigger: "",
				durationMs: undefined,
				error: "no changes",
				skippedReply: "nothing new",
			}),
			entry({
				id: "job-4",
				result: "running",
				trigger: "watch",
				durationMs: undefined,
			}),
		]);
		const r = rows(w);
		expect(r.map((row) => row.attributes("data-result"))).toEqual([
			"succeeded",
			"failed",
			"skipped",
			"running",
		]);

		expect(r[0].get('[data-testid="task-run-duration"]').text()).toBe("1.5s");
		expect(r[0].get('[data-testid="task-run-trigger"]').text()).toBe(
			"catch-up",
		);
		expect(r[0].get('[data-testid="task-run-open"]').attributes("href")).toBe(
			"/agents/my%20agent/tasks/daily/runs/job-1",
		);
		expect(r[0].find('[data-testid="task-run-error"]').exists()).toBe(false);
		expect(r[0].find('[data-testid="task-run-skipped-reply"]').exists()).toBe(
			false,
		);

		expect(r[1].get('[data-testid="task-run-error"]').text()).toBe("boom");
		const bug = r[1].get('[data-testid="task-run-report-bug"]');
		expect(bug.attributes("href")).toBe("https://example.test/bug");
		expect(bug.attributes("target")).toBe("_blank");

		expect(r[2].find('[data-testid="task-run-open"]').exists()).toBe(false);
		expect(r[2].get('[data-testid="task-run-duration"]').text()).toBe("—");
		expect(r[2].get('[data-testid="task-run-trigger"]').text()).toBe("—");
		expect(r[2].get('[data-testid="task-run-error"]').text()).toBe(
			"no changes",
		);
		expect(r[2].find('[data-testid="task-run-report-bug"]').exists()).toBe(
			false,
		);
		expect(r[2].get('[data-testid="task-run-skipped-reply"]').text()).toBe(
			"Skipped reply: nothing new",
		);

		// A running run's duration counts up from its start to now.
		expect(r[3].get('[data-testid="task-run-duration"]').text()).toBe(
			"1m 0s",
		);
		expect(r[3].get('[data-testid="task-run-trigger"]').text()).toBe(
			"file watch",
		);
	});

	it("counts runs by result and filters the list when a filter is clicked", async () => {
		const w = render([
			...many(2, "succeeded"),
			...many(1, "failed"),
			...many(3, "queued"),
		]);
		expect(filterButton(w, "all").text()).toBe("All6");
		expect(filterButton(w, "succeeded").text()).toBe("Succeeded2");
		expect(filterButton(w, "failed").text()).toBe("Failed1");
		expect(filterButton(w, "queued").text()).toBe("Queued3");
		expect(filterButton(w, "canceled").text()).toBe("Canceled0");

		await filterButton(w, "failed").trigger("click");
		expect(w.emitted("update:filter")).toEqual([["failed"]]);
		expect(filterButton(w, "failed").attributes("aria-pressed")).toBe("true");
		expect(filterButton(w, "all").attributes("aria-pressed")).toBe("false");
		expect(rows(w).map((row) => row.attributes("data-result"))).toEqual([
			"failed",
		]);

		await filterButton(w, "all").trigger("click");
		expect(rows(w)).toHaveLength(6);
	});

	it("says no runs match when the chosen filter has none", async () => {
		const w = render(many(2), { filter: "canceled" });
		expect(rows(w)).toHaveLength(0);
		expect(w.get('[data-testid="task-run-history-empty"]').text()).toBe(
			"No canceled runs.",
		);
		await filterButton(w, "succeeded").trigger("click");
		expect(rows(w)).toHaveLength(2);
		expect(w.find('[data-testid="task-run-history-empty"]').exists()).toBe(
			false,
		);
	});

	it("pages through runs 20 at a time and resets paging when the filter changes", async () => {
		const w = render([...many(45, "succeeded"), ...many(3, "failed")]);
		expect(rows(w)).toHaveLength(20);
		const more = () => w.find('[data-testid="task-run-history-more"]');
		expect(more().text()).toBe("Show 20 more of 28");

		await more().trigger("click");
		expect(rows(w)).toHaveLength(40);
		expect(more().text()).toBe("Show 8 more of 8");

		await more().trigger("click");
		expect(rows(w)).toHaveLength(48);
		expect(more().exists()).toBe(false);

		await filterButton(w, "succeeded").trigger("click");
		expect(rows(w)).toHaveLength(20);
		expect(more().text()).toBe("Show 20 more of 25");

		await filterButton(w, "failed").trigger("click");
		expect(rows(w)).toHaveLength(3);
		expect(more().exists()).toBe(false);
	});
});
