// @vitest-environment happy-dom
import CogIcon from "@heroicons/vue/24/outline/Cog6ToothIcon";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, h } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { SwitcherItem } from "../../lib/switcher";
import BreadcrumbSwitcher from "../ui/BreadcrumbSwitcher.vue";
import SettingsPageHeader, {
	type SettingsBack,
	type SettingsCrumb,
} from "./SettingsPageHeader.vue";

const identity = {
	icon: CogIcon,
	iconClass: "text-test-icon",
	tileClass: "bg-test-tile",
};

const Blank = defineComponent({ render: () => h("div") });

let wrapper: VueWrapper | null = null;
let router: Router;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

async function mountHeader(
	props: {
		crumbs: SettingsCrumb[];
		back?: SettingsBack | null;
		titleLink?: { href: string; title: string } | null;
		switcher?: { title: string; items: SwitcherItem[] } | null;
		collapsed?: number;
		compact?: boolean;
		iconWide?: boolean;
		titleHidden?: boolean;
	},
	slots: Record<string, string> = {},
) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:any(.*)*", component: Blank }],
	});
	await router.push("/start");
	await router.isReady();
	wrapper = mount(SettingsPageHeader, {
		props: { identity, ...props },
		slots,
		global: {
			plugins: [router],
			stubs: { BreadcrumbSwitcher: true },
		},
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

function crumbItems(w: VueWrapper) {
	return w.findAll('[data-testid="settings-breadcrumb"] li');
}

describe("SettingsPageHeader", () => {
	it("titles the page after the last crumb and marks it current", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "System", to: "/system" }, { label: "Providers" }],
		});
		expect(w.get('[data-testid="settings-title"]').text()).toBe("Providers");
		const current = w.get('[data-testid="settings-current"]');
		expect(current.attributes("aria-current")).toBe("page");
		expect(current.text()).toBe("Providers");
		expect(w.findComponent(BreadcrumbSwitcher).exists()).toBe(false);
	});

	it("renders an empty title when there are no crumbs", async () => {
		const w = await mountHeader({ crumbs: [] });
		expect(w.get('[data-testid="settings-title"]').text()).toBe("");
		expect(crumbItems(w)).toHaveLength(0);
		expect(w.find('[data-testid="settings-back-none"]').exists()).toBe(true);
	});

	it("links the back arrow to the nearest linked crumb above the current page", async () => {
		const w = await mountHeader({
			crumbs: [
				{ label: "Agents", to: "/agents" },
				{ label: "Bob" },
				{ label: "Settings" },
			],
		});
		const back = w.get('[data-testid="settings-back"]');
		expect(back.attributes("href")).toBe("/agents");
		expect(back.attributes("aria-label")).toBe("Back to Agents");
		expect(back.attributes("title")).toBe("Back to Agents");
		expect(w.find('[data-testid="settings-back-none"]').exists()).toBe(false);
	});

	it("disables the back arrow when no crumb above the current page links", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "Unlinked" }, { label: "Page" }],
		});
		expect(w.find('[data-testid="settings-back"]').exists()).toBe(false);
		const none = w.get('[data-testid="settings-back-none"]');
		expect(none.attributes("aria-hidden")).toBe("true");
		expect(none.classes()).toContain("pointer-events-none");
	});

	it("uses an explicit back target over the crumbs", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "System", to: "/system" }, { label: "Page" }],
			back: { label: "Overview", to: "/overview" },
		});
		const back = w.get('[data-testid="settings-back"]');
		expect(back.attributes("href")).toBe("/overview");
		expect(back.attributes("aria-label")).toBe("Back to Overview");
	});

	it("shows no back link when back is null even if a crumb links", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "System", to: "/system" }, { label: "Page" }],
			back: null,
		});
		expect(w.find('[data-testid="settings-back"]').exists()).toBe(false);
		expect(w.find('[data-testid="settings-back-none"]').exists()).toBe(true);
	});

	it("navigates through a linked crumb and renders unlinked crumbs as text", async () => {
		const w = await mountHeader({
			crumbs: [
				{ label: "System", to: "/system" },
				{ label: "Middle" },
				{ label: "Section", to: "/system/section" },
				{ label: "Page" },
			],
		});
		const items = crumbItems(w);
		expect(items).toHaveLength(4);
		expect(items.map((li) => li.attributes("title"))).toEqual([
			"System",
			"Middle",
			"Section",
			"Page",
		]);
		expect(items[1].find("a").exists()).toBe(false);
		expect(items[1].text()).toBe("Middle");

		const link = items[2].get("a");
		expect(link.attributes("href")).toBe("/system/section");
		await link.trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/system/section");
	});

	it("gives each crumb its truncation and visibility classes", async () => {
		const w = await mountHeader({
			crumbs: [
				{ label: "First", to: "/a" },
				{ label: "Middle", to: "/b" },
				{ label: "Parent", to: "/c" },
				{ label: "Current" },
			],
		});
		const [first, middle, parent, current] = crumbItems(w);
		// The first crumb hides below sm, keeping a share of the row.
		expect(first.classes()).toEqual(
			expect.arrayContaining(["hidden", "sm:flex", "max-w-[40%]", "shrink-0"]),
		);
		// Middle crumbs shrink first and hide below sm.
		expect(middle.classes()).toEqual(
			expect.arrayContaining([
				"hidden",
				"sm:flex",
				"min-w-[2.75rem]",
				"shrink",
			]),
		);
		// The parent crumb always shows.
		expect(parent.classes()).toContain("flex");
		expect(parent.classes()).not.toContain("hidden");
		expect(parent.classes()).toContain("shrink");
		// The current crumb keeps its width.
		expect(current.classes()).toEqual(
			expect.arrayContaining(["flex", "max-w-[60%]", "shrink-0"]),
		);
		// The first crumb has no chevron; the parent's chevron hides below sm.
		expect(first.find("svg").exists()).toBe(false);
		expect(parent.get("svg").classes()).toContain("hidden");
		expect(current.get("svg").classes()).not.toContain("hidden");
	});

	it("shows the first crumb below sm when it is the parent", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "System", to: "/system" }, { label: "Page" }],
		});
		const [first] = crumbItems(w);
		expect(first.classes()).toContain("flex");
		expect(first.classes()).not.toContain("hidden");
		expect(first.classes()).toContain("max-w-[40%]");
	});

	it("makes the current crumb a switcher when one is given", async () => {
		const items: SwitcherItem[] = [
			{ key: "a", label: "A", to: "/a", icon: "repo", current: true },
		];
		const w = await mountHeader({
			crumbs: [{ label: "Projects", to: "/projects" }, { label: "A" }],
			switcher: { title: "Switch project", items },
		});
		const sw = w.getComponent(BreadcrumbSwitcher);
		expect(sw.props("label")).toBe("A");
		expect(sw.props("title")).toBe("Switch project");
		expect(sw.props("items")).toEqual(items);
	});

	it("opens the title link in a new tab", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "aviary" }],
			titleLink: { href: "https://example.com/repo", title: "Open repository" },
		});
		const a = w.get('[data-testid="settings-title"] a');
		expect(a.attributes("href")).toBe("https://example.com/repo");
		expect(a.attributes("target")).toBe("_blank");
		expect(a.attributes("rel")).toBe("noopener noreferrer");
		expect(a.attributes("title")).toBe("Open repository");
		expect(a.text()).toBe("aviary");
	});

	it("shows the identity's icon tile in a full header", async () => {
		const w = await mountHeader({ crumbs: [{ label: "Page" }] });
		const tile = w.get('[data-testid="settings-header-icon"]');
		expect(tile.classes()).toEqual(
			expect.arrayContaining(["bg-test-tile", "inline-flex"]),
		);
		expect(tile.get("svg").classes()).toContain("text-test-icon");
		const row = w.get('[data-testid="settings-title-row"]');
		expect(row.classes()).toEqual(
			expect.arrayContaining(["flex-wrap", "py-3"]),
		);
		expect(row.attributes("style")).toBeUndefined();
	});

	it("shows the icon tile only from md up when iconWide is set", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "Page" }],
			iconWide: true,
		});
		const tile = w.get('[data-testid="settings-header-icon"]');
		expect(tile.classes()).toEqual(
			expect.arrayContaining(["hidden", "md:inline-flex"]),
		);
	});

	it("drops the icon tile and keeps one line in a compact header", async () => {
		const w = await mountHeader({ crumbs: [{ label: "Page" }], compact: true });
		expect(w.find('[data-testid="settings-header-icon"]').exists()).toBe(false);
		const row = w.get('[data-testid="settings-title-row"]');
		expect(row.classes()).toEqual(
			expect.arrayContaining(["flex-nowrap", "py-2"]),
		);
		const title = w.get('[data-testid="settings-title"]');
		expect(title.classes()).toContain("shrink-0");
		expect(title.classes()).not.toContain("sr-only");
	});

	it("hides a compact header's title from sight but not screen readers", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "Page" }],
			compact: true,
			titleHidden: true,
		});
		const title = w.get('[data-testid="settings-title"]');
		expect(title.classes()).toContain("sr-only");
		expect(title.text()).toBe("Page");
	});

	it("ignores titleHidden outside a compact header", async () => {
		const w = await mountHeader({
			crumbs: [{ label: "Page" }],
			titleHidden: true,
		});
		expect(w.get('[data-testid="settings-title"]').classes()).not.toContain(
			"sr-only",
		);
	});

	it("slides the title row up by the collapsed amount", async () => {
		const w = await mountHeader({ crumbs: [{ label: "Page" }], collapsed: 24 });
		expect(
			(w.get('[data-testid="settings-title-row"]').element as HTMLElement).style
				.marginTop,
		).toBe("-24px");
	});

	it("renders the icon, status, subtitle and actions slots", async () => {
		const w = await mountHeader(
			{ crumbs: [{ label: "Page" }] },
			{
				icon: '<i data-testid="custom-icon" />',
				status: '<b data-testid="chip">Running</b>',
				default: "A subtitle",
				actions: '<button data-testid="act">Save</button>',
			},
		);
		const tile = w.get('[data-testid="settings-header-icon"]');
		expect(tile.find('[data-testid="custom-icon"]').exists()).toBe(true);
		expect(tile.find("svg").exists()).toBe(false);
		expect(w.get('[data-testid="settings-status"]').text()).toBe("Running");
		expect(w.get('[data-testid="settings-subtitle"]').text()).toBe(
			"A subtitle",
		);
		const actions = w.get('[data-testid="settings-actions"]');
		expect(actions.find('[data-testid="act"]').exists()).toBe(true);
		expect(actions.find("#page-header-actions").exists()).toBe(true);
	});
});
