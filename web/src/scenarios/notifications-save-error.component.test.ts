import { beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { route, unroute } from "../component-test/server";
import { setup } from "./helpers/notificationServer";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

// Its own file (#1636): useNotifications loads the saved settings once per
// page, and this test needs them to start as the defaults.

beforeEach(async () => {
	await page.viewport(1280, 900);
});

test("a change the server fails to save is put back and reported (#2909)", async () => {
	const { state } = setup();
	const failing = "/api/preferences/notifications";
	const refuse = async (r: Parameters<Parameters<typeof route>[1]>[0]) => {
		if (r.request().method() === "GET") return r.fallback();
		await r.fulfill({ status: 500, body: "disk full" });
	};
	route(failing, refuse);
	await renderApp("/system/notifications");
	const master = page.getByTestId("notifications-enabled");
	await expect.element(master).toHaveAttribute("aria-checked", "true");

	await master.click();
	await expect
		.element(page.getByTestId("notifications-save-error"))
		.toHaveTextContent(
			"Couldn't save notification settings; the change was undone.",
		);
	await expect.element(master).toHaveAttribute("aria-checked", "true");

	await page.getByTestId("notifications-reset").click();
	await expect
		.poll(() => page.getByTestId("notifications-save-error").elements().length)
		.toBe(2);

	// Once the server saves again, a change sticks.
	unroute(failing, refuse);
	await master.click();
	await expect.poll(() => state.puts.at(-1)?.enabled).toBe(false);
	await expect.element(master).toHaveAttribute("aria-checked", "false");
});
