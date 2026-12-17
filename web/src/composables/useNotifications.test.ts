// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	type AppNotification,
	defaultNotificationPrefs,
} from "../lib/notifications";

const mocks = vi.hoisted(() => ({
	getToken: vi.fn<() => string | null>(),
	isLoggedIn: { value: false },
	push: vi.fn(),
	path: { value: "/" },
	setTaskEnabled:
		vi.fn<(a: string, n: string, e: boolean) => Promise<boolean>>(),
	showToast: vi.fn(),
	playSound: vi.fn(),
}));

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({
		getToken: mocks.getToken,
		get isLoggedIn() {
			return mocks.isLoggedIn.value;
		},
	}),
}));

vi.mock("../router", () => ({
	default: {
		push: mocks.push,
		currentRoute: {
			get value() {
				return { path: mocks.path.value };
			},
		},
	},
}));

vi.mock("./useTaskPause", () => ({
	useTaskPause: () => ({ setTaskEnabled: mocks.setTaskEnabled }),
}));

vi.mock("./useToasts", () => ({
	useToasts: () => ({ show: mocks.showToast }),
}));

vi.mock("../lib/notificationSounds", () => ({
	playSound: mocks.playSound,
}));

const PREFS_KEY = "aviary.notifications.prefs";

type FetchReply = { ok?: boolean; json?: unknown; throws?: boolean };
let fetchReplies: Record<string, FetchReply>;
const fetchMock = vi.fn(async (path: string, init: RequestInit) => {
	const r = fetchReplies[`${init.method} ${path}`] ?? { ok: true, json: {} };
	if (r.throws) throw new Error("offline");
	return {
		ok: r.ok ?? true,
		json: async () => r.json,
	} as Response;
});

class FakeNotification {
	static permission: NotificationPermission = "granted";
	static instances: FakeNotification[] = [];
	static throws = false;
	static requestPermission = vi.fn(async () => FakeNotification.permission);
	onclick: (() => void) | null = null;
	close = vi.fn();
	constructor(
		public title: string,
		public options: NotificationOptions,
	) {
		if (FakeNotification.throws) throw new Error("illegal constructor");
		FakeNotification.instances.push(this);
	}
}

function note(over: Partial<AppNotification> = {}): AppNotification {
	return {
		id: "n1",
		type: "chat.reply",
		severity: "info",
		title: "Reply",
		body: "hello",
		link: "/chat/1",
		section: "Chats",
		time: "2026-12-01T00:00:00Z",
		read: false,
		count: 1,
		delivery: "small",
		...over,
	};
}

async function load() {
	const mod = await import("./useNotifications");
	return mod.useNotifications();
}

function setVisibility(state: DocumentVisibilityState) {
	Object.defineProperty(document, "visibilityState", {
		configurable: true,
		get: () => state,
	});
}

function setServiceWorker(sw: unknown) {
	Object.defineProperty(navigator, "serviceWorker", {
		configurable: true,
		get: () => sw,
	});
}

function calls(method: string, path: string) {
	return fetchMock.mock.calls.filter(
		([p, init]) => p === path && init.method === method,
	);
}

beforeEach(() => {
	vi.resetModules();
	vi.useFakeTimers();
	localStorage.clear();
	fetchReplies = {};
	fetchMock.mockClear();
	vi.stubGlobal("fetch", fetchMock);
	FakeNotification.permission = "granted";
	FakeNotification.instances = [];
	FakeNotification.throws = false;
	FakeNotification.requestPermission.mockReset();
	FakeNotification.requestPermission.mockImplementation(
		async () => FakeNotification.permission,
	);
	vi.stubGlobal("Notification", FakeNotification);
	vi.stubGlobal("isSecureContext", true);
	setVisibility("visible");
	setServiceWorker(undefined);
	mocks.getToken.mockReset().mockReturnValue(null);
	mocks.isLoggedIn.value = false;
	mocks.push.mockReset();
	mocks.path.value = "/";
	mocks.setTaskEnabled.mockReset().mockResolvedValue(true);
	mocks.showToast.mockReset();
	mocks.playSound.mockReset();
});

afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

describe("useNotifications prefs", () => {
	it("starts from the stored prefs", async () => {
		const stored = { ...defaultNotificationPrefs(), inApp: false };
		localStorage.setItem(PREFS_KEY, JSON.stringify(stored));
		const n = await load();
		expect(n.prefs.value.inApp).toBe(false);
	});

	it("falls back to defaults when the stored prefs are corrupt", async () => {
		localStorage.setItem(PREFS_KEY, "{not json");
		const n = await load();
		expect(n.prefs.value).toEqual(defaultNotificationPrefs());
	});

	it("loads the server prefs once when logged in, with the token", async () => {
		mocks.isLoggedIn.value = true;
		mocks.getToken.mockReturnValue("tok");
		fetchReplies["GET /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), system: false },
		};
		const n = await load();
		await vi.runAllTimersAsync();
		expect(n.prefs.value.system).toBe(false);
		expect(JSON.parse(localStorage.getItem(PREFS_KEY) ?? "{}").system).toBe(
			false,
		);
		const [, init] = calls("GET", "/api/preferences/notifications")[0];
		expect(init.headers).toEqual({ Authorization: "Bearer tok" });
		const mod = await import("./useNotifications");
		mod.useNotifications();
		expect(calls("GET", "/api/preferences/notifications")).toHaveLength(1);
	});

	it("keeps the local prefs when the server refuses", async () => {
		mocks.isLoggedIn.value = true;
		fetchReplies["GET /api/preferences/notifications"] = { ok: false };
		const n = await load();
		await vi.runAllTimersAsync();
		expect(n.prefs.value).toEqual(defaultNotificationPrefs());
	});

	it("does not load server prefs when logged out", async () => {
		await load();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("set saves locally and PUTs only the change", async () => {
		const n = await load();
		void n.set({ inApp: false });
		expect(n.prefs.value.inApp).toBe(false);
		expect(JSON.parse(localStorage.getItem(PREFS_KEY) ?? "{}").inApp).toBe(
			false,
		);
		const [, init] = calls("PUT", "/api/preferences/notifications")[0];
		expect(init.headers).toEqual({ "Content-Type": "application/json" });
		expect(JSON.parse(init.body as string)).toEqual({ inApp: false });
	});

	it("set merges nested changes and shows the server's merged reply", async () => {
		// Another tab turned sound on since this page loaded (#2908).
		const server = {
			...defaultNotificationPrefs(),
			sound: { ...defaultNotificationPrefs().sound, enabled: true },
			quietHours: { enabled: true, start: "22:00", end: "07:00" },
		};
		fetchReplies["PUT /api/preferences/notifications"] = { json: server };
		const n = await load();
		const saved = n.set({
			quietHours: { enabled: true },
			events: { "chat.reply": { sound: "pop" } },
		});
		expect(n.prefs.value.quietHours).toEqual(server.quietHours);
		expect(n.prefs.value.events["chat.reply"]).toEqual({
			...defaultNotificationPrefs().events["chat.reply"],
			sound: "pop",
		});
		expect(n.prefs.value.sound.enabled).toBe(false);
		const [, init] = calls("PUT", "/api/preferences/notifications")[0];
		expect(JSON.parse(init.body as string)).toEqual({
			quietHours: { enabled: true },
			events: { "chat.reply": { sound: "pop" } },
		});
		await saved;
		expect(n.prefs.value.sound.enabled).toBe(true);
		expect(n.prefs.value.quietHours.enabled).toBe(true);
	});

	it("set sends only the change once earlier saves are confirmed", async () => {
		const n = await load();
		await n.set({ inApp: false });
		await n.set({ system: false });
		const [, init] = calls("PUT", "/api/preferences/notifications")[1];
		expect(JSON.parse(init.body as string)).toEqual({ system: false });
	});

	it("set ignores a reply that a newer change has overtaken", async () => {
		fetchReplies["PUT /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), inApp: false },
		};
		const n = await load();
		const first = n.set({ inApp: false });
		n.reset();
		await first;
		expect(n.prefs.value).toEqual(defaultNotificationPrefs());
	});

	it("reloadPrefs shows changes saved elsewhere", async () => {
		const n = await load();
		fetchReplies["GET /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), server: true },
		};
		await n.reloadPrefs();
		expect(n.prefs.value.server).toBe(true);
	});

	it("reloadPrefs drops a reply a local change has overtaken", async () => {
		const n = await load();
		fetchReplies["GET /api/preferences/notifications"] = {
			json: defaultNotificationPrefs(),
		};
		fetchReplies["PUT /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), enabled: false },
		};
		const reload = n.reloadPrefs();
		void n.set({ enabled: false });
		await reload;
		expect(n.prefs.value.enabled).toBe(false);
	});

	it("reloads the server prefs when the page is shown again", async () => {
		mocks.isLoggedIn.value = true;
		const add = vi.spyOn(document, "addEventListener");
		const n = await load();
		await vi.runAllTimersAsync();
		const onVisible = add.mock.calls.find(
			([type]) => type === "visibilitychange",
		)?.[1] as () => void;
		add.mockRestore();
		const gets = () => calls("GET", "/api/preferences/notifications").length;
		expect(gets()).toBe(1);

		setVisibility("hidden");
		onVisible();
		expect(gets()).toBe(1);

		fetchReplies["GET /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), inApp: false },
		};
		setVisibility("visible");
		onVisible();
		await vi.runAllTimersAsync();
		expect(gets()).toBe(2);
		expect(n.prefs.value.inApp).toBe(false);
		document.removeEventListener("visibilitychange", onVisible);
	});

	it("set still applies when storage refuses", async () => {
		const n = await load();
		const spy = vi
			.spyOn(Storage.prototype, "setItem")
			.mockImplementation(() => {
				throw new Error("quota");
			});
		n.set({ system: false });
		spy.mockRestore();
		expect(n.prefs.value.system).toBe(false);
	});

	it("reset restores the defaults and DELETEs the server copy", async () => {
		const n = await load();
		n.set({ enabled: false });
		n.reset();
		expect(n.prefs.value).toEqual(defaultNotificationPrefs());
		expect(calls("DELETE", "/api/preferences/notifications")).toHaveLength(1);
	});
	it("set puts the prefs back and shows an error when the save fails", async () => {
		fetchReplies["PUT /api/preferences/notifications"] = { ok: false };
		const n = await load();
		await expect(n.set({ enabled: false })).resolves.toBe(false);
		expect(n.prefs.value.enabled).toBe(true);
		expect(JSON.parse(localStorage.getItem(PREFS_KEY) ?? "{}").enabled).toBe(
			true,
		);
		expect(mocks.showToast).toHaveBeenCalledWith(
			"Couldn't save notification settings; the change was undone.",
			"error",
			{ testId: "notifications-save-error" },
		);
	});

	it("set puts back the server's prefs when the server can't be reached", async () => {
		mocks.isLoggedIn.value = true;
		fetchReplies["GET /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), inApp: false },
		};
		fetchReplies["PUT /api/preferences/notifications"] = { throws: true };
		const n = await load();
		await vi.runAllTimersAsync();
		await n.set({ system: false });
		expect(n.prefs.value.inApp).toBe(false);
		expect(n.prefs.value.system).toBe(true);
		expect(mocks.showToast).toHaveBeenCalledTimes(1);
	});

	it("set keeps a saved change and reverts a later failed one to it", async () => {
		fetchReplies["PUT /api/preferences/notifications"] = {
			json: { ...defaultNotificationPrefs(), inApp: false },
		};
		const n = await load();
		await expect(n.set({ inApp: false })).resolves.toBe(true);
		fetchReplies["PUT /api/preferences/notifications"] = { ok: false };
		await n.set({ system: false });
		expect(n.prefs.value.inApp).toBe(false);
		expect(n.prefs.value.system).toBe(true);
	});

	it("set leaves a failed save to a newer one still in flight", async () => {
		const n = await load();
		fetchReplies["PUT /api/preferences/notifications"] = { ok: false };
		const first = n.set({ inApp: false });
		// The server's reply is what it saved, merging both changes, since
		// the newer save carries the failed one too (#2908).
		fetchReplies["PUT /api/preferences/notifications"] = {
			ok: true,
			json: { ...defaultNotificationPrefs(), inApp: false, system: false },
		};
		const second = n.set({ system: false });
		const [, init] = calls("PUT", "/api/preferences/notifications")[1];
		expect(JSON.parse(init.body as string)).toEqual({
			inApp: false,
			system: false,
		});
		await Promise.all([first, second]);
		expect(n.prefs.value.inApp).toBe(false);
		expect(n.prefs.value.system).toBe(false);
		expect(mocks.showToast).not.toHaveBeenCalled();
	});

	it("reset puts the prefs back and shows an error when the save fails", async () => {
		const stored = { ...defaultNotificationPrefs(), enabled: false };
		localStorage.setItem(PREFS_KEY, JSON.stringify(stored));
		fetchReplies["DELETE /api/preferences/notifications"] = { ok: false };
		const n = await load();
		await expect(n.reset()).resolves.toBe(false);
		expect(n.prefs.value.enabled).toBe(false);
		expect(mocks.showToast).toHaveBeenCalledWith(
			"Couldn't save notification settings; the change was undone.",
			"error",
			{ testId: "notifications-save-error" },
		);
	});
});

describe("useNotifications history", () => {
	it("refresh shows the server's history and unread count", async () => {
		fetchReplies["GET /api/notifications"] = {
			json: { notifications: [note()], unread: 1 },
		};
		const n = await load();
		expect(n.hasUnread.value).toBe(false);
		await n.refresh();
		expect(n.history.value).toHaveLength(1);
		expect(n.unread.value).toBe(1);
		expect(n.hasUnread.value).toBe(true);
	});

	it("refresh tolerates missing fields and network failure", async () => {
		fetchReplies["GET /api/notifications"] = { json: {} };
		const n = await load();
		n.history.value = [note()];
		await n.refresh();
		expect(n.history.value).toEqual([]);
		expect(n.unread.value).toBe(0);
		n.history.value = [note()];
		fetchReplies["GET /api/notifications"] = { throws: true };
		await n.refresh();
		expect(n.history.value).toHaveLength(1);
	});

	it("markRead marks the given ids read and posts them", async () => {
		fetchReplies["POST /api/notifications/read"] = { ok: false };
		const n = await load();
		n.history.value = [note({ id: "a" }), note({ id: "b" })];
		await n.markRead(["a"]);
		expect(n.history.value.map((h) => h.read)).toEqual([true, false]);
		expect(n.unread.value).toBe(1);
		const [, init] = calls("POST", "/api/notifications/read")[0];
		expect(JSON.parse(init.body as string)).toEqual({ ids: ["a"] });
	});

	it("markRead with no ids marks everything read", async () => {
		fetchReplies["POST /api/notifications/read"] = { ok: false };
		const n = await load();
		n.history.value = [note({ id: "a" }), note({ id: "b" })];
		await n.markRead();
		expect(n.history.value.every((h) => h.read)).toBe(true);
		expect(n.unread.value).toBe(0);
	});

	it("clear empties history, unread and banners", async () => {
		fetchReplies["DELETE /api/notifications"] = { ok: false };
		const n = await load();
		n.history.value = [note()];
		n.unread.value = 1;
		n.banners.value = [note()];
		await n.clear();
		expect(n.history.value).toEqual([]);
		expect(n.unread.value).toBe(0);
		expect(n.banners.value).toEqual([]);
		expect(calls("DELETE", "/api/notifications")).toHaveLength(1);
	});

	it("open dismisses the banner, marks read and navigates", async () => {
		const n = await load();
		const item = note();
		n.banners.value = [item];
		n.open(item);
		expect(n.banners.value).toEqual([]);
		expect(calls("POST", "/api/notifications/read")).toHaveLength(1);
		expect(mocks.push).toHaveBeenCalledWith("/chat/1");
	});

	it("open skips marking a read one and navigating without a link", async () => {
		const n = await load();
		n.open(note({ read: true, link: undefined }));
		expect(fetchMock).not.toHaveBeenCalled();
		expect(mocks.push).not.toHaveBeenCalled();
	});

	it("test posts a test notification", async () => {
		fetchReplies["POST /api/notifications/test"] = { json: { sent: true } };
		const n = await load();
		await expect(n.test()).resolves.toEqual({ sent: true });
	});
});

describe("useNotifications pauseTask", () => {
	it("refuses notifications without a valid task", async () => {
		const n = await load();
		await expect(n.pauseTask(note())).resolves.toBe(false);
		await expect(n.pauseTask(note({ pauseTask: "noslash" }))).resolves.toBe(
			false,
		);
		expect(mocks.setTaskEnabled).not.toHaveBeenCalled();
	});

	it("reports false when the pause fails", async () => {
		mocks.setTaskEnabled.mockResolvedValue(false);
		const n = await load();
		await expect(n.pauseTask(note({ pauseTask: "bot/daily" }))).resolves.toBe(
			false,
		);
		expect(mocks.showToast).not.toHaveBeenCalled();
	});

	it("pauses the task, dismisses, marks read and toasts", async () => {
		const n = await load();
		const item = note({ pauseTask: "bot/daily/run" });
		n.banners.value = [item];
		await expect(n.pauseTask(item)).resolves.toBe(true);
		expect(mocks.setTaskEnabled).toHaveBeenCalledWith(
			"bot",
			"daily/run",
			false,
		);
		expect(n.banners.value).toEqual([]);
		expect(calls("POST", "/api/notifications/read")).toHaveLength(1);
		expect(mocks.showToast).toHaveBeenCalledWith(
			"Paused bot/daily/run",
			"info",
			{ testId: "notification-paused" },
		);
	});

	it("does not mark an already-read one read again", async () => {
		const n = await load();
		await n.pauseTask(note({ read: true, pauseTask: "bot/daily" }));
		expect(calls("POST", "/api/notifications/read")).toHaveLength(0);
	});
});

describe("useNotifications receive", () => {
	it("adds to history once per id and count, newest first", async () => {
		const n = await load();
		n.receive(note({ id: "a" }));
		n.receive(note({ id: "b" }));
		n.receive(note({ id: "b" }));
		expect(n.history.value.map((h) => h.id)).toEqual(["b", "a"]);
		expect(n.unread.value).toBe(2);
		expect(mocks.showToast).toHaveBeenCalledTimes(2);
		n.receive(note({ id: "a", count: 2, read: true }));
		expect(n.history.value.map((h) => h.id)).toEqual(["a", "b"]);
		expect(n.unread.value).toBe(2);
	});

	it("keeps at most 100 entries", async () => {
		const n = await load();
		for (let i = 0; i < 105; i++) n.receive(note({ id: `n${i}`, quiet: true }));
		expect(n.history.value).toHaveLength(100);
		expect(n.history.value[0].id).toBe("n104");
	});

	it("marks read without showing when viewing its page", async () => {
		mocks.path.value = "/chat/1";
		const n = await load();
		n.receive(note({ sound: "chime" }));
		expect(calls("POST", "/api/notifications/read")).toHaveLength(1);
		expect(mocks.showToast).not.toHaveBeenCalled();
		expect(mocks.playSound).not.toHaveBeenCalled();
	});

	it("keeps quiet ones and everything when disabled out of sight", async () => {
		const n = await load();
		n.receive(note({ id: "q", quiet: true, sound: "chime" }));
		n.set({ enabled: false });
		n.receive(note({ id: "d", sound: "chime" }));
		expect(n.history.value).toHaveLength(2);
		expect(mocks.showToast).not.toHaveBeenCalled();
		expect(mocks.playSound).not.toHaveBeenCalled();
	});

	it("shows a toast with its sound", async () => {
		const n = await load();
		const item = note({ severity: "error", sound: "bell" });
		n.receive(item);
		const [message, kind, opts] = mocks.showToast.mock.calls[0];
		expect(message).toBe("Reply: hello");
		expect(kind).toBe("error");
		expect(opts).toMatchObject({
			title: "Reply",
			body: "hello",
			testId: "notification-toast",
		});
		opts.onClick();
		expect(mocks.push).toHaveBeenCalledWith("/chat/1");
		expect(mocks.playSound).toHaveBeenCalledWith(
			"bell",
			n.prefs.value.sound.volume,
		);
	});

	it("shows a body-less, link-less toast as info without a click", async () => {
		const n = await load();
		n.receive(note({ body: undefined, link: undefined }));
		const [message, kind, opts] = mocks.showToast.mock.calls[0];
		expect(message).toBe("Reply");
		expect(kind).toBe("info");
		expect(opts.onClick).toBeUndefined();
	});

	it("shows nothing in-app when in-app is off", async () => {
		const n = await load();
		n.set({ inApp: false });
		n.receive(note());
		expect(mocks.showToast).not.toHaveBeenCalled();
	});

	it("shows big ones as banners, at most three, that expire", async () => {
		const n = await load();
		for (const id of ["a", "b", "c", "d"])
			n.receive(note({ id, delivery: "big" }));
		expect(n.banners.value.map((b) => b.id)).toEqual(["b", "c", "d"]);
		n.dismissBanner("c");
		expect(n.banners.value.map((b) => b.id)).toEqual(["b", "d"]);
		vi.advanceTimersByTime(12_000);
		expect(n.banners.value).toEqual([]);
	});

	it("shows system ones through the OS, opening on click", async () => {
		const focus = vi.spyOn(window, "focus").mockImplementation(() => {});
		const n = await load();
		n.receive(note({ delivery: "system", link: undefined }));
		expect(mocks.showToast).not.toHaveBeenCalled();
		const shown = FakeNotification.instances[0];
		expect(shown.title).toBe("Reply");
		expect(shown.options).toMatchObject({
			body: "hello",
			tag: "n1",
			icon: "/icons/icon-192.png",
			data: { link: "" },
		});
		shown.onclick?.();
		expect(focus).toHaveBeenCalled();
		expect(shown.close).toHaveBeenCalled();
		expect(calls("POST", "/api/notifications/read")).toHaveLength(1);
		focus.mockRestore();
	});

	it("uses the OS for a hidden tab, titled Aviary when untitled", async () => {
		setVisibility("hidden");
		mocks.path.value = "/chat/1";
		const n = await load();
		n.receive(note({ title: "" }));
		expect(FakeNotification.instances[0].title).toBe("Aviary");
		expect(FakeNotification.instances[0].options.data).toEqual({
			link: "/chat/1",
		});
		expect(mocks.showToast).not.toHaveBeenCalled();
	});

	it("shows through the service worker of an installed app", async () => {
		const showNotification = vi.fn().mockRejectedValue(new Error("nope"));
		setServiceWorker({
			controller: {},
			ready: Promise.resolve({ showNotification }),
		});
		const n = await load();
		n.receive(note({ delivery: "system" }));
		await vi.runAllTimersAsync();
		expect(showNotification).toHaveBeenCalledWith(
			"Reply",
			expect.objectContaining({ tag: "n1" }),
		);
		expect(FakeNotification.instances).toHaveLength(0);
		expect(mocks.showToast).not.toHaveBeenCalled();
	});

	it("falls back in-app when system notifications are off or fail", async () => {
		const n = await load();
		n.set({ system: false });
		n.receive(note({ id: "a", delivery: "system" }));
		expect(mocks.showToast).toHaveBeenCalledTimes(1);

		n.set({ system: true });
		FakeNotification.permission = "denied";
		n.receive(note({ id: "b", delivery: "system" }));
		expect(n.permission.value).toBe("denied");
		expect(mocks.showToast).toHaveBeenCalledTimes(2);

		FakeNotification.permission = "granted";
		FakeNotification.throws = true;
		n.receive(note({ id: "c", delivery: "system" }));
		expect(mocks.showToast).toHaveBeenCalledTimes(3);
	});
});

describe("useNotifications requestPermission", () => {
	it("returns a settled permission without asking", async () => {
		FakeNotification.permission = "denied";
		const n = await load();
		await expect(n.requestPermission()).resolves.toBe("denied");
		expect(FakeNotification.requestPermission).not.toHaveBeenCalled();
	});

	it("asks the browser and reads the answer", async () => {
		FakeNotification.permission = "default";
		FakeNotification.requestPermission.mockImplementation(async () => {
			FakeNotification.permission = "granted";
			return "granted";
		});
		const n = await load();
		await expect(n.requestPermission()).resolves.toBe("granted");
		expect(n.permission.value).toBe("granted");
	});

	it("reads the state even when asking throws", async () => {
		FakeNotification.permission = "default";
		FakeNotification.requestPermission.mockRejectedValue(new Error("old"));
		const n = await load();
		await expect(n.requestPermission()).resolves.toBe("default");
	});
});
