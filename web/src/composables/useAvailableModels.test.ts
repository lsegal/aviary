import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import { providerOf, SUPPORTED_MODELS } from "../constants/models";

type CLI = { installed: boolean; models: string[] };

const callTool = vi.fn();
const clis = ref<CLI[] | null>(null);
const refresh = vi.fn(async () => {});
const providerStatusOptions = vi.fn();

vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));
vi.mock("./useProviderAuth", () => ({
	useProviderStatus: (opts: unknown) => {
		providerStatusOptions(opts);
		return { clis, refresh };
	},
}));

const { useAvailableModels } = await import("./useAvailableModels");

type Responses = Record<string, unknown>;

// Route callTool by tool name; a function value is called with the args, an
// Error value is thrown, and anything else is returned as the raw payload.
function respond(responses: Responses) {
	callTool.mockImplementation(async (name: string, args?: unknown) => {
		const value = responses[name];
		if (typeof value === "function") {
			return value(args);
		}
		if (value instanceof Error) {
			throw value;
		}
		return value ?? "";
	});
}

function modelsFor(provider: string): string[] {
	return SUPPORTED_MODELS.filter((model) => providerOf(model) === provider);
}

const unscoped = SUPPORTED_MODELS.filter((model) => !providerOf(model));

describe("useAvailableModels", () => {
	beforeEach(() => {
		callTool.mockReset();
		refresh.mockClear();
		providerStatusOptions.mockClear();
		clis.value = null;
	});

	afterEach(() => {
		vi.useRealTimers();
		vi.restoreAllMocks();
	});

	it("asks for provider status without refreshing on mount", () => {
		useAvailableModels();
		expect(providerStatusOptions).toHaveBeenCalledWith({
			refreshOnMount: false,
		});
	});

	it("lists only provider-less catalog models before credentials load", () => {
		const { availableModelOptions, credentials } = useAvailableModels();
		expect(credentials.value).toEqual([]);
		expect(availableModelOptions.value).toEqual(unscoped);
	});

	it("maps credentials to the providers whose catalog models they unlock", async () => {
		respond({
			auth_list: JSON.stringify([
				"anthropic:default",
				"gemini:oauth",
				"gemini:default",
				"openai:oauth",
				":blank",
			]),
			config_get: "",
		});
		const { availableModelOptions, credentials, refreshCredentials } =
			useAvailableModels();
		await refreshCredentials();

		expect(credentials.value).toHaveLength(5);
		const expected = SUPPORTED_MODELS.filter((model) =>
			["", "anthropic", "google-gemini", "google", "openai-codex"].includes(
				providerOf(model),
			),
		);
		expect(availableModelOptions.value).toEqual(expected);
		// gemini:* and openai:oauth never unlock the raw "gemini"/"openai" ids.
		for (const model of modelsFor("openai")) {
			expect(availableModelOptions.value).not.toContain(model);
		}
		expect(modelsFor("anthropic").length).toBeGreaterThan(0);
	});

	it("treats an empty or null auth_list payload as no credentials", async () => {
		respond({ auth_list: "   ", config_get: "" });
		const models = useAvailableModels();
		models.credentials.value = ["anthropic:default"];
		await models.refreshCredentials();
		expect(models.credentials.value).toEqual([]);

		respond({ auth_list: "null", config_get: "" });
		models.credentials.value = ["anthropic:default"];
		await models.refreshCredentials();
		expect(models.credentials.value).toEqual([]);
	});

	it("collects trimmed, deduplicated models from defaults and agents", async () => {
		respond({
			auth_list: "[]",
			config_get: JSON.stringify({
				models: {
					defaults: {
						model: " custom/default ",
						fallbacks: ["custom/fb", "", "custom/default"],
					},
				},
				agents: [
					{ model: "custom/agent", fallbacks: ["custom/agent-fb", "   "] },
					{},
					{ model: "custom/fb" },
				],
			}),
		});
		const { availableModelOptions, refreshCredentials } = useAvailableModels();
		await refreshCredentials();
		expect(availableModelOptions.value).toEqual([
			...unscoped,
			"custom/default",
			"custom/fb",
			"custom/agent",
			"custom/agent-fb",
		]);
		expect(callTool).not.toHaveBeenCalledWith("models_list", expect.anything());
	});

	it.each([
		["blank", "  "],
		["malformed", "{not json"],
		["null", "null"],
		["empty object", "{}"],
	])("adds no configured models for a %s config payload", async (_, raw) => {
		respond({ auth_list: "[]", config_get: raw });
		const { availableModelOptions, refreshCredentials } = useAvailableModels();
		await refreshCredentials();
		expect(availableModelOptions.value).toEqual(unscoped);
	});

	it("queries only configured vllm/ollama endpoints and merges their models", async () => {
		const modelsList = vi.fn((args: { provider: string }) =>
			args.provider === "vllm"
				? JSON.stringify(["vllm/a", "shared/x"])
				: JSON.stringify(["ollama/b", "shared/x"]),
		);
		respond({
			auth_list: "[]",
			config_get: JSON.stringify({
				models: {
					providers: {
						vllm: { base_uri: " http://vllm:8000 ", auth: "  " },
						ollama: { auth: " tok " },
						anthropic: { base_uri: "http://ignored" },
						unset: {},
					},
				},
			}),
			models_list: modelsList,
		});
		const { availableModelOptions, refreshCredentials } = useAvailableModels();
		await refreshCredentials();

		expect(modelsList).toHaveBeenCalledTimes(2);
		expect(modelsList).toHaveBeenCalledWith({
			provider: "vllm",
			base_uri: "http://vllm:8000",
			auth: undefined,
		});
		expect(modelsList).toHaveBeenCalledWith({
			provider: "ollama",
			base_uri: undefined,
			auth: "tok",
		});
		expect(availableModelOptions.value).toEqual([
			...unscoped,
			"vllm/a",
			"shared/x",
			"ollama/b",
		]);
	});

	it("skips endpoint providers without a base URI or auth", async () => {
		respond({
			auth_list: "[]",
			config_get: JSON.stringify({
				models: { providers: { vllm: { base_uri: " " }, ollama: {} } },
			}),
		});
		const { refreshCredentials } = useAvailableModels();
		await refreshCredentials();
		expect(callTool).not.toHaveBeenCalledWith("models_list", expect.anything());
	});

	it("ignores endpoints that fail or return malformed model lists", async () => {
		respond({
			auth_list: "[]",
			config_get: JSON.stringify({
				models: {
					providers: {
						vllm: { base_uri: "http://vllm" },
						ollama: { base_uri: "http://ollama" },
					},
				},
			}),
			models_list: (args: { provider: string }) => {
				if (args.provider === "vllm") {
					throw new Error("unreachable");
				}
				return "not json";
			},
		});
		const { availableModelOptions, refreshCredentials } = useAvailableModels();
		await refreshCredentials();
		expect(availableModelOptions.value).toEqual(unscoped);
	});

	it("clears config-backed models when config_get fails", async () => {
		respond({
			auth_list: "[]",
			config_get: JSON.stringify({
				models: {
					defaults: { model: "custom/default" },
					providers: { vllm: { base_uri: "http://vllm" } },
				},
			}),
			models_list: JSON.stringify(["vllm/a"]),
		});
		const models = useAvailableModels();
		await models.refreshCredentials();
		expect(models.availableModelOptions.value).toContain("custom/default");
		expect(models.availableModelOptions.value).toContain("vllm/a");

		respond({ auth_list: "[]", config_get: new Error("offline") });
		await models.refreshCredentials();
		expect(models.availableModelOptions.value).toEqual(unscoped);
	});

	it("propagates non-syntax errors from payload parsing as a config failure", async () => {
		respond({ auth_list: "[]", config_get: "{}" });
		const models = useAvailableModels();
		const parse = vi.spyOn(JSON, "parse");
		parse.mockImplementationOnce(() => ["custom/ok"]);
		parse.mockImplementationOnce(() => {
			throw new TypeError("boom");
		});
		await models.refreshCredentials();
		expect(models.credentials.value).toEqual(["custom/ok"]);
		expect(models.availableModelOptions.value).toEqual(unscoped);
	});

	it("adds models from installed CLIs only", () => {
		clis.value = [
			{ installed: true, models: ["claude-cli/sonnet", "shared/x"] },
			{ installed: false, models: ["codex-cli/gpt"] },
			{ installed: true, models: ["shared/x", "gemini-cli/pro"] },
		];
		const { availableModelOptions } = useAvailableModels();
		expect(availableModelOptions.value).toEqual([
			...unscoped,
			"claude-cli/sonnet",
			"shared/x",
			"gemini-cli/pro",
		]);
	});

	it("probes CLIs only when no status is cached", async () => {
		respond({ auth_list: "[]", config_get: "" });
		const models = useAvailableModels();
		await models.refreshCredentials();
		expect(refresh).toHaveBeenCalledTimes(1);

		clis.value = [];
		await models.refreshCredentials();
		expect(refresh).toHaveBeenCalledTimes(1);
	});

	it("retries auth_list with backoff and recovers on a later attempt", async () => {
		vi.useFakeTimers();
		const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
		const auth = vi
			.fn()
			.mockRejectedValueOnce(new Error("not ready"))
			.mockResolvedValueOnce("{bad")
			.mockResolvedValueOnce(JSON.stringify(["anthropic:default"]));
		respond({ auth_list: () => auth(), config_get: "" });
		const models = useAvailableModels();
		const done = models.refreshCredentials();

		await vi.advanceTimersByTimeAsync(149);
		expect(auth).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(auth).toHaveBeenCalledTimes(2);
		await vi.advanceTimersByTimeAsync(299);
		expect(auth).toHaveBeenCalledTimes(2);
		await vi.advanceTimersByTimeAsync(1);
		await done;

		expect(auth).toHaveBeenCalledTimes(3);
		expect(models.credentials.value).toEqual(["anthropic:default"]);
		expect(warn).not.toHaveBeenCalled();
	});

	it("keeps previous credentials after three failures but still refreshes config models", async () => {
		vi.useFakeTimers();
		const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
		respond({
			auth_list: "{bad",
			config_get: JSON.stringify({
				models: { defaults: { model: "custom/m" } },
			}),
		});
		const models = useAvailableModels();
		models.credentials.value = ["anthropic:default"];
		const done = models.refreshCredentials();
		await vi.advanceTimersByTimeAsync(450);
		await done;

		const authCalls = callTool.mock.calls.filter(
			([name]) => name === "auth_list",
		);
		expect(authCalls).toHaveLength(3);
		expect(models.credentials.value).toEqual(["anthropic:default"]);
		expect(models.availableModelOptions.value).toContain("custom/m");
		expect(warn).toHaveBeenCalledWith(
			"Failed to refresh credentials; keeping previous state.",
			expect.objectContaining({ message: "auth_list returned invalid JSON" }),
		);
	});
});
