// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import ToggleSwitch from "./ToggleSwitch.vue";

let wrapper: VueWrapper | undefined;

function mountSwitch(modelValue: boolean, label = "Enable notifications") {
	wrapper = mount(ToggleSwitch, { props: { modelValue, label } });
	return wrapper;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("ToggleSwitch", () => {
	it("renders an accessible switch button with the given label", () => {
		const button = mountSwitch(false).get("button");
		expect(button.attributes("type")).toBe("button");
		expect(button.attributes("role")).toBe("switch");
		expect(button.attributes("aria-label")).toBe("Enable notifications");
		expect(button.get("span").attributes("aria-hidden")).toBe("true");
	});

	it("shows the off state when modelValue is false", () => {
		const button = mountSwitch(false).get("button");
		expect(button.attributes("aria-checked")).toBe("false");
		expect(button.classes()).toContain("bg-gray-300");
		expect(button.classes()).not.toContain("bg-blue-600");
		const thumb = button.get("span");
		expect(thumb.classes()).toContain("translate-x-0.5");
		expect(thumb.classes()).not.toContain("translate-x-[1.375rem]");
	});

	it("shows the on state when modelValue is true", () => {
		const button = mountSwitch(true).get("button");
		expect(button.attributes("aria-checked")).toBe("true");
		expect(button.classes()).toContain("bg-blue-600");
		expect(button.classes()).not.toContain("bg-gray-300");
		const thumb = button.get("span");
		expect(thumb.classes()).toContain("translate-x-[1.375rem]");
		expect(thumb.classes()).not.toContain("translate-x-0.5");
	});

	it("emits the inverted value when clicked while off", async () => {
		const w = mountSwitch(false);
		await w.get("button").trigger("click");
		expect(w.emitted("update:modelValue")).toEqual([[true]]);
	});

	it("emits the inverted value when clicked while on", async () => {
		const w = mountSwitch(true);
		await w.get("button").trigger("click");
		expect(w.emitted("update:modelValue")).toEqual([[false]]);
	});

	it("follows prop updates without emitting on its own", async () => {
		const w = mountSwitch(false, "Dark mode");
		await w.setProps({ modelValue: true, label: "Light mode" });
		const button = w.get("button");
		expect(button.attributes("aria-checked")).toBe("true");
		expect(button.attributes("aria-label")).toBe("Light mode");
		expect(w.emitted("update:modelValue")).toBeUndefined();
	});
});
