// Shared harness for the sidebar Agent*List component tests (#1924). Each
// list renders through SidebarItemList + SidebarItemRow, so the tests share
// one "…" menu stub, one router-backed mount and one set of row helpers; the
// component-specific vi.mock fakes stay in each test file.
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, vi } from "vitest";
import { type Component, defineComponent, h } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { SidebarItemAction } from "./types";

/** Stands in for SidebarItemMenu: one button per action, so a test clicks an
 * action directly instead of opening the menu. */
export const SidebarItemMenuStub = defineComponent({
	name: "SidebarItemMenu",
	props: {
		label: { type: String, required: true },
		actions: { type: Array as () => SidebarItemAction[], required: true },
		testid: { type: String, required: true },
	},
	emits: ["select"],
	setup(props, { emit }) {
		return () =>
			h(
				"div",
				{ "data-testid": props.testid },
				props.actions.map((a) =>
					h(
						"button",
						{
							type: "button",
							"data-action": a.key,
							"data-danger": a.danger ? "true" : undefined,
							disabled: a.disabled,
							title: a.title,
							onClick: () => emit("select", a.key),
						},
						a.label,
					),
				),
			);
	},
});

let mounted: VueWrapper | undefined;

afterEach(() => {
	mounted?.unmount();
	mounted = undefined;
	vi.useRealTimers();
	vi.restoreAllMocks();
});

/** Mounts a sidebar list for `agent` under a catch-all memory router at
 * `path`, with any other `props` and the menu stubbed. It is unmounted after
 * each test. */
export async function mountSidebarList(
	component: Component,
	{
		agent = "bot",
		path = "/",
		props = {},
	}: { agent?: string; path?: string; props?: Record<string, unknown> } = {},
): Promise<{ wrapper: VueWrapper; router: Router }> {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: { render: () => null } }],
	});
	await router.push(path);
	await router.isReady();
	const wrapper = mount(component, {
		props: { ...props, agent },
		attachTo: document.body,
		global: {
			plugins: [router],
			stubs: { SidebarItemMenu: SidebarItemMenuStub },
		},
	});
	mounted = wrapper;
	await flushPromises();
	return { wrapper, router };
}

/** Row helpers for rows marked `data-testid="<kind>-row"` and named by
 * `data-<kind>`. */
export function sidebarRows(kind: string) {
	const rows = (w: VueWrapper) => w.findAll(`[data-testid="${kind}-row"]`);
	const row = (w: VueWrapper, name: string) =>
		w.get(`[data-testid="${kind}-row"][data-${kind}="${name}"]`);
	const action = (w: VueWrapper, name: string, key: string) =>
		row(w, name).get(`button[data-action="${key}"]`);
	const pick = async (w: VueWrapper, name: string, key: string) => {
		await action(w, name, key).trigger("click");
		await flushPromises();
	};
	/** The actions passed to a row's menu, found by its label. */
	const actions = (w: VueWrapper, name: string) =>
		w
			.findAllComponents(SidebarItemMenuStub)
			.find((m) => m.props("label") === name)
			?.props("actions") as SidebarItemAction[];
	return { rows, row, action, pick, actions };
}
