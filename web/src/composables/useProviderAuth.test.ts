// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";

const mcpCallTool = vi.fn();
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool: mcpCallTool }) }));

type Module = typeof import("./useProviderAuth");

const CACHE_KEY = "aviary.providers.clis";

/** Runs a composable inside a mounted component so its hooks fire. */
function withSetup<T>(fn: () => T) {
	let result!: T;
	const wrapper = mount(
		defineComponent({
			setup() {
				result = fn();
				return () => h("div");
			},
		}),
	);
	return { result, wrapper };
}

/** Imports a fresh copy so module-level CLI provider state starts clean. */
async function load(): Promise<Module> {
	vi.resetModules();
	return import("./useProviderAuth");
}

function deferred<T>() {
	let resolve!: (v: T) => void;
	let reject!: (e: unknown) => void;
	const promise = new Promise<T>((res, rej) => {
		resolve = res;
		reject = rej;
	});
	return { promise, resolve, reject };
}

beforeEach(() => {
	mcpCallTool.mockReset();
	localStorage.clear();
});

afterEach(() => {
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("KNOWN_PROVIDERS", () => {
	it("expands sign-in providers to both OAuth and API key auth", async () => {
		const { KNOWN_PROVIDERS } = await load();
		const google = KNOWN_PROVIDERS.find((p) => p.id === "google");
		expect(google).toMatchObject({
			authId: "gemini",
			hasOAuth: true,
			hasApiKey: true,
			apiAuthKey: "gemini:default",
			defaultModel: "google-gemini/gemini-3.5-flash",
			oauthModel: "google-gemini/gemini-3.5-flash",
			defaultProviders: ["google-gemini", "google"],
			oauthProviders: ["google-gemini", "google"],
			authKeys: ["gemini:oauth", "gemini:default"],
		});
		expect(google).not.toHaveProperty("model");
		expect(google).not.toHaveProperty("providers");
	});
});

describe("useProviderAuth", () => {
	async function setup() {
		const { useProviderAuth } = await load();
		const callTool =
			vi.fn<
				(name: string, args?: Record<string, unknown>) => Promise<string>
			>();
		const { result, wrapper } = withSetup(() => useProviderAuth(callTool));
		return { auth: result, callTool, wrapper };
	}

	it("starts Anthropic OAuth, records the URL and returns instructions", async () => {
		const { auth, callTool } = await setup();
		const reply = deferred<string>();
		callTool.mockReturnValueOnce(reply.promise);
		auth.anthropicCode.value = "stale";

		const started = auth.startAnthropic();
		expect(auth.oauthBusy.value).toBe(true);
		expect(auth.anthropicCode.value).toBe("");
		reply.resolve(
			JSON.stringify({ url: "https://claude.ai/oauth", instructions: "Go" }),
		);

		await expect(started).resolves.toBe("Go");
		expect(callTool).toHaveBeenCalledWith("auth_login_anthropic");
		expect(auth.anthropicUrl.value).toBe("https://claude.ai/oauth");
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("falls back to default Anthropic instructions and an empty URL", async () => {
		const { auth, callTool } = await setup();
		callTool.mockResolvedValueOnce("{}");

		await expect(auth.startAnthropic()).resolves.toBe(
			"Anthropic OAuth started.",
		);
		expect(auth.anthropicUrl.value).toBe("");
	});

	it("clears busy state when starting Anthropic OAuth fails", async () => {
		const { auth, callTool } = await setup();
		callTool.mockRejectedValueOnce(new Error("offline"));

		await expect(auth.startAnthropic()).rejects.toThrow("offline");
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("requires an authorization code to complete Anthropic OAuth", async () => {
		const { auth, callTool } = await setup();
		auth.anthropicCode.value = "   ";

		await expect(auth.completeAnthropic()).rejects.toThrow(
			"authorization code is required",
		);
		expect(callTool).not.toHaveBeenCalled();
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("completes Anthropic OAuth with the trimmed code", async () => {
		const { auth, callTool } = await setup();
		callTool.mockResolvedValueOnce("signed in");
		auth.anthropicCode.value = "  abc#123  ";

		await expect(auth.completeAnthropic()).resolves.toBe("signed in");
		expect(callTool).toHaveBeenCalledWith("auth_login_anthropic_complete", {
			code: "abc#123",
		});
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("clears busy state when completing Anthropic OAuth fails", async () => {
		const { auth, callTool } = await setup();
		callTool.mockRejectedValueOnce(new Error("bad code"));
		auth.anthropicCode.value = "abc";

		await expect(auth.completeAnthropic()).rejects.toThrow("bad code");
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("starts OpenAI OAuth with a countdown that times out", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-01-01T00:00:00Z"));
		const { auth, callTool } = await setup();
		const start = {
			url: "https://auth.openai.com/authorize",
			callback_url: "http://localhost:1455/auth/callback",
			browser_opened: true,
			expires_at: "2026-01-01T00:00:02.500Z",
		};
		callTool.mockResolvedValueOnce(JSON.stringify(start));

		await expect(auth.startOpenAI()).resolves.toEqual(start);
		expect(callTool).toHaveBeenCalledWith("auth_login_openai");
		expect(auth.openAIUrl.value).toBe(start.url);
		expect(auth.openAICallbackUrl.value).toBe(start.callback_url);
		expect(auth.openAIExpiresAt.value).toBe(Date.parse(start.expires_at));
		expect(auth.openAIRemainingSeconds.value).toBe(3);
		expect(auth.openAITimedOut.value).toBe(false);
		expect(auth.oauthBusy.value).toBe(false);
		expect(vi.getTimerCount()).toBe(1);

		vi.advanceTimersByTime(1000);
		expect(auth.openAIRemainingSeconds.value).toBe(2);
		expect(vi.getTimerCount()).toBe(1);

		vi.advanceTimersByTime(2000);
		expect(auth.openAIRemainingSeconds.value).toBe(0);
		expect(auth.openAITimedOut.value).toBe(true);
		// The countdown stops itself once no sign-in is still pending.
		expect(vi.getTimerCount()).toBe(0);
	});

	it("leaves the OpenAI countdown unset without a valid expiry", async () => {
		vi.useFakeTimers();
		const { auth, callTool } = await setup();
		callTool.mockResolvedValueOnce(JSON.stringify({ expires_at: "soon" }));

		await auth.startOpenAI();
		expect(auth.openAIUrl.value).toBe("");
		expect(auth.openAICallbackUrl.value).toBe("");
		expect(auth.openAIExpiresAt.value).toBeNull();
		expect(auth.openAIRemainingSeconds.value).toBeNull();
		expect(auth.openAITimedOut.value).toBe(false);

		vi.advanceTimersByTime(1000);
		expect(vi.getTimerCount()).toBe(0);
	});

	it("starts Gemini OAuth and keeps one countdown across restarts", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-01-01T00:00:00Z"));
		const { auth, callTool } = await setup();
		callTool.mockResolvedValue(
			JSON.stringify({
				url: "https://accounts.google.com/o/oauth2",
				callback_url: "http://localhost:8085/oauth2callback",
				expires_at: "2026-01-01T00:05:00Z",
			}),
		);

		await auth.startGemini();
		expect(callTool).toHaveBeenCalledWith("auth_login_gemini");
		expect(auth.geminiUrl.value).toBe("https://accounts.google.com/o/oauth2");
		expect(auth.geminiCallbackUrl.value).toBe(
			"http://localhost:8085/oauth2callback",
		);
		expect(auth.geminiRemainingSeconds.value).toBe(300);
		expect(auth.geminiTimedOut.value).toBe(false);

		vi.advanceTimersByTime(1000);
		await auth.startGemini();
		// Starting again resets the countdown without stacking a second timer.
		expect(vi.getTimerCount()).toBe(1);
		expect(auth.geminiRemainingSeconds.value).toBe(299);

		vi.advanceTimersByTime(300_000);
		expect(auth.geminiTimedOut.value).toBe(true);
		expect(vi.getTimerCount()).toBe(0);
	});

	it("clears busy state when a callback sign-in fails to start", async () => {
		const { auth, callTool } = await setup();
		callTool.mockRejectedValueOnce(new Error("port in use"));

		await expect(auth.startGemini()).rejects.toThrow("port in use");
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("completes OpenAI, Gemini and Copilot sign-ins", async () => {
		const { auth, callTool } = await setup();
		callTool.mockImplementation(async (name) => `${name} ok`);

		await expect(auth.completeOpenAI()).resolves.toBe(
			"auth_login_openai_complete ok",
		);
		await expect(auth.completeGemini()).resolves.toBe(
			"auth_login_gemini_complete ok",
		);
		await expect(auth.completeCopilot()).resolves.toBe(
			"auth_login_github_copilot_complete ok",
		);
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("holds busy state while a sign-in completes and clears it on failure", async () => {
		const { auth, callTool } = await setup();
		for (const complete of [
			auth.completeOpenAI,
			auth.completeGemini,
			auth.completeCopilot,
		]) {
			const reply = deferred<string>();
			callTool.mockReturnValueOnce(reply.promise);
			const pending = complete();
			expect(auth.oauthBusy.value).toBe(true);
			reply.reject(new Error("denied"));
			await expect(pending).rejects.toThrow("denied");
			expect(auth.oauthBusy.value).toBe(false);
		}
	});

	it("starts Copilot device sign-in and records the user code", async () => {
		const { auth, callTool } = await setup();
		const reply = {
			user_code: "ABCD-1234",
			verification_uri: "https://github.com/login/device",
		};
		callTool.mockResolvedValueOnce(JSON.stringify(reply));

		await expect(auth.startCopilot()).resolves.toEqual(reply);
		expect(callTool).toHaveBeenCalledWith("auth_login_github_copilot");
		expect(auth.copilotUserCode.value).toBe("ABCD-1234");
		expect(auth.copilotVerifyUrl.value).toBe("https://github.com/login/device");
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("defaults missing Copilot fields and clears busy state on failure", async () => {
		const { auth, callTool } = await setup();
		callTool.mockResolvedValueOnce("{}");
		await auth.startCopilot();
		expect(auth.copilotUserCode.value).toBe("");
		expect(auth.copilotVerifyUrl.value).toBe("");

		callTool.mockRejectedValueOnce(new Error("rate limited"));
		await expect(auth.startCopilot()).rejects.toThrow("rate limited");
		expect(auth.oauthBusy.value).toBe(false);
	});

	it("starting another sign-in clears every pending one", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-01-01T00:00:00Z"));
		const { auth, callTool } = await setup();
		callTool.mockResolvedValueOnce(
			JSON.stringify({
				url: "https://auth.openai.com",
				callback_url: "http://localhost:1455",
				expires_at: "2026-01-01T00:10:00Z",
			}),
		);
		await auth.startOpenAI();
		expect(vi.getTimerCount()).toBe(1);

		callTool.mockResolvedValueOnce(
			JSON.stringify({ user_code: "X", verification_uri: "https://gh" }),
		);
		await auth.startCopilot();

		expect(auth.openAIUrl.value).toBe("");
		expect(auth.openAICallbackUrl.value).toBe("");
		expect(auth.openAIExpiresAt.value).toBeNull();
		expect(auth.copilotUserCode.value).toBe("X");
		expect(vi.getTimerCount()).toBe(0);
	});

	it("clearOAuthState resets all sign-in fields", async () => {
		const { auth } = await setup();
		auth.anthropicUrl.value = "a";
		auth.anthropicCode.value = "b";
		auth.openAIUrl.value = "c";
		auth.openAICallbackUrl.value = "d";
		auth.openAIExpiresAt.value = 1;
		auth.geminiUrl.value = "e";
		auth.geminiCallbackUrl.value = "f";
		auth.geminiExpiresAt.value = 2;
		auth.copilotUserCode.value = "g";
		auth.copilotVerifyUrl.value = "h";

		auth.clearOAuthState();

		expect(auth.anthropicUrl.value).toBe("");
		expect(auth.anthropicCode.value).toBe("");
		expect(auth.openAIUrl.value).toBe("");
		expect(auth.openAICallbackUrl.value).toBe("");
		expect(auth.openAIExpiresAt.value).toBeNull();
		expect(auth.geminiUrl.value).toBe("");
		expect(auth.geminiCallbackUrl.value).toBe("");
		expect(auth.geminiExpiresAt.value).toBeNull();
		expect(auth.copilotUserCode.value).toBe("");
		expect(auth.copilotVerifyUrl.value).toBe("");
	});

	it("stops the countdown when the component unmounts", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-01-01T00:00:00Z"));
		const { auth, callTool, wrapper } = await setup();
		callTool.mockResolvedValueOnce(
			JSON.stringify({ expires_at: "2026-01-01T00:10:00Z" }),
		);
		await auth.startGemini();
		expect(vi.getTimerCount()).toBe(1);

		wrapper.unmount();

		expect(vi.getTimerCount()).toBe(0);
	});
});

describe("useProviderStatus", () => {
	const cli = {
		name: "claude",
		installed: true,
		status: "ok",
		signed_in: true,
	};

	it("starts from the localStorage cache", async () => {
		localStorage.setItem(CACHE_KEY, JSON.stringify([cli]));
		const { useProviderStatus } = await load();
		const { clis } = useProviderStatus({ refreshOnMount: false });

		expect(clis.value).toHaveLength(1);
		expect(clis.value?.[0]).toMatchObject({
			name: "claude",
			installed: true,
			status: "ok",
			signedIn: true,
		});
		expect(mcpCallTool).not.toHaveBeenCalled();
	});

	it("starts empty when the cache is missing or unreadable", async () => {
		let mod = await load();
		expect(mod.useProviderStatus({ refreshOnMount: false }).clis.value).toBe(
			null,
		);

		localStorage.setItem(CACHE_KEY, "{not json");
		mod = await load();
		expect(mod.useProviderStatus({ refreshOnMount: false }).clis.value).toBe(
			null,
		);
	});

	it("refreshes on mount and caches the result", async () => {
		const { useProviderStatus } = await load();
		mcpCallTool.mockResolvedValueOnce(JSON.stringify({ clis: [cli] }));

		const { result } = withSetup(() => useProviderStatus());
		expect(result.refreshing.value).toBe(true);
		await vi.waitFor(() => expect(result.refreshing.value).toBe(false));

		expect(mcpCallTool).toHaveBeenCalledWith("provider_cli_list", {});
		expect(result.clis.value?.map((c) => c.name)).toEqual(["claude"]);
		expect(result.error.value).toBe("");
		expect(JSON.parse(localStorage.getItem(CACHE_KEY) ?? "null")).toEqual(
			result.clis.value,
		);
	});

	it("does not refresh on mount when asked not to", async () => {
		const { useProviderStatus } = await load();
		withSetup(() => useProviderStatus({ refreshOnMount: false }));
		await Promise.resolve();
		expect(mcpCallTool).not.toHaveBeenCalled();
	});

	it("shares state across callers and an in-flight plain refresh", async () => {
		const { useProviderStatus } = await load();
		const reply = deferred<string>();
		mcpCallTool.mockReturnValueOnce(reply.promise);
		const a = useProviderStatus({ refreshOnMount: false });
		const b = useProviderStatus({ refreshOnMount: false });

		const first = a.refresh();
		const second = b.refresh();
		expect(second).toBe(first);
		expect(b.refreshing.value).toBe(true);
		reply.resolve(JSON.stringify([cli]));
		await first;

		expect(mcpCallTool).toHaveBeenCalledTimes(1);
		expect(b.clis.value?.[0].name).toBe("claude");
		expect(b.refreshing.value).toBe(false);
	});

	it("queues a model refresh behind one already in flight", async () => {
		const { useProviderStatus } = await load();
		const reply = deferred<string>();
		mcpCallTool
			.mockReturnValueOnce(reply.promise)
			.mockResolvedValueOnce(JSON.stringify([{ ...cli, name: "codex" }]));
		const { refresh, clis } = useProviderStatus({ refreshOnMount: false });

		const plain = refresh();
		const models = refresh({ refreshModels: true });
		expect(mcpCallTool).toHaveBeenCalledTimes(1);
		reply.resolve(JSON.stringify([cli]));
		await plain;
		await models;

		expect(mcpCallTool).toHaveBeenNthCalledWith(1, "provider_cli_list", {});
		expect(mcpCallTool).toHaveBeenNthCalledWith(2, "provider_cli_list", {
			refresh_models: true,
		});
		expect(clis.value?.map((c) => c.name)).toEqual(["codex"]);
	});

	it("reports refresh errors and keeps the previous list", async () => {
		localStorage.setItem(CACHE_KEY, JSON.stringify([cli]));
		const { useProviderStatus } = await load();
		const { refresh, clis, error, refreshing } = useProviderStatus({
			refreshOnMount: false,
		});

		mcpCallTool.mockRejectedValueOnce(new Error("core down"));
		await refresh();
		expect(error.value).toBe("core down");
		expect(clis.value?.[0].name).toBe("claude");
		expect(refreshing.value).toBe(false);

		mcpCallTool.mockRejectedValueOnce("plain failure");
		await refresh();
		expect(error.value).toBe("plain failure");

		mcpCallTool.mockResolvedValueOnce("[]");
		await refresh();
		expect(error.value).toBe("");
		expect(clis.value).toEqual([]);
	});

	it("keeps the refreshed list in memory when storage fails", async () => {
		const { useProviderStatus } = await load();
		vi.spyOn(localStorage, "setItem").mockImplementation(() => {
			throw new Error("QuotaExceededError");
		});
		mcpCallTool.mockResolvedValueOnce(JSON.stringify([cli]));
		const { refresh, clis, error } = useProviderStatus({
			refreshOnMount: false,
		});

		await refresh();

		expect(clis.value?.[0].name).toBe("claude");
		expect(error.value).toBe("");
		expect(localStorage.getItem(CACHE_KEY)).toBeNull();
	});
});
