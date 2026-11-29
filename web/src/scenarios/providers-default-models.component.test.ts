import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { chooseOption, optionLabels } from "./helpers/select";
import { CLIS, providersConfig, setupProviders } from "./providers.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

// From providers.spec.ts. Its own file: the CLI list is module state, so
// the General tab only probes for it on a page that has not loaded it yet.

test("the default model pickers offer the models of installed CLI providers", async () => {
	let saved: Record<string, unknown> | null = null;
	const calls = setupProviders(
		(config) => {
			saved = config;
		},
		{
			config_get: providersConfig({
				providers: {},
				defaults: { model: "", fallbacks: [] },
			}),
			auth_list: [],
		},
		[
			...CLIS.clis,
			{
				name: "claude",
				installed: false,
				binary: "claude",
				models: ["claude/opus"],
				status: "missing",
			},
		],
	);

	// No CLI list is cached yet, so the General tab probes for one.
	await renderApp("/system/settings");
	await expect.poll(() => calls).toEqual(["provider_cli_list"]);

	const offered = ["codex/gpt-5.5", "codex/gpt-5.5-mini"];
	for (const testId of [
		"default-model-selector",
		"default-fallbacks-selector",
	]) {
		const selector = page.getByTestId(testId);
		// Only installed CLIs with models contribute: codex, not the missing
		// claude, acme and muse, nor gemini, which reports no models.
		expect(await optionLabels(selector.locator("input"))).toEqual(offered);
	}

	const defaultModel = page.getByTestId("default-model-selector");
	await chooseOption(defaultModel.locator("input"), "codex/gpt-5.5-mini");
	await page.getByRole("button", { name: "Save Changes" }).click();
	await expect.poll(() => saved).not.toBeNull();
	expect(saved).toMatchObject({
		models: { defaults: { model: "codex/gpt-5.5-mini" } },
	});
}, 90_000);
