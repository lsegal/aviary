import { afterEach, describe, expect, it, vi } from "vitest";
import { type EffectScope, effectScope, nextTick, ref } from "vue";
import {
	isProviderCredentialKey,
	PROVIDER_CREDENTIAL_KEYS,
	useOAuthStatuses,
} from "./useProviderCredentials";

async function flush() {
	for (let i = 0; i < 5; i++) await Promise.resolve();
	await nextTick();
}

let scope: EffectScope | undefined;

afterEach(() => {
	scope?.stop();
	scope = undefined;
});

function setup(
	initial: string[],
	callTool: (name: string, args?: Record<string, unknown>) => Promise<string>,
) {
	const credentials = ref(initial);
	scope = effectScope();
	const result = scope.run(() => useOAuthStatuses(credentials, callTool));
	if (!result) throw new Error("scope did not run");
	return { credentials, ...result };
}

describe("PROVIDER_CREDENTIAL_KEYS", () => {
	it("reserves the oauth and default keys of known providers", () => {
		expect(PROVIDER_CREDENTIAL_KEYS.has("anthropic:oauth")).toBe(true);
		expect(PROVIDER_CREDENTIAL_KEYS.has("anthropic:default")).toBe(true);
		expect(PROVIDER_CREDENTIAL_KEYS.has("openai:oauth")).toBe(true);
	});

	it("matches names case-insensitively and ignores surrounding space", () => {
		expect(isProviderCredentialKey("  Anthropic:OAuth ")).toBe(true);
		expect(isProviderCredentialKey("my-secret")).toBe(false);
	});
});

describe("useOAuthStatuses", () => {
	it("reports each provider's status from a successful auth_get", async () => {
		const callTool = vi.fn(
			async (_name: string, args?: Record<string, unknown>) => {
				const status: Record<string, string> = {
					"anthropic:oauth": "valid",
					"openai:oauth": "expired",
					"gemini:oauth": "invalid",
				};
				return JSON.stringify({ oauth_status: status[args?.name as string] });
			},
		);
		const { oauthStatuses } = setup(
			[
				"anthropic:oauth",
				"openai:oauth",
				"gemini:oauth",
				"anthropic:default",
				"custom:oauth",
			],
			callTool,
		);
		await flush();

		expect(oauthStatuses.value).toEqual({
			"anthropic:oauth": "valid",
			"openai:oauth": "expired",
			"gemini:oauth": "invalid",
		});
		expect(callTool).toHaveBeenCalledTimes(3);
		expect(callTool).toHaveBeenCalledWith("auth_get", {
			name: "anthropic:oauth",
		});
	});

	it("reports unknown when auth_get rejects or returns an unrecognized body", async () => {
		const callTool = vi.fn(
			async (_name: string, args?: Record<string, unknown>) => {
				if (args?.name === "anthropic:oauth") throw new Error("boom");
				if (args?.name === "openai:oauth") return "not json";
				return JSON.stringify({ oauth_status: "weird" });
			},
		);
		const { oauthStatuses } = setup(
			["anthropic:oauth", "openai:oauth", "gemini:oauth"],
			callTool,
		);
		await flush();

		expect(oauthStatuses.value).toEqual({
			"anthropic:oauth": "unknown",
			"openai:oauth": "unknown",
			"gemini:oauth": "unknown",
		});
	});

	it("ignores a stale refresh that resolves after a newer one", async () => {
		const pending: Array<(v: string) => void> = [];
		const callTool = vi.fn(
			() => new Promise<string>((resolve) => pending.push(resolve)),
		);
		const { credentials, oauthStatuses } = setup(["anthropic:oauth"], callTool);

		credentials.value = ["openai:oauth"];
		await flush();
		expect(pending).toHaveLength(2);

		pending[1](JSON.stringify({ oauth_status: "valid" }));
		await flush();
		expect(oauthStatuses.value).toEqual({ "openai:oauth": "valid" });

		pending[0](JSON.stringify({ oauth_status: "expired" }));
		await flush();
		expect(oauthStatuses.value).toEqual({ "openai:oauth": "valid" });
	});
});
