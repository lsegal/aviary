import { expect, type Page, type Request } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";
import { chooseValue } from "./helpers/select";

// System → Tools against a real server: the catalog comes from the server's
// own tools/list, and the Run Tool modal calls real tools.
// SystemToolsView.test.ts covers the page with a mocked MCP client.
//
// Tests marked test.fixme reproduce open bugs; the fix's PR removes the
// marker.

interface ToolCall {
	name: string;
	arguments: Record<string, unknown>;
}

/** Records the page's tools/call requests, in order. */
function recordCalls(page: Page): ToolCall[] {
	const calls: ToolCall[] = [];
	page.on("request", (req: Request) => {
		if (
			req.method() !== "POST" ||
			!new URL(req.url()).pathname.endsWith("/mcp")
		)
			return;
		const body = req.postDataJSON() as {
			method?: string;
			params?: ToolCall;
		} | null;
		if (body?.method === "tools/call" && body.params)
			calls.push({
				name: body.params.name,
				arguments: body.params.arguments ?? {},
			});
	});
	return calls;
}

/** A Lua script that busy-waits about SLOW_SCRIPT_MS, then prints. */
const SLOW_SCRIPT_MS = 5_000;
const SLOW_SCRIPT = `local s = os.time() while os.time() - s < ${SLOW_SCRIPT_MS / 1000} do end print("slow script done")`;

const callsTo = (calls: ToolCall[], name: string) =>
	calls.filter((c) => c.name === name);

async function openTools(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/tools`);
	await expect(page.getByTestId("run-tool-ping")).toBeVisible({
		timeout: 15_000,
	});
}

const modal = (page: Page) =>
	page.locator("div.fixed.inset-0").filter({ hasText: "Run Tool" });
const output = (page: Page) => page.getByTestId("tool-run-output");
const staleBadge = (page: Page) =>
	modal(page).getByText("Showing stale output", { exact: true });
const runButton = (page: Page) =>
	modal(page).getByRole("button", { name: /^(Run Tool|Running…)$/ });

/** The text field labelled name in the open modal. */
const field = (page: Page, name: string) =>
	modal(page)
		.locator("div.space-y-2")
		.filter({
			has: page.locator("label", { hasText: new RegExp(`^\\s*${name}\\s*$`) }),
		})
		.locator("input, textarea")
		.first();

/** The AppSelect labelled name in the open modal. */
const select = (page: Page, name: string) =>
	modal(page).getByRole("combobox", { name, exact: true });

async function openRun(page: Page, tool: string) {
	await page.getByTestId(`run-tool-${tool}`).click();
	await expect(modal(page)).toBeVisible();
	await expect(modal(page).getByText(tool, { exact: true })).toBeVisible();
}

async function closeRun(page: Page) {
	await modal(page).getByRole("button", { name: "Close", exact: true }).click();
	await expect(modal(page)).toHaveCount(0);
}

async function run(page: Page) {
	await runButton(page).click();
	await expect(runButton(page)).toHaveText("Run Tool", { timeout: 15_000 });
}

test("the catalog lists every tool the server has, each with Run", async ({
	page,
	aviary,
}) => {
	const names = await new MCPClient(aviary).toolNames();
	expect(names.length).toBeGreaterThan(0);
	await openTools(page, aviary);

	const mcpTools = page
		.locator("div.rounded-2xl")
		.filter({ has: page.getByText("MCP Tools", { exact: true }) });
	await expect(mcpTools.locator("p").nth(1)).toHaveText(String(names.length));

	const groups = page.locator("section h3");
	// The tool groups plus Activated Skills.
	expect(await groups.count()).toBeGreaterThan(1);
	await expect(
		page.locator("section").getByRole("heading", { name: "Activated Skills" }),
	).toBeVisible();

	for (const name of names)
		await expect(page.getByTestId(`run-tool-${name}`)).toHaveCount(1);
	await expect(page.locator('[data-testid^="run-tool-"]')).toHaveCount(
		names.length,
	);
});

test("running ping shows pong", async ({ page, aviary }) => {
	await openTools(page, aviary);
	await openRun(page, "ping");
	await expect(
		modal(page).getByText("This tool does not declare any input arguments."),
	).toBeVisible();
	await run(page);
	await expect(output(page)).toHaveText("pong");
	await expect(staleBadge(page)).toHaveCount(0);
});

test.fixme(// #2790: the runner trims text values before sending them.
"text values reach the tool unchanged", async ({ page, aviary }) => {
	await openTools(page, aviary);

	await openRun(page, "agent_rules_set");
	await field(page, "agent").fill("bot");
	// A single-line input can't hold a newline, so the newline-terminated
	// case needs content to be a textarea.
	const multiline = await field(page, "content").evaluate(
		(el) => el.tagName === "TEXTAREA",
	);
	const content = multiline
		? "    - indented bullet\n\tsecond line\n"
		: "    - indented bullet  ";
	await field(page, "content").fill(content);
	await run(page);
	await expect(output(page)).toContainText("RULES.md written");
	await closeRun(page);

	expect(
		await new MCPClient(aviary).callTool("agent_rules_get", { name: "bot" }),
	).toBe(content);

	await openRun(page, "agent_rules_get");
	await field(page, "name").fill("bot");
	await run(page);
	expect(await output(page).textContent()).toBe(content);
});

test.fixme(// #2791: a failed run keeps the previous output without the stale badge.
"a failed run after a successful one does not show the old output as current", async ({
	page,
	aviary,
}) => {
	await new MCPClient(aviary).callTool("agent_rules_set", {
		agent: "bot",
		content: "rules from the first run",
	});
	await openTools(page, aviary);
	await openRun(page, "agent_rules_get");
	await field(page, "name").fill("bot");
	await run(page);
	await expect(output(page)).toHaveText("rules from the first run");

	await field(page, "name").fill("nobody");
	await run(page);
	await expect(
		modal(page)
			.getByText(/nobody/)
			.first(),
	).toBeVisible();
	// The earlier output may stay only when it is marked stale.
	if ((await output(page).textContent())?.includes("first run"))
		await expect(staleBadge(page)).toBeVisible();
});

test("typed fields parse or reject values before calling the tool", async ({
	page,
	aviary,
}) => {
	const calls = recordCalls(page);
	await openTools(page, aviary);

	// An integer field rejects a fraction.
	await openRun(page, "file_read");
	await field(page, "path").fill("RULES.md");
	await field(page, "offset").fill("1.5");
	await run(page);
	await expect(modal(page)).toContainText("offset must be an integer.");
	expect(callsTo(calls, "file_read")).toHaveLength(0);
	await closeRun(page);

	// A boolean select sends real booleans.
	await openRun(page, "file_glob");
	await field(page, "pattern").fill("*.md");
	await chooseValue(select(page, "include_ignored"), "true");
	await run(page);
	await chooseValue(select(page, "include_ignored"), "false");
	await run(page);
	expect(
		callsTo(calls, "file_glob").map((c) => c.arguments.include_ignored),
	).toEqual([true, false]);
	await closeRun(page);

	// A JSON field rejects invalid JSON.
	await openRun(page, "notification_settings_set");
	await field(page, "settings").fill("{ not json");
	await run(page);
	await expect(modal(page)).toContainText("settings must be valid JSON");
	expect(callsTo(calls, "notification_settings_set")).toHaveLength(0);
});

test("a blank required field is reported without calling the tool", async ({
	page,
	aviary,
}) => {
	const calls = recordCalls(page);
	await openTools(page, aviary);
	await openRun(page, "agent_rules_get");
	await run(page);
	await expect(modal(page)).toContainText("name is required.");
	expect(callsTo(calls, "agent_rules_get")).toHaveLength(0);
});

test("reopening a tool restores its values and output as stale", async ({
	page,
	aviary,
}) => {
	await new MCPClient(aviary).callTool("agent_rules_set", {
		agent: "bot",
		content: "remembered rules",
	});
	await openTools(page, aviary);
	await openRun(page, "agent_rules_get");
	await field(page, "name").fill("bot");
	await run(page);
	await expect(output(page)).toHaveText("remembered rules");
	await expect(staleBadge(page)).toHaveCount(0);
	await closeRun(page);

	await openRun(page, "agent_rules_get");
	await expect(field(page, "name")).toHaveValue("bot");
	await expect(output(page)).toHaveText("remembered rules");
	await expect(staleBadge(page)).toBeVisible();
	await closeRun(page);

	// The same session survives a reload.
	await page.reload();
	await expect(page.getByTestId("run-tool-agent_rules_get")).toBeVisible({
		timeout: 15_000,
	});
	await openRun(page, "agent_rules_get");
	await expect(field(page, "name")).toHaveValue("bot");
	await expect(output(page)).toHaveText("remembered rules");
	await expect(staleBadge(page)).toBeVisible();
});

test("closing the modal during a slow run keeps its result out of another tool", async ({
	page,
	aviary,
}) => {
	await openTools(page, aviary);
	await openRun(page, "agent_run_script");
	await field(page, "agent").fill("bot");
	await field(page, "script").fill(SLOW_SCRIPT);
	const scriptDone = page.waitForResponse(
		(res) => res.request().postData()?.includes('"agent_run_script"') ?? false,
		{ timeout: SLOW_SCRIPT_MS + 15_000 },
	);
	await runButton(page).click();
	await expect(runButton(page)).toHaveText("Running…");
	await closeRun(page);

	await openRun(page, "ping");
	await run(page);
	await expect(output(page)).toHaveText("pong");
	// The response arrives when the script ends; its body can stay open, so
	// give the page a moment to handle the result instead of awaiting it.
	await scriptDone;
	await page.waitForTimeout(1_000);
	await expect(output(page)).not.toContainText("slow script done");
	await expect(output(page)).toHaveText("pong");
	await expect(modal(page).getByText("ping", { exact: true })).toBeVisible();
	await expect(runButton(page)).toHaveText("Run Tool");
});
