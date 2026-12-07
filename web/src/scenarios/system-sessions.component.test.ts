import { expect, test } from "vitest";
import { page } from "vitest/browser";
import { currentURL, renderApp } from "../component-test/app";
import { expectCount } from "../component-test/assertions";
import { declarePages } from "../component-test/routes";
import {
	mockMCP,
	routeWebSocket,
	type ToolFixtures,
	type WebSocketRoute,
} from "../component-test/server";
import { chooseValue, expectValue } from "./helpers/select";
import { systemList } from "./helpers/sidebar";

// System → Sessions (/system/sessions, SettingsSessionsTab.vue) (#1673).

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/SettingsView.vue"));

interface Session {
	id: string;
	agent_id: string;
	name: string;
	title?: string;
	deletable: boolean;
	is_processing: boolean;
	updated_at: string;
}

const now = new Date().toISOString();

function session(
	agent: string,
	id: string,
	extra: Partial<Session> = {},
): Session {
	return {
		id,
		agent_id: agent,
		name: id,
		deletable: true,
		is_processing: false,
		updated_at: now,
		...extra,
	};
}

function mainChat(agent: string): Session {
	return session(agent, `${agent}_main`, { name: "main", deletable: false });
}

interface Calls {
	list: string[];
	create: string[];
	remove: Array<{ agent?: unknown; session_id?: unknown }>;
	clear: Array<{ agent?: unknown; session_id?: unknown }>;
	stop: Array<{ agent?: unknown; session_id?: unknown }>;
}

/**
 * Mocks a server with two agents and in-memory sessions per agent. The
 * returned `calls` records each session tool call; `overrides` replace the
 * default handlers.
 */
function mockSessions(
	store: Record<string, Session[]>,
	overrides: ToolFixtures = {},
	holdCreate: (calls: Calls) => Promise<void> = async () => {},
) {
	const calls: Calls = {
		list: [],
		create: [],
		remove: [],
		clear: [],
		stop: [],
	};
	let created = 0;
	mockMCP({
		config_get: {
			server: { port: 16677 },
			agents: [
				{ name: "assistant", model: "anthropic/claude-sonnet-4-5" },
				{ name: "helper", model: "openai/gpt-5" },
			],
			models: { providers: {}, defaults: { model: "", fallbacks: [] } },
		},
		agent_list: [
			{ id: "assistant", name: "assistant", model: "", state: "idle" },
			{ id: "helper", name: "helper", model: "", state: "idle" },
		],
		// The Skills page, which one test visits.
		coding_skills_list: {
			version: "",
			source: "",
			release: false,
			clis: [],
			skills: [],
			outdated: 0,
		},
		session_list: (args?: Record<string, unknown>) => {
			const agent = String(args?.agent ?? "");
			calls.list.push(agent);
			return store[agent] ?? [];
		},
		session_create: async (args?: Record<string, unknown>) => {
			const agent = String(args?.agent ?? "");
			calls.create.push(agent);
			await holdCreate(calls);
			created += 1;
			const s = session(agent, `sess_new_${created}`);
			store[agent] = [...(store[agent] ?? []), s];
			return s;
		},
		session_remove: (args?: Record<string, unknown>) => {
			calls.remove.push({ ...args });
			const agent = String(args?.agent ?? "");
			store[agent] = (store[agent] ?? []).filter(
				(s) => s.id !== args?.session_id,
			);
			return "removed";
		},
		session_clear: (args?: Record<string, unknown>) => {
			calls.clear.push({ ...args });
			return "cleared";
		},
		session_stop: (args?: Record<string, unknown>) => {
			calls.stop.push({ ...args });
			for (const s of store[String(args?.agent ?? "")] ?? [])
				if (s.id === args?.session_id) s.is_processing = false;
			return "stopped";
		},
		...overrides,
	});
	return calls;
}

function sessionsCard() {
	return page
		.locator("section")
		.filter({ has: page.getByRole("heading", { name: "Sessions" }) });
}

function agentPicker() {
	return sessionsCard().getByLabelText("Agent");
}

function rows() {
	return sessionsCard().locator("tbody tr");
}

function row(name: string) {
	return rows().filter({
		has: page.getByRole("cell", { name, exact: true }),
	});
}

/** Waits until the rows' first cells read `expected`, in order, as
 * Playwright's toHaveText with an array. */
async function expectFirstCells(expected: string[]) {
	await expect
		.poll(() =>
			rows()
				.locator("td:first-child")
				.elements()
				.map((el) => (el.textContent ?? "").replace(/\s+/g, " ").trim()),
		)
		.toEqual(expected);
}

test("selects the first agent and reloads the table when switching agents", async () => {
	const calls = mockSessions({
		assistant: [
			mainChat("assistant"),
			session("assistant", "a1", { title: "Alpha" }),
		],
		helper: [session("helper", "h1", { title: "Helper chat" })],
	});
	await renderApp("/system/sessions");

	await expectValue(agentPicker(), "assistant");
	await expectFirstCells(["Main Chat", "Alpha"]);
	expect(calls.list).toContain("assistant");

	await chooseValue(agentPicker(), "helper");
	await expectFirstCells(["Helper chat"]);
	expect(calls.list).toContain("helper");
});

test("Create Session adds a New chat row, once per click", async () => {
	// Once armed, each create waits for the next one, so the second of two
	// quick clicks lands while the first create is still running.
	let pair: { arrived: number; both: Promise<void>; go: () => void } | null =
		null;
	const calls = mockSessions(
		{ assistant: [mainChat("assistant")], helper: [] },
		{},
		async () => {
			if (!pair) return;
			pair.arrived += 1;
			if (pair.arrived === 2) pair.go();
			await pair.both;
		},
	);
	await renderApp("/system/sessions");
	await expectCount(rows(), 1);

	const create = sessionsCard().getByRole("button", {
		name: "+ Create Session",
	});
	await create.click();
	await expectCount(rows(), 2);
	await expectCount(row("New chat"), 1);
	expect(calls.create).toEqual(["assistant"]);

	let go: () => void = () => {};
	const both = new Promise<void>((r) => {
		go = r;
	});
	pair = { arrived: 0, both, go };
	await create.click();
	await expect.poll(() => calls.create).toHaveLength(2);
	await expect.element(create).toBeEnabled();
	await create.click();
	await expect.poll(() => calls.create).toHaveLength(3);
	await expectCount(rows(), 4);
	await expectCount(row("New chat"), 3);
	expect(calls.create).toEqual(["assistant", "assistant", "assistant"]);
});

test("Main Chat is cleared and other chats are removed, and Cancel changes nothing", async () => {
	const calls = mockSessions({
		assistant: [
			mainChat("assistant"),
			session("assistant", "a1", { title: "Alpha" }),
		],
		helper: [],
	});
	await renderApp("/system/sessions");
	const dialog = page.getByRole("alertdialog");

	// Main Chat is not deletable, so it offers Clear.
	const main = row("Main Chat");
	await main.getByRole("button", { name: "Clear" }).click();
	await expect.element(dialog).toMatchTextContent("Clear Main Chat?");
	await expect.element(dialog).toMatchTextContent("The chat itself stays.");
	await dialog.getByRole("button", { name: "Cancel" }).click();
	await expectCount(dialog, 0);
	expect(calls.clear).toEqual([]);

	await main.getByRole("button", { name: "Clear" }).click();
	await dialog.getByRole("button", { name: "Clear", exact: true }).click();
	await expectCount(dialog, 0);
	await expect
		.poll(() => calls.clear)
		.toEqual([{ agent: "assistant", session_id: "assistant_main" }]);
	await expectCount(row("Main Chat"), 1);

	// Other chats are deletable, so they offer Remove.
	const alpha = row("Alpha");
	await alpha.getByRole("button", { name: "Remove" }).click();
	await expect.element(dialog).toMatchTextContent("Remove session?");
	await expect.element(dialog).toMatchTextContent("permanently delete");
	await dialog.getByRole("button", { name: "Cancel" }).click();
	await expectCount(dialog, 0);
	expect(calls.remove).toEqual([]);
	await expectCount(rows(), 2);

	await alpha.getByRole("button", { name: "Remove" }).click();
	await dialog.getByRole("button", { name: "Remove", exact: true }).click();
	await expectCount(dialog, 0);
	expect(calls.remove).toEqual([{ agent: "assistant", session_id: "a1" }]);
	await expectFirstCells(["Main Chat"]);
	expect(calls.clear).toHaveLength(1);
});

test("Stop is enabled live by session_processing and disabled again once stopped", async () => {
	const store = {
		assistant: [session("assistant", "a1", { title: "Busy" })],
		helper: [],
	};
	const calls = mockSessions(store);
	const sockets: WebSocketRoute[] = [];
	routeWebSocket(/\/api\/ws/, (ws) => {
		sockets.push(ws);
	});
	await renderApp("/system/sessions");

	const stop = row("Busy").getByRole("button", { name: "Stop" });
	await expect.element(stop).toBeDisabled();
	await expect.poll(() => sockets.length).toBeGreaterThan(0);

	store.assistant[0].is_processing = true;
	for (const ws of sockets)
		ws.send(
			JSON.stringify({
				type: "session_processing",
				agent_id: "assistant",
				session_id: "a1",
			}),
		);
	await expect.element(stop).toBeEnabled();

	await stop.click();
	await expect.element(stop).toBeDisabled();
	expect(calls.stop).toEqual([{ agent: "assistant", session_id: "a1" }]);
});

test("leaving for Skills and coming back keeps the agent and reloads its sessions", async () => {
	const store: Record<string, Session[]> = {
		assistant: [session("assistant", "a1", { title: "Alpha" })],
		helper: [session("helper", "h1", { title: "Helper chat" })],
	};
	const calls = mockSessions(store);
	await renderApp("/system/sessions");
	await chooseValue(agentPicker(), "helper");
	await expectFirstCells(["Helper chat"]);

	await (await systemList())
		.getByRole("link", { name: "Skills", exact: true })
		.click();
	await expect.poll(currentURL).toMatch(/\/system\/skills$/);

	store.helper.push(session("helper", "h2", { title: "Arrived meanwhile" }));
	const before = calls.list.filter((a) => a === "helper").length;
	await (await systemList())
		.getByRole("link", { name: "Sessions", exact: true })
		.click();
	await expect.poll(currentURL).toMatch(/\/system\/sessions$/);

	await expectValue(agentPicker(), "helper");
	await expectFirstCells(["Helper chat", "Arrived meanwhile"]);
	expect(calls.list.filter((a) => a === "helper").length).toBeGreaterThan(
		before,
	);
});

test("an empty list says so", async () => {
	mockSessions({ assistant: [], helper: [] });
	await renderApp("/system/sessions");
	await expect
		.element(sessionsCard().getByText("No sessions found."))
		.toBeVisible();
	await expectCount(sessionsCard().locator("table"), 0);
});

test("a failing session_list shows the error and an empty table", async () => {
	mockSessions(
		{},
		{
			session_list: () => {
				throw new Error("session store unavailable");
			},
		},
	);
	await renderApp("/system/sessions");
	await expect
		.element(page.getByText("session store unavailable"))
		.toBeVisible();
	await expect
		.element(sessionsCard().getByText("No sessions found."))
		.toBeVisible();
	await expectCount(sessionsCard().locator("table"), 0);
});

test("a slow list for the previous agent does not replace the current agent's sessions", async () => {
	const store: Record<string, Session[]> = {
		assistant: [session("assistant", "a1", { title: "Alpha" })],
		helper: [session("helper", "h1", { title: "Helper chat" })],
	};
	let slow = false;
	let release: () => void = () => {};
	const held = new Promise<void>((r) => {
		release = r;
	});
	mockSessions(store, {
		session_list: async (args?: Record<string, unknown>) => {
			const agent = String(args?.agent ?? "");
			if (agent === "assistant" && slow) await held;
			return store[agent] ?? [];
		},
	});
	await renderApp("/system/sessions");
	await expectFirstCells(["Alpha"]);

	// Hold assistant's next list, refresh it, then switch to helper.
	slow = true;
	await sessionsCard()
		.getByRole("button", { name: "Refresh Sessions" })
		.click();
	await chooseValue(agentPicker(), "helper");
	await expectFirstCells(["Helper chat"]);

	release();
	// Give the stale response time to arrive and be ignored.
	await new Promise((resolve) => setTimeout(resolve, 300));
	await expectFirstCells(["Helper chat"]);
	await expectValue(agentPicker(), "helper");
});

for (const { label, width, name } of [
	{
		label: "a URL at a phone width",
		width: 375,
		name: "https://github.com/lsegal/aviary/pull/2542/files",
	},
	{
		label: "600 unbroken characters at a desktop width",
		width: 1280,
		name: "x".repeat(600),
	},
]) {
	test(`a long chat name keeps every row's actions reachable: ${label}`, async () => {
		await page.viewport(width, 812);
		mockSessions({
			assistant: [
				mainChat("assistant"),
				session("assistant", "a1", { name, is_processing: true }),
			],
			helper: [],
		});
		await renderApp("/system/sessions");
		await expectFirstCells(["Main Chat", name]);

		// The name is cut short, and its title has all of it.
		const cell = rows().locator("td:first-child").elements()[1];
		expect(cell.scrollWidth).toBeGreaterThan(cell.clientWidth);
		expect(cell.clientWidth).toBeGreaterThan(80);
		expect(cell.getAttribute("title")).toBe(name);

		// Scroll the table as a user can: an overflow-hidden box would also
		// move when scrolled from script.
		const box = sessionsCard().locator("table").element()
			.parentElement as HTMLElement;
		if (box.scrollWidth > box.clientWidth)
			expect(getComputedStyle(box).overflowX).toBe("auto");
		box.scrollLeft = box.scrollWidth;
		const bounds = box.getBoundingClientRect();
		expect(bounds.right).toBeLessThanOrEqual(width);
		const buttons = rows().getByRole("button").elements();
		expect(buttons).toHaveLength(4);
		for (const button of buttons) {
			const rect = button.getBoundingClientRect();
			expect(rect.left).toBeGreaterThanOrEqual(bounds.left);
			expect(rect.right).toBeLessThanOrEqual(bounds.right);
		}
	});
}
