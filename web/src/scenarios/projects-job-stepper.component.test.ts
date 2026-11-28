// Ported from web/e2e/projects.spec.ts (#1636): the job detail page's
// lifecycle stepper (#1688) and its header on narrow screens (#1687).
import { expect, test } from "vitest";
import { commands, page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { setup } from "./projects-fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../components/projects/ProjectJobDetail.vue"),
	() => import("../views/ProjectsView.vue"),
);

const JOB = (n: number) => `/agents/coder/projects/lsegal%2Faviary/jobs/${n}`;

const currentMarker = () =>
	page
		.getByTestId("lifecycle")
		.locator('[aria-current="step"]')
		.getByTestId("lifecycle-marker");

for (const { name, width, height } of [
	{ name: "mobile", width: 390, height: 844 },
	{ name: "wide desktop", width: 1600, height: 900 },
]) {
	test(`the job detail stepper's current ring is not clipped at ${name} width (#1688)`, async () => {
		await page.viewport(width, height);
		setup();
		await renderApp(JOB(218));
		const ring = currentMarker();
		await expect.element(ring).toBeVisible();
		// The ring is the marker's own box, so it must sit wholly inside the
		// stepper, which hides its overflow, and around the 24px circle.
		const box = ring.element().getBoundingClientRect();
		const clip = page
			.getByTestId("lifecycle")
			.element()
			.getBoundingClientRect();
		expect(box.width).toBe(30);
		expect(box.height).toBe(30);
		expect(box.y).toBeGreaterThanOrEqual(clip.y);
		expect(box.y + box.height).toBeLessThanOrEqual(clip.y + clip.height);
		expect(box.x).toBeGreaterThanOrEqual(clip.x);
		expect(box.x + box.width).toBeLessThanOrEqual(clip.x + clip.width);
		expect(getComputedStyle(ring.element()).backgroundColor).not.toBe(
			"rgba(0, 0, 0, 0)",
		);
	});
}

test("a running job's current step travels like a running workflow card (#1688)", async () => {
	setup();
	await renderApp(JOB(218));
	const current = currentMarker();
	await expect.element(current).toHaveClass(/snake-border/);
	const el = current.element() as HTMLElement;
	const before = getComputedStyle(el, "::before");
	expect({
		name: before.animationName,
		duration: before.animationDuration,
		easing: before.animationTimingFunction,
		color: el.style.getPropertyValue("--snake"),
	}).toEqual({
		name: "snake-border",
		duration: "1.6s",
		easing: "linear",
		color: "#3b82f6",
	});
	// Only the current step animates.
	expect(
		page
			.getByTestId("lifecycle")
			.getByTestId("lifecycle-marker")
			.elements()
			.filter((m) => m.classList.contains("snake-border")),
	).toHaveLength(1);
});

test("the current step's ring is static under reduced motion (#1688)", async () => {
	await commands.emulateMedia({ reducedMotion: "reduce" });
	setup();
	await renderApp(JOB(218));
	const current = currentMarker();
	await expect.element(current).toBeVisible();
	expect(getComputedStyle(current.element(), "::before").animationName).toBe(
		"none",
	);
});

for (const { state, number } of [
	{ state: "paused", number: 214 },
	{ state: "failed", number: 209 },
	{ state: "starting", number: 221 },
]) {
	test(`a ${state} job's current step does not animate (#1688)`, async () => {
		setup();
		await renderApp(JOB(number));
		const steps = page.getByTestId("lifecycle");
		await expect
			.poll(() => steps.locator('[aria-current="step"]').elements().length)
			.toBe(1);
		expect(steps.locator(".snake-border").elements()).toHaveLength(0);
	});
}

test("job detail header drops the icon tile on narrow screens and centers its PR link (#1687)", async () => {
	setup();
	await renderApp(JOB(218));
	const tile = page.getByTestId("settings-header-icon");
	const look = () => {
		const row = page.getByTestId("settings-title-row").element();
		const q = (id: string) =>
			row.querySelector(`[data-testid="${id}"]`) as HTMLElement;
		const box = (el: Element) => el.getBoundingClientRect();
		const mid = (el: Element) => box(el).top + box(el).height / 2;
		const issue = q("job-detail-issue-link");
		const pr = q("job-detail-pr-link");
		const icon = pr.querySelector("[data-testid=pr-state-icon]") as Element;
		const prText = pr.querySelector("span") as Element;
		const title = q("job-detail-job-title");
		const firstLine = title.getClientRects()[0];
		return {
			rowLeft:
				box(row).left + Number.parseFloat(getComputedStyle(row).paddingLeft),
			metaLeft: box(q("job-detail-meta")).left,
			metaBottom: box(q("job-detail-meta")).bottom,
			offsets: [mid(icon), mid(prText)].map((m) => Math.abs(m - mid(issue))),
			iconHeight: box(icon).height,
			fontSize: Number.parseFloat(getComputedStyle(issue).fontSize),
			issueTop: box(issue).top,
			titleTop: firstLine.top,
		};
	};
	for (const width of [360, 430, 640]) {
		await page.viewport(width, 900);
		// Playwright's toBeHidden: absent, or present but not displayed.
		await expect
			.poll(() => (tile.query()?.getClientRects().length ?? 0) > 0)
			.toBe(false);
		const l = look();
		// The meta line starts at the row's left padding, with no tile beside it.
		expect(Math.abs(l.metaLeft - l.rowLeft)).toBeLessThanOrEqual(1);
		// The title sits on its own line below the issue and PR links.
		expect(l.titleTop).toBeGreaterThanOrEqual(l.metaBottom - 1);
		expect(Math.max(...l.offsets)).toBeLessThanOrEqual(1);
		expect(l.iconHeight).toBe(l.fontSize);
	}
	for (const width of [768, 1280]) {
		await page.viewport(width, 900);
		await expect.element(tile).toBeVisible();
		const l = look();
		expect(Math.max(...l.offsets)).toBeLessThanOrEqual(1);
		// The title shares the links' line.
		expect(Math.abs(l.titleTop - l.issueTop)).toBeLessThanOrEqual(1);
	}
});
