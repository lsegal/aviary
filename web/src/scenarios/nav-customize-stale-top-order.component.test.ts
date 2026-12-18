import { beforeEach, describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { route } from "../component-test/server";
import { mobileRowKeys, mockAgents } from "./helpers/navCustomize";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/ChatView.vue"));

// Customizing the navigation (#1003): a top-row order saved before #1015 is
// dropped from the server's copy and this browser's. In its own file
// because the preferences module reads the server only on first use, which
// module state keeps for the whole file.

describe("the top row", () => {
	beforeEach(async () => {
		await page.viewport(390, 844);
	});

	test("drops a saved top-button order in favor of the Pages order", async () => {
		mockAgents(["assistant", "coder"]);
		// Saved before the top row followed the Pages order (#1015).
		let saved: {
			order: Record<string, string[]>;
			hidden: Record<string, string[]>;
		} = {
			order: {
				agentPages: ["tasks", "chat"],
				top: ["system", "agent:coder", "agent:assistant"],
			},
			hidden: { agentPages: ["files"], top: ["agent:coder"] },
		};
		const puts: unknown[] = [];
		route("/api/preferences/navigation", async (r) => {
			if (r.request().method() === "PUT") {
				// The server saves only the lists a PUT names (#2974).
				const change = r.request().postDataJSON();
				puts.push(change);
				const merge = (
					lists: Record<string, string[]>,
					changed: Record<string, string[]> = {},
				) => {
					const out = { ...lists, ...changed };
					for (const [list, keys] of Object.entries(out))
						if (!keys.length) delete out[list];
					return out;
				};
				saved = {
					order: merge(saved.order, change.order),
					hidden: merge(saved.hidden, change.hidden),
				};
			}
			await r.fulfill({
				status: 200,
				contentType: "application/json",
				body: JSON.stringify(saved),
			});
		});
		localStorage.setItem("aviary.nav.prefs", JSON.stringify(saved));
		const errors: string[] = [];
		const onError = (e: ErrorEvent) => errors.push(e.message);
		const onRejection = (e: PromiseRejectionEvent) =>
			errors.push(String(e.reason));
		window.addEventListener("error", onError);
		window.addEventListener("unhandledrejection", onRejection);

		try {
			await renderApp("/agents/assistant/chat");
			// Agents keep their configured order, and System stays last.
			await expect
				.poll(mobileRowKeys)
				.toEqual(["agent:assistant", "agent:coder", "system"]);
			// The agent's own pages still follow its saved Pages order.
			await expect
				.poll(() =>
					page
						.getByTestId("mobile-sub-nav")
						.locator("a")
						.elements()
						.map((el) => el.getAttribute("href")?.split("/").pop()),
				)
				// Settings and the hidden Files, missing from the saved order,
				// follow Scheduled Tasks as they do by default.
				.toEqual(["tasks", "settings", "chat", "projects", "channels"]);
			await expect.poll(() => puts.length).toBe(1);
			// Only the stale lists are removed from the server's copy.
			expect(puts[0]).toEqual({ order: { top: [] }, hidden: { top: [] } });
			const kept = {
				order: { agentPages: ["tasks", "chat"] },
				hidden: { agentPages: ["files"] },
			};
			await expect.poll(() => saved).toEqual(kept);
			await expect
				.poll(() =>
					JSON.parse(localStorage.getItem("aviary.nav.prefs") ?? "{}"),
				)
				.toEqual(kept);
			expect(errors).toEqual([]);
		} finally {
			window.removeEventListener("error", onError);
			window.removeEventListener("unhandledrejection", onRejection);
		}
	});
});
