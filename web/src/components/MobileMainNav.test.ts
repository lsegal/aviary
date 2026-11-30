// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import MobileMainNav, { type MobileNavItem } from "./MobileMainNav.vue";

// The scroll fade measures real layout, which happy-dom does not have, so
// the composable is replaced and its calls recorded.
const fade = vi.hoisted(() => ({
	measure: vi.fn(),
	observe: vi.fn(),
	revealActive: vi.fn(),
	row: null as unknown,
}));

vi.mock("../composables/useScrollFade", () => ({
	useScrollFade: (row: unknown) => {
		fade.row = row;
		return {
			fadeStyle: ref({ maskImage: "linear-gradient(red, blue)" }),
			measure: fade.measure,
			observe: fade.observe,
			revealActive: fade.revealActive,
		};
	},
}));

const Blank = { template: "<div />" };

let router: Router;
let wrapper: VueWrapper | null = null;

function items(): MobileNavItem[] {
	return [
		{
			key: "chat",
			label: "Chat",
			to: "/chat",
			active: true,
			testid: "nav-chat",
		},
		{
			key: "projects",
			label: "Projects",
			to: { name: "projects" },
			active: false,
			running: 3,
			testid: "nav-projects",
		},
		{ key: "logs", label: "Logs", to: "/logs", active: false, running: 0 },
	];
}

async function mountNav(list: MobileNavItem[] = items()) {
	wrapper = mount(MobileMainNav, {
		props: { items: list },
		global: { plugins: [router] },
	});
	await flushPromises();
	return wrapper;
}

beforeEach(async () => {
	vi.clearAllMocks();
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/", component: Blank },
			{ path: "/chat", component: Blank },
			{ path: "/projects", name: "projects", component: Blank },
			{ path: "/logs", component: Blank },
			{ path: "/agents", component: Blank },
		],
	});
	await router.push("/");
	await router.isReady();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("MobileMainNav", () => {
	it("renders every item as a link with its label, href and test id", async () => {
		const w = await mountNav();
		const nav = w.get('[data-testid="mobile-main-nav"]');
		expect(nav.attributes("aria-label")).toBe("Main");
		expect(nav.attributes("style")).toContain("linear-gradient(red, blue)");

		const links = w.findAll("a");
		expect(links.map((a) => a.text().replace(/\d+$/, "").trim())).toEqual([
			"Chat",
			"Projects",
			"Logs",
		]);
		expect(links.map((a) => a.attributes("href"))).toEqual([
			"/chat",
			"/projects",
			"/logs",
		]);
		expect(links.map((a) => a.attributes("data-key"))).toEqual([
			"chat",
			"projects",
			"logs",
		]);
		expect(links[0].attributes("data-testid")).toBe("nav-chat");
		expect(links[1].attributes("data-testid")).toBe("nav-projects");
		expect(links[2].attributes("data-testid")).toBeUndefined();
	});

	it("marks only the active item as the current page with the active pill", async () => {
		const w = await mountNav();
		const [chat, projects] = w.findAll("a");

		expect(chat.attributes("data-active")).toBe("true");
		expect(chat.attributes("aria-current")).toBe("page");
		expect(chat.classes()).toContain("text-gray-950");
		expect(chat.classes()).toContain("shadow-sm");
		expect(chat.classes()).not.toContain("text-gray-600");

		expect(projects.attributes("data-active")).toBeUndefined();
		expect(projects.attributes("aria-current")).toBeUndefined();
		expect(projects.classes()).toContain("text-gray-600");
		expect(projects.classes()).not.toContain("shadow-sm");
		for (const link of w.findAll("a")) {
			expect(link.classes()).toContain("rounded-xl");
		}
	});

	it("shows the running badge only for items with running jobs", async () => {
		const w = await mountNav();
		const badges = w.findAll('[data-testid="project-running-badge"]');
		expect(badges).toHaveLength(1);
		expect(badges[0].text()).toBe("3");
		expect(badges[0].attributes("aria-label")).toBe("3 running jobs");
		const [chat, projects, logs] = w.findAll("a");
		expect(
			projects.find('[data-testid="project-running-badge"]').exists(),
		).toBe(true);
		expect(chat.find('[data-testid="project-running-badge"]').exists()).toBe(
			false,
		);
		expect(logs.find('[data-testid="project-running-badge"]').exists()).toBe(
			false,
		);
	});

	it("navigates when a pill is clicked", async () => {
		const w = await mountNav();
		await w.findAll("a")[1].trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/projects");
	});

	it("passes the row element to the scroll fade and measures on scroll", async () => {
		const w = await mountNav();
		const nav = w.get('[data-testid="mobile-main-nav"]');
		expect((fade.row as { value: unknown }).value).toBe(nav.element);

		await nav.trigger("scroll");
		expect(fade.measure).toHaveBeenCalledTimes(1);
	});

	it("reveals the active item on mount", async () => {
		await mountNav();
		expect(fade.revealActive).toHaveBeenCalledTimes(1);
		expect(fade.observe).not.toHaveBeenCalled();
	});

	it("reveals the newly active item after the active item changes", async () => {
		const w = await mountNav();
		fade.revealActive.mockClear();

		const next = items().map((i) => ({ ...i, active: i.key === "logs" }));
		await w.setProps({ items: next });
		await flushPromises();

		expect(fade.revealActive).toHaveBeenCalledTimes(1);
		expect(fade.observe).not.toHaveBeenCalled();
		expect(w.findAll("a")[2].attributes("aria-current")).toBe("page");
	});

	it("does not re-reveal when items change without changing keys or the active item", async () => {
		const w = await mountNav();
		fade.revealActive.mockClear();

		const relabeled = items().map((i) => ({ ...i, label: `${i.label}!` }));
		await w.setProps({ items: relabeled });
		await flushPromises();

		expect(fade.revealActive).not.toHaveBeenCalled();
		expect(fade.observe).not.toHaveBeenCalled();
		expect(w.findAll("a")[0].text()).toBe("Chat!");
	});

	it("observes new pills and reveals the active one when the item keys change", async () => {
		const w = await mountNav();
		fade.revealActive.mockClear();

		const added = [
			...items(),
			{ key: "agents", label: "Agents", to: "/agents", active: false },
		];
		await w.setProps({ items: added });
		await flushPromises();

		expect(fade.observe).toHaveBeenCalledTimes(1);
		expect(fade.revealActive).toHaveBeenCalledTimes(1);
		expect(w.findAll("a")).toHaveLength(4);
		expect(w.findAll("a")[3].attributes("href")).toBe("/agents");
	});

	it("renders an empty row when there are no items", async () => {
		const w = await mountNav([]);
		expect(w.findAll("a")).toHaveLength(0);
		expect(w.find('[data-testid="mobile-main-nav"]').exists()).toBe(true);
		expect(fade.revealActive).toHaveBeenCalledTimes(1);
	});
});
