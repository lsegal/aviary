// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProjectJob, ProjectSchedule } from "../../lib/projects";

vi.mock("../../stores/settings", async (orig) => ({
	...(await orig<typeof import("../../stores/settings")>()),
	useSettingsStore: () => ({ config: null }),
}));

const { default: KanbanBoard } = await import("./KanbanBoard.vue");

function job(n: number, state: ProjectJob["state"]): ProjectJob {
	return {
		id: `o/r#${n}`,
		target: "o/r",
		repo: "o/r",
		number: n,
		title: `Job ${n}`,
		state,
	} as ProjectJob;
}

const NOW = Date.parse("2026-01-01T12:00:00Z");
const stubs = {
	RouterLink: { props: ["to"], template: '<a :href="to"><slot /></a>' },
};

function schedule(over: Partial<ProjectSchedule> = {}): ProjectSchedule {
	return {
		id: "bot/nightly",
		agent: "bot",
		name: "nightly",
		project: "o/r",
		model: "",
		prompt: "Run the nightly checks\nand report",
		summary: "",
		enabled: true,
		precompile: false,
		compiled: false,
		trigger: "interval",
		description: "",
		nextRun: "",
		history: [],
		...over,
	} as ProjectSchedule;
}

function entry(over: Partial<ProjectJob> = {}): ProjectJob {
	return {
		...job(900, "running"),
		scheduled: true,
		scheduleID: "bot/nightly",
		startedAt: "",
		...over,
	} as ProjectJob;
}

let wrapper: ReturnType<typeof mount> | undefined;
afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

function mountBoard(props: Record<string, unknown>) {
	wrapper = mount(KanbanBoard, {
		props: { jobs: [], filters: [], now: NOW, ...props },
		global: { stubs },
	});
	return wrapper;
}

describe("KanbanBoard scheduled column", () => {
	it("shows each schedule's link, next run, last run and prompt", async () => {
		const s = schedule({
			nextRun: "2026-01-01T12:30:00Z",
			summary: "Nightly checks",
			history: [
				{
					fireTime: "2026-01-01T11:00:00Z",
					reason: "",
					status: "succeeded",
					summary: "ok",
					durationMS: 1000,
				},
			],
		});
		const w = mountBoard({ schedules: [s], showProject: true });
		const card = w.find('[data-testid="kanban-scheduled-card"]');
		expect(card.find("a").attributes("href")).toBe("/agents/bot/tasks/nightly");
		expect(card.find("a").text()).toBe("nightly");
		expect(card.find('[data-testid="kanban-scheduled-next"]').text()).toBe(
			"Next in 30m",
		);
		expect(card.find('[data-testid="kanban-scheduled-last"]').text()).toContain(
			"Last run 1h ago",
		);
		expect(card.find('[data-testid="kanban-scheduled-prompt"]').text()).toBe(
			"Nightly checks",
		);
		expect(card.find('[data-testid="kanban-scheduled-project"]').exists()).toBe(
			true,
		);
		expect(card.find('[data-testid="kanban-scheduled-running"]').exists()).toBe(
			false,
		);

		await card
			.find('[data-testid="kanban-scheduled-settings"]')
			.trigger("click");
		expect(w.emitted("settings")).toEqual([[s]]);
	});

	it("shows a run in flight from the schedule's board entry", () => {
		const w = mountBoard({
			schedules: [schedule()],
			scheduleEntries: [
				entry({
					startedAt: "2026-01-01T11:55:00Z",
					schedule: { state: "running", recentRuns: [] },
				}),
			],
		});
		const card = w.find('[data-testid="kanban-scheduled-card"]');
		const running = card.find('[data-testid="kanban-scheduled-running"]');
		expect(running.text()).toBe("Running5m");
		expect(running.attributes("title")).toMatch(/^Running since /);
		expect(card.find('[data-testid="kanban-scheduled-next"]').text()).toBe(
			"Running now",
		);
		// The prompt stands in for a missing summary.
		expect(card.find('[data-testid="kanban-scheduled-prompt"]').text()).toBe(
			"Run the nightly checks and report",
		);
	});

	it("shows paused, queued and finished schedules", () => {
		const w = mountBoard({
			schedules: [
				schedule({ id: "bot/a", name: "a", enabled: false }),
				schedule({ id: "bot/b", name: "b" }),
				schedule({ id: "bot/c", name: "c" }),
			],
			scheduleEntries: [
				entry({
					scheduleID: "bot/b",
					schedule: {
						state: "scheduled",
						nextRun: { at: "", paused: false, queued: true },
						recentRuns: [],
					},
				}),
				entry({
					scheduleID: "bot/c",
					schedule: {
						state: "scheduled",
						lastRun: {
							number: 900,
							status: "complete",
							state: "done",
							startedAt: "2026-01-01T10:00:00Z",
							finishedAt: "2026-01-01T10:00:00Z",
							result: "",
							summary: "",
							durationMS: 0,
							dismissed: false,
						},
						recentRuns: [],
					},
				}),
			],
		});
		const cards = w.findAll('[data-testid="kanban-scheduled-card"]');
		const next = (i: number) =>
			cards[i].find('[data-testid="kanban-scheduled-next"]').text();
		expect(next(0)).toContain("Paused");
		expect(next(1)).toBe("Queued");
		expect(next(2)).toBe("No next run");
		const last = cards[2].find('[data-testid="kanban-scheduled-last"]');
		expect(last.text()).toBe("Last run 2h ago");
		expect(last.find("span").exists()).toBe(false);
		expect(
			cards[0].find('[data-testid="kanban-scheduled-last"]').exists(),
		).toBe(false);
		expect(
			cards[0].find('[data-testid="kanban-scheduled-project"]').exists(),
		).toBe(false);
	});

	it("shows an empty column, or none when filtered out", () => {
		const scheduled = () =>
			w.find('[data-testid="kanban-column"][data-state="scheduled"]');
		let w = mountBoard({});
		expect(scheduled().text()).toContain("No schedules");
		w.unmount();
		w = mountBoard({ schedules: [schedule()], filters: ["running"] });
		expect(scheduled().exists()).toBe(false);
		expect(w.findAll('[data-testid="kanban-column"]')).toHaveLength(1);
	});
});

// #1657: a long column, such as Done on a busy project, renders a page of
// cards at a time instead of hundreds at once.
describe("KanbanBoard", () => {
	it("pages a long column and shows more on demand", async () => {
		const jobs = [
			...Array.from({ length: 120 }, (_, i) => job(i + 1, "done")),
			job(500, "running"),
		];
		const wrapper = mount(KanbanBoard, {
			props: { jobs, filters: [], now: Date.now() },
			global: { stubs: { RouterLink: { template: "<a><slot /></a>" } } },
		});
		const column = (state: string) =>
			wrapper.find(`[data-testid="kanban-column"][data-state="${state}"]`);
		const cards = (state: string) =>
			column(state).findAll('[data-testid="kanban-card"]');
		expect(cards("done")).toHaveLength(50);
		// The column's count still covers every job.
		expect(column("done").find("h3").text()).toContain("120");
		expect(cards("running")).toHaveLength(1);
		expect(
			column("running").find('[data-testid="kanban-show-more"]').exists(),
		).toBe(false);

		const more = column("done").find('[data-testid="kanban-show-more"]');
		expect(more.text()).toContain("Show 50 more");
		await more.trigger("click");
		expect(cards("done")).toHaveLength(100);
		await column("done")
			.find('[data-testid="kanban-show-more"]')
			.trigger("click");
		expect(cards("done")).toHaveLength(120);
		expect(
			column("done").find('[data-testid="kanban-show-more"]').exists(),
		).toBe(false);
	});
});
