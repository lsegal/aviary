import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";

// Settings → General's numeric fields against a real server (#2918): the
// value typed goes through the page's JSON, config_save's Go decode and
// validation, and back out to aviary.yaml, which a mocked config_save cannot
// show (#2913, #2915).

function yamlPath(aviary: AviaryServer) {
	return path.join(aviary.dataDir, "aviary.yaml");
}

function readYaml(aviary: AviaryServer) {
	return readFile(yamlPath(aviary), "utf8");
}

/** The lines of a top-level YAML block such as `scheduler:`, or "" if absent. */
function block(yaml: string, name: string): string {
	const match = new RegExp(`^${name}:\\n((?:[ \\t]+.*\\n?)*)`, "m").exec(yaml);
	return match ? match[1] : "";
}

/** A scalar key's raw value inside a top-level block, or undefined. */
function value(yaml: string, name: string, key: string): string | undefined {
	const match = new RegExp(`^[ \\t]+${key}:[ \\t]*(.*)$`, "m").exec(
		block(yaml, name),
	);
	return match ? match[1].trim() : undefined;
}

async function openGeneral(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/settings`);
	await expect(concurrency(page)).toBeVisible();
}

const concurrency = (page: Page) => page.getByPlaceholder("auto or number");
const cdpPort = (page: Page) => page.getByPlaceholder("9222", { exact: true });
const serverPort = (page: Page) =>
	page.getByTestId("settings-server").getByPlaceholder("16677");
const headless = (page: Page) =>
	page.getByRole("checkbox", { name: /Run headless/ });

async function save(page: Page) {
	await page.getByRole("button", { name: "Save Changes" }).click();
}

async function saveSucceeds(page: Page) {
	const saved = page.waitForResponse(
		(res) =>
			res.url().endsWith("/mcp") &&
			(res.request().postData() ?? "").includes('"config_save"'),
	);
	await save(page);
	const body = await (await saved).text();
	expect(body).toContain("config saved");
}

/** Expects input's inline error, and the input marked invalid. */
async function expectFieldError(page: Page, input: Locator, testId: string) {
	await expect(page.getByTestId(testId)).toBeVisible();
	await expect(input).toHaveAttribute("aria-invalid", "true");
}

test.describe("scheduler concurrency", () => {
	test.use({ aviaryYaml: "scheduler:\n  concurrency: 3\n" });

	test("a seeded numeric concurrency survives saving another setting", async ({
		page,
		aviary,
	}) => {
		await openGeneral(page, aviary);
		await expect(concurrency(page)).toHaveValue("3");

		await headless(page).check();
		await saveSucceeds(page);

		const yaml = await readYaml(aviary);
		expect(value(yaml, "scheduler", "concurrency")).toBe("3");
		expect(value(yaml, "browser", "headless")).toBe("true");

		await page.reload();
		await expect(concurrency(page)).toHaveValue("3");
		await expect(headless(page)).toBeChecked();
	});

	test("a typed number is saved as an integer and reloads", async ({
		page,
		aviary,
	}) => {
		await openGeneral(page, aviary);
		await concurrency(page).fill("4");
		await saveSucceeds(page);

		expect(value(await readYaml(aviary), "scheduler", "concurrency")).toBe("4");
		await expect(concurrency(page)).toHaveValue("4");
		await page.reload();
		await expect(concurrency(page)).toHaveValue("4");
	});

	for (const typed of ["auto", ""]) {
		test(`${typed ? `"${typed}"` : "a cleared field"} removes the key`, async ({
			page,
			aviary,
		}) => {
			await openGeneral(page, aviary);
			await concurrency(page).fill(typed);
			await saveSucceeds(page);

			expect(
				value(await readYaml(aviary), "scheduler", "concurrency"),
			).toBeUndefined();
			await page.reload();
			await expect(concurrency(page)).toHaveValue(/^(auto)?$/);
		});
	}

	for (const typed of ["abc", "0", "5x"]) {
		test(`"${typed}" shows an error and leaves aviary.yaml unchanged`, async ({
			page,
			aviary,
		}) => {
			await openGeneral(page, aviary);
			const before = await readYaml(aviary);
			await concurrency(page).fill(typed);
			await save(page);

			await expectFieldError(page, concurrency(page), "concurrency-error");
			expect(await readYaml(aviary)).toBe(before);
		});
	}
});

test.describe("browser CDP port", () => {
	test.use({ aviaryYaml: "browser:\n  cdp_port: 9333\n" });

	test("an out-of-range port shows an error and keeps the saved port", async ({
		page,
		aviary,
	}) => {
		await openGeneral(page, aviary);
		await expect(cdpPort(page)).toHaveValue("9333");
		await cdpPort(page).fill("70000");
		await save(page);

		await expectFieldError(page, cdpPort(page), "cdp-port-error");
		expect(value(await readYaml(aviary), "browser", "cdp_port")).toBe("9333");
	});

	test("a valid port saves and reloads", async ({ page, aviary }) => {
		await openGeneral(page, aviary);
		await cdpPort(page).fill("9444");
		await saveSucceeds(page);

		expect(value(await readYaml(aviary), "browser", "cdp_port")).toBe("9444");
		await page.reload();
		await expect(cdpPort(page)).toHaveValue("9444");
	});
});

test("an out-of-range server port shows an error and does not drop the port", async ({
	page,
	aviary,
}) => {
	const port = new URL(aviary.url).port;
	// A config_save without the port would move this server to the default
	// port, so it never reaches the server; one that keeps the typed port is
	// let through for the server's own validation to reject.
	const dropped: unknown[] = [];
	await page.route(`${aviary.url}/mcp`, async (route) => {
		const body = route.request().postData() ?? "";
		if (!body.includes('"config_save"')) return route.continue();
		const call = JSON.parse(body) as {
			params: { arguments: { config: string } };
		};
		const sent = JSON.parse(call.params.arguments.config) as {
			server?: { port?: number };
		};
		if (!sent.server?.port) {
			dropped.push(sent.server?.port);
			return route.abort();
		}
		return route.continue();
	});

	await openGeneral(page, aviary);
	await expect(serverPort(page)).toHaveValue(port);
	const before = await readYaml(aviary);
	await serverPort(page).fill("99999");
	await save(page);

	await expectFieldError(page, serverPort(page), "server-port-error");
	expect(dropped).toEqual([]);
	expect(await readYaml(aviary)).toBe(before);
	expect(value(before, "server", "port")).toBe(port);
});
