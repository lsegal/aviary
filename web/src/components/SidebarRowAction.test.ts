// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import SidebarRowAction from "./SidebarRowAction.vue";

// #2352: the sidebar's "+" control renders as a router link when given a
// destination and as a button that emits click otherwise, in a row-overlay or
// inline style.

let wrapper: VueWrapper | null = null;

async function mountAction(props: {
	label: string;
	to?: string;
	inline?: boolean;
}) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/:rest(.*)*",
				component: defineComponent({ render: () => null }),
			},
		],
	});
	await router.push("/");
	await router.isReady();
	wrapper = mount(SidebarRowAction, {
		props,
		global: { plugins: [router] },
	});
	await flushPromises();
	return { wrapper, router };
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("SidebarRowAction", () => {
	it("renders a labelled link to the destination when given one", async () => {
		const { wrapper, router } = await mountAction({
			label: "New agent",
			to: "/agents/new",
		});
		const link = wrapper.get("a");
		expect(link.attributes("href")).toBe("/agents/new");
		expect(link.attributes("aria-label")).toBe("New agent");
		expect(link.attributes("title")).toBe("New agent");
		expect(wrapper.find("button").exists()).toBe(false);
		expect(link.classes()).toContain("absolute");
		expect(link.get("svg").attributes("aria-hidden")).toBe("true");
		expect(link.get("svg").classes()).toEqual(
			expect.arrayContaining(["h-3.5", "w-3.5"]),
		);

		await link.trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe("/agents/new");
	});

	it("renders a labelled button that emits click without a destination", async () => {
		const { wrapper } = await mountAction({ label: "Add task" });
		const button = wrapper.get("button");
		expect(button.attributes("type")).toBe("button");
		expect(button.attributes("aria-label")).toBe("Add task");
		expect(button.attributes("title")).toBe("Add task");
		expect(wrapper.find("a").exists()).toBe(false);

		await button.trigger("click");
		await button.trigger("click");
		expect(wrapper.emitted("click")).toHaveLength(2);
	});

	it("uses the in-flow outlined style when inline", async () => {
		const { wrapper } = await mountAction({ label: "Add", inline: true });
		const button = wrapper.get("button");
		expect(button.classes()).toEqual(
			expect.arrayContaining(["h-8", "w-8", "border"]),
		);
		expect(button.classes()).not.toContain("absolute");
		expect(button.get("svg").classes()).toEqual(
			expect.arrayContaining(["h-4", "w-4"]),
		);
	});
});
