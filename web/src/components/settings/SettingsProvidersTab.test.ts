// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive, ref } from "vue";
import type { CLIProvider } from "../../lib/cliProviders";
import { settingsViewContextKey } from "./context";

const status = vi.hoisted(() => ({
	clis: null as unknown as import("vue").Ref<CLIProvider[] | null>,
	refreshing: null as unknown as import("vue").Ref<boolean>,
	error: null as unknown as import("vue").Ref<string>,
	refresh: vi.fn(),
	options: [] as unknown[],
}));

vi.mock("../../composables/useProviderAuth", () => ({
	useProviderStatus: (opts: unknown) => {
		status.options.push(opts);
		return status;
	},
}));

import SettingsProvidersTab from "./SettingsProvidersTab.vue";

function cli(overrides: Partial<CLIProvider> = {}): CLIProvider {
	return {
		name: "claude",
		installed: true,
		status: "ok",
		statusNote: "",
		skillsNote: "",
		binary: "claude",
		path: "/usr/local/bin/claude",
		version: "1.2.3",
		versionNote: "",
		signedIn: true,
		auth: "signed in",
		quota: "",
		tracksQuota: false,
		quotaError: "",
		models: [],
		modelNote: "",
		defaultModel: "",
		projectsNote: "",
		...overrides,
	};
}

function makeContext(overrides: Record<string, unknown> = {}) {
	return reactive({
		activeTab: "providers",
		configuredProviders: [] as unknown[],
		oauthBusy: false,
		reauthorizeProvider: vi.fn(),
		providerAddSelection: "",
		deleteProviderConnection: vi.fn(),
		deleteProviderCredential: vi.fn(),
		availableProviderOptions: [] as { key: string; label: string }[],
		providerBaseURIValue: "",
		providerApiKeyValue: "",
		providerRemoveToken: false,
		addProviderEndpoint: vi.fn(),
		addProviderApiKey: vi.fn(),
		addProviderOAuth: vi.fn(),
		anthropicUrl: "",
		anthropicCode: "",
		completeAnthropic: vi.fn(),
		openAIUrl: "",
		openAICallbackUrl: "",
		openAITimedOut: false,
		openAIRemainingSeconds: null as number | null,
		formatCountdown: (s: number | null) => `${s ?? 0}s`,
		completeOpenAI: vi.fn(),
		geminiUrl: "",
		geminiCallbackUrl: "",
		geminiTimedOut: false,
		geminiRemainingSeconds: null as number | null,
		completeGemini: vi.fn(),
		copilotUserCode: "",
		copilotVerifyUrl: "",
		completeCopilot: vi.fn(),
		secretName: "",
		secretValue: "",
		addSecret: vi.fn(),
		secretOverwriteName: "",
		confirmOverwriteSecret: vi.fn(),
		extraSecrets: [] as string[],
		deleteSecret: vi.fn(),
		refreshCredentials: vi.fn(),
		...overrides,
	});
}

type Ctx = ReturnType<typeof makeContext>;

let wrapper: VueWrapper | null = null;

beforeEach(() => {
	status.clis = ref<CLIProvider[] | null>([]);
	status.refreshing = ref(false);
	status.error = ref("");
	status.refresh.mockReset();
	status.refresh.mockResolvedValue(undefined);
	status.options = [];
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

async function mountTab(ctx: Ctx) {
	wrapper = mount(SettingsProvidersTab, {
		global: { provide: { [settingsViewContextKey as symbol]: ctx } },
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

function button(w: VueWrapper, text: string) {
	const found = w.findAll("button").find((b) => b.text().includes(text));
	if (!found) throw new Error(`no button with text ${text}`);
	return found;
}

describe("SettingsProvidersTab", () => {
	it("throws without the settings view context", () => {
		const spy = vi.spyOn(console, "warn").mockImplementation(() => {});
		expect(() => mount(SettingsProvidersTab)).toThrow(
			"Settings view context is not available.",
		);
		spy.mockRestore();
	});

	it("probes CLIs only once the Providers tab is active", async () => {
		const ctx = makeContext({ activeTab: "general" });
		await mountTab(ctx);
		expect(status.options).toEqual([{ refreshOnMount: false }]);
		expect(status.refresh).not.toHaveBeenCalled();
		ctx.activeTab = "providers";
		await flushPromises();
		expect(status.refresh).toHaveBeenCalledTimes(1);
	});

	it("renders configured providers by auth type and wires their actions", async () => {
		const ctx = makeContext({
			configuredProviders: [
				{
					key: "openai:oauth",
					provider: "openai",
					providerLabel: "OpenAI",
					authType: "oauth",
					oauthStatus: "valid",
				},
				{
					key: "ollama:endpoint",
					provider: "ollama",
					providerLabel: "Ollama",
					authType: "endpoint",
					baseURI: "http://localhost:11434",
					hasAPIKey: false,
				},
				{
					key: "lmstudio:endpoint",
					provider: "lmstudio",
					providerLabel: "LM Studio",
					authType: "endpoint",
					baseURI: "http://localhost:1234",
					hasAPIKey: true,
				},
				{
					key: "vllm:endpoint",
					provider: "vllm",
					providerLabel: "vLLM",
					authType: "endpoint",
					baseURI: "",
					hasAPIKey: true,
				},
				{
					key: "anthropic:default",
					provider: "anthropic",
					providerLabel: "Anthropic",
					authType: "apikey",
				},
			],
		});
		const w = await mountTab(ctx);
		const text = w.text();
		expect(text).toContain("OAuth");
		expect(text).toContain("Authorized");
		expect(text).toContain("http://localhost:11434");
		expect(text).toContain("No bearer token");
		expect(text).toContain("Bearer token configured");
		expect(text).toContain("API Key");
		// A token-only endpoint still shows as an endpoint on the default URI.
		expect(text).toContain("Default endpoint");

		await button(w, "Re-authorize").trigger("click");
		expect(ctx.reauthorizeProvider).toHaveBeenCalledWith("openai");

		await w.find('[title="Remove ollama:endpoint"]').trigger("click");
		expect(ctx.deleteProviderConnection).toHaveBeenCalledWith("ollama");
		await w.find('[title="Remove anthropic:default"]').trigger("click");
		expect(ctx.deleteProviderCredential).toHaveBeenCalledWith(
			"anthropic:default",
		);
		await w.find('[title="Remove openai:oauth"]').trigger("click");
		expect(ctx.deleteProviderCredential).toHaveBeenCalledWith("openai:oauth");

		// Edit opens the endpoint form labelled with the configured provider.
		await button(w, "Edit").trigger("click");
		expect(ctx.providerAddSelection).toBe("ollama:endpoint");
		const form = w.find('[data-testid="provider-add-form"]');
		expect(form.text()).toContain("Ollama");
	});

	it("renders installed CLI rows with status, quota and models", async () => {
		status.clis.value = [
			cli({
				name: "claude",
				quota: "42% used",
				models: ["claude/opus", "claude/sonnet"],
				defaultModel: "opus",
				modelNote: "cached 1h ago",
				skillsNote: "2 skills stale",
			}),
			cli({
				name: "codex",
				status: "warn",
				statusNote: "update available",
				signedIn: false,
				auth: "signed out",
				path: "",
				binary: "codex",
				version: "",
				quotaError: "quota endpoint down",
				models: ["codex/gpt"],
			}),
			cli({
				name: "gemini",
				status: "unknown",
				signedIn: false,
				auth: "unknown",
				modelNote: "no model list",
			}),
		];
		const w = await mountTab(makeContext());
		const claude = w.find('[data-cli="claude"]');
		expect(claude.attributes("data-status")).toBe("ok");
		expect(claude.find('[data-field="status-dot"]').classes()).toContain(
			"bg-green-500",
		);
		expect(claude.find('[data-field="skills-note"]').text()).toBe(
			"2 skills stale",
		);
		expect(claude.find('[data-field="quota"]').text()).toContain("42% used");
		expect(claude.find('[data-field="auth"]').classes()).toContain(
			"text-green-600",
		);
		const models = claude.find('[data-field="models"]');
		expect(models.text()).toContain("2 models");
		expect(models.text()).toContain("default opus");
		expect(models.text()).toContain("cached 1h ago");
		expect(models.find("[data-default]").text()).toContain("claude/opus");
		expect(models.findAll("[data-default]")).toHaveLength(1);

		const codex = w.find('[data-cli="codex"]');
		expect(codex.find('[data-field="status-note"]').text()).toBe(
			"update available",
		);
		expect(codex.text()).toContain("version unknown");
		expect(codex.text()).toContain("codex");
		expect(codex.find('[data-field="quota"]').text()).toContain(
			"quota endpoint down",
		);
		expect(codex.find('[data-field="auth"]').classes()).toContain(
			"text-amber-600",
		);
		expect(codex.find('[data-field="models"]').text()).toContain("1 model");
		expect(codex.find("[data-default]").exists()).toBe(false);

		const gemini = w.find('[data-cli="gemini"]');
		expect(gemini.find('[data-field="auth"]').classes()).toContain(
			"text-gray-500",
		);
		expect(gemini.find('[data-field="models"]').text()).toBe("no model list");
		expect(w.find('[data-testid="providers-missing-clis"]').exists()).toBe(
			false,
		);
	});

	it("collapses missing CLIs into one line", async () => {
		status.clis.value = [
			cli({
				name: "aider",
				installed: false,
				status: "missing",
				signedIn: false,
				binary: "aider",
				modelNote: "install to list models",
			}),
			cli({
				name: "goose",
				installed: false,
				status: "missing",
				signedIn: false,
				binary: "goose",
			}),
		];
		const w = await mountTab(makeContext());
		const row = w.find('[data-testid="providers-missing-clis"]');
		expect(row.text()).toContain("Not installed:");
		expect(row.text()).toContain("aider, goose");
		expect(row.find('[data-cli="aider"]').text()).toContain(
			"aider not on PATH",
		);
		expect(row.find('[data-cli="aider"] [data-field="models"]').text()).toBe(
			"· install to list models",
		);
		expect(row.find('[data-cli="goose"] [data-field="models"]').exists()).toBe(
			false,
		);
	});

	it("shows checking and error states and refreshes CLIs on demand", async () => {
		status.clis.value = null;
		status.refreshing.value = true;
		const w = await mountTab(makeContext());
		expect(w.find('[data-testid="providers-refreshing"]').exists()).toBe(true);
		expect(w.text()).toContain("Checking CLI providers…");
		expect(
			w.find('[data-testid="providers-check-again"]').attributes("disabled"),
		).toBeDefined();

		status.refreshing.value = false;
		status.error.value = "doctor failed";
		await flushPromises();
		expect(w.text()).toContain(
			"Couldn't read the CLI providers: doctor failed",
		);
		expect(w.text()).not.toContain("Checking CLI providers…");

		status.refresh.mockClear();
		await w.find('[data-testid="providers-check-again"]').trigger("click");
		expect(status.refresh).toHaveBeenCalledTimes(1);
		await w.find('[data-testid="providers-refresh-models"]').trigger("click");
		expect(status.refresh).toHaveBeenLastCalledWith({ refreshModels: true });
	});

	it("adds a provider through the API key form", async () => {
		const ctx = makeContext({
			availableProviderOptions: [
				{ key: "anthropic:apikey", label: "Anthropic API key" },
			],
		});
		const w = await mountTab(ctx);
		ctx.providerAddSelection = "anthropic:apikey";
		await flushPromises();
		const form = w.find('[data-testid="provider-add-form"]');
		expect(form.text()).toContain("Anthropic API key");
		const add = button(w, "Add");
		expect(add.attributes("disabled")).toBeDefined();
		await form.find('input[type="password"]').setValue("sk-123");
		expect(ctx.providerApiKeyValue).toBe("sk-123");
		expect(add.attributes("disabled")).toBeUndefined();
		await add.trigger("click");
		expect(ctx.addProviderApiKey).toHaveBeenCalled();

		await w.find('[data-testid="provider-add-cancel"]').trigger("click");
		expect(ctx.providerAddSelection).toBe("");
		expect(w.find('[data-testid="provider-add-form"]').exists()).toBe(false);
	});

	it("adds a provider through the endpoint form", async () => {
		const ctx = makeContext({ providerAddSelection: "custom:endpoint" });
		const w = await mountTab(ctx);
		const form = w.find('[data-testid="provider-add-form"]');
		// No option or configured entry names it, so the raw key is the label.
		expect(form.text()).toContain("custom:endpoint");
		await form.find('input[type="text"]').setValue("http://example.test");
		await form.find('input[type="password"]').setValue("tok");
		expect(ctx.providerBaseURIValue).toBe("http://example.test");
		expect(ctx.providerApiKeyValue).toBe("tok");
		await button(w, "Save").trigger("click");
		expect(ctx.addProviderEndpoint).toHaveBeenCalled();
	});

	it("offers to keep or remove an edited endpoint's stored token", async () => {
		const ctx = makeContext({
			configuredProviders: [
				{
					key: "ollama:endpoint",
					provider: "ollama",
					providerLabel: "Ollama",
					authType: "endpoint",
					baseURI: "http://127.0.0.1:11434",
					hasAPIKey: true,
				},
			],
		});
		const w = await mountTab(ctx);
		// A new endpoint has nothing to keep.
		ctx.providerAddSelection = "custom:endpoint";
		await flushPromises();
		const token = () => w.find('[data-testid="provider-endpoint-token"]');
		expect(token().attributes("placeholder")).toBe("Bearer token (optional)");
		expect(
			w.find('[data-testid="provider-endpoint-remove-token"]').exists(),
		).toBe(false);

		// Editing the Ollama row keeps its token unless Remove token is ticked.
		ctx.providerAddSelection = "ollama:endpoint";
		await flushPromises();
		expect(token().attributes("placeholder")).toBe("Leave blank to keep token");
		const remove = w.find(
			'[data-testid="provider-endpoint-remove-token"] input',
		);
		await remove.setValue(true);
		expect(ctx.providerRemoveToken).toBe(true);
		expect(token().attributes("disabled")).toBeDefined();
	});

	it("authorizes an OAuth provider and reflects the busy state", async () => {
		const ctx = makeContext({ providerAddSelection: "openai:oauth" });
		const w = await mountTab(ctx);
		await button(w, "Authorize").trigger("click");
		expect(ctx.addProviderOAuth).toHaveBeenCalled();
		ctx.oauthBusy = true;
		await flushPromises();
		const busy = button(w, "Authorizing…");
		expect(busy.attributes("disabled")).toBeDefined();
	});

	it("completes the Anthropic code flow", async () => {
		const ctx = makeContext({ anthropicUrl: "https://claude.ai/oauth?x=1" });
		const w = await mountTab(ctx);
		expect(w.find('a[href="https://claude.ai/oauth?x=1"]').exists()).toBe(true);
		const complete = button(w, "Complete");
		expect(complete.attributes("disabled")).toBeDefined();
		await w.find('input[placeholder="Paste code here…"]').setValue("abc#def");
		expect(ctx.anthropicCode).toBe("abc#def");
		await complete.trigger("click");
		expect(ctx.completeAnthropic).toHaveBeenCalled();
	});

	it("shows the OpenAI and Gemini callback flows and their timeouts", async () => {
		const ctx = makeContext({
			openAIUrl: "https://auth.openai.com/x",
			openAICallbackUrl: "http://localhost:1455/cb",
			openAIRemainingSeconds: 90,
			geminiUrl: "https://accounts.google.com/x",
			geminiCallbackUrl: "http://localhost:8085/cb",
			geminiRemainingSeconds: 30,
		});
		const w = await mountTab(ctx);
		const text = w.text();
		expect(text).toContain("http://localhost:1455/cb");
		expect(text).toContain("Callback expires in 90s.");
		expect(text).toContain("http://localhost:8085/cb");
		expect(text).toContain("Callback expires in 30s.");

		const completes = w
			.findAll("button")
			.filter((b) => b.text().includes("I've authorized — Complete"));
		expect(completes).toHaveLength(2);
		await completes[0].trigger("click");
		expect(ctx.completeOpenAI).toHaveBeenCalled();
		await completes[1].trigger("click");
		expect(ctx.completeGemini).toHaveBeenCalled();

		ctx.oauthBusy = true;
		await flushPromises();
		expect(
			w
				.findAll("button")
				.filter((b) => b.text().includes("Waiting for authorization…")),
		).toHaveLength(2);

		ctx.openAITimedOut = true;
		ctx.geminiTimedOut = true;
		await flushPromises();
		expect(w.text()).toContain(
			"This OpenAI Codex callback timed out. Start the flow again.",
		);
		expect(w.text()).toContain(
			"This Gemini callback timed out. Start the flow again.",
		);
		const timedOut = w
			.findAll("button")
			.filter((b) => b.text() === "Timed out");
		expect(timedOut).toHaveLength(2);
		for (const b of timedOut) expect(b.attributes("disabled")).toBeDefined();
	});

	it("runs the Copilot device flow and copies the code", async () => {
		vi.useFakeTimers();
		const writeText = vi.fn().mockResolvedValue(undefined);
		vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
		const ctx = makeContext({
			copilotUserCode: "ABCD-1234",
			copilotVerifyUrl: "https://github.com/login/device",
		});
		const w = await mountTab(ctx);
		const flow = w.find("#copilot-device-flow");
		expect(
			flow.find('a[href="https://github.com/login/device"]').exists(),
		).toBe(true);
		const input = flow.find("input[readonly]");
		expect((input.element as HTMLInputElement).value).toBe("ABCD-1234");
		const select = vi.spyOn(input.element as HTMLInputElement, "select");
		await input.trigger("click");
		expect(select).toHaveBeenCalled();

		await button(w, "Copy").trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalledWith("ABCD-1234");
		expect(button(w, "Copied").exists()).toBe(true);
		vi.advanceTimersByTime(1500);
		await flushPromises();
		expect(button(w, "Copy").text()).toBe("Copy");

		await button(w, "I've authorized on GitHub — Complete").trigger("click");
		expect(ctx.completeCopilot).toHaveBeenCalled();
		ctx.oauthBusy = true;
		await flushPromises();
		expect(flow.text()).toContain("Waiting for authorization…");
	});

	it("falls back to execCommand when the clipboard API fails", async () => {
		const writeText = vi.fn().mockRejectedValue(new Error("denied"));
		vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
		const execCommand = vi.fn().mockReturnValue(true);
		Object.defineProperty(document, "execCommand", {
			value: execCommand,
			configurable: true,
		});
		const ctx = makeContext({ copilotUserCode: "WXYZ-9999" });
		const w = await mountTab(ctx);
		const inputsBefore = document.body.querySelectorAll("input").length;
		await button(w, "Copy").trigger("click");
		await flushPromises();
		expect(execCommand).toHaveBeenCalledWith("copy");
		// The temporary input is removed again.
		expect(document.body.querySelectorAll("input").length).toBe(inputsBefore);
		expect(button(w, "Copied").exists()).toBe(true);
	});

	it("skips copying an empty code", async () => {
		const writeText = vi.fn().mockResolvedValue(undefined);
		vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
		const ctx = makeContext({ copilotUserCode: "X" });
		const w = await mountTab(ctx);
		ctx.copilotUserCode = "";
		// The flow hides with an empty code, so call the exposed handler.
		await (w.vm as unknown as { copyCode: () => Promise<void> }).copyCode();
		expect(writeText).not.toHaveBeenCalled();
	});

	it("shows Authorized only for a usable OAuth token", async () => {
		const oauth = (provider: string, oauthStatus: string) => ({
			key: `${provider}:oauth`,
			provider,
			providerLabel: provider,
			authType: "oauth",
			oauthStatus,
		});
		const ctx = makeContext({
			configuredProviders: [
				oauth("anthropic", "invalid"),
				oauth("openai", "expired"),
				oauth("gemini", "unknown"),
			],
		});
		const w = await mountTab(ctx);
		const text = w.text();
		expect(text).not.toContain("Authorized");
		expect(text).toContain("Invalid token: re-authorize");
		expect(text).toContain("Expired: re-authorize");
		expect(text).toContain("Checking…");
		expect(
			w.findAll("button").filter((b) => b.text() === "Re-authorize"),
		).toHaveLength(3);
	});

	it("confirms before overwriting an existing secret", async () => {
		const ctx = makeContext();
		await mountTab(ctx);
		const dialog = () =>
			document.body.querySelector('[data-testid="secret-overwrite-dialog"]');
		expect(dialog()).toBeNull();

		ctx.secretOverwriteName = "brave_key";
		await flushPromises();
		expect(dialog()?.textContent).toContain("brave_key");
		(
			document.body.querySelector(
				'[data-testid="secret-overwrite-dialog-cancel"]',
			) as HTMLButtonElement
		).click();
		await flushPromises();
		expect(ctx.secretOverwriteName).toBe("");
		expect(ctx.confirmOverwriteSecret).not.toHaveBeenCalled();

		ctx.secretOverwriteName = "brave_key";
		await flushPromises();
		(
			document.body.querySelector(
				'[data-testid="secret-overwrite-dialog-confirm"]',
			) as HTMLButtonElement
		).click();
		await flushPromises();
		expect(ctx.confirmOverwriteSecret).toHaveBeenCalled();
		expect(ctx.secretOverwriteName).toBe("");
	});

	it("manages extra secrets", async () => {
		const ctx = makeContext();
		const w = await mountTab(ctx);
		expect(w.text()).toContain("No extra secrets stored yet.");
		await w.find('input[placeholder="brave_api_key"]').setValue("brave_key");
		await w.find('input[placeholder="…"]').setValue("secret");
		expect(ctx.secretName).toBe("brave_key");
		expect(ctx.secretValue).toBe("secret");
		await button(w, "Add").trigger("click");
		expect(ctx.addSecret).toHaveBeenCalled();

		ctx.extraSecrets = ["brave_key", "twilio_token"];
		await flushPromises();
		expect(w.text()).not.toContain("No extra secrets stored yet.");
		await w.find('[title="Delete twilio_token"]').trigger("click");
		expect(ctx.deleteSecret).toHaveBeenCalledWith("twilio_token");
		const refresh = w.find('[data-testid="extra-secrets-refresh"]');
		expect(refresh.text()).toBe("↻ Refresh");
		await refresh.trigger("click");
		expect(ctx.refreshCredentials).toHaveBeenCalled();
	});
});
