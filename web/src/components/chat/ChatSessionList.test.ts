// @vitest-environment happy-dom
// Unit tests for the sidebar's Chats list (#2072).
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { ChatSession } from "../../stores/chatSessions";
import SidebarItemRow from "../sidebar/SidebarItemRow.vue";
import ChatSessionList from "./ChatSessionList.vue";

const fakes = vi.hoisted(() => ({
	store: null as unknown as {
		lists: Record<string, ChatSession[]>;
		sessions: (agent: string) => ChatSession[];
		load: ReturnType<typeof vi.fn>;
		forget: ReturnType<typeof vi.fn>;
		rename: ReturnType<typeof vi.fn>;
		clear: ReturnType<typeof vi.fn>;
		remove: ReturnType<typeof vi.fn>;
	},
	token: "tok" as string | null,
}));

vi.mock("../../stores/chatSessions", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../../stores/chatSessions")>();
	return { ...actual, useChatSessionsStore: () => fakes.store };
});
vi.mock("../../stores/auth", () => ({
	useAuthStore: () => ({ getToken: () => fakes.token }),
}));

class FakeWebSocket {
	static all: FakeWebSocket[] = [];
	onmessage: ((e: { data: string }) => unknown) | null = null;
	closed = false;
	constructor(public url: string) {
		FakeWebSocket.all.push(this);
	}
	close() {
		this.closed = true;
	}
	send(data: unknown) {
		this.onmessage?.({
			data: typeof data === "string" ? data : JSON.stringify(data),
		});
	}
}

// The real menu is a radix dropdown; this stand-in keeps the row's actions
// visible as plain buttons.
const MenuStub = defineComponent({
	props: ["actions", "testid", "label", "open"],
	emits: ["select", "update:open"],
	setup(props, { emit }) {
		return () =>
			h(
				"div",
				{ "data-testid": props.testid, "data-open": String(!!props.open) },
				(props.actions as { key: string; label: string }[]).map((a) =>
					h(
						"button",
						{ "data-action": a.key, onClick: () => emit("select", a.key) },
						a.label,
					),
				),
			);
	},
});

// The real dialog portals a radix alert dialog; this stand-in renders inline.
const DialogStub = defineComponent({
	props: ["open", "title", "action", "confirmLabel", "busyLabel", "testId"],
	emits: ["update:open"],
	setup(props, { slots, emit }) {
		return () =>
			props.open
				? h("div", { "data-testid": props.testId }, [
						h("h2", props.title),
						h("div", { class: "body" }, slots.default?.()),
						h(
							"button",
							{
								"data-testid": "confirm",
								onClick: async () => {
									await props.action();
									emit("update:open", false);
								},
							},
							props.confirmLabel,
						),
					])
				: null;
	},
});

const HOUR = 3_600_000;
const NOW = Date.parse("2026-12-01T12:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();

function chat(over: Partial<ChatSession> & { id: string }): ChatSession {
	return {
		agent_id: "bot",
		name: over.id,
		type: "user",
		created_at: iso(NOW - 10 * HOUR),
		deletable: true,
		...over,
	} as ChatSession;
}

function resetStore(list: ChatSession[]) {
	fakes.store = reactive({
		lists: { bot: list } as Record<string, ChatSession[]>,
		sessions(agent: string) {
			return this.lists[agent] ?? [];
		},
		load: vi.fn(async () => {}),
		forget: vi.fn(function (
			this: { lists: Record<string, ChatSession[]> },
			agent: string,
			id: string,
		) {
			fakes.store.lists[agent] = (fakes.store.lists[agent] ?? []).filter(
				(s) => s.id !== id,
			);
		}),
		rename: vi.fn(async () => {}),
		clear: vi.fn(async () => {}),
		remove: vi.fn(async (agent: string, id: string) => {
			fakes.store.lists[agent] = (fakes.store.lists[agent] ?? []).filter(
				(s) => s.id !== id,
			);
		}),
	}) as typeof fakes.store;
}

const main = () =>
	chat({ id: "m1", name: "main", type: "main", deletable: false });
const older = () =>
	chat({ id: "c-old", title: "Older", last_message_at: iso(NOW - 5 * HOUR) });
const newer = () =>
	chat({ id: "c-new", title: "Newer", last_message_at: iso(NOW - HOUR) });
const fresh = () =>
	// No messages yet: ranks by creation, between Newer and Older.
	chat({ id: "c-fresh", name: "c-fresh", created_at: iso(NOW - 2 * HOUR) });

let wrapper: VueWrapper | null = null;
let router: Router;

async function mountList(path = "/agents/bot/chat", agent = "bot") {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/", component: { render: () => null } },
			{ path: "/agents/:agent/chat", component: { render: () => null } },
			{
				path: "/agents/:agent/chat/:sessionId",
				component: { render: () => null },
			},
			{ path: "/agents/:agent/files", component: { render: () => null } },
		],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(ChatSessionList, {
		props: { agent },
		global: {
			plugins: [router],
			stubs: { SidebarItemMenu: MenuStub, ConfirmDialog: DialogStub },
		},
	});
	await flushPromises();
	return wrapper;
}

const rows = (w: VueWrapper) => w.findAll('[data-testid="chat-row"]');
const labels = (w: VueWrapper) =>
	w.findAll('[data-testid="sidebar-item-link"]').map((l) => l.text());
const row = (w: VueWrapper, id: string) =>
	w.find(`[data-testid="chat-row"][data-session="${id}"]`);
const socket = () => FakeWebSocket.all[FakeWebSocket.all.length - 1];

beforeEach(() => {
	vi.useFakeTimers({
		toFake: [
			"setTimeout",
			"clearTimeout",
			"setInterval",
			"clearInterval",
			"Date",
		],
	});
	vi.setSystemTime(NOW);
	FakeWebSocket.all = [];
	vi.stubGlobal("WebSocket", FakeWebSocket);
	fakes.token = "tok";
	resetStore([older(), fresh(), main(), newer()]);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.unstubAllGlobals();
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("ChatSessionList", () => {
	it("loads the agent's chats and lists Main Chat first, then most recent", async () => {
		const w = await mountList();
		expect(fakes.store.load).toHaveBeenCalledWith("bot");
		expect(labels(w)).toEqual(["Main Chat", "Newer", "New chat", "Older"]);
		expect(rows(w).map((r) => r.attributes("data-session"))).toEqual([
			"m1",
			"c-new",
			"c-fresh",
			"c-old",
		]);
		expect(
			w.findAll('[data-testid="sidebar-item-link"]')[1].attributes("href"),
		).toBe("/agents/bot/chat/c-new");
	});

	it("ranks a chat with no usable time last", async () => {
		resetStore([
			chat({ id: "bad", title: "Bad", created_at: "not a date" }),
			newer(),
		]);
		const w = await mountList();
		expect(labels(w)).toEqual(["Newer", "Bad"]);
	});

	it("shows the last message age and refreshes it on the clock", async () => {
		const w = await mountList();
		const meta = row(w, "c-new").find('[data-testid="chat-last-message"]');
		expect(meta.text()).toBe("1h");
		expect(meta.attributes("title")).toBe(
			new Date(NOW - HOUR).toLocaleString(),
		);
		// A chat without messages shows no time.
		expect(
			row(w, "c-fresh").find('[data-testid="chat-last-message"]').exists(),
		).toBe(false);
		vi.setSystemTime(NOW + 2 * HOUR);
		await vi.advanceTimersByTimeAsync(30_000);
		expect(
			row(w, "c-new").find('[data-testid="chat-last-message"]').text(),
		).toBe("3h");
	});

	it("logs a failed load", async () => {
		const err = vi.spyOn(console, "error").mockImplementation(() => {});
		fakes.store.load.mockRejectedValueOnce(new Error("boom"));
		await mountList();
		expect(err).toHaveBeenCalledWith("Failed to load chats", expect.any(Error));
	});

	it("reloads when the agent changes", async () => {
		const w = await mountList();
		fakes.store.load.mockClear();
		await w.setProps({ agent: "other" });
		expect(fakes.store.load).toHaveBeenCalledWith("other");
		expect(rows(w)).toHaveLength(0);
	});

	describe("active chat", () => {
		const activeIds = (w: VueWrapper) =>
			w
				.findAllComponents(SidebarItemRow)
				.filter((r) => r.props("active"))
				.map((r) => r.attributes("data-session"));

		it("selects Main Chat on the agent's chat page", async () => {
			expect(activeIds(await mountList("/agents/bot/chat/"))).toEqual(["m1"]);
		});

		it("selects the chat in the route", async () => {
			expect(activeIds(await mountList("/agents/bot/chat/c-old"))).toEqual([
				"c-old",
			]);
		});

		it("selects nothing on other pages", async () => {
			expect(activeIds(await mountList("/agents/bot/files"))).toEqual([]);
			wrapper?.unmount();
			expect(activeIds(await mountList("/agents/botty/chat/c-old"))).toEqual(
				[],
			);
		});

		it("selects nothing when there is no Main Chat", async () => {
			resetStore([newer()]);
			expect(activeIds(await mountList("/agents/bot/chat"))).toEqual([]);
		});
	});

	describe("actions", () => {
		it("offers Delete on deletable chats and Clear on the rest", async () => {
			const w = await mountList();
			const actions = (id: string) =>
				row(w, id)
					.findAll("[data-action]")
					.map((b) => b.text());
			// The order actions (#2102) sit ahead of Clear and Delete.
			expect(actions("m1")).toEqual([
				"Rename",
				"Move up",
				"Move down",
				"Clear",
			]);
			expect(actions("c-new")).toEqual([
				"Rename",
				"Move up",
				"Move down",
				"Delete",
			]);
		});

		it("tracks which row's menu is open", async () => {
			const w = await mountList();
			const r = w.findAllComponents(SidebarItemRow)[1];
			r.vm.$emit("update:menuOpen", true);
			await flushPromises();
			expect(w.findAllComponents(SidebarItemRow)[1].props("menuOpen")).toBe(
				true,
			);
			expect(w.findAllComponents(SidebarItemRow)[0].props("menuOpen")).toBe(
				false,
			);
			r.vm.$emit("update:menuOpen", false);
			await flushPromises();
			expect(w.findAllComponents(SidebarItemRow)[1].props("menuOpen")).toBe(
				false,
			);
		});
	});

	describe("rename", () => {
		async function startRename(w: VueWrapper, id: string) {
			await row(w, id).find('[data-action="edit"]').trigger("click");
			await flushPromises();
			return w.find('[data-testid="chat-rename-input"]');
		}

		it("opens a focused, selected editor from the menu", async () => {
			const w = await mountList();
			const input = await startRename(w, "c-new");
			expect(input.exists()).toBe(true);
			expect((input.element as HTMLInputElement).value).toBe("Newer");
			expect(input.attributes("aria-label")).toBe("Rename Newer");
			const focus = vi.spyOn(input.element as HTMLInputElement, "focus");
			const select = vi.spyOn(input.element as HTMLInputElement, "select");
			await vi.advanceTimersByTimeAsync(0);
			expect(focus).toHaveBeenCalled();
			expect(select).toHaveBeenCalled();
			expect(
				row(w, "c-new").find('[data-testid="sidebar-item-link"]').exists(),
			).toBe(false);
		});

		it("opens the editor on double-click and saves with Enter", async () => {
			const w = await mountList();
			await row(w, "c-old")
				.find('[data-testid="sidebar-item-link"]')
				.trigger("dblclick");
			await flushPromises();
			const input = w.find('[data-testid="chat-rename-input"]');
			await input.setValue("  Renamed  ");
			await input.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(fakes.store.rename).toHaveBeenCalledWith(
				"bot",
				"c-old",
				"Renamed",
			);
			expect(w.find('[data-testid="chat-rename-input"]').exists()).toBe(false);
		});

		it("cancels with Escape without saving", async () => {
			const w = await mountList();
			const input = await startRename(w, "c-new");
			await input.setValue("Changed");
			await input.trigger("keydown", { key: "Escape" });
			await flushPromises();
			expect(w.find('[data-testid="chat-rename-input"]').exists()).toBe(false);
			expect(fakes.store.rename).not.toHaveBeenCalled();
		});

		it("does not save an empty or unchanged name", async () => {
			const w = await mountList();
			let input = await startRename(w, "c-new");
			await input.setValue("   ");
			await input.trigger("blur");
			await flushPromises();
			input = await startRename(w, "c-new");
			await input.trigger("blur");
			await flushPromises();
			expect(fakes.store.rename).not.toHaveBeenCalled();
			expect(w.find('[data-testid="chat-rename-input"]').exists()).toBe(false);
		});

		it("saves only once when Enter is followed by blur", async () => {
			const w = await mountList();
			const input = await startRename(w, "c-new");
			await input.setValue("Once");
			await input.trigger("keydown", { key: "Enter" });
			await input.trigger("blur");
			await flushPromises();
			expect(fakes.store.rename).toHaveBeenCalledTimes(1);
		});

		it("logs a failed rename", async () => {
			const err = vi.spyOn(console, "error").mockImplementation(() => {});
			fakes.store.rename.mockRejectedValueOnce(new Error("nope"));
			const w = await mountList();
			const input = await startRename(w, "c-new");
			await input.setValue("Fails");
			await input.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(err).toHaveBeenCalledWith(
				"Failed to rename chat",
				expect.any(Error),
			);
		});
	});

	describe("delete and clear", () => {
		const dialog = (w: VueWrapper) =>
			w.find('[data-testid="chat-confirm-dialog"]');

		it("clears a chat after confirming", async () => {
			const w = await mountList();
			expect(dialog(w).exists()).toBe(false);
			await row(w, "m1").find('[data-action="clear"]').trigger("click");
			expect(dialog(w).find("h2").text()).toBe("Clear Main Chat?");
			expect(dialog(w).find(".body").text()).toContain(
				"This removes all messages in this chat",
			);
			const confirm = dialog(w).find('[data-testid="confirm"]');
			expect(confirm.text()).toBe("Clear");
			await confirm.trigger("click");
			await flushPromises();
			expect(fakes.store.clear).toHaveBeenCalledWith("bot", "m1");
			expect(fakes.store.remove).not.toHaveBeenCalled();
			expect(dialog(w).exists()).toBe(false);
		});

		it("deletes an inactive chat and stays on the page", async () => {
			const w = await mountList("/agents/bot/chat/c-new");
			await row(w, "c-old").find('[data-action="delete"]').trigger("click");
			expect(dialog(w).find("h2").text()).toBe("Delete chat?");
			expect(dialog(w).find(".body").text()).toContain(
				"permanently delete Older and all its messages",
			);
			expect(dialog(w).find('[data-testid="confirm"]').text()).toBe("Delete");
			await dialog(w).find('[data-testid="confirm"]').trigger("click");
			await flushPromises();
			expect(fakes.store.remove).toHaveBeenCalledWith("bot", "c-old");
			expect(router.currentRoute.value.path).toBe("/agents/bot/chat/c-new");
			expect(row(w, "c-old").exists()).toBe(false);
		});

		it("moves to Main Chat after deleting the open chat", async () => {
			const w = await mountList("/agents/bot/chat/c-new");
			await row(w, "c-new").find('[data-action="delete"]').trigger("click");
			await dialog(w).find('[data-testid="confirm"]').trigger("click");
			await flushPromises();
			expect(router.currentRoute.value.path).toBe("/agents/bot/chat/m1");
		});

		it("moves to the chat page when no Main Chat remains", async () => {
			resetStore([newer(), older()]);
			const w = await mountList("/agents/bot/chat/c-new");
			await row(w, "c-new").find('[data-action="delete"]').trigger("click");
			await dialog(w).find('[data-testid="confirm"]').trigger("click");
			await flushPromises();
			expect(router.currentRoute.value.path).toBe("/agents/bot/chat");
		});
	});

	describe("live updates", () => {
		it("opens the socket with the auth token", async () => {
			fakes.token = "a b";
			await mountList();
			expect(socket().url).toBe(`ws://${location.host}/api/ws?token=a%20b`);
		});

		it("opens the socket without a token and over wss on https", async () => {
			fakes.token = null;
			vi.stubGlobal("location", {
				protocol: "https:",
				host: "example.test",
			});
			await mountList();
			expect(socket().url).toBe("wss://example.test/api/ws");
		});

		it("reloads after a debounce on this agent's messages", async () => {
			await mountList();
			fakes.store.load.mockClear();
			socket().send({ type: "session_message", agent_id: "bot" });
			await vi.advanceTimersByTimeAsync(200);
			socket().send({ type: "session_message", agent_id: "agent_bot" });
			await vi.advanceTimersByTimeAsync(200);
			expect(fakes.store.load).not.toHaveBeenCalled();
			await vi.advanceTimersByTimeAsync(100);
			expect(fakes.store.load).toHaveBeenCalledTimes(1);
			expect(fakes.store.load).toHaveBeenCalledWith("bot");
		});

		it("ignores other agents, other events and malformed frames", async () => {
			const w = await mountList();
			fakes.store.load.mockClear();
			socket().send({ type: "session_message", agent_id: "other" });
			socket().send({
				type: "session_removed",
				agent_id: "other",
				session_id: "c-new",
			});
			socket().send({ type: "session_status", agent_id: "bot" });
			socket().send("{not json");
			await vi.advanceTimersByTimeAsync(1000);
			expect(fakes.store.load).not.toHaveBeenCalled();
			expect(fakes.store.forget).not.toHaveBeenCalled();
			expect(rows(w)).toHaveLength(4);
		});

		it("drops a chat removed elsewhere", async () => {
			const w = await mountList();
			socket().send({
				type: "session_removed",
				agent_id: "agent_bot",
				session_id: "c-new",
			});
			await flushPromises();
			expect(fakes.store.forget).toHaveBeenCalledWith("bot", "c-new");
			expect(row(w, "c-new").exists()).toBe(false);
			// Without a session ID there is nothing to drop.
			socket().send({ type: "session_removed", agent_id: "bot" });
			expect(fakes.store.forget).toHaveBeenCalledTimes(1);
		});

		it("closes the socket and stops timers on unmount", async () => {
			const w = await mountList();
			const ws = socket();
			ws.send({ type: "session_message", agent_id: "bot" });
			fakes.store.load.mockClear();
			w.unmount();
			wrapper = null;
			expect(ws.closed).toBe(true);
			expect(vi.getTimerCount()).toBe(0);
			await vi.advanceTimersByTimeAsync(60_000);
			expect(fakes.store.load).not.toHaveBeenCalled();
		});
	});
});
