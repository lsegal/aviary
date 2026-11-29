import { type Browser, expect, type Page, test } from "@playwright/test";
import {
	LiveTurnServer,
	type TurnTool,
} from "../src/scenarios/data/chat-live-turn";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";

/*
 * A chat's running turn lives on the server, so a client that opens or
 * returns to the chat mid-turn shows the same "…" indicator, tool calls and
 * partial text as the one that sent the message (#764).
 *
 * The single-client scenarios are component tests in
 * web/src/scenarios/chat-live-turn.component.test.ts. This one stays a
 * Playwright spec: it needs two clients live at once, and a component test
 * mounts one app per page.
 */

/** The mock server's state, shared by every page of a test. */
class Server extends LiveTurnServer {
	async attach(page: Page) {
		await setAuthToken(page);
		await page.routeWebSocket(/\/api\/ws/, (ws) => {
			this.sockets.push(ws);
		});
		await mockMCP(page, this.tools());
	}
}

const toolCalls = (page: Page) => page.getByTestId("chat-tool-call");

async function expectLiveTurn(page: Page) {
	await expect(toolCalls(page)).toHaveCount(2);
	await expect(toolCalls(page).nth(0)).toContainText("exec");
	await expect(toolCalls(page).nth(0)).not.toHaveAttribute("data-pending");
	await expect(toolCalls(page).nth(1)).toContainText("web_search");
	await expect(toolCalls(page).nth(1)).toHaveAttribute("data-pending", "true");
	await expect(page.getByText("Looking at the logs")).toBeVisible();
	// The running call's chip is the turn's status; no typing bubble too.
	await expect(page.getByTestId("chat-typing")).toHaveCount(0);
}

async function newPage(browser: Browser, server: Server) {
	const context = await browser.newContext({ ignoreHTTPSErrors: true });
	const page = await context.newPage();
	await server.attach(page);
	return page;
}

test("a second client mid-turn shows the same state and live updates, then the reply once", async ({
	browser,
}) => {
	const server = new Server();
	const first = await newPage(browser, server);
	const second = await newPage(browser, server);
	await first.goto("/agents/assistant/chat");
	await second.goto("/agents/assistant/chat");
	await expectLiveTurn(first);
	await expectLiveTurn(second);
	await expect.poll(() => server.sockets.length).toBeGreaterThanOrEqual(2);

	// The running call finishes and another starts.
	server.turn.items[2].tool = {
		...(server.turn.items[2].tool as TurnTool),
		result: "found",
		done: true,
	};
	server.broadcast();
	// With no call running, the turn is thinking again.
	for (const page of [first, second]) {
		await expect(page.getByTestId("chat-typing")).toBeVisible();
	}
	server.turn.items.push({ tool: { id: "call_3", name: "file_read" } });
	server.broadcast();
	for (const page of [first, second]) {
		await expect(toolCalls(page)).toHaveCount(3);
		await expect(toolCalls(page).nth(1)).not.toHaveAttribute("data-pending");
		await expect(toolCalls(page).nth(2)).toContainText("file_read");
		await expect(toolCalls(page).nth(2)).toHaveAttribute(
			"data-pending",
			"true",
		);
	}

	server.finish();
	for (const page of [first, second]) {
		await expect(page.getByTestId("chat-typing")).toHaveCount(0);
		await expect(page.getByText("The build is green.")).toHaveCount(1);
		await expect(page.getByText("Looking at the logs")).toHaveCount(0);
		await expect(toolCalls(page)).toHaveCount(3);
		await expect(page.locator("[data-pending]")).toHaveCount(0);
	}
});
