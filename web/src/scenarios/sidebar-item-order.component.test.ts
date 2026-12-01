import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { commands, type Locator, page } from "vitest/browser";
import { currentURL, reload, renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import { mockMCP, requestLog } from "../component-test/server";
import { useSidebarOrder } from "../composables/useSidebarOrder";

// The pages this file renders (see component-test/routes.ts).
declarePages(
	() => import("../views/ChatView.vue"),
	() => import("../views/TaskView.vue"),
);

// Reordering the items inside a sidebar section (#2102): dragging with the
// mouse or, after a long press, on touch; Alt+Up/Down and the "…" menu's
// Move up/Move down; the order persisting on the server; new and deleted
// items; and Reset order.
//
// The order lives in module state, read from this browser's copy when the
// module loads and from the server's on first use; it outlasts a test and
// reload(), so each test clears it.

const ORDER_KEY = "aviary.sidebar.order";
const ENDPOINT = "/api/preferences/sidebar-order";

let tasks: string[] = [];

function mockAgent(names: string[]) {
	tasks = names;
	mockMCP({
		agent_list: [
			{ id: "assistant", name: "assistant", model: "x/y", state: "idle" },
		],
		job_list: [],
		session_list: [],
		config_validate: [],
		config_get: () => ({
			agents: [
				{
					name: "assistant",
					model: "x/y",
					tasks: tasks.map((name) => ({
						name,
						schedule: "0 9 * * *",
						prompt: "hi",
					})),
					channels: [
						{ type: "slack", id: "alpha" },
						{ type: "slack", id: "beta" },
						{ type: "slack", id: "gamma" },
					],
				},
			],
		}),
	});
}

function taskList(): Locator {
	return page.getByTestId("sidebar-tasks");
}

function taskRow(name: string): Locator {
	return taskList().locator(`[data-testid="task-row"][data-task="${name}"]`);
}

function taskLink(name: string): Locator {
	return taskRow(name).getByTestId("sidebar-item-link");
}

async function taskOrder(): Promise<string[]> {
	await expect.element(taskList()).toBeVisible();
	return taskList()
		.locator('[data-testid="task-row"]')
		.elements()
		.map((el) => el.getAttribute("data-task") ?? "");
}

async function channelOrder(): Promise<string[]> {
	const list = page.getByTestId("sidebar-channels");
	await expect.element(list).toBeVisible();
	return list
		.locator('[data-testid="channel-row"]')
		.elements()
		.map((el) => el.getAttribute("data-channel") ?? "");
}

function box(loc: Locator): DOMRect {
	return loc.element().getBoundingClientRect();
}

function puts() {
	return requestLog()
		.filter((r) => r.url.endsWith(ENDPOINT) && r.method === "PUT")
		.map((r) => JSON.parse(r.body ?? "{}"));
}

/** Opens a row's "…" menu from the keyboard; the button only shows on
 * hover or focus. */
async function openMenu(row: Locator) {
	const button = row.getByRole("button", { name: /More options for/ });
	(button.element() as HTMLElement).focus();
	await commands.keyPress("Enter");
	await expect.element(page.getByRole("menu")).toBeVisible();
}

beforeEach(async () => {
	await page.viewport(1280, 900);
});

afterEach(() => {
	useSidebarOrder().order.value = {};
	localStorage.removeItem(ORDER_KEY);
});

test("a task drags into place with the mouse, with a drop line, and a plain click still opens it", async () => {
	mockAgent(["one", "two", "three", "four"]);
	await renderApp("/agents/assistant/chat");
	expect(await taskOrder()).toEqual(["one", "two", "three", "four"]);
	const before = currentURL();

	const from = box(taskLink("three"));
	const to = box(taskLink("one"));
	await commands.mouseMove(from.x + 20, from.y + from.height / 2);
	await commands.mouseDown();
	await commands.mouseMove(from.x + 20, to.y + 2, 10);
	// A line marks the landing spot while the row follows the pointer.
	await expect
		.element(taskList().locator('[data-indicator="line"]'))
		.toBeVisible();
	expect(taskRow("three").element().closest("li")?.style.transform).toMatch(
		/translateY\(-/,
	);
	await commands.mouseUp();

	await expect.poll(taskOrder).toEqual(["three", "one", "two", "four"]);
	// Ending the drag over a link doesn't open it.
	expect(currentURL()).toBe(before);
	expect(puts().at(-1)).toEqual({
		section: "tasks:assistant",
		order: ["three", "one", "two", "four"],
	});

	// A click without movement still navigates.
	await taskLink("two").click();
	await expect.poll(currentURL).toBe("/agents/assistant/tasks/two");
});

test("Alt+Up/Down and the menu move a channel, announced to screen readers", async () => {
	mockAgent(["one"]);
	await renderApp("/agents/assistant/chat");
	expect(await channelOrder()).toEqual(["alpha", "beta", "gamma"]);
	const status = page
		.getByTestId("sidebar-channels")
		.getByTestId("sidebar-order-status");

	const alpha = page
		.getByTestId("sidebar-channels")
		.locator('[data-channel="alpha"]')
		.getByTestId("sidebar-item-link");
	(alpha.element() as HTMLElement).focus();
	await commands.keyPress("Alt+ArrowDown");
	await expect.poll(channelOrder).toEqual(["beta", "alpha", "gamma"]);
	await expect
		.element(status)
		.toHaveTextContent("alpha moved to position 2 of 3");
	// Focus stays on the moved row, so the key repeats.
	await expect.element(alpha).toHaveFocus();
	await commands.keyPress("Alt+ArrowDown");
	await expect.poll(channelOrder).toEqual(["beta", "gamma", "alpha"]);
	// Plain arrows leave the order alone.
	await commands.keyPress("ArrowUp");
	expect(await channelOrder()).toEqual(["beta", "gamma", "alpha"]);

	const gammaRow = page
		.getByTestId("sidebar-channels")
		.locator('[data-channel="gamma"]');
	await openMenu(gammaRow);
	await page.getByRole("menuitem", { name: "Move up" }).click();
	await expect.poll(channelOrder).toEqual(["gamma", "beta", "alpha"]);
	await expect
		.element(status)
		.toHaveTextContent("gamma moved to position 1 of 3");

	// The first row can't move up.
	await openMenu(gammaRow);
	await expect
		.element(page.getByRole("menuitem", { name: "Move up" }))
		.toHaveAttribute("data-disabled");
	await commands.keyPress("Escape");
});

test("the order persists on the server; new items take their default place and deleted ones drop out", async () => {
	mockAgent(["one", "two", "three"]);
	await renderApp("/agents/assistant/chat");
	(taskLink("one").element() as HTMLElement).focus();
	await commands.keyPress("Alt+ArrowDown");
	await commands.keyPress("Alt+ArrowDown");
	await expect.poll(taskOrder).toEqual(["two", "three", "one"]);

	// Another device reads the server's copy. reload() keeps the module's
	// copy, so check the server holds the same order.
	const server = await (await fetch(ENDPOINT)).json();
	expect(server).toEqual({ "tasks:assistant": ["two", "three", "one"] });
	localStorage.removeItem(ORDER_KEY);
	await reload();
	await expect.poll(taskOrder).toEqual(["two", "three", "one"]);

	// A new task lands after the one before it by default; a deleted one
	// drops out, and the rest keep the user's order.
	tasks = ["one", "three", "four"];
	await reload();
	await expect.poll(taskOrder).toEqual(["three", "four", "one"]);

	// The next save forgets the deleted task.
	(taskLink("one").element() as HTMLElement).focus();
	await commands.keyPress("Alt+ArrowUp");
	await expect.poll(taskOrder).toEqual(["three", "one", "four"]);
	expect(puts().at(-1)).toEqual({
		section: "tasks:assistant",
		order: ["three", "one", "four"],
	});
});

test("Reset order restores a section's default order", async () => {
	mockAgent(["one", "two", "three"]);
	await renderApp("/agents/assistant/chat");
	await openMenu(taskRow("two"));
	// Reset shows only once the section has an order of its own.
	await expect
		.element(page.getByRole("menuitem", { name: "Reset order" }))
		.not.toBeInTheDocument();
	await page.getByRole("menuitem", { name: "Move up" }).click();
	await expect.poll(taskOrder).toEqual(["two", "one", "three"]);
	// The channels keep their own order.
	expect(await channelOrder()).toEqual(["alpha", "beta", "gamma"]);

	await openMenu(taskRow("three"));
	await page.getByRole("menuitem", { name: "Reset order" }).click();
	await expect.poll(taskOrder).toEqual(["one", "two", "three"]);
	expect(puts().at(-1)).toEqual({ section: "tasks:assistant", order: [] });
	expect(await (await fetch(ENDPOINT)).json()).toEqual({});
	expect(JSON.parse(localStorage.getItem(ORDER_KEY) ?? "{}")).toEqual({});
});

test("More shows the rest of the items in the custom order", async () => {
	mockAgent(["a", "b", "c", "d", "e", "f", "g"]);
	await renderApp("/agents/assistant/chat");
	expect(await taskOrder()).toEqual(["a", "b", "c", "d", "e"]);

	// Moving a row past the fold opens More so it stays in view.
	await openMenu(taskRow("e"));
	await page.getByRole("menuitem", { name: "Move down" }).click();
	await expect.poll(taskOrder).toEqual(["a", "b", "c", "d", "f", "e", "g"]);
	await page.getByTestId("sidebar-tasks-more").click();
	await expect.poll(taskOrder).toEqual(["a", "b", "c", "d", "f"]);
	await page.getByTestId("sidebar-tasks-more").click();
	await expect.poll(taskOrder).toEqual(["a", "b", "c", "d", "f", "e", "g"]);
});

describe("on touch", () => {
	test("a long press picks a task up; a swipe scrolls and a tap opens it", async () => {
		await commands.setTouch(true);
		mockAgent(["one", "two", "three", "four"]);
		await renderApp("/agents/assistant/chat");
		const point = (name: string) => {
			const b = box(taskLink(name));
			return { x: b.x + 20, y: b.y + b.height / 2 };
		};

		// A quick swipe over the rows moves nothing.
		await commands.swipe(point("three"), point("one"), { steps: 6 });
		expect(await taskOrder()).toEqual(["one", "two", "three", "four"]);

		taskRow("two").element().scrollIntoView({ block: "center" });
		const from = point("three");
		const to = point("one");
		await commands.longPress(from.x, from.y, 500, true);
		const indicator = taskList().locator('[data-indicator="line"]');
		await expect.element(indicator).toBeVisible();
		await commands.swipe(
			from,
			{ x: to.x, y: to.y - 4 },
			{ steps: 8, started: true },
		);
		await expect.element(indicator).not.toBeInTheDocument();
		await expect.poll(taskOrder).toEqual(["three", "one", "two", "four"]);
		expect(currentURL()).toBe("/agents/assistant/chat");

		// Let the swipe's fling settle before tapping.
		const scroller = page.getByTestId("sidebar-nav").element();
		let last = -1;
		await expect
			.poll(() => {
				const settled = scroller.scrollTop === last;
				last = scroller.scrollTop;
				return settled;
			})
			.toBe(true);
		const tap = point("two");
		await commands.tap(tap.x, tap.y);
		await expect.poll(currentURL).toBe("/agents/assistant/tasks/two");
	});
});
