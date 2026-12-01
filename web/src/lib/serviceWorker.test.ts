// @vitest-environment happy-dom
import {
	afterEach,
	beforeEach,
	describe,
	expect,
	it,
	type MockInstance,
	vi,
} from "vitest";
import { registerServiceWorker, serviceWorkerWaiting } from "./serviceWorker";

function stubServiceWorker(container: Partial<ServiceWorkerContainer>): void {
	vi.stubGlobal("navigator", { serviceWorker: container });
}

function stubNoServiceWorker(): void {
	vi.stubGlobal("navigator", {});
}

afterEach(() => {
	vi.unstubAllEnvs();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("registerServiceWorker", () => {
	let addEventListener: MockInstance<typeof window.addEventListener>;

	beforeEach(() => {
		addEventListener = vi.spyOn(window, "addEventListener");
	});

	function loadHandler(): () => void {
		const call = addEventListener.mock.calls.find(([type]) => type === "load");
		expect(call).toBeDefined();
		return call?.[1] as () => void;
	}

	it("does nothing outside production builds", () => {
		vi.stubEnv("PROD", false);
		vi.stubGlobal("isSecureContext", true);
		const register = vi.fn();
		stubServiceWorker({ register });
		registerServiceWorker();
		expect(addEventListener).not.toHaveBeenCalledWith(
			"load",
			expect.anything(),
		);
		expect(register).not.toHaveBeenCalled();
	});

	it("does nothing on an insecure origin", () => {
		vi.stubEnv("PROD", true);
		vi.stubGlobal("isSecureContext", false);
		const register = vi.fn();
		stubServiceWorker({ register });
		registerServiceWorker();
		expect(addEventListener).not.toHaveBeenCalledWith(
			"load",
			expect.anything(),
		);
		expect(register).not.toHaveBeenCalled();
	});

	it("does nothing when the browser has no service worker support", () => {
		vi.stubEnv("PROD", true);
		vi.stubGlobal("isSecureContext", true);
		stubNoServiceWorker();
		registerServiceWorker();
		expect(addEventListener).not.toHaveBeenCalledWith(
			"load",
			expect.anything(),
		);
	});

	it("registers /sw.js at the root scope once the page loads", async () => {
		vi.stubEnv("PROD", true);
		vi.stubGlobal("isSecureContext", true);
		const register = vi.fn().mockResolvedValue({});
		stubServiceWorker({ register });
		const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
		registerServiceWorker();
		expect(register).not.toHaveBeenCalled();
		loadHandler()();
		expect(register).toHaveBeenCalledWith("/sw.js", {
			scope: "/",
			updateViaCache: "none",
		});
		await Promise.resolve();
		expect(warn).not.toHaveBeenCalled();
	});

	it("logs a warning when registration fails", async () => {
		vi.stubEnv("PROD", true);
		vi.stubGlobal("isSecureContext", true);
		const err = new Error("blocked");
		const register = vi.fn().mockRejectedValue(err);
		stubServiceWorker({ register });
		const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
		registerServiceWorker();
		loadHandler()();
		await vi.waitFor(() =>
			expect(warn).toHaveBeenCalledWith(
				"service worker registration failed",
				err,
			),
		);
	});
});

describe("serviceWorkerWaiting", () => {
	it("is false without service worker support", async () => {
		stubNoServiceWorker();
		await expect(serviceWorkerWaiting()).resolves.toBe(false);
	});

	it("is true when a newer worker is waiting", async () => {
		const getRegistration = vi.fn().mockResolvedValue({ waiting: {} });
		stubServiceWorker({ getRegistration });
		await expect(serviceWorkerWaiting()).resolves.toBe(true);
		expect(getRegistration).toHaveBeenCalledOnce();
	});

	it("is false when the registration has no waiting worker", async () => {
		stubServiceWorker({
			getRegistration: vi.fn().mockResolvedValue({ waiting: null }),
		});
		await expect(serviceWorkerWaiting()).resolves.toBe(false);
	});

	it("is false when no worker is registered", async () => {
		stubServiceWorker({
			getRegistration: vi.fn().mockResolvedValue(undefined),
		});
		await expect(serviceWorkerWaiting()).resolves.toBe(false);
	});

	it("is false when the registration lookup fails", async () => {
		stubServiceWorker({
			getRegistration: vi.fn().mockRejectedValue(new Error("denied")),
		});
		await expect(serviceWorkerWaiting()).resolves.toBe(false);
	});
});
