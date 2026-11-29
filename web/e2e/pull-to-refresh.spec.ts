import { type CDPSession, expect, type Page, test } from "@playwright/test";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";

// Pull-to-refresh for the installed mobile app (#1821).
test.use({
	viewport: { width: 390, height: 844 },
	hasTouch: true,
	isMobile: true,
});

const tools = Array.from({ length: 40 }, (_, i) => ({
	name: `tool_${String(i).padStart(2, "0")}`,
	description: `Tool number ${i}, listed so the catalog scrolls.`,
	inputSchema: { type: "object", properties: {} },
}));

let skillsCalls = 0;

test.beforeEach(async ({ page }) => {
	skillsCalls = 0;
	await setAuthToken(page);
	await mockMCP(page, {
		agent_list: [],
		job_list: [],
		config_validate: [],
		tool_list: tools,
		skills_list: () => {
			skillsCalls += 1;
			return [];
		},
	});
});

async function openCatalog(page: Page) {
	await page.goto("/system/tools");
	await expect(page.getByText("tool_00")).toBeVisible();
	await expect.poll(() => skillsCalls).toBe(1);
}

/** The catalog's scroll area, under the page header. */
const catalog = (page: Page) =>
	page.getByTestId("page-body").locator("> div.overflow-y-auto");

/** Drags one finger from (x, y) down by dy pixels, in steps. */
async function drag(
	cdp: CDPSession,
	x: number,
	y: number,
	dy: number,
	release = true,
) {
	await cdp.send("Input.dispatchTouchEvent", {
		type: "touchStart",
		touchPoints: [{ x, y }],
	});
	const steps = 12;
	for (let i = 1; i <= steps; i++)
		await cdp.send("Input.dispatchTouchEvent", {
			type: "touchMove",
			touchPoints: [{ x, y: y + (dy * i) / steps }],
		});
	if (release)
		await cdp.send("Input.dispatchTouchEvent", {
			type: "touchEnd",
			touchPoints: [],
		});
}

async function startPoint(page: Page) {
	const box = await catalog(page).boundingBox();
	if (!box) throw new Error("catalog has no box");
	return { x: box.x + box.width / 2, y: box.y + 40 };
}

test("a pull past the threshold at the top refetches the page", async ({
	page,
}) => {
	await openCatalog(page);
	const cdp = await page.context().newCDPSession(page);
	const { x, y } = await startPoint(page);
	await page.evaluate(() => {
		(window as unknown as { ptrMarker: number }).ptrMarker = 1;
	});

	await drag(cdp, x, y, 220, false);
	const indicator = page.getByTestId("pull-refresh-indicator");
	await expect(indicator).toHaveAttribute("data-state", "armed");
	await cdp.send("Input.dispatchTouchEvent", {
		type: "touchEnd",
		touchPoints: [],
	});

	await expect.poll(() => skillsCalls).toBe(2);
	await expect(indicator).toHaveCount(0);
	await expect(page.getByText("tool_00")).toBeVisible();
	// The page remounted in place; it did not reload.
	expect(
		await page.evaluate(
			() => (window as unknown as { ptrMarker?: number }).ptrMarker,
		),
	).toBe(1);
	// The document still never scrolls (#1656).
	expect(
		await page.evaluate(() => ({
			html: getComputedStyle(document.documentElement).overflow,
			body: getComputedStyle(document.body).overflow,
			scrollY: window.scrollY,
		})),
	).toEqual({ html: "hidden", body: "hidden", scrollY: 0 });
});

test("a short pull snaps back without refetching", async ({ page }) => {
	await openCatalog(page);
	const cdp = await page.context().newCDPSession(page);
	const { x, y } = await startPoint(page);

	await drag(cdp, x, y, 80, false);
	const indicator = page.getByTestId("pull-refresh-indicator");
	await expect(indicator).toHaveAttribute("data-state", "pulling");
	await cdp.send("Input.dispatchTouchEvent", {
		type: "touchEnd",
		touchPoints: [],
	});
	await expect(indicator).toHaveCount(0);
	await page.waitForTimeout(500);
	expect(skillsCalls).toBe(1);
});

test("a pull that starts mid-list only scrolls the list", async ({ page }) => {
	await openCatalog(page);
	const cdp = await page.context().newCDPSession(page);
	await catalog(page).evaluate((el) => {
		el.scrollTop = 600;
	});
	const { x, y } = await startPoint(page);

	await drag(cdp, x, y, 220, false);
	await expect(page.getByTestId("pull-refresh-indicator")).toHaveCount(0);
	await cdp.send("Input.dispatchTouchEvent", {
		type: "touchEnd",
		touchPoints: [],
	});
	await expect
		.poll(() => catalog(page).evaluate((el) => el.scrollTop))
		.toBeLessThan(600);
	await page.waitForTimeout(500);
	expect(skillsCalls).toBe(1);
});

test("a pull with a new build waiting reloads the app", async ({ page }) => {
	// A newer service worker is installed and waiting to take over.
	await page.addInitScript(() => {
		Object.defineProperty(navigator, "serviceWorker", {
			configurable: true,
			value: {
				getRegistration: async () => ({ waiting: {} }),
				register: async () => ({}),
				addEventListener: () => {},
			},
		});
	});
	await openCatalog(page);
	const cdp = await page.context().newCDPSession(page);
	const { x, y } = await startPoint(page);
	await page.evaluate(() => {
		(window as unknown as { ptrMarker: number }).ptrMarker = 1;
	});

	const reloaded = page.waitForEvent("load");
	await drag(cdp, x, y, 220);
	await reloaded;
	await expect(page.getByText("tool_00")).toBeVisible();
	expect(
		await page.evaluate(
			() => (window as unknown as { ptrMarker?: number }).ptrMarker,
		),
	).toBeUndefined();
});

test("a mouse drag never pulls on desktop", async ({ browser }) => {
	const ctx = await browser.newContext({
		baseURL: test.info().project.use.baseURL,
		ignoreHTTPSErrors: true,
		viewport: { width: 1280, height: 800 },
		hasTouch: false,
		isMobile: false,
	});
	const page = await ctx.newPage();
	await setAuthToken(page);
	await mockMCP(page, {
		agent_list: [],
		job_list: [],
		config_validate: [],
		tool_list: tools,
		skills_list: () => {
			skillsCalls += 1;
			return [];
		},
	});
	await openCatalog(page);
	const { x, y } = await startPoint(page);
	await page.mouse.move(x, y);
	await page.mouse.down();
	await page.mouse.move(x, y + 250, { steps: 10 });
	await expect(page.getByTestId("pull-refresh-indicator")).toHaveCount(0);
	await page.mouse.up();
	await page.waitForTimeout(500);
	expect(skillsCalls).toBe(1);
	await ctx.close();
});

test("a pull opens a new live connection", async ({ page }) => {
	let connections = 0;
	let open = 0;
	await page.routeWebSocket(/\/api\/ws/, (ws) => {
		connections += 1;
		open += 1;
		ws.onClose(() => {
			open -= 1;
		});
		ws.send(JSON.stringify({ type: "health", ok: true, version: "dev" }));
	});
	await openCatalog(page);
	await expect.poll(() => connections).toBe(1);
	const cdp = await page.context().newCDPSession(page);
	const { x, y } = await startPoint(page);

	await drag(cdp, x, y, 220);
	await expect.poll(() => skillsCalls).toBe(2);
	await expect.poll(() => connections).toBe(2);
	await expect.poll(() => open).toBe(1);
});

test("the gear menu's Reload app reloads the page", async ({ page }) => {
	await openCatalog(page);
	await page.evaluate(() => {
		(window as unknown as { ptrMarker: number }).ptrMarker = 1;
	});
	await page
		.getByTestId("mobile-header-status")
		.getByTestId("gear-menu-button")
		.click();
	const reloaded = page.waitForEvent("load");
	await page.getByTestId("gear-menu-reload").click();
	await reloaded;
	await expect(page.getByText("tool_00")).toBeVisible();
	expect(
		await page.evaluate(
			() => (window as unknown as { ptrMarker?: number }).ptrMarker,
		),
	).toBeUndefined();
});
