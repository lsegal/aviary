// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import OnboardingView from "./OnboardingView.vue";

// #2002: the onboarding page hosts the setup wizard; skipping it records the
// skip for the session and routes to the system overview.

const skipOnboarding = vi.fn();

vi.mock("../lib/onboarding", () => ({
	skipOnboarding: () => skipOnboarding(),
}));

// The real wizard talks to the server; a stub that can emit skip is enough.
vi.mock("../components/SetupWizard.vue", async () => {
	const { defineComponent, h } = await import("vue");
	return {
		default: defineComponent({
			name: "SetupWizard",
			emits: ["skip"],
			setup(_, { emit }) {
				return () =>
					h(
						"button",
						{ "data-testid": "wizard-skip", onClick: () => emit("skip") },
						"Skip",
					);
			},
		}),
	};
});

let wrapper: VueWrapper | undefined;
let router: Router;

async function mountView() {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/onboarding", component: { template: "<div />" } },
			{ path: "/system/overview", component: { template: "<div />" } },
		],
	});
	await router.push("/onboarding");
	await router.isReady();
	wrapper = mount(OnboardingView, { global: { plugins: [router] } });
	return wrapper;
}

beforeEach(() => {
	skipOnboarding.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("OnboardingView", () => {
	it("renders the setup wizard inside the onboarding container", async () => {
		const w = await mountView();
		const container = w.get('[data-testid="onboarding"]');
		expect(container.findComponent({ name: "SetupWizard" }).exists()).toBe(
			true,
		);
		expect(skipOnboarding).not.toHaveBeenCalled();
		expect(router.currentRoute.value.path).toBe("/onboarding");
	});

	it("skips onboarding and replaces the route with the system overview", async () => {
		const w = await mountView();
		const replace = vi.spyOn(router, "replace");
		await w.get('[data-testid="wizard-skip"]').trigger("click");
		await flushPromises();
		expect(skipOnboarding).toHaveBeenCalledTimes(1);
		expect(replace).toHaveBeenCalledWith("/system/overview");
		expect(router.currentRoute.value.path).toBe("/system/overview");
	});
});
