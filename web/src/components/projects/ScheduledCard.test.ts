// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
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

function mountCard(job?: Partial<ProjectJob>) {
	return mount(ScheduledCard, {
		props: {
			schedule,
			now: NOW,
			job: job as ProjectJob | undefined,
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
