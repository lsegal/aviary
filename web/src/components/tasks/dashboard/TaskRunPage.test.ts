// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import type { TaskDashboard } from "../../../composables/useTaskDashboard";
import type { TaskRunEntry } from "../../../lib/taskRuns";
import type { Job, TriggerContext } from "../../../stores/jobs";
import TaskRunPage from "./TaskRunPage.vue";

const TaskRunLog = defineComponent({
	name: "TaskRunLog",
	props: ["entry", "title", "now", "fetchLogs"],
	emits: ["stop"],
	template: '<div data-testid="log-stub">{{ title }}</div>',
});

const TriggerContextPanel = defineComponent({
	name: "TriggerContextPanel",
	props: ["context"],
	template: '<div data-testid="trigger-stub" />',
});

function job(over: Partial<Job> = {}): Job {
	return {
		id: "job-1",
		task_id: "t",
		agent_id: "a",
		prompt: "p",
		status: "completed",
		attempts: 1,
		max_retries: 0,
		created_at: "2026-11-29T10:00:00Z",
		updated_at: "2026-11-29T10:00:00Z",
		...over,
	};
}

function entry(id: string, jobOver: Partial<Job> = {}): TaskRunEntry {
	return {
		id,
		job: job({ id, ...jobOver }),
		result: "succeeded",
		trigger: "schedule",
		startedAt: "2026-11-29T10:00:00Z",
	};
}

const triggerContext: TriggerContext = {
	channel_type: "slack",
	configured_id: "c1",
	channel: "C123",
	entry: "e1",
	recorded_at: "2026-11-29T10:00:00Z",
	message: {} as TriggerContext["message"],
};

function dashboard(entries: TaskRunEntry[], loaded = true) {
	return {
		entries: ref(entries),
		loaded: ref(loaded),
		now: ref(1234),
		fetchLogs: vi.fn(),
		stop: vi.fn(),
	};
}

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function mountAt(path: string, dash: ReturnType<typeof dashboard>) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/runs/:run", component: TaskRunPage },
			{ path: "/runs/:run+/multi", component: TaskRunPage },
		],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(TaskRunPage, {
		props: { dashboard: dash as unknown as TaskDashboard },
		global: {
			plugins: [router],
			stubs: { TaskRunLog, TriggerContextPanel },
		},
	});
	return wrapper;
}

describe("TaskRunPage", () => {
	it("renders the matching run's log and forwards stop", async () => {
		const dash = dashboard([entry("job-1"), entry("job-2")]);
		const w = await mountAt("/runs/job-2", dash);

		const log = w.findComponent(TaskRunLog);
		expect(log.exists()).toBe(true);
		expect(log.props("entry")).toEqual(dash.entries.value[1]);
		expect(log.props("title")).toBe("Run job-2");
		expect(log.props("now")).toBe(1234);
		expect(log.props("fetchLogs")).toBe(dash.fetchLogs);
		expect(w.find('[data-testid="trigger-stub"]').exists()).toBe(false);
		expect(w.find('[data-testid="task-run-missing"]').exists()).toBe(false);

		log.vm.$emit("stop", "job-2");
		expect(dash.stop).toHaveBeenCalledWith("job-2");
	});

	it("shows the trigger context panel when the run has one", async () => {
		const dash = dashboard([
			entry("job-1", { trigger_context: triggerContext }),
		]);
		const w = await mountAt("/runs/job-1", dash);

		const panel = w.findComponent(TriggerContextPanel);
		expect(panel.exists()).toBe(true);
		expect(panel.props("context")).toEqual(triggerContext);
	});

	it("says the run is missing once loaded without a match", async () => {
		const w = await mountAt("/runs/nope", dashboard([entry("job-1")]));

		const missing = w.find('[data-testid="task-run-missing"]');
		expect(missing.exists()).toBe(true);
		expect(missing.text()).toContain("No run nope for this task.");
		expect(w.findComponent(TaskRunLog).exists()).toBe(false);
	});

	it("shows loading until the dashboard has loaded", async () => {
		const dash = dashboard([], false);
		const w = await mountAt("/runs/job-1", dash);

		expect(w.text()).toContain("Loading run…");
		expect(w.find('[data-testid="task-run-missing"]').exists()).toBe(false);

		dash.entries.value = [entry("job-1")];
		dash.loaded.value = true;
		await w.vm.$nextTick();
		expect(w.findComponent(TaskRunLog).exists()).toBe(true);
	});

	it("treats a non-string run param as no run", async () => {
		const w = await mountAt("/runs/a/b/multi", dashboard([entry("a")]));

		const missing = w.find('[data-testid="task-run-missing"]');
		expect(missing.exists()).toBe(true);
		expect(missing.find("span").text()).toBe("");
		expect(w.findComponent(TaskRunLog).exists()).toBe(false);
	});
});
