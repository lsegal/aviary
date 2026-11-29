// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import WorkflowDeleteDialog from "./WorkflowDeleteDialog.vue";

const callTool =
	vi.fn<(name: string, args: Record<string, unknown>) => Promise<string>>();
const show = vi.fn();

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));
vi.mock("../../composables/useToasts", () => ({
	useToasts: () => ({ show }),
}));

// Stubs that expose the props the dialog passes and let tests drive it.
const ConfirmDialog = defineComponent({
	props: ["open", "title", "action", "confirmLabel", "busyLabel", "testId"],
	emits: ["update:open"],
	setup:
		(p, { slots }) =>
		() =>
			h(
				"div",
				{
					"data-testid": "confirm",
					"data-open": String(p.open),
					"data-title": p.title,
				},
				slots.default?.(),
			),
});
const DeleteDataOption = defineComponent({
	props: ["modelValue", "kind", "agent", "name", "testId"],
	emits: ["update:modelValue"],
	setup: (p) => () =>
		h("div", {
			"data-testid": "delete-data",
			"data-checked": String(p.modelValue),
			"data-name": p.name,
		}),
});

let wrapper: VueWrapper | undefined;

function mountDialog(workflow: string, agent = "bot") {
	wrapper = mount(WorkflowDeleteDialog, {
		props: { agent, workflow },
		global: { stubs: { ConfirmDialog, DeleteDataOption } },
	});
	return wrapper;
}

const jobs = (list: { id: string; status: string }[]) =>
	Promise.resolve(JSON.stringify(list));

const runAction = (w: VueWrapper) =>
	(w.findComponent(ConfirmDialog).props("action") as () => Promise<void>)();

beforeEach(() => {
	callTool.mockReset();
	show.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("WorkflowDeleteDialog", () => {
	it("lists only pending and running jobs of the workflow", async () => {
		callTool.mockImplementation(() =>
			jobs([
				{ id: "a", status: "pending" },
				{ id: "b", status: "in_progress" },
				{ id: "c", status: "completed" },
				{ id: "d", status: "failed" },
			]),
		);
		const w = mountDialog("daily");
		await flushPromises();

		expect(callTool).toHaveBeenCalledWith("job_list", { task: "bot/daily" });
		const confirm = w.find('[data-testid="confirm"]');
		expect(confirm.attributes("data-open")).toBe("true");
		expect(confirm.attributes("data-title")).toBe("Delete workflow daily?");
		const notice = w.find('[data-testid="workflow-delete-runs"]');
		expect(notice.text()).toContain("2 runs are in progress or queued.");
		expect(notice.text()).toContain("Deleting stops them");
		expect(w.find('[data-testid="delete-data"]').attributes("data-name")).toBe(
			"bot/daily",
		);
	});

	it("uses singular wording for one in-flight run", async () => {
		callTool.mockImplementation(() => jobs([{ id: "a", status: "pending" }]));
		const w = mountDialog("daily");
		await flushPromises();

		const notice = w.find('[data-testid="workflow-delete-runs"]');
		expect(notice.text()).toContain("A run is in progress or queued.");
		expect(notice.text()).toContain("Deleting stops it");
	});

	it("shows no notice when nothing is running or job_list returns null", async () => {
		callTool.mockImplementation(() => Promise.resolve("null"));
		const w = mountDialog("daily");
		await flushPromises();

		expect(w.find('[data-testid="workflow-delete-runs"]').exists()).toBe(false);
	});

	it("stays closed without loading jobs for an empty workflow", async () => {
		const w = mountDialog("");
		await flushPromises();

		expect(callTool).not.toHaveBeenCalled();
		expect(w.find('[data-testid="confirm"]').attributes("data-open")).toBe(
			"false",
		);
		expect(w.find('[data-testid="delete-data"]').attributes("data-name")).toBe(
			"",
		);
	});

	it("ignores a failed job_list", async () => {
		callTool.mockRejectedValue(new Error("offline"));
		const w = mountDialog("daily");
		await flushPromises();

		expect(w.find('[data-testid="workflow-delete-runs"]').exists()).toBe(false);
		expect(show).not.toHaveBeenCalled();
	});

	it("drops a stale job_list response after the workflow changes", async () => {
		let resolveFirst: (v: string) => void = () => {};
		callTool.mockImplementationOnce(
			() =>
				new Promise<string>((r) => {
					resolveFirst = r;
				}),
		);
		callTool.mockImplementationOnce(() => jobs([]));
		const w = mountDialog("first");
		await w.setProps({ workflow: "second" });
		await flushPromises();
		resolveFirst(JSON.stringify([{ id: "a", status: "pending" }]));
		await flushPromises();

		expect(callTool).toHaveBeenLastCalledWith("job_list", {
			task: "bot/second",
		});
		expect(w.find('[data-testid="workflow-delete-runs"]').exists()).toBe(false);
	});

	it("resets the delete-data choice and runs when reopened", async () => {
		callTool.mockImplementation(() => jobs([{ id: "a", status: "pending" }]));
		const w = mountDialog("daily");
		await flushPromises();
		w.findComponent(DeleteDataOption).vm.$emit("update:modelValue", false);
		await flushPromises();
		expect(
			w.find('[data-testid="delete-data"]').attributes("data-checked"),
		).toBe("false");

		await w.setProps({ workflow: "" });
		await flushPromises();
		expect(w.find('[data-testid="workflow-delete-runs"]').exists()).toBe(false);
		await w.setProps({ workflow: "daily" });
		await flushPromises();

		expect(
			w.find('[data-testid="delete-data"]').attributes("data-checked"),
		).toBe("true");
	});

	it("emits close when the dialog closes, but not when it opens", async () => {
		callTool.mockImplementation(() => jobs([]));
		const w = mountDialog("daily");
		await flushPromises();
		const confirm = w.findComponent(ConfirmDialog);

		confirm.vm.$emit("update:open", true);
		expect(w.emitted("close")).toBeUndefined();
		confirm.vm.$emit("update:open", false);
		expect(w.emitted("close")).toHaveLength(1);
	});

	it("deletes with the data choice, emits deleted, then stops runs", async () => {
		callTool.mockImplementation(() => jobs([]));
		const w = mountDialog("daily");
		await flushPromises();
		w.findComponent(DeleteDataOption).vm.$emit("update:modelValue", false);
		await flushPromises();
		callTool.mockClear();
		callTool.mockResolvedValue("ok");

		await runAction(w);

		expect(callTool.mock.calls).toEqual([
			["task_delete", { name: "bot/daily", delete_data: false }],
			["task_stop", { name: "bot/daily" }],
		]);
		expect(w.emitted("deleted")).toEqual([["daily"]]);
		expect(show).not.toHaveBeenCalled();
	});

	it("does not emit deleted or stop runs when task_delete fails", async () => {
		callTool.mockImplementation(() => jobs([]));
		const w = mountDialog("daily");
		await flushPromises();
		callTool.mockClear();
		callTool.mockRejectedValueOnce(new Error("denied"));

		await expect(runAction(w)).rejects.toThrow("denied");
		expect(callTool).toHaveBeenCalledTimes(1);
		expect(callTool).toHaveBeenCalledWith("task_delete", {
			name: "bot/daily",
			delete_data: true,
		});
		expect(w.emitted("deleted")).toBeUndefined();
	});

	it("shows an error toast when stopping runs fails", async () => {
		callTool.mockImplementation(() => jobs([]));
		const w = mountDialog("daily");
		await flushPromises();
		callTool.mockImplementation((name) =>
			name === "task_stop"
				? Promise.reject(new Error("busy"))
				: Promise.resolve("ok"),
		);

		await runAction(w);

		expect(w.emitted("deleted")).toEqual([["daily"]]);
		expect(show).toHaveBeenCalledWith(
			"Deleted daily, but couldn't stop its runs: busy",
			"error",
		);
	});

	it("stringifies a non-Error stop failure in the toast", async () => {
		callTool.mockImplementation(() => jobs([]));
		const w = mountDialog("daily");
		await flushPromises();
		callTool.mockImplementation((name) =>
			name === "task_stop" ? Promise.reject("timeout") : Promise.resolve("ok"),
		);

		await runAction(w);

		expect(show).toHaveBeenCalledWith(
			"Deleted daily, but couldn't stop its runs: timeout",
			"error",
		);
	});
});
