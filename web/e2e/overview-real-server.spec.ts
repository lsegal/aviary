import { expect, type Locator, type Page, type Route } from "@playwright/test";
import type { AviaryServer } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";
import { FAIL_MARKER, SLOW_MARKER } from "./helpers/standInModel";
import { addTask, test as taskTest } from "./helpers/taskPage";

// The System → Overview page (/system/overview) against a real server: its
// stat cards, Config Validation panel, Refresh and Re-check (#3646).
// OverviewView.test.ts covers the page with a mocked store. Two agents run
// on the stand-in model, vllm/test (helpers/standInModel.ts), so tasks
// finish, fail or stay running on demand.

const test = taskTest.extend({
	aviaryNoAgents: true,
	aviaryYaml: async ({ model }, use) => {
		await use(`agents:
  - name: bot
    model: vllm/test
  - name: other
    model: vllm/test
models:
  providers:
    vllm:
      base_uri: ${model.url}
scheduler:
  precompute_tasks: false
`);
	},
});

interface Agent {
	name: string;
	state: string;
	builtin?: boolean;
}

interface Job {
	id: string;
	status: string;
}

interface Issue {
	level: string;
	field: string;
	message: string;
}

const call = async <T>(mcp: MCPClient, tool: string, args: object = {}) =>
	JSON.parse((await mcp.callTool(tool, args)) || "null") as T;

const overviewURL = (aviary: AviaryServer) => `${aviary.url}/system/overview`;

const statCards = (page: Page) =>
	page.getByTestId("overview-stat-cards").locator(":scope > *");
const agentsCard = (page: Page) =>
	statCards(page).filter({ hasText: /^\s*Agents/ });
const jobsCard = (page: Page) => page.getByTestId("overview-jobs-card");
const jobsAgentChips = (page: Page) => page.getByTestId("overview-jobs-agent");
const sessionsCard = (page: Page) =>
	statCards(page).filter({ hasText: /^\s*Sessions/ });
const healthCard = (page: Page) =>
	statCards(page).filter({ hasText: /^\s*Config\s+Health/ });
const validationPanel = (page: Page) =>
	page.locator("div.rounded-xl").filter({
		has: page.getByRole("heading", { name: "Config Validation" }),
	});
const recheck = (page: Page) => page.getByTestId("overview-recheck");
const errors = (page: Page) => page.getByTestId("overview-errors");
const refresh = (page: Page) => page.getByTestId("overview-refresh");

/** The name of the tool an /mcp request calls, when it is a tools/call. */
function toolCall(route: Route): { id: number; name: string } | undefined {
	try {
		const body = JSON.parse(route.request().postData() ?? "") as {
			id: number;
			method?: string;
			params?: { name?: string };
		};
		if (body.method !== "tools/call" || !body.params?.name) return undefined;
		return { id: body.id, name: body.params.name };
	} catch {
		return undefined;
	}
}

const toolError = (id: number, message: string) => ({
	status: 200,
	contentType: "application/json",
	body: JSON.stringify({
		jsonrpc: "2.0",
		id,
		result: { isError: true, content: [{ type: "text", text: message }] },
	}),
});

/**
 * Answers the next call of each tool in failures with a tool error carrying
 * its message, once; every other call reaches the server.
 */
async function failOnce(page: Page, failures: Record<string, string>) {
	const pending = new Map(Object.entries(failures));
	const handler = async (route: Route) => {
		const call = toolCall(route);
		const message = call && pending.get(call.name);
		if (!call || message === undefined) return route.fallback();
		pending.delete(call.name);
		await route.fulfill(toolError(call.id, message));
	};
	await page.route("**/mcp", handler);
	return () => page.unroute("**/mcp", handler);
}

/**
 * Waits until config_validate reports nothing, so the provider ping that
 * starts on the first check has passed and the page loads Healthy.
 */
async function waitUntilHealthy(aviary: AviaryServer) {
	const mcp = new MCPClient(aviary);
	await expect
		.poll(async () => call<Issue[]>(mcp, "config_validate"), {
			timeout: 15_000,
		})
		.toEqual([]);
}

/** Waits until every job is in one of statuses and there are count of them. */
async function waitForJobs(
	mcp: MCPClient,
	check: (jobs: Job[]) => boolean,
): Promise<Job[]> {
	let last: Job[] = [];
	await expect
		.poll(
			async () => {
				last = (await call<Job[] | null>(mcp, "job_list")) ?? [];
				return check(last);
			},
			{ timeout: 30_000 },
		)
		.toBe(true);
	return last;
}

const count = (jobs: Job[], status: string) =>
	jobs.filter((j) => j.status === status).length;

/**
 * Expects the card's status badges, not its per-agent job chips, to read
 * exactly texts, in any order.
 */
async function expectBadges(card: Locator, texts: string[]) {
	const badges = card.locator(
		'span.rounded-full:not([data-testid="overview-jobs-agent"])',
	);
	await expect(badges).toHaveCount(texts.length);
	const shown = (await badges.allTextContents()).map((t) =>
		t.replace(/\s+/g, " ").trim(),
	);
	expect(shown.sort()).toEqual([...texts].sort());
}

test("the Agents and Jobs cards match agent_list and job_list", async ({
	page,
	aviary,
	model,
}) => {
	const mcp = new MCPClient(aviary);
	await addTask(aviary, "done", "finish");
	await addTask(aviary, "broken", `${FAIL_MARKER} break`);
	await aviary.cli(
		"task",
		"add",
		"other",
		"slow",
		`${SLOW_MARKER} wait`,
		"--every",
		"1h",
	);
	await aviary.cli("task", "run", "bot/done");
	await aviary.cli("task", "run", "bot/broken");
	await waitForJobs(
		mcp,
		(jobs) =>
			jobs.length === 2 &&
			count(jobs, "completed") === 1 &&
			count(jobs, "failed") === 1,
	);
	await aviary.cli("task", "run", "other/slow");
	const jobs = await waitForJobs(
		mcp,
		(list) => list.length === 3 && count(list, "in_progress") === 1,
	);
	const agents = (await call<Agent[]>(mcp, "agent_list")).filter(
		(a) => !a.builtin,
	);
	expect(agents.map((a) => a.name).sort()).toEqual(["bot", "other"]);

	await page.goto(overviewURL(aviary));
	const states: Record<string, number> = {};
	for (const a of agents) states[a.state] = (states[a.state] ?? 0) + 1;
	// #3644: the built-in projects agent is not counted.
	await expect(agentsCard(page).locator("span.text-2xl")).toHaveText(
		String(agents.length),
	);
	await expectBadges(
		agentsCard(page),
		Object.entries(states).map(([state, n]) => `${n} ${state}`),
	);
	await expect(jobsCard(page).locator("span.text-2xl")).toHaveText(
		String(jobs.length),
	);
	await expectBadges(jobsCard(page), ["1 running", "1 failed"]);
	await expect(jobsAgentChips(page)).toHaveText(["bot: 2", "other: 1"]);
	model.release();
});

test.describe("a config warning", () => {
	test.use({
		aviaryYaml: async ({ model }, use) => {
			await use(`agents:
  - name: bot
    model: vllm/test
  - name: creds
    model: anthropic/claude-sonnet-4-5
models:
  providers:
    vllm:
      base_uri: ${model.url}
scheduler:
  precompute_tasks: false
`);
		},
	});

	test("reads Warnings, lists it, and Re-check shows the provider ping", async ({
		page,
		aviary,
	}) => {
		const mcp = new MCPClient(aviary);
		await page.goto(overviewURL(aviary));
		await expect(healthCard(page)).toContainText("Warnings");
		const panel = validationPanel(page);
		const warning = panel
			.locator("li")
			.filter({ hasText: "agents[1].model" })
			.first();
		await expect(warning).toContainText(/anthropic/i);

		// The provider ping finishes in the background; Re-check shows what
		// config_validate reports once it has.
		let issues: Issue[] = [];
		await expect
			.poll(
				async () => {
					issues = await call<Issue[]>(mcp, "config_validate");
					return issues.some((i) => !/pending/i.test(i.message));
				},
				{ timeout: 15_000 },
			)
			.toBe(true);
		await recheck(page).click();
		await expect(recheck(page)).toBeEnabled();
		issues = await call<Issue[]>(mcp, "config_validate");
		for (const issue of issues) {
			const row = panel
				.locator("li")
				.filter({ hasText: issue.field })
				.filter({ hasText: issue.message });
			await expect(row.first()).toBeVisible();
		}
		await expect(panel.locator("li")).toHaveCount(issues.length);
	});
});

test("a failed config_validate is not Healthy, and a later Re-check clears it", async ({
	page,
	aviary,
}) => {
	await waitUntilHealthy(aviary);
	await page.goto(overviewURL(aviary));
	await expect(healthCard(page)).toContainText("Healthy");

	const unroute = await failOnce(page, {
		config_validate: "config_validate exploded",
	});
	await recheck(page).click();
	await expect(
		errors(page).getByText("config_validate exploded"),
	).toBeVisible();
	// #3642: the checks did not run, so nothing says they passed.
	await expect(healthCard(page)).not.toContainText("Healthy");
	await expect(healthCard(page)).not.toContainText("all checks passed");
	await expect(validationPanel(page)).not.toContainText("No issues found");
	await expect(validationPanel(page)).toContainText("config_validate exploded");
	await unroute();

	await recheck(page).click();
	await expect(healthCard(page)).toContainText("Healthy");
	await expect(errors(page).getByText("config_validate exploded")).toHaveCount(
		0,
	);
	await expect(validationPanel(page)).toContainText("No issues found");
});

test("a Refresh where job_list and config_validate fail shows both errors", async ({
	page,
	aviary,
}) => {
	await addTask(aviary, "done", "finish");
	await aviary.cli("task", "run", "bot/done");
	await waitForJobs(
		new MCPClient(aviary),
		(jobs) => jobs.length === 1 && count(jobs, "completed") === 1,
	);
	await page.goto(overviewURL(aviary));
	await expect(jobsCard(page).locator("span.text-2xl")).toHaveText("1");

	await failOnce(page, {
		job_list: "job_list exploded",
		config_validate: "config_validate exploded",
	});
	await refresh(page).click();
	// #3642: each failure is shown, not only the last one.
	await expect(errors(page).getByText("job_list exploded")).toBeVisible();
	await expect(
		errors(page).getByText("config_validate exploded"),
	).toBeVisible();
	await expect(jobsCard(page)).not.toContainText("no jobs yet");
	await expect(jobsCard(page).locator("span.text-2xl")).not.toHaveText("0");
	await expect(healthCard(page)).not.toContainText("Healthy");
});

test("Re-check is disabled while it runs", async ({ page, aviary }) => {
	await page.goto(overviewURL(aviary));
	await expect(recheck(page)).toBeEnabled();

	let release: () => void = () => {};
	const held = new Promise<void>((resolve) => {
		release = resolve;
	});
	let calls = 0;
	await page.route("**/mcp", async (route) => {
		if (toolCall(route)?.name !== "config_validate") return route.fallback();
		calls += 1;
		await held;
		await route.fallback();
	});
	await recheck(page).click();
	// #3642: a second click cannot send a second check.
	await expect(recheck(page)).toBeDisabled();
	await expect(validationPanel(page)).toContainText("Running checks…");
	await expect(recheck(page)).toContainText("Running checks…");
	await recheck(page).click({ force: true });
	release();
	await expect(recheck(page)).toBeEnabled();
	expect(calls).toBe(1);
});

test("each stat card and System page card opens its page", async ({
	page,
	aviary,
}) => {
	await addTask(aviary, "done", "finish");
	await aviary.cli("task", "add", "other", "done", "finish", "--every", "1h");
	await aviary.cli("task", "run", "bot/done");
	await aviary.cli("task", "run", "other/done");
	await waitForJobs(
		new MCPClient(aviary),
		(jobs) => jobs.length === 2 && count(jobs, "completed") === 2,
	);
	await page.goto(overviewURL(aviary));
	const cards: { name: string; card: () => Locator; url: RegExp }[] = [
		// /agents opens the first agent.
		{ name: "Agents", card: () => agentsCard(page), url: /\/agents(\/|$)/ },
		{
			name: "Sessions",
			card: () => sessionsCard(page),
			url: /\/system\/sessions$/,
		},
	];
	for (const { name, card, url } of cards) {
		await card().click();
		await expect(page, name).toHaveURL(url);
		await page.goto(overviewURL(aviary));
	}

	// #3644: the Jobs card links every agent whose jobs it counts to that
	// agent's task runs.
	await expect(jobsAgentChips(page)).toHaveText(["bot: 1", "other: 1"]);
	for (const agent of ["bot", "other"]) {
		await jobsAgentChips(page)
			.filter({ hasText: `${agent}:` })
			.click();
		await expect(page).toHaveURL(new RegExp(`/agents/${agent}/tasks$`));
		await page.goto(overviewURL(aviary));
	}

	const systemCards = page
		.getByTestId("overview-system-pages")
		.locator('a[data-testid^="overview-system-card-"]');
	await expect(systemCards.first()).toBeVisible();
	const total = await systemCards.count();
	expect(total).toBeGreaterThan(0);
	for (let i = 0; i < total; i += 1) {
		const card = systemCards.nth(i);
		const href = (await card.getAttribute("href")) ?? "";
		expect(href).toMatch(/^\//);
		await card.click();
		await expect(page).toHaveURL(new RegExp(`${escapeRegExp(href)}$`));
		await page.goto(overviewURL(aviary));
	}
});

function escapeRegExp(text: string) {
	return text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}
