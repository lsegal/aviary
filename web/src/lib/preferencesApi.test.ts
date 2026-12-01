import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	clearPreferencesLocally,
	requestPreferences,
	storePreferencesLocally,
} from "./preferencesApi";

const mocks = vi.hoisted(() => ({
	getToken: vi.fn<() => string | null>(),
}));

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ getToken: mocks.getToken }),
}));

function jsonResponse(body: unknown, ok = true) {
	return { ok, json: vi.fn(async () => body) };
}

describe("requestPreferences", () => {
	let fetchMock: ReturnType<typeof vi.fn>;

	beforeEach(() => {
		mocks.getToken.mockReset();
		fetchMock = vi.fn();
		vi.stubGlobal("fetch", fetchMock);
	});

	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it("sends the bearer token and returns the parsed JSON", async () => {
		mocks.getToken.mockReturnValue("tok-123");
		fetchMock.mockResolvedValue(jsonResponse({ theme: "dark" }));

		const result = await requestPreferences("/api/preferences/display", "GET");

		expect(result).toEqual({ theme: "dark" });
		expect(fetchMock).toHaveBeenCalledWith("/api/preferences/display", {
			method: "GET",
			headers: { Authorization: "Bearer tok-123" },
			body: undefined,
		});
	});

	it("omits the Authorization header without a token", async () => {
		mocks.getToken.mockReturnValue(null);
		fetchMock.mockResolvedValue(jsonResponse({}));

		await requestPreferences("/api/preferences/navigation", "DELETE");

		expect(fetchMock).toHaveBeenCalledWith("/api/preferences/navigation", {
			method: "DELETE",
			headers: {},
			body: undefined,
		});
	});

	it("sends a JSON body with its Content-Type when a body is given", async () => {
		mocks.getToken.mockReturnValue("tok");
		fetchMock.mockResolvedValue(jsonResponse({ saved: true }));

		const result = await requestPreferences("/api/preferences/display", "PUT", {
			compact: true,
		});

		expect(result).toEqual({ saved: true });
		expect(fetchMock).toHaveBeenCalledWith("/api/preferences/display", {
			method: "PUT",
			headers: {
				Authorization: "Bearer tok",
				"Content-Type": "application/json",
			},
			body: JSON.stringify({ compact: true }),
		});
	});

	it("returns undefined for a non-OK response without parsing it", async () => {
		mocks.getToken.mockReturnValue("tok");
		const res = jsonResponse({ error: "nope" }, false);
		fetchMock.mockResolvedValue(res);

		await expect(
			requestPreferences("/api/preferences/display", "GET"),
		).resolves.toBeUndefined();
		expect(res.json).not.toHaveBeenCalled();
	});

	it("returns undefined when fetch throws", async () => {
		mocks.getToken.mockReturnValue("tok");
		fetchMock.mockRejectedValue(new TypeError("network down"));

		await expect(
			requestPreferences("/api/preferences/display", "GET"),
		).resolves.toBeUndefined();
	});

	it("returns undefined when the response body is not JSON", async () => {
		mocks.getToken.mockReturnValue("tok");
		fetchMock.mockResolvedValue({
			ok: true,
			json: vi.fn(async () => {
				throw new SyntaxError("bad json");
			}),
		});

		await expect(
			requestPreferences("/api/preferences/display", "GET"),
		).resolves.toBeUndefined();
	});
});

describe("local preference storage", () => {
	let store: Map<string, string>;
	let storage: {
		setItem: ReturnType<typeof vi.fn>;
		removeItem: ReturnType<typeof vi.fn>;
	};

	beforeEach(() => {
		store = new Map();
		storage = {
			setItem: vi.fn((key: string, value: string) => {
				store.set(key, value);
			}),
			removeItem: vi.fn((key: string) => {
				store.delete(key);
			}),
		};
		vi.stubGlobal("localStorage", storage);
	});

	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it("stores preferences as JSON under the key", () => {
		storePreferencesLocally("aviary.display", { compact: true, size: 2 });

		expect(storage.setItem).toHaveBeenCalledWith(
			"aviary.display",
			'{"compact":true,"size":2}',
		);
		expect(store.get("aviary.display")).toBe('{"compact":true,"size":2}');
	});

	it("clears preferences under the key", () => {
		store.set("aviary.display", "{}");

		clearPreferencesLocally("aviary.display");

		expect(storage.removeItem).toHaveBeenCalledWith("aviary.display");
		expect(store.has("aviary.display")).toBe(false);
	});

	it("swallows storage errors when storing", () => {
		storage.setItem.mockImplementation(() => {
			throw new DOMException("quota", "QuotaExceededError");
		});

		expect(() => storePreferencesLocally("aviary.display", {})).not.toThrow();
		expect(storage.setItem).toHaveBeenCalled();
	});

	it("swallows storage errors when clearing", () => {
		storage.removeItem.mockImplementation(() => {
			throw new DOMException("denied", "SecurityError");
		});

		expect(() => clearPreferencesLocally("aviary.display")).not.toThrow();
		expect(storage.removeItem).toHaveBeenCalled();
	});
});
