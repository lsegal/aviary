// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { ComboboxRoot } from "radix-vue";
import { afterEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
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

const grouped = [
	{ value: "utc", label: "UTC", description: "Coordinated Universal Time" },
	{ value: "nyc", label: "New York", group: "Americas", keywords: "eastern" },
	{ value: "lax", label: "Los Angeles", group: "Americas" },
	{ value: "ber", label: "Berlin", group: "Europe" },
];

function mountOpen(props: { modelValue: string } & Record<string, unknown>) {
	return mount(AppCombobox, {
		props: { ...props, options: grouped },
		attachTo: document.body,
	});
}

async function settle() {
	await nextTick();
	await nextTick();
}

function visibleLabels(): string[] {
	// radix-vue hides filtered-out options with v-show rather than removing them.
	return [...document.body.querySelectorAll<HTMLElement>('[role="option"]')]
		.filter((el) => el.style.display !== "none")
		.map(
			(el) =>
				el.querySelector("[data-option-label]")?.textContent?.trim() ?? "",
		);
}

describe("AppCombobox dropdown", () => {
	it("opens on focus and lists grouped options with descriptions", async () => {
		wrapper = mountOpen({ modelValue: "" });
		await wrapper.get('input:not([type="hidden"])').trigger("focus");
		await settle();

		const content = document.body.querySelector(
			'[data-testid="select-content"]',
		);
		expect(content?.getAttribute("data-state")).toBe("open");
		expect(visibleLabels()).toEqual([
			"UTC",
			"New York",
			"Los Angeles",
			"Berlin",
		]);
		expect(content?.textContent).toContain("Americas");
		expect(content?.textContent).toContain("Europe");
		expect(content?.textContent).toContain("Coordinated Universal Time");
	});

	it("filters by label, keywords and shows the empty text when nothing matches", async () => {
		wrapper = mountOpen({ modelValue: "", emptyText: "Nothing here" });
		const input = wrapper.get('input:not([type="hidden"])');
		await input.trigger("click");
		await settle();

		await input.setValue("eastern");
		await settle();
		expect(visibleLabels()).toEqual(["New York"]);

		await input.setValue("zzz");
		await settle();
		expect(visibleLabels()).toEqual([]);
		expect(document.body.textContent).toContain("Nothing here");
	});

	it("opens and focuses the input when the field padding is pressed", async () => {
		wrapper = mountOpen({ modelValue: "", dataTestid: "tz" });
		await wrapper.get('[data-testid="tz"]').trigger("mousedown");
		await settle();

		expect(document.activeElement).toBe(
			wrapper.get('input:not([type="hidden"])').element,
		);
		expect(wrapper.get('[data-testid="tz"]').attributes("data-state")).toBe(
			"open",
		);
	});

	it("stays closed when the disabled field is pressed", async () => {
		wrapper = mountOpen({ modelValue: "", dataTestid: "tz", disabled: true });
		await wrapper.get('[data-testid="tz"]').trigger("mousedown");
		await settle();

		expect(wrapper.get('[data-testid="tz"]').attributes("data-state")).toBe(
			"closed",
		);
		expect(document.activeElement).not.toBe(
			wrapper.get('input:not([type="hidden"])').element,
		);
	});
});

describe("AppCombobox backspace", () => {
	it("removes the last chip when the search is empty", async () => {
		wrapper = mount(AppCombobox, {
			props: { modelValue: ["nyc", "ber"], options: grouped, multiple: true },
		});
		expect(
			wrapper.findAll('[data-testid="combobox-chip"]').map((c) => c.text()),
		).toEqual(["New York", "Berlin"]);
		await wrapper
			.get('input:not([type="hidden"])')
			.trigger("keydown", { key: "Backspace" });
		expect(wrapper.emitted("update:modelValue")).toEqual([[["nyc"]]]);
	});

	it("does nothing without chips or with a single selection", async () => {
		wrapper = mount(AppCombobox, {
			props: { modelValue: [], options: grouped, multiple: true },
		});
		await wrapper
			.get('input:not([type="hidden"])')
			.trigger("keydown", { key: "Backspace" });
		expect(wrapper.emitted("update:modelValue")).toBeUndefined();
		wrapper.unmount();

		wrapper = mount(AppCombobox, {
			props: { modelValue: "nyc", options: grouped },
		});
		await wrapper
			.get('input:not([type="hidden"])')
			.trigger("keydown", { key: "Backspace" });
		expect(wrapper.emitted("update:modelValue")).toBeUndefined();
	});
});

describe("AppCombobox labels", () => {
	it("shows an option's label once options load after the value", async () => {
		wrapper = mount(AppCombobox, { props: { modelValue: "ber", options: [] } });
		await settle();
		const input = wrapper.get<HTMLInputElement>('input:not([type="hidden"])');
		expect(input.element.value).toBe("ber");

		await wrapper.setProps({ options: grouped });
		await settle();
		expect(input.element.value).toBe("Berlin");
	});

	it("submits the raw value through a hidden input when named", () => {
		wrapper = mount(AppCombobox, {
			props: { modelValue: "ber", options: grouped, name: "tz" },
		});
		expect(wrapper.get('input[type="hidden"]').attributes()).toMatchObject({
			name: "tz",
			value: "ber",
		});
	});
});
