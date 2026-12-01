// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import SegmentedControl, { type SegmentedOption } from "./SegmentedControl.vue";

// #2012: the joined-button radio group renders its options, marks the
// selected one, emits the clicked value, and explains disabled options.

type Mode = "daily" | "weekly" | "monthly";

const options: SegmentedOption<Mode>[] = [
	{ value: "daily", label: "Daily" },
	{ value: "weekly", label: "Weekly" },
	{
		value: "monthly",
		label: "Monthly",
		disabled: true,
		disabledReason: "Needs a paid plan",
	},
];

const wrappers: VueWrapper[] = [];

function mountControl(modelValue: Mode, opts = options) {
	const wrapper = mount(SegmentedControl, {
		props: { modelValue, options: opts, label: "Schedule" },
	});
	wrappers.push(wrapper);
	return wrapper;
}

afterEach(() => {
	for (const wrapper of wrappers.splice(0)) wrapper.unmount();
});

describe("SegmentedControl", () => {
	it("renders a labelled radiogroup with one radio per option", () => {
		const wrapper = mountControl("daily");
		const group = wrapper.get('[role="radiogroup"]');
		expect(group.attributes("aria-label")).toBe("Schedule");
		const radios = wrapper.findAll('[role="radio"]');
		expect(radios.map((r) => r.text())).toEqual(["Daily", "Weekly", "Monthly"]);
		for (const radio of radios) expect(radio.attributes("type")).toBe("button");
	});

	it("marks only the option matching modelValue as checked and selected", async () => {
		const wrapper = mountControl("weekly");
		const checked = () =>
			wrapper
				.findAll('[role="radio"]')
				.map((r) => r.attributes("aria-checked"));
		const selected = () =>
			wrapper.findAll('[role="radio"]').map((r) => r.classes("bg-blue-600"));
		expect(checked()).toEqual(["false", "true", "false"]);
		expect(selected()).toEqual([false, true, false]);
		expect(wrapper.findAll('[role="radio"]')[0].classes()).toContain(
			"text-gray-600",
		);

		await wrapper.setProps({ modelValue: "daily" });
		expect(checked()).toEqual(["true", "false", "false"]);
		expect(selected()).toEqual([true, false, false]);
	});

	it("emits update:modelValue with the clicked option's value", async () => {
		const wrapper = mountControl("daily");
		await wrapper.findAll('[role="radio"]')[1].trigger("click");
		await wrapper.findAll('[role="radio"]')[0].trigger("click");
		expect(wrapper.emitted("update:modelValue")).toEqual([
			["weekly"],
			["daily"],
		]);
	});

	it("disables an option with its reason as the title, and enabled ones have no title", async () => {
		const wrapper = mountControl("daily");
		const [daily, weekly, monthly] = wrapper.findAll('[role="radio"]');
		expect(monthly.attributes("disabled")).toBeDefined();
		expect(monthly.attributes("title")).toBe("Needs a paid plan");
		expect(daily.attributes("disabled")).toBeUndefined();
		expect(daily.attributes("title")).toBeUndefined();
		expect(weekly.attributes("title")).toBeUndefined();

		await monthly.trigger("click");
		expect(wrapper.emitted("update:modelValue")).toBeUndefined();
	});
});
