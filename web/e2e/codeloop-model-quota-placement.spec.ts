import { expect, type Page, test } from "@playwright/test";
import { headerSettled } from "./helpers/boardHeader";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";

// The Code Loop board's agent models and quota show only in the ⓘ Board
// details popover (or in "…" when the details moved there on a narrow phone),
// never as an inline row on the board, at every width, on a project board, the
// all-projects board and an `aviary watch` minimal session (#1580, #1714).
// The closed ⓘ carries a warning dot while a provider is signed out, out of
// quota or failing.
// Fixtures follow the payloads of project_status and project_job_list.

const QUOTA = "week 65% left";
const TARGETS = ["lsegal/aviary", "lsegal/forgo"];
const WIDTHS = [360, 430, 640, 900, 1280];

type CLI = {
	name: string;
	models: string[];
	quota: string;
	signedIn?: boolean;
	error?: string;
};
const HEALTHY: CLI[] = [
	{ name: "claude", models: ["opus"], quota: QUOTA, signedIn: true },
];

async function setupBoard(page: Page, clis: CLI[]) {
	await setAuthToken(page);
	await mockMCP(page, {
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
}

// An `aviary watch` session: no token and minimal mode (#991).
async function setupWatch(page: Page, clis: CLI[]) {
	await page.addInitScript(() => localStorage.removeItem("aviary_token"));
	await page.route("/api/health", (route) =>
		route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				ok: true,
				version: "dev",
				auth_disabled: true,
				minimal: true,
			}),
		}),
	);
	await mockMCP(page, {
		agent_list: [{ name: "watch" }],
		job_list: [],
		task_list: [],
		task_upcoming: [],
		config_validate: [],
		config_get: {
			agents: [{ name: "watch", projects: [{ target: "owner/repo" }] }],
		},
		project_status: {
			running: true,
			states: { starting: 0, paused: 0, running: 0, done: 0, failed: 0 },
			targets: ["owner/repo"],
			delivery: "poll",
			clis,
		},
		project_job_list: { jobs: [], total: 0, offset: 0, limit: 50 },
	});
}

const SURFACES = [
	{
		name: "a project board",
		setup: setupBoard,
		path: "/agents/coder/projects/lsegal%2Faviary",
	},
	{
		name: "the all-projects board",
		setup: setupBoard,
		path: "/agents/coder/projects",
	},
	{
		name: "a watch session's project board",
		setup: setupWatch,
		path: "/agents/watch/projects/owner%2Frepo",
	},
	{
		name: "a watch session's all-projects board",
		setup: setupWatch,
		path: "/agents/watch/projects",
	},
];

// Opens the details (ⓘ, or "…" when the details moved there) and returns
// where the models and quota were found and the trigger that holds them.
async function openDetails(page: Page) {
	const info = page.getByTestId("board-info");
	if (await info.isVisible()) {
		await info.click();
		const details = page.getByRole("dialog", { name: "Board details" });
		await expect(details).toBeVisible();
		return details.getByRole("region", { name: "Models and quota" });
	}
	await page.getByTestId("board-more-menu").click();
	const menu = page.getByTestId("board-more-info");
	await expect(menu).toBeVisible();
	return menu.getByRole("region", { name: "Models and quota" });
}

async function closeDetails(page: Page) {
	await page.keyboard.press("Escape");
	await expect(page.getByRole("dialog", { name: "Board details" })).toHaveCount(
		0,
	);
	await expect(page.getByTestId("board-more-items")).toHaveCount(0);
}

// The warning dot on whichever closed trigger holds the details.
async function alertDot(page: Page) {
	return (await page.getByTestId("board-info").isVisible())
		? page.getByTestId("board-info-alert")
		: page.getByTestId("board-more-menu-alert");
}

for (const surface of SURFACES) {
	test(`${surface.name} shows the models and quota only in the details popover at every width (#1714)`, async ({
		page,
	}) => {
		await surface.setup(page, HEALTHY);
		for (const width of WIDTHS) {
			await page.setViewportSize({ width, height: 900 });
			await page.goto(surface.path);
			await expect(page.getByTestId("stats-toggle")).toBeVisible();
			await headerSettled(page);

			// No inline row anywhere on the board.
			const body = page.getByTestId("board-body");
			await expect(body, `${width}px`).not.toContainText("Models & quota");
			await expect(
				body.getByRole("region", { name: "Models and quota" }),
				`${width}px`,
			).toHaveCount(0);

			// Above a narrow phone the details are the ⓘ popover.
			if (width >= 430)
				await expect(
					page.getByTestId("board-info"),
					`${width}px`,
				).toBeVisible();
			// Every provider is healthy, so the closed trigger has no dot.
			await expect(page.getByTestId("board-info-alert")).toHaveCount(0);
			await expect(page.getByTestId("board-more-menu-alert")).toHaveCount(0);

			// The details list each provider's dot, name, model and quota.
			const clis = await openDetails(page);
			const row = clis.getByTestId("cli-provider");
			await expect(row, `${width}px`).toHaveText(
				new RegExp(`claude\\s*opus\\s*${QUOTA}`),
			);
			await expect(row.locator("span").first()).toHaveClass(/bg-green-500/);
			await closeDetails(page);
		}
	});
}

for (const [problem, cli, description] of [
	[
		"signed out",
		{ name: "gemini", models: [], quota: "signed out", signedIn: false },
		"CLI provider needs attention: gemini signed out",
	],
	[
		"out of quota",
		{ name: "codex", models: [], quota: "weekly 0% left", signedIn: true },
		"CLI provider needs attention: codex out of quota",
	],
] as const) {
	for (const surface of SURFACES) {
		test(`${surface.name} marks the closed details when a provider is ${problem} (#1580, #1714)`, async ({
			page,
		}) => {
			await surface.setup(page, [...HEALTHY, { ...cli, models: [] }]);
			for (const width of WIDTHS) {
				await page.setViewportSize({ width, height: 900 });
				await page.goto(surface.path);
				await expect(page.getByTestId("stats-toggle")).toBeVisible();
				await headerSettled(page);
				const dot = await alertDot(page);
				await expect(dot, `${width}px`).toBeVisible();
				const trigger = (await page.getByTestId("board-info").isVisible())
					? page.getByTestId("board-info")
					: page.getByTestId("board-more-menu");
				await expect(trigger, `${width}px`).toHaveAccessibleDescription(
					description,
				);
				const clis = await openDetails(page);
				await expect(clis.getByTestId("cli-provider")).toHaveCount(2);
				await expect(clis).toContainText(cli.quota);
				await closeDetails(page);
			}
		});
	}
}
