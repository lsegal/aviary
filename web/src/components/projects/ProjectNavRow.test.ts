// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { type Ref, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { ProjectSummary } from "../../lib/projects";

const state = vi.hoisted(() => ({
	projects: null as unknown as Ref<Partial<ProjectSummary>[]>,
	calls: [] as [number, boolean][],
}));

vi.mock("../../composables/useProjects", () => ({
	useProjectList: (interval: number, withSchedules: boolean) => {
		state.calls.push([interval, withSchedules]);
		return { projects: state.projects };
	},
}));

import ProjectNavRow from "./ProjectNavRow.vue";

let wrapper: VueWrapper | undefined;
let router: Router;

beforeEach(() => {
	state.projects = ref([]);
	state.calls = [];
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:any(.*)*", component: { render: () => null } }],
	});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function render(props: { agent: string; targets: string[] }, path = "/") {
	await router.push(path);
	await router.isReady();
	wrapper = mount(ProjectNavRow, {
		props,
		global: { plugins: [router] },
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

const item = (w: VueWrapper, name: string) =>
	w.find(`[data-testid="project-nav-item"][data-project="${name}"]`);

describe("ProjectNavRow", () => {
	it("polls the project list with schedules", async () => {
		await render({ agent: "", targets: [] });
		expect(state.calls).toEqual([[5_000, true]]);
		expect(wrapper?.find('[data-testid="project-nav"]').exists()).toBe(true);
		expect(wrapper?.findAll('[data-testid="project-nav-item"]')).toHaveLength(
			0,
		);
	});

	it("renders one pill per target in order with its live state", async () => {
		state.projects.value = [
			{ name: "o/run", running: 2, waiting: 1 },
			{ name: "o/one", running: 1 },
			{ name: "o/wait", waiting: 3 },
			{ name: "o/wait1", waiting: 1 },
			{ name: "o/load", loading: true, running: 4 },
			{ name: "o/idle" },
		];
		const w = await render({
			agent: "",
			targets: [
				"o/run",
				"o/one",
				"o/wait",
				"o/wait1",
				"o/load",
				"o/idle",
				"o/unknown",
			],
		});
		const names = w
			.findAll('[data-testid="project-nav-item"]')
			.map((i) => i.attributes("data-project"));
		expect(names).toEqual([
			"o/run",
			"o/one",
			"o/wait",
			"o/wait1",
			"o/load",
			"o/idle",
			"o/unknown",
		]);

		const expectRow = (
			name: string,
			st: string,
			dot: string,
			count: string,
			label: string,
		) => {
			const row = item(w, name);
			const d = row.find('[data-testid="project-nav-dot"]');
			expect(d.attributes("data-state")).toBe(st);
			for (const cls of dot.split(" ")) expect(d.classes()).toContain(cls);
			expect(row.find('[data-testid="project-nav-count"]').text()).toBe(
				`· ${count}`,
			);
			expect(
				row.find('[data-testid="project-nav-link"]').attributes("title"),
			).toBe(`Open ${name}: ${label}`);
		};
		expectRow("o/run", "running", "bg-blue-500", "2 running", "2 running jobs");
		expectRow("o/one", "running", "bg-blue-500", "1 running", "1 running job");
		expectRow(
			"o/wait",
			"waiting",
			"bg-amber-500",
			"3 waiting",
			"3 waiting jobs",
		);
		expectRow(
			"o/wait1",
			"waiting",
			"bg-amber-500",
			"1 waiting",
			"1 waiting job",
		);
		expectRow(
			"o/load",
			"loading",
			"bg-gray-400 animate-pulse",
			"checking GitHub…",
			"checking GitHub for its issues and jobs",
		);
		expectRow("o/idle", "idle", "bg-gray-400", "0", "no active jobs");
		expectRow("o/unknown", "idle", "bg-gray-400", "0", "no active jobs");
		expect(
			item(w, "o/idle").find('[data-testid="project-nav-dot"]').classes(),
		).not.toContain("animate-pulse");
	});

	it("counts running jobs against each project's limit (#2696)", async () => {
		state.projects.value = [
			{ name: "o/own", running: 3, slots: { running: 3, limit: 4, own: true } },
			{
				name: "o/shared",
				running: 1,
				slots: { running: 1, limit: 20, own: false },
			},
			{ name: "o/idle", slots: { running: 0, limit: 2, own: true } },
		];
		const w = await render({
			agent: "",
			targets: ["o/own", "o/shared", "o/idle"],
		});
		const count = (name: string) =>
			item(w, name).find('[data-testid="project-nav-count"]').text();
		expect(count("o/own")).toBe("· 3/4 running");
		expect(count("o/shared")).toBe("· 1/20 (global)");
		expect(count("o/idle")).toBe("· 0");
		expect(
			item(w, "o/own")
				.find('[data-testid="project-nav-link"]')
				.attributes("title"),
		).toBe("Open o/own: 3 running jobs (3/4 running)");
	});

	it("links each project to its agent's page, carrying the board's state filter", async () => {
		state.projects.value = [{ name: "o/r", running: 1 }];
		const w = await render(
			{ agent: "bot", targets: ["o/r"] },
			"/board?state=done&other=x",
		);
		const href = item(w, "o/r")
			.find('[data-testid="project-nav-link"]')
			.attributes("href");
		expect(href).toBe("/agents/bot/projects/o%2Fr?state=done");
	});

	it("links to the system watch page without a filter when none is set", async () => {
		const w = await render({ agent: "", targets: ["o/r"] }, "/board?state=");
		const href = item(w, "o/r")
			.find('[data-testid="project-nav-link"]')
			.attributes("href");
		expect(href).toBe("/system/watches/o%2Fr");
	});

	it("shows a scheduled link only for projects with scheduled tasks", async () => {
		state.projects.value = [
			{ name: "o/s", scheduled: 4 },
			{ name: "o/n", scheduled: 0 },
		];
		const w = await render({ agent: "bot", targets: ["o/s", "o/n"] });
		const sched = item(w, "o/s").find('[data-testid="project-nav-scheduled"]');
		expect(sched.exists()).toBe(true);
		expect(sched.text()).toBe("Scheduled 4");
		expect(sched.attributes("title")).toBe("o/s's scheduled tasks");
		expect(sched.attributes("href")).toBe(
			"/agents/bot/projects/o%2Fs?state=scheduled",
		);
		expect(
			item(w, "o/n").find('[data-testid="project-nav-scheduled"]').exists(),
		).toBe(false);
	});

	it("updates as the live project list changes", async () => {
		const w = await render({ agent: "", targets: ["o/r"] });
		expect(
			item(w, "o/r").find('[data-testid="project-nav-count"]').text(),
		).toBe("· 0");
		state.projects.value = [{ name: "o/r", running: 3, scheduled: 1 }];
		await flushPromises();
		expect(
			item(w, "o/r").find('[data-testid="project-nav-count"]').text(),
		).toBe("· 3 running");
		expect(
			item(w, "o/r").find('[data-testid="project-nav-scheduled"]').exists(),
		).toBe(true);
	});

	it("fades the edges that have more pills past them when scrolled", async () => {
		const w = await render({ agent: "", targets: ["o/a", "o/b"] });
		const nav = w.find('[data-testid="project-nav"]');
		const el = nav.element as HTMLElement;
		expect(el.style.maskImage).toBe("");
		Object.defineProperty(el, "clientWidth", {
			configurable: true,
			value: 100,
		});
		Object.defineProperty(el, "scrollWidth", {
			configurable: true,
			value: 300,
		});
		Object.defineProperty(el, "scrollLeft", { configurable: true, value: 50 });
		await nav.trigger("scroll");
		expect(el.style.maskImage).toContain("transparent, #000 1.5rem");
		expect(el.style.maskImage).toContain(
			"#000 calc(100% - 1.5rem), transparent",
		);
	});
});
