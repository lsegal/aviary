// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { type Ref, ref } from "vue";
import type { NotificationPrefsChange } from "../../composables/useNotifications";
import {
	defaultNotificationPrefs,
	EVENT_TYPES,
	type NotificationPrefs,
	type SystemPermission,
} from "../../lib/notifications";
import { AppSelect } from "../ui/select";

const notifications = vi.hoisted(() => ({
	prefs: null as unknown as Ref<NotificationPrefs>,
	permission: null as unknown as Ref<SystemPermission>,
	set: vi.fn(),
	reset: vi.fn(),
	test: vi.fn(),
	requestPermission: vi.fn(),
}));
const sounds = vi.hoisted(() => ({ playSound: vi.fn() }));
const browser = vi.hoisted(() => ({
	permission: "granted" as SystemPermission,
}));

vi.mock("../../composables/useNotifications", () => ({
	useNotifications: () => notifications,
}));
vi.mock("../../lib/notificationSounds", () => sounds);
vi.mock("../../lib/notifications", async (importActual) => ({
	...(await importActual<typeof import("../../lib/notifications")>()),
	systemPermission: () => browser.permission,
}));

import SettingsNotificationsTab from "./SettingsNotificationsTab.vue";

let wrapper: VueWrapper | null = null;

beforeEach(() => {
	browser.permission = "granted";
	notifications.prefs = ref(defaultNotificationPrefs());
	notifications.permission = ref<SystemPermission>("default");
	notifications.set.mockReset();
	notifications.set.mockImplementation((change: NotificationPrefsChange) => {
		notifications.prefs.value = merge(notifications.prefs.value, change);
	});
	notifications.reset.mockReset();
	notifications.test.mockReset();
	notifications.test.mockResolvedValue(undefined);
	notifications.requestPermission.mockReset();
	notifications.requestPermission.mockImplementation(async () => {
		notifications.permission.value = "granted";
	});
	sounds.playSound.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

async function mountTab(prefs?: (p: NotificationPrefs) => void) {
	if (prefs) prefs(notifications.prefs.value);
	wrapper = mount(SettingsNotificationsTab, { attachTo: document.body });
	await flushPromises();
	return wrapper;
}

const byId = (w: VueWrapper, id: string) => w.find(`[data-testid="${id}"]`);

// The first AppSelect with this test ID: for event sounds, chat.reply's.
// AppSelect is generic, so its wrapper's props type is too narrow to read.
interface SelectWrapper {
	props(key: string): unknown;
	vm: { $emit(event: string, value: unknown): void };
}

function select(w: VueWrapper, id: string): SelectWrapper {
	const found = (
		w.findAllComponents(AppSelect) as unknown as SelectWrapper[]
	).find((s) => s.props("dataTestid") === id);
	if (!found) throw new Error(`no select ${id}`);
	return found;
}

// Merges a change the way useNotifications does: nested objects field by
// field.
function merge<T>(base: T, change: unknown): T {
	if (
		typeof base !== "object" ||
		base === null ||
		typeof change !== "object" ||
		change === null
	)
		return change as T;
	const out = { ...base } as Record<string, unknown>;
	for (const [k, v] of Object.entries(change)) out[k] = merge(out[k], v);
	return out as T;
}

function lastChange(): NotificationPrefsChange {
	return notifications.set.mock.lastCall?.[0];
}

describe("SettingsNotificationsTab", () => {
	it("groups event types by section in settings order", async () => {
		const w = await mountTab();
		const headings = w.findAll("h4").map((h) => h.text());
		expect(headings).toEqual([...new Set(EVENT_TYPES.map((t) => t.section))]);
		const rows = w
			.findAll('[data-testid^="notification-event-"]')
			.map((r) => r.attributes("data-testid"))
			.filter((id) =>
				EVENT_TYPES.some((t) => id === `notification-event-${t.type}`),
			);
		expect(rows).toEqual(
			EVENT_TYPES.map((t) => `notification-event-${t.type}`),
		);
		const codeloop = w.findAll("h4")[1].element.parentElement as HTMLElement;
		expect(codeloop.querySelectorAll('input[type="checkbox"]')).toHaveLength(
			EVENT_TYPES.filter((t) => t.section === "Code Loop").length,
		);
	});

	it("reads the browser's permission on mount and shows its text", async () => {
		browser.permission = "granted";
		const w = await mountTab();
		expect(notifications.permission.value).toBe("granted");
		const p = byId(w, "notifications-permission");
		expect(p.attributes("data-state")).toBe("granted");
		expect(p.text()).toBe("Allowed in this browser.");
		expect(p.classes()).toContain("text-emerald-700");
		expect(byId(w, "notifications-allow").exists()).toBe(false);
	});

	it.each([
		["denied", "Blocked in this browser."],
		["unsupported", "This browser can't show system notifications"],
		["insecure", "System notifications need a secure (HTTPS) connection"],
		["default", "Not allowed yet."],
	] as const)("explains the %s permission", async (state, text) => {
		browser.permission = state;
		const w = await mountTab();
		const p = byId(w, "notifications-permission");
		expect(p.attributes("data-state")).toBe(state);
		expect(p.text()).toContain(text);
		expect(p.classes()).toContain("text-amber-700");
	});

	it("asks for permission from the Allow button", async () => {
		browser.permission = "default";
		const w = await mountTab();
		await byId(w, "notifications-allow").trigger("click");
		await flushPromises();
		expect(notifications.requestPermission).toHaveBeenCalledOnce();
		expect(byId(w, "notifications-allow").exists()).toBe(false);
		expect(byId(w, "notifications-permission").text()).toBe(
			"Allowed in this browser.",
		);
	});

	it("saves each top-level switch", async () => {
		const w = await mountTab();
		await byId(w, "notifications-in-app").trigger("click");
		expect(lastChange()).toEqual({ inApp: false });
		await byId(w, "notifications-system").trigger("click");
		expect(lastChange()).toEqual({ system: false });
		await byId(w, "notifications-server").trigger("click");
		expect(lastChange()).toEqual({ server: true });
		await byId(w, "notifications-enabled").trigger("click");
		expect(lastChange()).toEqual({ enabled: false });
	});

	it("disables everything but the master switch and reset when off", async () => {
		const w = await mountTab((p) => {
			p.enabled = false;
		});
		expect(w.find("fieldset").attributes("disabled")).toBeDefined();
		expect(byId(w, "notifications-test").attributes("disabled")).toBeDefined();
		expect(
			byId(w, "notifications-reset").attributes("disabled"),
		).toBeUndefined();
		await byId(w, "notifications-reset").trigger("click");
		expect(notifications.reset).toHaveBeenCalledOnce();
	});

	it("turns an event on or off, keeping its other settings", async () => {
		const w = await mountTab((p) => {
			p.events["codeloop.done"].sound = "bell";
		});
		const box = w.find(
			'[data-testid="notification-event-codeloop.done"] [data-testid="notification-event-enabled"]',
		);
		expect((box.element as HTMLInputElement).checked).toBe(false);
		await box.setValue(true);
		// Only what changed is sent, so other pages' changes are kept (#2908).
		expect(lastChange()).toEqual({
			events: { "codeloop.done": { enabled: true } },
		});
		expect(notifications.prefs.value.events["codeloop.done"]).toEqual({
			enabled: true,
			delivery: "small",
			sound: "bell",
		});
		expect((box.element as HTMLInputElement).checked).toBe(true);
	});

	it("picks an event's delivery from its segmented control", async () => {
		const w = await mountTab();
		const group = w.find(
			'[data-testid="notification-event-chat.reply"] [data-testid="notification-event-delivery"]',
		);
		expect(group.attributes("aria-label")).toBe(
			"Agent replied in a chat you're not viewing: delivery",
		);
		const radios = () => group.findAll('[role="radio"]');
		expect(radios().map((r) => r.text())).toEqual([
			"Banner",
			"Toast",
			"System",
		]);
		const checked = () =>
			radios()
				.filter((r) => r.attributes("aria-checked") === "true")
				.map((r) => r.attributes("data-value"));
		expect(checked()).toEqual(["small"]);
		expect(radios()[1].classes()).toContain("shadow-sm");
		expect(radios()[0].classes()).not.toContain("shadow-sm");

		await radios()[0].trigger("click");
		expect(lastChange()).toEqual({
			events: { "chat.reply": { delivery: "big" } },
		});
		expect(checked()).toEqual(["big"]);
	});

	it("sets an event's sound, disabled until sound is on", async () => {
		const w = await mountTab();
		const sound = select(w, "notification-event-sound");
		expect(sound.props("disabled")).toBe(true);
		expect(sound.props("modelValue")).toBe("");
		expect(
			(sound.props("options") as { value: string }[]).map((o) => o.value),
		).toEqual(["", "none", "chime", "bell", "ping", "pop", "marimba", "alert"]);

		sound.vm.$emit("update:modelValue", "pop");
		await flushPromises();
		expect(lastChange()).toEqual({
			events: { "chat.reply": { sound: "pop" } },
		});
		expect(select(w, "notification-event-sound").props("modelValue")).toBe(
			"pop",
		);

		await byId(w, "notifications-sound").trigger("click");
		expect(select(w, "notification-event-sound").props("disabled")).toBe(false);
	});

	it("saves sound type, volume and preview", async () => {
		const w = await mountTab((p) => {
			p.sound.enabled = true;
		});
		const type = select(w, "notifications-sound-type");
		expect(type.props("disabled")).toBe(false);
		type.vm.$emit("update:modelValue", "marimba");
		await flushPromises();
		expect(lastChange()).toEqual({ sound: { type: "marimba" } });

		const volume = byId(w, "notifications-volume");
		(volume.element as HTMLInputElement).value = "35";
		await volume.trigger("change");
		expect(lastChange()).toEqual({ sound: { volume: 35 } });
		expect(w.text()).toContain("Volume 35%");

		await byId(w, "notifications-sound-preview").trigger("click");
		expect(sounds.playSound).toHaveBeenCalledWith("marimba", 35);

		await byId(w, "notifications-sound").trigger("click");
		expect(lastChange()).toEqual({ sound: { enabled: false } });
		expect(notifications.prefs.value.sound).toEqual({
			enabled: false,
			type: "marimba",
			volume: 35,
		});
		expect(
			byId(w, "notifications-sound-preview").attributes("disabled"),
		).toBeDefined();
		expect(
			byId(w, "notifications-volume").attributes("disabled"),
		).toBeDefined();
	});

	it("saves quiet hours", async () => {
		const w = await mountTab();
		expect(
			byId(w, "notifications-quiet-start").attributes("disabled"),
		).toBeDefined();
		await byId(w, "notifications-quiet").trigger("click");
		expect(lastChange()).toEqual({ quietHours: { enabled: true } });
		await byId(w, "notifications-quiet-start").setValue("21:30");
		expect(lastChange()).toEqual({ quietHours: { start: "21:30" } });
		await byId(w, "notifications-quiet-end").setValue("06:15");
		expect(lastChange()).toEqual({ quietHours: { end: "06:15" } });
		expect(notifications.prefs.value.quietHours).toEqual({
			enabled: true,
			start: "21:30",
			end: "06:15",
		});
	});

	it("saves repeated-failure settings", async () => {
		const w = await mountTab();
		const windowSel = select(w, "notifications-repeat-window");
		expect(windowSel.props("modelValue")).toBe(360);
		windowSel.vm.$emit("update:modelValue", "60");
		await flushPromises();
		expect(lastChange()).toEqual({ repeats: { windowMinutes: 60 } });

		select(w, "notifications-streak-count").vm.$emit("update:modelValue", "10");
		await flushPromises();
		expect(lastChange().repeats).toMatchObject({ streakCount: 10 });

		await byId(w, "notifications-repeat-suppress").trigger("click");
		expect(lastChange().repeats).toMatchObject({ suppress: false });
		expect(select(w, "notifications-repeat-window").props("disabled")).toBe(
			true,
		);

		await byId(w, "notifications-streak").trigger("click");
		expect(lastChange().repeats).toMatchObject({ streak: false });
		expect(select(w, "notifications-streak-count").props("disabled")).toBe(
			true,
		);
	});

	it("lists a repeat window or streak count set outside the choices", async () => {
		const w = await mountTab((p) => {
			p.repeats.windowMinutes = 90;
			p.repeats.streakCount = 7;
		});
		const windows = select(w, "notifications-repeat-window").props(
			"options",
		) as { value: number; label: string }[];
		expect(windows.map((o) => o.value)).toEqual([15, 60, 90, 360, 1440, 10080]);
		expect(windows.find((o) => o.value === 90)?.label).toBe("90 minutes");
		const streaks = select(w, "notifications-streak-count").props(
			"options",
		) as { value: number; label: string }[];
		expect(streaks.map((o) => o.value)).toEqual([3, 5, 7, 10, 20]);
		expect(streaks.find((o) => o.value === 7)?.label).toBe("7 failures");
	});

	it("asks for permission before a test when system notifications are on", async () => {
		browser.permission = "default";
		const w = await mountTab();
		await byId(w, "notifications-test").trigger("click");
		await flushPromises();
		expect(notifications.requestPermission).toHaveBeenCalledOnce();
		expect(notifications.test).toHaveBeenCalledOnce();
		expect(
			notifications.requestPermission.mock.invocationCallOrder[0],
		).toBeLessThan(notifications.test.mock.invocationCallOrder[0]);
	});

	it("sends a test without asking when permission is settled or system is off", async () => {
		browser.permission = "denied";
		const w = await mountTab();
		await byId(w, "notifications-test").trigger("click");
		await flushPromises();
		expect(notifications.requestPermission).not.toHaveBeenCalled();
		expect(notifications.test).toHaveBeenCalledOnce();

		notifications.permission.value = "default";
		notifications.prefs.value = { ...notifications.prefs.value, system: false };
		await flushPromises();
		await byId(w, "notifications-test").trigger("click");
		await flushPromises();
		expect(notifications.requestPermission).not.toHaveBeenCalled();
		expect(notifications.test).toHaveBeenCalledTimes(2);
	});
});
