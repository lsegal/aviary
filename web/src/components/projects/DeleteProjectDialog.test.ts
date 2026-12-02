// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// MCP and the project list store are the external boundaries; the real
// useRemoveProject, ConfirmDialog and DeleteDataOption run on top of them.
const callTool = vi.fn();
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

const dropProject = vi.fn();
const refreshProjectList = vi.fn(() => Promise.resolve());
vi.mock("../../composables/projectListStore", () => ({
	insertProject: () => () => {},
	dropProject: (...args: unknown[]) => dropProject(...args),
	refreshProjectList: () => refreshProjectList(),
}));

// radix-vue's AlertDialog parts become plain elements. The root renders only
// while open, and Cancel dismisses it the way radix-vue does.
vi.mock("radix-vue", async () => {
	const { defineComponent, h, inject, provide } = await import("vue");
	const dismissKey = Symbol("dismiss");
	const pass = (name: string, tag = "div") =>
		defineComponent({
			name,
			inheritAttrs: false,
			setup(_, { slots, attrs }) {
				return () => h(tag, attrs, slots.default?.());
			},
		});
	return {
		AlertDialogRoot: defineComponent({
			name: "AlertDialogRoot",
			props: { open: Boolean },
			emits: ["update:open"],
			setup(props, { slots, emit }) {
				provide(dismissKey, () => emit("update:open", false));
				return () => (props.open ? h("div", slots.default?.()) : null);
			},
		}),
		AlertDialogPortal: pass("AlertDialogPortal"),
		AlertDialogOverlay: pass("AlertDialogOverlay"),
		AlertDialogContent: pass("AlertDialogContent"),
		AlertDialogTitle: pass("AlertDialogTitle", "h2"),
		AlertDialogDescription: pass("AlertDialogDescription"),
		AlertDialogCancel: defineComponent({
			name: "AlertDialogCancel",
			props: { asChild: Boolean },
			setup(_, { slots }) {
				const dismiss = inject<() => void>(dismissKey);
				return () =>
					h("span", { onClick: () => dismiss?.() }, slots.default?.());
			},
		}),
	};
});

import DeleteProjectDialog from "./DeleteProjectDialog.vue";

type Jobs = { number: number; status: string }[];

/** Answers tools by name; an Error value rejects that call. */
function answer(tools: Record<string, unknown>) {
	callTool.mockImplementation(async (name: string) => {
		const v = tools[name];
		if (v instanceof Error) throw v;
		if (v === undefined) throw new Error(`unexpected tool ${name}`);
		return JSON.stringify(v);
	});
}

function answerJobs(jobs: Jobs, removeResult: unknown = { stopped_jobs: [] }) {
	answer({
		project_job_list: { jobs },
		delete_preview: { sessions: 0, runs: 0, files: 0, bytes: 0 },
		project_remove: removeResult,
	});
}

let wrapper: VueWrapper | undefined;

async function mountDialog(target: string) {
	wrapper = mount(DeleteProjectDialog, { props: { target } });
	await flushPromises();
	return wrapper;
}

const dialog = () => wrapper?.find('[data-testid="delete-project-dialog"]');
const jobsNote = () => wrapper?.find('[data-testid="delete-jobs"]');
const checkbox = () =>
	wrapper?.find<HTMLInputElement>(
		'[data-testid="delete-project-data-checkbox"]',
	);

beforeEach(() => {
	callTool.mockReset();
	dropProject.mockReset();
	refreshProjectList.mockClear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("DeleteProjectDialog", () => {
	it("stays closed and loads nothing without a target", async () => {
		answerJobs([]);
		await mountDialog("");
		expect(dialog()?.exists()).toBe(false);
		expect(callTool).not.toHaveBeenCalledWith(
			"project_job_list",
			expect.anything(),
		);
	});

	it("opens for the target and names the project", async () => {
		answerJobs([{ number: 4, status: "done" }]);
		await mountDialog("lsegal/aviary");
		expect(dialog()?.exists()).toBe(true);
		expect(wrapper?.find("h2").text()).toBe("Delete lsegal/aviary?");
		expect(dialog()?.text()).toContain("Aviary stops watching lsegal/aviary");
		expect(callTool).toHaveBeenCalledWith("project_job_list", {
			target: "lsegal/aviary",
			limit: 500,
		});
		// Finished jobs are not in flight, so no warning shows.
		expect(jobsNote()?.exists()).toBe(false);
		expect(
			wrapper?.find('[data-testid="delete-project-dialog-confirm"]').text(),
		).toBe("Delete project");
	});

	it("warns about a single in-flight job", async () => {
		answerJobs([
			{ number: 7, status: "active" },
			{ number: 8, status: "done" },
		]);
		await mountDialog("o/r");
		const text = jobsNote()?.text().replace(/\s+/g, " ");
		expect(text).toContain("1 job is still in flight (#7)");
		expect(text).toContain("Deleting stops it:");
	});

	it("warns about several in-flight jobs", async () => {
		answerJobs([
			{ number: 3, status: "active" },
			{ number: 5, status: "queued" },
		]);
		await mountDialog("o/r");
		const text = jobsNote()?.text().replace(/\s+/g, " ");
		expect(text).toContain("2 jobs are still in flight (#3, #5)");
		expect(text).toContain("Deleting stops them:");
	});

	it("still opens when the job list fails to load", async () => {
		answer({
			project_job_list: new Error("offline"),
			delete_preview: { sessions: 0 },
		});
		await mountDialog("o/r");
		expect(dialog()?.exists()).toBe(true);
		expect(jobsNote()?.exists()).toBe(false);
	});

	it("deletes with data by default and emits the stopped jobs", async () => {
		answerJobs([{ number: 9, status: "active" }], { stopped_jobs: [9] });
		await mountDialog("o/r");
		expect(checkbox()?.element.checked).toBe(true);
		await wrapper
			?.find('[data-testid="delete-project-dialog-confirm"]')
			.trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith("project_remove", {
			target: "o/r",
			delete_data: true,
		});
		expect(dropProject).toHaveBeenCalledWith("o/r");
		expect(wrapper?.emitted("deleted")).toEqual([["o/r", [9]]]);
		// ConfirmDialog closes once the action resolves.
		expect(wrapper?.emitted("close")).toHaveLength(1);
	});

	it("keeps data when the option is unchecked", async () => {
		answerJobs([]);
		await mountDialog("o/r");
		await checkbox()?.setValue(false);
		await wrapper
			?.find('[data-testid="delete-project-dialog-confirm"]')
			.trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith("project_remove", {
			target: "o/r",
			delete_data: false,
		});
		expect(wrapper?.emitted("deleted")).toEqual([["o/r", []]]);
	});

	it("shows a failed delete in the dialog without emitting deleted", async () => {
		answer({
			project_job_list: { jobs: [] },
			delete_preview: { sessions: 0 },
			project_remove: new Error("permission denied"),
		});
		await mountDialog("o/r");
		await wrapper
			?.find('[data-testid="delete-project-dialog-confirm"]')
			.trigger("click");
		await flushPromises();
		expect(
			wrapper?.find('[data-testid="delete-project-dialog-error"]').text(),
		).toBe("permission denied");
		expect(wrapper?.emitted("deleted")).toBeUndefined();
		expect(wrapper?.emitted("close")).toBeUndefined();
	});

	it("emits close on cancel", async () => {
		answerJobs([]);
		await mountDialog("o/r");
		await wrapper
			?.find('[data-testid="delete-project-dialog-cancel"]')
			.trigger("click");
		expect(wrapper?.emitted("close")).toHaveLength(1);
		expect(callTool).not.toHaveBeenCalledWith(
			"project_remove",
			expect.anything(),
		);
	});

	it("resets the data option and reloads jobs for a new target", async () => {
		answerJobs([]);
		await mountDialog("o/first");
		await checkbox()?.setValue(false);
		answerJobs([{ number: 2, status: "active" }]);
		await wrapper?.setProps({ target: "o/second" });
		await flushPromises();
		expect(checkbox()?.element.checked).toBe(true);
		expect(callTool).toHaveBeenCalledWith("project_job_list", {
			target: "o/second",
			limit: 500,
		});
		expect(jobsNote()?.text()).toContain("#2");
	});
});
