// A scheduled card's output panel between runs sizes to its content: the
// last run's summary wrapped, top-aligned and clamped with "more" opening
// the run, or one muted line before any run (#1823).
import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { currentURL, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { boundingBoxOf } from "./helpers/box";
import {
	BOARD,
	expectCount,
	finishedRun,
	RELEASE_TASK,
	releaseEntry,
	setup,
	TASKS,
} from "./project-schedules-fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../components/projects/ProjectJobDetail.vue"),
	() => import("../views/ProjectsView.vue"),
);

const RUN = 1795457053;
const LONG_SUMMARY =
	"✓ Filed 10 Go coverage tickets (#1781–#1790) for the packages under 80% line coverage. " +
	"Each ticket names the uncovered functions, the test file to extend, and the expected coverage after the change. " +
	"Skipped internal/projects/watch.go because #1755 already covers it. " +
	"The next run picks up from internal/scheduler. " +
	"No duplicates of earlier scans were found.";

function withSummary(summary: string) {
	const run = finishedRun(RUN, 2, "succeeded", summary);
	return releaseEntry({
		number: RUN,
		key: `lsegal/aviary#${RUN}`,
		last_run: run,
		recent_runs: [run],
	});
}

for (const width of [360, 430, 1280]) {
	test(`a long last-run summary wraps, clamps, and opens the run with "more" at ${width}px`, async () => {
		await page.viewport(width, 900);
		setup({ tasks: [RELEASE_TASK], entries: [withSummary(LONG_SUMMARY)] });
		await renderApp(BOARD);
		const card = page.getByTestId("scheduled-card");
		const summary = card.getByTestId("scheduled-last-summary");
		await expect.element(summary).toHaveTextContent(LONG_SUMMARY);
		const box = await boundingBoxOf(summary);
		const lineHeight = Number.parseFloat(
			getComputedStyle(summary.element()).lineHeight,
		);
		// Wrapped over several lines, but no more than the clamp's five.
		expect(box.height).toBeGreaterThan(lineHeight * 1.5);
		expect(box.height).toBeLessThanOrEqual(lineHeight * 5 + 1);
		await expect.element(summary).toHaveAttribute("data-clamped", "true");
		// Top-aligned: the summary starts at the panel's top padding.
		const panel = await boundingBoxOf(card.getByTestId("scheduled-empty"));
		expect(box.y - panel.y).toBeLessThan(12);
		await card.getByTestId("scheduled-last-more").click();
		await expect.poll(currentURL).toMatch(new RegExp(`/jobs/${RUN}`));
	});
}

test("a short summary leaves no empty space in the panel and shows no more", async () => {
	await page.viewport(430, 900);
	setup({ tasks: [RELEASE_TASK], entries: [withSummary("Released v0.7.9")] });
	await renderApp(BOARD);
	const card = page.getByTestId("scheduled-card");
	const summary = card.getByTestId("scheduled-last-summary");
	await expect.element(summary).toHaveText("Released v0.7.9");
	const text = await boundingBoxOf(summary);
	const panel = await boundingBoxOf(card.getByTestId("scheduled-empty"));
	// One line plus the panel's tight padding, nothing above or below.
	expect(panel.height - text.height).toBeLessThanOrEqual(24);
	await expectCount(card.getByTestId("scheduled-last-more"), 0);
	// The summary itself opens the run.
	await summary.click();
	await expect.poll(currentURL).toMatch(new RegExp(`/jobs/${RUN}`));
});

test("a schedule that hasn't run shows one compact muted line", async () => {
	await page.viewport(430, 900);
	setup({ tasks: [TASKS[1]], entries: [] });
	await renderApp(BOARD);
	const card = page.getByTestId("scheduled-card");
	const line = card.getByTestId("scheduled-last");
	await expect.element(line).toHaveTextContent(/^Hasn't run yet/);
	const panel = await boundingBoxOf(card.getByTestId("scheduled-empty"));
	expect(panel.height).toBeLessThan(40);
});
