import { mkdir, readFile, writeFile } from "node:fs/promises";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test as serverTest } from "./helpers/aviaryServer";

// System → Models against a real server: the embedded catalog plus the models
// of a fake opencode CLI (fixtures/opencode) on PATH, which the server probes
// through provider_cli_list. SystemModelsView.test.ts covers the page with
// mocked data.
//
// Tests marked test.fail reproduce open bugs, so they fail on purpose until
// the fix lands. The fix's PR removes the marker.

/** What the fake opencode's `models` prints unless the spec changes it. */
const CLI_MODELS = [
	"fakeco/alpha-large",
	"fakeco/beta-mini",
	"zeta/gamma-fast",
];
/** The ids the page shows for CLI_MODELS. */
const cliIds = (models: string[]) => models.map((m) => `opencode/${m}`);

/** The models a stub Ollama endpoint reports. */
const OLLAMA_MODELS = ["llama3:latest", "qwen3:8b"];

/**
 * A stub Ollama endpoint. models_list reads its OpenAI-compatible /v1/models;
 * it answers Ollama's native /api/tags too.
 */
async function startOllama(): Promise<Server> {
	const server = createServer((req, res) => {
		const url = req.url ?? "";
		let body: unknown;
		if (url.startsWith("/v1/models"))
			body = {
				object: "list",
				data: OLLAMA_MODELS.map((id) => ({ id, object: "model" })),
			};
		else if (url.startsWith("/api/tags"))
			body = { models: OLLAMA_MODELS.map((name) => ({ name })) };
		if (!body) {
			res.statusCode = 404;
			res.end();
			return;
		}
		res.setHeader("Content-Type", "application/json");
		res.end(JSON.stringify(body));
	});
	await new Promise<void>((resolve) =>
		server.listen(0, "127.0.0.1", () => resolve()),
	);
	return server;
}

const test = serverTest.extend<{ ollama: string }>({
	aviaryPath: [path.resolve("web/e2e/fixtures/opencode")],
	// Only the fake CLI: installed ones would change the counts.
	aviaryPathOnly: true,
	// biome-ignore lint/correctness/noEmptyPattern: Playwright needs the destructuring.
	ollama: async ({}, use) => {
		const server = await startOllama();
		const { port } = server.address() as AddressInfo;
		await use(`http://127.0.0.1:${port}`);
		await new Promise((resolve) => server.close(resolve));
	},
	aviaryYaml: async ({ ollama }, use) => {
		await use(`models:
  providers:
    ollama:
      base_uri: ${ollama}
`);
	},
});

/** The catalog the web UI embeds, as the page lists it. */
async function catalogIds(): Promise<string[]> {
	const catalog = JSON.parse(
		await readFile(path.resolve("internal/models/catalog.json"), "utf8"),
	) as Array<{ id: string }>;
	return catalog.map((entry) => entry.id);
}

/** Sets what the fake opencode reports from now on. */
async function setCLI(
	aviary: AviaryServer,
	{ version, models }: { version: string; models: string[] },
) {
	const dir = path.join(aviary.home, "fake-opencode");
	await mkdir(dir, { recursive: true });
	await writeFile(path.join(dir, "version"), `${version}\n`);
	await writeFile(path.join(dir, "models"), `${models.join("\n")}\n`);
}

const cards = (page: Page) => page.locator("article[data-model]");
const card = (page: Page, id: string) =>
	page.locator(`article[data-model="${id}"]`);
const counter = (page: Page) =>
	page.locator("p").filter({ hasText: /^\s*Showing \d+ models?\s*$/ });
const search = (page: Page) =>
	page.getByRole("searchbox", { name: "Search provider/model pairs" });
const noMatches = (page: Page) =>
	page.getByText("No models match the current filters.");

/** The ids of the cards on the page, in order. */
const shownIds = (page: Page) =>
	cards(page).evaluateAll((els) =>
		els.map((el) => el.getAttribute("data-model") ?? ""),
	);

/** Opens System → Models and waits for the fake CLI's models. */
async function openModels(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/models`);
	await expect(card(page, cliIds(CLI_MODELS)[0])).toBeVisible({
		timeout: 20_000,
	});
}

/** Asserts the counter reads the number of cards shown. */
async function expectCounterMatchesCards(page: Page) {
	const n = await cards(page).count();
	await expect(counter(page)).toHaveText(
		new RegExp(`^\\s*Showing ${n} models?\\s*$`),
	);
	return n;
}

async function searchFor(page: Page, term: string) {
	await search(page).fill(term);
}

test("the counts are the catalog plus the CLI's and endpoint's models and providers", async ({
	page,
	aviary,
}) => {
	await openModels(page, aviary);
	const catalog = await catalogIds();
	const endpointIds = OLLAMA_MODELS.map((m) => `ollama/${m}`);
	await expect(card(page, endpointIds[0])).toBeVisible({ timeout: 10_000 });
	const all = new Set([...catalog, ...cliIds(CLI_MODELS), ...endpointIds]);
	await expect(page.getByTestId("models-count")).toHaveText(String(all.size));

	const providers = new Set(
		[...catalog.map((id) => id.split("/")[0]), "opencode", "ollama"].filter(
			Boolean,
		),
	);
	await expect(page.getByTestId("providers-count")).toHaveText(
		String(providers.size),
	);
	await expect(cards(page)).toHaveCount(all.size);
	await expectCounterMatchesCards(page);
});

test("CLI models are cards marked via CLI, and the opencode filter shows exactly them", async ({
	page,
	aviary,
}) => {
	await openModels(page, aviary);
	for (const id of cliIds(CLI_MODELS)) {
		const entry = card(page, id);
		await expect(entry).toHaveCount(1);
		await expect(entry.getByText("via CLI", { exact: true })).toBeVisible();
		await expect(entry).toContainText(
			"Reached through the installed opencode CLI",
		);
		await expect(entry.getByText("Input", { exact: true })).toHaveCount(0);
		await expect(entry.getByText("Output", { exact: true })).toHaveCount(0);
	}

	await page.locator('[data-provider-filter="opencode"]').click();
	expect((await shownIds(page)).sort()).toEqual(cliIds(CLI_MODELS).sort());
	expect(await expectCounterMatchesCards(page)).toBe(CLI_MODELS.length);

	await page.locator('[data-provider-filter="all"]').click();
	expect(await cards(page).count()).toBeGreaterThan(CLI_MODELS.length);
});

test("search ignores case and surrounding whitespace, and says when nothing matches", async ({
	page,
	aviary,
}) => {
	await openModels(page, aviary);

	await searchFor(page, "FAKECO/BETA");
	expect(await shownIds(page)).toEqual(["opencode/fakeco/beta-mini"]);

	await searchFor(page, "   gamma-FAST  ");
	expect(await shownIds(page)).toEqual(["opencode/zeta/gamma-fast"]);
	expect(await expectCounterMatchesCards(page)).toBe(1);

	await searchFor(page, "fakeco");
	expect((await shownIds(page)).sort()).toEqual([
		"opencode/fakeco/alpha-large",
		"opencode/fakeco/beta-mini",
	]);
	expect(await expectCounterMatchesCards(page)).toBe(2);

	await searchFor(page, "no-such-model-anywhere");
	await expect(noMatches(page)).toBeVisible();
	await expect(cards(page)).toHaveCount(0);
	await expect(counter(page)).toHaveText("Showing 0 models");

	await searchFor(page, "");
	await expect(noMatches(page)).toHaveCount(0);
	await expectCounterMatchesCards(page);
});

test(// #2827: badge text no longer matches every CLI model for terms such as "v".
"a single-letter term does not match CLI models that lack it", async ({
	page,
	aviary,
}) => {
	await openModels(page, aviary);
	// No fake CLI id contains a "v", but "via CLI" does.
	await searchFor(page, "v");
	await expect(counter(page)).toHaveText(/^\s*Showing \d+ models?\s*$/);
	for (const id of cliIds(CLI_MODELS))
		await expect(card(page, id)).toHaveCount(0);
	for (const id of await shownIds(page))
		expect(id.toLowerCase()).toContain("v");
});

test(// #2827: the counter no longer reads "Showing 1 models".
"the counter is singular for one model", async ({ page, aviary }) => {
	await openModels(page, aviary);
	await searchFor(page, "alpha-large");
	await expect(cards(page)).toHaveCount(1);
	await expect(counter(page)).toHaveText("Showing 1 model", {
		timeout: 2_000,
	});
});

test("reopening the page shows the CLI's new model list over the cached one", async ({
	page,
	aviary,
}) => {
	await openModels(page, aviary);
	const cached = await page.evaluate(() =>
		localStorage.getItem("aviary.providers.clis"),
	);
	expect(cached).toContain("fakeco/alpha-large");

	// An upgraded CLI (a new version is a model-cache miss) with other models.
	const upgraded = ["fakeco/alpha-large", "fakeco/delta-xl", "omega/new-one"];
	await setCLI(aviary, { version: "1.1.0", models: upgraded });

	await page.goto(`${aviary.url}/system/models`);
	await page.locator('[data-provider-filter="opencode"]').click();
	// The page renders the cached list at once, then the probe replaces it.
	await expect
		.poll(async () => (await shownIds(page)).sort(), { timeout: 20_000 })
		.toEqual(cliIds(upgraded).sort());
	await expect(card(page, "opencode/fakeco/beta-mini")).toHaveCount(0);
	await expect(page.locator('[data-provider-filter="omega"]')).toHaveCount(0);
	expect(
		await page.evaluate(() => localStorage.getItem("aviary.providers.clis")),
	).toContain("omega/new-one");
});

/** The ollama/* values the Agent Settings Model picker offers for bot. */
async function pickerOllamaModels(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/agents/bot/settings`);
	const input: Locator = page
		.getByTestId("primary-model-selector")
		.getByRole("combobox")
		.first();
	await expect(input).toBeVisible({ timeout: 15_000 });
	await input.click();
	await input.fill("ollama/");
	const options = page
		.getByRole("listbox")
		.locator('[role="option"][data-value^="ollama/"]');
	await expect(options).toHaveCount(OLLAMA_MODELS.length, { timeout: 15_000 });
	const values = await options.evaluateAll((els) =>
		els.map((el) => el.getAttribute("data-value") ?? ""),
	);
	await page.keyboard.press("Escape");
	return values.sort();
}

test("the Agent Settings Model picker offers the Ollama endpoint's models", async ({
	page,
	aviary,
}) => {
	expect(await pickerOllamaModels(page, aviary)).toEqual(
		OLLAMA_MODELS.map((m) => `ollama/${m}`).sort(),
	);
});

test(// #2826: the page lists the endpoint models the pickers offer.
"the page lists the same Ollama endpoint models as the Model picker", async ({
	page,
	aviary,
}) => {
	const offered = await pickerOllamaModels(page, aviary);
	await openModels(page, aviary);
	await searchFor(page, "ollama/");
	await expect
		.poll(async () => (await shownIds(page)).sort(), { timeout: 10_000 })
		.toEqual(offered);
	await expect(page.locator('[data-provider-filter="ollama"]')).toHaveCount(1);
});
