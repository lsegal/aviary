import { afterEach, describe, expect, it, vi } from "vitest";
import {
	ago,
	defaultNotificationPrefs,
	EVENT_TYPES,
	isViewing,
	normalizeNotificationPrefs,
	systemPermission,
} from "./notifications";

describe("normalizeNotificationPrefs", () => {
	it("returns the defaults for a missing or non-object value", () => {
		expect(normalizeNotificationPrefs(undefined)).toEqual(
			defaultNotificationPrefs(),
		);
		expect(normalizeNotificationPrefs("nope")).toEqual(
			defaultNotificationPrefs(),
		);
	});

	it("keeps valid values and defaults invalid ones", () => {
		const prefs = normalizeNotificationPrefs({
			enabled: false,
			system: "yes",
			sound: { enabled: true, type: "bell", volume: 250 },
			quietHours: { enabled: true, start: "23:30", end: "25:00" },
			repeats: {
				suppress: false,
				streak: false,
				windowMinutes: 0,
				streakCount: 500,
			},
		});
		expect(prefs.enabled).toBe(false);
		expect(prefs.system).toBe(true);
		expect(prefs.sound).toEqual({ enabled: true, type: "bell", volume: 100 });
		expect(prefs.quietHours).toEqual({
			enabled: true,
			start: "23:30",
			end: "07:00",
		});
		expect(prefs.repeats).toEqual({
			suppress: false,
			streak: false,
			windowMinutes: 1,
			streakCount: 100,
		});
	});

	it("keeps a valid quiet-hours end", () => {
		const prefs = normalizeNotificationPrefs({
			quietHours: { start: "9:00", end: "06:15" },
		});
		expect(prefs.quietHours).toEqual({
			enabled: false,
			start: "22:00",
			end: "06:15",
		});
	});

	it("defaults event types missing from a partial events map", () => {
		const defaults = defaultNotificationPrefs();
		const prefs = normalizeNotificationPrefs({
			events: {
				"chat.reply": { enabled: false, delivery: "system", sound: "pop" },
				"codeloop.failed": { enabled: "x", delivery: "loud", sound: "boom" },
				"task.run": { enabled: true, delivery: "big", sound: "none" },
				unknown: { enabled: false, delivery: "big" },
			},
		});
		expect(prefs.events["chat.reply"]).toEqual({
			enabled: false,
			delivery: "system",
			sound: "pop",
		});
		expect(prefs.events["codeloop.failed"]).toEqual({
			enabled: true,
			delivery: "big",
			sound: "",
		});
		expect(prefs.events["task.run"]).toEqual({
			enabled: true,
			delivery: "big",
			sound: "none",
		});
		expect(prefs.events["codeloop.done"]).toEqual(
			defaults.events["codeloop.done"],
		);
		expect(prefs.events.unknown).toBeUndefined();
		expect(Object.keys(prefs.events)).toHaveLength(EVENT_TYPES.length);
	});
});

describe("systemPermission", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it("reports an insecure context", () => {
		vi.stubGlobal("window", { isSecureContext: false });
		expect(systemPermission()).toBe("insecure");
	});

	it("reports a browser without the Notification API", () => {
		vi.stubGlobal("window", { isSecureContext: true });
		vi.stubGlobal("Notification", undefined);
		expect(systemPermission()).toBe("unsupported");
	});

	it.each(["granted", "denied", "default"] as const)(
		"returns the %s permission",
		(permission) => {
			vi.stubGlobal("window", { isSecureContext: true });
			vi.stubGlobal("Notification", { permission });
			expect(systemPermission()).toBe(permission);
		},
	);
});

describe("isViewing", () => {
	it("is false without a link or when the tab is hidden", () => {
		expect(isViewing(undefined, "/a", true)).toBe(false);
		expect(isViewing("/a", "/a", false)).toBe(false);
	});

	it("matches the current path ignoring query, hash and trailing slashes", () => {
		expect(isViewing("/a%20b/?x=1#y", "/a b", true)).toBe(true);
		expect(isViewing("/a", "/b", true)).toBe(false);
	});

	it("compares a malformed escape as written", () => {
		expect(isViewing("/bad%E0/", "/bad%E0", true)).toBe(true);
	});
});

describe("ago", () => {
	const now = Date.parse("2026-01-10T12:00:00Z");
	const before = (secs: number) => new Date(now - secs * 1000).toISOString();

	it("says now for under a minute", () => {
		expect(ago(before(59), now)).toBe("now");
	});

	it("counts minutes, hours and days", () => {
		expect(ago(before(60), now)).toBe("1m");
		expect(ago(before(3599), now)).toBe("59m");
		expect(ago(before(3600), now)).toBe("1h");
		expect(ago(before(86399), now)).toBe("23h");
		expect(ago(before(86400), now)).toBe("1d");
		expect(ago(before(3 * 86400 + 5), now)).toBe("3d");
	});

	it("says now for a future time", () => {
		expect(ago(before(-3600), now)).toBe("now");
	});

	it("defaults to the current time", () => {
		expect(ago(new Date().toISOString())).toBe("now");
	});
});
