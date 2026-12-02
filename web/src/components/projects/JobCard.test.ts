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
