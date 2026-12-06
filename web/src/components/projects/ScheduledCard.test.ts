// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
	ProjectJob,
	ProjectSchedule,
	ScheduleEntryRun,
} from "../../lib/projects";

vi.mock("../../stores/settings", async (orig) => ({
	...(await orig<typeof import("../../stores/settings")>()),
	useSettingsStore: () => ({ config: null }),
}));

const { default: ScheduledCard } = await import("./ScheduledCard.vue");

const NOW = Date.parse("2026-11-29T22:00:00Z");
const schedule = {
	id: "assistant/release",
	agent: "assistant",
	name: "release",
	project: "lsegal/aviary",
	model: "",
	prompt: "Release when main is ahead.",
	summary: "",
	enabled: true,
	precompile: false,
	compiled: false,
	trigger: "interval",
	trigger_type: "interval",
	every: "5m",
	description: "every 5m",
	nextRun: "",
	history: [],
} as unknown as ProjectSchedule;

function run(summary: string): ScheduleEntryRun {
	return {
		number: 42,
		status: "complete",
		state: "done",
		startedAt: "2026-11-29T21:50:00Z",
		finishedAt: "2026-11-29T21:52:00Z",
		result: "succeeded",
		summary,
		durationMS: 120000,
		dismissed: false,
	} as ScheduleEntryRun;
}

let mounted: VueWrapper[] = [];
afterEach(() => {
	for (const w of mounted) w.unmount();
	mounted = [];
});

function mountCard(
	job?: Partial<ProjectJob>,
	props: {
		schedule?: Partial<ProjectSchedule>;
		busy?: boolean;
		showProject?: boolean;
	} = {},
) {
	const w = mount(ScheduledCard, {
		props: {
			schedule: { ...schedule, ...props.schedule } as ProjectSchedule,
			now: NOW,
			job: job as ProjectJob | undefined,
			busy: props.busy,
			showProject: props.showProject,
		},
		global: {
			stubs: {
				RouterLink: {
					props: ["to"],
					template: '<a :href="String(to)"><slot /></a>',
				},
				JobOutputPane: true,
				JobOutputToggle: true,
			},
		},
	});
	mounted.push(w);
	return w;
}

const entryJob = (summary: string): Partial<ProjectJob> => ({
	id: "lsegal/aviary#42",
	target: "lsegal/aviary",
	number: 42,
	events: [],
	output: [],
	schedule: {
		state: "scheduled",
		lastRun: run(summary),
		recentRuns: [run(summary)],
	},
});

// Between runs the output area shows the last run's summary at its top,
// wrapped and clamped, with "more" only when the clamp cuts it off (#1823).
describe("ScheduledCard last-run summary", () => {
	it("wraps the whole summary in a link to the run", () => {
		const long = "Filed 10 tickets. ".repeat(20).trim();
		const w = mountCard(entryJob(long));
		const summary = w.get('[data-testid="scheduled-last-summary"]');
		expect(summary.element.tagName).toBe("A");
		expect(summary.text()).toBe(long);
		expect(summary.classes()).toContain("line-clamp-4");
		expect(summary.classes()).not.toContain("truncate");
		expect(summary.attributes("href")).toContain("/jobs/42");
		const panel = w.get('[data-testid="scheduled-empty"]');
		expect(panel.classes()).not.toContain("items-center");
		expect(panel.classes()).toContain("flex-[1_1_7rem]");
	});

	it('shows "more" once the clamp cuts the summary off', async () => {
		const w = mountCard(entryJob("A long summary"));
		const el = w.get('[data-testid="scheduled-last-summary"]')
			.element as HTMLElement;
		expect(w.find('[data-testid="scheduled-last-more"]').exists()).toBe(false);
		Object.defineProperty(el, "scrollHeight", { value: 200 });
		Object.defineProperty(el, "clientHeight", { value: 80 });
		await w.setProps({ job: entryJob("A much longer summary") as ProjectJob });
		await flushPromises();
		const more = w.get('[data-testid="scheduled-last-more"]');
		expect(more.attributes("href")).toContain("/jobs/42");
		expect(
			w
				.get('[data-testid="scheduled-last-summary"]')
				.attributes("data-clamped"),
		).toBe("true");
	});

	it("falls back to the result when the run has no summary", () => {
		const w = mountCard(entryJob(""));
		expect(w.get('[data-testid="scheduled-last-summary"]').text()).toBe(
			"Succeeded",
		);
	});

	it("shows one muted line before the first run", () => {
		const w = mountCard();
		const line = w.get('[data-testid="scheduled-last"]');
		expect(line.text()).toMatch(/^Hasn't run yet/);
		expect(line.classes()).toContain("text-slate-400");
	});
});

const historyRun = (status: string, fireTime = "2026-11-29T21:58:00Z") => ({
	fireTime,
	reason: "schedule",
	status,
	summary: "",
	durationMS: 0,
});

// A run in flight shows on the card in place: a chip naming its state that
// opens the run, or the task while the board has no job for it.
describe("ScheduledCard running chip", () => {
	it("opens the board's running run with how long it has run", () => {
		const w = mountCard({
			...entryJob("Done before"),
			startedAt: "2026-11-29T21:57:00Z",
			schedule: { state: "running", recentRuns: [] },
		} as Partial<ProjectJob>);
		const chip = w.get('[data-testid="scheduled-running"]');
		expect(chip.attributes("href")).toContain("/jobs/42");
		expect(chip.attributes("title")).toBe("Open this run");
		expect(w.get('[data-testid="scheduled-state"]').text()).toBe("Running");
		expect(w.get('[data-testid="scheduled-elapsed"]').text()).toBe("3m");
		expect(w.find('[data-testid="scheduled-empty"]').exists()).toBe(false);
		expect(w.findComponent({ name: "JobOutputPane" }).exists()).toBe(true);
	});

	it("says Starting while the board's run starts", () => {
		const w = mountCard({
			...entryJob(""),
			schedule: { state: "starting", recentRuns: [] },
		} as Partial<ProjectJob>);
		expect(w.get('[data-testid="scheduled-state"]').text()).toBe("Starting");
	});

	it.each([
		["queued", "Queued"],
		["retrying", "Retrying"],
		["running", "Running"],
	])(
		"names a %s history run and opens the task without a board job",
		(status, label) => {
			const w = mountCard(undefined, {
				schedule: { history: [historyRun(status)] },
			});
			const chip = w.get('[data-testid="scheduled-running"]');
			expect(chip.attributes("href")).toBe("/agents/assistant/tasks/release");
			expect(chip.attributes("title")).toBe("Open this task");
			expect(w.get('[data-testid="scheduled-state"]').text()).toBe(label);
			expect(w.get('[data-testid="scheduled-elapsed"]').text()).toBe("2m");
			// A one-time fire in flight has no next run to show.
			expect(w.find('[data-testid="scheduled-next"]').exists()).toBe(false);
			expect(w.get('[data-testid="scheduled-last"]').text()).toBe(
				"Waiting for output…",
			);
		},
	);
});

describe("ScheduledCard header and next run", () => {
	it("shows Scheduled and the next run time between runs", () => {
		const w = mountCard(undefined, {
			schedule: { nextRun: "2026-11-29T22:05:00Z" },
		});
		expect(w.get('[data-testid="scheduled-state"]').text()).toBe("Scheduled");
		expect(w.get('[data-testid="scheduled-next"]').text()).toMatch(
			/^Next run /,
		);
		expect(w.get('[data-testid="scheduled-last"]').text()).toMatch(/next run/);
	});

	it("says a paused schedule's next run is paused and offers Resume", () => {
		const w = mountCard(undefined, { schedule: { enabled: false } });
		const next = w.get('[data-testid="scheduled-next"]');
		expect(next.text()).toBe("Next run: paused");
		expect(next.classes()).toContain("italic");
		expect(w.find('[aria-label="Resume"]').exists()).toBe(true);
		expect(w.find('[aria-label="Pause"]').exists()).toBe(false);
	});

	it("says Queued when the next fire waits on the run in flight", () => {
		const w = mountCard({
			...entryJob("x"),
			schedule: {
				state: "scheduled",
				nextRun: { at: "", paused: false, queued: true },
				recentRuns: [],
			},
		} as Partial<ProjectJob>);
		expect(w.get('[data-testid="scheduled-next"]').text()).toBe("Queued");
	});

	it("says No next run when nothing else is scheduled", () => {
		const w = mountCard();
		expect(w.get('[data-testid="scheduled-next"]').text()).toBe("No next run");
	});

	it("names the project, agent and model when asked", () => {
		const w = mountCard(undefined, {
			showProject: true,
			schedule: { model: "opus" },
		});
		expect(w.find('[data-testid="scheduled-project"]').exists()).toBe(true);
		expect(w.get('[data-testid="scheduled-agent"]').text()).toBe(
			"assistant · opus",
		);
	});
});

describe("ScheduledCard last run", () => {
	it("shows a strip of recent results, oldest first", () => {
		const failedRun = { ...run("bad"), result: "failed" } as ScheduleEntryRun;
		const pending = { ...run(""), result: "" } as unknown as ScheduleEntryRun;
		const w = mountCard({
			...entryJob("ok"),
			schedule: {
				state: "scheduled",
				lastRun: run("ok"),
				recentRuns: [run("ok"), pending, failedRun],
			},
		} as Partial<ProjectJob>);
		const strip = w.get('[data-testid="scheduled-strip"]');
		expect(strip.findAll("span")).toHaveLength(2);
		expect(strip.text()).toBe("✖✓");
		expect(
			w.get('[data-testid="scheduled-last-result"]').attributes("data-result"),
		).toBe("succeeded");
		expect(w.get('[data-testid="scheduled-last-time"]').text()).toMatch(
			/^Last run 8m ago · succeeded$/,
		);
	});

	it("shows a history-only run without a link to it", () => {
		const w = mountCard(undefined, {
			schedule: {
				history: [{ ...historyRun("completed"), summary: "Shipped v1" }],
			},
		});
		const time = w.get('[data-testid="scheduled-last-time"]');
		expect(time.element.tagName).toBe("SPAN");
		expect(time.attributes("href")).toBeUndefined();
		const summary = w.get('[data-testid="scheduled-last-summary"]');
		expect(summary.element.tagName).toBe("P");
		expect(summary.text()).toBe("Shipped v1");
	});
});

describe("ScheduledCard footer", () => {
	it("emits each action with its schedule", async () => {
		const w = mountCard();
		await w.get('[aria-label="Run now"]').trigger("click");
		await w.get('[aria-label="Pause"]').trigger("click");
		await w.get('[data-testid="scheduled-duplicate"]').trigger("click");
		await w.get('[data-testid="scheduled-settings"]').trigger("click");
		for (const name of ["run", "toggle", "duplicate", "settings"]) {
			expect(w.emitted(name)?.[0]?.[0]).toMatchObject({
				id: "assistant/release",
			});
		}
	});

	it("shows Failed and dismisses a failed run", async () => {
		const job = {
			...entryJob("broke"),
			schedule: {
				state: "failed",
				lastRun: { ...run("broke"), result: "failed" },
				recentRuns: [],
			},
		} as Partial<ProjectJob>;
		const w = mountCard(job);
		expect(w.find('[data-testid="scheduled-failed"]').exists()).toBe(true);
		await w.get('[data-testid="scheduled-dismiss"]').trigger("click");
		expect(w.emitted("dismiss")?.[0]?.[0]).toMatchObject({ number: 42 });
	});

	it("disables the run controls while busy", () => {
		const w = mountCard(undefined, { busy: true });
		expect(
			w.get('[aria-label="Run now"]').attributes("disabled"),
		).toBeDefined();
		expect(w.get('[aria-label="Pause"]').attributes("disabled")).toBeDefined();
	});
});
