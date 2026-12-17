import { computed, ref } from "vue";
import { playSound } from "../lib/notificationSounds";
import {
	type AppNotification,
	defaultNotificationPrefs,
	isViewing,
	type NotificationEventPrefs,
	type NotificationPrefs,
	normalizeNotificationPrefs,
	type SystemPermission,
	systemPermission,
} from "../lib/notifications";
import router from "../router";
import { useAuthStore } from "../stores/auth";
import { preferenceSaves } from "./preferenceSaves";
import { useTaskPause } from "./useTaskPause";
import { useToasts } from "./useToasts";

// The web UI's side of notifications (#1215): the bell's history, the big
// banners, delivery of each pushed notification, and the user's
// notification settings, kept on the server like the display preferences
// so they follow the user across devices, with a local copy for when the
// server can't be reached.

const PREFS_ENDPOINT = "/api/preferences/notifications";
const PREFS_STORAGE_KEY = "aviary.notifications.prefs";
const BANNER_MS = 12_000;

function storedPrefs(): NotificationPrefs {
	try {
		return normalizeNotificationPrefs(
			JSON.parse(localStorage.getItem(PREFS_STORAGE_KEY) ?? "null"),
		);
	} catch {
		return defaultNotificationPrefs();
	}
}

const prefs = ref<NotificationPrefs>(storedPrefs());
const history = ref<AppNotification[]>([]);
const unread = ref(0);
/** Big-style notifications showing across the top. */
const banners = ref<AppNotification[]>([]);
const permission = ref<SystemPermission>(systemPermission());
let prefsLoaded = false;
// Counts local changes, so a server reply that answers an older change
// does not undo a newer one still on its way.
let prefsChanges = 0;
// Changes sent but not yet confirmed by the latest save.
let unsaved: NotificationPrefsChange = {};
// What was delivered, by ID and count, so a push that reaches more than one
// open connection is shown once.
const delivered = new Set<string>();

async function request<T>(
	method: string,
	path: string,
	body?: unknown,
): Promise<T | undefined> {
	const token = useAuthStore().getToken();
	try {
		const res = await fetch(path, {
			method,
			headers: {
				...(token ? { Authorization: `Bearer ${token}` } : {}),
				...(body !== undefined ? { "Content-Type": "application/json" } : {}),
			},
			body: body !== undefined ? JSON.stringify(body) : undefined,
		});
		if (!res.ok) return undefined;
		return (await res.json()) as T;
	} catch {
		return undefined;
	}
}

function showPrefs(next: NotificationPrefs) {
	prefs.value = next;
	try {
		localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(next));
	} catch {
		// Private browsing can refuse storage; the server copy still applies.
	}
}

const saves = preferenceSaves(
	prefs.value,
	showPrefs,
	"notification settings",
	"notifications-save-error",
);

/**
 * A change to some notification settings: any top-level field, or only
 * some fields of a nested one, such as one event type's delivery.
 */
export type NotificationPrefsChange = Partial<
	Pick<NotificationPrefs, "enabled" | "system" | "inApp" | "server">
> & {
	sound?: Partial<NotificationPrefs["sound"]>;
	quietHours?: Partial<NotificationPrefs["quietHours"]>;
	repeats?: Partial<NotificationPrefs["repeats"]>;
	events?: Record<string, Partial<NotificationEventPrefs>>;
};

function isObject(v: unknown): v is Record<string, unknown> {
	return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** base with change's fields set, merging objects found in both. */
function mergeChange<T>(base: T, change: unknown): T {
	if (!isObject(base) || !isObject(change)) return change as T;
	const out: Record<string, unknown> = { ...base };
	for (const [k, v] of Object.entries(change))
		out[k] = isObject(out[k]) && isObject(v) ? mergeChange(out[k], v) : v;
	return out as T;
}

/**
 * Reloads the settings from the server, so a change made in another tab,
 * device, the CLI or an agent's tool shows here and is not undone by this
 * page's next change (#2908).
 */
async function reloadPrefs() {
	const seen = prefsChanges;
	const remote = await request<unknown>("GET", PREFS_ENDPOINT);
	if (!remote) return;
	const next = normalizeNotificationPrefs(remote);
	saves.confirm(next);
	if (seen === prefsChanges) showPrefs(next);
}

/**
 * Changes some settings here at once, and on the server by sending only
 * what changed, which the server merges into what it has; its reply,
 * carrying changes made elsewhere, is then shown. A failed save puts them
 * back and says so. Resolves whether the save succeeded.
 */
async function setPrefs(change: NotificationPrefsChange): Promise<boolean> {
	const seq = ++prefsChanges;
	showPrefs(normalizeNotificationPrefs(mergeChange(prefs.value, change)));
	// Each save also carries the changes not yet confirmed, so a newer save
	// still lands an older one that failed while it was in flight.
	unsaved = mergeChange(unsaved, change);
	const reply = request<unknown>("PUT", PREFS_ENDPOINT, unsaved);
	const ok = await saves.track(reply, normalizeNotificationPrefs);
	if (seq !== prefsChanges) return ok;
	unsaved = {};
	if (ok) showPrefs(normalizeNotificationPrefs(await reply));
	return ok;
}

function reloadPrefsWhenShown() {
	if (document.visibilityState === "visible") void reloadPrefs();
}

interface HistoryReply {
	notifications: AppNotification[];
	unread: number;
}

function showHistory(reply: HistoryReply | undefined) {
	if (!reply) return;
	history.value = reply.notifications ?? [];
	unread.value = reply.unread ?? 0;
}

/** Reloads the bell's history from the server. */
async function refresh() {
	showHistory(await request<HistoryReply>("GET", "/api/notifications"));
}

async function markRead(ids: string[] = []) {
	const set = new Set(ids);
	for (const n of history.value)
		if (!ids.length || set.has(n.id)) n.read = true;
	unread.value = history.value.filter((n) => !n.read).length;
	showHistory(
		await request<HistoryReply>("POST", "/api/notifications/read", { ids }),
	);
}

async function clear() {
	history.value = [];
	unread.value = 0;
	banners.value = [];
	showHistory(await request<HistoryReply>("DELETE", "/api/notifications"));
}

/** Opens n's linked page and marks it read. */
function open(n: AppNotification) {
	dismissBanner(n.id);
	if (!n.read) void markRead([n.id]);
	if (n.link) void router.push(n.link);
}

/**
 * Pauses the task n offers to pause, marks n read, and says so; resolves
 * false when the pause failed, which useTaskPause reports.
 */
async function pauseTask(n: AppNotification): Promise<boolean> {
	if (!n.pauseTask) return false;
	const slash = n.pauseTask.indexOf("/");
	if (slash < 0) return false;
	const agent = n.pauseTask.slice(0, slash);
	const name = n.pauseTask.slice(slash + 1);
	const ok = await useTaskPause().setTaskEnabled(agent, name, false);
	if (!ok) return false;
	dismissBanner(n.id);
	if (!n.read) void markRead([n.id]);
	useToasts().show(`Paused ${n.pauseTask}`, "info", {
		testId: "notification-paused",
	});
	return true;
}

function dismissBanner(id: string) {
	banners.value = banners.value.filter((b) => b.id !== id);
}

function showBanner(n: AppNotification) {
	banners.value = [...banners.value.filter((b) => b.id !== n.id), n].slice(-3);
	setTimeout(() => dismissBanner(n.id), BANNER_MS);
}

function showToast(n: AppNotification) {
	useToasts().show(
		n.body ? `${n.title}: ${n.body}` : n.title,
		n.severity === "error" ? "error" : "info",
		{
			title: n.title,
			body: n.body,
			onClick: n.link ? () => open(n) : undefined,
			testId: "notification-toast",
		},
	);
}

/** Shows n through the OS; false when the browser can't. */
function showSystem(n: AppNotification): boolean {
	permission.value = systemPermission();
	if (!prefs.value.system || permission.value !== "granted") return false;
	const options: NotificationOptions = {
		body: n.body,
		tag: n.id,
		icon: "/icons/icon-192.png",
		data: { link: n.link ?? "" },
	};
	const title = n.title || "Aviary";
	// An installed app shows it through its service worker, whose click
	// handler opens the link; a plain tab shows it itself.
	const viaWorker = navigator.serviceWorker?.controller
		? navigator.serviceWorker.ready.then((reg) =>
				reg.showNotification(title, options),
			)
		: null;
	if (viaWorker) {
		viaWorker.catch(() => undefined);
		return true;
	}
	try {
		const shown = new Notification(title, options);
		shown.onclick = () => {
			window.focus();
			open(n);
			shown.close();
		};
		return true;
	} catch {
		return false;
	}
}

/**
 * Delivers a notification the server pushed: into the bell, then as its
 * event type's style, with its sound, unless the user is looking at its
 * page already.
 */
function receive(n: AppNotification) {
	const key = `${n.id}:${n.count}`;
	if (delivered.has(key)) return;
	delivered.add(key);
	history.value = [n, ...history.value.filter((h) => h.id !== n.id)].slice(
		0,
		100,
	);
	if (!n.read) unread.value = history.value.filter((h) => !h.read).length;
	const visible = document.visibilityState === "visible";
	if (isViewing(n.link, router.currentRoute.value.path, visible)) {
		void markRead([n.id]);
		return;
	}
	if (n.quiet || !prefs.value.enabled) return;
	// A hidden tab can only reach the user through the OS.
	const wantSystem = n.delivery === "system" || !visible;
	const shownBySystem = wantSystem && showSystem(n);
	if (!shownBySystem && prefs.value.inApp) {
		if (n.delivery === "big") showBanner(n);
		else showToast(n);
	}
	if (n.sound) playSound(n.sound, prefs.value.sound.volume);
}

export function useNotifications() {
	const auth = useAuthStore();
	if (!prefsLoaded && auth.isLoggedIn) {
		prefsLoaded = true;
		void reloadPrefs();
		// A change made while this page was hidden, such as from the CLI,
		// shows when it comes back.
		document.addEventListener("visibilitychange", reloadPrefsWhenShown);
	}
	return {
		prefs,
		history,
		unread,
		banners,
		permission,
		hasUnread: computed(() => unread.value > 0),
		refresh,
		reloadPrefs,
		receive,
		markRead,
		clear,
		open,
		pauseTask,
		dismissBanner,
		/**
		 * Changes some settings, here and on the server; a failed save puts
		 * them back and says so. Resolves whether the save succeeded.
		 */
		set(change: NotificationPrefsChange) {
			return setPrefs(change);
		},
		/** Restores the default settings, here and on the server, as set does. */
		reset() {
			prefsChanges++;
			unsaved = {};
			showPrefs(defaultNotificationPrefs());
			return saves.track(
				request("DELETE", PREFS_ENDPOINT),
				normalizeNotificationPrefs,
			);
		},
		/** Asks the browser for permission to show system notifications. */
		async requestPermission() {
			permission.value = systemPermission();
			if (permission.value !== "default") return permission.value;
			try {
				await Notification.requestPermission();
			} catch {
				// Old Safari takes a callback instead; the state is read below.
			}
			permission.value = systemPermission();
			return permission.value;
		},
		/** Sends a test notification through every enabled method. */
		test() {
			return request("POST", "/api/notifications/test");
		},
	};
}
