import { beforeEach, expect, it, vi } from "vitest";

// #2000: the entry point builds the app at import time, so every dependency
// is mocked and the module is imported once its mocks are in place.

const mocks = vi.hoisted(() => {
	const calls: string[] = [];
	const app = {
		use: vi.fn((plugin: unknown) => {
			calls.push(`use:${String((plugin as { name: string }).name)}`);
			return app;
		}),
		mount: vi.fn((selector: string) => {
			calls.push(`mount:${selector}`);
		}),
	};
	return {
		calls,
		app,
		App: { name: "App" },
		pinia: { name: "pinia" },
		router: { name: "router" },
		createApp: vi.fn(() => app),
		createPinia: vi.fn(),
		openExternalLinksOutsideApp: vi.fn(() => {
			calls.push("externalLinks");
		}),
		registerServiceWorker: vi.fn(() => {
			calls.push("serviceWorker");
		}),
	};
});

vi.mock("vue", () => ({ createApp: mocks.createApp }));
vi.mock("pinia", () => ({ createPinia: mocks.createPinia }));
vi.mock("./App.vue", () => ({ default: mocks.App }));
vi.mock("./router", () => ({ default: mocks.router }));
vi.mock("./style.css", () => ({}));
vi.mock("./lib/externalLinks", () => ({
	openExternalLinksOutsideApp: mocks.openExternalLinksOutsideApp,
}));
vi.mock("./lib/serviceWorker", () => ({
	registerServiceWorker: mocks.registerServiceWorker,
}));

beforeEach(async () => {
	vi.clearAllMocks();
	mocks.calls.length = 0;
	mocks.createPinia.mockReturnValue(mocks.pinia);
	vi.resetModules();
	await import("./main");
});

it("creates the app from the root component", () => {
	expect(mocks.createApp).toHaveBeenCalledTimes(1);
	expect(mocks.createApp).toHaveBeenCalledWith(mocks.App);
});

it("installs Pinia and the router before mounting on #app", () => {
	expect(mocks.createPinia).toHaveBeenCalledTimes(1);
	expect(mocks.app.use).toHaveBeenNthCalledWith(1, mocks.pinia);
	expect(mocks.app.use).toHaveBeenNthCalledWith(2, mocks.router);
	expect(mocks.app.mount).toHaveBeenCalledTimes(1);
	expect(mocks.app.mount).toHaveBeenCalledWith("#app");
	expect(mocks.calls.slice(0, 3)).toEqual([
		"use:pinia",
		"use:router",
		"mount:#app",
	]);
});

it("routes external links outside the app and registers the service worker once, after mounting", () => {
	expect(mocks.openExternalLinksOutsideApp).toHaveBeenCalledTimes(1);
	expect(mocks.registerServiceWorker).toHaveBeenCalledTimes(1);
	expect(mocks.calls.slice(2)).toEqual([
		"mount:#app",
		"externalLinks",
		"serviceWorker",
	]);
});
