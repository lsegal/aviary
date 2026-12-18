import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";

// Settings → Display against a real server (#2978): what the tab saves at
// /api/preferences/display and /api/preferences/navigation, what Reset to
// defaults leaves alone, and the Chat card's writes to aviary.yaml. The tab
// has mocked tests in scenarios/display-settings*.component.test.ts, and
// display-settings.spec.ts covers the pre-paint cache.

test.use({ viewport: { width: 1280, height: 900 } });

/** Calls the server's API with its token, returning the parsed JSON. */
async function api(
	aviary: AviaryServer,
	method: string,
	pathname: string,
	body?: unknown,
): Promise<unknown> {
	const res = await fetch(`${aviary.url}${pathname}`, {
		method,
		headers: {
			Authorization: `Bearer ${aviary.token}`,
			"Content-Type": "application/json",
		},
		body: body === undefined ? undefined : JSON.stringify(body),
	});
	const text = await res.text();
	expect(res.status, text).toBe(200);
	return JSON.parse(text);
}

const serverDisplay = (aviary: AviaryServer) =>
	api(aviary, "GET", "/api/preferences/display");

/** The navigation preferences' lists that hold any key. */
async function serverNavLists(aviary: AviaryServer): Promise<string[]> {
	const nav = (await api(aviary, "GET", "/api/preferences/navigation")) as {
		order?: Record<string, string[]>;
		hidden?: Record<string, string[]>;
	};
	return [
		...Object.entries(nav.order ?? {}),
		...Object.entries(nav.hidden ?? {}),
	]
		.filter(([, keys]) => keys.length > 0)
		.map(([list]) => list);
}

const aviaryYaml = (aviary: AviaryServer) =>
	readFile(path.join(aviary.dataDir, "aviary.yaml"), "utf8");

async function openDisplay(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/display`);
	await expect(page.getByTestId("settings-display")).toBeVisible();
	await expect(page.getByTestId("nav-edit-row").first()).toBeVisible();
}

function option(page: Page, group: string, value: string) {
	return page.getByTestId(group).locator(`[data-value="${value}"]`);
}

const html = (page: Page) => page.locator("html");

test.describe("Reset to defaults", () => {
	test.use({
		aviaryYaml: `chat:
  show_reply_quotes: false
  ack_emoji: "🎉"
`,
	});

	test("restores display and sidebar pages but keeps Chat settings and item order", async ({
		page,
		aviary,
	}) => {
		await api(aviary, "PUT", "/api/preferences/sidebar-order", {
			section: "chats:bot",
			order: ["b", "a"],
		});
		await openDisplay(page, aviary);
		const reset = page.getByTestId("display-reset");
		// A saved item order alone is not something Reset restores.
		await expect(reset).toBeDisabled();

		await option(page, "display-theme", "dark").click();
		await option(page, "display-text-size", "large").click();
		await page
			.getByTestId("nav-edit-row")
			.first()
			.getByTestId("nav-edit-visibility")
			.click();
		await page
			.getByTestId("nav-edit-row")
			.first()
			.getByTestId("nav-edit-down")
			.click();
		await expect
			.poll(() => serverDisplay(aviary))
			.toMatchObject({ theme: "dark", textSize: "large" });
		await expect.poll(() => serverNavLists(aviary)).not.toEqual([]);
		const yamlBefore = await aviaryYaml(aviary);

		await expect(reset).toBeEnabled();
		await reset.click();

		await expect.poll(() => serverDisplay(aviary)).toEqual({});
		await expect.poll(() => serverNavLists(aviary)).toEqual([]);
		await expect(reset).toBeDisabled();
		await expect(html(page)).toHaveAttribute("data-text-size", "default");
		expect(await aviaryYaml(aviary)).toBe(yamlBefore);
		expect(await api(aviary, "GET", "/api/preferences/sidebar-order")).toEqual({
			"chats:bot": ["b", "a"],
		});

		await page.reload();
		await expect(page.getByTestId("settings-display")).toBeVisible();
		await expect(option(page, "display-theme", "system")).toHaveAttribute(
			"aria-checked",
			"true",
		);
		await expect(page.getByTestId("chat-show-reply-quotes")).toHaveAttribute(
			"aria-checked",
			"false",
		);
		await expect(page.getByTestId("chat-ack-emoji")).toHaveValue("🎉");
	});
});

test("a Chat toggle and a concurrent aviary config change both persist", async ({
	page,
	aviary,
}) => {
	await openDisplay(page, aviary);
	const reactions = page.getByTestId("chat-show-reactions");
	await expect(reactions).toBeEnabled();
	const before = (await reactions.getAttribute("aria-checked")) === "true";

	// Another client changes aviary.yaml while the page holds its copy.
	await aviary.cli("config", "chat.show_reply_quotes", "false");
	await expect
		.poll(() => aviaryYaml(aviary))
		.toMatch(/show_reply_quotes: false/);

	await reactions.click();
	await expect(reactions).toHaveAttribute("aria-checked", String(!before));
	await expect
		.poll(() => aviaryYaml(aviary))
		.toMatch(new RegExp(`show_reactions: ${!before}`));
	expect(await aviaryYaml(aviary)).toMatch(/show_reply_quotes: false/);
});

test("the System theme follows the device's color scheme without a reload", async ({
	page,
	aviary,
}) => {
	await page.emulateMedia({ colorScheme: "light" });
	await openDisplay(page, aviary);
	await option(page, "display-theme", "dark").click();
	await expect(html(page)).toHaveAttribute("data-theme", "dark");
	await option(page, "display-theme", "system").click();
	await expect(html(page)).toHaveAttribute("data-theme", "light");
	await expect
		.poll(() => serverDisplay(aviary))
		.toMatchObject({ theme: "system" });

	await page.emulateMedia({ colorScheme: "dark" });
	await expect(html(page)).toHaveAttribute("data-theme", "dark");
	await page.emulateMedia({ colorScheme: "light" });
	await expect(html(page)).toHaveAttribute("data-theme", "light");
});

test("two pages each keep the other's change (#2974)", async ({
	page,
	aviary,
}) => {
	const other = await page.context().newPage();
	await openDisplay(page, aviary);
	await openDisplay(other, aviary);

	await option(page, "display-theme", "dark").click();
	await expect
		.poll(() => serverDisplay(aviary))
		.toMatchObject({ theme: "dark" });
	await option(other, "display-text-size", "large").click();

	await expect
		.poll(() => serverDisplay(aviary))
		.toMatchObject({ theme: "dark", textSize: "large" });
	for (const p of [page, other]) {
		await expect(html(p)).toHaveAttribute("data-theme", "dark");
		await expect(html(p)).toHaveAttribute("data-text-size", "large");
	}
});

test("a change made before the preferences load stays (#2975)", async ({
	page,
	aviary,
}) => {
	await api(aviary, "PUT", "/api/preferences/display", {
		textSize: "large",
	});
	// The initial load answers with the server's copy from before the change,
	// and arrives only after the change has been saved.
	let release = () => {};
	const held = new Promise<void>((resolve) => {
		release = resolve;
	});
	await page.route("**/api/preferences/display", async (route) => {
		if (route.request().method() !== "GET") return route.continue();
		const response = await route.fetch();
		await held;
		await route.fulfill({ response });
	});
	await openDisplay(page, aviary);

	await option(page, "display-theme", "dark").click();
	await expect
		.poll(() => serverDisplay(aviary))
		.toMatchObject({ theme: "dark", textSize: "large" });
	release();

	await expect(html(page)).toHaveAttribute("data-text-size", "large");
	await expect(html(page)).toHaveAttribute("data-theme", "dark");
	await expect(option(page, "display-theme", "dark")).toHaveAttribute(
		"aria-checked",
		"true",
	);
	expect(await serverDisplay(aviary)).toMatchObject({
		theme: "dark",
		textSize: "large",
	});
});

test.describe("failed sidebar saves (#2976)", () => {
	/** Makes the server's navigation endpoint fail method requests. */
	async function failNavigation(page: Page, method: string) {
		await page.route("**/api/preferences/navigation", (route) =>
			route.request().method() === method
				? route.fulfill({ status: 500, body: "{}" })
				: route.continue(),
		);
	}

	const firstRow = (page: Page) => page.getByTestId("nav-edit-row").first();

	test("hiding or moving a page is undone and reported", async ({
		page,
		aviary,
	}) => {
		await openDisplay(page, aviary);
		await failNavigation(page, "PUT");
		const label = (await firstRow(page).textContent()) ?? "";

		await firstRow(page).getByTestId("nav-edit-visibility").click();
		await expect(page.getByTestId("nav-save-error")).toBeVisible();
		await expect(firstRow(page)).not.toHaveAttribute("data-hidden");

		await page
			.getByTestId("nav-save-error")
			.getByRole("button", { name: "Dismiss" })
			.click();
		await firstRow(page).getByTestId("nav-edit-down").click();
		await expect(page.getByTestId("nav-save-error")).toBeVisible();
		await expect(firstRow(page)).toHaveText(label);
		expect(await serverNavLists(aviary)).toEqual([]);
	});

	test("a failed Reset to defaults puts the sidebar back", async ({
		page,
		aviary,
	}) => {
		await openDisplay(page, aviary);
		await firstRow(page).getByTestId("nav-edit-visibility").click();
		await expect.poll(() => serverNavLists(aviary)).not.toEqual([]);
		await expect(firstRow(page)).toHaveAttribute("data-hidden", "true");
		await failNavigation(page, "DELETE");

		await page.getByTestId("display-reset").click();
		await expect(page.getByTestId("nav-save-error")).toBeVisible();
		await expect(firstRow(page)).toHaveAttribute("data-hidden", "true");
		expect(await serverNavLists(aviary)).not.toEqual([]);
	});
});

test("the acknowledgement emoji keeps a whole ZWJ emoji and rejects text (#2977)", async ({
	page,
	aviary,
}) => {
	// Nineteen UTF-16 code units, but one emoji.
	const family = "👩🏻‍👩🏻‍👧🏻‍👦🏻";
	const savedEmoji = async () =>
		(await aviary.cli("config", "chat.ack_emoji")).trim();
	await openDisplay(page, aviary);
	const input = page.getByTestId("chat-ack-emoji");
	await expect(input).toBeEnabled();

	await input.fill(family);
	await input.press("Enter");
	await expect(input).toHaveValue(family);
	await expect.poll(savedEmoji).toBe(family);

	await input.fill("ok");
	await input.press("Enter");
	await expect(page.getByTestId("chat-settings-error")).toContainText(
		"must be a single emoji",
	);
	expect(await savedEmoji()).toBe(family);
});
