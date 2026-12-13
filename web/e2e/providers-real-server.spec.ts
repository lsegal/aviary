import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";

// Settings → Providers & Authentication against a real server: what the page
// writes to aviary.yaml and the credential store. The page has mocked tests
// in scenarios/providers*.component.test.ts and SettingsView.test.ts.
//
// Tests marked test.fail reproduce open bugs, so they fail on purpose until
// the fix lands. The fix's PR removes the marker.

const BASE_URI = "http://127.0.0.1:11434";
const TOKEN = "ollama-e2e-token";

interface ProviderConfig {
	auth?: string;
	base_uri?: string;
}

/** models.providers as the server loads it from aviary.yaml. */
async function providers(
	mcp: MCPClient,
): Promise<Record<string, ProviderConfig>> {
	const cfg = JSON.parse(await mcp.callTool("config_get")) as {
		models?: { providers?: Record<string, ProviderConfig> };
	};
	return cfg.models?.providers ?? {};
}

/** The credential names the server's store holds. */
async function credentials(mcp: MCPClient): Promise<string[]> {
	return (JSON.parse(await mcp.callTool("auth_list")) as string[] | null) ?? [];
}

const aviaryYaml = (aviary: AviaryServer) =>
	readFile(path.join(aviary.dataDir, "aviary.yaml"), "utf8");

async function openProviders(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/system/providers`);
	await expect(page.getByTestId("provider-add-row")).toBeVisible();
}

/** A configured provider's row in the Providers table. */
const providerRow = (page: Page, label: string, authType: string) =>
	page
		.getByTestId("providers-list")
		.locator("tbody > tr")
		.filter({
			has: page.locator("td").first().getByText(label, { exact: true }),
		})
		.filter({ hasText: authType });

/** The Extra Secrets card. */
const secretsCard = (page: Page) =>
	page
		.locator("div.rounded-xl")
		.filter({ has: page.getByRole("heading", { name: "Extra Secrets" }) });

const secretRow = (page: Page, name: string): Locator =>
	secretsCard(page)
		.locator("tbody > tr")
		.filter({ has: page.getByText(name, { exact: true }) });

const okMessage = (page: Page) => page.locator("div.bg-green-50");
const errorMessage = (page: Page) => page.locator("div.bg-red-50");

async function chooseProvider(page: Page, kind: string) {
	await page.getByTestId("provider-add-row").click();
	await page.locator(`button[data-kind="${kind}"]`).click();
	await expect(page.getByTestId("provider-add-form")).toBeVisible();
}

/** The ERRORs config_validate reports for models.providers. */
async function providerErrors(mcp: MCPClient): Promise<string[]> {
	const issues = JSON.parse(await mcp.callTool("config_validate")) as Array<{
		level: string;
		field: string;
		message: string;
	}>;
	return issues
		.filter(
			(i) => i.level === "ERROR" && i.field.startsWith("models.providers"),
		)
		.map((i) => `${i.field}: ${i.message}`);
}

/** Adds an Ollama endpoint with a bearer token through the page. */
async function addOllama(page: Page, baseURI = BASE_URI) {
	await chooseProvider(page, "ollama:endpoint");
	const form = page.getByTestId("provider-add-form");
	await form.getByPlaceholder("Base URI (optional)").fill(baseURI);
	await form.getByPlaceholder("Bearer token (optional)").fill(TOKEN);
	await form.getByRole("button", { name: "Save", exact: true }).click();
	await expect(okMessage(page)).toHaveText("Ollama endpoint settings saved.");
}

async function addSecret(page: Page, name: string, value: string) {
	const card = secretsCard(page);
	await card.getByPlaceholder("brave_api_key").fill(name);
	await card.getByPlaceholder("…").fill(value);
	await card.getByRole("button", { name: "Add", exact: true }).click();
}

test("an Ollama endpoint with a bearer token is stored and fully removed", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);
	await addOllama(page);

	const row = providerRow(page, "Ollama", "Endpoint");
	await expect(row).toContainText("Bearer token configured");
	await expect(row).toContainText(BASE_URI);
	expect((await providers(mcp)).ollama).toEqual({
		auth: "auth:ollama:default",
		base_uri: BASE_URI,
	});
	expect(await aviaryYaml(aviary)).toContain("auth: auth:ollama:default");
	expect(await credentials(mcp)).toContain("ollama:default");

	await row.getByTitle("Remove ollama:endpoint").click();
	await expect(okMessage(page)).toHaveText("Provider connection removed.");
	await expect(row).toHaveCount(0);
	expect((await providers(mcp)).ollama).toBeUndefined();
	expect(await aviaryYaml(aviary)).not.toContain("ollama");
	expect(await credentials(mcp)).not.toContain("ollama:default");
});

test("editing an endpoint's base URI keeps its bearer token (#2768)", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2768: Edit → Save with a blank token deletes it");
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);
	await addOllama(page);

	const row = providerRow(page, "Ollama", "Endpoint");
	await row.getByRole("button", { name: "Edit", exact: true }).click();
	const form = page.getByTestId("provider-add-form");
	await expect(form.getByPlaceholder("Base URI (optional)")).toHaveValue(
		BASE_URI,
	);
	const moved = "http://127.0.0.1:11435";
	await form.getByPlaceholder("Base URI (optional)").fill(moved);
	await form.getByRole("button", { name: "Save", exact: true }).click();
	await expect(okMessage(page)).toHaveText("Ollama endpoint settings saved.");

	await expect(row).toContainText(moved);
	await expect(row).toContainText("Bearer token configured");
	expect((await providers(mcp)).ollama).toEqual({
		auth: "auth:ollama:default",
		base_uri: moved,
	});
	expect(await credentials(mcp)).toContain("ollama:default");
});

test("an API key provider round-trips through the credential store", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);

	await chooseProvider(page, "anthropic:apikey");
	const form = page.getByTestId("provider-add-form");
	await form.getByPlaceholder("API key…").fill("sk-ant-e2e");
	await form.getByRole("button", { name: "Add", exact: true }).click();
	await expect(okMessage(page)).toHaveText("anthropic API key stored.");
	const row = providerRow(page, "Anthropic", "API Key");
	await expect(row).toBeVisible();
	expect(await credentials(mcp)).toContain("anthropic:default");
	expect(
		JSON.parse(await mcp.callTool("auth_get", { name: "anthropic:default" })),
	).toMatchObject({ set: true, preview: "sk-a******" });
	// A stored key is a credential, not a config entry.
	expect((await providers(mcp)).anthropic).toBeUndefined();

	await page.reload();
	await expect(row).toBeVisible();

	await row.getByTitle("Remove anthropic:default").click();
	await expect(okMessage(page)).toHaveText("Provider credential removed.");
	await expect(row).toHaveCount(0);
	expect(await credentials(mcp)).not.toContain("anthropic:default");
});

test("Extra Secrets stores, lists after a reload, and deletes a secret", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);
	const empty = secretsCard(page).getByText("No extra secrets stored yet.");
	await expect(empty).toBeVisible();

	// An empty value is refused and stores nothing.
	await addSecret(page, "brave_api_key", "");
	await expect(errorMessage(page)).toContainText("value is required");
	await expect(empty).toBeVisible();
	expect(await credentials(mcp)).not.toContain("brave_api_key");

	await addSecret(page, "brave_api_key", "brave-e2e");
	await expect(okMessage(page)).toHaveText("Secret stored: brave_api_key");
	await expect(errorMessage(page)).toHaveCount(0);
	await expect(secretRow(page, "brave_api_key")).toBeVisible();
	expect(await credentials(mcp)).toContain("brave_api_key");

	await page.reload();
	await expect(secretRow(page, "brave_api_key")).toBeVisible();

	await secretRow(page, "brave_api_key")
		.getByTitle("Delete brave_api_key")
		.click();
	await expect(okMessage(page)).toHaveText("Secret deleted: brave_api_key");
	await expect(secretRow(page, "brave_api_key")).toHaveCount(0);
	await expect(empty).toBeVisible();
	expect(await credentials(mcp)).not.toContain("brave_api_key");
});

test("Extra Secrets does not store a provider key name as a sign-in (#2769)", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2769: Extra Secrets stores anthropic:oauth as a sign-in");
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);

	// Rejected outright, or a confirmation the user (Playwright) dismisses.
	await addSecret(page, "anthropic:oauth", "{}");
	await expect(okMessage(page)).not.toContainText("Secret stored");
	await expect(providerRow(page, "Anthropic", "OAuth")).toHaveCount(0);
	await expect(page.getByText("Authorized", { exact: true })).toHaveCount(0);
	expect(await credentials(mcp)).not.toContain("anthropic:oauth");
});

test("saving the General tab keeps the configured providers", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);
	await addOllama(page);
	await addSecret(page, "brave_api_key", "brave-e2e");
	await expect(secretRow(page, "brave_api_key")).toBeVisible();
	const before = await providers(mcp);
	expect(before.ollama).toEqual({
		auth: "auth:ollama:default",
		base_uri: BASE_URI,
	});

	await page.goto(`${aviary.url}/system/settings`);
	await page.getByPlaceholder("9222").fill("9333");
	await page.getByRole("button", { name: "Save Changes" }).click();
	await expect
		.poll(async () => /cdp_port: 9333/.test(await aviaryYaml(aviary)))
		.toBe(true);

	expect(await providers(mcp)).toEqual(before);
	expect(await aviaryYaml(aviary)).toContain("auth: auth:ollama:default");
	expect(await credentials(mcp)).toEqual(
		expect.arrayContaining(["ollama:default", "brave_api_key"]),
	);

	await page.goto(`${aviary.url}/system/providers`);
	await expect(providerRow(page, "Ollama", "Endpoint")).toContainText(
		"Bearer token configured",
	);
});

test("removing a token-only Ollama endpoint clears its config (#2779)", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2779: removing the row leaves a dangling auth: reference");
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);
	await addOllama(page, "");
	expect((await providers(mcp)).ollama).toEqual({
		auth: "auth:ollama:default",
	});
	expect(await credentials(mcp)).toContain("ollama:default");

	// Listed as an Endpoint or an API Key row, depending on the fix.
	const row = providerRow(page, "Ollama", "");
	await row.getByTitle(/^Remove ollama:/).click();
	await expect(row).toHaveCount(0);

	expect((await providers(mcp)).ollama).toBeUndefined();
	expect(await aviaryYaml(aviary)).not.toContain("auth:ollama:default");
	expect(await credentials(mcp)).not.toContain("ollama:default");
	// A dangling auth: reference is an ERROR that stops aviary serve starting.
	expect(await providerErrors(mcp)).toEqual([]);
});

test("saving an endpoint leaves unsaved General edits unsaved (#2778)", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2778: the endpoint save writes the whole settings draft");
	const mcp = new MCPClient(aviary);
	await page.goto(`${aviary.url}/system/settings`);
	await page.getByPlaceholder("9222").fill("9333");
	// In-app navigation, so the General edit stays pending in the draft.
	await page.getByTestId("settings-tab-providers").click();
	await expect(page.getByTestId("provider-add-row")).toBeVisible();
	const before = await aviaryYaml(aviary);

	await addOllama(page);
	expect((await providers(mcp)).ollama).toEqual({
		auth: "auth:ollama:default",
		base_uri: BASE_URI,
	});
	const after = await aviaryYaml(aviary);
	expect(after).not.toContain("9333");
	// Only models.providers was added.
	expect(after.replace(/\nmodels:\n(?: {2,}.*\n)*/, "\n")).toBe(
		before.replace(/\nmodels:\n(?: {2,}.*\n)*/, "\n"),
	);
});

test("an endpoint base URI that is not a URL is rejected (#2780)", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2780: the base URI is saved without validation");
	const mcp = new MCPClient(aviary);
	await openProviders(page, aviary);

	await chooseProvider(page, "ollama:endpoint");
	const form = page.getByTestId("provider-add-form");
	await form.getByPlaceholder("Base URI (optional)").fill("not a url");
	await form.getByRole("button", { name: "Save", exact: true }).click();

	await expect(errorMessage(page)).toBeVisible();
	await expect(okMessage(page)).toHaveCount(0);
	expect((await providers(mcp)).ollama).toBeUndefined();
	await expect(providerRow(page, "Ollama", "Endpoint")).toHaveCount(0);
});
