import { expect, type Page } from "@playwright/test";
import {
	type AviaryServer,
	enter,
	readAviaryYaml,
	saveSettles,
	saveSucceeds,
	test,
} from "./helpers/aviaryServer";
import { projects, settings } from "./helpers/config";
import { MCPClient } from "./helpers/mcpClient";

// Code Loop Settings' per-project cards against a real server (#3575): each
// case clicks Save Changes and reads aviary.yaml, which a mocked config_save
// cannot show. bot owns acme/one and acme/two; gh is kept off PATH, so the
// Code Loop engine stays off and nothing calls GitHub.

test.use({
	aviaryPathOnly: true,
	aviaryYaml: `    projects:
      - target: acme/one
      - target: acme/two
projects:
  concurrency: 4
`,
});

/** bot's projects as the server loads them from aviary.yaml, by target. */
const botProjects = (aviary: AviaryServer) =>
	projects(new MCPClient(aviary), "bot");

/** projects.concurrency as the server loads it from aviary.yaml. */
const sharedConcurrency = async (aviary: AviaryServer) =>
	(await settings(new MCPClient(aviary))).projects?.concurrency;

async function open(page: Page, aviary: AviaryServer, query: string) {
	await page.goto(`${aviary.url}/projects/settings?agent=bot&${query}`);
	await expect(page.getByTestId("agent-projects")).toBeVisible();
}

const listed = (page: Page) =>
	page
		.getByTestId("agent-project")
		.evaluateAll((els) => els.map((el) => el.getAttribute("data-target")));
const preview = (page: Page) => page.getByTestId("agent-project-yaml");
const concurrencyCard = (page: Page) =>
	page.getByTestId("agent-project-concurrency");
const limit = (page: Page) =>
	page.locator('[data-field="project_concurrency"]');
const reserve = (page: Page) => page.locator('[data-field="project_reserve"]');
const ttlCard = (page: Page) => page.getByTestId("agent-project-finished-ttl");
const shared = (page: Page) =>
	page.getByTestId("project-settings").locator('[data-field="concurrency"]');

test.describe("?add= handoff", () => {
	for (const target of [
		"not a valid target!!",
		"https://github.com/acme/one",
		"ACME/ONE/",
	]) {
		test(`"${target}" is not added or saved`, async ({ page, aviary }) => {
			await open(page, aviary, `add=${encodeURIComponent(target)}`);
			await expect(page.locator('[data-field="new_project"]')).toHaveValue(
				target,
			);
			await expect(page.getByTestId("new-project-check")).not.toHaveText(
				/Checking…|Ready to go\./,
			);
			expect(await listed(page)).toEqual(["acme/one", "acme/two"]);

			// Nothing was added, so Save Changes has nothing to write.
			const before = await readAviaryYaml(aviary);
			await page.getByRole("button", { name: "Save Changes" }).click();
			await expect(
				page.getByText("Settings already up to date."),
			).toBeVisible();
			expect(await readAviaryYaml(aviary)).toBe(before);
			expect(Object.keys(await botProjects(aviary))).toEqual([
				"acme/one",
				"acme/two",
			]);
		});
	}
});

test.describe("Reserved slots and Max running jobs", () => {
	test("a limit below the reserve is refused inline", async ({
		page,
		aviary,
	}) => {
		await open(page, aviary, "project=acme/one");
		await enter(reserve(page), "3");
		await expect(page.getByTestId("project-reserve-error")).toHaveCount(0);
		await enter(limit(page), "2");
		await expect(page.getByTestId("project-concurrency-error")).toContainText(
			"at least this project's Reserved slots (3)",
		);
		await expect(preview(page)).toContainText("reserve: 3");
		await expect(preview(page)).not.toContainText("concurrency: 2");

		await saveSucceeds(page, "Saved settings for acme/one");
		const one = (await botProjects(aviary))["acme/one"];
		expect(one.reserve).toBe(3);
		expect(one.concurrency).toBeUndefined();
	});

	test("a reserve above the limit is refused inline", async ({
		page,
		aviary,
	}) => {
		await open(page, aviary, "project=acme/one");
		await enter(limit(page), "2");
		await expect(page.getByTestId("project-concurrency-error")).toHaveCount(0);
		await enter(reserve(page), "3");
		await expect(page.getByTestId("project-reserve-error")).toContainText(
			"at most this project's Max running jobs (2)",
		);
		await expect(preview(page)).toContainText("concurrency: 2");
		await expect(preview(page)).not.toContainText("reserve: 3");

		await saveSucceeds(page, "Saved settings for acme/one");
		const one = (await botProjects(aviary))["acme/one"];
		expect(one.concurrency).toBe(2);
		expect(one.reserve).toBeUndefined();
	});
});

test.describe("Finished jobs TTL", () => {
	test("14d saves as an override", async ({ page, aviary }) => {
		await open(page, aviary, "project=acme/two");
		await enter(ttlCard(page).locator('[data-field="finished_ttl"]'), "14d");
		await expect(page.getByTestId("project-finished-ttl-source")).toContainText(
			"Overridden",
		);
		await saveSucceeds(page, "Saved finished jobs for acme/two");

		const two = (await botProjects(aviary))["acme/two"];
		expect(two.finished_ttl).toBe("14d");
		await page.reload();
		await expect(page.getByTestId("project-finished-ttl-source")).toContainText(
			"Overridden for this project: 14d",
		);
	});

	test("213504d is rejected and not saved", async ({ page, aviary }) => {
		await open(page, aviary, "project=acme/two");
		const before = await readAviaryYaml(aviary);
		await enter(
			ttlCard(page).locator('[data-field="finished_ttl"]'),
			"213504d",
		);
		expect(await saveSettles(page)).toBe("refused");
		await expect(
			page.getByText(/finished_ttl 213504d is too long/),
		).toBeVisible();
		expect(await readAviaryYaml(aviary)).toBe(before);
	});
});

test("deleting a project keeps unsaved edits for a later save", async ({
	page,
	aviary,
}) => {
	await open(page, aviary, "project=acme/two");
	await enter(reserve(page), "2");
	await enter(shared(page), "6");
	await expect(preview(page)).toContainText("reserve: 2");

	await concurrencyCard(page).scrollIntoViewIfNeeded();
	await page.getByRole("button", { name: "Delete acme/one" }).click();
	await page.getByRole("button", { name: "Delete project" }).click();
	await expect(
		page
			.getByTestId("agent-project")
			.and(page.locator('[data-target="acme/one"]')),
	).toHaveCount(0);

	// The delete rewrote aviary.yaml without acme/one and without the edits.
	await expect
		.poll(async () => Object.keys(await botProjects(aviary)))
		.toEqual(["acme/two"]);
	expect((await botProjects(aviary))["acme/two"].reserve).toBeUndefined();
	expect(await sharedConcurrency(aviary)).toBe(4);

	// The edits are still in the form, and Save Changes writes them.
	await expect(reserve(page)).toHaveValue("2");
	await expect(shared(page)).toHaveValue("6");
	await saveSucceeds(page, "Settings saved, with settings for acme/two");
	const saved = await botProjects(aviary);
	expect(Object.keys(saved)).toEqual(["acme/two"]);
	expect(saved["acme/two"].reserve).toBe(2);
	expect(await sharedConcurrency(aviary)).toBe(6);
});
