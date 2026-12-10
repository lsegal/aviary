import { beforeEach, describe, expect, test } from "vitest";
import { commands, type Locator, page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { normalizeText } from "../component-test/assertions";
import { declarePages } from "../component-test/routes";
import { mockMCP } from "../component-test/server";
import { chatDraftKey, setChatDraft } from "../components/chat/drafts";
import { boundingBoxOf } from "./helpers/box";

// Replies and reactions in the chat (#2639): hover actions with a mouse,
// and swipe-to-reply and hold-to-react on a real touch screen.

declarePages(() => import("../views/ChatView.vue"));

beforeEach(() => {
	setChatDraft(chatDraftKey("assistant", "s1"), { text: "", attachments: [] });
});

interface Reaction {
	emoji: string;
	by: string;
}

/** Mocks one chat with a user message and an agent proposal. */
async function openChat() {
	const runs: Record<string, unknown>[] = [];
	const reacts: Record<string, unknown>[] = [];
	const proposal: { id: string; reactions: Reaction[] } = {
		id: "a1",
		reactions: [{ emoji: "👍", by: "agent" }],
	};
	mockMCP({
		agent_list: [{ id: "a1", name: "assistant", model: "x/y", state: "idle" }],
		session_list: [
			{
				id: "s1",
				agent_id: "a1",
				name: "main",
				created_at: "2026-03-12T12:00:00Z",
			},
		],
		session_messages: () => [
			{
				id: "u1",
				session_id: "s1",
				role: "user",
				content: "Draft a release plan",
				timestamp: "2026-03-12T12:00:00Z",
			},
			{
				id: "a1",
				session_id: "s1",
				role: "assistant",
				content: "Proposal: ship on Friday.\nThen announce it.",
				reactions: proposal.reactions,
				timestamp: "2026-03-12T12:00:01Z",
			},
		],
		config_get: { chat: {} },
		config_validate: [],
		agent_run: (args?: Record<string, unknown>) => {
			runs.push(args ?? {});
			return { stream: ["On it."], result: "" };
		},
		message_react: (args?: Record<string, unknown>) => {
			reacts.push(args ?? {});
			if (!args?.remove) {
				proposal.reactions = [
					...proposal.reactions,
					{ emoji: String(args?.emoji), by: "user" },
				];
			}
			return { message_id: "a1", reactions: proposal.reactions };
		},
	});
	await renderApp("/agents/assistant/chat");
	await expect
		.poll(() => page.getByTestId("chat-message-bubble").elements().length)
		.toBe(2);
	return { runs, reacts };
}

/** Polls until the element's text contains `text`. */
async function expectText(loc: Locator, text: string) {
	await expect
		.poll(() => normalizeText(loc.query()?.textContent ?? ""))
		.toContain(text);
}

const proposalRow = () =>
	page.getByTestId("chat-assistant-message").getByTestId("chat-message-row");

describe("with a mouse", () => {
	test("hovering a message shows its react and Reply buttons", async () => {
		await openChat();
		const actions = page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-actions");
		const opacity = () =>
			getComputedStyle(actions.element()).getPropertyValue("opacity");
		expect(opacity()).toBe("0");
		await proposalRow().hover();
		await expect.poll(opacity).toBe("1");
	});

	test("a reply previews in the composer and sends reply_to", async () => {
		const { runs } = await openChat();
		await proposalRow().hover();
		await page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-reply")
			.click();
		const preview = page.getByTestId("chat-reply-preview");
		await expectText(preview, "Replying to assistant");
		await expectText(preview, "Proposal: ship on Friday.");
		await expect
			.element(page.getByLabelText("Message", { exact: true }))
			.toHaveFocus();
		await commands.keyType("Approved");
		await commands.keyPress("Enter");
		await expect.poll(() => runs.length).toBe(1);
		expect(runs[0]).toMatchObject({ message: "Approved", reply_to: "a1" });
		await expect.element(preview).not.toBeInTheDocument();
		await expectText(
			page.getByTestId("chat-reply-quote-label").first(),
			"You replied to assistant",
		);
	});

	test("a reaction from the picker shows under the message", async () => {
		const { reacts } = await openChat();
		await proposalRow().hover();
		await page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-react")
			.click();
		await page.getByRole("menuitem", { name: "React with ❌" }).click();
		await expect.poll(() => reacts.length).toBe(1);
		expect(reacts[0]).toMatchObject({ message_id: "a1", emoji: "❌" });
		await expect
			.poll(() =>
				page
					.getByTestId("chat-reaction-chip")
					.elements()
					.map((el) => el.getAttribute("data-emoji")),
			)
			.toEqual(["👍", "❌"]);
	});

	test("reactions sit in a pill on the bubble's bottom-right corner", async () => {
		await openChat();
		const bubble = await boundingBoxOf(
			page
				.getByTestId("chat-assistant-message")
				.getByTestId("chat-message-bubble"),
		);
		const pillLoc = page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-reactions");
		const pill = await boundingBoxOf(pillLoc);
		// It overlaps the bubble's bottom edge...
		expect(pill.top).toBeLessThan(bubble.bottom);
		expect(pill.bottom).toBeGreaterThan(bubble.bottom);
		// ...at its right-hand corner.
		expect(Math.abs(pill.right - bubble.right)).toBeLessThanOrEqual(12);
		expect(pill.left).toBeGreaterThan(bubble.left);
		const style = getComputedStyle(pillLoc.element());
		expect(style.position).toBe("absolute");
		expect(style.borderTopWidth).not.toBe("0px");
		// Reactions it loaded with do not pop in.
		expect(style.animationName).toBe("none");
	});

	test("a new reaction pops in without shifting the layout", async () => {
		await openChat();
		const message = page.getByTestId("chat-assistant-message");
		const before = await boundingBoxOf(message);
		await proposalRow().hover();
		await message.getByTestId("chat-message-react").click();
		await page.getByRole("menuitem", { name: "React with 🎉" }).click();
		const chip = message.getByTestId("chat-reaction-chip").nth(1);
		await expect.element(chip).toHaveAttribute("data-emoji", "🎉");
		expect(getComputedStyle(chip.element()).animationName).not.toBe("none");
		expect(
			getComputedStyle(
				message.getByTestId("chat-reaction-chip").first().element(),
			).animationName,
		).toBe("none");
		const after = await boundingBoxOf(message);
		expect(after.height).toBe(before.height);
		expect(after.top).toBe(before.top);
	});
});

describe("on a touch screen", () => {
	beforeEach(async () => {
		await page.viewport(390, 844);
		await commands.setTouch(true);
	});

	test("swiping a message right starts a reply", async () => {
		await openChat();
		const box = await boundingBoxOf(proposalRow());
		const y = box.y + box.height / 2;
		await commands.swipe(
			{ x: box.x + 20, y },
			{ x: box.x + 120, y },
			{ steps: 6 },
		);
		await expectText(
			page.getByTestId("chat-reply-preview"),
			"Replying to assistant",
		);
	});

	test("a short swipe or a vertical drag does not reply", async () => {
		await openChat();
		const box = await boundingBoxOf(proposalRow());
		const y = box.y + box.height / 2;
		await commands.swipe(
			{ x: box.x + 20, y },
			{ x: box.x + 50, y },
			{ steps: 3 },
		);
		await commands.swipe(
			{ x: box.x + 20, y },
			{ x: box.x + 30, y: y + 80 },
			{ steps: 4 },
		);
		expect(page.getByTestId("chat-reply-preview").query()).toBeNull();
	});

	test("holding a message opens the reaction bar with Reply", async () => {
		const { reacts } = await openChat();
		const box = await boundingBoxOf(proposalRow());
		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		const bar = page.getByTestId("chat-reaction-bar");
		await expect.element(bar).toBeVisible();
		await expect
			.element(bar.getByTestId("chat-reaction-bar-reply"))
			.toBeVisible();
		await bar.getByRole("menuitem", { name: "React with ✅" }).click();
		await expect.poll(() => reacts.length).toBe(1);
		expect(reacts[0]).toMatchObject({ emoji: "✅" });

		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		await page.getByTestId("chat-reaction-bar-reply").click();
		await expectText(
			page.getByTestId("chat-reply-preview"),
			"Replying to assistant",
		);
	});

	test("the hover actions stay hidden on a touch screen", async () => {
		await openChat();
		const actions = page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-actions");
		expect(getComputedStyle(actions.element()).display).toBe("none");
	});
});
