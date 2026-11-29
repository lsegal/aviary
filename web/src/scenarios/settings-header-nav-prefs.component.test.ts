import { expect, test } from "vitest";
import { currentURL, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { route } from "../component-test/server";
import {
	backLink,
	breadcrumb,
	mockSettings,
} from "./settings-header.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/ProjectsView.vue"),
	() => import("../views/SettingsView.vue"),
	() => import("../views/TaskView.vue"),
);

// From settings-header.spec.ts. Its own file: the navigation preferences
// are fetched once per page load (module state), so the first fetch must be
// this test's.

test("settings pages' agent crumb opens the first page the user's sidebar shows", async () => {
	mockSettings();
	route("/api/preferences/navigation", (r) =>
		r.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				order: { agentPages: ["chat", "projects", "channels"] },
				hidden: { agentPages: ["chat"] },
			}),
		}),
	);
	// Chats is hidden, so the agent's first page is Code Loop, as on the
	// task page (#1091).
	const home = "/agents/Aviary/projects";
	for (const url of [
		"/agents/Aviary/tasks/release-aviary",
		"/agents/Aviary/tasks?task=release-aviary",
		"/agents/Aviary/tasks",
		"/agents/Aviary/channels/signal/settings",
		"/agents/Aviary/settings/permissions",
		"/agents/Aviary/settings",
	]) {
		await renderApp(url);
		await expect
			.element(breadcrumb().getByRole("link", { name: "Aviary", exact: true }))
			.toHaveAttribute("href", home);
	}
	await expect.element(backLink()).toHaveAccessibleName("Back to Aviary");
	await backLink().click();
	await expect.poll(currentURL).toBe(home);
});
