import { expect, type Page } from "@playwright/test";
import {
	type AviaryServer,
	readAviaryYaml,
	test,
	unusedPort,
} from "./helpers/aviaryServer";
import { agents, credentials, providers } from "./helpers/config";
import { MCPClient } from "./helpers/mcpClient";
import { optionLabels } from "./helpers/select";
import { type StandInModel, startStandInModel } from "./helpers/standInModel";

// The setup wizard (/onboarding) against a real server: where it sends a
// fresh install, and what it writes to aviary.yaml and the credential store.
// The wizard has mocked tests in components/SetupWizard.test.ts,
// scenarios/onboarding*.component.test.ts and lib/onboarding.test.ts.

const MODELS = ["llama3:latest", "qwen3:8b"];

/**
 * Starts a stand-in Ollama endpoint serving MODELS around each test of the
 * enclosing describe. Call the result for the current test's endpoint.
 */
function standInOllama(): () => StandInModel {
	let model: StandInModel | undefined;
	test.beforeEach(async () => {
		model = await startStandInModel(60_000, MODELS);
	});
	test.afterEach(async () => {
		await model?.close();
		model = undefined;
	});
	return () => {
		if (!model) throw new Error("the stand-in model is not running");
		return model;
	};
}

/** A local port nothing listens on, so connecting to it is refused. */
async function refusedURI(): Promise<string> {
	return `http://127.0.0.1:${await unusedPort()}`;
}

const welcome = (page: Page) =>
	page.getByRole("heading", { name: "Welcome to Aviary" });
const credentialsHeading = (page: Page, label: string) =>
	page.getByRole("heading", { name: `Connect ${label}` });
const agentHeading = (page: Page) =>
	page.getByRole("heading", { name: "Create your first agent" });
const doneHeading = (page: Page) =>
	page.getByRole("heading", { name: "You're all set!" });
const providerCard = (page: Page, label: string) =>
	page.getByRole("button").filter({ hasText: label });
const continueButton = (page: Page) =>
	page.getByRole("button", { name: "Continue", exact: true });
const baseURIInput = (page: Page) =>
	page.getByPlaceholder("http://127.0.0.1:11434");
const nameInput = (page: Page) => page.getByPlaceholder("default");
/** The red error box the credentials and agent steps show. */
const stepError = (page: Page) => page.locator("div.bg-red-50");

async function openWizard(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/onboarding`);
	await expect(welcome(page)).toBeVisible();
}

/** Picks Ollama and checks baseURI, expecting the check to succeed. */
async function connectOllama(page: Page, baseURI: string) {
	await providerCard(page, "Ollama").click();
	await continueButton(page).click();
	await expect(credentialsHeading(page, "Ollama")).toBeVisible();
	await baseURIInput(page).fill(baseURI);
	await page.getByTitle("Test endpoint").click();
	await expect(page.getByText("Connected to Ollama.")).toBeVisible();
	await expect(page.getByTitle("Endpoint OK")).toBeVisible();
}

/** Opens the agent step on a model discovered at the Ollama baseURI. */
async function openAgentStep(
	page: Page,
	aviary: AviaryServer,
	baseURI: string,
) {
	await openWizard(page, aviary);
	await connectOllama(page, baseURI);
	await continueButton(page).click();
	await expect(agentHeading(page)).toBeVisible();
}

/** An error on the agent step: under the name field, or above Create agent. */
const agentStepError = (page: Page) =>
	page.locator("p.text-red-600, div.bg-red-50").first();

/**
 * Creates the agent and waits for the wizard to settle: either the done step
 * or an error on the agent step. The wizard may report a bad name as soon as
 * it is typed, with Create agent disabled, or only once it is clicked.
 */
async function createAgentSettles(page: Page): Promise<"done" | "error"> {
	const error = agentStepError(page)
		.waitFor()
		.then(() => "error" as const);
	const created = page
		.getByRole("button", { name: "Create agent" })
		.click()
		.then(() => doneHeading(page).waitFor())
		.then(() => "done" as const);
	// Whichever loses is still pending when the test ends.
	created.catch(() => {});
	return Promise.race([error, created]);
}

test.describe("on a fresh install", () => {
	test.use({ aviaryNoAgents: true });

	// #3551
	test("every page goes to the wizard until it is skipped", async ({
		page,
		aviary,
	}) => {
		for (const pathname of ["/", "/agents", "/system/providers"]) {
			await page.goto(`${aviary.url}${pathname}`);
			await expect(page).toHaveURL(/\/onboarding$/);
			await expect(welcome(page)).toBeVisible();
		}

		await page.getByRole("button", { name: "Skip for now" }).click();
		await expect(page).toHaveURL(/\/system\/overview$/);
		await expect(welcome(page)).toHaveCount(0);
		await page.goto(`${aviary.url}/system/providers`);
		await expect(page).toHaveURL(/\/system\/providers$/);
		await expect(page.getByTestId("provider-add-row")).toBeVisible();
		await expect(welcome(page)).toHaveCount(0);
	});

	test.describe("with an Ollama endpoint", () => {
		const model = standInOllama();

		test("creates an agent on a discovered model and opens its chat", async ({
			page,
			aviary,
		}) => {
			const mcp = new MCPClient(aviary);
			const { url } = model();
			await openAgentStep(page, aviary, url);
			expect((await providers(mcp)).ollama?.base_uri).toBe(url);
			expect(await readAviaryYaml(aviary)).toContain(`base_uri: ${url}`);

			const picker = page.getByPlaceholder("Select a model...");
			expect(await optionLabels(picker)).toEqual(
				MODELS.map((id) => `ollama/${id}`),
			);

			await nameInput(page).fill("helper");
			expect(await createAgentSettles(page)).toBe("done");
			expect(await agents(mcp)).toContainEqual(
				expect.objectContaining({
					name: "helper",
					model: `ollama/${MODELS[0]}`,
				}),
			);
			expect(await readAviaryYaml(aviary)).toContain("name: helper");

			await page.getByRole("link", { name: "Start chatting" }).click();
			await expect(page).toHaveURL(/\/agents\/helper\/chat(\/[^/]+)?$/);
		});

		test("Back returns to the previous step with the choices kept", async ({
			page,
			aviary,
		}) => {
			const { url } = model();
			await openAgentStep(page, aviary, url);

			await page.getByRole("button", { name: "<- Back" }).click();
			await expect(credentialsHeading(page, "Ollama")).toBeVisible();
			await expect(baseURIInput(page)).toHaveValue(url);

			await page.getByRole("button", { name: "<- Back" }).click();
			await expect(welcome(page)).toBeVisible();
			await expect(providerCard(page, "Ollama")).toHaveClass(/border-blue-500/);
			await expect(continueButton(page)).toBeEnabled();
			await continueButton(page).click();
			await expect(credentialsHeading(page, "Ollama")).toBeVisible();
		});
	});
});

test("an API key is stored, and the provider skips to the agent step next time", async ({
	page,
	aviary,
}) => {
	const mcp = new MCPClient(aviary);
	await openWizard(page, aviary);
	const meta = providerCard(page, "Meta (Muse)");
	await expect(meta).not.toContainText("key set");
	await meta.click();
	await continueButton(page).click();
	await expect(credentialsHeading(page, "Meta (Muse)")).toBeVisible();
	await page.getByPlaceholder("LLM_...").fill("LLM_e2e-key");
	await continueButton(page).click();
	await expect(agentHeading(page)).toBeVisible();
	expect(await credentials(mcp)).toContain("meta:default");

	await openWizard(page, aviary);
	await expect(meta).toContainText("key set");
	await meta.click();
	await expect(agentHeading(page)).toBeVisible();
	await expect(page.getByPlaceholder("Select a model...")).toHaveAttribute(
		"data-value",
		"meta/muse-spark-1.3",
	);
});

test.describe("with a working Ollama endpoint", () => {
	const model = standInOllama();

	// #3553
	test("a refused base URI is reported and not saved", async ({
		page,
		aviary,
	}) => {
		const mcp = new MCPClient(aviary);
		const { url } = model();
		await openAgentStep(page, aviary, url);
		expect((await providers(mcp)).ollama?.base_uri).toBe(url);

		await openWizard(page, aviary);
		await providerCard(page, "Ollama").click();
		await continueButton(page).click();
		await expect(baseURIInput(page)).toHaveValue(url);
		const refused = await refusedURI();
		await baseURIInput(page).fill(refused);
		await page.getByTitle("Test endpoint").click();
		await expect(page.getByTitle("Endpoint check failed")).toBeVisible();
		await expect(page.getByText(/refused/i)).toBeVisible();

		// The wizard may disable Continue or refuse it with an error; either
		// way it must not move on or replace the working base URI.
		if (await continueButton(page).isEnabled()) {
			await continueButton(page).click();
			await Promise.race([
				agentHeading(page).waitFor(),
				stepError(page).waitFor(),
			]);
		}
		await expect(agentHeading(page)).toHaveCount(0);
		expect((await providers(mcp)).ollama?.base_uri).toBe(url);
		expect(await readAviaryYaml(aviary)).not.toContain(refused);
	});

	// Names the wizard must refuse, and what aviary.yaml's agents must be
	// afterwards. #3552 covers the existing agent and the broken hint.
	const refusedNames: {
		title: string;
		name: string;
		saved: (configured: { name: string; model?: string }[]) => void;
	}[] = [
		{
			title: "of an existing agent",
			name: "bot",
			saved: (configured) =>
				expect(configured).toEqual([
					expect.objectContaining({ name: "bot", model: "vllm/test" }),
				]),
		},
		{
			title: "with a /",
			name: "team/helper",
			saved: (configured) =>
				expect(configured.map((a) => a.name)).not.toContain("team/helper"),
		},
		{
			title: "that breaks the hint",
			name: "My Agent",
			saved: (configured) =>
				expect(configured.map((a) => a.name)).not.toContain("My Agent"),
		},
	];
	for (const { title, name, saved } of refusedNames) {
		test(`the agent name ${title} is reported`, async ({ page, aviary }) => {
			const mcp = new MCPClient(aviary);
			await openAgentStep(page, aviary, model().url);
			await expect(
				page.getByText("Lowercase letters, numbers, and hyphens only."),
			).toBeVisible();
			await nameInput(page).fill(name);
			expect(await createAgentSettles(page)).toBe("error");
			await expect(doneHeading(page)).toHaveCount(0);
			saved(await agents(mcp));
		});
	}
});
