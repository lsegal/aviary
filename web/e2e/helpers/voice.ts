import { expect, type Page } from "@playwright/test";
import { chatMocks } from "./chatMocks";
import { mockMCP, setAuthToken } from "./mockMCP";

/** Opens an agent's chat and returns the composer and its controls. */
export async function openChat(page: Page, runs: unknown[] = []) {
	await setAuthToken(page);
	await mockMCP(page, chatMocks(runs));
	await page.goto("/agents/assistant/chat");
	const composer = page.getByTestId("chat-composer");
	await expect(composer).toBeVisible();
	return {
		composer,
		mic: composer.getByTestId("voice-button"),
		send: composer.getByRole("button", { name: "Send message" }),
		input: composer.getByPlaceholder("Describe a task or ask a question"),
	};
}
