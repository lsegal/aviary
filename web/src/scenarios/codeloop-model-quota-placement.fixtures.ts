// Shared by the Code Loop models and quota placement component tests
// (#1580, #1714): fixtures for a signed-in board and an `aviary watch`
// session, and the checks every width runs.
import { expect } from "vitest";
import { commands, type Locator, page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { mockMCP, route } from "../component-test/server";
import { headerSettled } from "./helpers/boardHeader";

export const QUOTA = "week 65% left";
export const WIDTHS = [360, 430, 640, 900, 1280];
const TARGETS = ["lsegal/aviary", "lsegal/forgo"];

export type CLI = {
	name: string;
	models: string[];
	quota: string;
	signedIn?: boolean;
};
export const HEALTHY: CLI[] = [
	{ name: "claude", models: ["opus"], quota: QUOTA, signedIn: true },
];
export const PROBLEMS = [
	{
		problem: "signed out",
		cli: { name: "gemini", models: [], quota: "signed out", signedIn: false },
		description: "CLI provider needs attention: gemini signed out",
	},
	{
		problem: "out of quota",
		cli: { name: "codex", models: [], quota: "weekly 0% left", signedIn: true },
		description: "CLI provider needs attention: codex out of quota",
	},
];

export const WATCH_HEALTH = {
	ok: true,
	version: "dev",
	auth_disabled: true,
	minimal: true,
};

/** Mocks a board whose agent runs the given CLIs, as a watch session when health is given. */
export function setup(clis: CLI[], health?: object) {
	mockMCP({
		agent_list: [{ name: "coder" }],
		job_list: [],
		task_upcoming: [],
		config_validate: [],
		config_get: {
			agents: [
				{
					name: "coder",
					model: "cli/claude/opus",
					projects: TARGETS.map((target) => ({ target })),
				},
			],
		},
		project_status: {
			running: true,
			targets: TARGETS,
			issue_counts: { "lsegal/aviary": 3, "lsegal/forgo": 0 },
			delivery: "poll",
			instanceID: "AB12CD34",
			clis,
			states: { starting: 0, paused: 0, running: 0, done: 0, failed: 0 },
			recent_logs: "",
		},
		project_job_list: { jobs: [], total: 0, offset: 0, limit: 50 },
		task_list: [],
	});
	// After mockMCP, whose own /api/health route it overrides.
	if (health)
		route("/api/health", (r) =>
			r.fulfill({
				status: 200,
				contentType: "application/json",
				body: JSON.stringify(health),
			}),
		);
}

/** Whether any match is visible, as Playwright's isVisible. */
export function isVisible(loc: Locator): boolean {
	return loc.elements().some((el) => {
		const box = el.getBoundingClientRect();
		return (
			box.width > 0 &&
			box.height > 0 &&
			el.checkVisibility({ visibilityProperty: true })
		);
	});
}

/** Renders the board at a width and waits for its header to settle. */
export async function open(path: string, width: number, watch = false) {
	await page.viewport(width, 900);
	await renderApp(path, watch ? { token: null } : {});
	await expect.element(page.getByTestId("stats-toggle")).toBeVisible();
	await headerSettled();
}

/** The closed trigger holding the details: ⓘ, or "…" when they moved there. */
export function detailsTrigger() {
	return isVisible(page.getByTestId("board-info"))
		? page.getByTestId("board-info")
		: page.getByTestId("board-more-menu");
}

/** Opens the details and returns their Models and quota section. */
export async function openDetails() {
	if (isVisible(page.getByTestId("board-info"))) {
		await page.getByTestId("board-info").click();
		const details = page.getByRole("dialog", { name: "Board details" });
		await expect.element(details).toBeVisible();
		return details.getByRole("region", { name: "Models and quota" });
	}
	await page.getByTestId("board-more-menu").click();
	const menu = page.getByTestId("board-more-info");
	await expect.element(menu).toBeVisible();
	return menu.getByRole("region", { name: "Models and quota" });
}

export async function closeDetails() {
	await commands.keyPress("Escape");
	await expect
		.poll(() => isVisible(page.getByRole("dialog", { name: "Board details" })))
		.toBe(false);
	await expect
		.poll(() => isVisible(page.getByTestId("board-more-items")))
		.toBe(false);
}

/** No inline row; the details list each provider; no dot while all are healthy. */
export async function expectOnlyInDetails(width: number) {
	const body = page.getByTestId("board-body");
	expect(body.element().textContent, `${width}px`).not.toContain(
		"Models & quota",
	);
	expect(
		body.getByRole("region", { name: "Models and quota" }).elements(),
		`${width}px`,
	).toHaveLength(0);
	// Above a narrow phone the details are the ⓘ popover.
	if (width >= 430)
		await expect.element(page.getByTestId("board-info")).toBeVisible();
	expect(page.getByTestId("board-info-alert").elements()).toHaveLength(0);
	expect(page.getByTestId("board-more-menu-alert").elements()).toHaveLength(0);

	const clis = await openDetails();
	const row = clis.getByTestId("cli-provider");
	await expect
		.poll(() => row.element().textContent?.replace(/\s+/g, ""))
		.toBe(`claudeopus${QUOTA.replace(/\s+/g, "")}`);
	expect(row.element().querySelector("span")?.className).toMatch(
		/bg-green-500/,
	);
	await closeDetails();
}

/** The closed trigger carries a described dot and the details list the problem. */
export async function expectWarning(
	width: number,
	quota: string,
	description: string,
) {
	const inInfo = isVisible(page.getByTestId("board-info"));
	const trigger = detailsTrigger();
	const dot = page.getByTestId(
		inInfo ? "board-info-alert" : "board-more-menu-alert",
	);
	await expect.element(dot, { message: `${width}px` }).toBeVisible();
	await expect.element(trigger).toHaveAccessibleDescription(description);
	const clis = await openDetails();
	expect(clis.getByTestId("cli-provider").elements()).toHaveLength(2);
	await expect.poll(() => clis.element().textContent).toContain(quota);
	await closeDetails();
}
