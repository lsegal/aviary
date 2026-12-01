// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import { useSettingsStore } from "../stores/settings";
import CodeLoopTargetLink from "./CodeLoopTargetLink.vue";

// #1970: a Code Loop target links to its job's page under the owning agent,
// warning only once the job list has loaded without the job.

const jobs = vi.hoisted(() => ({
	loaded: null as unknown as { value: boolean },
	load: vi.fn(),
	find: vi.fn(),
}));

vi.mock("../composables/useCodeLoopJobs", () => ({
	useCodeLoopJobs: () => jobs,
}));

let wrapper: VueWrapper | null = null;

async function mountLink(target: string, owner?: string) {
	const pinia = createPinia();
	setActivePinia(pinia);
	if (owner) {
		const settings = useSettingsStore();
		settings.config = {
			agents: [{ name: owner, projects: [{ target: "acme/widgets" }] }],
		} as unknown as typeof settings.config;
	}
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
	wrapper = mount(CodeLoopTargetLink, {
		props: { target },
		global: { plugins: [pinia, router] },
	});
	await flushPromises();
	return wrapper;
}

beforeEach(() => {
	jobs.loaded = ref(false);
	jobs.load.mockReset().mockResolvedValue(undefined);
	jobs.find.mockReset().mockReturnValue(undefined);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("CodeLoopTargetLink", () => {
	it("loads the Code Loop jobs on mount", async () => {
		await mountLink("codeloop:acme/widgets#7");
		expect(jobs.load).toHaveBeenCalledTimes(1);
	});

	it("links a valid target to its job under the owning agent", async () => {
		const w = await mountLink("codeloop:acme/widgets#7", "builder");
		const link = w.get('[data-testid="codeloop-target-link"]');
		expect(link.text()).toBe("Code Loop acme/widgets#7");
		expect(link.attributes("href")).toBe(
			"/agents/builder/projects/acme%2Fwidgets/jobs/7",
		);
		expect(w.find('[data-testid="codeloop-target-warning"]').exists()).toBe(
			false,
		);
	});

	it("links to the system watch when no agent owns the project", async () => {
		const w = await mountLink("codeloop:acme/widgets#7");
		expect(
			w.get('[data-testid="codeloop-target-link"]').attributes("href"),
		).toBe("/system/watches/acme%2Fwidgets/jobs/7");
	});

	it("warns only once the jobs have loaded and the job is missing", async () => {
		const w = await mountLink("codeloop:acme/widgets#7", "builder");
		const warning = '[data-testid="codeloop-target-warning"]';
		expect(w.find(warning).exists()).toBe(false);
		jobs.loaded.value = true;
		await flushPromises();
		expect(jobs.find).toHaveBeenCalledWith("acme/widgets", 7);
		expect(w.get(warning).attributes("role")).toBe("alert");
		expect(w.get(warning).text()).toBe("job no longer exists");
	});

	it("does not warn when the loaded job exists", async () => {
		jobs.loaded.value = true;
		jobs.find.mockReturnValue({ number: 7 });
		const w = await mountLink("codeloop:acme/widgets#7", "builder");
		expect(w.find('[data-testid="codeloop-target-link"]').exists()).toBe(true);
		expect(w.find('[data-testid="codeloop-target-warning"]').exists()).toBe(
			false,
		);
	});

	it("renders nothing for an unparseable target", async () => {
		jobs.loaded.value = true;
		const w = await mountLink("notify");
		expect(w.find('[data-testid="codeloop-target"]').exists()).toBe(false);
		expect(w.find('[data-testid="codeloop-target-link"]').exists()).toBe(false);
		expect(jobs.find).not.toHaveBeenCalled();
	});
});
