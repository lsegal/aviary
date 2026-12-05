/**
 * Shared component stubs for the view mount tests under web/src/views
 * (#1927), so each test file does not paste its own copy.
 */
import { defineComponent, h } from "vue";

/**
 * Stands in for AppLayout: renders every slot it offers inside elements
 * with stable test IDs, and accepts the props the views pass to it.
 */
export const AppLayoutStub = defineComponent({
	name: "AppLayout",
	props: {
		crumbs: Array,
		back: Object,
		trail: Object,
		titleLink: Object,
		compactHeader: Boolean,
		headerIconWide: Boolean,
		headerTitleHidden: Boolean,
	},
	setup:
		(_, { slots }) =>
		() =>
			h("div", [
				h("span", { "data-testid": "icon-slot" }, slots["header-icon"]?.()),
				h("header", { "data-testid": "status-slot" }, [
					slots["header-status"]?.(),
					slots.header?.(),
				]),
				h(
					"nav",
					{ "data-testid": "actions-slot" },
					slots["header-actions"]?.(),
				),
				h("main", { "data-testid": "main" }, slots.default?.()),
			]),
});
