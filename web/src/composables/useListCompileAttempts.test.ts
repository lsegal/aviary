// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, type Ref, ref } from "vue";
import { compiledStatus } from "../lib/compiledStatus";
import type { AgentTask } from "../stores/settings";
import {
	COMPILE_POLL_LIMIT,
	COMPILE_POLL_MS,
	useListCompileAttempts,
} from "./useListCompileAttempts";

const callTool = vi.fn();
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

// A list's compile chips get each compiling task's attempts, so a failed
// compile shows as failed instead of compiling forever (#3307).

const wrappers: VueWrapper[] = [];

function setup(agent: Ref<string>, tasks: Ref<AgentTask[]>) {
	let result!: ReturnType<typeof useListCompileAttempts>;
	wrappers.push(
		mount(
			defineComponent({
				setup() {
					result = useListCompileAttempts(agent, tasks);
					return () => null;
				},
			}),
		),
	);
	return result;
}

const flush = async () => {
	for (let i = 0; i < 5; i++) await Promise.resolve();
	await nextTick();
};

const task = (extra: Partial<AgentTask> = {}): AgentTask =>
	({
		name: "Triage",
		prompt: "do it",
		precompile: true,
		...extra,
	}) as AgentTask;

const record = (extra: Record<string, unknown> = {}) => ({
	id: "c1",
	task_name: "triage",
	status: "failed",
	reason: "connection refused",
	prompt: "do it",
	created_at: "2026-12-24T10:00:00Z",
	...extra,
});

let records: unknown[] = [];

beforeEach(() => {
	vi.useFakeTimers();
	records = [];
	callTool.mockReset();
	callTool.mockImplementation(async () => JSON.stringify(records));
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
});

describe("useListCompileAttempts", () => {
	it("loads a compiling task's attempts so its chip shows Compile failed", async () => {
		records = [
			record({
				id: "old",
				status: "succeeded",
				created_at: "2026-12-24T09:00:00Z",
			}),
			record(),
			record({ id: "other", task_name: "else" }),
		];
		const t = task();
		const { attemptsOf } = setup(ref("bot"), ref([t]));
		await flush();
		expect(callTool).toHaveBeenCalledWith("task_compile_query", {
			agent: "bot",
		});
		expect(attemptsOf(t)?.map((a) => a.id)).toEqual(["c1", "old"]);
		expect(compiledStatus(t, { attempts: attemptsOf(t) })).toMatchObject({
			state: "failed",
			label: "Compile failed",
			title: "connection refused",
		});
	});

	it("ignores attempts that compiled a different prompt", async () => {
		records = [record({ prompt: "an older prompt" })];
		const t = task();
		const { attemptsOf } = setup(ref("bot"), ref([t]));
		await flush();
		expect(attemptsOf(t)).toEqual([]);
		expect(compiledStatus(t, { attempts: attemptsOf(t) })?.state).toBe(
			"compiling",
		);
	});

	it("loads nothing while no task is compiling", async () => {
		const tasks = ref([
			task({ compiled: "print(1)", compiled_key: "abc" }),
			task({ name: "plain", precompile: false }),
		]);
		const { attemptsOf } = setup(ref("bot"), tasks);
		await flush();
		expect(callTool).not.toHaveBeenCalled();
		expect(attemptsOf(tasks.value[0])).toBeUndefined();
	});

	it("checks again until the compile settles, then stops", async () => {
		const t = task();
		const { attemptsOf } = setup(ref("bot"), ref([t]));
		await flush();
		expect(callTool).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(COMPILE_POLL_MS);
		expect(callTool).toHaveBeenCalledTimes(2);
		records = [record()];
		await vi.advanceTimersByTimeAsync(COMPILE_POLL_MS);
		expect(callTool).toHaveBeenCalledTimes(3);
		expect(attemptsOf(t)?.[0]?.status).toBe("failed");
		await vi.advanceTimersByTimeAsync(COMPILE_POLL_MS * 3);
		expect(callTool).toHaveBeenCalledTimes(3);
	});

	it("gives up checking after its limit", async () => {
		setup(ref("bot"), ref([task()]));
		await flush();
		await vi.advanceTimersByTimeAsync(
			COMPILE_POLL_MS * (COMPILE_POLL_LIMIT + 5),
		);
		expect(callTool).toHaveBeenCalledTimes(COMPILE_POLL_LIMIT);
	});

	it("loads again when another task starts compiling, and keeps quiet on errors", async () => {
		callTool.mockRejectedValueOnce(new Error("offline"));
		const tasks = ref([task()]);
		const { attemptsOf } = setup(ref("bot"), tasks);
		await flush();
		expect(attemptsOf(tasks.value[0])).toBeUndefined();
		records = [record({ task_name: "new" })];
		tasks.value = [...tasks.value, task({ name: "New" })];
		await flush();
		expect(callTool).toHaveBeenCalledTimes(2);
		expect(attemptsOf(tasks.value[1])?.[0]?.id).toBe("c1");
	});

	it("drops an answer for an agent the list no longer shows", async () => {
		let resolve!: (v: string) => void;
		callTool.mockImplementationOnce(
			() => new Promise<string>((r) => (resolve = r)),
		);
		const agent = ref("bot");
		const t = task();
		const { attemptsOf } = setup(agent, ref([t]));
		await flush();
		agent.value = "other";
		await flush();
		resolve(JSON.stringify([record()]));
		await flush();
		expect(callTool).toHaveBeenLastCalledWith("task_compile_query", {
			agent: "other",
		});
		expect(attemptsOf(t)).toBeUndefined();
	});
});
