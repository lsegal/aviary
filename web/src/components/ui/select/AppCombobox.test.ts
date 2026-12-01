// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { ComboboxRoot } from "radix-vue";
import { afterEach, describe, expect, it } from "vitest";
import AppCombobox from "./AppCombobox.vue";

// #1565: AppCombobox is generic over its model, so v-model emits a string for
// a single selection and a string[] with multiple.

const options = [
	{ value: "alpha", label: "Alpha" },
	{ value: "beta", label: "Beta" },
];

let wrapper: ReturnType<typeof mount> | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("AppCombobox model updates", () => {
	it("emits the chosen value as a string for a single selection", async () => {
		wrapper = mount(AppCombobox, {
			props: { modelValue: "alpha", options, clearable: true },
		});
		wrapper.findComponent(ComboboxRoot).vm.$emit("update:modelValue", "beta");
		expect(wrapper.emitted("update:modelValue")).toEqual([["beta"]]);

		await wrapper.get('button[aria-label="Clear selection"]').trigger("click");
		expect(wrapper.emitted("update:modelValue")?.at(-1)).toEqual([""]);
	});

	it("emits a string[] with multiple, including when a chip is removed", async () => {
		wrapper = mount(AppCombobox, {
			props: { modelValue: ["alpha"], options, multiple: true },
		});
		wrapper
			.findComponent(ComboboxRoot)
			.vm.$emit("update:modelValue", ["alpha", "beta"]);
		expect(wrapper.emitted("update:modelValue")).toEqual([[["alpha", "beta"]]]);

		await wrapper.get('button[aria-label="Remove Alpha"]').trigger("click");
		expect(wrapper.emitted("update:modelValue")?.at(-1)).toEqual([[]]);
	});
});

describe("AppCombobox autofill", () => {
	// #2060: browsers autofilled the owner's name into model pickers.
	it("renders its text input with autofill turned off", () => {
		wrapper = mount(AppCombobox, { props: { modelValue: "", options } });
		expect(
			wrapper.get('input:not([type="hidden"])').attributes(),
		).toMatchObject({
			autocomplete: "off",
			"data-1p-ignore": "",
			"data-lpignore": "true",
			"data-form-type": "other",
		});
	});
});
