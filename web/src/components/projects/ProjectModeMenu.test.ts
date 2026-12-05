// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ProjectModeMenu from "./ProjectModeMenu.vue";

// #2358: the project header's issue discovery (eye) menu, rendered with the
// real radix-vue dropdown. Its content portals to document.body, so items are
// queried there. Only MCP is mocked.

const { callTool } = vi.hoisted(() => ({ callTool: vi.fn() }));
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

let wrapper: VueWrapper | undefined;

beforeEach(() => {
	callTool.mockReset();
	callTool.mockResolvedValue({});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

async function mountMenu(
	props: Partial<{ target: string; manual: boolean; defaultMode: string }> = {},
) {
	wrapper = mount(ProjectModeMenu, {
		props: {
			target: "o/r",
			manual: false,
			defaultMode: "watch",
			...props,
		} as never,
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

function trigger() {
	if (!wrapper) throw new Error("not mounted");
	return wrapper.get('[data-testid="project-mode-menu"]');
}

async function openMenu() {
	await trigger().trigger("keydown", { key: "Enter" });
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

async function choose(testid: string) {
	get(testid).click();
	await flushPromises();
}

describe("ProjectModeMenu", () => {
	it("labels the eye button with the watch mode", async () => {
		await mountMenu();
		const button = trigger();
		expect(button.attributes("aria-label")).toBe("Issue discovery: Watch");
		expect(button.attributes("title")).toBe("Issue discovery: Watch");
		expect(button.attributes("disabled")).toBeUndefined();
		expect(find("project-mode-items")).toBeNull();
	});

	it("labels the eye button with the manual mode", async () => {
		await mountMenu({ manual: true });
		expect(trigger().attributes("aria-label")).toBe(
			"Issue discovery: Manual (no issue watching)",
		);
	});

	it("lists both modes with hints and checks the effective one", async () => {
		await mountMenu({ manual: true });
		await openMenu();

		const items = get("project-mode-items");
		expect(items.textContent).toContain("Issue discovery");
		expect(get("project-mode-watch").textContent).toContain("Watch issues");
		expect(get("project-mode-manual").textContent).toContain(
			"No issue watching; queued work, schedules and agent tools only",
		);
		expect(get("project-mode-manual").getAttribute("aria-checked")).toBe(
			"true",
		);
		expect(get("project-mode-watch").getAttribute("aria-checked")).toBe(
			"false",
		);
		expect(find("project-mode-error")).toBeNull();
	});

	it("stores a Manual override when picking the non-default mode", async () => {
		const w = await mountMenu();
		await openMenu();
		await choose("project-mode-manual");

		expect(callTool).toHaveBeenCalledWith("project_update", {
			target: "o/r",
			mode: "manual",
		});
		expect(w.emitted("changed")).toEqual([["manual"]]);
	});

	it("clears the override when picking the default mode", async () => {
		const w = await mountMenu({ manual: true, defaultMode: "watch" });
		await openMenu();
		await choose("project-mode-watch");

		expect(callTool).toHaveBeenCalledWith("project_update", {
			target: "o/r",
			mode: "inherit",
		});
		expect(w.emitted("changed")).toEqual([["inherit"]]);
	});

	it("does nothing when picking the already checked mode", async () => {
		const w = await mountMenu();
		await openMenu();
		await choose("project-mode-watch");

		expect(callTool).not.toHaveBeenCalled();
		expect(w.emitted("changed")).toBeUndefined();
	});

	it("disables the button while saving", async () => {
		let resolve: (value: unknown) => void = () => {};
		callTool.mockReturnValue(
			new Promise((r) => {
				resolve = r;
			}),
		);
		const w = await mountMenu();
		await openMenu();
		await choose("project-mode-manual");

		expect(trigger().attributes("disabled")).toBeDefined();
		resolve({});
		await flushPromises();
		expect(trigger().attributes("disabled")).toBeUndefined();
		expect(w.emitted("changed")).toEqual([["manual"]]);
	});

	it("shows the error when saving the mode fails", async () => {
		callTool.mockRejectedValue(new Error("no such project"));
		const w = await mountMenu();
		await openMenu();
		await choose("project-mode-manual");

		expect(w.emitted("changed")).toBeUndefined();
		expect(trigger().attributes("disabled")).toBeUndefined();
		await openMenu();
		expect(get("project-mode-error").textContent).toContain("no such project");
	});
});
