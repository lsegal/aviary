import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { setup } from "./helpers/notificationServer";

declarePages(() => import("../views/SettingsView.vue"));

test("shot", async () => {
	await page.viewport(1100, 1400);
	setup();
	await renderApp("/system/notifications");
	const card = page.getByText("Events", { exact: true });
	await expect.element(card).toBeVisible();
	const el = card.element().parentElement as HTMLElement;
	el.setAttribute("data-testid", "events-card");
	await page
		.getByTestId("events-card")
		.screenshot({ path: `/tmp/shots1720/${import.meta.env.VITE_SHOT ?? "after"}.png` });
});
