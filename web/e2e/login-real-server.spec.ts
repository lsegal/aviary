import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import { test as serverTest } from "./helpers/aviaryServer";

// The Login page and Logout against a real server with token auth on
// (#3474). The aviary fixture signs its own page in, so every test here
// opens a fresh, signed-out browser context instead.

const test = serverTest.extend<{ signedOut: Page }>({
	signedOut: async ({ browser, aviary }, use) => {
		const context = await browser.newContext({ baseURL: aviary.url });
		try {
			await use(await context.newPage());
		} finally {
			await context.close();
		}
	},
});

async function submitToken(page: Page, token: string) {
	await page.getByLabel("Token").fill(token);
	await page.getByRole("button", { name: "Log in", exact: true }).click();
}

async function sessionCookie(page: Page) {
	const cookies = await page.context().cookies();
	return cookies.find((c) => c.name === "aviary_session");
}

const pathOf = (page: Page) => new URL(page.url()).pathname;

test("a wrong token is refused and a padded token signs in", async ({
	signedOut: page,
	aviary,
}) => {
	await page.goto("/login");

	await submitToken(page, "aviary_not-the-token");
	await expect(
		page.getByText("Invalid token. Please try again."),
	).toBeVisible();
	await expect(page).toHaveURL(/\/login$/);

	await submitToken(page, `   ${aviary.token}  `);
	await expect(page).not.toHaveURL(/\/login/);
	expect(pathOf(page)).toMatch(/^\/agents/);
	expect(await page.evaluate(() => localStorage.getItem("aviary_token"))).toBe(
		aviary.token,
	);
});

test("Logout ends the browser's session on the server (#3471)", async ({
	signedOut: page,
	aviary,
}) => {
	await page.goto("/login");
	await submitToken(page, aviary.token);
	await expect(page).not.toHaveURL(/\/login/);
	expect(await sessionCookie(page)).toBeDefined();
	// The cookie alone authenticates the context's requests.
	expect(
		(await page.request.get(`${aviary.url}/api/logs/history`)).status(),
	).toBe(200);

	await page
		.getByTestId("sidebar-footer")
		.getByTestId("gear-menu-button")
		.click();
	await page
		.getByTestId("gear-menu")
		.getByRole("menuitem", { name: "Logout", exact: true })
		.click();
	await expect(page).toHaveURL(/\/login/);

	await expect.poll(() => sessionCookie(page)).toBeUndefined();
	expect(
		(await page.request.post(`${aviary.url}/mcp`, { data: {} })).status(),
	).toBe(401);
	expect(
		(await page.request.get(`${aviary.url}/api/logs/history`)).status(),
	).toBe(401);
});

test("a failed login request says why and re-enables the button (#3472)", async ({
	signedOut: page,
	aviary,
}) => {
	await page.goto("/login");
	const button = page.getByRole("button", { name: "Log in", exact: true });

	await page.route("**/api/login", (route) => route.abort());
	await submitToken(page, aviary.token);
	await expect(
		page.getByText("Can't reach the server. Try again."),
	).toBeVisible();
	await expect(button).toBeEnabled();

	await page.unroute("**/api/login");
	await page.route("**/api/login", (route) =>
		route.fulfill({ status: 502, body: "Bad Gateway" }),
	);
	await submitToken(page, aviary.token);
	await expect(
		page.getByText("The server returned an error. Try again."),
	).toBeVisible();
	await expect(page.getByText(/Invalid token/)).toHaveCount(0);
	await expect(button).toBeEnabled();
	await expect(page).toHaveURL(/\/login/);
});

test("signing in returns to the requested page (#3473)", async ({
	signedOut: page,
	aviary,
}) => {
	await page.goto("/system/logs?x=1");
	await expect(page).toHaveURL(/\/login\?redirect=/);

	await submitToken(page, aviary.token);
	await expect(page).toHaveURL(`${aviary.url}/system/logs?x=1`);

	// Signed in, the login page sends the user back into the app.
	await page.goto("/login");
	await expect(page).not.toHaveURL(/\/login/);
	await expect(page.getByLabel("Token")).toHaveCount(0);
});

test("a login redirect to another site is ignored (#3473)", async ({
	signedOut: page,
	aviary,
}) => {
	await page.goto("/login?redirect=//evil.example");
	await submitToken(page, aviary.token);
	await expect(page).not.toHaveURL(/\/login/);
	expect(new URL(page.url()).origin).toBe(aviary.url);
	expect(pathOf(page)).toMatch(/^\/agents/);
});

test("a rotated token sends the browser back to sign in", async ({
	signedOut: page,
	aviary,
}) => {
	await page.goto("/login");
	await submitToken(page, aviary.token);
	await expect(page).not.toHaveURL(/\/login/);

	await aviary.cli("token", "--new");
	const fresh = (
		await readFile(path.join(aviary.dataDir, "token"), "utf8")
	).trim();
	expect(fresh).not.toBe(aviary.token);

	await page.goto("/system/overview");
	await expect(page).toHaveURL(/\/login/);
	expect(
		await page.evaluate(() => localStorage.getItem("aviary_token")),
	).toBeNull();

	await submitToken(page, fresh);
	await expect(page).not.toHaveURL(/\/login/);
	expect(await page.evaluate(() => localStorage.getItem("aviary_token"))).toBe(
		fresh,
	);
});
