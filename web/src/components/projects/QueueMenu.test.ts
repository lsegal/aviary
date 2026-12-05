// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import QueueMenu from "./QueueMenu.vue";

// #2353: the project header's "+ Queue" menu, rendered with the real
// radix-vue dropdown. Its content portals to document.body, so items are
// queried there.

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
});

async function mountMenu(props: { noMerge?: boolean } = {}) {
	wrapper = mount(QueueMenu, { props, attachTo: document.body });
	await flushPromises();
	return wrapper;
}

async function openMenu() {
	if (!wrapper) throw new Error("not mounted");
	await wrapper
		.get('[data-testid="queue-menu"]')
		.trigger("keydown", { key: "Enter" });
	await flushPromises();
}

function find(testid: string) {
	return document.body.querySelector<HTMLElement>(`[data-testid="${testid}"]`);
}

function get(testid: string) {
	const found = find(testid);
	if (!found) throw new Error(`no element ${testid}`);
	return found;
}

function items() {
	return Array.from(
		document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'),
	);
}

describe("QueueMenu", () => {
	it("renders a labelled icon trigger with the menu closed", async () => {
		const w = await mountMenu();
		const button = w.get('[data-testid="queue-menu"]');
		expect(button.attributes("aria-label")).toBe("Queue…");
		expect(button.attributes("title")).toBe("Queue…");
		expect(button.find("svg").exists()).toBe(true);
		expect(find("queue-menu-items")).toBeNull();
	});

	it("lists each skill with its label, skill name and title", async () => {
		await mountMenu();
		await openMenu();
		expect(find("queue-menu-items")).not.toBeNull();
		const rows = items().map((el) =>
			Array.from(el.querySelectorAll("span span")).map((s) =>
				s.textContent?.trim(),
			),
		);
		expect(rows).toEqual([
			["Fix issue", "gh-fix"],
			["Safe merge PR", "gh-safe-merge"],
			["Discuss", "gh-discuss"],
		]);
		expect(get("queue-gh-fix").getAttribute("title")).toBe(
			"Have gh-fix fix issues",
		);
		expect(get("queue-gh-safe-merge").getAttribute("title")).toContain(
			"Queue pull requests for gh-safe-merge",
		);
		for (const item of items()) {
			expect(item.hasAttribute("data-disabled")).toBe(false);
		}
	});

	it.each(["gh-fix", "gh-safe-merge", "gh-discuss"])(
		"emits pick with %s when chosen",
		async (skill) => {
			const w = await mountMenu();
			await openMenu();
			get(`queue-${skill}`).click();
			await flushPromises();
			expect(w.emitted("pick")).toEqual([[skill]]);
			expect(find("queue-menu-items")).toBeNull();
		},
	);

	it("disables Safe merge under no_merge and does not emit for it", async () => {
		const w = await mountMenu({ noMerge: true });
		await openMenu();
		const merge = get("queue-gh-safe-merge");
		expect(merge.hasAttribute("data-disabled")).toBe(true);
		expect(merge.getAttribute("title")).toContain("Safe merge is off");
		expect(merge.textContent).toContain("off: no_merge is set");
		expect(merge.textContent).not.toContain("gh-safe-merge");
		expect(get("queue-gh-fix").hasAttribute("data-disabled")).toBe(false);

		merge.click();
		await flushPromises();
		expect(w.emitted("pick")).toBeUndefined();
	});

	it("updates the options when no_merge changes", async () => {
		const w = await mountMenu({ noMerge: true });
		await w.setProps({ noMerge: false });
		await openMenu();
		const merge = get("queue-gh-safe-merge");
		expect(merge.hasAttribute("data-disabled")).toBe(false);
		expect(merge.textContent).toContain("gh-safe-merge");
	});
});
