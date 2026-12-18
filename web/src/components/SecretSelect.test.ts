// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, h, type PropType } from "vue";
import SecretSelect from "./SecretSelect.vue";

// #2242: SecretSelect lists stored secrets, an inline (raw) value or a
// missing secret reference, badges each option, and turns the trailing
// "add" option into an add-secret event instead of a model update.

type Option = { value: string; label: string };

/**
 * Stands in for AppSelect: renders the value slot for the selected option,
 * the option slot for every option, and a button per option that picks it.
 */
const SelectStub = defineComponent({
	name: "AppSelect",
	props: {
		id: { type: String, default: undefined },
		dataTestid: { type: String, default: undefined },
		modelValue: { type: String, default: "" },
		options: { type: Array as PropType<Option[]>, default: () => [] },
		disabled: { type: Boolean, default: false },
		invalid: { type: Boolean, default: false },
	},
	emits: ["update:modelValue"],
	setup(props, { slots, emit }) {
		return () => {
			const selected = props.options.find((o) => o.value === props.modelValue);
			return h("div", { "data-testid": "select" }, [
				h(
					"div",
					{ "data-testid": "value" },
					slots.value?.({ option: selected }),
				),
				...props.options.map((option) =>
					h(
						"button",
						{
							type: "button",
							"data-testid": "option",
							"data-value": option.value,
							onClick: () => emit("update:modelValue", option.value),
						},
						slots.option?.({ option }),
					),
				),
			]);
		};
	},
});

let wrappers: VueWrapper[] = [];

function mountSelect(props: {
	modelValue: string;
	secrets: string[];
	emptyLabel?: string;
	addLabel?: string;
	id?: string;
	dataTestid?: string;
	disabled?: boolean;
}) {
	const wrapper = mount(SecretSelect, {
		props,
		global: { stubs: { AppSelect: SelectStub } },
	});
	wrappers.push(wrapper);
	return wrapper;
}

function select(wrapper: VueWrapper) {
	return wrapper.findComponent(SelectStub);
}

function options(wrapper: VueWrapper): Option[] {
	return (select(wrapper).props("options") as Option[]).map(
		({ value, label }) => ({ value, label }),
	);
}

function optionButton(wrapper: VueWrapper, value: string) {
	return wrapper.get(`[data-testid="option"][data-value="${value}"]`);
}

afterEach(() => {
	for (const w of wrappers) w.unmount();
	wrappers = [];
});

describe("SecretSelect", () => {
	it("lists the empty choice, every secret, and the add choice", () => {
		const wrapper = mountSelect({ modelValue: "", secrets: ["openai", "gh"] });

		expect(options(wrapper)).toEqual([
			{ value: "", label: "No secret selected" },
			{ value: "auth:openai", label: "openai" },
			{ value: "auth:gh", label: "gh" },
			{ value: "__add_secret__", label: "Add new secret" },
		]);
		expect(select(wrapper).props("modelValue")).toBe("");
		expect(select(wrapper).props("invalid")).toBe(false);
		expect(wrapper.get('[data-testid="value"]').text()).toBe(
			"No secret selected",
		);
	});

	it("uses custom empty and add labels and forwards id, test id and disabled", () => {
		const wrapper = mountSelect({
			modelValue: "   ",
			secrets: [],
			emptyLabel: "Pick a key",
			addLabel: "Create key",
			id: "key-select",
			dataTestid: "key-select",
			disabled: true,
		});

		expect(options(wrapper)).toEqual([
			{ value: "", label: "Pick a key" },
			{ value: "__add_secret__", label: "Create key" },
		]);
		expect(select(wrapper).props()).toMatchObject({
			id: "key-select",
			dataTestid: "key-select",
			disabled: true,
			modelValue: "",
		});
		expect(wrapper.get('[data-testid="value"]').text()).toBe("Pick a key");
	});

	it("selects a stored secret reference and badges it as a secret", () => {
		const wrapper = mountSelect({
			modelValue: " auth:openai ",
			secrets: ["openai"],
		});

		expect(select(wrapper).props("modelValue")).toBe("auth:openai");
		expect(select(wrapper).props("invalid")).toBe(false);
		const value = wrapper.get('[data-testid="value"]');
		expect(value.text()).toContain("openai");
		expect(value.text()).toContain("Secret");
		expect(value.find(".bg-amber-50").exists()).toBe(true);
		const badge = optionButton(wrapper, "auth:openai").get(".rounded-full");
		expect(badge.text()).toBe("Secret");
		expect(badge.classes()).toContain("text-amber-700");
	});

	it("marks a reference to an unknown secret as missing and invalid", () => {
		const wrapper = mountSelect({
			modelValue: "auth:gone",
			secrets: ["openai"],
		});

		expect(options(wrapper)).toEqual([
			{ value: "", label: "No secret selected" },
			{ value: "__missing_secret__", label: "gone" },
			{ value: "auth:openai", label: "openai" },
			{ value: "__add_secret__", label: "Add new secret" },
		]);
		expect(select(wrapper).props("modelValue")).toBe("__missing_secret__");
		expect(select(wrapper).props("invalid")).toBe(true);
		const value = wrapper.get('[data-testid="value"]');
		expect(value.text()).toContain("gone");
		expect(value.text()).toContain("Missing Secret");
		expect(value.find(".bg-red-50").exists()).toBe(true);
	});

	it("masks an inline secret value and badges it as inline", () => {
		const wrapper = mountSelect({
			modelValue: "  sk-proj-abcdef123456  ",
			secrets: ["openai"],
		});

		expect(options(wrapper)).toEqual([
			{ value: "", label: "No secret selected" },
			{ value: "__raw_secret__", label: "sk-proj****" },
			{ value: "auth:openai", label: "openai" },
			{ value: "__add_secret__", label: "Add new secret" },
		]);
		expect(select(wrapper).props("modelValue")).toBe("__raw_secret__");
		expect(select(wrapper).props("invalid")).toBe(false);
		const value = wrapper.get('[data-testid="value"]');
		expect(value.text()).toContain("sk-proj****");
		expect(value.text()).not.toContain("abcdef");
		expect(value.find(".bg-gray-100").exists()).toBe(true);
	});

	it("keeps short inline values whole before the mask", () => {
		const wrapper = mountSelect({ modelValue: "abc", secrets: [] });

		expect(options(wrapper)[1]).toEqual({
			value: "__raw_secret__",
			label: "abc****",
		});
	});

	it("renders no badge for the empty and add options", () => {
		const wrapper = mountSelect({ modelValue: "", secrets: ["openai"] });

		expect(optionButton(wrapper, "").find(".rounded-full").exists()).toBe(
			false,
		);
		expect(
			optionButton(wrapper, "__add_secret__").find(".rounded-full").exists(),
		).toBe(false);
		expect(optionButton(wrapper, "__add_secret__").text()).toBe(
			"Add new secret",
		);
	});

	it("emits the chosen secret reference or a cleared value", async () => {
		const wrapper = mountSelect({
			modelValue: "auth:openai",
			secrets: ["openai", "gh"],
		});

		await optionButton(wrapper, "auth:gh").trigger("click");
		await optionButton(wrapper, "").trigger("click");

		expect(wrapper.emitted("update:modelValue")).toEqual([["auth:gh"], [""]]);
		expect(wrapper.emitted("add-secret")).toBeUndefined();
	});

	it("emits add-secret instead of a model update for the add option", async () => {
		const wrapper = mountSelect({ modelValue: "", secrets: [] });

		await optionButton(wrapper, "__add_secret__").trigger("click");

		expect(wrapper.emitted("add-secret")).toEqual([[]]);
		expect(wrapper.emitted("update:modelValue")).toBeUndefined();
	});

	it("ignores picking the inline or missing placeholder options", async () => {
		const inline = mountSelect({ modelValue: "raw-token", secrets: [] });
		await optionButton(inline, "__raw_secret__").trigger("click");
		expect(inline.emitted("update:modelValue")).toBeUndefined();

		const missing = mountSelect({ modelValue: "auth:gone", secrets: [] });
		await optionButton(missing, "__missing_secret__").trigger("click");
		expect(missing.emitted("update:modelValue")).toBeUndefined();
		expect(missing.emitted("add-secret")).toBeUndefined();
	});

	it("treats a missing model value as no secret selected", () => {
		const wrapper = mountSelect({
			modelValue: undefined as unknown as string,
			secrets: ["openai"],
		});

		expect(select(wrapper).props("modelValue")).toBe("");
		expect(select(wrapper).props("invalid")).toBe(false);
		expect(options(wrapper)).toEqual([
			{ value: "", label: "No secret selected" },
			{ value: "auth:openai", label: "openai" },
			{ value: "__add_secret__", label: "Add new secret" },
		]);
	});

	it("falls back to the empty label when the select has no selected option", () => {
		const NoSelectionStub = defineComponent({
			name: "AppSelect",
			setup(_, { slots }) {
				return () =>
					h(
						"div",
						{ class: "no-selection" },
						slots.value?.({ option: undefined }),
					);
			},
		});
		const wrapper = mount(SecretSelect, {
			props: { modelValue: "", secrets: [], emptyLabel: "Pick one" },
			global: { stubs: { AppSelect: NoSelectionStub } },
		});
		wrappers.push(wrapper);

		const value = wrapper.get(".no-selection");
		expect(value.text()).toBe("Pick one");
		expect(value.find(".rounded-full").exists()).toBe(false);
	});
});
