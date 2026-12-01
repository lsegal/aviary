// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, h, ref } from "vue";
import TaskEnabledSwitch from "./TaskEnabledSwitch.vue";

// #2008: the task enabled switch toggles a task on or off from a task row.

const wrappers: VueWrapper[] = [];

function mountSwitch(props: {
	task?: string;
	enabled: boolean;
	busy?: boolean;
}) {
	const wrapper = mount(TaskEnabledSwitch, {
		props: { task: "nightly", busy: false, ...props },
		attachTo: document.body,
	});
	wrappers.push(wrapper);
	return wrapper;
}

afterEach(() => {
	for (const wrapper of wrappers.splice(0)) wrapper.unmount();
	document.body.innerHTML = "";
});

describe("TaskEnabledSwitch", () => {
	it("labels the switch with the task name", () => {
		const button = mountSwitch({ task: "daily-report", enabled: true }).get(
			'[data-testid="task-enabled"]',
		);
		expect(button.attributes("aria-label")).toBe("daily-report enabled");
		expect(button.attributes("role")).toBe("switch");
	});

	it("renders the enabled state as checked with the blue track and shifted thumb", () => {
		const wrapper = mountSwitch({ enabled: true });
		const button = wrapper.get('[data-testid="task-enabled"]');
		expect(button.attributes("aria-checked")).toBe("true");
		expect(button.attributes("data-state")).toBe("checked");
		expect(button.classes()).toContain("bg-blue-600");
		expect(button.classes()).not.toContain("bg-gray-200");
		const thumb = button.get("span");
		expect(thumb.classes()).toContain("translate-x-[110%]");
		expect(thumb.classes()).not.toContain("translate-x-[10%]");
	});

	it("renders the disabled state as unchecked with the gray track and resting thumb", () => {
		const wrapper = mountSwitch({ enabled: false });
		const button = wrapper.get('[data-testid="task-enabled"]');
		expect(button.attributes("aria-checked")).toBe("false");
		expect(button.attributes("data-state")).toBe("unchecked");
		expect(button.classes()).toEqual(
			expect.arrayContaining(["bg-gray-200", "dark:bg-gray-700"]),
		);
		expect(button.classes()).not.toContain("bg-blue-600");
		const thumb = button.get("span");
		expect(thumb.classes()).toContain("translate-x-[10%]");
		expect(thumb.classes()).not.toContain("translate-x-[110%]");
	});

	it("emits update with the toggled value when clicked", async () => {
		const off = mountSwitch({ enabled: false });
		await off.get('[data-testid="task-enabled"]').trigger("click");
		expect(off.emitted("update")).toEqual([[true]]);

		const on = mountSwitch({ enabled: true });
		await on.get('[data-testid="task-enabled"]').trigger("click");
		expect(on.emitted("update")).toEqual([[false]]);
	});

	it("disables the switch and emits nothing while busy", async () => {
		const wrapper = mountSwitch({ enabled: false, busy: true });
		const button = wrapper.get('[data-testid="task-enabled"]');
		expect(button.attributes("disabled")).toBeDefined();
		expect(button.attributes("data-disabled")).toBeDefined();
		await button.trigger("click");
		expect(wrapper.emitted("update")).toBeUndefined();
	});

	it("does not let the click bubble to a parent row", async () => {
		const rowClicks = ref(0);
		const updates: boolean[] = [];
		const Row = defineComponent({
			setup: () => () =>
				h("div", { "data-testid": "row", onClick: () => rowClicks.value++ }, [
					h(TaskEnabledSwitch, {
						task: "nightly",
						enabled: false,
						busy: false,
						onUpdate: (value: boolean) => updates.push(value),
					}),
				]),
		});
		const wrapper = mount(Row, { attachTo: document.body });
		wrappers.push(wrapper);

		await wrapper.get('[data-testid="task-enabled"]').trigger("click");
		expect(updates).toEqual([true]);
		expect(rowClicks.value).toBe(0);

		await wrapper.get('[data-testid="row"]').trigger("click");
		expect(rowClicks.value).toBe(1);
	});
});
