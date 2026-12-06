// @vitest-environment happy-dom
import type { VueWrapper } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSidebarOrder } from "../../composables/useSidebarOrder";
import type { SidebarProject } from "./SidebarProjectList.vue";
import SidebarProjectList from "./SidebarProjectList.vue";
import { mountSidebarList, sidebarRows } from "./testSupport";

// #2490: an agent's Code Loop projects in the sidebar. The preferences API is
// faked so a saved order stays local; the "…" menu is stubbed to one button
// per action so each test picks an action directly.

const fakes = vi.hoisted(() => ({ request: vi.fn() }));

vi.mock("../../lib/preferencesApi", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../../lib/preferencesApi")>();
	return { ...actual, requestPreferences: fakes.request };
});

const { rows, row, action, pick, actions } = sidebarRows("project");

const project = (
	key: string,
	extra: Partial<SidebarProject> = {},
): SidebarProject => ({
	key,
	label: `Project ${key}`,
	to: `/projects/${key}`,
	...extra,
});

async function mountProjects(
	projects: SidebarProject[] = ["a", "b", "c"].map((key) => project(key)),
	isActive: (p: SidebarProject) => boolean = () => false,
) {
	const { wrapper } = await mountSidebarList(SidebarProjectList, {
		props: { projects, isActive },
	});
	return wrapper;
}

const keys = (w: VueWrapper) =>
	rows(w).map((r) => r.attributes("data-project"));

/** The badges on a project's row, by kind. */
const badges = (w: VueWrapper, key: string) =>
	["manual", "loading", "running"].filter((kind) =>
		row(w, key).find(`[data-testid="project-${kind}-badge"]`).exists(),
	);

beforeEach(() => {
	fakes.request.mockReset();
	fakes.request.mockResolvedValue(null);
	useSidebarOrder().order.value = {};
	localStorage.clear();
});

describe("SidebarProjectList", () => {
	it("lists every project with its label and link", async () => {
		const many = Array.from({ length: 12 }, (_, i) => project(`p${i}`));
		const w = await mountProjects(many);
		expect(
			rows(w).map((r) => [r.get("a").text(), r.get("a").attributes("href")]),
		).toEqual(many.map((p) => [p.label, p.to]));
		expect(w.find('[data-testid="sidebar-projects-more"]').exists()).toBe(
			false,
		);
	});

	it("highlights only the active project", async () => {
		const w = await mountProjects(undefined, (p) => p.key === "b");
		const highlighted = rows(w).filter((r) =>
			r.classes().includes("bg-gray-100"),
		);
		expect(highlighted.map((r) => r.attributes("data-project"))).toEqual(["b"]);
		expect(w.findAll("a.font-semibold").map((l) => l.text())).toEqual([
			"Project b",
		]);
	});

	it.each<[string, Partial<SidebarProject>, string[]]>([
		["no badge for an idle project", {}, []],
		["the running badge", { running: 2 }, ["running"]],
		["the manual badge", { manual: true }, ["manual"]],
		[
			"the manual and running badges together",
			{ manual: true, running: 1 },
			["manual", "running"],
		],
		[
			"only the loading badge while loading",
			{ loading: true, manual: true, running: 2 },
			["loading"],
		],
	])("shows %s", async (_, extra, expected) => {
		const w = await mountProjects([project("a", extra)]);
		expect(badges(w, "a")).toEqual(expected);
	});

	it("shows the number of running jobs", async () => {
		const w = await mountProjects([project("a", { running: 2 })]);
		expect(
			row(w, "a").get('[data-testid="project-running-badge"]').text(),
		).toBe("2");
	});

	it("offers only the order actions in a project's menu", async () => {
		const w = await mountProjects();
		expect(actions(w, "Project b").map((a) => a.key)).toEqual([
			"move-up",
			"move-down",
		]);
		expect(action(w, "a", "move-up").attributes("disabled")).toBeDefined();
		expect(action(w, "c", "move-down").attributes("disabled")).toBeDefined();
	});

	it("reorders and resets the agent's projects from the menu", async () => {
		const w = await mountProjects();
		await pick(w, "a", "move-down");
		expect(keys(w)).toEqual(["b", "a", "c"]);
		expect(fakes.request).toHaveBeenLastCalledWith(
			"/api/preferences/sidebar-order",
			"PUT",
			{ section: "projects:bot", order: ["b", "a", "c"] },
		);
		expect(w.get('[data-testid="sidebar-order-status"]').text()).toBe(
			"Project a moved to position 2 of 3",
		);

		await pick(w, "a", "reset-order");
		expect(keys(w)).toEqual(["a", "b", "c"]);
	});
});
