import { expect, test } from "@playwright/test";
import {
	CHAT_AGENT,
	chatMessage,
	MAIN_SESSION,
} from "../src/scenarios/data/chat";
import { mockMCP, setAuthToken } from "./helpers/mockMCP";

// The rest of the chat scenarios are component tests in
// web/src/scenarios/chat.component.test.ts. This one stays a Playwright
// spec: it follows a link into a real popup page.

test("links in chat messages open in a new tab", async ({ page, context }) => {
	await setAuthToken(page);
	await mockMCP(page, {
		agent_list: [CHAT_AGENT],
		session_list: [MAIN_SESSION],
		config_validate: [],
		session_messages: [
			chatMessage(
				"m1",
				"user",
				"read https://example.com/user please",
				"2026-03-12T12:00:00Z",
			),
			chatMessage(
				"m2",
				"assistant",
				"See [the docs](https://example.com/docs) or https://example.com/bare",
				"2026-03-12T12:00:01Z",
			),
		],
	});
	await context.route("https://example.com/**", (route) =>
		route.fulfill({ contentType: "text/html", body: "<p>external</p>" }),
	);
	await page.goto("/agents/assistant/chat");

	const links = [
		page.getByTestId("chat-user-message").getByRole("link", {
			name: "https://example.com/user",
		}),
		page.getByRole("link", { name: "the docs" }),
		page.getByRole("link", { name: "https://example.com/bare" }),
	];
	for (const link of links) {
		await expect(link).toHaveAttribute("target", "_blank");
		await expect(link).toHaveAttribute("rel", "noopener noreferrer");
	}

	const chatURL = page.url();
	const popup = context.waitForEvent("page");
	await links[1].click();
	await expect((await popup).locator("p")).toHaveText("external");
	expect(page.url()).toBe(chatURL);
});
