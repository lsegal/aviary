// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { CLIStatus, ProjectStatus } from "../../lib/projects";
import BoardDetailsList from "./BoardDetailsList.vue";
import BoardMoreMenu from "./BoardMoreMenu.vue";

// #2208: the Code Loop board's "…" menu, rendered with the real radix-vue
// dropdown and confirm dialog on an in-memory router. Its content portals to
// document.body, so items are queried there. Only MCP and the clipboard are
// mocked.

const { callTool } = vi.hoisted(() => ({ callTool: vi.fn() }));
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

const Blank = defineComponent({ render: () => h("div") });

const CLI_OK: CLIStatus = {
	name: "claude",
	models: ["opus"],
	quota: "80% left",
	quotaState: "known",
	signedIn: true,
};

function status(overrides: Partial<ProjectStatus> = {}): ProjectStatus {
	return {
		instanceID: "7F3CA91B",
		issueFilter: "assignee:@me",
		issueFilters: {},
		customFilters: [],
		delivery: "poll",
		lastChecked: new Date().toISOString(),
		interval: "30s",
		stale: false,
		cachedAt: "",
		noMerge: false,
		clis: [],
		fallbackJobs: [],
		...overrides,
	} as unknown as ProjectStatus;
}

const BASE = {
	targets: ["o/r"],
	done: 2,
	failed: 1,
	checking: false,
	settingsPath: "/projects/o/r/settings",
	logsInMenu: false,
	logsOpen: false,
	modeTarget: null,
	manual: false,
	defaultMode: "watch",
};

let wrapper: VueWrapper | undefined;
let router: Router;
const writeText = vi.fn();

beforeEach(() => {
	callTool.mockReset();
	callTool.mockResolvedValue({});
	writeText.mockReset();
	writeText.mockResolvedValue(undefined);
	Object.defineProperty(navigator, "clipboard", {
		configurable: true,
		value: { writeText },
	});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

async function mountMenu(props: Record<string, unknown> = {}) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: Blank }],
	});
	await router.push("/");
	await router.isReady();
	wrapper = mount(BoardMoreMenu, {
		props: { ...BASE, ...props } as never,
		attachTo: document.body,
		global: { plugins: [router] },
	});
	await flushPromises();
	return wrapper;
}

function triggerButton() {
	if (!wrapper) throw new Error("not mounted");
	return wrapper.get('[data-testid="board-more-menu"]');
}

async function openMenu() {
	await triggerButton().trigger("keydown", { key: "Enter" });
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

function itemTexts() {
	return Array.from(
		document.body.querySelectorAll<HTMLElement>(
			'[role="menuitem"], [role="menuitemcheckbox"], [role="menuitemradio"]',
		),
	).map((el) => el.querySelector("span")?.textContent?.trim());
}

describe("BoardMoreMenu", () => {
	it("renders a labelled trigger without an alert and exposes it", async () => {
		const w = await mountMenu();
		const button = triggerButton();
		expect(button.attributes("aria-label")).toBe("More board actions");
		expect(button.attributes("aria-describedby")).toBeUndefined();
		expect(w.find('[data-testid="board-more-menu-alert"]').exists()).toBe(
			false,
		);
		expect((w.vm as unknown as { trigger: HTMLElement }).trigger).toBe(
			button.element,
		);
		expect(find("board-more-items")).toBeNull();
	});

	it("lists Refresh, the clear actions and Settings for a single project", async () => {
		await mountMenu();
		await openMenu();
		expect(itemTexts()).toEqual([
			"Refresh",
			"Clear done",
			"Clear failed",
			"Clear all finished",
			"Settings",
		]);
		expect(get("board-more-items").textContent).toContain(
			"Clear this project's jobs",
		);
		expect(find("board-logs")).toBeNull();
		expect(find("board-more-add-project")).toBeNull();
		expect(get("project-settings-link").getAttribute("href")).toBe(
			"/projects/o/r/settings",
		);
	});

	it("emits refresh, and disables it with a spinner while checking", async () => {
		const w = await mountMenu();
		await openMenu();
		await choose("board-refresh");
		expect(w.emitted("refresh")).toHaveLength(1);

		await w.setProps({ checking: true });
		await openMenu();
		const refresh = get("board-refresh");
		expect(refresh.hasAttribute("data-disabled")).toBe(true);
		expect(refresh.querySelector("svg")?.classList).toContain("animate-spin");
	});

	it("toggles Logs as a checkbox item when it is in the menu", async () => {
		const w = await mountMenu({ logsInMenu: true, logsOpen: false });
		await openMenu();
		expect(get("board-logs").getAttribute("aria-checked")).toBe("false");
		await choose("board-logs");
		expect(w.emitted("update:logsOpen")).toEqual([[true]]);
	});

	it("checks Logs while the log panel is open", async () => {
		const w = await mountMenu({ logsInMenu: true, logsOpen: true });
		await openMenu();
		const logs = get("board-logs");
		expect(logs.getAttribute("aria-checked")).toBe("true");
		expect(logs.querySelectorAll("svg")).toHaveLength(2);
		await choose("board-logs");
		expect(w.emitted("update:logsOpen")).toEqual([[false]]);
	});

	it("disables clear actions with nothing to clear and omits them with no targets", async () => {
		const w = await mountMenu({ done: 0, failed: 0 });
		await openMenu();
		expect(get("clear-jobs-done").hasAttribute("data-disabled")).toBe(true);
		expect(get("clear-jobs-finished").hasAttribute("data-disabled")).toBe(true);
		w.unmount();
		wrapper = undefined;
		document.body.innerHTML = "";

		await mountMenu({ targets: [] });
		await openMenu();
		expect(find("clear-jobs-done")).toBeNull();
		expect(itemTexts()).toEqual(["Refresh", "Settings"]);
	});

	it("confirms and clears a single project's done jobs", async () => {
		const w = await mountMenu();
		await openMenu();
		await choose("clear-jobs-done");
		const dialog = get("clear-jobs-confirm");
		expect(dialog.textContent).toContain("Clear done?");
		expect(dialog.textContent).toContain("This removes the done jobs of o/r");

		await choose("clear-jobs-confirm-confirm");
		expect(callTool).toHaveBeenCalledWith("project_job_clear", {
			targets: ["o/r"],
			which: "done",
		});
		expect(w.emitted("cleared")).toEqual([[2]]);
		expect(find("clear-jobs-confirm")).toBeNull();
	});

	it("clears all finished jobs across an aggregate board", async () => {
		const w = await mountMenu({ targets: ["o/a", "o/b"] });
		await openMenu();
		expect(get("board-more-items").textContent).toContain(
			"Clear across these projects",
		);
		await choose("clear-jobs-finished");
		const dialog = get("clear-jobs-confirm");
		expect(dialog.textContent).toContain("Clear all finished?");
		expect(dialog.textContent).toContain(
			"done and failed jobs across the board's projects",
		);
		await choose("clear-jobs-confirm-confirm");
		expect(callTool).toHaveBeenCalledWith("project_job_clear", {
			targets: ["o/a", "o/b"],
			which: "finished",
		});
		expect(w.emitted("cleared")).toEqual([[3]]);
	});

	it("cancels a clear without calling the tool", async () => {
		const w = await mountMenu();
		await openMenu();
		await choose("clear-jobs-failed");
		expect(get("clear-jobs-confirm").textContent).toContain("Clear failed?");
		await choose("clear-jobs-confirm-cancel");
		expect(find("clear-jobs-confirm")).toBeNull();
		expect(callTool).not.toHaveBeenCalled();
		expect(w.emitted("cleared")).toBeUndefined();
	});

	it("keeps the dialog open with an error when clearing fails", async () => {
		callTool.mockRejectedValueOnce(new Error("store locked"));
		const w = await mountMenu();
		await openMenu();
		await choose("clear-jobs-done");
		await choose("clear-jobs-confirm-confirm");
		expect(get("clear-jobs-confirm-error").textContent).toContain(
			"store locked",
		);
		expect(w.emitted("cleared")).toBeUndefined();
	});

	describe("issue discovery", () => {
		it("checks the effective mode and stores a Manual override", async () => {
			const w = await mountMenu({ modeTarget: "o/r", manual: false });
			await openMenu();
			expect(get("board-more-items").textContent).toContain("Issue discovery");
			expect(get("board-mode-watch").getAttribute("aria-checked")).toBe("true");
			expect(get("board-mode-manual").getAttribute("aria-checked")).toBe(
				"false",
			);
			await choose("board-mode-manual");
			expect(callTool).toHaveBeenCalledWith("project_update", {
				target: "o/r",
				mode: "manual",
			});
			expect(w.emitted("modeChanged")).toEqual([["manual"]]);
		});

		it("clears the override when picking the default mode", async () => {
			const w = await mountMenu({
				modeTarget: "o/r",
				manual: true,
				defaultMode: "watch",
			});
			await openMenu();
			expect(get("board-mode-manual").getAttribute("aria-checked")).toBe(
				"true",
			);
			await choose("board-mode-watch");
			expect(callTool).toHaveBeenCalledWith(
				"project_update",
				expect.objectContaining({ target: "o/r" }),
			);
			expect(w.emitted("modeChanged")).toHaveLength(1);
		});

		it("shows the error when saving the mode fails", async () => {
			callTool.mockRejectedValueOnce(new Error("no such project"));
			const w = await mountMenu({ modeTarget: "o/r" });
			await openMenu();
			await choose("board-mode-manual");
			await openMenu();
			expect(get("board-mode-error").textContent).toContain("no such project");
			expect(w.emitted("modeChanged")).toBeUndefined();
		});
	});

	describe("header items moved in on a narrow phone", () => {
		const ALL = [
			"board-add-project",
			"schedule-new",
			"prompt-chat-toggle",
			"queue-menu",
		];

		it("lists every moved action before Refresh", async () => {
			await mountMenu({ hidden: ALL, canSchedule: true, status: status() });
			await openMenu();
			expect(itemTexts()).toEqual([
				"Add project",
				"Schedule task",
				"Prompt chat",
				"Fix issue",
				"Safe merge PR",
				"Discuss",
				"Refresh",
				"Clear done",
				"Clear failed",
				"Clear all finished",
				"Settings",
			]);
			expect(get("board-more-queue").getAttribute("aria-label")).toBe("Queue");
			// Queue sits behind its own separator after the other actions,
			// and one more separates the actions from Refresh.
			const items = get("board-more-items");
			expect(
				items.querySelectorAll('[role="separator"]').length,
			).toBeGreaterThanOrEqual(4);
		});

		it.each([
			["board-more-add-project", "addProject", []],
			["board-more-schedule", "schedule", []],
			["board-more-chat", "update:chatOpen", [false]],
			["board-more-queue-gh-discuss", "queue", ["gh-discuss"]],
		])("emits from %s", async (testid, event, args) => {
			const w = await mountMenu({
				hidden: ALL,
				canSchedule: true,
				chatOpen: true,
				status: status(),
			});
			await openMenu();
			await choose(testid);
			expect(w.emitted(event)).toEqual([args]);
		});

		it("checks Prompt chat while the chat is open", async () => {
			await mountMenu({ hidden: ALL, chatOpen: true });
			await openMenu();
			expect(get("board-more-chat").getAttribute("aria-checked")).toBe("true");
		});

		it("disables Schedule without permission and Safe merge under no_merge", async () => {
			await mountMenu({
				hidden: ALL,
				canSchedule: false,
				status: status({ noMerge: true }),
			});
			await openMenu();
			expect(get("board-more-schedule").hasAttribute("data-disabled")).toBe(
				true,
			);
			const merge = get("board-more-queue-gh-safe-merge");
			expect(merge.hasAttribute("data-disabled")).toBe(true);
			expect(merge.getAttribute("title")).toContain("Safe merge is off");
		});

		it("shows Queue alone without a separator before it", async () => {
			await mountMenu({ hidden: ["queue-menu"] });
			await openMenu();
			expect(itemTexts().slice(0, 4)).toEqual([
				"Fix issue",
				"Safe merge PR",
				"Discuss",
				"Refresh",
			]);
			const queue = get("board-more-queue");
			expect(queue.previousElementSibling?.getAttribute("role")).not.toBe(
				"separator",
			);
		});

		it("shows the board details with their CLI providers", async () => {
			const w = await mountMenu({
				hidden: ["board-info"],
				status: status({ clis: [CLI_OK] }),
				filterTarget: "o/r",
				now: Date.now(),
			});
			expect(w.find('[data-testid="board-more-menu-alert"]').exists()).toBe(
				false,
			);
			await openMenu();
			const info = get("board-more-info");
			expect(info.getAttribute("aria-label")).toBe("Board details");
			expect(info.textContent).toContain("Board details");
			expect(find("board-more-clis")).not.toBeNull();
			// Board details alone are not an action, so no separator
			// precedes Refresh.
			expect(get("board-refresh").previousElementSibling).toBeNull();
		});

		it("omits the CLI list when the board has no CLI providers", async () => {
			await mountMenu({ hidden: ["board-info"], status: status() });
			await openMenu();
			expect(find("board-more-info")).not.toBeNull();
			expect(find("board-more-clis")).toBeNull();
		});

		it("omits the board details without a status", async () => {
			await mountMenu({ hidden: ["board-info"], status: null });
			await openMenu();
			expect(find("board-more-info")).toBeNull();
		});

		it("moves the CLI warning dot onto the trigger", async () => {
			const w = await mountMenu({
				hidden: ["board-info"],
				status: status({ clis: [{ ...CLI_OK, signedIn: false }] }),
			});
			const button = triggerButton();
			const describedBy = button.attributes("aria-describedby");
			expect(describedBy).toBeTruthy();
			expect(w.find('[data-testid="board-more-menu-alert"]').exists()).toBe(
				true,
			);
			expect(w.get(`[id="${describedBy}"]`).text()).toBe(
				"CLI provider needs attention: claude signed out",
			);
		});

		it("keeps Escape from the details unless no filter is being edited", async () => {
			await mountMenu({ hidden: ["board-info"], status: status() });
			await openMenu();
			const details = get("board-more-info").lastElementChild;
			if (!details) throw new Error("no details");
			const outer = vi.fn();
			get("board-more-items").addEventListener("keydown", outer);

			details.dispatchEvent(
				new KeyboardEvent("keydown", { key: "a", bubbles: true }),
			);
			expect(outer).not.toHaveBeenCalled();

			details.dispatchEvent(
				new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
			);
			expect(outer).toHaveBeenCalledTimes(1);
		});

		it("passes a saved filter on from the details", async () => {
			const w = await mountMenu({
				hidden: ["board-info"],
				status: status(),
				filterTarget: "o/r",
			});
			await openMenu();
			w.findComponent(BoardDetailsList).vm.$emit("saved");
			expect(w.emitted("saved")).toHaveLength(1);
		});

		it("keeps Escape inside the details while a filter is being edited", async () => {
			const w = await mountMenu({
				hidden: ["board-info"],
				status: status(),
				filterTarget: "o/r",
			});
			await openMenu();
			const list = w.findComponent(BoardDetailsList);
			list.vm.$emit("update:editing", true);
			await flushPromises();
			expect(list.props("editing")).toBe(true);
			const details = get("board-more-info").lastElementChild;
			if (!details) throw new Error("no details");
			const outer = vi.fn();
			get("board-more-items").addEventListener("keydown", outer);
			details.dispatchEvent(
				new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
			);
			expect(outer).not.toHaveBeenCalled();
			expect(find("board-more-items")).not.toBeNull();
		});

		it("shows the instance ID and copies it", async () => {
			await mountMenu({ hidden: ["instance-tag"], status: status() });
			await openMenu();
			expect(get("board-more-instance-id").textContent).toBe("7F3CA91B");
			expect(get("board-more-instance").textContent).toContain(
				"/aviary:7F3CA91B",
			);
			await choose("board-more-instance-copy");
			expect(writeText).toHaveBeenCalledWith("7F3CA91B");
			expect(get("board-more-instance-copy-status").textContent).toBe("Copied");
		});

		it("reports a failed copy", async () => {
			writeText.mockRejectedValueOnce(new Error("denied"));
			await mountMenu({ hidden: ["instance-tag"], status: status() });
			await openMenu();
			await choose("board-more-instance-copy");
			expect(get("board-more-instance-copy-status").textContent).toBe(
				"Couldn't copy; select the ID instead",
			);
		});

		it("omits the instance section without an instance ID", async () => {
			await mountMenu({
				hidden: ["instance-tag"],
				status: status({ instanceID: "" }),
			});
			await openMenu();
			expect(find("board-more-instance")).toBeNull();
		});
	});
});
