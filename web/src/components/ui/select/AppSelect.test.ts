// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { SelectRoot } from "radix-vue";
import { afterEach, describe, expect, it } from "vitest";
import AppSelect from "./AppSelect.vue";
import type { SelectOption } from "./types";

// #2875: AppSelect maps the primitive's string keys back to each option's
// original value, which may be a number or the empty string.

let wrapper: ReturnType<typeof mount> | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
});

function mountSelect<V extends string | number>(
	options: SelectOption<V>[],
	modelValue: V | null = null,
) {
	wrapper = mount(AppSelect, {
		props: { modelValue, options, ariaLabel: "Pick" },
		attachTo: document.body,
	});
	return wrapper;
}

async function openSelect(w: ReturnType<typeof mount>) {
	w.findComponent(SelectRoot).vm.$emit("update:open", true);
	await flushPromises();
}

describe("AppSelect model updates", () => {
	it("emits the picked option's original value when an item is chosen", async () => {
		const w = mountSelect<number>([
			{ value: 1, label: "One" },
			{ value: 2, label: "Two" },
		]);
		await openSelect(w);

		const item = [
			...document.body.querySelectorAll<HTMLElement>('[role="option"]'),
		].find((el) => el.textContent?.includes("Two"));
		expect(item).toBeDefined();
		item?.dispatchEvent(new PointerEvent("pointerup", { bubbles: true }));
		await flushPromises();

		expect(w.emitted("update:modelValue")).toEqual([[2]]);
	});

	it("maps the empty-string key back to an empty value", () => {
		const w = mountSelect<string>([
			{ value: "", label: "None" },
			{ value: "a", label: "A" },
		]);
		w.findComponent(SelectRoot).vm.$emit("update:modelValue", "\u0000empty");
		expect(w.emitted("update:modelValue")).toEqual([[""]]);
	});

	it("emits nothing for a key that matches no option", () => {
		const w = mountSelect<string>([{ value: "a", label: "A" }], "a");
		w.findComponent(SelectRoot).vm.$emit("update:modelValue", "missing");
		expect(w.emitted("update:modelValue")).toBeUndefined();
	});
});

describe("AppSelect groups", () => {
	it("shows a header for each labelled group", async () => {
		const w = mountSelect<string>([
			{ value: "utc", label: "UTC" },
			{ value: "nyc", label: "New York", group: "Americas" },
			{ value: "ber", label: "Berlin", group: "Europe" },
		]);
		await openSelect(w);

		const content = document.body.querySelector(
			'[data-testid="select-content"]',
		);
		expect(content?.textContent).toContain("Americas");
		expect(content?.textContent).toContain("Europe");
		expect(content?.textContent).toContain("Berlin");
	});
});
