import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// Stands in for evaluating the real, large Settings chunk.
const loadChunk = vi.fn<() => { default: object }>();

let settings: typeof import("./settingsView");

beforeEach(async () => {
	vi.resetModules();
	loadChunk.mockReset().mockReturnValue({ default: { name: "SettingsView" } });
	vi.doMock("../views/SettingsView.vue", () => loadChunk());
	settings = await import("./settingsView");
});

afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.doUnmock("../views/SettingsView.vue");
});

describe("prefetchSettingsView", () => {
	it("loads the Settings chunk once across repeated calls", async () => {
		expect(loadChunk).not.toHaveBeenCalled();

		settings.prefetchSettingsView();
		settings.prefetchSettingsView();
		await vi.dynamicImportSettled();

		expect(loadChunk).toHaveBeenCalledTimes(1);
		expect((await settings.SettingsView()).default).toEqual({
			name: "SettingsView",
		});
	});

	it("swallows a failed import but leaves the route to report it", async () => {
		const unhandled = vi.fn();
		process.on("unhandledRejection", unhandled);
		try {
			loadChunk.mockImplementation(() => {
				throw new Error("chunk unavailable");
			});

			settings.prefetchSettingsView();
			await vi.waitFor(() => expect(loadChunk).toHaveBeenCalled());
			await expect(settings.SettingsView()).rejects.toThrow();
			// Node reports unhandled rejections once the microtask queue drains.
			await new Promise((resolve) => setImmediate(resolve));

			expect(unhandled).not.toHaveBeenCalled();
		} finally {
			process.off("unhandledRejection", unhandled);
		}
	});
});

describe("prefetchSettingsViewWhenIdle", () => {
	it("waits for an idle callback with a 3000 ms timeout", async () => {
		const requestIdleCallback = vi.fn<(callback: () => void) => number>();
		vi.stubGlobal("window", { requestIdleCallback });

		settings.prefetchSettingsViewWhenIdle();

		expect(requestIdleCallback).toHaveBeenCalledExactlyOnceWith(
			expect.any(Function),
			{ timeout: 3000 },
		);
		await vi.dynamicImportSettled();
		expect(loadChunk).not.toHaveBeenCalled();

		requestIdleCallback.mock.calls[0][0]();
		await vi.dynamicImportSettled();
		expect(loadChunk).toHaveBeenCalledTimes(1);
	});

	it("prefetches after 1000 ms without requestIdleCallback", async () => {
		vi.stubGlobal("window", {});
		vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });

		settings.prefetchSettingsViewWhenIdle();

		vi.advanceTimersByTime(999);
		expect(vi.getTimerCount()).toBe(1);
		expect(loadChunk).not.toHaveBeenCalled();

		vi.advanceTimersByTime(1);
		expect(vi.getTimerCount()).toBe(0);
		vi.useRealTimers();
		await vi.dynamicImportSettled();
		expect(loadChunk).toHaveBeenCalledTimes(1);
	});
});
