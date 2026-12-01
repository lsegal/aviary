// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { computed, defineComponent, ref } from "vue";
import { type NavEditGroup, navEditGroupsKey } from "../../lib/navEditGroups";
import { emptyNavPrefs, type NavPrefs } from "../../lib/navPrefs";

const prefs = ref<NavPrefs>(emptyNavPrefs());
const reset = vi.fn(() => {
	prefs.value = emptyNavPrefs();
});

vi.mock("../../composables/useNavPrefs", () => ({
	useNavPrefs: () => ({ prefs, reset }),
}));

import NavEditor from "./NavEditor.vue";

const NavOrderListStub = defineComponent({
	name: "NavOrderList",
	props: ["list", "title", "items"],
	template: '<div data-testid="nav-order-list-stub" />',
});

const groups: NavEditGroup[] = [
	{
		list: "agentPages",
		title: "Agent pages",
		items: [
			{ key: "chat", label: "Chat" },
			{ key: "tasks", label: "Tasks" },
		],
	},
	{
		list: "systemPages",
		title: "System",
		items: [{ key: "settings", label: "Settings" }],
	},
];

let wrapper: VueWrapper | undefined;

function mountEditor(provided?: NavEditGroup[]) {
	wrapper = mount(NavEditor, {
		global: {
			stubs: { NavOrderList: NavOrderListStub },
			provide:
				provided === undefined
					? {}
					: { [navEditGroupsKey as symbol]: computed(() => provided) },
		},
	});
	return wrapper;
}

beforeEach(() => {
	prefs.value = emptyNavPrefs();
	reset.mockClear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("NavEditor", () => {
	it("renders one list per provided group with its list, title and items", () => {
		const w = mountEditor(groups);
		const lists = w.findAllComponents(NavOrderListStub);
		expect(lists).toHaveLength(2);
		expect(lists.map((l) => l.props())).toEqual([
			{ list: "agentPages", title: "Agent pages", items: groups[0].items },
			{ list: "systemPages", title: "System", items: groups[1].items },
		]);
	});

	it("renders no lists when the layout provides no groups", () => {
		const w = mountEditor();
		expect(w.find('[data-testid="nav-editor"]').exists()).toBe(true);
		expect(w.findAllComponents(NavOrderListStub)).toHaveLength(0);
		expect(w.find('[data-testid="nav-edit-reset"]').exists()).toBe(true);
	});

	it("disables reset while the sidebar uses the built-in layout", async () => {
		const w = mountEditor(groups);
		const button = w.get('[data-testid="nav-edit-reset"]');
		expect(button.text()).toBe("Reset sidebar");
		expect(button.attributes("disabled")).toBeDefined();
		await button.trigger("click");
		expect(reset).not.toHaveBeenCalled();
	});

	it("enables reset once customized and resets on click", async () => {
		prefs.value = {
			...emptyNavPrefs(),
			hidden: { ...emptyNavPrefs().hidden, systemPages: ["settings"] },
		};
		const w = mountEditor(groups);
		const button = w.get('[data-testid="nav-edit-reset"]');
		expect(button.attributes("disabled")).toBeUndefined();

		await button.trigger("click");
		expect(reset).toHaveBeenCalledTimes(1);
		expect(w.get('[data-testid="nav-edit-reset"]').attributes("disabled")).toBe(
			"",
		);
	});

	it("follows changes to the customized state", async () => {
		const w = mountEditor(groups);
		prefs.value = {
			...emptyNavPrefs(),
			order: { ...emptyNavPrefs().order, agentPages: ["tasks", "chat"] },
		};
		await w.vm.$nextTick();
		expect(
			w.get('[data-testid="nav-edit-reset"]').attributes("disabled"),
		).toBeUndefined();
	});
});
