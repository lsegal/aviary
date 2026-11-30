import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { CLIS, setupProviders } from "./providers.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

// Issue #1914: model lists are cached in core, so Settings → CLI providers
// offers a Refresh models action that asks every CLI again, and each CLI's
// list marks the model it runs by default.
test("Refresh models asks core to relist every CLI's models, and the default model is marked", async () => {
	const args: Array<Record<string, unknown>> = [];
	setupProviders(undefined, {
		provider_cli_list: (a?: Record<string, unknown>) => {
			args.push(a ?? {});
			return CLIS;
		},
	});
	await renderApp("/system/providers");
	const card = page.getByTestId("providers-list");
	const codex = card.locator('[data-cli="codex"]');
	await expect.element(codex).toBeVisible();
	await expect.poll(() => args.length).toBeGreaterThan(0);
	expect(args.every((a) => !a.refresh_models)).toBe(true);

	await codex.locator("summary").click();
	const marked = codex.locator('li[data-default="true"]');
	await expect.element(marked).toMatchTextContent("codex/gpt-5.5");
	await expect.element(marked).toMatchTextContent("default");
	await expect
		.poll(() => codex.locator("li[data-default]").elements().length)
		.toBe(1);

	const before = args.length;
	await page.getByTestId("providers-refresh-models").click();
	await expect.poll(() => args.length).toBe(before + 1);
	expect(args[before]).toEqual({ refresh_models: true });
}, 60_000);
