// Code Loop per-project settings make it obvious which project they edit
// (#2104): one tab per project in the sidebar's order, a project chip on
// every per-project section, inherited and overridden values that look
// different, saves that only touch the selected project, and a save notice
// that names it.
import { afterEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { currentURL, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { useSidebarOrder } from "../composables/useSidebarOrder";
import { chooseValue, chooseValues } from "./helpers/select";
import {
	CONFIG,
	count,
	saveChanges,
	savedConfig,
	savedProjects,
	setup,
} from "./project-settings.fixtures";

declarePages(() => import("../views/SettingsView.vue"));

const TWO = {
	...CONFIG,
	agents: CONFIG.agents.map((a) =>
		a.name === "coder"
			? {
					...a,
					projects: [
						{ target: "lsegal/aviary" },
						{ target: "lsegal/zvid", finished_ttl: "3d" },
					],
				}
			: a,
	),
};

afterEach(async () => {
	useSidebarOrder().order.value = {};
	localStorage.removeItem("aviary.sidebar.order");
	await page.viewport(1280, 900);
});

/** The data-target of every matched element. */
const targetsOf = (loc: ReturnType<typeof page.getByTestId>) =>
	loc.elements().map((el) => el.getAttribute("data-target") ?? "");

test("project tabs follow the sidebar order and every section names the selected project", async () => {
	setup({ config: TWO });
	await renderApp("/projects/settings?agent=coder");
	const tabs = page.getByTestId("project-tab");
	await expect
		.poll(() => targetsOf(tabs))
		.toEqual(["lsegal/aviary", "lsegal/zvid"]);
	useSidebarOrder().order.value = {
		"projects:coder": ["lsegal/zvid", "lsegal/aviary"],
	};
	await expect
		.poll(() => targetsOf(tabs))
		.toEqual(["lsegal/zvid", "lsegal/aviary"]);

	// The first project starts selected; every section's chip names it.
	const panel = page.getByTestId("project-scope-panel");
	await expect.element(panel).toHaveAttribute("data-target", "lsegal/aviary");
	const chips = panel.getByTestId("project-scope-chip");
	await expect.poll(() => count(chips)).toBe(6);
	await expect
		.poll(() => new Set(targetsOf(chips)))
		.toEqual(new Set(["lsegal/aviary"]));
	await expect
		.element(page.getByTestId("project-scope-line"))
		.toMatchTextContent("apply to lsegal/aviary only");

	// Choosing a tab switches every label and deep-links it.
	await page.getByRole("tab", { name: "lsegal/zvid" }).click();
	await expect
		.element(page.getByRole("tab", { name: "lsegal/zvid", selected: true }))
		.toBeVisible();
	await expect
		.poll(() => new Set(targetsOf(chips)))
		.toEqual(new Set(["lsegal/zvid"]));
	await expect
		.poll(currentURL)
		.toBe("/projects/settings?agent=coder&project=lsegal/zvid");
});

test("?project= opens that project's tab, and saves only touch it", async () => {
	const calls = setup({ config: TWO });
	await renderApp("/projects/settings?agent=coder&project=lsegal/zvid");
	await expect
		.element(page.getByRole("tab", { name: "lsegal/zvid", selected: true }))
		.toBeVisible();
	const models = page.getByTestId("agent-project-models");
	await chooseValues(
		models.locator('[data-field="project_model"]'),
		"codex/gpt-5.5",
	);
	await expect
		.element(page.getByTestId("project-models-scope"))
		.toHaveAttribute("data-overridden", "true");
	await saveChanges();
	await expect.poll(() => calls.config_save?.length).toBe(1);
	expect(savedProjects(calls, "coder")).toEqual([
		{ target: "lsegal/aviary" },
		{ target: "lsegal/zvid", finished_ttl: "3d", model: "codex/gpt-5.5" },
	]);
	expect(savedConfig(calls).projects).not.toHaveProperty("model");
	await expect
		.element(page.getByTitle("Saved job models for lsegal/zvid"))
		.toBeVisible();
});

test("inherited and overridden values look different and switch with Override and Reset", async () => {
	const calls = setup({ config: TWO });
	await renderApp("/projects/settings?agent=coder&project=lsegal/zvid");
	const ttl = page.getByTestId("agent-project-finished-ttl");
	await expect
		.element(ttl.getByTestId("project-finished-ttl-source"))
		.toMatchTextContent("Overridden");
	await expect
		.element(ttl.locator("[data-overridden]"))
		.toHaveAttribute("data-overridden", "true");
	await ttl.getByTestId("project-finished-ttl-reset").click();
	await expect
		.element(ttl.locator("[data-overridden]"))
		.toHaveAttribute("data-overridden", "false");
	await expect
		.element(ttl.getByTestId("project-finished-ttl-source"))
		.toMatchTextContent("Inherited from the global setting: 2w");

	// Override for this project starts from the inherited job models.
	const source = page.getByTestId("project-models-source");
	await expect.element(source).toMatchTextContent("Inherited");
	await page.getByTestId("project-models-override").click();
	await expect
		.element(source)
		.toMatchTextContent("Overridden for this project");
	await saveChanges();
	await expect.poll(() => calls.config_save?.length).toBe(1);
	expect(savedProjects(calls, "coder")[1]).toEqual({
		target: "lsegal/zvid",
		model: "claude/opus",
		fallbacks: ["codex/gpt-5.5"],
	});
	await expect
		.element(
			page.getByTitle("Saved job models and finished jobs for lsegal/zvid"),
		)
		.toBeVisible();

	await page.getByTestId("project-models-reset").click();
	await expect.element(source).toMatchTextContent("Inherited from coder");
	await saveChanges();
	await expect.poll(() => calls.config_save?.length).toBe(2);
	expect(savedProjects(calls, "coder")[1]).toEqual({ target: "lsegal/zvid" });
});

test("narrow screens pick the project from a picker", async () => {
	await page.viewport(390, 844);
	setup({ config: TWO });
	await renderApp("/projects/settings?agent=coder");
	const picker = page.getByTestId("project-tab-picker");
	await expect.element(picker).toBeVisible();
	await expect.element(page.getByTestId("project-tabs")).not.toBeVisible();
	await chooseValue(picker, "lsegal/zvid");
	await expect
		.element(page.getByTestId("project-scope-panel"))
		.toHaveAttribute("data-target", "lsegal/zvid");
	await expect
		.poll(currentURL)
		.toBe("/projects/settings?agent=coder&project=lsegal/zvid");
});
