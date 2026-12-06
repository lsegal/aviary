// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import SystemSettingsLink from "./SystemSettingsLink.vue";

// #2485: the gear in every System page header links to the global Settings page.

let wrapper: VueWrapper | null = null;

async function mountLink() {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/:rest(.*)*",
				component: defineComponent({ render: () => null }),
			},
		],
	});
	await router.push("/system/tools");
	wrapper = mount(SystemSettingsLink, { global: { plugins: [router] } });
	return { link: wrapper.get("a"), router };
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("SystemSettingsLink", () => {
	it("links to the system settings page with an accessible name", async () => {
		const { link } = await mountLink();

		expect(link.attributes("href")).toBe("/system/settings");
		expect(link.attributes("aria-label")).toBe("Settings");
		expect(link.get("svg").attributes("aria-hidden")).toBe("true");
	});

	it("opens the system settings page when clicked", async () => {
		const { link, router } = await mountLink();

		await link.trigger("click");
		await flushPromises();

		expect(router.currentRoute.value.path).toBe("/system/settings");
	});
});
