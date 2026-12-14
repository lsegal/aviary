// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, type PropType } from "vue";
import {
	MODEL_CATALOG,
	modelDetailLabel,
	SUPPORTED_MODELS,
} from "../constants/models";
import ModelSelector from "./ModelSelector.vue";

// #2247: ModelSelector lists catalog (or given) names on AppCombobox, keeps a
// saved value missing from the list selectable, labels text-only models, and
// re-emits the combobox's selection.

type Option = {
	value: string;
	label: string;
	description?: string;
	keywords?: string;
};

/** Stands in for AppCombobox: exposes its props and renders the option slot. */
const ComboboxStub = defineComponent({
	name: "AppCombobox",
	props: {
		modelValue: { type: [String, Array], default: undefined },
		options: { type: Array as PropType<Option[]>, default: () => [] },
		multiple: { type: Boolean, default: false },
		placeholder: { type: String, default: "" },
		emptyText: { type: String, default: "" },
		clearable: { type: Boolean, default: false },
	},
	emits: ["update:modelValue"],
	setup(props, { slots }) {
		return () =>
			h(
				"ul",
				props.options.map((option) =>
					h("li", { "data-value": option.value }, slots.option?.({ option })),
				),
			);
	},
});

// The real catalog may hold no text-only model, so add one to it here.
vi.mock("../../../internal/models/catalog.json", async (importOriginal) => {
	const actual = await importOriginal<{ default: unknown[] }>();
	return {
		default: [
			...actual.default,
			{
				id: "test/text-only-model",
				input_tokens: 1000,
				output_tokens: 100,
				supports_image_input: false,
			},
		],
	};
});

const textOnlyId = MODEL_CATALOG.find((m) => !m.supports_image_input)?.id ?? "";
const withImagesId =
	MODEL_CATALOG.find((m) => m.supports_image_input)?.id ?? "";

let wrappers: VueWrapper[] = [];

function mountSelector(props: Record<string, unknown>) {
	const wrapper = mount(ModelSelector, {
		props: props as never,
		global: { stubs: { AppCombobox: ComboboxStub } },
	});
	wrappers.push(wrapper);
	return wrapper;
}

function combobox(wrapper: VueWrapper) {
	return wrapper.findComponent(ComboboxStub);
}

function options(wrapper: VueWrapper): Option[] {
	return combobox(wrapper).props("options") as Option[];
}

afterEach(() => {
	for (const wrapper of wrappers) wrapper.unmount();
	wrappers = [];
});

describe("ModelSelector", () => {
	it("lists the supported model catalog by default", () => {
		const wrapper = mountSelector({ modelValue: undefined });

		expect(options(wrapper).map((o) => o.value)).toEqual(SUPPORTED_MODELS);
		expect(combobox(wrapper).props("clearable")).toBe(true);
		expect(combobox(wrapper).props("emptyText")).toBe(
			"No matching options found",
		);
	});

	it("describes catalog models and labels text-only ones", () => {
		expect(textOnlyId).not.toBe("");
		expect(withImagesId).not.toBe("");
		const wrapper = mountSelector({
			modelValue: "",
			options: [textOnlyId, withImagesId],
		});

		const [text, image] = options(wrapper);
		expect(text).toMatchObject({
			value: textOnlyId,
			label: textOnlyId,
			description: modelDetailLabel(textOnlyId),
			keywords: "Text only",
		});
		expect(image).toMatchObject({
			value: withImagesId,
			description: modelDetailLabel(withImagesId),
			keywords: "",
		});

		const textItem = wrapper.find(`li[data-value="${textOnlyId}"]`);
		expect(textItem.text()).toContain(textOnlyId);
		expect(textItem.text()).toContain("Text only");
		const imageItem = wrapper.find(`li[data-value="${withImagesId}"]`);
		expect(imageItem.text()).toBe(withImagesId);
	});

	it("appends a saved single value missing from the options", () => {
		const wrapper = mountSelector({
			modelValue: "custom/model",
			options: ["a/one"],
			placeholder: "Pick a model",
			emptyText: "Nothing here",
		});

		expect(options(wrapper)).toEqual([
			{ value: "a/one", label: "a/one", description: undefined, keywords: "" },
			{
				value: "custom/model",
				label: "custom/model",
				description: undefined,
				keywords: "",
			},
		]);
		expect(combobox(wrapper).props("placeholder")).toBe("Pick a model");
		expect(combobox(wrapper).props("emptyText")).toBe("Nothing here");
		expect(wrapper.find('li[data-value="custom/model"]').text()).toBe(
			"custom/model",
		);
	});

	it("appends saved multiple values without duplicating listed ones", () => {
		const wrapper = mountSelector({
			modelValue: ["a/one", "x/fallback", "y/fallback"],
			options: ["a/one", "b/two"],
			multiple: true,
		});

		expect(options(wrapper).map((o) => o.value)).toEqual([
			"a/one",
			"b/two",
			"x/fallback",
			"y/fallback",
		]);
		expect(combobox(wrapper).props("multiple")).toBe(true);
		expect(combobox(wrapper).props("clearable")).toBe(false);
	});

	it("re-emits the combobox selection as update:modelValue", async () => {
		const wrapper = mountSelector({ modelValue: "a/one", options: ["a/one"] });

		await combobox(wrapper).vm.$emit("update:modelValue", "b/two");

		expect(wrapper.emitted("update:modelValue")).toEqual([["b/two"]]);
	});
});
