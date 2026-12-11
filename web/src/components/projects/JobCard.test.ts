// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import type { ProjectJob } from "../../lib/projects";

vi.mock("../../stores/settings", async (orig) => ({
	...(await orig<typeof import("../../stores/settings")>()),
	useSettingsStore: () => ({ config: null }),
}));

const { default: JobCard } = await import("./JobCard.vue");

function job(over: Partial<ProjectJob>): ProjectJob {
	return {
		id: "o/r#1",
		target: "o/r",
		repo: "o/r",
		number: 1,
		title: "Job 1",
		state: "running",
		status: "active",
		actions: { retry: false, stop: false, retryUnavailable: "" },
		...over,
	} as ProjectJob;
}

function mountCard(j: ProjectJob, rateLimited: string) {
	return mount(JobCard, {
		props: { job: j, now: Date.now(), rateLimited },
		global: {
			stubs: {
				RouterLink: { template: "<a><slot /></a>" },
				JobOutputPane: true,
			},
		},
	});
}

// #1693: a job still watching its issue says when the GitHub budget is
// spent, since its new comments may be delayed.
describe("JobCard rate-limit chip", () => {
	it("shows on a job still watching its issue", () => {
		const w = mountCard(job({}), "GitHub rate-limited until 10:21");
		const chip = w.find('[data-testid="job-rate-limited"]');
		expect(chip.text()).toBe("Comments may be delayed");
		expect(chip.attributes("title")).toContain("until 10:21");
	});

	it("is hidden on a finished job or while budget remains", () => {
		const done = mountCard(
			job({ status: "complete", state: "done" }),
			"GitHub rate-limited until 10:21",
		);
		expect(done.find('[data-testid="job-rate-limited"]').exists()).toBe(false);
		const fine = mountCard(job({}), "");
		expect(fine.find('[data-testid="job-rate-limited"]').exists()).toBe(false);
	});
});

// #2132: a job quota moved to a fallback model says so on its card.
describe("JobCard quota switch", () => {
	it("names the switch and its reason", () => {
		const switched =
			"switched codex/gpt-6.1-terra → claude/opus (codex 5h quota 0%)";
		const w = mountCard(job({ quotaSwitch: switched }), "");
		expect(w.find('[data-testid="job-quota-switch"]').text()).toBe(switched);
		expect(
			mountCard(job({}), "").find('[data-testid="job-quota-switch"]').exists(),
		).toBe(false);
	});
});

// #2718: a job assigned one of several primary models says which and why,
// unless a quota switch has since moved it.
describe("JobCard model assignment", () => {
	it("names the assigned model and its strategy", () => {
		const assigned = "assigned claude/opus (round_robin 1/2)";
		const w = mountCard(job({ assignment: assigned }), "");
		expect(w.find('[data-testid="job-assignment"]').text()).toBe(assigned);
		const moved = mountCard(
			job({ assignment: assigned, quotaSwitch: "switched a → b (x)" }),
			"",
		);
		expect(moved.find('[data-testid="job-assignment"]').exists()).toBe(false);
	});
});

describe("JobCard action buttons", () => {
	it("emits retry, summarize, stop and clear with the job", async () => {
		const j = job({
			state: "failed",
			status: "complete",
			actions: { retry: true, stop: true, retryUnavailable: "" },
		});
		const w = mountCard(j, "");
		await w.find('button[aria-label="Retry"]').trigger("click");
		await w.find('[data-testid="job-summarize"]').trigger("click");
		await w.find('button[aria-label="Stop"]').trigger("click");
		await w.find('[data-testid="job-clear"]').trigger("click");
		expect(w.emitted("retry")).toEqual([[j]]);
		expect(w.emitted("summarize")).toEqual([[j]]);
		expect(w.emitted("stop")).toEqual([[j]]);
		expect(w.emitted("clear")).toEqual([[j]]);
	});

	it("offers no clear button on a running or scheduled job", () => {
		expect(
			mountCard(job({}), "").find('[data-testid="job-clear"]').exists(),
		).toBe(false);
		expect(
			mountCard(job({ scheduled: true, scheduleID: "a/t", state: "done" }), "")
				.find('[data-testid="job-clear"]')
				.exists(),
		).toBe(false);
	});
});

describe("JobCard scheduled job", () => {
	it("names the schedule's task without its agent", () => {
		const w = mountCard(
			job({ scheduled: true, scheduleID: "main/nightly-scan" }),
			"",
		);
		expect(w.find('[data-testid="job-scheduled"]').exists()).toBe(true);
		const task = w.find('[data-testid="job-schedule-task"]');
		expect(task.text()).toBe("nightly-scan");
		expect(task.attributes("title")).toBe("main/nightly-scan");
	});
});

// #1095, #1433: queued merges and discussions badge their kind and show
// their place in the merge queue and why they ended.
describe("JobCard queued kinds", () => {
	it("badges a safe merge and says when it is merging now", () => {
		const w = mountCard(job({ kind: "merge", status: "active" }), "");
		expect(w.find('[data-testid="job-kind"]').text()).toBe("Safe merge");
		expect(w.find('[data-testid="job-queue-position"]').text()).toBe(
			"merging now",
		);
		expect(w.text()).toContain("PR #1");
	});

	it("shows a waiting merge's priority", () => {
		const w = mountCard(
			job({
				kind: "merge",
				status: "queued",
				state: "starting",
				queuePosition: 3,
			}),
			"",
		);
		expect(w.find('[data-testid="job-queue-position"]').text()).toBe(
			"queued · priority #3",
		);
	});

	it("shows no queue text for a merge with no position or that ended", () => {
		for (const over of [
			{ status: "queued", state: "starting" },
			{ status: "complete", state: "done", summary: "Merged" },
		] as Partial<ProjectJob>[]) {
			const w = mountCard(job({ kind: "merge", ...over }), "");
			expect(w.find('[data-testid="job-queue-position"]').exists()).toBe(false);
		}
	});

	it("badges a discussion and shows why it ended", () => {
		const w = mountCard(
			job({
				kind: "discuss",
				status: "complete",
				state: "failed",
				summary: "No answer posted",
			}),
			"",
		);
		expect(w.find('[data-testid="job-kind"]').text()).toBe("Discuss");
		expect(w.text()).toContain("Discussion #1");
		expect(w.find('[data-testid="job-queue-position"]').exists()).toBe(false);
		expect(w.find('[data-testid="job-reason"]').text()).toBe(
			"No answer posted",
		);
	});

	it("shows no kind badge on a fix job", () => {
		expect(
			mountCard(job({}), "").find('[data-testid="job-kind"]').exists(),
		).toBe(false);
	});
});

describe("JobCard progress", () => {
	it("fills the bar by the share of plan steps done", () => {
		const w = mountCard(job({ progressDone: 1, progressTotal: 3 }), "");
		expect(
			w.find('[data-testid="job-progress"]').attributes("style"),
		).toContain("width: 33%");
		expect(w.text()).toContain("1/3");
	});
});
