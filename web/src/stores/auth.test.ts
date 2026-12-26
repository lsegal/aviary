// @vitest-environment happy-dom
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useAuthStore } from "./auth";

const TOKEN_KEY = "aviary_token";

function jsonResponse(status: number, body: unknown = {}): Response {
	return new Response(JSON.stringify(body), {
		status,
		headers: { "Content-Type": "application/json" },
	});
}

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
	localStorage.clear();
	setActivePinia(createPinia());
	fetchMock.mockReset();
	vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

describe("auth store token state", () => {
	it("starts logged out with no stored token", () => {
		const auth = useAuthStore();
		expect(auth.token).toBeNull();
		expect(auth.isLoggedIn).toBe(false);
		expect(auth.getToken()).toBeNull();
	});

	it("restores a token persisted in localStorage", () => {
		localStorage.setItem(TOKEN_KEY, "saved");
		const auth = useAuthStore();
		expect(auth.token).toBe("saved");
		expect(auth.isLoggedIn).toBe(true);
		expect(auth.getToken()).toBe("saved");
	});

	it("getToken falls back to localStorage when the ref is empty", () => {
		const auth = useAuthStore();
		localStorage.setItem(TOKEN_KEY, "late");
		expect(auth.token).toBeNull();
		expect(auth.getToken()).toBe("late");
	});
});

describe("login", () => {
	it("stores the token when the server accepts it", async () => {
		fetchMock.mockResolvedValueOnce(jsonResponse(200));
		const auth = useAuthStore();

		await expect(auth.login("secret")).resolves.toBe("ok");

		expect(fetchMock).toHaveBeenCalledWith("/api/login", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ token: "secret" }),
		});
		expect(auth.token).toBe("secret");
		expect(auth.isLoggedIn).toBe(true);
		expect(localStorage.getItem(TOKEN_KEY)).toBe("secret");
	});

	it("leaves state untouched when the server rejects the token", async () => {
		fetchMock.mockResolvedValueOnce(jsonResponse(401));
		const auth = useAuthStore();

		await expect(auth.login("wrong")).resolves.toBe("invalid");

		expect(auth.token).toBeNull();
		expect(auth.isLoggedIn).toBe(false);
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull();
	});
	// #3472: only a 401 means the token is wrong.
	it("reports a server error for a non-401 failure", async () => {
		fetchMock.mockResolvedValueOnce(jsonResponse(502));
		const auth = useAuthStore();

		await expect(auth.login("secret")).resolves.toBe("error");

		expect(auth.token).toBeNull();
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull();
	});

	it("reports an unreachable server when the request fails", async () => {
		fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
		const auth = useAuthStore();

		await expect(auth.login("secret")).resolves.toBe("unreachable");

		expect(auth.token).toBeNull();
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull();
	});
});

describe("logout", () => {
	it("clears the token, auth-disabled flag, and storage, and asks the server to expire the session cookie", async () => {
		localStorage.setItem(TOKEN_KEY, "saved");
		fetchMock.mockResolvedValueOnce(jsonResponse(200, { auth_disabled: true }));
		const auth = useAuthStore();
		await auth.checkAuthDisabled();
		expect(auth.authDisabled).toBe(true);
		fetchMock.mockResolvedValueOnce(jsonResponse(200, { ok: true }));

		await auth.logout();

		expect(auth.token).toBeNull();
		expect(auth.authDisabled).toBe(false);
		expect(auth.isLoggedIn).toBe(false);
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull();
		expect(fetchMock).toHaveBeenLastCalledWith("/api/logout", {
			method: "POST",
		});
	});

	it("still clears local state when the server is unreachable", async () => {
		localStorage.setItem(TOKEN_KEY, "saved");
		fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
		const auth = useAuthStore();

		await expect(auth.logout()).resolves.toBeUndefined();

		expect(auth.token).toBeNull();
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull();
	});
});

describe("checkAuthDisabled", () => {
	it("reads auth_disabled and minimal from /api/health", async () => {
		fetchMock.mockResolvedValueOnce(
			jsonResponse(200, { auth_disabled: true, minimal: true }),
		);
		const auth = useAuthStore();

		await expect(auth.checkAuthDisabled()).resolves.toBe(true);

		expect(fetchMock).toHaveBeenCalledWith("/api/health");
		expect(auth.authDisabled).toBe(true);
		expect(auth.minimal).toBe(true);
		expect(auth.isLoggedIn).toBe(true);
		expect(auth.serverUnavailable).toBe(false);
	});

	it("treats missing or non-true flags as false", async () => {
		fetchMock.mockResolvedValueOnce(
			jsonResponse(200, { auth_disabled: "yes" }),
		);
		const auth = useAuthStore();

		await expect(auth.checkAuthDisabled()).resolves.toBe(false);

		expect(auth.authDisabled).toBe(false);
		expect(auth.minimal).toBe(false);
		expect(auth.isLoggedIn).toBe(false);
	});

	it("keeps the previous flags on a non-ok 4xx answer without retrying", async () => {
		fetchMock
			.mockResolvedValueOnce(jsonResponse(200, { auth_disabled: true }))
			.mockResolvedValueOnce(jsonResponse(404));
		const auth = useAuthStore();
		await auth.checkAuthDisabled();

		await expect(auth.checkAuthDisabled()).resolves.toBe(true);

		expect(fetchMock).toHaveBeenCalledTimes(2);
		expect(auth.authDisabled).toBe(true);
		expect(auth.serverUnavailable).toBe(false);
	});

	it("shares one in-flight check between concurrent callers", async () => {
		fetchMock.mockImplementation(async () =>
			jsonResponse(200, { auth_disabled: false }),
		);
		const auth = useAuthStore();

		const first = auth.checkAuthDisabled();
		const second = auth.checkAuthDisabled();

		await expect(Promise.all([first, second])).resolves.toEqual([false, false]);
		expect(fetchMock).toHaveBeenCalledTimes(1);

		// Once settled, a new call starts a fresh check.
		await auth.checkAuthDisabled();
		expect(fetchMock).toHaveBeenCalledTimes(2);
	});

	it("retries with capped exponential backoff while the server is unreachable", async () => {
		vi.useFakeTimers();
		fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
		const auth = useAuthStore();

		const result = auth.checkAuthDisabled();
		await vi.advanceTimersByTimeAsync(0);
		expect(fetchMock).toHaveBeenCalledTimes(1);
		expect(auth.serverUnavailable).toBe(true);

		// Delays double from 500 ms: 500, 1000, 2000, 4000, 8000, then cap at 10000.
		const delays = [500, 1000, 2000, 4000, 8000, 10_000, 10_000];
		for (const [i, delay] of delays.entries()) {
			await vi.advanceTimersByTimeAsync(delay - 1);
			expect(fetchMock).toHaveBeenCalledTimes(i + 1);
			await vi.advanceTimersByTimeAsync(1);
			expect(fetchMock).toHaveBeenCalledTimes(i + 2);
		}

		fetchMock.mockReset();
		fetchMock.mockResolvedValueOnce(jsonResponse(200, { minimal: true }));
		await vi.advanceTimersByTimeAsync(10_000);

		await expect(result).resolves.toBe(false);
		expect(auth.serverUnavailable).toBe(false);
		expect(auth.minimal).toBe(true);
	});

	it("retries on a 5xx proxy error until the server answers", async () => {
		vi.useFakeTimers();
		fetchMock
			.mockResolvedValueOnce(jsonResponse(502))
			.mockResolvedValueOnce(jsonResponse(503))
			.mockResolvedValueOnce(jsonResponse(200, { auth_disabled: true }));
		const auth = useAuthStore();

		const result = auth.checkAuthDisabled();
		await vi.advanceTimersByTimeAsync(0);
		expect(auth.serverUnavailable).toBe(true);
		expect(auth.isLoggedIn).toBe(false);

		await vi.advanceTimersByTimeAsync(500);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		await vi.advanceTimersByTimeAsync(1000);

		await expect(result).resolves.toBe(true);
		expect(fetchMock).toHaveBeenCalledTimes(3);
		expect(auth.serverUnavailable).toBe(false);
		expect(auth.isLoggedIn).toBe(true);
	});
});
