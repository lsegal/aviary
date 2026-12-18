import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import {
	mockMCP,
	route,
	routeWebSocket,
	type WebSocketRoute,
} from "../component-test/server";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

// Settings → Display (#2974). Its own file: the display preferences load
// the server's copy once per page (module state), and this test needs them
// to start as the defaults.

test("a display change saved in another tab shows here and is kept by this page's next change (#2974)", async () => {
	mockMCP({
		agent_list: [],
		job_list: [],
		config_validate: [],
		session_list: [],
		auth_list: [],
		config_get: {
			agents: [{ name: "assistant", model: "x/y", fallbacks: [] }],
		},
	});
	// The server merges each PUT into what it has, as the real one does.
	let saved: Record<string, string> = {};
	const puts: unknown[] = [];
	route("/api/preferences/display", async (r) => {
		if (r.request().method() === "PUT") {
			const change = r.request().postDataJSON();
			puts.push(change);
			saved = { ...saved, ...change };
		}
		await r.fulfill({ json: saved });
	});
	const sockets: WebSocketRoute[] = [];
	routeWebSocket(/\/api\/ws/, (ws) => {
		sockets.push(ws);
		ws.send(JSON.stringify({ type: "health", ok: true, version: "v1" }));
	});
	await renderApp("/system/display");
	const option = (group: string, value: string) =>
		page.getByTestId(group).locator(`[data-value="${value}"]`);
	await expect
		.element(option("display-theme", "system"))
		.toHaveAttribute("aria-checked", "true");

	// Another tab sets Dark, and the server says so.
	saved = { ...saved, theme: "dark" };
	await expect
		.poll(
			() =>
				page
					.locator('[data-testid="connection-status"][data-state="connected"]')
					.elements().length,
		)
		.toBeGreaterThan(0);
	for (const ws of sockets)
		ws.send(JSON.stringify({ type: "display_preferences_changed" }));
	await expect
		.element(option("display-theme", "dark"))
		.toHaveAttribute("aria-checked", "true");
	await expect
		.poll(() => document.documentElement.getAttribute("data-theme"))
		.toBe("dark");

	// This page's next change sends only what it changed, and Dark stays.
	await option("display-text-size", "large").click();
	await expect.poll(() => puts.at(-1)).toEqual({ textSize: "large" });
	expect(saved).toEqual({ theme: "dark", textSize: "large" });
	await expect
		.element(option("display-theme", "dark"))
		.toHaveAttribute("aria-checked", "true");
});
