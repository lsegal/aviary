// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppSelect } from "../ui/select";
import ProjectSettingsTabs from "./ProjectSettingsTabs.vue";

const targets = ["owner/alpha", "owner/beta", "owner/gamma"];

let wrapper: VueWrapper | null = null;

function mountTabs(modelValue = "owner/beta") {
	wrapper = mount(ProjectSettingsTabs, {
		props: { targets, modelValue },
		attachTo: document.body,
	});
	return wrapper;
}

function tab(w: VueWrapper, target: string) {
	return w.get(`[data-testid="project-tab"][data-target="${target}"]`);
}

function emitted(w: VueWrapper) {
	return (w.emitted("update:modelValue") ?? []).map((args) => args[0]);
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("ProjectSettingsTabs", () => {
	it("renders one tab per project in order and marks the selected one", () => {
		const w = mountTabs();
		const tabs = w.findAll('[data-testid="project-tab"]');
		expect(tabs.map((t) => t.text())).toEqual(targets);
		expect(tabs.map((t) => t.attributes("aria-selected"))).toEqual([
			"false",
			"true",
			"false",
		]);
		expect(tabs.map((t) => t.attributes("tabindex"))).toEqual([
			"-1",
			"0",
			"-1",
		]);
		expect(tab(w, "owner/beta").classes()).toContain("border-blue-600");
		expect(tab(w, "owner/alpha").classes()).toContain("border-transparent");
	});

	it("emits the clicked project", async () => {
		const w = mountTabs();
		await tab(w, "owner/gamma").trigger("click");
		expect(emitted(w)).toEqual(["owner/gamma"]);
	});

	it("passes projects to the narrow-screen picker and emits its choice", () => {
		const w = mountTabs();
		const picker = w.findComponent(AppSelect);
		const props = picker.props() as Record<string, unknown>;
		expect(props.modelValue).toBe("owner/beta");
		expect(props.options).toEqual(
			targets.map((t) => ({ value: t, label: t })),
		);
		picker.vm.$emit("update:modelValue", "owner/alpha");
		expect(emitted(w)).toEqual(["owner/alpha"]);
	});

	it.each([
		["ArrowRight", "owner/beta", "owner/gamma"],
		["ArrowRight", "owner/gamma", "owner/alpha"],
		["ArrowLeft", "owner/beta", "owner/alpha"],
		["ArrowLeft", "owner/alpha", "owner/gamma"],
		["Home", "owner/gamma", "owner/alpha"],
		["End", "owner/alpha", "owner/gamma"],
	])("%s from %s selects and focuses %s", async (key, from, to) => {
		const frames: FrameRequestCallback[] = [];
		vi.spyOn(window, "requestAnimationFrame").mockImplementation((cb) => {
			frames.push(cb);
			return frames.length;
		});
		const w = mountTabs(from);
		const event = new KeyboardEvent("keydown", {
			key,
			bubbles: true,
			cancelable: true,
		});
		tab(w, from).element.dispatchEvent(event);

		expect(event.defaultPrevented).toBe(true);
		expect(emitted(w)).toEqual([to]);
		expect(frames).toHaveLength(1);
		frames[0](0);
		expect(document.activeElement).toBe(tab(w, to).element);
	});

	it("ignores other keys", async () => {
		const raf = vi.spyOn(window, "requestAnimationFrame");
		const w = mountTabs();
		const event = new KeyboardEvent("keydown", {
			key: "Enter",
			bubbles: true,
			cancelable: true,
		});
		tab(w, "owner/beta").element.dispatchEvent(event);
		expect(event.defaultPrevented).toBe(false);
		expect(emitted(w)).toEqual([]);
		expect(raf).not.toHaveBeenCalled();
	});
});
