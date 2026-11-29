import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { goto, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { mockMCP, routeWebSocket } from "../component-test/server";
import { LiveTurnServer, toolRecord } from "./data/chat-live-turn";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/ChatView.vue"),
	() => import("../views/OverviewView.vue"),
);

/*
 * A chat's running turn lives on the server, so a client that opens or
 * returns to the chat mid-turn shows the same "…" indicator, tool calls and
 * partial text as the one that sent the message (#764). The two-client
 * scenario stays in web/e2e/chat-live-turn.spec.ts: it needs two apps live
 * at once.
 */

/** The mock server's state. */
class Server extends LiveTurnServer {
	attach() {
		routeWebSocket(/\/api\/ws/, (ws) => {
			this.sockets.push(ws);
		});
		mockMCP(this.tools());
	}
}

const toolCalls = () => page.getByTestId("chat-tool-call");
const count = (loc: { elements(): Element[] }) => loc.elements().length;

async function expectLiveTurn() {
	await expect.poll(() => count(toolCalls())).toBe(2);
	await expect.element(toolCalls().nth(0)).toMatchTextContent("exec");
	await expect.element(toolCalls().nth(0)).not.toHaveAttribute("data-pending");
	await expect.element(toolCalls().nth(1)).toMatchTextContent("web_search");
	await expect
		.element(toolCalls().nth(1))
		.toHaveAttribute("data-pending", "true");
	await expect.element(page.getByText("Looking at the logs")).toBeVisible();
	// The running call's chip is the turn's status; no typing bubble too.
	await expect.poll(() => count(page.getByTestId("chat-typing"))).toBe(0);
}

test("navigating away mid-turn and back restores the indicator and tool calls", async () => {
	const server = new Server();
	server.attach();
	await renderApp("/agents/assistant/chat");
	await expectLiveTurn();

	await goto("/system/overview");
	await expect.poll(() => count(page.getByTestId("chat-typing"))).toBe(0);
	await goto("/agents/assistant/chat");
	await expectLiveTurn();
});

test("a tab made visible again mid-turn shows the current turn", async () => {
	const server = new Server();
	const running = server.turn;
	server.turn = { ...running, processing: false, items: [] };
	server.attach();
	await renderApp("/agents/assistant/chat");
	await expect.element(page.getByText("Check the build")).toBeVisible();
	await expect.poll(() => count(page.getByTestId("chat-typing"))).toBe(0);

	// The turn started while the tab was hidden and its events were missed.
	server.turn = running;
	document.dispatchEvent(new Event("visibilitychange"));
	await expectLiveTurn();
});

test("restoring a turn already partly stored shows each tool call once", async () => {
	const server = new Server();
	server.messages.push(toolRecord("call_1", "exec", new Date().toISOString()));
	server.attach();
	await renderApp("/agents/assistant/chat");
	await expectLiveTurn();
});
