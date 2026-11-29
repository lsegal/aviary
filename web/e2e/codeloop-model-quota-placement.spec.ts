import { expect, type Page, test } from "@playwright/test";
import {
	boardTools,
	HEALTHY,
	QUOTA,
} from "../src/scenarios/data/codeloop-model-quota-placement";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";

// The Code Loop board's agent models and quota show only in the ⓘ Board
// details popover, or in "…" when the details moved there, never inline on
// the board (#1580, #1714).
// Fixtures follow the payloads of project_status and project_job_list.
// The width sweeps are in
// web/src/scenarios/codeloop-model-quota-placement.component.test.ts (#1636);
// the browser font size cases stay here because they set the browser's
// default font size through CDP, which a component test cannot reach.

async function setup(page: Page) {
	await setAuthToken(page);
	await mockMCP(page, boardTools(HEALTHY));
}

// Where the models and quota are actually visible, opening the details
// popover and "…" to look inside them.
async function placesShowingQuota(page: Page) {
	const places: string[] = [];
	if (await page.getByTestId("board-body").getByText(QUOTA).isVisible())
		places.push("inline");

	const info = page.getByTestId("board-info");
	if (await info.isVisible()) {
		await info.click();
		const details = page.getByRole("dialog", { name: "Board details" });
		await expect(details).toBeVisible();
		if (await details.getByText(QUOTA).isVisible()) places.push("popover");
		await page.keyboard.press("Escape");
		await expect(details).toBeHidden();
	}

	await page.getByTestId("board-more-menu").click();
	const menu = page.getByTestId("board-more-items");
	await expect(menu).toBeVisible();
	if (await menu.getByText(QUOTA).isVisible()) places.push("menu");
	await page.keyboard.press("Escape");
	await expect(menu).toBeHidden();
	return places;
}

// With a larger or smaller browser font size the models and quota still show
// only in the details.
for (const fontSize of [12, 20]) {
	test(`with a ${fontSize}px browser font the models and quota show only in the details (#1582, #1714)`, async ({
		page,
		browserName,
	}) => {
		test.skip(browserName !== "chromium", "font sizes are set through CDP");
		const cdp = await page.context().newCDPSession(page);
		await cdp.send("Page.setFontSizes", {
			fontSizes: { standard: fontSize },
		});
		await setup(page);
		const breakpoint = 40 * fontSize;
		for (const width of [breakpoint - 1, breakpoint, 639, 640, 1024]) {
			await page.setViewportSize({ width, height: 900 });
			await page.goto("/agents/coder/projects/lsegal%2Faviary");
			await expect(page.getByTestId("stats-toggle")).toBeVisible();
			const places = await placesShowingQuota(page);
			expect(places, `${width}px`).toHaveLength(1);
			expect(places[0], `${width}px`).not.toBe("inline");
		}
	});
}
