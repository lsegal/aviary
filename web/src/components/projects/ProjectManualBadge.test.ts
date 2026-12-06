// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import ProjectManualBadge from "./ProjectManualBadge.vue";

describe("ProjectManualBadge", () => {
	it("labels the project as manual and explains why in its title", () => {
		const wrapper = mount(ProjectManualBadge);

		expect(wrapper.text()).toBe("manual");
		expect(wrapper.attributes("title")).toBe("Manual: no issue watching");
	});
});
