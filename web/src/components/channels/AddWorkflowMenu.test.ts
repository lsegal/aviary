// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AgentChannel } from "../../stores/settings";
import AddWorkflowMenu from "./AddWorkflowMenu.vue";

// Radix's dropdown needs pointer events and a real layout; render its parts
// inline so the menu items are always present, and fire `select` on click.
vi.mock("radix-vue", async () => {
	const { defineComponent, h } = await import("vue");
	const pass = (name: string, tag = "div") =>
		defineComponent({
			name,
			inheritAttrs: false,
			setup(_, { slots, attrs }) {
				return () => h(tag, attrs, slots.default?.());
			},
		});
	return {
		DropdownMenuRoot: pass("DropdownMenuRoot"),
		DropdownMenuTrigger: pass("DropdownMenuTrigger"),
		DropdownMenuPortal: pass("DropdownMenuPortal"),
		DropdownMenuContent: pass("DropdownMenuContent"),
		DropdownMenuLabel: pass("DropdownMenuLabel"),
		DropdownMenuItem: defineComponent({
			name: "DropdownMenuItem",
			inheritAttrs: false,
			emits: ["select"],
			setup(_, { slots, attrs, emit }) {
				return () =>
					h(
						"div",
						{ ...attrs, role: "menuitem", onClick: () => emit("select") },
						slots.default?.(),
					);
			},
		}),
	};
});

const MessagingLogo = defineComponent({
	props: ["name", "disabled"],
	setup: (p) => () =>
		h("span", {
			"data-testid": "logo",
			"data-name": p.name,
			"data-disabled": String(p.disabled),
		}),
});

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function mountMenu(
	channels: AgentChannel[],
	primary?: boolean,
): Promise<{ w: VueWrapper; router: Router }> {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:pathMatch(.*)*", component: { render: () => null } }],
	});
	await router.push("/");
	await router.isReady();
	wrapper = mount(AddWorkflowMenu, {
		props: { agent: "bot", channels, primary },
		global: { plugins: [router], stubs: { MessagingLogo } },
	});
	return { w: wrapper, router };
}

const slack = { type: "slack", name: "team" } as AgentChannel;
const discord = { type: "discord", id: "d1", enabled: false } as AgentChannel;
const custom = { type: "mystery", name: "odd" } as AgentChannel;

describe("AddWorkflowMenu", () => {
	it("disables the button until the agent has a channel", async () => {
		const { w } = await mountMenu([]);
		const btn = w.get('[data-testid="add-workflow"]');
		expect(btn.element.tagName).toBe("BUTTON");
		expect(btn.attributes("disabled")).toBeDefined();
		expect(btn.attributes("title")).toContain("Add a channel first");
		expect(btn.classes()).toContain("disabled:cursor-not-allowed");
		expect(btn.classes()).not.toContain("bg-blue-600");
		expect(w.find('[data-testid="add-workflow-menu"]').exists()).toBe(false);
	});

	it("uses the primary style when asked", async () => {
		const { w } = await mountMenu([], true);
		expect(w.get('[data-testid="add-workflow"]').classes()).toContain(
			"bg-blue-600",
		);
	});

	it("links straight to the only channel's Workflows tab", async () => {
		const { w, router } = await mountMenu([slack]);
		const link = w.get('[data-testid="add-workflow"]');
		expect(link.element.tagName).toBe("A");
		const target = router.resolve(link.attributes("href") ?? "");
		expect(target.query).toEqual({ tab: "workflows" });
		expect(target.path).toContain("team");
		expect(w.find('[data-testid="add-workflow-menu"]').exists()).toBe(false);

		await link.trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe(target.fullPath);
	});

	it("offers a menu of channels when there are several", async () => {
		const { w } = await mountMenu([slack, discord, custom]);
		const trigger = w.get('[data-testid="add-workflow"]');
		expect(trigger.element.tagName).toBe("BUTTON");
		expect(trigger.attributes("aria-haspopup")).toBe("menu");
		expect(trigger.attributes("disabled")).toBeUndefined();

		const menu = w.get('[data-testid="add-workflow-menu"]');
		expect(menu.text()).toContain("Add a workflow to");
		const items = w.findAll('[data-testid="add-workflow-channel"]');
		expect(items.map((i) => i.text())).toEqual(["team", "d1", "odd"]);

		// Known channel types show their logo, dimmed when disabled; unknown
		// types show none.
		const logos = w.findAll('[data-testid="logo"]');
		expect(logos.map((l) => l.attributes("data-name"))).toEqual([
			"slack",
			"discord",
		]);
		expect(logos.map((l) => l.attributes("data-disabled"))).toEqual([
			"false",
			"true",
		]);
		expect(items[2]?.find('[data-testid="logo"]').exists()).toBe(false);
	});

	it("opens the chosen channel's Workflows tab", async () => {
		const { w, router } = await mountMenu([slack, discord]);
		const push = vi.spyOn(router, "push");
		const items = w.findAll('[data-testid="add-workflow-channel"]');

		await items[1]?.trigger("click");
		await flushPromises();
		expect(push).toHaveBeenCalledTimes(1);
		const arg = push.mock.calls[0]?.[0] as {
			path: string;
			query: Record<string, string>;
		};
		expect(arg.query).toEqual({ tab: "workflows" });
		expect(arg.path).toContain("d1");
		expect(router.currentRoute.value.path).toBe(arg.path);
		expect(router.currentRoute.value.query).toEqual({ tab: "workflows" });
	});
});
