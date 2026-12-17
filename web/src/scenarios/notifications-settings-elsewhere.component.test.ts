import { beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { setup } from "./helpers/notificationServer";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

// Its own file: useNotifications loads the saved settings once per page,
// and this test needs them to start as the defaults.

beforeEach(async () => {
	await page.viewport(1280, 900);
});

test("a change saved in another tab shows here and is kept by this page's next change (#2908)", async () => {
	const { state, broadcast } = setup();
	await renderApp("/system/notifications");
	const sound = page.getByTestId("notifications-sound");
	await expect.element(sound).toHaveAttribute("aria-checked", "false");

	// Another tab, device or tool turns sound on, and the server says so.
	state.prefs = { ...state.prefs, sound: { enabled: true } };
	await broadcast({ type: "notification_settings_changed" });
	await expect.element(sound).toHaveAttribute("aria-checked", "true");

	// This page's next change sends only what it changed.
	await page.getByTestId("notifications-quiet").click();
	await expect
		.poll(() => state.puts.at(-1))
		.toEqual({
			quietHours: { enabled: true },
		});
	expect(state.prefs.sound).toEqual({ enabled: true });
	await expect.element(sound).toHaveAttribute("aria-checked", "true");
	await expect
		.element(page.getByTestId("notifications-quiet"))
		.toHaveAttribute("aria-checked", "true");
});
