import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { currentURL, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { mockMCP } from "../component-test/server";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/OnboardingView.vue"),
	() => import("../views/OverviewView.vue"),
);

test("Continue saves on the first click while the Base URI field has focus (#3560)", async () => {
	let saved: { models?: { providers?: Record<string, unknown> } } | undefined;
	let checks = 0;
	mockMCP({
		agent_list: [],
		job_list: [],
		config_validate: [],
		session_list: [],
		auth_list: [],
		config_get: () =>
			saved ?? {
				agents: [],
				models: {
					providers: { ollama: { auth: "", base_uri: "http://box:11434" } },
				},
			},
		config_save: (args?: { config?: string }) => {
			saved = JSON.parse(args?.config ?? "{}");
			return {};
		},
		models_list: () => {
			checks++;
			return ["ollama/llama3"];
		},
	});
	await renderApp("/system/overview", { onboarding: true });
	await expect.poll(currentURL).toBe("/onboarding");

	await page.getByRole("button", { name: /Ollama/ }).click();
	await page.getByRole("button", { name: "Continue" }).click();
	await expect.element(page.getByText("Connected to Ollama.")).toBeVisible();
	const uri = page.getByPlaceholder("http://127.0.0.1:11434");
	await expect.element(uri).toHaveValue("http://box:11434");
	const checksBeforeFocus = checks;

	// Focus the field without editing it, then click Continue once: the
	// field's blur must not re-check the unchanged endpoint and shift the
	// button out from under the pointer.
	await uri.click();
	await page.getByRole("button", { name: "Continue" }).click();

	await expect
		.element(page.getByText("Create your first agent"))
		.toBeVisible();
	expect(saved?.models?.providers?.ollama).toEqual({
		auth: "",
		base_uri: "http://box:11434",
	});
	expect(checks).toBe(checksBeforeFocus);
});
