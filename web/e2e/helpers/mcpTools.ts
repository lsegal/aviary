import type { Page, Route } from "@playwright/test";
import type { AviaryServer } from "./aviaryServer";

// MCP tool calls a page makes to a real server: waiting for one to answer,
// and answering one with a tool error so a spec can test how the page shows
// a refused action. Other calls still reach the server.

/** The name of the tool a request to /mcp calls, if it is a tools/call. */
function calledTool(body: string): { id: number; name?: string } | undefined {
	try {
		const call = JSON.parse(body) as {
			id: number;
			method?: string;
			params?: { name?: string };
		};
		if (call.method !== "tools/call") return undefined;
		return { id: call.id, name: call.params?.name };
	} catch {
		return undefined;
	}
}

/** Answers every call of tool with a tool error carrying message. */
export async function failTool(
	page: Page,
	aviary: AviaryServer,
	tool: string,
	message: string,
) {
	await page.route(`${aviary.url}/mcp`, async (route: Route) => {
		const call = calledTool(route.request().postData() ?? "");
		if (call?.name !== tool) return route.fallback();
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				jsonrpc: "2.0",
				id: call.id,
				result: { isError: true, content: [{ type: "text", text: message }] },
			}),
		});
	});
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
