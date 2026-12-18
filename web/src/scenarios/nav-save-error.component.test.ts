import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { route, unroute } from "../component-test/server";
import {
	DEFAULT_PAGES,
	editRow,
	mockAgents,
	openEditor,
	sidebarPages,
} from "./helpers/navCustomize";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/OverviewView.vue"),
	() => import("../views/SettingsView.vue"),
);

// A sidebar change the server refuses must not look saved (#2976), as on the
// Display and Notifications settings (#2916). In its own file because the
// preferences module reads the server only on first use, which module state
// keeps for the whole file. That this browser's copy applies when the
// server's can't be read is covered in preferencesSync.test.ts.

test("a sidebar change the server fails to save is put back and reported", async () => {
	mockAgents(["assistant"]);
	const endpoint = "/api/preferences/navigation";
	const refuse = async (r: Parameters<Parameters<typeof route>[1]>[0]) => {
		if (r.request().method() === "GET") return r.fallback();
		await r.fulfill({ status: 500, body: "unavailable" });
	};
	route(endpoint, refuse);
	await renderApp("/system/overview");
	await openEditor();
	const visibility = editRow("agentPages", "chat").getByTestId(
		"nav-edit-visibility",
	);
	await visibility.click();
	await expect
		.element(page.getByTestId("nav-save-error"))
		.toHaveTextContent(
			"Couldn't save sidebar settings; the change was undone.",
		);
	await expect
		.element(editRow("agentPages", "chat"))
		.not.toHaveAttribute("data-hidden", "true");
	await expect.element(page.getByTestId("nav-edit-reset")).toBeDisabled();
	await expect.poll(sidebarPages).toEqual(DEFAULT_PAGES);
	expect(
		JSON.parse(localStorage.getItem("aviary.nav.prefs") ?? "{}").hidden
			?.agentPages ?? [],
	).toEqual([]);

	// Once the server saves again, a change sticks there too.
	unroute(endpoint, refuse);
	await visibility.click();
	await expect
		.element(editRow("agentPages", "chat"))
		.toHaveAttribute("data-hidden", "true");
	await expect
		.poll(async () => (await (await fetch(endpoint)).json()).hidden.agentPages)
		.toEqual(["chat"]);
});
