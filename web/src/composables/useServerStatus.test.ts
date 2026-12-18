// @vitest-environment happy-dom
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { useServerStatus } from "./useServerStatus";

const mocks = vi.hoisted(() => ({
	callTool: vi.fn(),
	getToken: vi.fn<() => string | null>(),
	fetchConfig: vi.fn(),
	settings: { config: null as unknown, fetchConfig: undefined as unknown },
	receive: vi.fn(),
	refresh: vi.fn(),
	reloadPrefs: vi.fn(),
	reloadDisplayPrefs: vi.fn(),
	reloadNavPrefs: vi.fn(),
	applyProjectEvent: vi.fn<(e: unknown) => boolean>(),
}));
mocks.settings.fetchConfig = mocks.fetchConfig;

vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool: mocks.callTool }) }));
vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ getToken: mocks.getToken }),
}));
vi.mock("../stores/settings", () => ({
	useSettingsStore: () => mocks.settings,
}));
vi.mock("./useNotifications", () => ({
	useNotifications: () => ({
		receive: mocks.receive,
		refresh: mocks.refresh,
		reloadPrefs: mocks.reloadPrefs,
	}),
}));
vi.mock("./useDisplayPrefs", () => ({
	reloadDisplayPrefs: mocks.reloadDisplayPrefs,
}));
vi.mock("./useNavPrefs", () => ({ reloadNavPrefs: mocks.reloadNavPrefs }));
vi.mock("./projectListStore", () => ({
	applyProjectEvent: mocks.applyProjectEvent,
}));

class FakeWebSocket {
	static instances: FakeWebSocket[] = [];
	onopen: (() => void) | null = null;
	onmessage: ((e: { data: string }) => void) | null = null;
	onclose: (() => void) | null = null;
	onerror: (() => void) | null = null;
	close = vi.fn();
	constructor(public url: string) {
		FakeWebSocket.instances.push(this);
	}
	send(data: unknown) {
		this.onmessage?.({ data: JSON.stringify(data) });
	}
	raw(data: string) {
		this.onmessage?.({ data });
	}
}

function latest() {
	const ws = FakeWebSocket.instances.at(-1);
	if (!ws) throw new Error("no socket");
	return ws;
}

type Status = ReturnType<typeof useServerStatus>;

function mountStatus(): Status {
	let api: Status | undefined;
	mount(
		defineComponent({
			setup() {
				api = useServerStatus();
				return () => h("div");
			},
		}),
	);
	if (!api) throw new Error("not mounted");
	return api;
}

enableAutoUnmount(afterEach);

let versionCheck: Record<string, unknown>;

beforeEach(() => {
	vi.useFakeTimers();
	FakeWebSocket.instances = [];
	vi.stubGlobal("WebSocket", FakeWebSocket);
	for (const fn of [
		mocks.callTool,
		mocks.getToken,
		mocks.fetchConfig,
		mocks.receive,
		mocks.refresh,
		mocks.reloadPrefs,
		mocks.reloadDisplayPrefs,
		mocks.reloadNavPrefs,
		mocks.applyProjectEvent,
	])
		fn.mockReset();
	mocks.settings.config = null;
	mocks.getToken.mockReturnValue(null);
	mocks.applyProjectEvent.mockReturnValue(false);
	mocks.refresh.mockResolvedValue(undefined);
	versionCheck = {};
	mocks.callTool.mockImplementation(async (tool: string) => {
		if (tool === "server_version_check") return JSON.stringify(versionCheck);
		throw new Error(`unexpected tool ${tool}`);
	});
});

afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

describe("useServerStatus connection", () => {
	it("connects to /api/ws without a token and marks connected on health", async () => {
		const s = mountStatus();
		expect(s.status.value).toBe("connecting");
		expect(latest().url).toBe(`ws://${location.host}/api/ws`);
		latest().onopen?.();
		latest().send({ type: "health", version: "1.2.3", goos: "darwin" });
		expect(s.status.value).toBe("connected");
		expect(s.version.value).toBe("1.2.3");
		expect(s.goos.value).toBe("darwin");
		expect(mocks.refresh).toHaveBeenCalledTimes(1);
		// A second health frame while connected does not refresh again.
		latest().send({ type: "health" });
		expect(mocks.refresh).toHaveBeenCalledTimes(1);
		expect(s.version.value).toBe("1.2.3");
	});

	it("passes an encoded token and uses wss on https", () => {
		vi.stubGlobal("location", { protocol: "https:", host: "example.test" });
		mocks.getToken.mockReturnValue("a b&c");
		mountStatus();
		expect(latest().url).toBe("wss://example.test/api/ws?token=a%20b%26c");
	});

	it("routes notifications, restart, version and project frames", () => {
		const s = mountStatus();
		const ws = latest();
		const note = { id: "n1" };
		ws.send({ type: "notification", notification: note });
		expect(mocks.receive).toHaveBeenCalledWith(note);

		ws.send({ type: "notifications_changed" });
		expect(mocks.refresh).toHaveBeenCalledTimes(1);

		ws.send({ type: "notification_settings_changed" });
		expect(mocks.reloadPrefs).toHaveBeenCalledTimes(1);
		expect(mocks.refresh).toHaveBeenCalledTimes(1);

		// Display and navigation preferences saved elsewhere (#2974).
		ws.send({ type: "display_preferences_changed" });
		expect(mocks.reloadDisplayPrefs).toHaveBeenCalledTimes(1);
		ws.send({ type: "navigation_preferences_changed" });
		expect(mocks.reloadNavPrefs).toHaveBeenCalledTimes(1);
		expect(mocks.reloadPrefs).toHaveBeenCalledTimes(1);

		const restart = { phase: "waiting", jobs: [], held: false };
		ws.send({ type: "restart", restart });
		expect(s.restart.value).toEqual(restart);

		ws.send({
			type: "version",
			check: { latestVersion: "2.0.0", upgradeAvailable: true },
		});
		expect(s.latestVersion.value).toBe("2.0.0");
		expect(s.upgradeAvailable.value).toBe(true);

		mocks.applyProjectEvent.mockReturnValueOnce(true);
		ws.send({ type: "project_added", target: "o/r" });
		expect(mocks.applyProjectEvent).toHaveBeenCalledWith({
			type: "project_added",
			target: "o/r",
		});
		// Handled project events never reach the health path.
		expect(s.status.value).toBe("connecting");
	});

	it("refetches config only when settings already loaded it", () => {
		mountStatus();
		latest().send({ type: "config" });
		expect(mocks.fetchConfig).not.toHaveBeenCalled();
		mocks.settings.config = {};
		latest().send({ type: "config" });
		expect(mocks.fetchConfig).toHaveBeenCalledTimes(1);
	});

	it("ignores malformed frames and unknown types", () => {
		const s = mountStatus();
		latest().raw("{not json");
		latest().send({ type: "other" });
		expect(s.status.value).toBe("connecting");
		expect(mocks.refresh).not.toHaveBeenCalled();
		latest().onerror?.();
	});

	it("clears a finished restart and rechecks the version when it changed", async () => {
		const s = mountStatus();
		await flushPromises();
		mocks.callTool.mockClear();
		const ws = latest();
		const restart = { phase: "draining", jobs: [], held: false };
		ws.send({ type: "health", version: "1.0.0", restart });
		expect(s.restart.value).toEqual(restart);
		expect(mocks.callTool).not.toHaveBeenCalled();

		ws.send({ type: "health", version: "1.1.0" });
		expect(s.restart.value).toBeNull();
		expect(mocks.callTool).toHaveBeenCalledWith("server_version_check");
	});

	it("clears a finished restart without rechecking when the version is unchanged", async () => {
		const s = mountStatus();
		await flushPromises();
		mocks.callTool.mockClear();
		latest().send({ type: "health", version: "1.0.0" });
		s.restart.value = { phase: "waiting", jobs: [], held: false };
		latest().send({ type: "health", version: "1.0.0" });
		expect(s.restart.value).toBeNull();
		expect(mocks.callTool).not.toHaveBeenCalled();
		// An idle restart status is left alone.
		s.restart.value = { phase: "idle", jobs: [], held: false };
		latest().send({ type: "health" });
		expect(s.restart.value).toEqual({ phase: "idle", jobs: [], held: false });
	});

	it("reconnects with exponential back-off and reports disconnected after repeated failures", () => {
		const s = mountStatus();
		const delays = [1_000, 2_000, 4_000, 8_000];
		for (const [i, delay] of delays.entries()) {
			latest().onclose?.();
			expect(s.status.value).toBe(i < 3 ? "connecting" : "disconnected");
			const count = FakeWebSocket.instances.length;
			vi.advanceTimersByTime(delay - 1);
			expect(FakeWebSocket.instances.length).toBe(count);
			vi.advanceTimersByTime(1);
			expect(FakeWebSocket.instances.length).toBe(count + 1);
		}
		// A successful health frame resets the failure count.
		latest().send({ type: "health" });
		expect(s.status.value).toBe("connected");
		latest().onclose?.();
		expect(s.status.value).toBe("connecting");
	});

	it("caps the back-off at 30 seconds and resets it on open", () => {
		mountStatus();
		for (let i = 0; i < 7; i++) {
			latest().onclose?.();
			vi.advanceTimersByTime(30_000);
		}
		const count = FakeWebSocket.instances.length;
		latest().onclose?.();
		vi.advanceTimersByTime(29_999);
		expect(FakeWebSocket.instances.length).toBe(count);
		vi.advanceTimersByTime(1);
		expect(FakeWebSocket.instances.length).toBe(count + 1);

		latest().onopen?.();
		latest().onclose?.();
		vi.advanceTimersByTime(1_000);
		expect(FakeWebSocket.instances.length).toBe(count + 2);
	});

	it("reconnect retries at once and is a no-op while a socket is open", () => {
		const s = mountStatus();
		s.reconnect();
		expect(FakeWebSocket.instances).toHaveLength(1);

		latest().onclose?.();
		s.reconnect();
		expect(FakeWebSocket.instances).toHaveLength(2);
		// The pending back-off timer was cancelled.
		vi.advanceTimersByTime(60_000);
		expect(FakeWebSocket.instances).toHaveLength(2);
	});

	it("tears down the socket and timers on unmount", async () => {
		let api: Status | undefined;
		const wrapper = mount(
			defineComponent({
				setup() {
					api = useServerStatus();
					return () => h("div");
				},
			}),
		);
		await flushPromises();
		const ws = latest();
		ws.onclose?.(); // leaves a reconnect pending
		const pending = latest();
		vi.advanceTimersByTime(1_000);
		const open = latest();
		expect(open).not.toBe(pending);
		open.onclose?.();
		vi.advanceTimersByTime(2_000);
		const last = latest();
		wrapper.unmount();
		expect(last.close).toHaveBeenCalled();
		expect(last.onclose).toBeNull();

		mocks.callTool.mockClear();
		const count = FakeWebSocket.instances.length;
		vi.advanceTimersByTime(10 * 60_000);
		expect(FakeWebSocket.instances.length).toBe(count);
		expect(mocks.callTool).not.toHaveBeenCalled();
		api?.reconnect();
		expect(FakeWebSocket.instances.length).toBe(count);
	});

	it("unmount cancels a pending reconnect and ignores late closes", () => {
		let api: Status | undefined;
		const wrapper = mount(
			defineComponent({
				setup() {
					api = useServerStatus();
					return () => h("div");
				},
			}),
		);
		const ws = latest();
		const onclose = ws.onclose;
		onclose?.();
		wrapper.unmount();
		vi.advanceTimersByTime(60_000);
		expect(FakeWebSocket.instances).toHaveLength(1);
		onclose?.(); // a close arriving after teardown does nothing
		expect(api?.status.value).toBe("connecting");
		expect(FakeWebSocket.instances).toHaveLength(1);
	});
});

describe("useServerStatus version check", () => {
	it("applies the version check on mount and every five minutes", async () => {
		const restart = { phase: "waiting", jobs: [], held: true };
		versionCheck = {
			latestVersion: "2.0.0",
			upgradeAvailable: true,
			upgradeSupported: false,
			git: { dir: "/src", branch: "main", behind: 1 },
			noCheckout: true,
			message: "local changes",
			releaseUrl: "https://example.test/r",
			restart,
		};
		const s = mountStatus();
		expect(s.checkingVersion.value).toBe(true);
		await flushPromises();
		expect(s.checkingVersion.value).toBe(false);
		expect(s.latestVersion.value).toBe("2.0.0");
		expect(s.upgradeAvailable.value).toBe(true);
		expect(s.upgradeSupported.value).toBe(false);
		expect(s.git.value).toEqual(versionCheck.git);
		expect(s.noCheckout.value).toBe(true);
		expect(s.versionMessage.value).toBe("local changes");
		expect(s.releaseUrl.value).toBe("https://example.test/r");
		expect(s.restart.value).toEqual(restart);

		versionCheck = {};
		s.updateNotice.value = "kept";
		vi.advanceTimersByTime(5 * 60_000);
		await flushPromises();
		expect(mocks.callTool).toHaveBeenCalledTimes(2);
		expect(s.latestVersion.value).toBe("");
		expect(s.upgradeAvailable.value).toBe(false);
		expect(s.upgradeSupported.value).toBe(true);
		expect(s.git.value).toBeNull();
		expect(s.noCheckout.value).toBe(false);
		expect(s.versionMessage.value).toBe("");
		expect(s.releaseUrl.value).toBe("");
		expect(s.updateNotice.value).toBe("kept");
		expect(s.restart.value).toEqual(restart);

		// An available upgrade clears an old update notice.
		versionCheck = { upgradeAvailable: true };
		await s.refreshVersionStatus();
		expect(s.updateNotice.value).toBe("");
	});

	it("clears the message when the check fails", async () => {
		const s = mountStatus();
		await flushPromises();
		s.versionMessage.value = "stale";
		mocks.callTool.mockRejectedValueOnce(new Error("offline"));
		await s.refreshVersionStatus();
		expect(s.versionMessage.value).toBe("");
		expect(s.checkingVersion.value).toBe(false);
	});

	it("openUpgradeDialog opens the dialog and refreshes the job list", async () => {
		const s = mountStatus();
		await flushPromises();
		versionCheck = { restart: { phase: "idle", jobs: [{ id: "j" }] } };
		await s.openUpgradeDialog();
		expect(s.upgradeDialogOpen.value).toBe(true);
		expect(mocks.callTool).toHaveBeenLastCalledWith("server_version_check");
		expect(s.restart.value).toEqual(versionCheck.restart);
	});
});

describe("useServerStatus upgrade and restart", () => {
	async function mounted(
		check: Record<string, unknown>,
		respond: (tool: string, args?: Record<string, unknown>) => unknown,
	) {
		versionCheck = check;
		const s = mountStatus();
		await flushPromises();
		mocks.callTool.mockImplementation(
			async (tool: string, args?: Record<string, unknown>) => {
				if (tool === "server_version_check")
					return JSON.stringify(versionCheck);
				return JSON.stringify(respond(tool, args));
			},
		);
		return s;
	}

	it("starts an upgrade to the latest version and records the restart", async () => {
		const st = { phase: "waiting", jobs: [], held: false, upgrade: true };
		const s = await mounted(
			{ latestVersion: "2.0.0", upgradeAvailable: true },
			() => st,
		);
		s.upgradeDialogOpen.value = true;
		const p = s.triggerUpgrade("idle", { removeStaleLock: true });
		expect(s.upgrading.value).toBe(true);
		await p;
		expect(mocks.callTool).toHaveBeenLastCalledWith("server_upgrade", {
			version: "2.0.0",
			when: "idle",
			remove_stale_lock: true,
		});
		expect(s.upgrading.value).toBe(false);
		expect(s.upgradeDialogOpen.value).toBe(false);
		expect(s.restart.value).toEqual(st);
		expect(s.upgradeAvailable.value).toBe(true);
	});

	it("omits an unknown version and stale-lock flag", async () => {
		const s = await mounted({}, () => ({ phase: "idle", jobs: [] }));
		await s.triggerUpgrade("now");
		expect(mocks.callTool).toHaveBeenLastCalledWith("server_upgrade", {
			version: undefined,
			when: "now",
			remove_stale_lock: undefined,
		});
	});

	it("shows the git pull result as an update notice", async () => {
		const st = { phase: "waiting", jobs: [], message: "Pulled 3 commits" };
		const s = await mounted(
			{ upgradeAvailable: true, git: { dir: "/src", branch: "main" } },
			() => st,
		);
		await s.triggerUpgrade("idle");
		expect(s.upgradeAvailable.value).toBe(false);
		expect(s.updateNotice.value).toBe("Pulled 3 commits");
		expect(s.restart.value).toEqual(st);
	});

	it("handles a no-op upgrade", async () => {
		const s = await mounted(
			{ upgradeAvailable: true, git: { dir: "/src" } },
			() => ({ noop: true, message: "Already up to date" }),
		);
		await s.triggerUpgrade("now");
		expect(s.versionMessage.value).toBe("Already up to date");
		expect(s.upgradeAvailable.value).toBe(false);
		expect(s.updateNotice.value).toBe("Already up to date");
		expect(s.restart.value).toBeNull();
	});

	it("keeps the upgrade offered after an emulated no-op without git", async () => {
		const s = await mounted({ upgradeAvailable: true }, () => ({
			noop: true,
			emulated: true,
		}));
		s.updateNotice.value = "previous";
		await s.triggerUpgrade("now");
		expect(s.versionMessage.value).toBe("");
		expect(s.upgradeAvailable.value).toBe(true);
		expect(s.updateNotice.value).toBe("previous");
		expect(s.upgrading.value).toBe(false);
	});

	it("noop with git and no message clears the notice", async () => {
		const s = await mounted({ git: { dir: "/src" } }, () => ({ noop: true }));
		s.updateNotice.value = "previous";
		await s.triggerUpgrade("now");
		expect(s.updateNotice.value).toBe("");
	});

	it("reports upgrade errors", async () => {
		const s = await mounted({}, () => ({}));
		mocks.callTool.mockRejectedValueOnce(new Error("upgrade failed"));
		s.upgradeDialogOpen.value = true;
		await s.triggerUpgrade("now");
		expect(s.versionMessage.value).toBe("upgrade failed");
		expect(s.upgrading.value).toBe(false);
		expect(s.upgradeDialogOpen.value).toBe(true);

		mocks.callTool.mockRejectedValueOnce("plain");
		await s.triggerUpgrade("now");
		expect(s.versionMessage.value).toBe("plain");
	});

	it("restarts and cancels a restart", async () => {
		const waiting = { phase: "waiting", jobs: [], held: false };
		const idle = { phase: "idle", jobs: [], held: false };
		const s = await mounted({}, (_tool, args) =>
			args?.cancel ? idle : waiting,
		);
		await s.triggerRestart();
		expect(mocks.callTool).toHaveBeenLastCalledWith("server_restart", {});
		expect(s.restart.value).toEqual(waiting);
		await s.cancelRestart();
		expect(mocks.callTool).toHaveBeenLastCalledWith("server_restart", {
			cancel: true,
		});
		expect(s.restart.value).toEqual(idle);
	});

	it("reports restart and cancel errors", async () => {
		const s = await mounted({}, () => ({}));
		mocks.callTool.mockRejectedValueOnce(new Error("restart failed"));
		await s.triggerRestart();
		expect(s.versionMessage.value).toBe("restart failed");
		mocks.callTool.mockRejectedValueOnce("nope");
		await s.triggerRestart();
		expect(s.versionMessage.value).toBe("nope");
		mocks.callTool.mockRejectedValueOnce(new Error("cancel failed"));
		await s.cancelRestart();
		expect(s.versionMessage.value).toBe("cancel failed");
		mocks.callTool.mockRejectedValueOnce("no cancel");
		await s.cancelRestart();
		expect(s.versionMessage.value).toBe("no cancel");
	});
});
