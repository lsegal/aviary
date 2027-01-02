import type { Page, Route } from "@playwright/test";
import type { AviaryServer } from "./aviaryServer";

// MCP tool calls a page makes to a real server: waiting for one to answer,
// answering one with a tool error so a spec can test how the page shows a
// refused action, and holding one so a spec can see the page while it runs.
// Other calls still reach the server.

/** The tool a request to /mcp calls, with its arguments, if it is a tools/call. */
export function calledTool(
	body: string,
):
	| { id: number; name?: string; arguments: Record<string, unknown> }
	| undefined {
	try {
		const call = JSON.parse(body) as {
			id: number;
			method?: string;
			params?: { name?: string; arguments?: Record<string, unknown> };
		};
		if (call.method !== "tools/call") return undefined;
		return {
			id: call.id,
			name: call.params?.name,
			arguments: call.params?.arguments ?? {},
		};
	} catch {
		return undefined;
	}
}

/** Answers route, a call with id, with text as the tool's result. */
function answer(route: Route, id: number, text: string, isError = false) {
	return route.fulfill({
		status: 200,
		contentType: "application/json",
		body: JSON.stringify({
			jsonrpc: "2.0",
			id,
			result: { isError, content: [{ type: "text", text }] },
		}),
	});
}

/**
 * Answers every call of tool with a tool error carrying message, or only
 * the next one with once. Returns a function that removes the route.
 */
export async function failTool(
	page: Page,
	aviary: AviaryServer,
	tool: string,
	message: string,
	{ once = false }: { once?: boolean } = {},
): Promise<() => Promise<void>> {
	const url = `${aviary.url}/mcp`;
	let done = false;
	const handler = async (route: Route) => {
		const call = calledTool(route.request().postData() ?? "");
		if (done || call?.name !== tool) return route.fallback();
		if (once) done = true;
		await answer(route, call.id, message, true);
	};
	await page.route(url, handler);
	return () => page.unroute(url, handler);
}

/** A call of a tool held by holdTool until the test lets it go. */
export interface HeldCall {
	arguments: Record<string, unknown>;
	/** Sends the call on to the server. */
	release(): Promise<void>;
	/** Answers the call with text, as a tool error with isError. */
	respond(result: { text: string; isError?: boolean }): Promise<void>;
}

/**
 * Holds every call of tool until the test releases or answers it, so a spec
 * can see the page while the call runs. Returns the held calls in order.
 */
export async function holdTool(
	page: Page,
	aviary: AviaryServer,
	tool: string,
): Promise<HeldCall[]> {
	const calls: HeldCall[] = [];
	await page.route(`${aviary.url}/mcp`, async (route: Route) => {
		const call = calledTool(route.request().postData() ?? "");
		if (call?.name !== tool) return route.fallback();
		await new Promise<void>((done) =>
			calls.push({
				arguments: call.arguments,
				release: async () => {
					await route.fallback();
					done();
				},
				respond: async ({ text, isError }) => {
					await answer(route, call.id, text, isError);
					done();
				},
			}),
		);
	});
	return calls;
}

/** Resolves with the next response to a call of tool. */
export function toolResponse(page: Page, aviary: AviaryServer, tool: string) {
	return page.waitForResponse(
		(res) =>
			res.url() === `${aviary.url}/mcp` &&
			calledTool(res.request().postData() ?? "")?.name === tool,
	);
}

/**
 * Resolves once a task page's dashboard has refreshed: a job_list, then a
 * task_list. Start waiting before the action that triggers the refresh.
 */
export function dashboardRefresh(page: Page, aviary: AviaryServer) {
	return toolResponse(page, aviary, "job_list").then(() =>
		toolResponse(page, aviary, "task_list"),
	);
}
