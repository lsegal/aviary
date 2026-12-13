import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { page } from "vitest/browser";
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

it("shot", async () => {
	document.documentElement.style.background = "#f9fafb";
	const ctx = makeContext({ extraSecrets: ["brave_api_key", "twilio_token"] });
	const w = await mountTab(ctx);
	(w.element as HTMLElement).style.width = "760px";
	(w.element as HTMLElement).style.padding = "16px";
	const btn = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim().endsWith("Refresh"));
	const card = btn!.parentElement as HTMLElement;
	card.scrollIntoView();
	await page.screenshot({ path: "/tmp/shot2784.png", element: card });
	expect(btn!.textContent?.trim()).toBe("↻ Refresh");
});
