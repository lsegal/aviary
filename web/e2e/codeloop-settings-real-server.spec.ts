import { expect, type Page } from "@playwright/test";
import {
	type AviaryServer,
	readAviaryYaml,
	saveSettles,
	saveSucceeds,
	test,
} from "./helpers/aviaryServer";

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

/** bot's project entries in aviary.yaml, one string per `- target:` item. */
function projectEntries(yaml: string): Record<string, string> {
	const agents = /^agents:\n((?:[ \t]+.*\n?)*)/m.exec(yaml)?.[1] ?? "";
	const list = /^ {4}projects:\n((?: {6}.*\n?)*)/m.exec(agents)?.[1] ?? "";
	const entries: Record<string, string> = {};
	for (const item of list.split(/^ {6}- /m).slice(1)) {
		const target = /target:\s*(\S+)/.exec(item)?.[1];
		if (target) entries[target] = item;
	}
	return entries;
}

/** A key's value inside a project entry, or undefined. */
function entryValue(entry: string | undefined, key: string) {
	return new RegExp(`^\\s*${key}:\\s*(.*)$`, "m").exec(entry ?? "")?.[1].trim();
}

/** projects.concurrency in aviary.yaml, or undefined. */
function sharedConcurrency(yaml: string) {
	const block = /^projects:\n((?:[ \t]+.*\n?)*)/m.exec(yaml)?.[1] ?? "";
	return /^ {2}concurrency:\s*(\d+)/m.exec(block)?.[1];
}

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

/** Types value into a number or text field and commits it with Tab. */
async function enter(field: ReturnType<Page["locator"]>, value: string) {
	await field.fill(value);
	await field.press("Tab");
}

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
			const after = await readAviaryYaml(aviary);
			expect(after).toBe(before);
			expect(Object.keys(projectEntries(after))).toEqual([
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
		const one = projectEntries(await readAviaryYaml(aviary))["acme/one"];
		expect(entryValue(one, "reserve")).toBe("3");
		expect(entryValue(one, "concurrency")).toBeUndefined();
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
		const one = projectEntries(await readAviaryYaml(aviary))["acme/one"];
		expect(entryValue(one, "concurrency")).toBe("2");
		expect(entryValue(one, "reserve")).toBeUndefined();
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

		const two = projectEntries(await readAviaryYaml(aviary))["acme/two"];
		expect(entryValue(two, "finished_ttl")).toBe("14d");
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
		.poll(async () => Object.keys(projectEntries(await readAviaryYaml(aviary))))
		.toEqual(["acme/two"]);
	let yaml = await readAviaryYaml(aviary);
	expect(
		entryValue(projectEntries(yaml)["acme/two"], "reserve"),
	).toBeUndefined();
	expect(sharedConcurrency(yaml)).toBe("4");

	// The edits are still in the form, and Save Changes writes them.
	await expect(reserve(page)).toHaveValue("2");
	await expect(shared(page)).toHaveValue("6");
	await saveSucceeds(page, "Settings saved, with settings for acme/two");
	yaml = await readAviaryYaml(aviary);
	expect(Object.keys(projectEntries(yaml))).toEqual(["acme/two"]);
	expect(entryValue(projectEntries(yaml)["acme/two"], "reserve")).toBe("2");
	expect(sharedConcurrency(yaml)).toBe("6");
});
