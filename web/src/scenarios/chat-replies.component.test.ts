import { beforeEach, describe, expect, test } from "vitest";
import { commands, type Locator, page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { normalizeText } from "../component-test/assertions";
import { declarePages } from "../component-test/routes";
import { mockMCP } from "../component-test/server";
import { chatDraftKey, setChatDraft } from "../components/chat/drafts";
import { boundingBoxOf } from "./helpers/box";

// Replies and reactions in the chat (#2639, #2656): click-revealed actions
// and the message menu with a mouse, and swipe-to-reply and hold-for-menu
// on a real touch screen.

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
	const stored = () => storedMessages(proposal);
	const sent: Record<string, unknown>[] = [];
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
		session_messages: () => [...stored(), ...sent],
		config_get: { chat: {} },
		config_validate: [],
		agent_run: (args?: Record<string, unknown>) => {
			runs.push(args ?? {});
			// The server stores each sent message, with the one it quotes.
			const quoted = [...stored(), ...sent].find(
				(m) => m.id === args?.reply_to,
			);
			sent.push({
				id: `sent${sent.length + 1}`,
				session_id: "s1",
				role: "user",
				content: String(args?.message ?? ""),
				timestamp: "2026-03-12T12:01:00Z",
				reply_to: quoted
					? {
							id: quoted.id,
							role: quoted.role,
							sender: quoted.role === "assistant" ? "assistant" : undefined,
							content: quoted.content,
						}
					: undefined,
			});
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

/** The chat's messages before anything is sent. */
function storedMessages(proposal: { reactions: Reaction[] }) {
	return [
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
	];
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
	const actions = () =>
		page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-actions");
	const opacity = () =>
		getComputedStyle(actions().element()).getPropertyValue("opacity");

	test("clicking a message shows its Reply and menu buttons", async () => {
		await openChat();
		expect(opacity()).toBe("0");
		await proposalRow().hover();
		expect(opacity()).toBe("0");
		await page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-content")
			.click();
		await expect.poll(opacity).toBe("1");
		const row = await boundingBoxOf(proposalRow());
		const more = await boundingBoxOf(
			page
				.getByTestId("chat-assistant-message")
				.getByTestId("chat-message-more"),
		);
		const reply = await boundingBoxOf(
			page
				.getByTestId("chat-assistant-message")
				.getByTestId("chat-message-reply"),
		);
		const bubble = await boundingBoxOf(
			page
				.getByTestId("chat-assistant-message")
				.getByTestId("chat-message-bubble"),
		);
		// The actions sit on the message's right, Reply first.
		expect(reply.left).toBeGreaterThanOrEqual(bubble.right);
		expect(more.left).toBeGreaterThan(reply.left);
		expect(more.right).toBeLessThanOrEqual(row.right);

		await commands.keyPress("Escape");
		await expect.poll(opacity).toBe("0");
	});

	test("a reply previews in the composer and sends reply_to", async () => {
		const { runs } = await openChat();
		await proposalRow().click();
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
		await expect.poll(opacity).toBe("0");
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

	test("replying to your own message previews it as replying to you (#2685)", async () => {
		const { runs } = await openChat();
		const own = page.getByTestId("chat-user-message");
		await own.getByTestId("chat-message-content").click();
		await own.getByTestId("chat-message-reply").click();
		const preview = page.getByTestId("chat-reply-preview");
		await expectText(preview, "Replying to you");
		await expectText(preview, "Draft a release plan");
		// A thin border all around, not a thick bar down the left edge.
		const style = getComputedStyle(preview.element());
		expect(style.borderLeftWidth).toBe("1px");
		expect(style.borderLeftWidth).toBe(style.borderTopWidth);
		await commands.keyType("Add a rollback step");
		await commands.keyPress("Enter");
		await expect.poll(() => runs.length).toBe(1);
		expect(runs[0]).toMatchObject({
			message: "Add a rollback step",
			reply_to: "u1",
		});
		const quote = page.getByTestId("chat-reply-quote-jump").first();
		await expect.element(quote).toBeVisible();
		expect(getComputedStyle(quote.element()).borderLeftWidth).toBe("1px");
		await expectText(
			page.getByTestId("chat-reply-quote-label").first(),
			"You replied to yourself",
		);
	});

	test("the menu button offers reactions and the message actions", async () => {
		const { reacts } = await openChat();
		await proposalRow().click();
		await page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-more")
			.click();
		const menu = page.getByTestId("chat-message-menu");
		await expect.element(menu).toBeVisible();
		expect(
			menu
				.getByRole("menuitem")
				.elements()
				.map((el) => normalizeText(el.textContent ?? "")),
		).toEqual(["Reply", "Copy"]);
		await expect.element(page.getByTestId("chat-reaction-bar")).toBeVisible();
		await page.getByRole("menuitem", { name: "React with ❌" }).click();
		await expect.poll(() => reacts.length).toBe(1);
		expect(reacts[0]).toMatchObject({ message_id: "a1", emoji: "❌" });
		await expect.element(menu).not.toBeInTheDocument();
		await expect.poll(opacity).toBe("0");
		await expect
			.poll(() =>
				page
					.getByTestId("chat-reaction-chip")
					.elements()
					.map((el) => el.getAttribute("data-emoji")),
			)
			.toEqual(["👍", "❌"]);
	});

	test("clicking the menu button again, outside the menu, or Escape closes it", async () => {
		const { reacts } = await openChat();
		const menu = page.getByTestId("chat-message-menu");
		const more = page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-more");
		await proposalRow().click();
		await more.click();
		await expect.element(menu).toBeVisible();
		const button = await boundingBoxOf(more);
		await commands.mouseMove(button.x + 4, button.y + 4);
		await commands.mouseDown();
		await commands.mouseUp();
		await expect.element(menu).not.toBeInTheDocument();

		await more.click();
		await expect.element(menu).toBeVisible();
		const user = await boundingBoxOf(
			page.getByTestId("chat-user-message").getByTestId("chat-message-bubble"),
		);
		await commands.mouseMove(user.x + 10, user.y + 4);
		await commands.mouseDown();
		await commands.mouseUp();
		await expect.element(menu).not.toBeInTheDocument();

		await more.click();
		await expect.element(menu).toBeVisible();
		await commands.keyPress("Escape");
		await expect.element(menu).not.toBeInTheDocument();
		expect(reacts).toHaveLength(0);
	});

	test("holding the mouse button opens the menu without selecting text", async () => {
		await openChat();
		const box = await boundingBoxOf(
			page
				.getByTestId("chat-assistant-message")
				.getByTestId("chat-message-content"),
		);
		await commands.mouseMove(box.x + 10, box.y + box.height / 2);
		await commands.mouseDown();
		await new Promise((resolve) => setTimeout(resolve, 650));
		await expect.element(page.getByTestId("chat-message-menu")).toBeVisible();
		await commands.mouseUp();
		expect(window.getSelection()?.toString() ?? "").toBe("");
		await expect.element(page.getByTestId("chat-message-menu")).toBeVisible();
		await page.getByTestId("chat-message-menu-reply").click();
		await expectText(
			page.getByTestId("chat-reply-preview"),
			"Replying to assistant",
		);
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
		await proposalRow().click();
		await message.getByTestId("chat-message-more").click();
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

	test("holding a message opens the reaction bar above it and the menu below, led by Reply", async () => {
		const { reacts } = await openChat();
		const box = await boundingBoxOf(proposalRow());
		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		const bar = page.getByTestId("chat-reaction-bar");
		const menu = page.getByTestId("chat-message-menu");
		await expect.element(bar).toBeVisible();
		await expect.element(menu).toBeVisible();
		expect(window.getSelection()?.toString() ?? "").toBe("");
		// The press is over, so the row no longer keeps the callout away.
		expect(
			getComputedStyle(proposalRow().element()).getPropertyValue(
				"-webkit-touch-callout",
			) || "default",
		).not.toBe("none");
		expect((await boundingBoxOf(bar)).bottom).toBeLessThanOrEqual(box.top);
		expect((await boundingBoxOf(menu)).top).toBeGreaterThanOrEqual(box.bottom);
		expect(
			normalizeText(
				menu.getByRole("menuitem").first().element().textContent ?? "",
			),
		).toBe("Reply");
		await expect.element(bar.getByTestId("chat-reaction-more")).toBeVisible();
		await bar.getByRole("menuitem", { name: "React with ✅" }).click();
		await expect.poll(() => reacts.length).toBe(1);
		expect(reacts[0]).toMatchObject({ emoji: "✅" });
		await expect.element(menu).not.toBeInTheDocument();

		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		await page.getByTestId("chat-message-menu-reply").click();
		await expectText(
			page.getByTestId("chat-reply-preview"),
			"Replying to assistant",
		);
	});

	test("dragging across a message's text selects it instead of opening the menu (#2688)", async () => {
		await openChat();
		for (const role of ["chat-assistant-message", "chat-user-message"]) {
			window.getSelection()?.removeAllRanges();
			const content = page
				.getByTestId(role)
				.getByTestId("chat-message-content");
			const row = page.getByTestId(role).getByTestId("chat-message-row");
			expect(getComputedStyle(content.element()).userSelect).not.toBe("none");
			expect(getComputedStyle(row.element()).userSelect).not.toBe("none");
			// From near the end of the first line's text to its start.
			const range = document.createRange();
			range.selectNodeContents(content.element());
			const line = range.getClientRects()[0];
			const y = line.top + line.height / 2;
			await commands.swipe(
				{ x: line.right - 4, y },
				{ x: line.left + 2, y },
				{ steps: 8 },
			);
			const selected = window.getSelection()?.toString() ?? "";
			expect(selected.length).toBeGreaterThan(3);
			expect(normalizeText(content.element().textContent ?? "")).toContain(
				selected.trim(),
			);
			await new Promise((resolve) => setTimeout(resolve, 650));
			expect(page.getByTestId("chat-message-menu").query()).toBeNull();
			expect(page.getByTestId("chat-reply-preview").query()).toBeNull();
		}
	});

	test("the reaction bar's + opens the full emoji picker", async () => {
		const { reacts } = await openChat();
		const box = await boundingBoxOf(proposalRow());
		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		await page.getByTestId("chat-reaction-more").click();
		await expect
			.element(page.getByTestId("chat-reaction-picker"))
			.toBeVisible();
		await page.getByRole("menuitem", { name: "React with 🚀" }).click();
		await expect.poll(() => reacts.length).toBe(1);
		expect(reacts[0]).toMatchObject({ emoji: "🚀" });
	});

	test("tapping outside the menu closes it", async () => {
		await openChat();
		const box = await boundingBoxOf(proposalRow());
		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		await expect.element(page.getByTestId("chat-message-menu")).toBeVisible();
		await commands.tap(5, 5);
		await expect
			.element(page.getByTestId("chat-message-menu"))
			.not.toBeInTheDocument();
	});

	test("the tap that closes the menu adds no reaction and reaches nothing under it", async () => {
		const { reacts, runs } = await openChat();
		const menu = page.getByTestId("chat-message-menu");
		const box = await boundingBoxOf(proposalRow());
		const hold = () =>
			commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		const composer = page.getByLabelText("Message", { exact: true });

		// On the composer: the menu closes and the composer keeps its blur.
		await hold();
		await expect.element(menu).toBeVisible();
		const field = await boundingBoxOf(composer);
		await commands.tap(field.x + 20, field.y + field.height / 2);
		await expect.element(menu).not.toBeInTheDocument();
		await new Promise((resolve) => setTimeout(resolve, 300));
		expect(document.activeElement).not.toBe(composer.element());

		// On the held message itself, which rises over the backdrop.
		await hold();
		await expect.element(menu).toBeVisible();
		await commands.tap(box.x + 40, box.y + box.height / 2);
		await expect.element(menu).not.toBeInTheDocument();

		expect(reacts).toHaveLength(0);
		expect(runs).toHaveLength(0);
		expect(page.getByTestId("chat-reply-preview").query()).toBeNull();
		expect(
			page
				.getByTestId("chat-reaction-chip")
				.elements()
				.map((el) => el.getAttribute("data-emoji")),
		).toEqual(["👍"]);
	});

	test("scrolling the chat closes the menu", async () => {
		await openChat();
		const box = await boundingBoxOf(proposalRow());
		await commands.longPress(box.x + 40, box.y + box.height / 2, 650);
		await expect.element(page.getByTestId("chat-message-menu")).toBeVisible();
		page
			.getByTestId("chat-messages")
			.element()
			.dispatchEvent(new Event("scroll"));
		await expect
			.element(page.getByTestId("chat-message-menu"))
			.not.toBeInTheDocument();
	});

	test("the hover actions stay hidden on a touch screen", async () => {
		await openChat();
		const actions = page
			.getByTestId("chat-assistant-message")
			.getByTestId("chat-message-actions");
		expect(getComputedStyle(actions.element()).display).toBe("none");
	});
});

// The reactions pill hangs off the bubble's bottom-right corner, where the
// footer's time and model end, so the bubble keeps room for it (#2726).
describe("the reactions pill and the footer", () => {
	const several: Reaction[] = [
		{ emoji: "😢", by: "user" },
		{ emoji: "🫂", by: "agent" },
		{ emoji: "👍", by: "agent" },
		{ emoji: "👍", by: "user" },
		{ emoji: "🎉", by: "user" },
	];

	async function openReactedChat(reactions: Reaction[]) {
		mockMCP({
			agent_list: [
				{ id: "a1", name: "assistant", model: "x/y", state: "idle" },
			],
			session_list: [
				{
					id: "s1",
					agent_id: "a1",
					name: "main",
					created_at: "2026-03-12T12:00:00Z",
				},
			],
			session_messages: [
				{
					id: "u1",
					session_id: "s1",
					role: "user",
					content: "ok",
					reactions,
					timestamp: "2026-03-12T12:00:00Z",
				},
				{
					id: "a1",
					session_id: "s1",
					role: "assistant",
					content: "Done.",
					model: "claude/opus",
					reactions,
					timestamp: "2026-03-12T12:00:01Z",
				},
			],
			config_get: { chat: {} },
			config_validate: [],
		});
		await renderApp("/agents/assistant/chat");
		await expect
			.poll(() => page.getByTestId("chat-message-reactions").elements().length)
			.toBe(2);
	}

	for (const [width, height] of [
		[1280, 800],
		[390, 844],
	]) {
		for (const [label, reactions] of [
			["one reaction", [{ emoji: "😢", by: "user" }]],
			["several reactions", several],
		] as const) {
			test(`clears the time and model at ${width}px with ${label}`, async () => {
				await page.viewport(width, height);
				await openReactedChat([...reactions]);
				for (const role of ["user", "assistant"]) {
					const message = page.getByTestId(`chat-${role}-message`);
					const bubble = await boundingBoxOf(
						message.getByTestId("chat-message-bubble"),
					);
					const footer = await boundingBoxOf(
						message.getByTestId("chat-message-footer"),
					);
					const pill = await boundingBoxOf(
						message.getByTestId("chat-message-reactions"),
					);
					// Both end at the bubble's right, so only the gap keeps them apart.
					expect(Math.abs(footer.right - bubble.right)).toBeLessThan(24);
					expect(footer.bottom).toBeLessThanOrEqual(pill.top);
					// The pill stays anchored over the bubble's bottom-right corner.
					expect(pill.top).toBeLessThan(bubble.bottom);
					expect(pill.bottom).toBeGreaterThan(bubble.bottom);
					expect(Math.abs(pill.right - bubble.right)).toBeLessThanOrEqual(12);
				}
				expect(
					normalizeText(
						page
							.getByTestId("chat-assistant-message")
							.getByTestId("chat-message-footer")
							.element().textContent ?? "",
					),
				).toContain("claude/opus");
			});
		}
	}
});
