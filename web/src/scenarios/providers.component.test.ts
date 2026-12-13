import { expect, test } from "vitest";
import { commands, page } from "vitest/browser";
import modelCatalog from "../../../internal/models/catalog.json" with {
	type: "json",
};
import { currentURL, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { systemList } from "./helpers/sidebar";
import {
	CLI_DEFINITIONS,
	providersConfig,
	setupProviders,
} from "./providers.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/SettingsView.vue"),
	() => import("../views/SystemModelsView.vue"),
);

// The CLI providers list's cached and default-model scenarios live in
// providers-cache and providers-default-models: the CLI list is module
// state, read from localStorage once, so each needs a fresh page.

test("Settings has General, Providers & Authentication and Display tabs (#822, #1093)", async () => {
	setupProviders();
	await renderApp("/system/settings");

	const tabs = page.getByTestId("settings-tabs").getByRole("tab");
	await expect
		.poll(() =>
			tabs
				.elements()
				.map((el) => (el.textContent ?? "").replace(/\s+/g, " ").trim()),
		)
		.toEqual([
			"General",
			"Providers & Authentication",
			"Display",
			"Notifications",
		]);
	await expect.element(tabs.nth(0)).toHaveAttribute("aria-selected", "true");
	await expect
		.element(page.getByTestId("settings-title"))
		.toHaveText("Settings");

	await tabs.nth(1).click();
	await expect.poll(currentURL).toBe("/system/providers");
	await expect.element(tabs.nth(1)).toHaveAttribute("aria-selected", "true");
	await expect
		.element(page.getByTestId("settings-title"))
		.toHaveText("Settings");
	await expect.element(page.getByTestId("providers-list")).toBeVisible();
	// Providers & Auth is no longer a System page in the sidebar.
	// The System section's expanded state is module state: expand it only
	// when collapsed, as a fresh page's toggle click does.
	const systemPages = await systemList();
	await expect.element(systemPages).toBeVisible();
	await expect
		.poll(
			() =>
				systemPages.getByRole("link", { name: /Providers/ }).elements().length,
		)
		.toBe(0);
}, 90_000);

test("saving settings keeps the CLI definitions", async () => {
	let saved: Record<string, unknown> | null = null;
	setupProviders((config) => {
		saved = config;
	});
	await renderApp("/system/settings");
	const expose = page.getByRole("checkbox", {
		name: /Expose service externally/i,
	});
	await expect.element(expose).toBeInTheDocument();
	if (!(expose.element() as HTMLInputElement).checked) await expose.click();
	await expect.element(expose).toBeChecked();
	await page.getByRole("button", { name: "Save Changes" }).click();
	await expect.poll(() => saved).not.toBeNull();
	expect(saved).toMatchObject({
		models: { cli_definitions: CLI_DEFINITIONS },
	});
});

test("an Add provider row expands into tiles of provider kinds that start the add flow", async () => {
	const toolCalls: Array<Record<string, unknown>> = [];
	setupProviders(undefined, {
		auth_set: (args?: Record<string, unknown>) => {
			toolCalls.push(args ?? {});
			return {};
		},
	});
	await renderApp("/system/providers");
	const card = page.getByTestId("providers-list");
	await expect.element(card).toBeVisible();
	await expect.poll(() => card.locator("select").elements().length).toBe(0);

	// The add row sits in the providers list itself, after the last provider.
	const row = card.getByTestId("provider-add-row");
	await expect.element(row).toHaveText(/Add provider/);
	// It is styled as a standard button: no dashed outline, sized to its label.
	await expect.element(row).not.toHaveCSS("border-top-style", "dashed");
	const rowBox = row.element().getBoundingClientRect();
	const cardBox = card.element().getBoundingClientRect();
	expect(rowBox.width).toBeLessThan(cardBox.width / 2);
	await row.click();
	const tiles = card
		.getByRole("group", { name: "Provider kinds" })
		.getByRole("button");
	// The same kinds the select offered: Anthropic's stored API key is not offered again.
	await expect
		.element(card.locator('[data-kind="anthropic:oauth"]'))
		.toBeVisible();
	await expect
		.element(card.locator('[data-kind="openai:apikey"]'))
		.toMatchTextContent("API Key");
	await expect
		.element(card.locator('[data-kind="vllm:endpoint"]'))
		.toMatchTextContent("Endpoint");
	await expect
		.poll(
			() => card.locator('[data-kind="anthropic:apikey"]').elements().length,
		)
		.toBe(0);

	// Arrow keys move between tiles; Escape collapses back to the focused row.
	await expect.element(tiles.first()).toHaveFocus();
	await commands.keyPress("ArrowRight");
	await expect.element(tiles.nth(1)).toHaveFocus();
	await commands.keyPress("End");
	await expect.element(tiles.last()).toHaveFocus();
	await commands.keyPress("Home");
	await expect.element(tiles.first()).toHaveFocus();
	await commands.keyPress("Escape");
	await expect.poll(() => tiles.elements().length).toBe(0);
	await expect.element(row).toHaveFocus();

	// An outside click collapses it too.
	await row.click();
	await expect.element(tiles.first()).toBeVisible();
	await page.getByText("Extra Secrets", { exact: true }).click();
	await expect.poll(() => tiles.elements().length).toBe(0);

	// Choosing a kind from the keyboard opens that kind's form in place.
	(row.element() as HTMLElement).focus();
	await commands.keyPress("Enter");
	await expect
		.element(card.locator('[data-kind="openai:apikey"]'))
		.toBeVisible();
	(
		card.locator('[data-kind="openai:apikey"]').element() as HTMLElement
	).focus();
	await commands.keyPress("Enter");
	const form = card.getByTestId("provider-add-form");
	await expect.element(form).toMatchTextContent("OpenAI (API Key)");
	await expect.element(row).not.toBeInTheDocument();
	await form.getByPlaceholder("API key…").fill("sk-test");
	await form.getByRole("button", { name: "Add", exact: true }).click();
	await expect
		.poll(() => toolCalls)
		.toEqual([{ name: "openai:default", value: "sk-test" }]);
	await expect.element(form).not.toBeInTheDocument();
	await expect.element(row).toBeVisible();

	// Cancel drops the chosen kind without adding anything.
	await row.click();
	await card.locator('[data-kind="vllm:endpoint"]').click();
	await expect
		.element(form.getByPlaceholder("Base URI (optional)"))
		.toBeVisible();
	await form.getByTestId("provider-add-cancel").click();
	await expect.element(form).not.toBeInTheDocument();
});

test("Editing an endpoint's base URI keeps its bearer token unless removed (#2768)", async () => {
	const saved: Array<Record<string, unknown>> = [];
	const deleted: string[] = [];
	let credentials = ["ollama:default"];
	setupProviders((config) => saved.push(config), {
		config_get: providersConfig({
			providers: {
				ollama: {
					auth: "auth:ollama:default",
					base_uri: "http://127.0.0.1:11434",
				},
			},
			defaults: { model: "", fallbacks: [] },
			cli_definitions: CLI_DEFINITIONS,
		}),
		auth_list: () => credentials,
		auth_delete: (args?: { name?: string }) => {
			deleted.push(String(args?.name));
			credentials = credentials.filter((name) => name !== args?.name);
			return {};
		},
	});
	await renderApp("/system/providers");

	await expect
		.element(page.getByText("Bearer token configured"))
		.toBeVisible();
	await page.getByRole("button", { name: "Edit", exact: true }).click();
	const form = page.getByTestId("provider-add-form");
	const token = form.getByTestId("provider-endpoint-token");
	await expect.element(token).toHaveValue("");
	await expect
		.element(token)
		.toHaveAttribute("placeholder", "Leave blank to keep the current token");
	await form.getByPlaceholder("Base URI (optional)").fill("http://127.0.0.1:11435");
	await form.getByRole("button", { name: "Save", exact: true }).click();
	await expect.poll(() => saved.length).toBe(1);
	expect(
		(saved[0].models as { providers: Record<string, unknown> }).providers,
	).toEqual({
		ollama: { auth: "auth:ollama:default", base_uri: "http://127.0.0.1:11435" },
	});
	expect(deleted).toEqual([]);
	await expect
		.element(page.getByText("Bearer token configured"))
		.toBeVisible();

	// Remove token is the explicit way to delete it.
	await page.getByRole("button", { name: "Edit", exact: true }).click();
	await form.getByTestId("provider-endpoint-remove-token").click();
	await expect.element(token).toBeDisabled();
	await form.getByRole("button", { name: "Save", exact: true }).click();
	await expect.poll(() => deleted).toEqual(["ollama:default"]);
	expect(
		(saved[1].models as { providers: Record<string, unknown> }).providers,
	).toEqual({
		ollama: { auth: "", base_uri: "http://127.0.0.1:11435" },
	});
	await expect.element(page.getByText("No bearer token")).toBeVisible();
	await expect
		.element(page.getByText("bearer token removed.", { exact: false }))
		.toBeVisible();
});

test("System → Models lists installed CLI providers' models alongside the catalog (#665)", async () => {
	setupProviders();
	await renderApp("/system/models");

	const catalogProviders = new Set(
		modelCatalog.map((entry) => entry.id.split("/", 1)[0]),
	);
	// codex is the only installed CLI that reports models; muse and acme are
	// not installed, so the pickers do not offer them and neither does this page.
	await expect
		.element(page.getByTestId("models-count"))
		.toHaveText(String(modelCatalog.length + 2));
	await expect
		.element(page.getByTestId("providers-count"))
		.toHaveText(String(catalogProviders.size + 1));
	await expect
		.element(page.locator('[data-provider-filter="codex"]'))
		.toBeVisible();
	await expect
		.poll(() => page.locator('[data-provider-filter="muse"]').elements().length)
		.toBe(0);

	await page
		.getByPlaceholder("Search provider/model pairs")
		.fill("codex/gpt-5.5");
	const card = page.locator('[data-model="codex/gpt-5.5"]');
	await expect.element(card).toBeVisible();
	await expect.element(card).toMatchTextContent("via CLI");
	await expect
		.element(card)
		.toMatchTextContent("Reached through the installed codex CLI");
	// A CLI pair has no catalog data, so the card invents no token sizes.
	await expect.element(card).not.toMatchTextContent("Input");

	await page.getByPlaceholder("Search provider/model pairs").fill("");
	await page.locator('[data-provider-filter="codex"]').click();
	await expect.element(page.getByText("Showing 2 models")).toBeVisible();
});
