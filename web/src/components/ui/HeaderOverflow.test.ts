// @vitest-environment happy-dom
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { h } from "vue";
import { HEADER_ICON_CLS } from "../../lib/headerActions";
import HeaderOverflow from "./HeaderOverflow.vue";

enableAutoUnmount(afterEach);

function mountOverflow(props: { collapsed: boolean; label?: string }) {
	return mount(HeaderOverflow, {
		props,
		slots: {
			default: () => h("button", { "data-testid": "slot-action" }, "Act"),
		},
		attachTo: document.body,
	});
}

const byTestId = (id: string) =>
	document.body.querySelector(`[data-testid="${id}"]`);

describe("HeaderOverflow", () => {
	it("renders the actions in place without a trigger when not collapsed", () => {
		const wrapper = mountOverflow({ collapsed: false });

		expect(wrapper.find('[data-testid="slot-action"]').text()).toBe("Act");
		expect(byTestId("header-overflow")).toBeNull();
		expect(byTestId("header-overflow-items")).toBeNull();
	});

	it("hides the actions behind a labelled trigger when collapsed", () => {
		mountOverflow({ collapsed: true });

		const trigger = byTestId("header-overflow") as HTMLButtonElement;
		expect(trigger).not.toBeNull();
		expect(trigger.getAttribute("type")).toBe("button");
		expect(trigger.getAttribute("aria-label")).toBe("More actions");
		expect(trigger.getAttribute("title")).toBe("More actions");
		for (const cls of HEADER_ICON_CLS.split(/\s+/).filter(Boolean))
			expect(trigger.classList.contains(cls)).toBe(true);
		expect(trigger.querySelector("svg")).not.toBeNull();
		expect(byTestId("slot-action")).toBeNull();
		expect(byTestId("header-overflow-items")).toBeNull();
	});

	it("uses a custom label for the trigger", () => {
		mountOverflow({ collapsed: true, label: "Board actions" });

		const trigger = byTestId("header-overflow") as HTMLButtonElement;
		expect(trigger.getAttribute("aria-label")).toBe("Board actions");
		expect(trigger.getAttribute("title")).toBe("Board actions");
	});

	it("opens a popover with the actions when the trigger is clicked", async () => {
		mountOverflow({ collapsed: true });

		(byTestId("header-overflow") as HTMLButtonElement).click();
		await flushPromises();

		const items = byTestId("header-overflow-items");
		expect(items).not.toBeNull();
		expect(
			items?.querySelector('[data-testid="slot-action"]')?.textContent,
		).toBe("Act");
		expect(byTestId("header-overflow")?.getAttribute("aria-expanded")).toBe(
			"true",
		);
	});

	it("switches between in-place and collapsed rendering when the prop changes", async () => {
		const wrapper = mountOverflow({ collapsed: false });
		expect(byTestId("header-overflow")).toBeNull();

		await wrapper.setProps({ collapsed: true });
		expect(byTestId("header-overflow")).not.toBeNull();
		expect(byTestId("slot-action")).toBeNull();

		await wrapper.setProps({ collapsed: false });
		expect(byTestId("header-overflow")).toBeNull();
		expect(byTestId("slot-action")).not.toBeNull();
	});
});
