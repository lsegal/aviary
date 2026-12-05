// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

// #1692: the task settings page's Duplicate button. A scheduled task opens
// the create dialog elsewhere in the app; mock that boundary.
const openItemDialog = vi.fn();
vi.mock("../../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: openItemDialog }),
}));

import type { AgentTask, AppConfig } from "../../stores/settings";
import { useSettingsStore } from "../../stores/settings";
import TaskDuplicateButton from "./TaskDuplicateButton.vue";

const NIGHTLY: AgentTask = {
	name: "nightly",
	prompt: "Summarize the day's news",
	schedule: "0 0 * * *",
};

const WORKFLOW: AgentTask = {
	name: "triage",
	prompt: "Triage the message",
	trigger: "message",
	enabled: true,
};

let router: Router;
let wrapper: VueWrapper | null = null;
let saved: AgentTask[][];
let saveAgentTasks: ReturnType<typeof vi.fn>;

function config(tasks: AgentTask[], agent = "Aviary"): AppConfig {
	return { agents: [{ name: agent, tasks }] } as unknown as AppConfig;
}

async function setup(props: {
	agent?: string;
	name: string;
	saved?: AgentTask;
	edited: AgentTask;
	disabled?: boolean;
	tasks?: AgentTask[];
}) {
	const { tasks, ...rest } = props;
	const settings = useSettingsStore();
	const existing = tasks ?? [props.saved ?? props.edited];
	settings.config = config(existing);
	saved = [];
	saveAgentTasks = vi.fn(
		async (_agent: string, update: (t: AgentTask[]) => AgentTask[]) => {
			saved.push(update(existing));
		},
	);
	settings.saveAgentTasks =
		saveAgentTasks as unknown as typeof settings.saveAgentTasks;
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:pathMatch(.*)*", component: { template: "<div/>" } }],
	});
	await router.push("/agents/Aviary/tasks?task=nightly");
	wrapper = mount(TaskDuplicateButton, {
		props: { agent: "Aviary", ...rest },
		global: { plugins: [router] },
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

const button = () =>
	wrapper?.get<HTMLButtonElement>('[data-testid="task-settings-duplicate"]');
const dialog = () =>
	document.querySelector<HTMLElement>(
		'[data-testid="task-duplicate-version-dialog"]',
	);
const inDialog = (id: string) =>
	document.querySelector<HTMLButtonElement>(`[data-testid="${id}"]`);

async function click(el: HTMLElement | null | undefined) {
	expect(el).toBeTruthy();
	el?.click();
	await flushPromises();
}

beforeEach(() => {
	setActivePinia(createPinia());
	openItemDialog.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
});

describe("TaskDuplicateButton", () => {
	it("renders an enabled Duplicate button and disables it with the disabled prop", async () => {
		await setup({ name: "nightly", saved: NIGHTLY, edited: NIGHTLY });
		expect(button()?.attributes("aria-label")).toBe("Duplicate");
		expect(button()?.text()).toBe("Duplicate");
		expect(button()?.attributes("disabled")).toBeUndefined();
		await wrapper?.setProps({ disabled: true });
		expect(button()?.attributes("disabled")).toBeDefined();
	});

	it("opens the create dialog for an unchanged scheduled task without a source", async () => {
		await setup({ name: "nightly", saved: NIGHTLY, edited: { ...NIGHTLY } });
		await click(button()?.element);
		expect(dialog()).toBeNull();
		expect(openItemDialog).toHaveBeenCalledTimes(1);
		expect(openItemDialog).toHaveBeenCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "create",
			duplicate: "nightly",
		});
		expect(saveAgentTasks).not.toHaveBeenCalled();
	});

	it("prefills the create dialog from the edits of a task never saved", async () => {
		const edited = { ...NIGHTLY, prompt: "Draft" };
		await setup({ name: "nightly", edited });
		await click(button()?.element);
		expect(dialog()).toBeNull();
		expect(openItemDialog).toHaveBeenCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "create",
			duplicate: "nightly",
			source: edited,
		});
	});

	it("asks which version to copy when the page has unsaved edits", async () => {
		const edited = { ...NIGHTLY, prompt: "Summarize the week" };
		await setup({ name: "nightly", saved: NIGHTLY, edited });
		await click(button()?.element);
		expect(openItemDialog).not.toHaveBeenCalled();
		expect(dialog()?.textContent).toContain("Duplicate which version?");
		expect(dialog()?.textContent).toContain("nightly has unsaved changes.");
		expect(inDialog("task-duplicate-version-error")).toBeNull();

		await click(inDialog("task-duplicate-saved"));
		expect(openItemDialog).toHaveBeenCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "create",
			duplicate: "nightly",
		});
		expect(dialog()).toBeNull();
	});

	it("copies the edited version when With my edits is chosen", async () => {
		const edited = { ...NIGHTLY, prompt: "Summarize the week" };
		await setup({ name: "nightly", saved: NIGHTLY, edited });
		await click(button()?.element);
		await click(inDialog("task-duplicate-edited"));
		expect(openItemDialog).toHaveBeenCalledWith({
			kind: "task",
			agent: "Aviary",
			mode: "create",
			duplicate: "nightly",
			source: edited,
		});
		expect(dialog()).toBeNull();
	});

	it("closes the version dialog on Cancel without copying", async () => {
		await setup({
			name: "nightly",
			saved: NIGHTLY,
			edited: { ...NIGHTLY, schedule: "0 6 * * *" },
		});
		await click(button()?.element);
		expect(dialog()).not.toBeNull();
		await click(inDialog("task-duplicate-version-cancel"));
		expect(dialog()).toBeNull();
		expect(openItemDialog).not.toHaveBeenCalled();
		expect(saveAgentTasks).not.toHaveBeenCalled();
	});

	it("saves a copy of an unchanged workflow straight away and opens it", async () => {
		await setup({
			name: "triage",
			saved: WORKFLOW,
			edited: { ...WORKFLOW },
			tasks: [NIGHTLY, WORKFLOW, { ...WORKFLOW, name: "triage-2" }],
		});
		await click(button()?.element);
		expect(openItemDialog).not.toHaveBeenCalled();
		expect(dialog()).toBeNull();
		expect(saveAgentTasks).toHaveBeenCalledTimes(1);
		expect(saveAgentTasks.mock.calls[0]?.[0]).toBe("Aviary");
		const after = saved[0] ?? [];
		expect(after.map((t) => t.name)).toEqual([
			"nightly",
			"triage",
			"triage-2",
			"triage-3",
		]);
		expect(after[3]).toMatchObject({
			name: "triage-3",
			prompt: "Triage the message",
			trigger: "message",
			from_file: true,
		});
		expect(router.currentRoute.value.path).toBe("/agents/Aviary/tasks");
		expect(router.currentRoute.value.query).toEqual({ task: "triage-3" });
		expect(button()?.attributes("disabled")).toBeUndefined();
	});

	it("keeps the workflow's name when its agent has no tasks in the config", async () => {
		await setup({ agent: "Other", name: "triage", edited: WORKFLOW });
		await click(button()?.element);
		expect(saved[0]?.at(-1)?.name).toBe("triage");
		expect(router.currentRoute.value.path).toBe("/agents/Other/tasks");
		expect(router.currentRoute.value.query).toEqual({ task: "triage" });
	});

	it("saves the edited workflow from the version dialog and closes it", async () => {
		const edited = { ...WORKFLOW, prompt: "Triage and label" };
		await setup({ name: "triage", saved: WORKFLOW, edited });
		await click(button()?.element);
		await click(inDialog("task-duplicate-edited"));
		expect(saved[0]?.at(-1)).toMatchObject({
			name: "triage-2",
			prompt: "Triage and label",
		});
		expect(dialog()).toBeNull();
		expect(router.currentRoute.value.query).toEqual({ task: "triage-2" });
	});

	it("disables the buttons while the workflow copy saves", async () => {
		await setup({
			name: "triage",
			saved: WORKFLOW,
			edited: { ...WORKFLOW, prompt: "x" },
		});
		let finish: () => void = () => {};
		saveAgentTasks.mockImplementationOnce(
			() =>
				new Promise<void>((resolve) => {
					finish = resolve;
				}),
		);
		await click(button()?.element);
		await click(inDialog("task-duplicate-saved"));
		expect(button()?.attributes("disabled")).toBeDefined();
		expect(inDialog("task-duplicate-saved")?.disabled).toBe(true);
		expect(inDialog("task-duplicate-edited")?.disabled).toBe(true);
		finish();
		await flushPromises();
		expect(button()?.attributes("disabled")).toBeUndefined();
		expect(dialog()).toBeNull();
	});

	it("shows a save error in the dialog and keeps it open", async () => {
		await setup({
			name: "triage",
			saved: WORKFLOW,
			edited: { ...WORKFLOW, prompt: "x" },
		});
		saveAgentTasks.mockRejectedValueOnce(new Error("disk full"));
		await click(button()?.element);
		await click(inDialog("task-duplicate-saved"));
		const alert = inDialog("task-duplicate-version-error");
		expect(alert?.getAttribute("role")).toBe("alert");
		expect(alert?.textContent).toBe("disk full");
		expect(dialog()).not.toBeNull();
		expect(inDialog("task-duplicate-saved")?.disabled).toBe(false);
		expect(router.currentRoute.value.query).toEqual({ task: "nightly" });

		// Reopening the dialog clears the earlier error.
		await click(inDialog("task-duplicate-version-cancel"));
		await click(button()?.element);
		expect(inDialog("task-duplicate-version-error")).toBeNull();
	});

	it("reports a non-Error rejection as text", async () => {
		await setup({
			name: "triage",
			saved: WORKFLOW,
			edited: { ...WORKFLOW, prompt: "x" },
		});
		saveAgentTasks.mockRejectedValueOnce("offline");
		await click(button()?.element);
		await click(inDialog("task-duplicate-edited"));
		expect(inDialog("task-duplicate-version-error")?.textContent).toBe(
			"offline",
		);
		expect(dialog()).not.toBeNull();
	});
});
