import { beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { goto, reload, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { route } from "../component-test/server";
import { useNavPrefs } from "../composables/useNavPrefs";
import { normalizeNavPrefs } from "../lib/navPrefs";
import { breadcrumb, mockAviary } from "./page-breadcrumb.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/ChannelView.vue"),
	() => import("../views/SettingsView.vue"),
);

// From page-breadcrumb.spec.ts. Its own file: the navigation preferences
// are fetched once per page load (module state), so the first fetch must be
// this test's.

beforeEach(() => {
	mockAviary();
});

test("the agent crumb opens the first page the user's sidebar shows", async () => {
	route("/api/preferences/navigation", (r) =>
		r.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				order: {
					agentPages: [
						"tasks",
						"chat",
						"projects",
						"channels",
						"files",
						"settings",
					],
				},
				hidden: { agentPages: ["tasks"] },
			}),
		}),
	);
	await renderApp("/agents/Aviary/channels/signal");
	// Scheduled Tasks comes first but is hidden, so Chats is the first shown.
	await expect
		.element(breadcrumb().getByRole("link", { name: "Aviary" }))
		.toHaveAttribute("href", "/agents/Aviary/chat");
	route("/api/preferences/navigation", (r) =>
		r.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({
				order: { agentPages: ["projects", "chat"] },
				hidden: {},
			}),
		}),
	);
	// A reload fetches the preferences again, but here the page's module
	// state survives it and the preferences were already fetched once:
	// apply the server's copy as a fresh page's first fetch does.
	await reload();
	const remote = await (await fetch("/api/preferences/navigation")).json();
	useNavPrefs().prefs.value = normalizeNavPrefs(remote);
	await expect
		.element(breadcrumb().getByRole("link", { name: "Aviary" }))
		.toHaveAttribute("href", "/agents/Aviary/projects");
	// Settings pages' agent crumb and back link follow the same order (#1091).
	for (const url of ["/agents/Aviary/settings", "/agents/Aviary/tasks"]) {
		await goto(url);
		await expect
			.element(breadcrumb().getByRole("link", { name: "Aviary" }))
			.toHaveAttribute("href", "/agents/Aviary/projects");
		await expect
			.element(page.getByTestId("settings-back"))
			.toHaveAttribute("href", "/agents/Aviary/projects");
	}
});
