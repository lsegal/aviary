// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, type Ref, ref } from "vue";
import type { AgentTask } from "../stores/settings";

const callTool = vi.fn();
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

const fetchConfig = vi.fn();
vi.mock("../stores/settings", async (importOriginal) => ({
	...(await importOriginal<typeof import("../stores/settings")>()),
	useSettingsStore: () => ({ fetchConfig }),
}));

type Module = typeof import("./useTaskCompiles");

const wrappers: VueWrapper[] = [];

async function load(): Promise<Module> {
	vi.resetModules();
	return import("./useTaskCompiles");
}

// Runs the composable inside a mounted host so onBeforeUnmount is registered.
function withSetup<T>(composable: () => T): { result: T; wrapper: VueWrapper } {
	let result!: T;
	const wrapper = mount(
		defineComponent({
			setup() {
				result = composable();
				return () => null;
			},
		}),
	);
	wrappers.push(wrapper);
	return { result, wrapper };
}

const flush = async () => {
	for (let i = 0; i < 5; i++) await Promise.resolve();
	await nextTick();
};

/** Answers each tool by name: a value is returned as JSON, an Error rejects, a function computes it. */
function answer(tools: Record<string, unknown>) {
	callTool.mockImplementation(async (name: string, args: unknown) => {
		let v = tools[name];
		if (typeof v === "function") v = v(args);
		if (v instanceof Error) throw v;
		if (v === undefined) throw new Error(`unexpected tool ${name}`);
		return typeof v === "string" ? v : JSON.stringify(v);
	});
}

const compilingTask = (extra: Partial<AgentTask> = {}): AgentTask =>
	({ name: "daily", prompt: "do it", precompile: true, ...extra }) as AgentTask;

const compiledTask = (extra: Partial<AgentTask> = {}): AgentTask =>
	compilingTask({ compiled: "print(1)", compiled_key: "abcdef123", ...extra });

const attempt = (id: string, created_at: string) => ({
	id,
	status: "succeeded",
	created_at,
	script: "print(1)",
});

beforeEach(() => {
	callTool.mockReset();
	fetchConfig.mockReset();
	fetchConfig.mockResolvedValue(undefined);
	localStorage.clear();
});

afterEach(() => {
	while (wrappers.length) wrappers.pop()?.unmount();
	vi.useRealTimers();
});

describe("useCompiledPanelOpen", () => {
	it("starts closed and persists changes to localStorage", async () => {
		const { useCompiledPanelOpen } = await load();
		const open = useCompiledPanelOpen();
		expect(open.value).toBe(false);
		open.value = true;
		await nextTick();
		expect(localStorage.getItem("aviary.compiledPanelOpen")).toBe("true");
		expect(useCompiledPanelOpen()).toBe(open);
	});

	it("restores the open state from localStorage", async () => {
		localStorage.setItem("aviary.compiledPanelOpen", "true");
		const { useCompiledPanelOpen } = await load();
		expect(useCompiledPanelOpen().value).toBe(true);
	});
});

describe("useTaskCompiles refresh", () => {
	it("loads attempts newest first and the newest failed run", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [
				attempt("a", "2026-01-01T00:00:00Z"),
				attempt("c", "2026-01-03T00:00:00Z"),
				attempt("b", "2026-01-02T00:00:00Z"),
			],
			job_list: [
				{ id: "j1", created_at: "2026-01-01T00:00:00Z", script_error: "boom" },
				{ id: "j2", created_at: "2026-01-04T00:00:00Z" },
				{ id: "j3", created_at: "2026-01-03T00:00:00Z", script_error: "bad" },
			],
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		expect(callTool).toHaveBeenCalledWith("task_compile_query", {
			agent: "bot",
			task: "daily",
		});
		expect(callTool).toHaveBeenCalledWith("job_list", { task: "bot/daily" });
		expect(result.attempts.value.map((a) => a.id)).toEqual(["c", "b", "a"]);
		expect(result.lastFailedRun.value?.id).toBe("j3");
	});

	it("treats empty tool output as no attempts and no failed run", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: "",
			job_list: [{ id: "j", created_at: "x" }],
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		expect(result.attempts.value).toEqual([]);
		expect(result.lastFailedRun.value).toBeNull();

		answer({ task_compile_query: [], job_list: "" });
		await result.refresh();
		expect(result.lastFailedRun.value).toBeNull();
	});

	it("clears state without calling tools when the agent or task is missing", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [attempt("a", "2026-01-01T00:00:00Z")],
			job_list: [{ id: "j", created_at: "x", script_error: "e" }],
		});
		const agent = ref("bot");
		const task: Ref<AgentTask | undefined> = ref(compiledTask());
		const { result } = withSetup(() => useTaskCompiles(agent, task));
		await flush();
		expect(result.attempts.value).toHaveLength(1);
		expect(result.lastFailedRun.value).not.toBeNull();

		callTool.mockClear();
		task.value = undefined;
		await flush();
		expect(result.attempts.value).toEqual([]);
		expect(result.lastFailedRun.value).toBeNull();

		agent.value = "";
		task.value = compiledTask();
		await flush();
		expect(callTool).not.toHaveBeenCalled();
	});

	it("refreshes when the task's compiled script changes", async () => {
		const { useTaskCompiles } = await load();
		answer({ task_compile_query: [], job_list: [] });
		const task = ref(compiledTask());
		withSetup(() => useTaskCompiles(ref("bot"), task));
		await flush();
		expect(callTool).toHaveBeenCalledTimes(2);
		task.value = compiledTask({ compiled: "print(2)", compiled_key: "fff" });
		await flush();
		expect(callTool).toHaveBeenCalledTimes(4);
	});

	it("drops a response when the agent changed while it was loading", async () => {
		const { useTaskCompiles } = await load();
		const agent = ref("bot");
		let release!: () => void;
		const gate = new Promise<void>((r) => {
			release = r;
		});
		callTool.mockImplementation(
			async (name: string, args: { agent?: string }) => {
				if (name === "task_compile_query" && args.agent === "bot") {
					await gate;
					return JSON.stringify([attempt("stale", "2026-01-01T00:00:00Z")]);
				}
				if (name === "task_compile_query")
					return JSON.stringify([attempt("fresh", "2026-01-02T00:00:00Z")]);
				return "[]";
			},
		);
		const { result } = withSetup(() =>
			useTaskCompiles(agent, ref(compiledTask())),
		);
		await flush();
		agent.value = "other";
		await flush();
		expect(result.attempts.value.map((a) => a.id)).toEqual(["fresh"]);
		release();
		await flush();
		expect(result.attempts.value.map((a) => a.id)).toEqual(["fresh"]);
	});

	it("clears state when a tool call fails", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [attempt("a", "2026-01-01T00:00:00Z")],
			job_list: [{ id: "j", created_at: "x", script_error: "e" }],
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		expect(result.attempts.value).toHaveLength(1);
		answer({ task_compile_query: new Error("down"), job_list: [] });
		await result.refresh();
		expect(result.attempts.value).toEqual([]);
		expect(result.lastFailedRun.value).toBeNull();
	});
});

describe("useTaskCompiles recompile", () => {
	it("converts the task, reloads config, and stops when the script is compiled", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [attempt("a", "2026-01-01T00:00:00Z")],
			job_list: [],
			config_task_convert_to_script: "ok",
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		const pending = result.recompile();
		expect(result.busy.value).toBe(true);
		expect(result.recompiling.value).toBe(true);
		expect(result.attempts.value).toEqual([]);
		await pending;
		expect(callTool).toHaveBeenCalledWith("config_task_convert_to_script", {
			agent: "bot",
			task: "daily",
		});
		expect(fetchConfig).toHaveBeenCalledTimes(1);
		expect(result.recompiling.value).toBe(false);
		expect(result.busy.value).toBe(false);
		expect(result.error.value).toBe("");
		expect(result.attempts.value.map((a) => a.id)).toEqual(["a"]);
	});

	it("polls every 2 seconds while compiling until the script lands", async () => {
		vi.useFakeTimers();
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			config_task_convert_to_script: "ok",
		});
		const task = ref(compilingTask());
		const { result } = withSetup(() => useTaskCompiles(ref("bot"), task));
		await flush();
		await result.recompile();
		expect(result.recompiling.value).toBe(true);
		expect(fetchConfig).toHaveBeenCalledTimes(1);

		await vi.advanceTimersByTimeAsync(2000);
		expect(fetchConfig).toHaveBeenCalledTimes(2);
		expect(result.recompiling.value).toBe(true);

		fetchConfig.mockImplementation(async () => {
			task.value = compiledTask();
		});
		await vi.advanceTimersByTimeAsync(2000);
		expect(fetchConfig).toHaveBeenCalledTimes(3);
		expect(result.recompiling.value).toBe(false);

		await vi.advanceTimersByTimeAsync(10000);
		expect(fetchConfig).toHaveBeenCalledTimes(3);
	});

	it("gives up after 60 polls", async () => {
		vi.useFakeTimers();
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			config_task_convert_to_script: "ok",
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compilingTask())),
		);
		await flush();
		await result.recompile();
		await vi.advanceTimersByTimeAsync(2000 * 61);
		expect(fetchConfig).toHaveBeenCalledTimes(61);
		expect(result.recompiling.value).toBe(false);
		await vi.advanceTimersByTimeAsync(10000);
		expect(fetchConfig).toHaveBeenCalledTimes(61);
	});

	it("stops polling when the task goes away", async () => {
		vi.useFakeTimers();
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			config_task_convert_to_script: "ok",
		});
		const task: Ref<AgentTask | undefined> = ref(compilingTask());
		const { result } = withSetup(() => useTaskCompiles(ref("bot"), task));
		await flush();
		await result.recompile();
		task.value = undefined;
		await vi.advanceTimersByTimeAsync(2000);
		expect(result.recompiling.value).toBe(false);
	});

	it("cancels the pending poll on unmount", async () => {
		vi.useFakeTimers();
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			config_task_convert_to_script: "ok",
		});
		const { result, wrapper } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compilingTask())),
		);
		await flush();
		await result.recompile();
		wrapper.unmount();
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		await vi.advanceTimersByTimeAsync(10000);
		expect(fetchConfig).toHaveBeenCalledTimes(1);
	});

	it("reports an Error's message and ends the recompile", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			config_task_convert_to_script: new Error("no model"),
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		await result.recompile();
		expect(result.error.value).toBe("no model");
		expect(result.recompiling.value).toBe(false);
		expect(result.busy.value).toBe(false);
		expect(fetchConfig).not.toHaveBeenCalled();
	});

	it("reports a non-Error rejection as a string", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			config_task_convert_to_script: "ok",
		});
		fetchConfig.mockRejectedValue("offline");
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		await result.recompile();
		expect(result.error.value).toBe("offline");
	});
});

describe("useTaskCompiles disablePrecompile", () => {
	it("turns precompile off and reloads the config", async () => {
		const { useTaskCompiles } = await load();
		answer({ task_compile_query: [], job_list: [], task_update: "ok" });
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		await result.disablePrecompile();
		expect(callTool).toHaveBeenCalledWith("task_update", {
			name: "bot/daily",
			precompile: false,
		});
		expect(fetchConfig).toHaveBeenCalledTimes(1);
		expect(result.error.value).toBe("");
		expect(result.busy.value).toBe(false);
	});

	it("clears an earlier error when retried", async () => {
		const { useTaskCompiles } = await load();
		answer({
			task_compile_query: [],
			job_list: [],
			task_update: new Error("denied"),
		});
		const { result } = withSetup(() =>
			useTaskCompiles(ref("bot"), ref(compiledTask())),
		);
		await flush();
		await result.disablePrecompile();
		expect(result.error.value).toBe("denied");
		answer({ task_compile_query: [], job_list: [], task_update: "ok" });
		await result.disablePrecompile();
		expect(result.error.value).toBe("");
	});
});
