import { expect, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { chooseValue, expectValue } from "./helpers/select";

// Settings → Notifications against a real server (#2912): what the page
// saves at /api/preferences/notifications and what the server then does
// with notifications. The page has mocked tests in
// scenarios/notifications*.component.test.ts.

const PREFS = "/api/preferences/notifications";

interface Prefs {
	enabled: boolean;
	system: boolean;
	inApp: boolean;
	server: boolean;
	sound: { enabled: boolean; type: string; volume: number };
	quietHours: { enabled: boolean; start: string; end: string };
	repeats: {
		suppress: boolean;
		windowMinutes: number;
		streak: boolean;
		streakCount: number;
	};
	events: Record<
		string,
		{ enabled: boolean; delivery: string; sound?: string }
	>;
}

/** Calls the server's API with its token. */
async function api(
	aviary: AviaryServer,
	method: string,
	pathname: string,
	body?: string,
): Promise<{ status: number; text: string }> {
	const res = await fetch(`${aviary.url}${pathname}`, {
		method,
		headers: {
			Authorization: `Bearer ${aviary.token}`,
			"Content-Type": "application/json",
		},
		body,
	});
	return { status: res.status, text: await res.text() };
}

/** The notification settings the server holds. */
async function serverPrefs(aviary: AviaryServer): Promise<Prefs> {
	const res = await api(aviary, "GET", PREFS);
	expect(res.status).toBe(200);
	return JSON.parse(res.text) as Prefs;
}

async function putPrefs(aviary: AviaryServer, change: unknown) {
	const res = await api(aviary, "PUT", PREFS, JSON.stringify(change));
	expect(res.status, res.text).toBe(200);
}

/** The sidebar's bell (the mobile header has another). */
const bell = (page: Page) =>
	page.getByTestId("sidebar-footer-actions").getByTestId("notification-bell");

async function openNotifications(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/notifications`);
	await expect(page.getByTestId("settings-notifications")).toBeVisible();
	// The bell's history loads with the settings, from the same server.
	await expect(bell(page)).toBeVisible();
}

const toggle = (page: Page, id: string) => page.getByTestId(id);

async function expectOn(page: Page, id: string, on: boolean) {
	await expect(toggle(page, id)).toHaveAttribute("aria-checked", String(on));
}

/** The settings' local "HH:MM" a number of minutes from now. */
function clockFromNow(minutes: number): string {
	const t = new Date(Date.now() + minutes * 60_000);
	const pad = (n: number) => String(n).padStart(2, "0");
	return `${pad(t.getHours())}:${pad(t.getMinutes())}`;
}

test("two tabs each change a setting and the server keeps both (#2908)", async ({
	page,
	aviary,
}) => {
	const other = await page.context().newPage();
	await other.addInitScript(
		(value) => localStorage.setItem("aviary_token", value),
		aviary.token,
	);
	await openNotifications(page, aviary);
	await openNotifications(other, aviary);
	await expectOn(page, "notifications-sound", false);
	await expectOn(other, "notifications-quiet", false);

	await toggle(page, "notifications-sound").click();
	await expect
		.poll(async () => (await serverPrefs(aviary)).sound.enabled)
		.toBe(true);

	await toggle(other, "notifications-quiet").click();
	await expect
		.poll(async () => (await serverPrefs(aviary)).quietHours.enabled)
		.toBe(true);
	expect((await serverPrefs(aviary)).sound.enabled).toBe(true);

	for (const p of [page, other]) {
		await p.reload();
		await expectOn(p, "notifications-sound", true);
		await expectOn(p, "notifications-quiet", true);
	}
});

test("a save the server fails is reported and not shown as saved (#2909)", async ({
	page,
	aviary,
}) => {
	await openNotifications(page, aviary);
	await expectOn(page, "notifications-enabled", true);

	await page.route(`**${PREFS}`, (route) =>
		route.request().method() === "PUT"
			? route.fulfill({ status: 500, body: "disk full" })
			: route.fallback(),
	);
	await toggle(page, "notifications-enabled").click();
	await expect(page.getByTestId("notifications-save-error")).toContainText(
		"Couldn't save notification settings; the change was undone.",
	);
	await expectOn(page, "notifications-enabled", true);
	expect((await serverPrefs(aviary)).enabled).toBe(true);

	await page.unrouteAll();
	await page.reload();
	await expectOn(page, "notifications-enabled", true);
});

test("a change to every kind of setting survives a reload", async ({
	page,
	aviary,
}) => {
	await openNotifications(page, aviary);
	const custom = page.getByTestId("notification-event-custom");

	// Each save waits for the last, so the page never races itself.
	const saved = async (check: (p: Prefs) => unknown) =>
		expect.poll(async () => check(await serverPrefs(aviary))).toBe(true);

	await toggle(page, "notifications-in-app").click();
	await saved((p) => p.inApp === false);
	await toggle(page, "notifications-system").click();
	await saved((p) => p.system === false);
	await toggle(page, "notifications-server").click();
	await saved((p) => p.server === true);

	await toggle(page, "notifications-sound").click();
	await saved((p) => p.sound.enabled);
	await chooseValue(page.getByTestId("notifications-sound-type"), "bell");
	await saved((p) => p.sound.type === "bell");
	await page.getByTestId("notifications-volume").fill("25");
	await saved((p) => p.sound.volume === 25);

	await custom.getByTestId("notification-event-enabled").uncheck();
	await saved((p) => p.events.custom.enabled === false);
	await custom
		.getByTestId("notification-event-delivery")
		.locator('[data-value="big"]')
		.click();
	await saved((p) => p.events.custom.delivery === "big");
	await chooseValue(custom.getByTestId("notification-event-sound"), "pop");
	await saved((p) => p.events.custom.sound === "pop");

	await chooseValue(page.getByTestId("notifications-repeat-window"), "60");
	await saved((p) => p.repeats.windowMinutes === 60);
	await chooseValue(page.getByTestId("notifications-streak-count"), "10");
	await saved((p) => p.repeats.streakCount === 10);

	await toggle(page, "notifications-quiet").click();
	await saved((p) => p.quietHours.enabled);
	await page.getByTestId("notifications-quiet-start").fill("06:30");
	await saved((p) => p.quietHours.start === "06:30");
	await page.getByTestId("notifications-quiet-end").fill("08:15");
	await saved((p) => p.quietHours.end === "08:15");

	// Last, as it disables every other control.
	await toggle(page, "notifications-enabled").click();
	await saved((p) => p.enabled === false);

	const expected = {
		enabled: false,
		inApp: false,
		system: false,
		server: true,
		sound: { enabled: true, type: "bell", volume: 25 },
		quietHours: { enabled: true, start: "06:30", end: "08:15" },
		repeats: { windowMinutes: 60, streakCount: 10 },
		events: { custom: { enabled: false, delivery: "big", sound: "pop" } },
	};
	await page.reload();
	expect(await serverPrefs(aviary)).toMatchObject(expected);

	await expectOn(page, "notifications-enabled", false);
	await expectOn(page, "notifications-in-app", false);
	await expectOn(page, "notifications-system", false);
	await expectOn(page, "notifications-server", true);
	await expectOn(page, "notifications-sound", true);
	await expectValue(page.getByTestId("notifications-sound-type"), "bell");
	await expect(page.getByTestId("notifications-volume")).toHaveValue("25");
	await expect(
		custom.getByTestId("notification-event-enabled"),
	).not.toBeChecked();
	await expect(
		custom
			.getByTestId("notification-event-delivery")
			.locator('[data-value="big"]'),
	).toHaveAttribute("aria-checked", "true");
	await expectValue(custom.getByTestId("notification-event-sound"), "pop");
	await expectValue(page.getByTestId("notifications-repeat-window"), "60");
	await expectValue(page.getByTestId("notifications-streak-count"), "10");
	await expectOn(page, "notifications-quiet", true);
	await expect(page.getByTestId("notifications-quiet-start")).toHaveValue(
		"06:30",
	);
	await expect(page.getByTestId("notifications-quiet-end")).toHaveValue(
		"08:15",
	);
});

test("Reset to defaults restores the defaults on the server and the page", async ({
	page,
	aviary,
}) => {
	const defaults = await serverPrefs(aviary);
	await putPrefs(aviary, {
		enabled: false,
		sound: { enabled: true, type: "marimba", volume: 10 },
		quietHours: { enabled: true, start: "01:00", end: "02:00" },
		events: { custom: { enabled: false, delivery: "system" } },
	});
	await openNotifications(page, aviary);
	await expectOn(page, "notifications-enabled", false);
	await expectOn(page, "notifications-sound", true);

	await page.getByTestId("notifications-reset").click();
	await expect.poll(() => serverPrefs(aviary)).toEqual(defaults);
	await expectOn(page, "notifications-enabled", true);
	await expectOn(page, "notifications-sound", false);
	await expectOn(page, "notifications-quiet", false);
	await expect(
		page
			.getByTestId("notification-event-custom")
			.getByTestId("notification-event-enabled"),
	).toBeChecked();

	await page.reload();
	await expectOn(page, "notifications-enabled", true);
	await expectOn(page, "notifications-sound", false);
});

test("during quiet hours a notification reaches only the bell; the test notification still shows", async ({
	page,
	aviary,
}) => {
	// A window covering now, with its gap far enough ahead that the test
	// finishes before it. The server runs in this process's time zone.
	await putPrefs(aviary, {
		quietHours: {
			enabled: true,
			start: clockFromNow(-60),
			end: clockFromNow(60),
		},
	});
	await page.goto(`${aviary.url}/system/settings`);
	await expect(bell(page)).toBeVisible();

	const res = await api(
		aviary,
		"POST",
		"/api/notifications",
		JSON.stringify({ title: "Quiet e2e", body: "held back" }),
	);
	expect(res.status).toBe(200);
	expect(JSON.parse(res.text).notification).toMatchObject({
		title: "Quiet e2e",
		quiet: true,
	});

	// The bell hears of it over the same push a toast would come by.
	await expect(
		page
			.getByTestId("sidebar-footer-actions")
			.getByTestId("notification-unread"),
	).toHaveText("1");
	await bell(page).click();
	await expect(
		page.getByTestId("notification-item").filter({ hasText: "Quiet e2e" }),
	).toBeVisible();
	await page.keyboard.press("Escape");
	await expect(page.getByTestId("notification-toast")).toHaveCount(0);
	await expect(page.getByTestId("notification-banner")).toHaveCount(0);

	const test = await api(aviary, "POST", "/api/notifications/test");
	expect(test.status).toBe(200);
	expect(JSON.parse(test.text).notification.quiet ?? false).toBe(false);
	await expect(page.getByTestId("notification-toast")).toContainText(
		"Test notification",
	);
	await expect(
		page.getByTestId("notification-toast").filter({ hasText: "Quiet e2e" }),
	).toHaveCount(0);
});

test("PUT rejects a non-object body and merges a partial one (#2910)", async ({
	aviary,
}) => {
	const before = await serverPrefs(aviary);

	for (const body of ["null", "[1]", '"on"']) {
		const res = await api(aviary, "PUT", PREFS, body);
		expect(res.status, body).toBe(400);
	}
	expect(await serverPrefs(aviary)).toEqual(before);

	const empty = await api(aviary, "PUT", PREFS, "{}");
	expect(empty.status).toBe(200);
	expect(JSON.parse(empty.text)).toEqual(before);
	expect(await serverPrefs(aviary)).toEqual(before);

	await putPrefs(aviary, { sound: { enabled: true } });
	expect(await serverPrefs(aviary)).toEqual({
		...before,
		sound: { ...before.sound, enabled: true },
	});

	await putPrefs(aviary, { repeats: { windowMinutes: 15 } });
	expect(await serverPrefs(aviary)).toEqual({
		...before,
		sound: { ...before.sound, enabled: true },
		repeats: { ...before.repeats, windowMinutes: 15 },
	});
});
