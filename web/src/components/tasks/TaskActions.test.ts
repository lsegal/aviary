// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, h } from "vue";
import type { AgentTask } from "../../stores/settings";
import TaskActions from "./TaskActions.vue";
import type { TaskAction, TaskRow } from "./types";

// #1998: a task's quick actions render in a fixed order, label the toggle by
// the task's state, offer Recompile only while its script fails, disable the
// run-affecting actions while busy, and emit each click without bubbling.

const wrappers: VueWrapper[] = [];

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
});

function task(overrides: Partial<AgentTask> = {}): AgentTask {
	return { name: "nightly", prompt: "Do the thing", ...overrides } as AgentTask;
}

const failingTask = () =>
	task({
		precompile: true,
		compiled: "print('hi')",
		compiled_key: "abcdef1234567",
		script_failures: 2,
	});

function row(overrides: Partial<TaskRow> = {}): TaskRow {
	return {
		id: "main/nightly",
		task: task(),
		enabled: true,
		owner: "agent main",
		schedule: "every day",
		summary: "Do the thing",
		running: false,
		...overrides,
	};
}

function mountActions(props: { row: TaskRow; busy: boolean }) {
	const w = mount(TaskActions, { props });
	wrappers.push(w);
	return w;
}

const keys = (w: VueWrapper) =>
	w
		.findAll("button")
		.map((b) => b.attributes("data-testid")?.replace(/^task-/, ""));

const button = (w: VueWrapper, key: TaskAction) =>
	w.get(`[data-testid="task-${key}"]`);

describe("TaskActions", () => {
	it("renders run, toggle, runs, duplicate and settings in order", () => {
		const w = mountActions({ row: row(), busy: false });
		expect(keys(w)).toEqual(["run", "toggle", "runs", "duplicate", "settings"]);
		const group = w.get('[role="group"]');
		expect(group.attributes("aria-label")).toBe("nightly actions");
		expect(
			w
				.findAll("button")
				.map((b) => [b.attributes("aria-label"), b.attributes("title")]),
		).toEqual([
			["Run now", "Run now"],
			["Pause", "Pause"],
			["View runs", "View runs"],
			["Duplicate…", "Duplicate…"],
			["Task settings", "Task settings"],
		]);
		for (const b of w.findAll("button")) {
			expect(b.attributes("type")).toBe("button");
			expect(b.find("svg").attributes("aria-hidden")).toBe("true");
		}
	});

	it("labels the toggle Pause when enabled and Resume when paused", async () => {
		const w = mountActions({ row: row({ enabled: true }), busy: false });
		expect(button(w, "toggle").attributes("aria-label")).toBe("Pause");
		await w.setProps({ row: row({ enabled: false }) });
		expect(button(w, "toggle").attributes("aria-label")).toBe("Resume");
		expect(button(w, "toggle").attributes("title")).toBe("Resume");
	});

	it("offers Recompile after toggle only while the compiled script is failing", async () => {
		const w = mountActions({ row: row(), busy: false });
		expect(w.find('[data-testid="task-recompile"]').exists()).toBe(false);

		await w.setProps({ row: row({ task: failingTask() }) });
		expect(keys(w)).toEqual([
			"run",
			"toggle",
			"recompile",
			"runs",
			"duplicate",
			"settings",
		]);
		expect(button(w, "recompile").attributes("aria-label")).toBe(
			"Recompile the failing script",
		);

		// A compiled script with no failures is not failing.
		await w.setProps({
			row: row({ task: { ...failingTask(), script_failures: 0 } }),
		});
		expect(w.find('[data-testid="task-recompile"]').exists()).toBe(false);
	});

	it("disables run, toggle and recompile while busy, but not runs, duplicate or settings", async () => {
		const w = mountActions({ row: row({ task: failingTask() }), busy: true });
		const disabled = (key: TaskAction) =>
			button(w, key).attributes("disabled") !== undefined;
		expect(disabled("run")).toBe(true);
		expect(disabled("toggle")).toBe(true);
		expect(disabled("recompile")).toBe(true);
		expect(disabled("runs")).toBe(false);
		expect(disabled("duplicate")).toBe(false);
		expect(disabled("settings")).toBe(false);

		await w.setProps({ busy: false });
		for (const b of w.findAll("button"))
			expect(b.attributes("disabled")).toBeUndefined();
	});

	it("emits action with each button's key", async () => {
		const w = mountActions({ row: row({ task: failingTask() }), busy: false });
		for (const key of keys(w))
			await button(w, key as TaskAction).trigger("click");
		expect(w.emitted("action")).toEqual([
			["run"],
			["toggle"],
			["recompile"],
			["runs"],
			["duplicate"],
			["settings"],
		]);
	});

	it("does not emit for disabled buttons while busy", async () => {
		const w = mountActions({ row: row(), busy: true });
		await button(w, "run").trigger("click");
		await button(w, "settings").trigger("click");
		expect(w.emitted("action")).toEqual([["settings"]]);
	});

	it("stops clicks from bubbling to a parent row", async () => {
		const clicks: string[] = [];
		const Parent = defineComponent({
			setup: () => () =>
				h(
					"div",
					{ "data-testid": "parent", onClick: () => clicks.push("parent") },
					[h(TaskActions, { row: row(), busy: false })],
				),
		});
		const w = mount(Parent, { attachTo: document.body });
		wrappers.push(w);

		await w.get('[data-testid="task-run"]').trigger("click");
		await w.get('[data-testid="task-settings"]').trigger("click");
		expect(clicks).toEqual([]);
		expect(w.findComponent(TaskActions).emitted("action")).toEqual([
			["run"],
			["settings"],
		]);

		await w.get('[data-testid="parent"]').trigger("click");
		expect(clicks).toEqual(["parent"]);
	});
});
