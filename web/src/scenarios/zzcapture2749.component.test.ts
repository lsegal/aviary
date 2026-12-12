import { beforeEach, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { mockMCP, route } from "../component-test/server";

declarePages(() => import("../views/DaemonsView.vue"));
beforeEach(() => {
	mockMCP({ agent_list: [], job_list: [], config_validate: [] });
});

test("capture", async () => {
	await page.viewport(1100, 620);
	const now = new Date().toISOString();
	route("/api/daemons", (r) =>
		r.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify([
				{ name: "aviary", type: "server", pid: 123, addr: ":16677", started: now, uptime: "10m", cpu_percent: 1.2, rss_bytes: 80 * 1024 * 1024, status: "running", managed: false },
				{ name: "bot/signal/0", type: "signal", started: now, uptime: "42s", cpu_percent: -1, rss_bytes: 0, status: "error", error: "signal-cli exited (exit status 1): fatal: account not registered (retrying in 20s)", managed: true },
				{ name: "other/signal/0", type: "signal", started: now, uptime: "2s", cpu_percent: -1, rss_bytes: 0, status: "starting", managed: true },
			]),
		}),
	);
	await renderApp("/system/daemons");
	await new Promise((r) => setTimeout(r, 1500));
	await page.screenshot({ path: "/tmp/daemons2749.png" });
});
