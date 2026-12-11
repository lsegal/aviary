// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { DisplayPrefs } from "../../lib/displayPrefs";
import type { NavPrefs } from "../../lib/navPrefs";

const display = vi.hoisted(() => ({
	prefs: null as unknown as import("vue").Ref<DisplayPrefs>,
	set: vi.fn(),
	reset: vi.fn(),
}));
const nav = vi.hoisted(() => ({
	prefs: null as unknown as import("vue").Ref<NavPrefs>,
	reset: vi.fn(),
}));

vi.mock("../../composables/useDisplayPrefs", () => ({
	useDisplayPrefs: () => display,
}));
vi.mock("../../composables/useNavPrefs", () => ({
	useNavPrefs: () => nav,
}));

import SettingsDisplayTab from "./SettingsDisplayTab.vue";

const Blank = defineComponent({ render: () => h("div") });

let wrapper: VueWrapper | null = null;
let router: Router;
let scrollIntoView: ReturnType<typeof vi.fn>;
const originalScrollIntoView = HTMLElement.prototype.scrollIntoView;

beforeEach(() => {
	display.prefs = ref<DisplayPrefs>({
		theme: "system",
		textSize: "default",
		toolCalls: "verbose",
	});
	display.set.mockReset();
	display.set.mockImplementation((change: Partial<DisplayPrefs>) => {
		display.prefs.value = { ...display.prefs.value, ...change };
	});
	display.reset.mockReset();
	nav.prefs = ref<NavPrefs>({ order: {}, hidden: {} });
	nav.reset.mockReset();
	scrollIntoView = vi.fn();
	HTMLElement.prototype.scrollIntoView =
		scrollIntoView as unknown as HTMLElement["scrollIntoView"];
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	HTMLElement.prototype.scrollIntoView = originalScrollIntoView;
});

async function mountTab(path = "/settings/display") {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:any(.*)*", component: Blank }],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(SettingsDisplayTab, {
		global: {
			plugins: [router],
			stubs: { NavEditor: true, SettingsChatCard: true },
		},
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

function checked(w: VueWrapper, group: string) {
	return w
		.findAll(`[data-testid="${group}"] [role="radio"]`)
		.filter((b) => b.attributes("aria-checked") === "true")
		.map((b) => b.attributes("data-value"));
}

describe("SettingsDisplayTab", () => {
	it("renders every text size and theme with the current ones checked", async () => {
		const w = await mountTab();
		const sizes = w.findAll('[data-testid="display-text-size"] [role="radio"]');
		expect(sizes.map((b) => b.text())).toEqual([
			"Small",
			"Default",
			"Large",
			"Extra large",
		]);
		const themes = w.findAll('[data-testid="display-theme"] [role="radio"]');
		expect(themes.map((b) => b.text())).toEqual(["Light", "Dark", "System"]);
		expect(checked(w, "display-text-size")).toEqual(["default"]);
		expect(checked(w, "display-theme")).toEqual(["system"]);
		const active = w.get('[data-testid="display-theme"] [data-value="system"]');
		const idle = w.get('[data-testid="display-theme"] [data-value="dark"]');
		expect(active.classes()).toContain("shadow-sm");
		expect(idle.classes()).not.toContain("shadow-sm");
		expect(w.find('[data-testid="display-sidebar"]').exists()).toBe(true);
	});

	it("sets the text size and theme when a segment is clicked", async () => {
		const w = await mountTab();
		await w
			.get('[data-testid="display-text-size"] [data-value="large"]')
			.trigger("click");
		expect(display.set).toHaveBeenCalledWith({ textSize: "large" });
		await w
			.get('[data-testid="display-theme"] [data-value="dark"]')
			.trigger("click");
		expect(display.set).toHaveBeenCalledWith({ theme: "dark" });
		expect(checked(w, "display-text-size")).toEqual(["large"]);
		expect(checked(w, "display-theme")).toEqual(["dark"]);
	});

	it("sets the tool-call display when a segment is clicked (#2720)", async () => {
		const w = await mountTab();
		expect(checked(w, "display-tool-calls")).toEqual(["verbose"]);
		await w
			.get('[data-testid="display-tool-calls"] [data-value="compact"]')
			.trigger("click");
		expect(display.set).toHaveBeenCalledWith({ toolCalls: "compact" });
		expect(checked(w, "display-tool-calls")).toEqual(["compact"]);
	});

	it("disables reset while both display and sidebar are default", async () => {
		const w = await mountTab();
		expect(
			w.get('[data-testid="display-reset"]').attributes("disabled"),
		).toBeDefined();
	});

	it("enables reset for a custom display and resets display and sidebar", async () => {
		display.prefs.value = {
			theme: "dark",
			textSize: "default",
			toolCalls: "verbose",
		};
		const w = await mountTab();
		const reset = w.get('[data-testid="display-reset"]');
		expect(reset.attributes("disabled")).toBeUndefined();
		await reset.trigger("click");
		expect(display.reset).toHaveBeenCalledOnce();
		expect(nav.reset).toHaveBeenCalledOnce();
	});

	it("enables reset when only the sidebar is customized", async () => {
		nav.prefs.value = { order: {}, hidden: { systemPages: ["logs"] } };
		const w = await mountTab();
		expect(
			w.get('[data-testid="display-reset"]').attributes("disabled"),
		).toBeUndefined();
	});

	it("does not scroll without the sidebar hash", async () => {
		await mountTab();
		expect(scrollIntoView).not.toHaveBeenCalled();
	});

	it("scrolls to the sidebar section when opened at #sidebar", async () => {
		const w = await mountTab("/settings/display#sidebar");
		expect(scrollIntoView).toHaveBeenCalledWith({ block: "start" });
		expect(scrollIntoView.mock.contexts[0]).toBe(
			w.get('[data-testid="display-sidebar"]').element,
		);
	});

	it("scrolls when the hash later changes to #sidebar", async () => {
		await mountTab();
		await router.push("/settings/display#sidebar");
		await flushPromises();
		expect(scrollIntoView).toHaveBeenCalledOnce();
	});
});
