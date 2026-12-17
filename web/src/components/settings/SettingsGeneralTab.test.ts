// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import type { GeneralFieldErrors } from "../../lib/generalSettingsValidation";
import ModelSelector from "../ModelSelector.vue";
import SecretSelect from "../SecretSelect.vue";
import { AppSelect } from "../ui/select";
import { settingsViewContextKey } from "./context";
import DisableTokenAuthToggle from "./DisableTokenAuthToggle.vue";
import SettingsGeneralTab from "./SettingsGeneralTab.vue";

// Emits from a stubbed child; the stubs' wrapper types are too narrow to
// call $emit directly.
interface Emitter {
	props(key?: string): unknown;
	attributes(key: string): string | undefined;
	vm: { $emit(event: string, ...args: unknown[]): void };
}

function makeContext(overrides: Record<string, unknown> = {}) {
	return reactive({
		activeTab: "general",
		availableModelOptions: ["anthropic/claude", "openai/gpt"],
		approvalModes: [
			{ value: "ask", label: "Ask" },
			{ value: "full", label: "Full" },
		],
		draft: {
			models: { defaults: { model: "", fallbacks: [] as string[] } },
			approval: { mode: "", chat: "" },
			browser: { binary: "", headless: false, reuse_tabs: false },
			server: {
				tls: { cert: "", key: "" },
				external_access: false,
				no_tls: false,
				auto_update: false,
				disable_token_auth: false,
			},
		},
		cdpPortInput: "9222",
		serverPortInput: "16677",
		concurrencyInput: "",
		generalFieldErrors: {
			concurrency: null,
			serverPort: null,
			cdpPort: null,
		} as GeneralFieldErrors,
		updateCDPPortInput: vi.fn(),
		updateServerPortInput: vi.fn(),
		webSearchSecretRef: "",
		webSearchSecretOptions: [] as string[],
		openWebSearchSecretModal: vi.fn(),
		...overrides,
	});
}

let wrapper: VueWrapper | null = null;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

function mountTab(ctx = makeContext()) {
	wrapper = mount(SettingsGeneralTab, {
		global: {
			provide: { [settingsViewContextKey as symbol]: ctx },
			stubs: {
				ModelSelector: true,
				SecretSelect: true,
				AppSelect: true,
				SettingsAgentList: true,
				DisableTokenAuthToggle: true,
			},
		},
	});
	return { wrapper, ctx };
}

function byTestId(w: VueWrapper, component: unknown, id: string): Emitter {
	const found = (
		w.findAllComponents(component as never) as unknown as Emitter[]
	).find(
		(c) => c.props("dataTestid") === id || c.attributes("data-testid") === id,
	);
	if (!found) throw new Error(`no component ${id}`);
	return found;
}

function inputByPlaceholder(w: VueWrapper, placeholder: string) {
	return w.find(`input[placeholder="${placeholder}"]`);
}

function checkboxByLabel(w: VueWrapper, text: string) {
	const label = w.findAll("label").find((l) => l.text().includes(text));
	if (!label) throw new Error(`no checkbox ${text}`);
	return label.find('input[type="checkbox"]');
}

describe("SettingsGeneralTab", () => {
	it("throws when mounted without the settings view context", () => {
		const errors = vi.spyOn(console, "warn").mockImplementation(() => {});
		expect(() =>
			mount(SettingsGeneralTab, {
				global: { stubs: { SettingsAgentList: true } },
			}),
		).toThrow("Settings view context is not available.");
		errors.mockRestore();
	});

	it("hides the section when another tab is active", () => {
		const { wrapper } = mountTab(makeContext({ activeTab: "display" }));
		expect(wrapper.find("section").attributes("style")).toContain(
			"display: none",
		);
	});

	it("writes default model and fallback selections into the draft", async () => {
		const { wrapper, ctx } = mountTab();
		const model = byTestId(wrapper, ModelSelector, "default-model-selector");
		expect(model.props("options")).toEqual(ctx.availableModelOptions);
		model.vm.$emit("update:modelValue", "openai/gpt");
		byTestId(wrapper, ModelSelector, "default-fallbacks-selector").vm.$emit(
			"update:modelValue",
			["anthropic/claude"],
		);
		expect(ctx.draft.models.defaults.model).toBe("openai/gpt");
		expect(ctx.draft.models.defaults.fallbacks).toEqual(["anthropic/claude"]);
	});

	it("offers the approval modes with their default choices first", () => {
		const { wrapper, ctx } = mountTab();
		const mode = byTestId(wrapper, AppSelect, "approval-mode");
		const chat = byTestId(wrapper, AppSelect, "approval-chat");
		expect(mode.props("options")).toEqual([
			{ value: "", label: "Auto (default)" },
			...ctx.approvalModes,
		]);
		expect(chat.props("options")).toEqual([
			{ value: "", label: "Same as approval mode" },
			...ctx.approvalModes,
		]);
		mode.vm.$emit("update:modelValue", "full");
		chat.vm.$emit("update:modelValue", "ask");
		expect(ctx.draft.approval).toEqual({ mode: "full", chat: "ask" });
	});

	it("binds browser, scheduler and TLS text fields to the draft", async () => {
		const { wrapper, ctx } = mountTab();
		await inputByPlaceholder(wrapper, "/usr/bin/chromium").setValue(
			"/opt/chrome",
		);
		await inputByPlaceholder(wrapper, "auto or number").setValue("4");
		await inputByPlaceholder(wrapper, "/path/to/cert.pem").setValue(
			"/etc/cert.pem",
		);
		await inputByPlaceholder(wrapper, "/path/to/key.pem").setValue(
			"/etc/key.pem",
		);
		expect(ctx.draft.browser.binary).toBe("/opt/chrome");
		expect(ctx.concurrencyInput).toBe("4");
		expect(ctx.draft.server.tls).toEqual({
			cert: "/etc/cert.pem",
			key: "/etc/key.pem",
		});
	});

	it("routes port input through the view's sanitizing handlers", async () => {
		const { wrapper, ctx } = mountTab();
		const cdp = inputByPlaceholder(wrapper, "9222");
		const port = inputByPlaceholder(wrapper, "16677");
		expect((cdp.element as HTMLInputElement).value).toBe("9222");
		expect((port.element as HTMLInputElement).value).toBe("16677");
		await cdp.setValue("9333");
		await port.setValue("8080");
		expect(ctx.updateCDPPortInput).toHaveBeenCalledTimes(1);
		expect(ctx.updateCDPPortInput.mock.calls[0][0].target.value).toBe("9333");
		expect(ctx.updateServerPortInput).toHaveBeenCalledTimes(1);
		expect(ctx.updateServerPortInput.mock.calls[0][0].target.value).toBe(
			"8080",
		);
	});

	it("shows inline errors for invalid numeric fields", async () => {
		const { wrapper, ctx } = mountTab();
		for (const id of [
			"cdp-port-error",
			"concurrency-error",
			"server-port-error",
		]) {
			expect(wrapper.find(`[data-testid="${id}"]`).exists()).toBe(false);
		}
		expect(
			inputByPlaceholder(wrapper, "9222").attributes("aria-invalid"),
		).toBeUndefined();
		ctx.generalFieldErrors = {
			concurrency: "bad concurrency",
			serverPort: "bad server port",
			cdpPort: "bad cdp port",
		};
		await wrapper.vm.$nextTick();
		const cases = [
			["9222", "cdp-port-error", "bad cdp port"],
			["auto or number", "concurrency-error", "bad concurrency"],
			["16677", "server-port-error", "bad server port"],
		];
		for (const [placeholder, id, text] of cases) {
			const input = inputByPlaceholder(wrapper, placeholder);
			const error = wrapper.find(`[data-testid="${id}"]`);
			expect(error.text()).toBe(text);
			expect(input.attributes("aria-invalid")).toBe("true");
			expect(input.attributes("aria-describedby")).toBe(error.attributes("id"));
		}
	});

	it("toggles browser checkboxes", async () => {
		const { wrapper, ctx } = mountTab();
		await checkboxByLabel(wrapper, "Run headless").setValue(true);
		await checkboxByLabel(wrapper, "Reuse matching tabs").setValue(true);
		expect(ctx.draft.browser.headless).toBe(true);
		expect(ctx.draft.browser.reuse_tabs).toBe(true);
	});

	it("shows the restart warning only for server changes that restart", async () => {
		const { wrapper, ctx } = mountTab();
		const warning = () =>
			wrapper.text().includes("Changing server settings will restart");
		expect(warning()).toBe(false);

		await checkboxByLabel(wrapper, "Update automatically").setValue(true);
		expect(ctx.draft.server.auto_update).toBe(true);
		expect(warning()).toBe(false);

		await checkboxByLabel(wrapper, "Expose service externally").setValue(true);
		expect(ctx.draft.server.external_access).toBe(true);
		expect(warning()).toBe(true);

		await checkboxByLabel(wrapper, "Expose service externally").setValue(false);
		await checkboxByLabel(wrapper, "Disable TLS").setValue(true);
		expect(ctx.draft.server.no_tls).toBe(true);
		expect(warning()).toBe(true);
	});

	it("passes token auth state to its toggle and stores its changes", async () => {
		const { wrapper, ctx } = mountTab();
		const toggle = wrapper.findComponent(
			DisableTokenAuthToggle,
		) as unknown as Emitter;
		expect(toggle.props("modelValue")).toBe(false);
		toggle.vm.$emit("update:modelValue", true);
		await wrapper.vm.$nextTick();
		expect(ctx.draft.server.disable_token_auth).toBe(true);
		expect(toggle.props("modelValue")).toBe(true);
		expect(wrapper.text()).toContain("Changing server settings will restart");
	});

	it("treats a missing disable_token_auth as off", () => {
		const ctx = makeContext();
		delete (ctx.draft.server as { disable_token_auth?: boolean })
			.disable_token_auth;
		const { wrapper } = mountTab(ctx);
		expect(
			(
				wrapper.findComponent(DisableTokenAuthToggle) as unknown as Emitter
			).props("modelValue"),
		).toBe(false);
	});

	it("explains how to add a web search secret when none are stored", () => {
		const { wrapper } = mountTab();
		expect(wrapper.text()).toContain("No stored secrets available yet.");
	});

	it("selects stored web search secrets and opens the add-secret modal", async () => {
		const { wrapper, ctx } = mountTab(
			makeContext({ webSearchSecretOptions: ["brave"] }),
		);
		expect(wrapper.text()).not.toContain("No stored secrets available yet.");
		const secret = byTestId(wrapper, SecretSelect, "web-search-secret");
		expect(secret.props("secrets")).toEqual(["brave"]);
		secret.vm.$emit("update:modelValue", "auth:brave");
		expect(ctx.webSearchSecretRef).toBe("auth:brave");
		secret.vm.$emit("add-secret");
		expect(ctx.openWebSearchSecretModal).toHaveBeenCalledTimes(1);
	});
});
