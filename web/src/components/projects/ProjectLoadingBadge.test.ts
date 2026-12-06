// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { expect, it } from "vitest";
import ProjectLoadingBadge from "./ProjectLoadingBadge.vue";

it("names the badge Checking GitHub and hides its spinner from assistive tech", () => {
	const wrapper = mount(ProjectLoadingBadge);
	const badge = wrapper.get('[data-testid="project-loading-badge"]');
	expect(badge.attributes("aria-label")).toBe("Checking GitHub");
	expect(badge.attributes("title")).toBe("Checking GitHub");

	const icon = badge.get("svg");
	expect(icon.attributes("aria-hidden")).toBe("true");
	expect(icon.classes()).toContain("animate-spin");
	wrapper.unmount();
});
