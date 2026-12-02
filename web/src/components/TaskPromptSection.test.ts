// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";
import { useCompiledPanelOpen } from "../composables/useTaskCompiles";
import type { AgentTask } from "../stores/settings";
import TaskPromptSection from "./TaskPromptSection.vue";

// #2117: TaskPromptSection is the prompt half of the task and workflow
// editors: the prompt or script, its analysis, the precompile choice, the
// model override, and a precompiling saved task's compiled script panel.

const refreshCredentials = vi.fn(async () => {});
const compileAgents: string[] = [];
const compiledTasks: (AgentTask | undefined)[] = [];
const compiles = {
	attempts: ref([{ id: "a1" }]),
	lastFailedRun: ref(null),
	busy: ref(false),
	recompiling: ref(false),
	error: ref(""),
	recompile: vi.fn(async () => {}),
	disablePrecompile: vi.fn(async () => {}),
};

vi.mock("../composables/useAvailableModels", () => ({
	useAvailableModels: () => ({
		availableModelOptions: ref(["anthropic/claude", "openai/gpt"]),
		refreshCredentials,
	}),
}));

vi.mock("../composables/useTaskCompiles", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../composables/useTaskCompiles")>();
	return {
		...actual,
		useTaskCompiles: (
			agent: { value: string },
			task: { value: AgentTask | undefined },
		) => {
			compileAgents.push(agent.value);
			compiledTasks.push(task.value);
			return compiles;
		},
	};
});

// Children are stubbed so the section's own wiring is what runs.
const TaskCostFeedbackStub = defineComponent({
	name: "TaskCostFeedback",
	props: ["agent", "prompt", "type", "precompile", "triggerType", "model"],
	emits: ["analysis"],
	setup(props) {
		return () =>
			h("div", {
				"data-testid": "cost-feedback",
				"data-precompile": String(props.precompile),
			});
	},
});
const ModelSelectorStub = defineComponent({
	name: "ModelSelector",
	props: ["modelValue", "options", "placeholder"],
	emits: ["update:modelValue"],
	setup(props) {
		return () =>
			h("div", {
				"data-testid": "model-selector",
				"data-value": props.modelValue,
				"data-placeholder": props.placeholder,
				"data-options": (props.options as string[]).join(","),
			});
	},
});
const CompiledStatusChipStub = defineComponent({
	name: "CompiledStatusChip",
	props: ["task", "attempts", "editedPrompt"],
	emits: ["open"],
	setup() {
		return () => h("span", { "data-testid": "compiled-chip" });
	},
});
const CompiledScriptPanelStub = defineComponent({
	name: "CompiledScriptPanel",
	props: ["agent", "task", "analysis", "attempts", "editedPrompt"],
	emits: ["recompile", "disable"],
	setup(props) {
		return () =>
			h("div", {
				"data-testid": "compiled-panel",
				"data-agent": props.agent,
				"data-analysis": JSON.stringify(props.analysis),
			});
	},
});

type Props = InstanceType<typeof TaskPromptSection>["$props"];

let wrappers: VueWrapper[] = [];

function savedTask(over: Partial<AgentTask> = {}): AgentTask {
	return {
		name: "digest",
		type: "prompt",
		prompt: "Summarize",
		precompile: true,
		...over,
	} as AgentTask;
}

function mountSection(props: Partial<Props> = {}, slots = {}) {
	const wrapper = mount(TaskPromptSection, {
		props: { idPrefix: "task", agent: "bot", prompt: "Summarize", ...props },
		slots,
		global: {
			stubs: {
				TaskCostFeedback: TaskCostFeedbackStub,
				ModelSelector: ModelSelectorStub,
				CompiledStatusChip: CompiledStatusChipStub,
				CompiledScriptPanel: CompiledScriptPanelStub,
			},
		},
	});
	wrappers.push(wrapper);
	return wrapper;
}

function byId(w: VueWrapper, id: string) {
	return w.find(`[data-testid="${id}"]`);
}

beforeEach(() => {
	refreshCredentials.mockClear();
	compiles.recompile.mockClear();
	compiles.disablePrecompile.mockReset().mockResolvedValue(undefined);
	compiles.error.value = "";
	compileAgents.length = 0;
	compiledTasks.length = 0;
	useCompiledPanelOpen().value = false;
});

afterEach(() => {
	for (const w of wrappers) w.unmount();
	wrappers = [];
});

describe("TaskPromptSection", () => {
	it("renders a prompt textarea that updates the prompt model", async () => {
		const w = mountSection({ promptTestId: "my-prompt", rows: 9 });
		expect(byId(w, "task-prompt-section").exists()).toBe(true);
		expect(w.find('label[for="task-prompt"]').text()).toBe("Prompt");
		const textarea = byId(w, "my-prompt");
		expect(textarea.attributes("placeholder")).toBe("Task prompt...");
		expect(textarea.attributes("rows")).toBe("9");
		await textarea.setValue("New prompt");
		expect(w.emitted("update:prompt")?.at(-1)).toEqual(["New prompt"]);
	});

	it("labels a script task's editor and disables precompile", () => {
		const w = mountSection({ type: "script" });
		expect(w.find('label[for="task-prompt"]').text()).toBe("Script");
		expect(w.find("textarea").attributes("placeholder")).toBe(
			"print('hello from lua')",
		);
		const checkbox = w.find("#task-precompile");
		expect(checkbox.attributes("disabled")).toBeDefined();
		expect(byId(w, "task-precompile-help").text()).toBe(
			"Script tasks are already scripts",
		);
	});

	it("shows the hint slot only when provided", () => {
		expect(mountSection().text()).not.toContain("Use variables");
		const w = mountSection({}, { hint: "Use variables" });
		expect(w.text()).toContain("Use variables");
	});

	it.each([
		[{}, "Compile deterministic prompt tasks into scripts"],
		[{ triggerType: "message" as const }, "runs on each matching message"],
		[{ type: "project" }, "runs in the project's clone"],
		[{ precompileHelp: "Compiled 2 minutes ago" }, "Compiled 2 minutes ago"],
	])("explains precompiling for %o", (props, expected) => {
		const w = mountSection(props);
		expect(byId(w, "task-precompile-help").text()).toContain(expected);
	});

	it("toggles precompile and passes it to the cost analysis", async () => {
		const w = mountSection();
		expect(byId(w, "cost-feedback").attributes("data-precompile")).toBe(
			"false",
		);
		await w.find("#task-precompile").setValue(true);
		expect(w.emitted("update:precompile")?.at(-1)).toEqual([true]);
		await w.setProps({ precompile: true });
		expect(byId(w, "cost-feedback").attributes("data-precompile")).toBe("true");
	});

	it("hides the precompile option when asked", () => {
		const w = mountSection({ showPrecompile: false, precompile: true });
		expect(w.find("#task-precompile").exists()).toBe(false);
		expect(byId(w, "cost-feedback").attributes("data-precompile")).toBe(
			"false",
		);
	});

	it("shows the model override and refreshes credentials when enabled", async () => {
		const hidden = mountSection();
		expect(byId(hidden, "task-model").exists()).toBe(false);
		expect(refreshCredentials).not.toHaveBeenCalled();

		const w = mountSection({
			showModel: true,
			model: "openai/gpt",
			modelHelp: "Overrides the agent model",
		});
		expect(refreshCredentials).toHaveBeenCalledTimes(1);
		const selector = byId(w, "model-selector");
		expect(selector.attributes("data-value")).toBe("openai/gpt");
		expect(selector.attributes("data-placeholder")).toBe("Default agent model");
		expect(selector.attributes("data-options")).toBe(
			"anthropic/claude,openai/gpt",
		);
		expect(w.text()).toContain("Overrides the agent model");

		const sel = w.findComponent(ModelSelectorStub);
		sel.vm.$emit("update:modelValue", "anthropic/claude");
		sel.vm.$emit("update:modelValue", null);
		expect(w.emitted("update:model")).toEqual([["anthropic/claude"], [""]]);
	});

	it("omits the model help line when none is given", () => {
		const w = mountSection({ showModel: true });
		expect(byId(w, "task-model").find("p").exists()).toBe(false);
	});

	it.each([
		["no saved task", {}],
		[
			"a task that does not precompile",
			{ savedTask: savedTask({ precompile: false }) },
		],
		["a script editor", { type: "script", savedTask: savedTask() }],
		["a saved script task", { savedTask: savedTask({ type: "script" }) }],
	])("hides the compiled state for %s", (_, props) => {
		const w = mountSection(props as Partial<Props>);
		expect(byId(w, "compiled-chip").exists()).toBe(false);
		expect(byId(w, "task-compiled-toggle").exists()).toBe(false);
		expect(compiledTasks.at(-1)).toBeUndefined();
	});

	it("opens and closes the compiled script panel beside the prompt", async () => {
		const task = savedTask();
		const w = mountSection({ savedTask: task, taskAgent: "owner" });
		expect(compileAgents.at(-1)).toBe("owner");
		expect(compiledTasks.at(-1)).toEqual(task);
		expect(byId(w, "compiled-chip").exists()).toBe(true);
		const toggle = byId(w, "task-compiled-toggle");
		expect(toggle.attributes("aria-pressed")).toBe("false");
		expect(toggle.text()).toBe("Show compiled");
		expect(byId(w, "compiled-panel").exists()).toBe(false);

		await toggle.trigger("click");
		expect(toggle.attributes("aria-pressed")).toBe("true");
		expect(toggle.text()).toBe("Hide compiled");
		const panel = byId(w, "compiled-panel");
		expect(panel.attributes("id")).toBe("task-compiled-panel");
		expect(panel.attributes("data-agent")).toBe("owner");

		await toggle.trigger("click");
		expect(byId(w, "compiled-panel").exists()).toBe(false);
	});

	it("opens the panel from the status chip and shows the latest analysis", async () => {
		const w = mountSection({ savedTask: savedTask() });
		expect(compileAgents.at(-1)).toBe("bot");
		w.findComponent(CompiledStatusChipStub).vm.$emit("open");
		await flushPromises();
		const panel = byId(w, "compiled-panel");
		expect(panel.attributes("data-agent")).toBe("bot");
		expect(panel.attributes("data-analysis")).toBe("null");

		w.findComponent(TaskCostFeedbackStub).vm.$emit("analysis", {
			verdict: "deterministic",
		});
		await flushPromises();
		expect(byId(w, "compiled-panel").attributes("data-analysis")).toBe(
			JSON.stringify({ verdict: "deterministic" }),
		);
	});

	it("recompiles from the panel", async () => {
		useCompiledPanelOpen().value = true;
		const w = mountSection({ savedTask: savedTask() });
		w.findComponent(CompiledScriptPanelStub).vm.$emit("recompile");
		expect(compiles.recompile).toHaveBeenCalledTimes(1);
	});

	it("unchecks precompile once the panel disables it", async () => {
		useCompiledPanelOpen().value = true;
		const w = mountSection({ savedTask: savedTask(), precompile: true });
		w.findComponent(CompiledScriptPanelStub).vm.$emit("disable");
		await flushPromises();
		expect(compiles.disablePrecompile).toHaveBeenCalledTimes(1);
		expect(w.emitted("update:precompile")?.at(-1)).toEqual([false]);
	});

	it("keeps precompile checked when disabling fails", async () => {
		useCompiledPanelOpen().value = true;
		compiles.disablePrecompile.mockImplementation(async () => {
			compiles.error.value = "task_update failed";
		});
		const w = mountSection({ savedTask: savedTask(), precompile: true });
		w.findComponent(CompiledScriptPanelStub).vm.$emit("disable");
		await flushPromises();
		expect(compiles.disablePrecompile).toHaveBeenCalledTimes(1);
		expect(w.emitted("update:precompile")).toBeUndefined();
	});
});
