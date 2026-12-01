// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import SearchInput from "./SearchInput.vue";

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("SearchInput", () => {
	it("opts out of browser and password-manager autofill", () => {
		wrapper = mount(SearchInput, {
			props: { modelValue: "", label: "Search tasks", name: "task-search" },
		});
		const input = wrapper.get("input");
		expect(input.attributes()).toMatchObject({
			type: "search",
			name: "task-search",
			"aria-label": "Search tasks",
			autocomplete: "off",
			autocorrect: "off",
			autocapitalize: "off",
			spellcheck: "false",
			"data-1p-ignore": "",
			"data-lpignore": "true",
			"data-bwignore": "",
			"data-form-type": "other",
		});
		expect(input.element.closest("form")).toBeNull();
	});

	it("defaults to a neutral name", () => {
		wrapper = mount(SearchInput, {
			props: { modelValue: "", label: "Search" },
		});
		expect(wrapper.get("input").attributes("name")).toBe("search");
	});

	it("forwards placeholder and class to the input", () => {
		wrapper = mount(SearchInput, {
			props: { modelValue: "", label: "Search" },
			attrs: { placeholder: "Search tasks…", class: "field-input" },
		});
		const input = wrapper.get("input");
		expect(input.attributes("placeholder")).toBe("Search tasks…");
		expect(input.classes()).toContain("field-input");
	});

	it("starts empty and emits what the user types", async () => {
		wrapper = mount(SearchInput, {
			props: { modelValue: "", label: "Search" },
		});
		const input = wrapper.get("input");
		expect((input.element as HTMLInputElement).value).toBe("");
		await input.setValue("deploy");
		expect(wrapper.emitted("update:modelValue")).toEqual([["deploy"]]);
	});
});
