// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import { useJobOutputMode } from "../../composables/useJobOutput";
import JobOutputToggle from "./JobOutputToggle.vue";

const mode = useJobOutputMode();
const wrappers: VueWrapper[] = [];

function mountToggle() {
	const wrapper = mount(JobOutputToggle);
	wrappers.push(wrapper);
	return wrapper;
}

function pressed(wrapper: VueWrapper) {
	return wrapper
		.findAll("button")
		.map((button) => [
			button.attributes("aria-label"),
			button.attributes("aria-pressed"),
		]);
}

const RICH_PRESSED = [
	["Rich output", "true"],
	["Raw output", "false"],
];
const RAW_PRESSED = [
	["Rich output", "false"],
	["Raw output", "true"],
];

async function resetMode() {
	mode.value = "rich";
	await nextTick();
	localStorage.clear();
}

describe("JobOutputToggle", () => {
	beforeEach(resetMode);

	afterEach(async () => {
		for (const wrapper of wrappers.splice(0)) wrapper.unmount();
		await resetMode();
	});

	it("renders both buttons with the current mode pressed", () => {
		expect(pressed(mountToggle())).toEqual(RICH_PRESSED);
		mode.value = "raw";
		expect(pressed(mountToggle())).toEqual(RAW_PRESSED);
	});

	it("switches the shared mode in every toggle when clicked", async () => {
		const first = mountToggle();
		const second = mountToggle();

		await first.get('[aria-label="Raw output"]').trigger("click");
		expect(mode.value).toBe("raw");
		expect(pressed(first)).toEqual(RAW_PRESSED);
		expect(pressed(second)).toEqual(RAW_PRESSED);

		await second.get('[aria-label="Rich output"]').trigger("click");
		expect(mode.value).toBe("rich");
		expect(pressed(first)).toEqual(RICH_PRESSED);
		expect(pressed(second)).toEqual(RICH_PRESSED);
	});
});
